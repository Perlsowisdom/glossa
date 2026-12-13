package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/cloudfolder"
)

// A sync file the cloud app has not downloaded is refused with plain words, and is never read (reading would start the
// download). The other files in the same folder are read as usual.
func TestSyncReadOfAnOnlineOnlyFileSaysSoAndReadsNothing(t *testing.T) {
	ctx := context.Background()
	chosen := t.TempDir()
	tr := NewSyncTransport(foldersyncRuntime(t, chosen))
	for _, n := range []string{"dev/a.chg", "dev/b.chg"} {
		if err := tr.Create(ctx, n, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	old := placeholderCheck
	defer func() { placeholderCheck = old }()
	var asked []string
	placeholderCheck = func(p string) error {
		asked = append(asked, filepath.Base(p))
		if filepath.Base(p) == "a.chg" {
			return &cloudfolder.OnlineOnlyError{Path: p}
		}
		return nil
	}
	_, err := tr.Read(ctx, "dev/a.chg")
	if err == nil || !strings.Contains(err.Error(), "This file is only in the cloud. Choose 'Always keep on this device'") {
		t.Fatalf("the error: %v", err)
	}
	if b, err := tr.Read(ctx, "dev/b.chg"); err != nil || len(b) != 1 {
		t.Fatalf("a file that is here: %v, %v", b, err)
	}
	if len(asked) != 2 {
		t.Fatalf("asked about %v", asked)
	}
}

// folder.info says which cloud service holds the chosen folder, and gives its tip; a plain folder says nothing.
func TestFolderInfoNamesTheCloudServiceHoldingTheFolder(t *testing.T) {
	g := newRig(t)
	r := g.run(t, withPerms("folder"), `glossa.register({ async go() { return await glossa.folder.info(); } });`)
	read := func() map[string]any {
		out, err := call(t, r, "go", nil)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		_ = json.Unmarshal([]byte(out), &m)
		return m
	}
	if m := read(); m["cloud"] != "" || m["cloudTip"] != "" {
		t.Fatalf("an ordinary folder: %v", m)
	}
	cloud := filepath.Join(t.TempDir(), "My Drive", "Sync")
	if err := os.MkdirAll(cloud, 0o755); err != nil {
		t.Fatal(err)
	}
	g.svc.Folder = fixedFolder(cloud)
	m := read()
	if m["cloud"] != "Google Drive" || !strings.Contains(m["cloudTip"].(string), "Google Drive") {
		t.Fatalf("a folder in Google Drive: %v", m)
	}
}
