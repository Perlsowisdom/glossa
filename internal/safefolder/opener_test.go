package safefolder

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenerReusesTheFolderWhileItIsTheSame(t *testing.T) {
	dir := t.TempDir()
	var o Opener
	a, err := o.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := o.Open(dir)
	if err != nil || a != b {
		t.Fatalf("the folder was opened again: %p %p %v", a, b, err)
	}
	if err := a.Write("x/y.md", []byte("hi")); err != nil {
		t.Fatal(err)
	}
	if c, _ := o.Open(dir); c != a {
		t.Fatal("a write made the folder look changed")
	}
	if _, err := o.Open(""); !errors.Is(err, ErrNoFolder) {
		t.Fatalf("no folder = %v", err)
	}
	if d, err := o.Open(dir); err != nil || d == a {
		t.Fatalf("after no folder was chosen the old Root was still used: %v", err)
	}
}

func TestOpenerNoticesAnotherPath(t *testing.T) {
	one, two := t.TempDir(), t.TempDir()
	var o Opener
	a, _ := o.Open(one)
	b, err := o.Open(two)
	if err != nil || a == b || b.Dir() == a.Dir() {
		t.Fatalf("another path gave the same folder: %v", err)
	}
}

// A folder that is swapped for another one at the same path must not go on being used.
func TestOpenerNoticesTheFolderSwappedForAnotherFolder(t *testing.T) {
	parent := t.TempDir()
	chosen := filepath.Join(parent, "chosen")
	if err := os.Mkdir(chosen, 0o755); err != nil {
		t.Fatal(err)
	}
	var o Opener
	a, err := o.Open(chosen)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(chosen, filepath.Join(parent, "moved")); err != nil {
		t.Skip("cannot move the folder here:", err)
	}
	if err := os.Mkdir(chosen, 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := o.Open(chosen)
	if err != nil {
		t.Fatal(err)
	}
	if b == a {
		t.Fatal("the old folder was used after another took its place")
	}
	if err := b.Write("new.md", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(chosen, "new.md")); err != nil {
		t.Fatal("the write did not go to the folder now at the path:", err)
	}
	if _, err := os.Stat(filepath.Join(parent, "moved", "new.md")); err == nil {
		t.Fatal("the write went to the folder that was moved away")
	}
}

func TestOpenerNoticesTheFolderGone(t *testing.T) {
	parent := t.TempDir()
	chosen := filepath.Join(parent, "chosen")
	os.Mkdir(chosen, 0o755)
	var o Opener
	if _, err := o.Open(chosen); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(chosen); err != nil {
		t.Skip(err)
	}
	if _, err := o.Open(chosen); err == nil {
		t.Fatal("a folder that is gone was still opened")
	}
}

// A folder swapped for a link: the link is not the cached folder, so the folder is opened afresh with every check, and the
// old Root (and the old folder's files) is not used. A link is never kept, so the next call looks again.
func TestOpenerNoticesTheFolderSwappedForALink(t *testing.T) {
	parent := t.TempDir()
	other := t.TempDir()
	chosen := filepath.Join(parent, "chosen")
	os.Mkdir(chosen, 0o755)
	var o Opener
	a, err := o.Open(chosen)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(chosen, filepath.Join(parent, "moved")); err != nil {
		t.Skip("cannot move the folder here:", err)
	}
	linkDir(t, parent, "chosen", other)
	b, err := o.Open(chosen)
	if err != nil {
		t.Fatal(err) // the person's own choice may be a link; it is then resolved in full
	}
	if b == a {
		t.Fatal("the old folder was used after a link took its place")
	}
	// (What Open makes of a link differs by system, a junction being kept as it is on Windows; either way it is the
	// person's own chosen path, and it is the link's target that is written to, never the old folder.)
	if err := b.Write("new.md", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(other, "new.md")); err != nil {
		t.Fatal("the write did not go where the chosen path now leads:", err)
	}
	if c, _ := o.Open(chosen); c == b {
		t.Fatal("a link was kept between calls")
	}
	// the old Root is not touched: nothing was written to the moved folder
	if entries, _ := os.ReadDir(filepath.Join(parent, "moved")); len(entries) != 0 {
		t.Fatal("something was written to the old folder")
	}
}

// A link (or on Windows a junction) put inside the folder after it was opened and cached is still refused, by every call.
func TestAJunctionOrLinkInsideAnOpenedFolderIsRefused(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	var o Opener
	r, err := o.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Create("Sub/ok.txt", []byte("ok")); err != nil { // a folder that exists and is checked
		t.Fatal(err)
	}
	linkDir(t, root, "Linked", outside)
	linkDir(t, root, "Sub/Deeper", outside)
	r2, err := o.Open(root)
	if err != nil || r2 != r {
		t.Fatalf("the folder should still be the cached one: %v", err)
	}
	for _, p := range []string{"Linked/secret.txt", "Linked/new.txt", "Sub/Deeper/secret.txt", "Sub/Deeper/new/x.txt"} {
		if _, err := r.Resolve(p); !errors.Is(err, ErrLink) {
			t.Errorf("Resolve %q = %v", p, err)
		}
		if _, err := r.Read(p, 100); !errors.Is(err, ErrLink) {
			t.Errorf("Read %q = %v", p, err)
		}
		if err := r.Create(p, []byte("x")); !errors.Is(err, ErrLink) {
			t.Errorf("Create %q = %v", p, err)
		}
		if err := r.Write(p, []byte("x")); !errors.Is(err, ErrLink) {
			t.Errorf("Write %q = %v", p, err)
		}
	}
	if _, err := r.List("Linked"); !errors.Is(err, ErrLink) {
		t.Errorf("List of a link = %v", err)
	}
	if err := r.RemoveAll("Linked/secret.txt"); !errors.Is(err, ErrLink) {
		t.Errorf("RemoveAll through a link = %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(outside, "secret.txt")); err != nil || string(b) != "secret" {
		t.Fatal("a file outside was changed:", err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 1 {
		t.Fatal("something was made outside:", entries)
	}
}

// The folders on the way that were just made by Create/Write are checked too (the path that keeps the real-path check).
func TestAFolderMadeByWriteIsInside(t *testing.T) {
	root := t.TempDir()
	r, _ := Open(root)
	if err := r.Write("a/b/c.md", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := r.Create("d/e/f.md", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "d", "e", "f.md")); err != nil {
		t.Fatal(err)
	}
}
