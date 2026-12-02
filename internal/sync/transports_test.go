package sync

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"testing"

	"go.uber.org/goleak"

	"github.com/Perlsowisdom/glossa/internal/plugin"
)

// Every test in this package runs twice: on the folder transport, and on the same folder through the built-in folder-sync plugin
// (ADR 0017, T52a). A test that passes with one and not the other is a bug in the plugin transport, so there is no test that is
// exempt. GLOSSA_SYNC_TRANSPORT=folder or =plugin runs only one of them.
var testTransport = folderTransport

var transportName = "folder"

func folderTransport(t testing.TB, folder string) Transport { return NewFolder(folder) }

// folderOf is a folder every test of the plugin and the folder transport can use alike.
type fixedFolder string

func (f fixedFolder) Path(context.Context, string) (string, error) { return string(f), nil }

// pluginTransport is the shipped folder-sync plugin, running in the plugin host with only what a sync plugin is given, over the folder.
func pluginTransport(t testing.TB, folder string) Transport {
	t.Helper()
	b, err := fs.ReadFile(plugin.BuiltIn(), "foldersync/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := plugin.ParseManifest(b)
	if err != nil {
		t.Fatal(err)
	}
	code, err := fs.ReadFile(plugin.BuiltIn(), "foldersync/main.js")
	if err != nil {
		t.Fatal(err)
	}
	rt, err := plugin.NewRuntime(m, string(code), &plugin.Services{Version: "0.7.0", Folder: fixedFolder(folder)}, plugin.DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	return plugin.NewSyncTransport(rt)
}

func TestMain(m *testing.M) {
	which := os.Getenv("GLOSSA_SYNC_TRANSPORT")
	code := 0
	if which != "plugin" {
		code = m.Run()
	}
	if code == 0 && which != "folder" {
		testTransport, transportName = pluginTransport, "plugin"
		fmt.Fprintln(os.Stderr, "--- running every sync test again, through the built-in folder-sync plugin")
		code = m.Run()
		if code != 0 {
			fmt.Fprintln(os.Stderr, "--- the failure above is on the PLUGIN transport")
		}
	}
	if code == 0 {
		if err := goleak.Find(); err != nil {
			fmt.Fprintf(os.Stderr, "goleak: %v\n", err)
			code = 1
		}
	}
	os.Exit(code)
}

// Two libraries over one folder, one reaching it through the folder transport and one through the plugin: they sync with each other
// in both directions, which is what happens while some devices have updated and others have not.
func TestTwoLibrariesOnDifferentTransportsOverOneFolderSyncWithEachOther(t *testing.T) {
	folder := folderOf(t)
	a, b := newDev(t, "Laptop"), newDev(t, "Desktop")
	a.at(1000).connectOn(folderTransport(t, folder))
	b.at(2000).connectOn(pluginTransport(t, folder))

	a.mkNote("n1", "from the laptop")
	a.sync()
	b.sync()
	if body, _, ok := b.note("n1"); !ok || body != "from the laptop" {
		t.Fatalf("the plugin side did not get the note the folder side wrote: %q %v", body, ok)
	}
	b.at(3000).editNote("n1", "edited on the desktop")
	b.mkNote("n2", "from the desktop")
	b.sync()
	a.at(4000).sync()
	if body, _, _ := a.note("n1"); body != "edited on the desktop" {
		t.Fatalf("the folder side did not get the edit the plugin side wrote: %q", body)
	}
	sameLibraries(t, a, b)

	// Compacting on one side and forgetting a device on the other work across the two as well.
	if err := a.eng.Compact(context.Background()); err != nil {
		t.Fatal(err)
	}
	b.at(5000).mkNote("n3", "after the laptop compacted")
	b.sync()
	a.at(6000).sync()
	sameLibraries(t, a, b)
}
