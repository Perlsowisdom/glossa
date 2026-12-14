package plugin

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/sync/transport"
)

// foldersyncRuntime starts the shipped folder-sync plugin on a folder, with only what a sync plugin is given.
func foldersyncRuntime(t *testing.T, folder string) *Runtime {
	t.Helper()
	return foldersyncRuntimeWith(t, folder, fastLimits())
}

// foldersyncRuntimeWith is foldersyncRuntime with other limits, for a test that moves a large file on a slow machine.
func foldersyncRuntimeWith(t *testing.T, folder string, lim Limits) *Runtime {
	t.Helper()
	b, err := fs.ReadFile(BuiltIn(), "foldersync/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseManifest(b)
	if err != nil {
		t.Fatal(err)
	}
	code, err := fs.ReadFile(BuiltIn(), "foldersync/main.js")
	if err != nil {
		t.Fatal(err)
	}
	rt, err := NewRuntime(m, string(code), &Services{Version: "0.7.0", Folder: fixedFolder(folder)}, lim)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	return rt
}

func syncPluginWith(t *testing.T, code string, folder string, perms ...string) *SyncTransport {
	t.Helper()
	m := good()
	m.Kind = KindSync
	m.Permissions = perms
	m.Settings = &Card{Fields: []Field{{ID: "folder", Type: "folder", Label: "Folder"}}}
	rt, err := NewRuntime(m, code, &Services{Version: "0.7.0", Folder: fixedFolder(folder), Items: &fakeItems{}, Links: &memLinks{m: map[string]Link{}}}, fastLimits())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	return NewSyncTransport(rt)
}

func TestTheAdapterMeansWhatTheTransportMeans(t *testing.T) {
	dir := t.TempDir()
	checkTransportMeaning(t, NewSyncTransport(foldersyncRuntime(t, dir)))
	if _, err := os.Stat(filepath.Join(dir, transport.RootName, "dev")); !os.IsNotExist(err) {
		t.Fatal("folder not removed")
	}
	if _, err := os.Stat(filepath.Join(dir, transport.RootName)); err != nil {
		t.Fatal("the sync folder itself went")
	}
}

// checkTransportMeaning is the check every sync transport passes, whatever it keeps the files in: the folder-sync plugin, and the
// Google Drive plugin over a fake Drive.
func checkTransportMeaning(t *testing.T, tr transport.Transport) {
	t.Helper()
	ctx := context.Background()
	if es, err := tr.List(ctx, ""); err != nil || len(es) != 0 {
		t.Fatalf("empty list = %v, %v", es, err)
	}
	if err := tr.Create(ctx, "dev/one.chg", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := tr.Create(ctx, "dev/one.chg", []byte("y")); !errors.Is(err, transport.ErrExists) {
		t.Fatalf("overwrite = %v", err)
	}
	if b, err := tr.Read(ctx, "dev/one.chg"); err != nil || string(b) != "x" {
		t.Fatalf("read = %q, %v", b, err)
	}
	if _, err := tr.Read(ctx, "dev/none"); !errors.Is(err, transport.ErrNotExist) {
		t.Fatalf("missing read = %v", err)
	}
	if err := tr.Replace(ctx, "dev/one.chg", "dev/two.chg"); err != nil {
		t.Fatal(err)
	}
	if err := tr.Replace(ctx, "dev/one.chg", "dev/three.chg"); !errors.Is(err, transport.ErrNotExist) {
		t.Fatalf("replace of a missing file = %v", err)
	}
	if es, _ := tr.List(ctx, "dev"); len(es) != 1 || es[0].Name != "two.chg" || es[0].Size != 1 {
		t.Fatalf("list = %v (a temporary file was left behind?)", es)
	}
	if err := tr.Remove(ctx, "dev/gone"); err != nil {
		t.Fatalf("removing a missing file = %v", err)
	}
	for _, bad := range []string{"../escape", "a/../../b", `a\b`} {
		if err := tr.Create(ctx, bad, []byte("x")); err == nil {
			t.Errorf("name %q accepted", bad)
		}
	}
	if err := tr.RemoveAll(ctx, ""); err == nil {
		t.Fatal("removed the whole sync folder")
	}
	if err := tr.RemoveAll(ctx, "dev"); err != nil {
		t.Fatal(err)
	}
	if es, err := tr.List(ctx, "dev"); err != nil || len(es) != 0 {
		t.Fatalf("list of a removed folder = %v, %v", es, err)
	}
}

func TestAFolderThatIsGoneIsSaidSoAndNothingIsMade(t *testing.T) {
	ctx := context.Background()
	gone := filepath.Join(t.TempDir(), "unplugged")
	tr := NewSyncTransport(foldersyncRuntime(t, gone))
	for name, call := range map[string]func() error{
		"list":      func() error { _, err := tr.List(ctx, ""); return err },
		"read":      func() error { _, err := tr.Read(ctx, "a"); return err },
		"create":    func() error { return tr.Create(ctx, "a", []byte("x")) },
		"replace":   func() error { return tr.Replace(ctx, "a", "b") },
		"remove":    func() error { return tr.Remove(ctx, "a") },
		"removeAll": func() error { return tr.RemoveAll(ctx, "a") },
	} {
		if err := call(); !errors.Is(err, transport.ErrFolderMissing) {
			t.Errorf("%s = %v", name, err)
		}
	}
	if _, err := os.Stat(gone); !os.IsNotExist(err) {
		t.Fatal("the missing folder was made")
	}
	none := NewSyncTransport(foldersyncRuntime(t, ""))
	if _, err := none.List(ctx, ""); !errors.Is(err, transport.ErrFolderMissing) {
		t.Fatalf("no folder chosen = %v", err)
	}
}

func TestAPluginOnlyGoesWhereTheFolderPermissionLets(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "mine"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "Glossa Sync")
	// A plugin that does what it likes with the names Glossa gives it, with no "Glossa Sync" in front.
	raw := `glossa.register({ create: ({name, data}) => glossa.syncFolder.create(name, data), read: ({name}) => glossa.syncFolder.read(name),
	  remove: ({name}) => glossa.syncFolder.remove(name), removeAll: ({dir}) => glossa.syncFolder.removeAll(dir),
	  list: ({dir}) => glossa.syncFolder.list(dir), replace: ({from, to}) => glossa.syncFolder.replace(from, to),
	  async escape() { const out = []; for (const p of ["../x", "a/../../x", "/x", "C:/x", "a\\b", "s:stream"]) { try { await glossa.syncFolder.create(p, {handle: "b1"}); out.push(p); } catch (e) {} }
	    for (const p of ["../x", "", "a/../.."]) { try { await glossa.syncFolder.removeAll(p); out.push("removeAll " + p); } catch (e) {} } return out; } });`
	if err := os.WriteFile(filepath.Join(dir, "seed"), []byte("seed"), 0o644); err != nil {
		t.Fatal(err)
	}
	pl := syncPluginWith(t, raw, dir, "folder:sync")
	rt, _ := pl.runtime()
	out, err := call(t, rt, "escape", nil)
	if err != nil || out != "[]" {
		t.Fatalf("%s %v", out, err)
	}
	for _, p := range []string{filepath.Join(filepath.Dir(dir), "x"), filepath.Join(dir, "x"), filepath.Join(dir, "a")} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s was made", p)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "seed")); err != nil || string(b) != "seed" {
		t.Fatalf("the folder's own file was touched: %q %v", b, err)
	}
	// The adapter does not let a name through that leaves the root, whatever the plugin would do with it.
	if err := pl.Create(ctx, "../x", []byte("x")); err == nil {
		t.Fatal("a name outside the sync root was sent to the plugin")
	}
	if err := pl.RemoveAll(ctx, ""); err == nil {
		t.Fatal("the plugin was asked to remove the whole folder")
	}
	// A link in the folder is never followed, by any of the calls.
	if err := os.Symlink(outside, link); err != nil {
		if runtime.GOOS != "windows" {
			t.Skip("cannot make a link here")
		}
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
			t.Skipf("cannot make a junction: %v %s", err, out)
		}
	}
	for name, call := range map[string]func() error{
		"create":    func() error { return pl.Create(ctx, "Glossa Sync/x", []byte("no")) },
		"remove":    func() error { return pl.Remove(ctx, "Glossa Sync/mine") },
		"removeAll": func() error { return pl.RemoveAll(ctx, "Glossa Sync") },
		"read":      func() error { _, err := pl.Read(ctx, "Glossa Sync/mine"); return err },
		"list":      func() error { _, err := pl.List(ctx, "Glossa Sync"); return err },
		"replace":   func() error { return pl.Replace(ctx, "Glossa Sync/mine", "Glossa Sync/other") },
	} {
		if err := call(); err == nil {
			t.Errorf("%s went through a link", name)
		}
	}
	if b, err := os.ReadFile(filepath.Join(outside, "mine")); err != nil || string(b) != "keep" {
		t.Fatalf("a file outside the folder was touched: %q %v", b, err)
	}
	if es, _ := os.ReadDir(outside); len(es) != 1 {
		t.Fatalf("something was made outside the folder: %v", es)
	}
}

func TestASyncPluginNeverSeesItemsOrPlainBytes(t *testing.T) {
	// The files may say what they like; a sync plugin gets no items and no links.
	m := good()
	m.Kind = KindSync
	m.Permissions = []string{"folder:sync", "items.read", "items.write", "links", "sync", "folder"}
	items := &fakeItems{}
	svc := &Services{Version: "0.7.0", Items: items, Links: &memLinks{m: map[string]Link{}}, Folder: fixedFolder(t.TempDir())}
	rt, err := NewRuntime(m, `glossa.register({ async go() { const bad = [];
	  for (const [n, f] of Object.entries({ items: () => glossa.items.list("note"), links: () => glossa.links.list(), folder: () => glossa.folder.list(""), sync: () => glossa.sync.hash("a") })) {
	    try { await f(); bad.push(n); } catch (e) { if (!/didn't ask/.test(e.message)) bad.push(n + ": " + e.message); } }
	  return bad; } });`, svc, fastLimits())
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	out, err := call(t, rt, "go", nil)
	if err != nil || out != "[]" {
		t.Fatalf("%s %v", out, err)
	}
	if len(items.cmds) != 0 {
		t.Fatal("a command ran:", items.cmds)
	}
}

func TestAHandleIsOnlyWhatGlossaGave(t *testing.T) {
	dir := t.TempDir()
	pl := syncPluginWith(t, `glossa.register({ create: ({name}) => glossa.syncFolder.create(name, {handle: "b99", size: 3}), read: () => ({handle: "b99", size: 1}) });`, dir, "folder:sync")
	ctx := context.Background()
	if err := pl.Create(ctx, "a", []byte("x")); err == nil {
		t.Fatal("a made-up handle was accepted")
	}
	if _, err := pl.Read(ctx, "a"); err == nil {
		t.Fatal("a made-up answer to a read was accepted")
	}
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Fatalf("a file was made: %v", es)
	}
}

func TestAPluginThatListsOddNamesIsRefused(t *testing.T) {
	pl := syncPluginWith(t, `glossa.register({ list: ({dir}) => dir === "a" ? [{name: "../up", dir: false, size: 1}] : dir === "b" ? [{name: "x/y", dir: false, size: 1}] : "not a list" });`, t.TempDir(), "folder:sync")
	for _, d := range []string{"a", "b", "c"} {
		if _, err := pl.List(context.Background(), d); err == nil {
			t.Errorf("a bad list for %q was accepted", d)
		}
	}
}

func TestACodeOnAnErrorBecomesTheEnginesError(t *testing.T) {
	pl := syncPluginWith(t, `glossa.register({ create: ({name}) => { const e = new Error("no room"); e.code = name; throw e; } });`, t.TempDir(), "folder:sync")
	ctx := context.Background()
	for code, want := range map[string]error{"exists": transport.ErrExists, "not_exist": transport.ErrNotExist, "folder_missing": transport.ErrFolderMissing, "disk_full": transport.ErrDiskFull} {
		if err := pl.Create(ctx, code, nil); !errors.Is(err, want) {
			t.Errorf("code %s gave %v", code, err)
		}
	}
	err := pl.Create(ctx, "other", nil)
	if err == nil || errors.Is(err, transport.ErrExists) || errors.Is(err, transport.ErrFolderMissing) || errors.Is(err, transport.ErrNotExist) {
		t.Fatalf("an error with no known code = %v", err)
	}
}

func TestADiskThatIsFullIsSaidSo(t *testing.T) {
	full := []syscall.Errno{syscall.ENOSPC}
	if runtime.GOOS == "windows" {
		full = append(full, 112, 39)
	}
	for _, errno := range full {
		var ce *codedError
		if err := syncError(&fs.PathError{Op: "write", Path: "x", Err: errno}); !errors.As(err, &ce) || ce.code != CodeDiskFull {
			t.Errorf("%v gave %v", errno, err)
		}
	}
}

func TestTheSyncKindMayAskOnlyForWhatItNeeds(t *testing.T) {
	sync := good()
	sync.Kind = KindSync
	sync.Permissions = []string{"folder:sync"}
	sync.Settings = &Card{Fields: []Field{{ID: "folder", Type: "folder", Label: "Folder"}}}
	if p := sync.Validate(CheckOptions{}); len(p) != 0 {
		t.Fatalf("a good sync plugin: %v", p)
	}
	for _, perm := range []string{"items.read", "items.write", "links", "sync", "folder"} {
		m := sync
		m.Permissions = []string{"folder:sync", perm}
		if perm == "links" {
			m.Links = "device"
		}
		if p := m.Validate(CheckOptions{}); len(p) == 0 {
			t.Errorf("a sync plugin may ask for %s", perm)
		}
	}
	m := sync
	m.Menus = []Menu{{ID: "x", Label: "Do it", Where: []string{"note"}}}
	if p := m.Validate(CheckOptions{}); len(p) == 0 {
		t.Error("a sync plugin has a menu")
	}
	other := good()
	other.Permissions = []string{"folder:sync"}
	if p := other.Validate(CheckOptions{}); len(p) == 0 {
		t.Error("only a sync plugin may ask for folder:sync")
	}
	if strings.Contains(DescribePerm("folder:sync"), "folder:sync") || !strings.Contains(DescribePerm("folder:sync"), "delete") {
		t.Error(DescribePerm("folder:sync"))
	}
}

func TestBigFilesTravelBetweenGlossaAndTheFolderWithoutBecomingText(t *testing.T) {
	// 20 MB, the way the sync engine's chunks go: held by Glossa, a handle passes through JavaScript, and what is in the folder is
	// byte for byte what was given.
	dir := t.TempDir()
	tr := NewSyncTransport(foldersyncRuntimeWith(t, dir, DefaultLimits)) // the app's own limits: the tests' 2 s is too short for 20 MB on a slow CI machine
	ctx := context.Background()
	data := make([]byte, 20<<20)
	for i := range data {
		data[i] = byte(i * 7)
	}
	if err := tr.Create(ctx, "blobs/big.c", data); err != nil {
		t.Fatal(err)
	}
	back, err := tr.Read(ctx, "blobs/big.c")
	if err != nil || !bytes.Equal(back, data) {
		t.Fatalf("a 20 MB file did not come back whole: %v", err)
	}
	if err := tr.Create(ctx, "blobs/huge.c", make([]byte, maxHeldFile+1)); err == nil {
		t.Fatal("a file over the limit was accepted")
	}
}
