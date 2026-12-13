package plugin

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// The plugin host keeps the chosen folder between calls; a folder swapped for another one at the same path is noticed on the
// next call, and what was written before is not seen in (or written to) the wrong place.
func TestTheChosenFolderSwappedBetweenCallsIsNoticed(t *testing.T) {
	ctx := context.Background()
	parent := t.TempDir()
	chosen := filepath.Join(parent, "chosen")
	if err := os.Mkdir(chosen, 0o755); err != nil {
		t.Fatal(err)
	}
	tr := NewSyncTransport(foldersyncRuntime(t, chosen))
	if err := tr.Create(ctx, "dev/one.chg", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Read(ctx, "dev/one.chg"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(chosen, filepath.Join(parent, "moved")); err != nil {
		t.Skip("cannot move the folder here:", err)
	}
	if err := os.Mkdir(chosen, 0o755); err != nil {
		t.Fatal(err)
	}
	if es, err := tr.List(ctx, "dev"); err != nil || len(es) != 0 {
		t.Fatalf("the old folder's files were listed: %v, %v", es, err)
	}
	if err := tr.Create(ctx, "dev/two.chg", []byte("y")); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(filepath.Join(parent, "moved", "Glossa Sync", "dev")); len(entries) != 1 {
		t.Fatalf("something was written to the folder that was moved away: %v", entries)
	}
	if err := os.RemoveAll(chosen); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Read(ctx, "dev/two.chg"); err == nil {
		t.Fatal("a folder that is gone was still read")
	}
}
