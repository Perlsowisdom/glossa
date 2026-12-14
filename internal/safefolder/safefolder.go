// Package safefolder is the one place that says whether a path is inside a folder the person chose. The
// Obsidian connection and the plugin host's folder permission both go through it. A path is refused when it
// leaves the folder: "..", an absolute path, a drive or stream name, and any folder on the way that is a link
// (a symbolic link, or on Windows a junction) pointing outside it. Opener keeps an opened folder between calls and
// opens it again as soon as the folder at the path is no longer the same ordinary folder. Write never deletes or renames a file; syncops.go
// has the few extra calls a sync plugin gets with the folder:sync permission.
package safefolder

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrOutside means the path leaves the chosen folder.
	ErrOutside = errors.New("that path is outside the chosen folder")
	// ErrLink means a folder on the path is a link, and links are not followed.
	ErrLink = errors.New("a folder on that path is a link, and links are not followed")
	// ErrNotFile means the thing at the path is not an ordinary file (it may be a link).
	ErrNotFile = errors.New("it is not an ordinary file (it may be a link)")
	// ErrNoFolder means no folder is chosen.
	ErrNoFolder = errors.New("no folder is chosen")
)

// Root is a chosen folder, absolute and with links resolved.
type Root struct{ dir string }

// Open checks that path is a folder and returns it as a Root.
func Open(path string) (*Root, error) {
	if strings.TrimSpace(path) == "" {
		return nil, ErrNoFolder
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(real)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, errors.New("that is not a folder")
	}
	return &Root{dir: real}, nil
}

// Dir is the folder, absolute.
func (r *Root) Dir() string { return r.dir }

// ID is a short name for the folder at path (the same folder gives the same ID, however the path is spelled), so a
// plugin can tell when the person chose another one. It does not need the folder to exist.
func ID(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	sum := sha256.Sum256([]byte(abs))
	return hex.EncodeToString(sum[:8])
}

// CanWrite checks that a file can be made in the folder. It makes a temporary file and removes it again, so it leaves
// nothing behind.
func (r *Root) CanWrite() error {
	f, err := os.CreateTemp(r.dir, ".glossa-check-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// IsLink tells whether a file or folder is a link: a symbolic link, or on Windows a junction (which Go
// reports as irregular).
func IsLink(st fs.FileInfo) bool { return st.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 }

// CleanRel turns a path inside the folder into a clean slash-separated one, or says why it cannot be used.
func CleanRel(rel string) (string, error) {
	rel = strings.ReplaceAll(rel, "\\", "/")
	if strings.ContainsRune(rel, 0) || strings.HasPrefix(rel, "/") {
		return "", ErrOutside
	}
	var parts []string
	for _, p := range strings.Split(rel, "/") {
		switch {
		case p == "" || p == ".":
		case p == ".." || strings.Contains(p, ":"):
			return "", ErrOutside
		default:
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "/"), nil
}

// Within tells whether p is root or inside it.
func Within(root, p string) bool {
	r, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	return r == "." || (r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r))
}

// Resolve is the absolute path of rel in the folder. No folder on the way may be a link, and the nearest part
// that exists must really be inside the folder. The last part may be a link: callers look at it themselves.
func (r *Root) Resolve(rel string) (string, error) {
	full, _, _, err := r.resolve(rel)
	return full, err
}

// lastPart is what the walk in resolve saw of the target itself (the last part of the path), so a caller that needs to
// know whether the target is there, and what it is, does not look at it a second time. checked is false when the walk
// did not look at the target (the path names the folder itself); st is nil when the target is not there.
type lastPart struct {
	st      os.FileInfo
	checked bool
}

// info is the target's os.Lstat: what the walk saw, or a fresh look when the walk did not reach the target. A target
// that is not there gives an error that satisfies errors.Is(err, fs.ErrNotExist), as os.Lstat does.
func (l lastPart) info(full string) (os.FileInfo, error) {
	if !l.checked {
		return os.Lstat(full)
	}
	if l.st == nil {
		return nil, &fs.PathError{Op: "lstat", Path: full, Err: fs.ErrNotExist}
	}
	return l.st, nil
}

// resolve is Resolve, and also says whether every folder on the way to the target (down to its parent) was found, and
// was an ordinary folder, and what it saw of the target itself.
//
// Why a walk of that kind may skip the EvalSymlinks probe: the folder (r.dir) is already fully resolved by Open, so it is
// a real path. The walk then looked at each part below it with os.Lstat, which does not follow a link, and refused any
// part that is a symbolic link or, on Windows, a junction or other reparse point Go reports as irregular (IsLink). When
// every part down to the parent exists and is an ordinary folder, no part is a link, so the parent's real path is r.dir
// plus those same names: EvalSymlinks would return what we already have and could not find the parent outside the
// folder. The probe only matters when something on the way is missing (the nearest part that exists is then probed) or
// is not an ordinary folder, so it is kept in exactly those cases. Spelling differences that EvalSymlinks also
// normalises on Windows (case, 8.3 short names) never take a path out of the folder, and Within compares the names we
// built ourselves from r.dir. The walk, like the probe, is a check at one moment: a part swapped for a link right after
// it is not caught by either.
func (r *Root) resolve(rel string) (full string, plain bool, last lastPart, err error) {
	rel, err = CleanRel(rel)
	if err != nil {
		return "", false, last, err
	}
	full = filepath.Join(r.dir, filepath.FromSlash(rel))
	parts := strings.Split(rel, "/")
	cur := r.dir
	plain = true
	for i, p := range parts {
		if p == "" {
			continue
		}
		cur = filepath.Join(cur, p)
		st, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			if i < len(parts)-1 {
				plain = false // a folder on the way is missing
			}
			last = lastPart{checked: true} // this part, or a folder above it, is not there: the target is not
			break
		}
		if err != nil {
			return "", false, last, err
		}
		if i == len(parts)-1 {
			last = lastPart{st: st, checked: true}
		}
		if i < len(parts)-1 {
			if IsLink(st) {
				return "", false, last, ErrLink
			}
			if !st.IsDir() {
				plain = false // something on the way is not a folder
			}
		}
	}
	if plain {
		return full, true, last, nil
	}
	probe := filepath.Dir(full)
	for Within(r.dir, probe) {
		real, err := filepath.EvalSymlinks(probe)
		if err == nil {
			if !Within(r.dir, real) {
				return "", false, last, ErrOutside
			}
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", false, last, err
		}
		next := filepath.Dir(probe)
		if next == probe {
			break
		}
		probe = next
	}
	return full, false, last, nil
}

// Write puts a file in the folder, making the folders it needs. It writes to a temporary file in the same
// folder and renames it over the target, so a file is never left half written, and it refuses to write over
// a link or anything that is not an ordinary file.
func (r *Root) Write(rel string, data []byte) error {
	full, existed, last, err := r.resolve(rel)
	if err != nil {
		return err
	}
	if st, err := last.info(full); err == nil && !st.Mode().IsRegular() {
		return ErrNotFile
	}
	dir := filepath.Dir(full)
	if err := r.makeDirs(dir, rel, existed); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".glossa-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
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

// makeDirs makes the folders a file needs and then checks them again, so a folder swapped for a link while they were
// being made is caught. When every folder on the way already existed as an ordinary folder (existed), nothing was made and
// the walk in resolve is the whole check; when some were made here, the real path of the folder is checked too.
func (r *Root) makeDirs(dir, rel string, existed bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if _, _, _, err := r.resolve(rel); err != nil { // the folders exist now: check them again
		return err
	}
	if existed {
		return nil
	}
	if real, err := filepath.EvalSymlinks(dir); err != nil || !Within(r.dir, real) {
		return ErrOutside
	}
	return nil
}
