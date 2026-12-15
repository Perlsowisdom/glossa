package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/Perlsowisdom/glossa/frontend"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/all"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/store"
	"github.com/Perlsowisdom/glossa/internal/windowlink"
)

// The library in its own window (ADR 0026). Wails v2 shows one window per process, so the library window is a
// second Glossa process started as "Glossa --window library". It opens the same library database, starts none of
// the background services (windowlink.ServicesFor), and talks to the main window through files in the data folder.

// linkPoll is how often the main window looks for open requests and for changes made in the library window.
const linkPoll = 500 * time.Millisecond

// Mode tells the interface which window it is in: "" for the main window, "library" for the library window.
func (a *App) Mode() string { return string(a.mode) }

// OpenLibraryWindow starts the library window, unless this is already it. A second click starts a second window;
// the system shows both, which is harmless.
func (a *App) OpenLibraryWindow() error {
	if a.mode != windowlink.Main {
		return errors.New("this is the library window")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--window", string(windowlink.Library))
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap it; the window outlives this call
	return nil
}

// OpenInMain is what the library window does with a book: the main window opens the tab and comes forward.
// spec is the interface's description of the tab, as JSON.
func (a *App) OpenInMain(spec string) error {
	if a.mode != windowlink.Library || a.link == nil {
		return errors.New("only the library window sends tabs to the main window")
	}
	if !a.link.MainAlive() {
		return errors.New("the main Glossa window is not open")
	}
	return a.link.PostOpen(spec)
}

// libraryChanged tells the other window that the library changed (the stamp), after a command here changed it.
func (a *App) libraryChanged() {
	if a.link != nil {
		if err := a.link.Changed(); err != nil {
			log.Printf("window link: %v", err)
		}
	}
}

// afterCommand is called after every successful command run from the interface.
func (a *App) afterCommand(id string) {
	if a.link == nil {
		return
	}
	if d, ok := a.reg.Describe(id); ok && windowlink.ChangesLibrary(id, d.Writes) {
		a.libraryChanged()
	}
}

// startLink runs the main window's side of the link: the heartbeat the library window watches, open requests from
// it, and its changes to the library, which the interface shows and the indexer picks up.
func (a *App) startLink(ctx context.Context, bg context.Context, emit func(string, any)) {
	if a.link == nil {
		return
	}
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		tick := time.NewTicker(linkPoll)
		defer tick.Stop()
		last, _ := a.link.ChangedByOther("") // what was there before this start is not news
		for n := 0; ; n++ {
			if n%4 == 0 {
				if err := a.link.Beat(); err != nil && n == 0 {
					log.Printf("window link: %v", err)
				}
			}
			for _, spec := range a.link.TakeOpens() {
				emit("window:open", string(spec))
				bringToFront(ctx)
			}
			var ch bool
			if last, ch = a.link.ChangedByOther(last); ch {
				emit("library:changed", nil)
				a.index()
			}
			select {
			case <-bg.Done():
				return
			case <-tick.C:
			}
		}
	}()
}

// runLibraryWindow is the whole of the library window's process: no problem log, backups, sync, rescans, update
// checks, local API or plugins, and it ends when the main window does.
func runLibraryWindow(lib string) {
	s, err := store.Open(lib)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	dataDir := filepath.Dir(lib)
	link := windowlink.New(dataDir)
	if !link.MainAlive() {
		log.Print("the library window needs the main Glossa window; open Glossa first")
		return
	}
	reg := all.Registry(dataDir, secrets.OS())
	app := &App{reg: reg, env: &command.Env{Store: s}, mode: windowlink.Library, link: link}
	w, h := 1000, 720
	saved, haveSaved := link.LoadBounds()
	if haveSaved {
		w, h = saved.W, saved.H
	}
	err = wails.Run(&options.App{
		Title:       "Library · Glossa",
		Width:       w,
		Height:      h,
		MinWidth:    420,
		MinHeight:   360,
		AssetServer: &assetserver.Options{Assets: frontend.Dist},
		OnStartup: func(ctx context.Context) {
			app.ctx = ctx
			if haveSaved {
				if screens, err := runtime.ScreenGetAll(ctx); err == nil {
					var sizes [][2]int
					for _, sc := range screens {
						sizes = append(sizes, [2]int{sc.Size.Width, sc.Size.Height})
					}
					if saved.PlaceOK(sizes) {
						runtime.WindowSetPosition(ctx, saved.X, saved.Y)
					}
				}
			}
			emit := func(name string, data any) { runtime.EventsEmit(ctx, name, data) }
			// Files dropped on this window are added to the library by the interface.
			runtime.OnFileDrop(ctx, func(_, _ int, paths []string) { emit("files:dropped", paths) })
			// Changes made in the main window show here, and the window ends with the main window.
			bg, stop := context.WithCancel(context.Background())
			app.bg, app.stop = bg, stop
			app.wg.Add(1)
			go func() {
				defer app.wg.Done()
				last, _ := link.ChangedByOther("")
				tick := time.NewTicker(linkPoll)
				defer tick.Stop()
				for {
					select {
					case <-bg.Done():
						return
					case <-tick.C:
					}
					if !link.MainAlive() {
						runtime.Quit(ctx)
						return
					}
					var ch bool
					if last, ch = link.ChangedByOther(last); ch {
						emit("library:changed", nil)
					}
				}
			}()
		},
		OnBeforeClose: func(ctx context.Context) bool {
			x, y := runtime.WindowGetPosition(ctx)
			w, h := runtime.WindowGetSize(ctx)
			if err := link.SaveBounds(windowlink.Bounds{X: x, Y: y, W: w, H: h}); err != nil {
				log.Printf("window link: %v", err)
			}
			return false
		},
		OnShutdown: func(context.Context) {
			app.stop()
			app.wg.Wait()
			reg.Close()
		},
		Bind:                     []any{app},
		DragAndDrop:              &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		EnableDefaultContextMenu: true,
	})
	if err != nil {
		log.Fatal(err)
	}
}
