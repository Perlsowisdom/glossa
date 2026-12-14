package plugin

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"

	"github.com/dop251/goja"

	"github.com/Perlsowisdom/glossa/internal/cloudfolder"
	"github.com/Perlsowisdom/glossa/internal/safefolder"
)

// glossa.syncFolder is what the folder:sync permission gives a sync plugin (ADR 0017): the encrypted sync files in the one
// folder the person chose, and nothing else. It can make a file that is not there yet, replace one by renaming over it, read
// one, list a folder and delete a file or a folder, all through the safefolder rules (nothing outside the folder, no
// link followed). Every path is below the chosen folder.
//
// The bytes of a file never become a JavaScript string. A file read is held by Glossa and the plugin gets a handle to it
// ({handle, size}); a file to make is given to the plugin the same way. The plugin passes handles on and cannot look inside
// them, which is also all a sync plugin ever needs of the contents: they are encrypted. A 64 MB piece of a book therefore
// costs no more memory than it does when the folder is read directly (the one copy Glossa holds), where a base64 string in
// JavaScript would hold it about four times over.

// Error codes a sync plugin's calls can fail with (the error's `code` property), and the ones a plugin throws for Glossa.
const (
	CodeNotExist      = "not_exist"
	CodeExists        = "exists"
	CodeFolderMissing = "folder_missing"
	CodeDiskFull      = "disk_full"
	CodeOnlineOnly    = "online_only" // a file the cloud app has not downloaded yet
)

// codedError is an error a plugin can tell apart by its code.
type codedError struct {
	code  string
	msg   string
	err   error
	plain bool // the message is worded for the person: the plugin may show it as it is
}

func (e *codedError) Error() string { return e.msg }
func (e *codedError) Unwrap() error { return e.err }

// Limits on what a plugin holds at once. A blob piece is at most 64 MB (and 4 MB unless a test says otherwise).
const (
	maxHeldFile    = 96 << 20  // one file read or made through a handle
	maxHeldBytes   = 256 << 20 // everything held at once
	maxHeldHandles = 8
)

// held is the bytes Glossa holds for one sync plugin's runtime while a call is going on.
type held struct {
	mu    sync.Mutex
	items map[string][]byte
	total int64
	seq   int
}

func (h *held) put(b []byte) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if int64(len(b)) > maxHeldFile || h.total+int64(len(b)) > maxHeldBytes || len(h.items) >= maxHeldHandles {
		return "", errors.New("the plugin holds too much data at once")
	}
	if h.items == nil {
		h.items = map[string][]byte{}
	}
	h.seq++
	id := "b" + strconv.Itoa(h.seq)
	h.items[id] = b
	h.total += int64(len(b))
	return id, nil
}

func (h *held) get(id string) ([]byte, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	b, ok := h.items[id]
	return b, ok
}

func (h *held) drop(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.total -= int64(len(h.items[id]))
	delete(h.items, id)
}

func (h *held) clear() {
	h.mu.Lock()
	h.items, h.total = nil, 0
	h.mu.Unlock()
}

// Bytes is a file's contents as a plugin sees them: only a handle and the size.
type Bytes struct {
	Handle string `json:"handle"`
	Size   int    `json:"size"`
}

// Hold keeps bytes for the plugin and returns what it is given in their place. Glossa's own code uses it to hand a file to a
// sync plugin's create().
func (r *Runtime) Hold(b []byte) (Bytes, error) {
	id, err := r.held.put(b)
	return Bytes{Handle: id, Size: len(b)}, err
}

// Take returns the bytes behind a handle a plugin returned (for example from read()).
func (r *Runtime) Take(h Bytes) ([]byte, error) {
	b, ok := r.held.get(h.Handle)
	if !ok {
		return nil, errors.New("the plugin returned data Glossa does not hold")
	}
	return b, nil
}

// ReleaseHeld lets go of everything held. A caller that makes calls one at a time does it after each.
func (r *Runtime) ReleaseHeld() { r.held.clear() }

func (r *Runtime) argBytes(call goja.FunctionCall, i int) []byte {
	return r.heldBytes(r.argMap(call, i))
}

// heldBytes reads the data a handle ({handle, size}) stands for.
func (r *Runtime) heldBytes(m map[string]any) []byte {
	b, ok := r.held.get(str(m["handle"]))
	if !ok {
		r.throw("that is not data Glossa gave this plugin")
	}
	return b
}

// syncRoot opens the chosen folder. A folder that is not chosen, or not there, is "folder_missing": a USB drive that is
// unplugged, or a cloud folder that has not come back yet.
func (r *Runtime) syncRoot(ctx context.Context) (*safefolder.Root, error) {
	missing := func(why string) error {
		return &codedError{code: CodeFolderMissing, msg: "The sync folder can't be found. " + why}
	}
	if r.svc.Folder == nil {
		return nil, missing("Choose one in this plugin's settings.")
	}
	p, err := r.svc.Folder.Path(ctx, r.m.ID)
	if err != nil {
		return nil, err
	}
	root, err := r.folder.Open(p)
	if err != nil {
		return nil, missing("Check that it is still there and that your sync service is running.")
	}
	return root, nil
}

// placeholderCheck is cloudfolder.Check; a test swaps it, because a real placeholder needs a cloud app.
var placeholderCheck = cloudfolder.Check

// onlineOnlyFile refuses a file the person's cloud app has not downloaded, with the plain words for what to do. It looks
// at the file's attributes or name only, so it never starts a download.
func onlineOnlyFile(root *safefolder.Root, name string) error {
	clean, err := safefolder.CleanRel(name)
	if err != nil || clean == "" {
		return nil // the read itself says what is wrong with the name
	}
	if cerr := placeholderCheck(filepath.Join(root.Dir(), filepath.FromSlash(clean))); cerr != nil {
		return &codedError{code: CodeOnlineOnly, msg: cerr.Error(), err: cerr}
	}
	return nil
}

// syncError gives a file error the code a sync plugin and Glossa's sync act on.
func syncError(err error) error {
	var errno syscall.Errno
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return &codedError{code: CodeNotExist, msg: "There is no such file.", err: err}
	case errors.Is(err, fs.ErrExist):
		return &codedError{code: CodeExists, msg: "That file is already there.", err: err}
	case errors.As(err, &errno) && (errno == syscall.ENOSPC || isWindowsDiskFull(errno)):
		return &codedError{code: CodeDiskFull, msg: "The disk is full.", err: err}
	}
	return err
}

func (r *Runtime) installSyncFolder(g *goja.Object) {
	vm := r.vm
	o := vm.NewObject()
	set := func(name string, fn func(call goja.FunctionCall) goja.Value) { _ = o.Set(name, fn) }
	set("info", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolderSync)
		return r.async(func(ctx context.Context) (any, error) { return r.folderInfo(ctx) })
	})
	set("list", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolderSync)
		dir := ""
		if v := call.Argument(0); !goja.IsUndefined(v) && !goja.IsNull(v) {
			dir = v.String()
		}
		return r.async(func(ctx context.Context) (any, error) {
			root, err := r.syncRoot(ctx)
			if err != nil {
				return nil, err
			}
			es, err := root.List(dir)
			if err != nil {
				return nil, syncError(err)
			}
			out := make([]map[string]any, 0, len(es))
			for _, e := range es {
				out = append(out, map[string]any{"name": e.Name, "dir": e.Dir, "size": e.Size})
			}
			return out, nil
		})
	})
	set("read", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolderSync)
		name := r.argString(call, 0, "The file name")
		return r.async(func(ctx context.Context) (any, error) {
			root, err := r.syncRoot(ctx)
			if err != nil {
				return nil, err
			}
			if err := onlineOnlyFile(root, name); err != nil {
				return nil, err
			}
			b, err := root.Read(name, maxHeldFile)
			if err != nil {
				return nil, syncError(err)
			}
			return r.Hold(b)
		})
	})
	set("create", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolderSync)
		name, data := r.argString(call, 0, "The file name"), r.argBytes(call, 1)
		return r.async(func(ctx context.Context) (any, error) {
			root, err := r.syncRoot(ctx)
			if err != nil {
				return nil, err
			}
			return nil, syncError(root.Create(name, data))
		})
	})
	set("replace", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolderSync)
		from, to := r.argString(call, 0, "The file to rename"), r.argString(call, 1, "The new name")
		return r.async(func(ctx context.Context) (any, error) {
			root, err := r.syncRoot(ctx)
			if err != nil {
				return nil, err
			}
			return nil, syncError(root.Replace(from, to))
		})
	})
	set("remove", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolderSync)
		name := r.argString(call, 0, "The file name")
		return r.async(func(ctx context.Context) (any, error) {
			root, err := r.syncRoot(ctx)
			if err != nil {
				return nil, err
			}
			return nil, syncError(root.Remove(name))
		})
	})
	set("removeAll", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolderSync)
		dir := r.argString(call, 0, "The folder")
		return r.async(func(ctx context.Context) (any, error) {
			root, err := r.syncRoot(ctx)
			if err != nil {
				return nil, err
			}
			return nil, syncError(root.RemoveAll(dir))
		})
	})
	_ = g.Set("syncFolder", o)
}

// errorValue turns an error into the JavaScript error a rejected promise carries, with its code when it has one.
func (r *Runtime) errorValue(err error) *goja.Object {
	o := r.vm.NewGoError(errors.New(capital(err.Error())))
	var ce *codedError
	if errors.As(err, &ce) {
		_ = o.Set("code", ce.code)
		if ce.plain {
			_ = o.Set("plain", true)
		}
	}
	return o
}

// errCode reads the `code` a thrown error carries.
func errCode(v goja.Value) string {
	o, ok := v.(*goja.Object)
	if !ok {
		return ""
	}
	c := o.Get("code")
	if c == nil || goja.IsUndefined(c) || goja.IsNull(c) {
		return ""
	}
	if _, isStr := c.Export().(string); !isStr {
		return ""
	}
	return c.String()
}
