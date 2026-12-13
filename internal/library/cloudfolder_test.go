package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/cloudfolder"
)

// A library folder inside a cloud folder is an ordinary library folder: it is added and scanned like any other, and
// cloud.check names the service and gives its tip for the folder.
func TestALibraryFolderInsideACloudFolderWorks(t *testing.T) {
	r, env := setup(t)
	dir := filepath.Join(t.TempDir(), "My Drive", "Books")
	books(t, dir)
	_, res := addAndScan(t, r, env, dir)
	if res.Added != 6 || len(res.Errors) != 0 {
		t.Fatalf("scan in a cloud folder: %+v", res)
	}
	got := cloudfolder.CheckIn(cloudfolder.SystemEnv(), dir)
	if !got.Cloud || got.Service != "google-drive" || got.Tip == "" {
		t.Fatalf("the tip: %+v", got)
	}
}

// A book the cloud app has not downloaded is reported with plain words and left out of the scan; it is not read, and it
// is not taken for a deleted book.
func TestAnOnlineOnlyBookIsReportedAndNotRemoved(t *testing.T) {
	r, env := setup(t)
	dir := t.TempDir()
	books(t, dir)
	f, _ := addAndScan(t, r, env, dir)
	old := placeholderCheck
	defer func() { placeholderCheck = old }()
	placeholderCheck = func(p string) error {
		if filepath.Base(p) == "pilgrim.txt" {
			return &cloudfolder.OnlineOnlyError{Path: p}
		}
		return nil
	}
	if err := os.WriteFile(filepath.Join(dir, "pilgrim.txt"), []byte("Title: Changed\n\nText"), 0o644); err != nil {
		t.Fatal(err)
	}
	var res ScanResult
	must(t, r, env, "library.scan", obj{"folder_id": f.ID, "verify": true}, &res)
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Error, "only in the cloud") || res.Removed != 0 {
		t.Fatalf("scan: %+v", res)
	}
}
