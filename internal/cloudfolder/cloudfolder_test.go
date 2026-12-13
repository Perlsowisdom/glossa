package cloudfolder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fake(goos, home string, env map[string]string, files map[string]string) Env {
	return Env{
		OS: goos, Home: home,
		Getenv: func(k string) string { return env[k] },
		ReadFile: func(p string) ([]byte, error) {
			if s, ok := files[strings.ReplaceAll(p, "\\", "/")]; ok {
				return []byte(s), nil
			}
			return nil, os.ErrNotExist
		},
	}
}

func TestDetectOnEachSystem(t *testing.T) {
	win := fake("windows", `C:\Users\ann`, map[string]string{
		"OneDrive": `D:\Cloud\OneDrive`, "APPDATA": `C:\Users\ann\AppData\Roaming`,
	}, map[string]string{
		"C:/Users/ann/AppData/Roaming/Dropbox/info.json": `{"personal":{"path":"E:\\Dropbox","host":1},"business":{"path":"E:\\Dropbox (Work)"}}`,
	})
	mac := fake("darwin", "/Users/ann", nil, map[string]string{
		"/Users/ann/.dropbox/info.json": `{"personal":{"path":"/Volumes/Big/Dropbox"}}`,
	})
	lin := fake("linux", "/home/ann", nil, map[string]string{
		"/home/ann/.dropbox/info.json": `{"personal":{"path":"/data/Dropbox"}}`,
	})
	cases := []struct {
		env  Env
		path string
		want Service // "" means not a cloud folder
	}{
		{win, `D:\Cloud\OneDrive\Glossa`, OneDrive},
		{win, `d:\cloud\onedrive`, OneDrive},
		{win, `C:\Users\ann\OneDrive - Church\Books`, OneDrive},
		{win, `C:\Users\ann\iCloudDrive\Glossa Sync`, ICloud},
		{win, `G:\My Drive\Glossa`, GoogleDrive},
		{win, `H:\Shared drives\Team\Books`, GoogleDrive},
		{win, `E:\Dropbox (Work)\Books`, Dropbox},
		{win, `E:\Dropbox`, Dropbox},
		{win, `C:\Users\ann\Documents\Books`, ""},
		{win, `D:\Cloud\OneDriveBackup`, ""},
		{mac, "/Users/ann/Library/Mobile Documents/com~apple~CloudDocs/Glossa", ICloud},
		{mac, "/Users/ann/Library/CloudStorage/GoogleDrive-ann@example.org/My Drive/Books", GoogleDrive},
		{mac, "/Users/ann/Library/CloudStorage/OneDrive-Personal/Glossa", OneDrive},
		{mac, "/Users/ann/Library/CloudStorage/Dropbox/Glossa", Dropbox},
		{mac, "/Volumes/Big/Dropbox/Books", Dropbox},
		{mac, "/Users/ann/Documents/Books", ""},
		{lin, "/data/Dropbox/Glossa", Dropbox},
		{lin, "/home/ann/Dropbox/Glossa", Dropbox},
		{lin, "/home/ann/OneDrive/Glossa", OneDrive},
		{lin, "/mnt/gdrive/My Drive/Books", GoogleDrive},
		{lin, "/home/ann/books", ""},
		{lin, "/home/ann/onedrive-notes", ""}, // not the OneDrive folder: Linux names are case-sensitive
		{lin, "", ""},
	}
	for _, c := range cases {
		got, ok := c.env.Detect(c.path)
		if ok != (c.want != "") || got.Service != c.want {
			t.Errorf("%s %q: got %v (%v), want %q", c.env.OS, c.path, got.Service, ok, c.want)
			continue
		}
		if ok && (got.Name == "" || got.Tip == "" || strings.Contains(got.Tip, "\n")) {
			t.Errorf("%q: name %q, tip %q", c.path, got.Name, got.Tip)
		}
	}
}

func TestEachSystemGetsItsOwnICloudTip(t *testing.T) {
	w, _ := fake("windows", `C:\Users\a`, nil, nil).Detect(`C:\Users\a\iCloudDrive\x`)
	m, _ := fake("darwin", "/Users/a", nil, nil).Detect("/Users/a/Library/Mobile Documents/x")
	if !strings.Contains(w.Tip, "iCloud for Windows") || !strings.Contains(w.Tip, "Always keep on this device") {
		t.Errorf("windows: %q", w.Tip)
	}
	if !strings.Contains(m.Tip, "Download Now") || strings.Contains(m.Tip, "Windows") {
		t.Errorf("mac: %q", m.Tip)
	}
}

func TestACorruptDropboxInfoFileIsIgnored(t *testing.T) {
	e := fake("linux", "/home/a", nil, map[string]string{"/home/a/.dropbox/info.json": "not json"})
	if _, ok := e.Detect("/data/Dropbox/x"); ok {
		t.Fatal("found Dropbox in a corrupt file")
	}
}

func TestWindowsPlaceholderAttributes(t *testing.T) {
	for _, a := range []uint32{attrOffline, attrRecallOnOpen, attrRecallOnDataAcc, attrRecallOnDataAcc | 0x20} {
		if !isPlaceholderAttr(a) {
			t.Errorf("%#x should be a placeholder", a)
		}
	}
	for _, a := range []uint32{0, 0x20, 0x1 | 0x20, 0x400 /* reparse point alone */, 0x80000 /* pinned */} {
		if isPlaceholderAttr(a) {
			t.Errorf("%#x should not be a placeholder", a)
		}
	}
}

func TestICloudStandInNames(t *testing.T) {
	if ICloudStubFor("Book.epub") != ".Book.epub.icloud" || !IsICloudStub(".Book.epub.icloud") {
		t.Fatal("the stand-in name")
	}
	for _, n := range []string{"Book.epub", ".icloud", "x.icloud", ".hidden"} {
		if IsICloudStub(n) {
			t.Errorf("%q is not a stand-in", n)
		}
	}
}

func TestStandInIsOnlyInTheCloudWhileTheFileIsAbsent(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, ".Book.epub.icloud")
	if err := os.WriteFile(stub, []byte("plist"), 0o644); err != nil {
		t.Fatal(err)
	}
	book := filepath.Join(dir, "Book.epub")
	if !iCloudStubExists(book) {
		t.Fatal("the stand-in was not noticed")
	}
	if err := os.WriteFile(book, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if iCloudStubExists(book) {
		t.Fatal("a file that is here was called online only")
	}
	if n := CountOnlineOnly(dir, 100); n != 1 { // the stand-in itself is counted by name, wherever this runs
		t.Fatalf("counted %d", n)
	}
	if CountOnlineOnly(dir, 1) > 1 {
		t.Fatal("the limit was ignored")
	}
}

func TestCheckIsQuietForOrdinaryFilesAndWordsTheErrorPlainly(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Check(p); err != nil {
		t.Fatal(err)
	}
	if Check(filepath.Join(filepath.Dir(p), "missing")) != nil {
		t.Fatal("a missing file is not online only")
	}
	if (&OnlineOnlyError{}).Error() != "This file is only in the cloud. Choose 'Always keep on this device' for the folder in your cloud app." {
		t.Fatal("the words changed")
	}
}

func TestCheckInGivesTheTipAndTheWarning(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My Drive")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".B.epub.icloud"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := CheckIn(SystemEnv(), dir)
	if !r.Cloud || r.Service != "google-drive" || r.OnlineOnly != 1 ||
		!strings.Contains(r.Message, r.Tip) || !strings.Contains(r.Message, "only in the cloud") {
		t.Fatalf("%+v", r)
	}
	plain := CheckIn(SystemEnv(), t.TempDir())
	if plain.Cloud || plain.Message != "" || plain.OnlineOnly != 0 {
		t.Fatalf("%+v", plain)
	}
}
