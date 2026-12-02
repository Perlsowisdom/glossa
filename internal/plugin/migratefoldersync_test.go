package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/store"
	foldersync "github.com/Perlsowisdom/glossa/internal/sync"
)

// The first start after the update (T52a step 3): a device whose folder sync was set up before sync plugins goes on syncing through the
// built-in folder-sync plugin with no action, the same folder, password, device id and history, and nothing is uploaded again.

const syncPassword = "correct horse battery"

// fsRig is one device: a library, a credential store, and a plugin manager whose sync commands go through it.
type fsRig struct {
	t      *testing.T
	env    *command.Env
	keys   *secrets.Memory
	reg    *command.Registry
	m      *Manager
	plugin string
}

// legacyDevice makes a device the way the version before sync plugins left it: sync set up through the folder, and one note synced.
func legacyDevice(t *testing.T, folder string) *fsRig {
	t.Helper()
	g := &fsRig{t: t, env: &command.Env{Store: openStore(t)}, keys: secrets.NewMemory()}
	reg := command.NewRegistry()
	foldersync.Register(reg, g.keys) // no plugin host: the folder is used directly, as before
	g.reg = reg
	if folder != "" {
		g.run("sync.setup", map[string]any{"folder": folder, "password": syncPassword, "remember": true})
		g.note("n1", "first")
		g.run("sync.now", nil)
	}
	return g
}

// upgrade starts the version with sync plugins on the same library: a new manager and registry, and the first Prepare not yet run.
func (g *fsRig) upgrade() {
	g.t.Helper()
	reg := command.NewRegistry()
	g.plugin = g.t.TempDir()
	g.m = NewManager(g.plugin, g.keys, reg, BuiltIn())
	g.t.Cleanup(g.m.Close)
	foldersync.Register(reg, g.keys, foldersync.Locations{Plugins: g.m})
	g.reg = reg
}

func (g *fsRig) run(id string, params any) json.RawMessage {
	g.t.Helper()
	raw, _ := json.Marshal(params)
	if params == nil {
		raw = nil
	}
	res, err := g.reg.Run(context.Background(), g.env, id, raw)
	if err != nil {
		g.t.Fatalf("%s: %v", id, err)
	}
	out, _ := json.Marshal(res)
	return out
}

func (g *fsRig) fails(id string) string {
	g.t.Helper()
	_, err := g.reg.Run(context.Background(), g.env, id, nil)
	if err == nil {
		g.t.Fatalf("%s did not fail", id)
	}
	var ce *command.Error
	if e, ok := err.(*command.Error); ok {
		ce = e
		return ce.Code
	}
	return err.Error()
}

func (g *fsRig) note(id, body string) {
	g.t.Helper()
	err := g.env.Store.Write(context.Background(), "note.create", func(tx *store.Tx) error {
		return tx.Create("notes", store.Row{"id": id, "title": "t " + id, "body_md": body, "created_at": int64(1), "updated_at": int64(1)})
	})
	if err != nil {
		g.t.Fatal(err)
	}
}

func (g *fsRig) state(key string) string {
	v, _, _ := g.env.Store.SyncState(context.Background(), key)
	return v
}

func (g *fsRig) prepareAgain() {
	g.m.prepMu.Lock()
	g.m.prepared = map[*store.Store]bool{}
	g.m.prepMu.Unlock()
	g.m.Prepare(context.Background(), g.env)
}

// files lists every file under the sync folder with its size, to see that nothing is uploaded again.
func files(t *testing.T, folder string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(folder, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(folder, p)
			info, _ := d.Info()
			out = append(out, filepath.ToSlash(rel)+":"+fmt.Sprint(info.Size()))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func (g *fsRig) pluginFolder() string {
	loc, err := g.m.SyncLocation(context.Background(), g.env, FolderSyncID)
	if err != nil {
		g.t.Fatal(err)
	}
	return loc
}

func TestADeviceThatSyncedThroughTheFolderGoesOnThroughThePlugin(t *testing.T) {
	folder := t.TempDir()
	g := legacyDevice(t, folder)
	device := g.env.Store.Device()
	before := files(t, filepath.Join(folder, "Glossa Sync"))
	if g.state("transport") != "" {
		t.Fatal("the old version knew no transport")
	}

	g.upgrade()
	status := g.run("sync.status", nil)
	if g.state("transport") != FolderSyncID {
		t.Fatalf("sync did not move to the plugin: %q", g.state("transport"))
	}
	e, err := g.m.load(FolderSyncID)
	if err != nil || !e.State.Enabled || !e.State.BuiltIn {
		t.Fatalf("the plugin is not on: %v %+v", err, e.State)
	}
	want, _ := filepath.Abs(folder)
	if g.pluginFolder() != want {
		t.Fatalf("the plugin has the folder %q, want %q", g.pluginFolder(), want)
	}
	if !strings.Contains(string(status), `"configured":true`) || !strings.Contains(string(status), `"unlocked":true`) {
		t.Fatalf("sync is not still set up and unlocked: %s", status)
	}
	if !strings.Contains(string(status), `"device_id":"`+device+`"`) {
		t.Fatalf("the device id changed: %s", status)
	}
	// Syncing goes on with no action: the same password (kept in the credential store), and nothing uploaded again.
	g.note("n2", "second")
	g.run("sync.now", nil)
	after := files(t, filepath.Join(folder, "Glossa Sync"))
	if len(after) <= len(before) {
		t.Fatalf("the new note did not reach the folder through the plugin: %v then %v", before, after)
	}
	for _, f := range before {
		found := false
		for _, a := range after {
			found = found || a == f
		}
		if !found {
			t.Fatalf("%s from before changed or went", f)
		}
	}
	// Running it again, and again on every start, changes nothing.
	for i := 0; i < 2; i++ {
		g.prepareAgain()
		g.run("sync.now", nil)
	}
	if g.state("transport") != FolderSyncID || len(files(t, filepath.Join(folder, "Glossa Sync"))) != len(after) {
		t.Fatal("running the move again changed something")
	}
}

func TestAFolderThatIsNotThereWhenTheMoveHappensIsKeptAndComesBack(t *testing.T) {
	folder := t.TempDir()
	g := legacyDevice(t, folder)
	moved := folder + "-away"
	if err := os.Rename(folder, moved); err != nil {
		t.Fatal(err)
	}
	g.upgrade()
	status := g.run("sync.status", nil)
	if g.state("transport") != FolderSyncID || g.state("folder") != folder {
		t.Fatalf("sync was reset: transport %q folder %q", g.state("transport"), g.state("folder"))
	}
	if g.pluginFolder() == "" || !strings.Contains(string(status), `"configured":true`) {
		t.Fatalf("the folder setting was not kept: %s", status)
	}
	if code := g.fails("sync.now"); code != "folder_missing" {
		t.Fatalf("a missing folder said %q, want folder_missing", code)
	}
	if err := os.Rename(moved, folder); err != nil {
		t.Fatal(err)
	}
	g.note("n2", "after the drive came back")
	g.run("sync.now", nil)
}

func TestADeviceWithNoSyncIsLeftAloneAndASetupLaterUsesThePlugin(t *testing.T) {
	g := legacyDevice(t, "")
	g.upgrade()
	g.run("sync.status", nil)
	if g.state("transport") != "" || g.state("folder") != "" {
		t.Fatal("sync was set up by the move")
	}
	if e, err := g.m.load(FolderSyncID); err != nil || e.State.Enabled {
		t.Fatalf("the plugin should be installed and off: %v %+v", err, e.State)
	}
	folder := t.TempDir()
	g.run("sync.setup", map[string]any{"folder": folder, "password": syncPassword})
	if g.state("transport") != FolderSyncID {
		t.Fatalf("setup did not use the plugin: %q", g.state("transport"))
	}
	if e, _ := g.m.load(FolderSyncID); !e.State.Enabled {
		t.Fatal("setup did not turn the plugin on")
	}
	if len(files(t, filepath.Join(folder, "Glossa Sync"))) == 0 {
		t.Fatal("setup wrote nothing through the plugin")
	}
	g.run("sync.now", nil)
}

func TestASetupThatFailsChangesNothingAboutHowThisDeviceSyncs(t *testing.T) {
	folder := t.TempDir()
	g := legacyDevice(t, folder)
	g.upgrade()
	g.run("sync.status", nil)
	other := t.TempDir()
	if _, err := g.reg.Run(context.Background(), g.env, "sync.setup", json.RawMessage(`{"folder":`+quote(other)+`,"password":"short"}`)); err == nil {
		t.Fatal("a short password was accepted")
	}
	want, _ := filepath.Abs(folder)
	if g.state("folder") != folder || g.pluginFolder() != want {
		t.Fatalf("a failed setup moved sync: %q, plugin folder %q", g.state("folder"), g.pluginFolder())
	}
	g.run("sync.now", nil)
}

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestADeviceThatRemovedThePluginKeepsSyncingThroughTheFolder(t *testing.T) {
	folder := t.TempDir()
	g := legacyDevice(t, folder)
	g.upgrade()
	// The person removed the plugin before this version first ran (it stays removed): nothing is carried, sync goes on directly.
	g.m.saveSeen(map[string]bool{FolderSyncID: true})
	g.run("sync.status", nil)
	if g.state("transport") != "" {
		t.Fatalf("a plugin that is not there was chosen: %q", g.state("transport"))
	}
	g.note("n2", "second")
	g.run("sync.now", nil)
	if _, err := g.m.load(FolderSyncID); err == nil {
		t.Fatal("the plugin was installed against the person's choice")
	}
}

func TestSwitchingThePluginOffStopsTheSyncWithWordsAndKeepsEverythingElse(t *testing.T) {
	folder := t.TempDir()
	g := legacyDevice(t, folder)
	g.upgrade()
	g.run("sync.status", nil)
	if _, err := g.m.setEnabled(context.Background(), g.env, FolderSyncID, false); err != nil {
		t.Fatal(err)
	}
	if code := g.fails("sync.now"); code == "" {
		t.Fatal("a sync ran with the plugin off")
	}
	if g.state("folder") != folder || g.state("transport") != FolderSyncID {
		t.Fatal("turning the plugin off reset sync")
	}
	if _, err := g.m.setEnabled(context.Background(), g.env, FolderSyncID, true); err != nil {
		t.Fatal(err)
	}
	g.run("sync.now", nil)
}
