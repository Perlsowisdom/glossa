package safefolder

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Opener keeps the Root of the chosen folder between calls, so a plugin that makes hundreds of calls does not resolve the
// whole folder path (Open's EvalSymlinks) on each one. It is safe for use by several goroutines.
//
// What is kept is the Root and the identity (os.FileInfo) of two things: the chosen path as given, and the real folder
// Open resolved it to. Every call to Open first looks at both again with os.Lstat, which does not follow a link, and
// reuses the Root only when each is still an ordinary folder (not a symbolic link, not a junction) and os.SameFile says
// it is the very folder that was opened. Anything else (the folder swapped for a link or for another folder, renamed,
// gone, or the person choosing another path) opens the folder afresh, with all of Open's checks, and the old Root is
// dropped. A chosen path that is itself a link is never kept: it is opened in full every time.
type Opener struct {
	mu   sync.Mutex
	path string // the chosen path, made absolute
	root *Root
	abs  os.FileInfo // what path was when opened
	real os.FileInfo // what root.dir was when opened
}

// Open is safefolder.Open for path, reusing the Root of the last call when it is still the same folder.
func (o *Opener) Open(path string) (*Root, error) {
	if strings.TrimSpace(path) == "" {
		o.forget()
		return nil, ErrNoFolder
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.root != nil && o.path == abs && o.unchanged() {
		return o.root, nil
	}
	o.root = nil
	root, err := Open(abs)
	if err != nil {
		return nil, err
	}
	ai, err1 := os.Lstat(abs)
	ri, err2 := os.Lstat(root.dir)
	if err1 == nil && err2 == nil && plainFolder(ai) && plainFolder(ri) && pin(ai) && pin(ri) {
		o.path, o.root, o.abs, o.real = abs, root, ai, ri
	}
	return root, nil
}

func (o *Opener) forget() {
	o.mu.Lock()
	o.root = nil
	o.mu.Unlock()
}

// unchanged says whether the chosen path and the real folder are still the ordinary folders that were opened.
func (o *Opener) unchanged() bool {
	ai, err := os.Lstat(o.path)
	if err != nil || !plainFolder(ai) || !os.SameFile(ai, o.abs) {
		return false
	}
	if o.root.dir == o.path {
		// The chosen path is already the real folder: the one look at it above is the look at both.
		return os.SameFile(ai, o.real)
	}
	ri, err := os.Lstat(o.root.dir)
	return err == nil && plainFolder(ri) && os.SameFile(ri, o.real)
}

// pin makes the FileInfo read the folder's identity now. On Windows the identity (volume and file index) is read lazily,
// from the path, the first time os.SameFile needs it; a FileInfo kept without doing this would take on the identity of
// whatever is at the path later, and a swapped folder would look the same.
func pin(st os.FileInfo) bool { return os.SameFile(st, st) }

func plainFolder(st os.FileInfo) bool { return st.IsDir() && !IsLink(st) }
