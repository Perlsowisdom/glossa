package plugin

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// holdOpen opens a file the way another program might: shared for reading only, so Windows refuses to delete it.
func holdOpen(t *testing.T, path string) syscall.Handle {
	t.Helper()
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestRemovingAPluginFolderWaitsForAFileSomeoneHasOpen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "readwise")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "plugin.json")
	if err := os.WriteFile(f, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h := holdOpen(t, f)
	if err := os.RemoveAll(dir); err == nil || !fileInUse(err) {
		t.Fatalf("a plain delete should meet the open file: %v", err)
	}
	go func() { time.Sleep(300 * time.Millisecond); syscall.CloseHandle(h) }()
	if err := removeDir(dir); err != nil {
		t.Fatalf("removeDir: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the folder is still there: %v", err)
	}
}

func TestRemovingAPluginFolderGivesUpWhenTheFileStaysOpen(t *testing.T) {
	defer func(d time.Duration) { removeDirFor = d }(removeDirFor)
	removeDirFor = 200 * time.Millisecond
	dir := filepath.Join(t.TempDir(), "calibre")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "install.json")
	if err := os.WriteFile(f, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h := holdOpen(t, f)
	defer syscall.CloseHandle(h)
	start := time.Now()
	if err := removeDir(dir); err == nil || !fileInUse(err) {
		t.Fatalf("removeDir should fail with the in-use error: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("removeDir kept trying for %v", time.Since(start))
	}
}
