package safefolder

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestSyncOpsKeepToTheFolder(t *testing.T) {
	dir := t.TempDir()
	r, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Create("a/b/one", []byte("1")); err != nil {
		t.Fatal(err)
	}
	if err := r.Create("a/b/one", []byte("2")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("create over a file = %v", err)
	}
	if b, err := r.Read("a/b/one", 10); err != nil || string(b) != "1" {
		t.Fatalf("read = %q %v", b, err)
	}
	if _, err := r.Read("a/b/one", 0); err == nil {
		t.Fatal("read past the limit")
	}
	if _, err := r.Read("a/b/none", 10); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("read missing = %v", err)
	}
	if err := r.Create("a/b/two", []byte("22")); err != nil {
		t.Fatal(err)
	}
	if err := r.Replace("a/b/two", "a/b/one"); err != nil {
		t.Fatal(err)
	}
	if b, _ := r.Read("a/b/one", 10); string(b) != "22" {
		t.Fatalf("replaced = %q", b)
	}
	if err := r.Replace("a/b/two", "a/b/three"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("replace missing = %v", err)
	}
	es, err := r.List("a/b")
	if err != nil || len(es) != 1 || es[0].Name != "one" || es[0].Size != 2 {
		t.Fatalf("list = %v %v (a temporary file left behind?)", es, err)
	}
	if es, err := r.List("nothing"); err != nil || len(es) != 0 {
		t.Fatalf("list of a missing folder = %v %v", es, err)
	}
	for name, call := range map[string]func() error{
		"create":       func() error { return r.Create("../x", nil) },
		"create up":    func() error { return r.Create("a/../../x", nil) },
		"create /":     func() error { return r.Create("/x", nil) },
		"create .":     func() error { return r.Create("", nil) },
		"replace":      func() error { return r.Replace("a/b/one", "../x") },
		"remove":       func() error { return r.Remove("../x") },
		"remove .":     func() error { return r.Remove("") },
		"removeAll":    func() error { return r.RemoveAll("") },
		"removeAll up": func() error { return r.RemoveAll("a/../..") },
		"read":         func() error { _, err := r.Read("../x", 10); return err },
		"list":         func() error { _, err := r.List("../"); return err },
	} {
		if err := call(); !errors.Is(err, ErrOutside) {
			t.Errorf("%s = %v, want outside", name, err)
		}
	}
	if err := r.Remove("a/b"); !errors.Is(err, ErrNotFile) {
		t.Fatalf("remove of a folder = %v", err)
	}
	if err := r.Remove("a/b/gone"); err != nil {
		t.Fatalf("remove of a missing file = %v", err)
	}
	if err := r.Remove("a/b/one"); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveAll("a"); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveAll("a"); err != nil {
		t.Fatalf("remove a missing folder = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a")); !os.IsNotExist(err) {
		t.Fatal("folder still there")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("the chosen folder itself went")
	}
}

func TestSyncOpsNeverFollowALink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "keep"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDir(t, root, "Linked", outside)
	r, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"create":    func() error { return r.Create("Linked/x", []byte("no")) },
		"replace":   func() error { return r.Replace("Linked/keep", "Linked/y") },
		"remove":    func() error { return r.Remove("Linked/keep") },
		"removeAll": func() error { return r.RemoveAll("Linked/sub") },
		"read":      func() error { _, err := r.Read("Linked/keep", 10); return err },
		"list":      func() error { _, err := r.List("Linked"); return err },
	} {
		if err := call(); err == nil {
			t.Errorf("%s went through a link", name)
		}
	}
	// A link that is the folder to delete is refused, and what it points to stays.
	if err := r.RemoveAll("Linked"); err == nil {
		t.Error("removed a linked folder")
	}
	if b, err := os.ReadFile(filepath.Join(outside, "keep")); err != nil || string(b) != "mine" {
		t.Fatalf("a file outside was touched: %q %v", b, err)
	}
	// A link inside a folder being removed is taken away without following it.
	if err := os.MkdirAll(filepath.Join(root, "tree"), 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir(t, root, "tree/inner", outside)
	if err := r.RemoveAll("tree"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(outside, "keep")); err != nil || string(b) != "mine" {
		t.Fatalf("removing a folder followed a link: %q %v", b, err)
	}
}
