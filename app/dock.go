package main

import (
	"context"
	"errors"
	"fmt"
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

// screenInfo is one screen as the Wails runtime reports it (used where the window can only be placed in logical pixels).
type screenInfo struct {
	Current, Primary bool
	W, H             int // logical size
}

// dockRect is where the strip goes: the full height of the monitor's work area (the taskbar is not in it), width
// logical pixels wide at the given scale (never wider than the work area), against the chosen edge. area is in the
// pixels the window is placed in, and scale says how many of them make one logical pixel (1.5 at 150% display scaling).
func dockRect(area box, scale float64, side string, width int) (box, error) {
	if side != sideLeft && side != sideRight {
		return box{}, errors.New("dock side must be left or right")
	}
	if area.W <= 0 || area.H <= 0 {
		return box{}, errors.New("the screen has no room to dock to")
	}
	if scale <= 0 {
		scale = 1
	}
	w := int(float64(width)*scale + 0.5)
	if w > area.W {
		w = area.W
	}
	r := box{X: area.X, Y: area.Y, W: w, H: area.H}
	if side == sideRight {
		r.X = area.X + area.W - w
	}
	return r, nil
}

// growForBorders is the window rectangle that makes the visible window fill r, when the window has invisible
// resize borders (Windows 10 and 11 keep some outside the visible frame): inL.. are how far the window rectangle
// reaches past the visible frame on each side.
func growForBorders(r box, inL, inT, inR, inB int) box {
	if inL < 0 || inT < 0 || inR < 0 || inB < 0 {
		return r
	}
	return box{X: r.X - inL, Y: r.Y - inT, W: r.W + inL + inR, H: r.H + inT + inB}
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

// dockWindow is the window runtime the dock needs; tests use a fake. Boxes are in the window's own placing pixels
// (physical screen pixels on Windows, where one monitor can be scaled differently from the next; logical elsewhere).
type dockWindow interface {
	// WorkArea is the work area of the monitor the window is on, and how many placing pixels make a logical pixel.
	WorkArea() (area box, scale float64, err error)
	Bounds() box
	Place(b box) error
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
	side  string // "" when not docked
	full  box
	max   bool // the full window was maximised
	onTop bool // keep on top, as the person last set it
	was   bool // keep on top before docking
}

func newDockState(w dockWindow) *dockState {
	return &dockState{win: w}
}

// dock moves the window to side. Docked already, it moves to the other edge and keeps the remembered full window.
// When it fails the window is left as it was.
func (d *dockState) dock(side string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	area, scale, err := d.win.WorkArea()
	if err != nil {
		return fmt.Errorf("could not find the screen: %w", err)
	}
	r, err := dockRect(area, scale, side, dockWidth)
	if err != nil {
		return err
	}
	first := d.side == ""
	if first {
		d.max = d.win.Maximised()
		if d.max {
			d.win.Unmaximise()
		}
		d.full = d.win.Bounds()
		d.was = d.onTop
		d.onTop = true
		d.win.SetOnTop(true)
	}
	d.win.SetMinSize(dockMinWidth, fullMinHeight)
	if err := d.win.Place(r); err != nil {
		if first {
			d.restore()
		}
		return fmt.Errorf("could not move the window: %w", err)
	}
	d.side = side
	return nil
}

// restore puts the full window back as remembered (the caller holds the lock and sets side).
func (d *dockState) restore() {
	d.win.SetMinSize(fullMinWidth, fullMinHeight)
	_ = d.win.Place(d.full)
	if d.max {
		d.win.Maximise()
	}
	d.onTop = d.was
	d.win.SetOnTop(d.onTop)
}

// undock puts the full window back where it was (maximised again if it was), and its keep-on-top choice.
func (d *dockState) undock() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.side == "" {
		return
	}
	d.restore()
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
