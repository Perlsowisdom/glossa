package sync

import (
	"context"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

// fakePlugins stands in for the plugin host: the sync plugins installed on this device, each with the folder its settings name.
// An id that is not in the map is not installed. The files are reached directly, as the folder transport does.
type fakePlugins struct {
	installed map[string]string
}

func (f *fakePlugins) Prepare(context.Context, *command.Env) {}

func (f *fakePlugins) SyncTransport(_ *command.Env, id string) Transport {
	return NewFolder(f.installed[id])
}

func (f *fakePlugins) SyncLocation(_ context.Context, _ *command.Env, id string) (string, error) {
	folder, ok := f.installed[id]
	if !ok {
		return "", command.Errorf("not_found", "there is no plugin %q", id)
	}
	return folder, nil
}

func (f *fakePlugins) UseFolderSync(_ context.Context, _ *command.Env, folder string) (string, string, func(), error) {
	if _, ok := f.installed["foldersync"]; !ok {
		return "", "", func() {}, nil
	}
	f.installed["foldersync"] = folder
	return "foldersync", folder, func() {}, nil
}

// A sync plugin the person removed loses its folder setting. Sync says so, refuses a new setup that would skip it, and goes on
// with the same library, password and history once the plugin is back and a folder is chosen; another installed sync plugin can
// be chosen the same way.
func TestRemovedSyncPluginComesBackWithHistoryKept(t *testing.T) {
	setupKDF = fastKDF
	defer func() { setupKDF = DefaultKDF }()
	folder := folderOf(t)
	plugins := &fakePlugins{installed: map[string]string{"foldersync": ""}}
	keys := secrets.NewMemory()
	reg := command.NewRegistry()
	Register(reg, keys, Locations{Plugins: plugins})
	t.Cleanup(reg.Close)
	d := newDev(t, "Laptop")
	a := &app{t: t, reg: reg, env: &command.Env{Store: d.st}, keys: keys, d: d}

	if err := a.run("sync.setup", SetupParams{Folder: folder, Password: password}, nil); err != nil {
		t.Fatal(err)
	}
	d.mkNote("N1", "kept through the plugin")
	if err := a.run("sync.now", nil, nil); err != nil {
		t.Fatal(err)
	}
	device := d.st.Device()

	delete(plugins.installed, "foldersync") // the person removes the plugin
	var s Status
	if err := a.run("sync.status", nil, &s); err != nil || !s.PluginMissing || s.Transport != "foldersync" {
		t.Fatalf("status without the plugin = %+v, %v", s, err)
	}
	if err := a.run("sync.now", nil, nil); code(err) != "not_found" {
		t.Fatalf("sync without the plugin: %v", err)
	}
	if err := a.run("sync.setup", SetupParams{Folder: folder, Password: password}, nil); code(err) != "plugin_missing" {
		t.Fatalf("a new setup without the plugin should say so: %v", err)
	}

	// Add it back and choose the folder in its settings; the library's transport setting still names it.
	plugins.installed["foldersync"] = folder
	var after Status
	if err := a.run("sync.use_plugin", UsePluginParams{Plugin: "foldersync"}, &after); err != nil {
		t.Fatal(err)
	}
	if after.Transport != "foldersync" || after.PluginMissing || after.Folder != folder {
		t.Fatalf("status after choosing it again = %+v", after)
	}
	// The password is not kept in memory by the switch: the person enters it once, as after a restart.
	if err := a.run("sync.now", nil, nil); code(err) != "locked" {
		t.Fatalf("sync after switching should ask for the password: %v", err)
	}
	if err := a.run("sync.unlock", UnlockParams{Password: password}, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.run("sync.now", nil, nil); err != nil {
		t.Fatal(err)
	}
	if body, _, ok := d.note("N1"); !ok || body != "kept through the plugin" {
		t.Fatalf("the note changed or went missing: %q %v", body, ok)
	}
	if d.st.Device() != device {
		t.Fatal("the device id changed")
	}

	// A plugin that is not installed cannot be chosen.
	if err := a.run("sync.use_plugin", UsePluginParams{Plugin: "other"}, nil); code(err) != "plugin_missing" {
		t.Fatalf("choosing a plugin that is not installed: %v", err)
	}
}
