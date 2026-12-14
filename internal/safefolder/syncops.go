package safefolder

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// The calls in this file are the whole of what the folder:sync permission gives a sync plugin (ADR 0017): make a
// file that is not there yet, replace a file by renaming over it, delete a file, delete a folder and what is in
// it, and read. They hold to the rules above: nothing outside the folder, no folder on the way that is a link, and a
// link is never followed. They are separate from Write, which the plain folder permission uses, so a plugin that
// may only write files is never able to delete or rename one.

// Entry is one file or folder found by List.
type Entry struct {
	Name string
	Dir  bool
	Size int64
}

// tempPattern names the temporary file a create or write uses; a half-written file always has this name.
const tempPattern = ".tmp-*"

// List returns what is directly inside a folder. Links are left out. A folder that is not there is empty.
func (r *Root) List(rel string) ([]Entry, error) {
	full, _, last, err := r.resolve(rel)
	if err != nil {
		return nil, err
	}
	if st, err := last.info(full); err == nil && IsLink(st) {
		return nil, ErrLink
	}
	des, err := os.ReadDir(full)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, de := range des {
		info, err := de.Info()
		if err != nil || IsLink(info) {
			continue
		}
		out = append(out, Entry{Name: de.Name(), Dir: info.IsDir(), Size: info.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Read returns an ordinary file whole, or fs.ErrNotExist. A file over max bytes is refused before it is read.
func (r *Root) Read(rel string, max int64) ([]byte, error) {
	full, _, last, err := r.fileOnlyPlain(rel)
	if err != nil {
		return nil, err
	}
	st, err := last.info(full)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, ErrNotFile
	}
	if st.Size() > max {
		return nil, errors.New("that file is bigger than Glossa will read at once")
	}
	return os.ReadFile(full)
}

// fileOnly resolves a path that must name something inside the folder, never the folder itself.
func (r *Root) fileOnly(rel string) (string, error) {
	full, _, _, err := r.fileOnlyPlain(rel)
	return full, err
}

// fileOnlyPlain is fileOnly, and also says whether every folder on the way was already there and an ordinary folder.
func (r *Root) fileOnlyPlain(rel string) (string, bool, lastPart, error) {
	clean, err := CleanRel(rel)
	if err != nil {
		return "", false, lastPart{}, err
	}
	if clean == "" {
		return "", false, lastPart{}, ErrOutside
	}
	return r.resolve(clean)
}

// Create writes a new file all at once, through a temporary file renamed into place, so a reader never sees half
// of it. It makes the folders it needs, and returns fs.ErrExist when anything is already there.
func (r *Root) Create(rel string, data []byte) error {
	full, existed, last, err := r.fileOnlyPlain(rel)
	if err != nil {
		return err
	}
	if _, err := last.info(full); err == nil {
		return fs.ErrExist
	}
	dir := filepath.Dir(full)
	if err := r.makeDirs(dir, rel, existed); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if werr == nil {
		werr = tmp.Sync()
	}
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(name)
		return errors.Join(werr, cerr)
	}
	if err := os.Rename(name, full); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// Replace renames an ordinary file to another name in the folder in one step, replacing an ordinary file already
// there. fs.ErrNotExist when from is missing.
func (r *Root) Replace(from, to string) error {
	pf, _, lastFrom, err := r.fileOnlyPlain(from)
	if err != nil {
		return err
	}
	pt, _, lastTo, err := r.fileOnlyPlain(to)
	if err != nil {
		return err
	}
	st, err := lastFrom.info(pf)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return ErrNotFile
	}
	if st, err := lastTo.info(pt); err == nil && !st.Mode().IsRegular() {
		return ErrNotFile
	}
	return os.Rename(pf, pt)
}

// Remove deletes one ordinary file. A file that is not there is not an error. A link is removed itself, never what it
// points to; a folder is refused (RemoveAll deletes those).
func (r *Root) Remove(rel string) error {
	full, err := r.fileOnly(rel)
	if err != nil {
		return err
	}
	st, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.IsDir() && !IsLink(st) {
		return ErrNotFile
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// RemoveAll deletes a folder and everything in it, and never the chosen folder itself. A link met on the way is removed,
// not followed. A folder that is not there is not an error.
func (r *Root) RemoveAll(rel string) error {
	full, err := r.fileOnly(rel)
	if err != nil {
		return err
	}
	st, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if IsLink(st) || !st.IsDir() {
		return ErrNotFile
	}
	return removeTree(full)
}

func removeTree(dir string) error {
	des, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, de := range des {
		p := filepath.Join(dir, de.Name())
		st, err := os.Lstat(p)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return err
		}
		if st.IsDir() && !IsLink(st) {
			if err := removeTree(p); err != nil {
				return err
			}
			continue
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
