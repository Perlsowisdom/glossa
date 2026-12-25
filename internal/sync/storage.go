package sync

// Where books and Bibles are kept: the folders on this device, the sync place, and the other devices.
// Each device publishes the shared files it holds in a setting of its own, "storage.holds.<device>",
// which only that device writes and which travels like any other setting. Another device's list is
// only as new as its last sync, so it is shown to the person but never relied on to delete anything.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/store"
)

const (
	holdsPrefix = "storage.holds."
	// stateFreed lists the shared files the person took off this device, so a sync does not bring them back.
	stateFreed = "freed"

	placeFolder = "folder"
	placeSync   = "sync"
	placeDevice = "device"
	placeBibles = "bibles"
	syncPlaceID = "sync"
)

type holdings struct {
	Name  string   `json:"name"`
	Files []string `json:"files"`
	At    int64    `json:"at"`
}

// StoragePlace is somewhere books are kept.
type StoragePlace struct {
	ID     string `json:"id"`
	Kind   string `json:"kind" enum:"folder,bibles,sync,device" desc:"folder: a library folder here; bibles: this device's Bibles; sync: the synced copy; device: another device"`
	Name   string `json:"name"`
	Path   string `json:"path,omitempty"`
	Online bool   `json:"online" desc:"Reachable now. For another device this is always false: Glossa cannot tell"`
	Note   string `json:"note,omitempty" desc:"Why it is not reachable"`
	Count  int    `json:"count" desc:"Books and Bibles known to be there"`
	Bytes  int64  `json:"bytes"`
	At     int64  `json:"at,omitempty" desc:"Another device: when its list was last changed, UTC milliseconds"`
}

// StorageBook is a book or Bible and the places that have it.
type StorageBook struct {
	ID      string   `json:"id" desc:"The library item, or for a Bible the module"`
	Kind    string   `json:"kind" enum:"book,bible"`
	Title   string   `json:"title"`
	Bytes   int64    `json:"bytes"`
	Places  []string `json:"places" desc:"Ids of the places that have it"`
	Here    bool     `json:"here" desc:"A file of it is on this device or a drive connected to it"`
	CanKeep bool     `json:"can_keep" desc:"Not here, and can be downloaded with sync.fetch"`
	CanFree bool     `json:"can_free" desc:"storage.free can remove the copy here"`
}

// Storage is what storage.overview returns.
type Storage struct {
	Places []StoragePlace `json:"places"`
	Books  []StorageBook  `json:"books"`
}

// Freed says what storage.free removed.
type Freed struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

func (e *Engine) freed(ctx context.Context) map[string]bool { return freedSet(ctx, e.st) }

func freedSet(ctx context.Context, st *store.Store) map[string]bool {
	var ids []string
	if v, ok, _ := st.SyncState(ctx, stateFreed); ok {
		_ = json.Unmarshal([]byte(v), &ids)
	}
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out
}

func (e *Engine) setFreed(ctx context.Context, id string, on bool) error {
	set := e.freed(ctx)
	if set[id] == on {
		return nil
	}
	if on {
		set[id] = true
	} else {
		delete(set, id)
	}
	ids := make([]string, 0, len(set))
	for k := range set {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	raw, _ := json.Marshal(ids)
	return e.st.SetSyncState(ctx, stateFreed, string(raw))
}

func readHoldings(ctx context.Context, st *store.Store) (map[string]holdings, error) {
	rows, err := st.Query(ctx, `SELECT key, value_json FROM settings WHERE key LIKE ?`, holdsPrefix+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]holdings{}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		var h holdings
		if json.Unmarshal([]byte(raw), &h) == nil { // a list this version cannot read is left out
			out[strings.TrimPrefix(key, holdsPrefix)] = h
		}
	}
	return out, rows.Err()
}

// publishHoldings records which shared files this device has, and reports whether that changed.
func (e *Engine) publishHoldings(ctx context.Context) (bool, error) {
	all, err := e.shared(ctx)
	if err != nil {
		return false, err
	}
	now := holdings{Files: []string{}}
	for _, s := range liveSorted(all) {
		if s.Kind == "module" && e.Local.ModulesDir == "" {
			continue
		}
		ok, err := e.present(ctx, s)
		if err != nil {
			return false, err
		}
		if ok {
			now.Files = append(now.Files, s.ID)
		}
	}
	self := e.st.Device()
	now.Name, _ = e.st.DeviceName(ctx, self)
	old, err := readHoldings(ctx, e.st)
	if err != nil {
		return false, err
	}
	prev, had := old[self]
	if !had && len(now.Files) == 0 || had && prev.Name == now.Name && slices.Equal(prev.Files, now.Files) {
		return false, nil
	}
	now.At = e.Now().UnixMilli()
	raw, _ := json.Marshal(now)
	key := holdsPrefix + self
	return true, e.st.Write(ctx, "sync.holds", func(tx *store.Tx) error {
		if had {
			return tx.Update("settings", store.Row{"key": key}, store.Row{"value_json": string(raw)})
		}
		return tx.Create("settings", store.Row{"key": key, "value_json": string(raw)})
	})
}

// dropHoldings removes a forgotten device's list.
func (e *Engine) dropHoldings(ctx context.Context, device string) error {
	all, err := readHoldings(ctx, e.st)
	if err != nil {
		return err
	}
	if _, ok := all[device]; !ok {
		return nil
	}
	return e.st.Write(ctx, "sync.holds", func(tx *store.Tx) error {
		return tx.Delete("settings", store.Row{"key": holdsPrefix + device})
	})
}

// verifyBlob reads the whole of a stored file back and checks it, writing nothing.
func (e *Engine) verifyBlob(ctx context.Context, sha string) error {
	raw, err := e.t.Read(ctx, blobManifestName(sha))
	if errors.Is(err, ErrNotExist) {
		return ErrMissingFile
	}
	if err != nil {
		return err
	}
	plain, err := open(e.key, raw, kindBlobManifest, sha, 0)
	if err != nil {
		return err
	}
	var man blobManifest
	if err := json.Unmarshal(plain, &man); err != nil || !man.valid(sha) {
		return ErrCorrupt
	}
	return e.readBlob(ctx, sha, man, io.Discard, func(int64) {})
}

type syncedCopy struct {
	s            shared
	fileID, path string
}

// syncedCopies are the files of a book on this device that sync put here. A file the person added
// themselves is not one, and is never removed.
func syncedCopies(ctx context.Context, st *store.Store, all map[string]shared, itemID string) ([]syncedCopy, error) {
	var out []syncedCopy
	for _, s := range liveSorted(all) {
		if s.Kind != "book" || s.ItemID != itemID {
			continue
		}
		rec, ok, err := st.SyncFile(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		if !ok || rec.Origin != "synced" || rec.LocalFileID == "" {
			continue
		}
		var dir, rel string
		err = st.QueryRow(ctx, `SELECT l.path_on_volume, f.rel_path FROM files f JOIN library_folders l ON l.id = f.folder_id
			WHERE f.id = ? AND f.deleted_at IS NULL`, rec.LocalFileID).Scan(&dir, &rel)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, syncedCopy{s: s, fileID: rec.LocalFileID, path: filepath.Join(dir, filepath.FromSlash(rel))})
	}
	return out, nil
}

// Free removes this device's downloaded copy of a book, after reading the synced copy back to check
// it is whole. It refuses when the file here is not the one that was downloaded (it was edited).
func (e *Engine) Free(ctx context.Context, itemID string) (Freed, error) {
	e.fmu.Lock()
	defer e.fmu.Unlock()
	var out Freed
	all, err := e.shared(ctx)
	if err != nil {
		return out, err
	}
	copies, err := syncedCopies(ctx, e.st, all, itemID)
	if err != nil {
		return out, err
	}
	if len(copies) == 0 {
		return out, command.Errorf("not_allowed", "Glossa only removes copies it downloaded itself. A file you added stays where you put it.")
	}
	// Check every file before removing any.
	for _, c := range copies {
		if err := e.verifyBlob(ctx, c.s.SHA); err != nil {
			if errors.Is(err, ErrMissingFile) || errors.Is(err, ErrCorrupt) {
				return out, command.Errorf("no_copy", "Nothing was removed: the synced copy of %s is missing or damaged.", c.s.Name)
			}
			return out, err
		}
		sha, _, err := hashFile(c.path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return out, err
		}
		if err == nil && sha != c.s.SHA {
			return out, command.Errorf("changed", "Nothing was removed: %s has been changed on this device since it was downloaded.", c.s.Name)
		}
	}
	for _, c := range copies {
		// Recorded first: if this stops half way, a sync must not fetch the file straight back.
		if err := e.setFreed(ctx, c.s.ID, true); err != nil {
			return out, err
		}
		if err := os.Remove(c.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			_ = e.setFreed(ctx, c.s.ID, false)
			return out, command.Errorf("failed", "%s could not be removed (is it open in another program?): %v", c.s.Name, err)
		}
		if err := e.st.Write(ctx, "sync.book.free", func(tx *store.Tx) error {
			return tx.Delete("files", store.ByID(c.fileID))
		}); err != nil {
			return out, err
		}
		if err := e.st.DeleteSyncFile(ctx, c.s.ID); err != nil {
			return out, err
		}
		out.Files++
		out.Bytes += c.s.Size
	}
	_, err = e.publishHoldings(ctx)
	return out, err
}

type FreeParams struct {
	ItemID string `json:"item_id" required:"true" desc:"The book, from storage.overview"`
}

func (m *manager) free(ctx context.Context, env *command.Env, p FreeParams) (Freed, error) {
	if err := needStore(env); err != nil {
		return Freed{}, err
	}
	e, _, err := m.engine(ctx, env, "", "")
	if err != nil {
		return Freed{}, fail(err)
	}
	f, err := e.Free(ctx, p.ItemID)
	return f, fail(err)
}

func (m *manager) overview(ctx context.Context, env *command.Env, _ struct{}) (Storage, error) {
	out := Storage{Places: []StoragePlace{}, Books: []StorageBook{}}
	if err := needStore(env); err != nil {
		return out, err
	}
	st := env.Store
	books := map[string]*StorageBook{}
	has := map[string]map[string]int64{} // place -> book -> bytes
	add := func(place, book string, size int64) {
		if has[place] == nil {
			has[place] = map[string]int64{}
		}
		has[place][book] = max(has[place][book], size)
		books[book].Bytes = max(books[book].Bytes, size)
	}

	rows, err := st.Query(ctx, `SELECT id, title FROM items i WHERE deleted_at IS NULL AND (
		EXISTS (SELECT 1 FROM files f WHERE f.item_id = i.id AND f.deleted_at IS NULL) OR
		EXISTS (SELECT 1 FROM shared_files s WHERE s.item_id = i.id AND s.deleted_at IS NULL))`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		b := &StorageBook{Kind: "book"}
		if err := rows.Scan(&b.ID, &b.Title); err != nil {
			rows.Close()
			return out, err
		}
		books[b.ID] = b
	}
	if err := rows.Close(); err != nil {
		return out, err
	}

	// The folders on this device.
	folders, err := library.Folders(ctx, st)
	if err != nil {
		return out, err
	}
	byID := map[string]library.Folder{}
	for _, f := range folders {
		byID[f.ID] = f
		p := StoragePlace{ID: f.ID, Kind: placeFolder, Name: f.Label, Path: f.Path, Online: f.Online}
		if !f.Online {
			p.Note = "not connected"
		}
		if m.loc.BooksDir != "" && filepath.Clean(f.Path) == filepath.Clean(m.loc.BooksDir) {
			p.Name = "Downloaded from your other devices"
		}
		out.Places = append(out.Places, p)
	}
	rows, err = st.Query(ctx, `SELECT item_id, folder_id, rel_path, COALESCE(size_bytes, 0) FROM files WHERE deleted_at IS NULL`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var item, folder, rel string
		var size int64
		if err := rows.Scan(&item, &folder, &rel, &size); err != nil {
			rows.Close()
			return out, err
		}
		f, ok := byID[folder]
		if !ok || books[item] == nil {
			continue
		}
		if f.Online { // a file deleted since the last scan is not a copy
			if fi, err := os.Stat(filepath.Join(f.Path, filepath.FromSlash(rel))); err != nil || !fi.Mode().IsRegular() {
				continue
			}
			books[item].Here = true
		}
		add(folder, item, size)
	}
	if err := rows.Close(); err != nil {
		return out, err
	}

	// Bibles.
	all, err := sharedFiles(ctx, st)
	if err != nil {
		return out, err
	}
	bible := func(module string) string {
		id := "bible:" + module
		if books[id] == nil {
			books[id] = &StorageBook{ID: id, Kind: "bible", Title: module}
		}
		return id
	}
	if m.loc.ModulesDir != "" {
		mods := moduleIDs(m.loc.ModulesDir)
		if len(mods) > 0 {
			out.Places = append(out.Places, StoragePlace{ID: placeBibles, Kind: placeBibles, Name: "Bibles on this device", Path: m.loc.ModulesDir, Online: true})
		}
		for _, mid := range mods {
			if fi, err := os.Stat(filepath.Join(m.loc.ModulesDir, mid+".db")); err == nil {
				id := bible(mid)
				books[id].Here = true
				add(placeBibles, id, fi.Size())
			}
		}
	}
	bookOf := func(s shared) string {
		if s.Kind == "module" {
			return bible(s.ModuleID)
		}
		if books[s.ItemID] == nil {
			return ""
		}
		return s.ItemID
	}

	// The synced copy.
	var eng *Engine
	if folder, _, err := st.SyncState(ctx, stateFolder); err != nil {
		return out, err
	} else if folder != "" {
		p := StoragePlace{ID: syncPlaceID, Kind: placeSync, Name: "Synced copy", Path: folder}
		var have map[string]int64
		e, _, err := m.engine(ctx, env, "", "")
		if err == nil {
			have, err = e.blobsInFolder(ctx)
		}
		switch {
		case errors.Is(err, ErrLocked):
			p.Note = "enter your sync password to check it"
		case err != nil:
			p.Note = err.Error()
		default:
			p.Online, eng = true, e
			for _, s := range liveSorted(all) {
				if _, ok := have[s.SHA]; ok {
					if id := bookOf(s); id != "" {
						add(syncPlaceID, id, s.Size)
					}
				}
			}
		}
		out.Places = append(out.Places, p)
	}

	// Other devices, as they last reported.
	others, err := readHoldings(ctx, st)
	if err != nil {
		return out, err
	}
	devices := make([]string, 0, len(others))
	for d := range others {
		if d != st.Device() {
			devices = append(devices, d)
		}
	}
	sort.Strings(devices)
	for _, d := range devices {
		h := others[d]
		out.Places = append(out.Places, StoragePlace{ID: d, Kind: placeDevice, Name: orID(h.Name, d), At: h.At})
		for _, fid := range h.Files {
			if s, ok := all[fid]; ok && s.live() {
				if id := bookOf(s); id != "" {
					add(d, id, s.Size)
				}
			}
		}
	}

	for i := range out.Places {
		p := &out.Places[i]
		for _, size := range has[p.ID] {
			p.Count++
			p.Bytes += size
		}
	}
	for id, b := range books {
		b.Places = []string{}
		for _, p := range out.Places {
			if _, ok := has[p.ID][id]; ok {
				b.Places = append(b.Places, p.ID)
			}
		}
		if b.Kind == "book" && eng != nil {
			_, synced := has[syncPlaceID][id]
			b.CanKeep = !b.Here && synced
			if synced {
				copies, err := syncedCopies(ctx, st, all, id)
				if err != nil {
					return out, err
				}
				b.CanFree = len(copies) > 0
			}
		}
		out.Books = append(out.Books, *b)
	}
	sort.Slice(out.Books, func(i, j int) bool {
		a, b := out.Books[i], out.Books[j]
		if x, y := strings.ToLower(a.Title), strings.ToLower(b.Title); x != y {
			return x < y
		}
		return a.ID < b.ID
	})
	return out, nil
}
