package main

import (
	"context"
	"errors"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/Perlsowisdom/glossa/internal/windowlink"
)

// Dock to side (T105): the main window becomes a narrow notes strip at the left or right edge of the screen it is on,
// kept on top, and goes back to where it was on Undock. Nothing is reserved on the screen (no AppBar): other windows
// do not make room. The state is in memory only, so a start after closing while docked opens as a full window.

const (
	dockWidth     = 360 // the strip's width in logical pixels
	dockMinWidth  = 300 // the window's minimum width while docked (the full window's is 420)
	fullMinWidth  = 420 // main.go's MinWidth and MinHeight
	fullMinHeight = 360
)

// Dock sides.
const (
	sideLeft  = "left"
	sideRight = "right"
)

type box struct{ X, Y, W, H int }

// insets are the parts of a screen the system keeps for itself (the taskbar), in logical pixels.
type insets struct{ Left, Top, Right, Bottom int }

// screenInfo is one screen as the window system reports it.
type screenInfo struct {
	Current, Primary bool
	W, H             int // logical size
	PhysW, PhysH     int // physical size, for turning the system's work area into logical pixels
}

// dockRect is where the strip goes: the full height of the work area, width wide (never wider than the work area),
// against the chosen edge. Positions are relative to the screen's own top left corner, as the window runtime uses them.
func dockRect(scr screenInfo, in insets, side string, width int) (box, error) {
	if side != sideLeft && side != sideRight {
		return box{}, errors.New("dock side must be left or right")
	}
	workW, workH := scr.W-in.Left-in.Right, scr.H-in.Top-in.Bottom
	if workW <= 0 || workH <= 0 {
		return box{}, errors.New("the screen has no room to dock to")
	}
	if width > workW {
		width = workW
	}
	r := box{X: in.Left, Y: in.Top, W: width, H: workH}
	if side == sideRight {
		r.X = scr.W - in.Right - width
	}
	return r, nil
}

// pickScreen is the screen the window is on: the current one, else the primary, else the first.
func pickScreen(all []screenInfo) (screenInfo, bool) {
	for _, s := range all {
		if s.Current {
			return s, true
		}
	}
	for _, s := range all {
		if s.Primary {
			return s, true
		}
	}
	if len(all) > 0 {
		return all[0], true
	}
	return screenInfo{}, false
}

// dockWindow is the window runtime the dock needs; tests use a fake.
type dockWindow interface {
	Screens() ([]screenInfo, error)
	Position() (x, y int)
	Size() (w, h int)
	SetPosition(x, y int)
	SetSize(w, h int)
	SetMinSize(w, h int)
	SetOnTop(on bool)
	Maximised() bool
	Maximise()
	Unmaximise()
}

// dockState remembers the full window while it is docked.
type dockState struct {
	mu    sync.Mutex
	win   dockWindow
	work  func(screenInfo) insets // the system's work area; set per platform
	side  string                  // "" when not docked
	full  box
	max   bool // the full window was maximised
	onTop bool // keep on top, as the person last set it
	was   bool // keep on top before docking
}

func newDockState(w dockWindow) *dockState {
	return &dockState{win: w, work: workInsets}
}

// dock moves the window to side. Docked already, it moves to the other edge and keeps the remembered full window.
func (d *dockState) dock(side string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	screens, err := d.win.Screens()
	if err != nil {
		return err
	}
	scr, ok := pickScreen(screens)
	if !ok {
		return errors.New("no screen found")
	}
	r, err := dockRect(scr, d.work(scr), side, dockWidth)
	if err != nil {
		return err
	}
	if d.side == "" {
		d.max = d.win.Maximised()
		if d.max {
			d.win.Unmaximise()
		}
		d.full.X, d.full.Y = d.win.Position()
		d.full.W, d.full.H = d.win.Size()
		d.was = d.onTop
		d.onTop = true
		d.win.SetOnTop(true)
	}
	d.win.SetMinSize(dockMinWidth, fullMinHeight)
	d.win.SetSize(r.W, r.H)
	d.win.SetPosition(r.X, r.Y)
	d.side = side
	return nil
}

// undock puts the full window back where it was (maximised again if it was), and its keep-on-top choice.
func (d *dockState) undock() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.side == "" {
		return
	}
	d.win.SetMinSize(fullMinWidth, fullMinHeight)
	d.win.SetSize(d.full.W, d.full.H)
	d.win.SetPosition(d.full.X, d.full.Y)
	if d.max {
		d.win.Maximise()
	}
	d.onTop = d.was
	d.win.SetOnTop(d.onTop)
	d.side = ""
}

func (d *dockState) setOnTop(on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.onTop = on
	d.win.SetOnTop(on)
}

func (d *dockState) docked() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.side
}

// wailsWindow is dockWindow over the Wails runtime.
type wailsWindow struct{ ctx context.Context }

func (w wailsWindow) Screens() ([]screenInfo, error) {
	all, err := runtime.ScreenGetAll(w.ctx)
	if err != nil {
		return nil, err
	}
	out := make([]screenInfo, 0, len(all))
	for _, s := range all {
		si := screenInfo{Current: s.IsCurrent, Primary: s.IsPrimary, W: s.Size.Width, H: s.Size.Height, PhysW: s.PhysicalSize.Width, PhysH: s.PhysicalSize.Height}
		if si.W == 0 || si.H == 0 { // older reports only had Width and Height
			si.W, si.H = s.Width, s.Height
		}
		out = append(out, si)
	}
	return out, nil
}
func (w wailsWindow) Position() (int, int) { return runtime.WindowGetPosition(w.ctx) }
func (w wailsWindow) Size() (int, int)     { return runtime.WindowGetSize(w.ctx) }
func (w wailsWindow) SetPosition(x, y int) { runtime.WindowSetPosition(w.ctx, x, y) }
func (w wailsWindow) SetSize(wd, h int)    { runtime.WindowSetSize(w.ctx, wd, h) }
func (w wailsWindow) SetMinSize(wd, h int) { runtime.WindowSetMinSize(w.ctx, wd, h) }
func (w wailsWindow) SetOnTop(on bool)     { runtime.WindowSetAlwaysOnTop(w.ctx, on) }
func (w wailsWindow) Maximised() bool      { return runtime.WindowIsMaximised(w.ctx) }
func (w wailsWindow) Maximise()            { runtime.WindowMaximise(w.ctx) }
func (w wailsWindow) Unmaximise()          { runtime.WindowUnmaximise(w.ctx) }

func (a *App) dockState() (*dockState, error) {
	if a.mode != windowlink.Main {
		return nil, errors.New("only the main window docks")
	}
	if a.ctx == nil {
		return nil, errors.New("the window is not ready")
	}
	a.dockOnce.Do(func() { a.dockSt = newDockState(wailsWindow{a.ctx}) })
	return a.dockSt, nil
}

// Dock turns the window into a narrow strip at the "left" or "right" edge of its screen, on top of other windows.
func (a *App) Dock(side string) error {
	d, err := a.dockState()
	if err != nil {
		return err
	}
	return d.dock(side)
}

// Undock brings back the full window, where it was.
func (a *App) Undock() error {
	d, err := a.dockState()
	if err != nil {
		return err
	}
	d.undock()
	return nil
}

// SetOnTop keeps the window above other windows, or lets go.
func (a *App) SetOnTop(on bool) error {
	d, err := a.dockState()
	if err != nil {
		return err
	}
	d.setOnTop(on)
	return nil
}

// Docked says which edge the window is docked to: "left", "right", or "" for the full window.
func (a *App) Docked() string {
	d, err := a.dockState()
	if err != nil {
		return ""
	}
	return d.docked()
}
