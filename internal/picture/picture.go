// Package picture keeps the pictures of notes and sermons (ADR 0021, T72). A picture is stored once in the library, named by
// the SHA-256 of its bytes: the pictures table says what it is (and is logged and synced like any other row), picture_data
// holds this device's copy of the bytes. A note names a picture with one Markdown line (refs.go).
package picture

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// MaxBytes is the largest picture: 10 MB, the size of the file as given.
const MaxBytes = 10 << 20

// Info describes a picture.
type Info struct {
	ID      string `json:"id" desc:"The SHA-256 of the picture's stored bytes"`
	Mime    string `json:"mime"`
	Size    int64  `json:"size_bytes"`
	Width   int    `json:"width" desc:"Pixels; 0 when an SVG says no size"`
	Height  int    `json:"height"`
	Present bool   `json:"present" desc:"This device has the picture's bytes; false while it is on its way from another device"`
}

// Register adds the picture commands.
func Register(r *command.Registry) {
	r.Add(
		command.Define("picture.add", "Keep a picture (PNG, JPEG, GIF, WebP or SVG, up to 10 MB) in the library, from base64 data or a file, and return its id. The same picture added twice is kept once. An SVG is cleaned of scripts and links to other places.", true, add),
		command.Define("picture.get", "Read a picture: its type, size and, when this device has it, its bytes as base64. Not for other apps: they see a note's picture as [picture: caption].", false, get),
		command.Define("picture.cleanup", "Remove the pictures that no note, sermon, bin or note history uses any more. This runs by itself when something is deleted for good.", true, cleanup),
	)
}

func needStore(env *command.Env) error {
	if env.Store == nil {
		return command.Errorf("unavailable", "no library is open")
	}
	return nil
}

// TooLarge is the error for a picture over the limit; it names the limit.
func TooLarge(n int64) *command.Error {
	return command.Errorf("too_large", "This picture is %s. Pictures can be up to %d MB.", sizeText(n), MaxBytes>>20)
}

func sizeText(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", (n+1023)/1024)
}

type AddParams struct {
	Data string `json:"data,omitempty" desc:"The picture's bytes, base64"`
	Path string `json:"path,omitempty" desc:"Or a file to read it from"`
}

type AddResult struct {
	Info
	Existed bool `json:"existed" desc:"The library already had this picture"`
}

func add(ctx context.Context, env *command.Env, p AddParams) (AddResult, error) {
	if err := needStore(env); err != nil {
		return AddResult{}, err
	}
	var data []byte
	switch {
	case p.Data != "" && p.Path != "":
		return AddResult{}, command.Errorf("bad_params", "give the picture as data or as a path, not both")
	case p.Data != "":
		if int64(len(p.Data)) > MaxBytes*4/3+8 {
			return AddResult{}, TooLarge(int64(len(p.Data)) * 3 / 4)
		}
		var err error
		if data, err = base64.StdEncoding.DecodeString(p.Data); err != nil {
			return AddResult{}, command.Errorf("bad_params", "the picture data is not base64")
		}
	case p.Path != "":
		st, err := os.Stat(p.Path)
		if err != nil || !st.Mode().IsRegular() {
			return AddResult{}, command.Errorf("not_found", "no picture file at %s", p.Path)
		}
		if st.Size() > MaxBytes {
			return AddResult{}, TooLarge(st.Size())
		}
		if data, err = os.ReadFile(p.Path); err != nil {
			return AddResult{}, err
		}
	default:
		return AddResult{}, command.Errorf("bad_params", "give the picture's data or a path")
	}
	return Add(ctx, env.Store, data)
}

// Add checks, cleans and keeps a picture.
func Add(ctx context.Context, st *store.Store, data []byte) (AddResult, error) {
	if int64(len(data)) > MaxBytes {
		return AddResult{}, TooLarge(int64(len(data)))
	}
	t, w, h, ok := sniff(data)
	if !ok {
		return AddResult{}, command.Errorf("bad_params", "Only PNG, JPEG, GIF, WebP and SVG pictures can be added.")
	}
	switch t {
	case typeSVG:
		clean, sw, sh, err := sanitiseSVG(data)
		if err != nil {
			return AddResult{}, command.Errorf("bad_params", "%v", err)
		}
		data, w, h = clean, sw, sh
	case typeJPEG:
		data = stripJPEG(data)
	case typePNG:
		data = stripPNG(data)
	}
	if int64(w)*int64(h) > MaxPixels {
		return AddResult{}, command.Errorf("too_large", "This picture is %d × %d pixels, more than Glossa can keep (about 64 million pixels).", w, h)
	}
	if int64(len(data)) > MaxBytes {
		return AddResult{}, TooLarge(int64(len(data)))
	}
	sum := sha256.Sum256(data)
	id := hex.EncodeToString(sum[:])
	res := AddResult{Info: Info{ID: id, Mime: t.Mime, Size: int64(len(data)), Width: w, Height: h, Present: true}}
	if err := st.PutPictureData(ctx, id, data); err != nil {
		return AddResult{}, err
	}
	err := st.Write(ctx, "picture.add", func(tx *store.Tx) error {
		cur, err := tx.Get("pictures", store.ByID(id))
		switch {
		case errors.Is(err, store.ErrNotFound):
			return tx.Create("pictures", store.Row{"id": id, "mime": t.Mime, "size_bytes": len(data), "width": w, "height": h,
				"created_at": time.Now().UnixMilli()})
		case err != nil:
			return err
		}
		res.Existed = cur["deleted_at"] == nil
		if cur["deleted_at"] != nil {
			return tx.Update("pictures", store.ByID(id), store.Row{"deleted_at": nil})
		}
		return nil
	})
	return res, err
}

type GetParams struct {
	ID string `json:"id" required:"true" desc:"The picture's id"`
}

type GetResult struct {
	Info
	Data string `json:"data,omitempty" desc:"The bytes, base64; left out while the picture is on its way"`
}

func get(ctx context.Context, env *command.Env, p GetParams) (GetResult, error) {
	if err := needStore(env); err != nil {
		return GetResult{}, err
	}
	info, err := Lookup(ctx, env.Store, p.ID)
	if err != nil {
		return GetResult{}, err
	}
	res := GetResult{Info: info}
	if info.Present {
		data, ok, err := env.Store.PictureData(ctx, p.ID)
		if err != nil {
			return GetResult{}, err
		}
		if ok {
			res.Data = base64.StdEncoding.EncodeToString(data)
		} else {
			res.Present = false
		}
	}
	return res, nil
}

// Lookup reads a picture's description and whether this device has its bytes.
func Lookup(ctx context.Context, st *store.Store, id string) (Info, error) {
	var in Info
	in.ID = id
	err := st.QueryRow(ctx, `SELECT mime, size_bytes, width, height FROM pictures WHERE id = ?`, id).Scan(&in.Mime, &in.Size, &in.Width, &in.Height)
	if errors.Is(err, sql.ErrNoRows) {
		return in, command.Errorf("not_found", "no picture %s", id)
	}
	if err != nil {
		return in, err
	}
	in.Present, err = st.HasPictureData(ctx, id)
	return in, err
}

// Bytes returns a picture's description and bytes; ok is false while this device has no copy.
func Bytes(ctx context.Context, st *store.Store, id string) (Info, []byte, bool, error) {
	in, err := Lookup(ctx, st, id)
	if err != nil {
		return in, nil, false, err
	}
	data, ok, err := st.PictureData(ctx, id)
	in.Present = ok
	return in, data, ok, err
}

// Used reports which pictures a library uses: the pictures named by the current text of every note and sermon, the bin's
// included (a note in the bin is still a note that uses its pictures).
func Used(ctx context.Context, st *store.Store) (map[string]bool, error) {
	used := map[string]bool{}
	for _, q := range []string{`SELECT body_md FROM notes`, `SELECT body_md FROM documents`} {
		rows, err := st.Query(ctx, q+` WHERE instr(body_md, '](picture:') > 0`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var body string
			if err := rows.Scan(&body); err != nil {
				rows.Close()
				return nil, err
			}
			for _, id := range IDs(body) {
				used[id] = true
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return used, nil
}

// inHistory tells whether a note's or sermon's change history still holds a picture, so that restoring an earlier version
// of the text keeps working. A note deleted for good has had its history values erased (ADR 0010), so it holds nothing.
func inHistory(ctx context.Context, st *store.Store, id string) (bool, error) {
	var n int
	err := st.QueryRow(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM changes WHERE object_type IN ('notes', 'documents')
		AND (instr(COALESCE(after_json, ''), ?) > 0 OR instr(COALESCE(before_json, ''), ?) > 0) LIMIT 1)`, "picture:"+id, "picture:"+id).Scan(&n)
	return n > 0, err
}

// Collect removes the pictures nothing uses: not a note or sermon, not one in the bin, not a version in a note's history. Each
// is marked deleted (a logged change, so other devices drop their copies too) and this device's bytes are removed. It runs
// after something is deleted for good; a picture a note in the bin uses stays until that note is gone.
func Collect(ctx context.Context, st *store.Store) (int, error) {
	used, err := Used(ctx, st)
	if err != nil {
		return 0, err
	}
	rows, err := st.Query(ctx, `SELECT id FROM pictures WHERE deleted_at IS NULL`)
	if err != nil {
		return 0, err
	}
	var unused []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		if !used[id] {
			unused = append(unused, id)
		}
	}
	rows.Close()
	var gone []string
	for _, id := range unused {
		if keep, err := inHistory(ctx, st, id); err != nil {
			return 0, err
		} else if !keep {
			gone = append(gone, id)
		}
	}
	if len(gone) == 0 {
		return 0, nil
	}
	err = st.Write(ctx, "picture.cleanup", func(tx *store.Tx) error {
		for _, id := range gone {
			if err := tx.Delete("pictures", store.ByID(id)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, id := range gone {
		if err := st.DeletePictureData(ctx, id); err != nil {
			return 0, err
		}
	}
	return len(gone), nil
}

func cleanup(ctx context.Context, env *command.Env, _ struct{}) (struct {
	Removed int `json:"removed" desc:"Pictures nothing used any more"`
}, error) {
	var out struct {
		Removed int `json:"removed" desc:"Pictures nothing used any more"`
	}
	if err := needStore(env); err != nil {
		return out, err
	}
	n, err := Collect(ctx, env.Store)
	out.Removed = n
	return out, err
}

// Reconcile settles this device's pictures with its notes after changes from other devices arrived. A picture another device
// deleted that a note here still uses comes back (the note wins: nothing a note uses is ever lost), and the bytes of a picture
// that is deleted and unused are removed from this device.
func Reconcile(ctx context.Context, st *store.Store) error {
	used, err := Used(ctx, st)
	if err != nil {
		return err
	}
	rows, err := st.Query(ctx, `SELECT id FROM pictures WHERE deleted_at IS NOT NULL`)
	if err != nil {
		return err
	}
	var revive, drop []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if used[id] {
			revive = append(revive, id)
		} else {
			drop = append(drop, id)
		}
	}
	rows.Close()
	if len(revive) > 0 {
		if err := st.Write(ctx, "picture.restore", func(tx *store.Tx) error {
			for _, id := range revive {
				if err := tx.Update("pictures", store.ByID(id), store.Row{"deleted_at": nil}); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	have, err := st.PictureDataIDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range drop {
		if have[id] {
			if err := st.DeletePictureData(ctx, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidID tells whether s looks like a picture id.
func ValidID(s string) bool {
	if len(s) != 64 {
		return false
	}
	return strings.Trim(s, "0123456789abcdef") == ""
}
