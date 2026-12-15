package main

import (
	"context"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/windowlink"
)

func linkApp(t *testing.T, dir string, pid int, mode windowlink.Mode, reg *command.Registry) *App {
	l := windowlink.New(dir)
	l.PID = pid
	return &App{reg: reg, env: &command.Env{}, mode: mode, link: l}
}

func TestOpenInMainGoesThroughTheLink(t *testing.T) {
	dir := t.TempDir()
	reg := command.NewRegistry()
	main := linkApp(t, dir, 1, windowlink.Main, reg)
	lib := linkApp(t, dir, 2, windowlink.Library, reg)

	if main.Mode() != "" || lib.Mode() != "library" {
		t.Fatalf("modes %q %q", main.Mode(), lib.Mode())
	}
	if err := lib.OpenInMain(`{"kind":"book","itemId":"b1"}`); err == nil {
		t.Fatal("sent a tab while the main window was not running")
	}
	if err := main.link.Beat(); err != nil {
		t.Fatal(err)
	}
	if err := main.OpenInMain(`{"kind":"book"}`); err == nil {
		t.Error("the main window sent a tab to itself")
	}
	if err := lib.OpenInMain(`{"kind":"book","itemId":"b1"}`); err != nil {
		t.Fatal(err)
	}
	got := main.link.TakeOpens()
	if len(got) != 1 || string(got[0]) != `{"kind":"book","itemId":"b1"}` {
		t.Fatalf("main got %s", got)
	}
	if err := lib.OpenLibraryWindow(); err == nil {
		t.Error("the library window started a library window")
	}
}

func TestLibraryCommandsStampTheLink(t *testing.T) {
	dir := t.TempDir()
	noop := func(context.Context, *command.Env, struct{}) (int, error) { return 1, nil }
	reg := command.NewRegistry()
	reg.Add(command.Define("library.update_item", "Edit.", true, noop),
		command.Define("library.items", "List.", false, noop),
		command.Define("note.save", "Save.", true, noop))
	lib := linkApp(t, dir, 2, windowlink.Library, reg)
	main := linkApp(t, dir, 1, windowlink.Main, reg)
	seen, _ := main.link.ChangedByOther("")

	for _, id := range []string{"library.items", "note.save", "unknown.id"} {
		lib.afterCommand(id)
	}
	if _, ch := main.link.ChangedByOther(seen); ch {
		t.Error("a read or an unrelated write stamped a library change")
	}
	time.Sleep(2 * time.Millisecond)
	lib.afterCommand("library.update_item")
	if _, ch := main.link.ChangedByOther(seen); !ch {
		t.Error("a library write did not stamp a change")
	}
}

func TestLibraryWindowNeverIndexes(t *testing.T) {
	ran := false
	reg := command.NewRegistry()
	reg.Add(command.Define("search.index", "Index.", false, func(context.Context, *command.Env, struct{}) (int, error) {
		ran = true
		return 1, nil
	}))
	a := &App{reg: reg, env: &command.Env{}, mode: windowlink.Library, bg: context.Background()}
	a.index()
	if ran {
		t.Error("the library window started indexing")
	}
	a.mode = windowlink.Main
	a.index()
	if !ran {
		t.Error("the main window did not index")
	}
}
