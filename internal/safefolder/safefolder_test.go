package safefolder

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func linkDir(t *testing.T, root, rel, target string) {
	t.Helper()
	link := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err == nil {
		return
	}
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err == nil {
			return
		} else {
			t.Skipf("cannot make a junction: %v %s", err, out)
		}
	}
	t.Skip("cannot make a link here")
}

func TestPathsThatLeaveTheFolderAreRefused(t *testing.T) {
	r, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"../x", "a/../../x", "/etc/passwd", "\\\\server\\share\\x", "C:/x", "a/b:stream", "a\x00b"} {
		if _, err := r.Resolve(p); !errors.Is(err, ErrOutside) {
			t.Errorf("%q: %v", p, err)
		}
	}
	for _, p := range []string{"a.md", "a/b/c.md", "./a.md", "a//b.md"} {
		if _, err := r.Resolve(p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
}

func TestALinkedFolderIsNotFollowed(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	linkDir(t, root, "Linked", outside)
	r, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Write("Linked/x.md", []byte("no")); err == nil {
		t.Fatal("wrote through a link")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatal("something was written outside:", entries)
	}
}

func TestWriteIsAtomicAndStaysInside(t *testing.T) {
	root := t.TempDir()
	r, _ := Open(root)
	if err := r.Write("sub/one.md", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := r.Write("sub/one.md", []byte("hello again")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "sub", "one.md"))
	if string(b) != "hello again" {
		t.Fatal(string(b))
	}
	entries, _ := os.ReadDir(filepath.Join(root, "sub"))
	if len(entries) != 1 {
		t.Fatal("a temporary file was left:", entries)
	}
}

func TestOpenNeedsAFolder(t *testing.T) {
	if _, err := Open(""); !errors.Is(err, ErrNoFolder) {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "file")
	os.WriteFile(f, []byte("x"), 0o644)
	if _, err := Open(f); err == nil {
		t.Fatal("a file was accepted as a folder")
	}
}
