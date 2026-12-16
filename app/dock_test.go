package main

import (
	"errors"
	"testing"
)

func TestDockRect(t *testing.T) {
	cases := []struct {
		name  string
		area  box
		scale float64
		side  string
		width int
		want  box
	}{
		{"left, taskbar at the bottom", box{0, 0, 1920, 1040}, 1, "left", 360, box{0, 0, 360, 1040}},
		{"right, taskbar at the bottom", box{0, 0, 1920, 1040}, 1, "right", 360, box{1560, 0, 360, 1040}},
		{"taskbar on the left", box{60, 0, 1860, 1080}, 1, "left", 360, box{60, 0, 360, 1080}},
		{"taskbar on the right", box{0, 0, 1860, 1080}, 1, "right", 360, box{1500, 0, 360, 1080}},
		{"taskbar on top", box{0, 40, 1920, 1040}, 1, "right", 360, box{1560, 40, 360, 1040}},
		{"narrow screen", box{0, 0, 300, 500}, 1, "right", 360, box{0, 0, 300, 500}},
		{"125 percent", box{0, 0, 2400, 1300}, 1.25, "right", 360, box{1950, 0, 450, 1300}},
		{"150 percent", box{0, 0, 2880, 1560}, 1.5, "left", 360, box{0, 0, 540, 1560}},
		{"second monitor to the right", box{1920, 0, 2560, 1400}, 1, "left", 360, box{1920, 0, 360, 1400}},
		{"second monitor to the left, right edge", box{-2560, 0, 2560, 1400}, 1, "right", 360, box{-360, 0, 360, 1400}},
		{"monitor above, scaled", box{-300, -1500, 2880, 1460}, 1.5, "right", 360, box{2040, -1500, 540, 1460}},
		{"no scale given counts as 1", box{0, 0, 1000, 800}, 0, "left", 360, box{0, 0, 360, 800}},
	}
	for _, c := range cases {
		got, err := dockRect(c.area, c.scale, c.side, c.width)
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v, %v; want %+v", c.name, got, err, c.want)
		}
	}
	if _, err := dockRect(box{0, 0, 1920, 1080}, 1, "top", 360); err == nil {
		t.Error("a side other than left or right should fail")
	}
	if _, err := dockRect(box{0, 0, 0, 1080}, 1, "left", 360); err == nil {
		t.Error("a screen with no work area should fail")
	}
}

func TestGrowForBorders(t *testing.T) {
	if got := growForBorders(box{100, 0, 360, 1040}, 7, 0, 7, 7); got != (box{93, 0, 374, 1047}) {
		t.Errorf("got %+v", got)
	}
	if got := growForBorders(box{1, 2, 3, 4}, -1, 0, 0, 0); got != (box{1, 2, 3, 4}) {
		t.Errorf("odd borders should leave the box alone: %+v", got)
	}
}

func TestPickScreen(t *testing.T) {
	a, b := screenInfo{W: 1, Primary: true}, screenInfo{W: 2, Current: true}
	if s, ok := pickScreen([]screenInfo{a, b}); !ok || s.W != 2 {
		t.Errorf("current screen not picked: %+v", s)
	}
	if s, _ := pickScreen([]screenInfo{{W: 3}, a}); s.W != 1 {
		t.Errorf("primary not picked: %+v", s)
	}
	if s, _ := pickScreen([]screenInfo{{W: 3}, {W: 4}}); s.W != 3 {
		t.Errorf("first not picked: %+v", s)
	}
	if _, ok := pickScreen(nil); ok {
		t.Error("no screens should give none")
	}
}

type fakeWin struct {
	area           box // the work area of the monitor the window is on
	scale          float64
	noArea         bool
	placeErr       error
	x, y, w, h     int
	minW, minH     int
	onTop, maximed bool
	calls          []string
}

func (f *fakeWin) WorkArea() (box, float64, error) {
	if f.noArea {
		return box{}, 1, errors.New("no screen found")
	}
	return f.area, f.scale, nil
}
func (f *fakeWin) Bounds() box { return box{f.x, f.y, f.w, f.h} }
func (f *fakeWin) Place(b box) error {
	if f.placeErr != nil {
		return f.placeErr
	}
	f.x, f.y, f.w, f.h = b.X, b.Y, b.W, b.H
	return nil
}
func (f *fakeWin) SetMinSize(w, h int) { f.minW, f.minH = w, h }
func (f *fakeWin) SetOnTop(on bool)    { f.onTop = on }
func (f *fakeWin) Maximised() bool     { return f.maximed }
func (f *fakeWin) Maximise()           { f.maximed = true; f.calls = append(f.calls, "max") }
func (f *fakeWin) Unmaximise()         { f.maximed = false; f.calls = append(f.calls, "unmax") }

func newTestDock(f *fakeWin) *dockState { return newDockState(f) }

func TestDockAndRestore(t *testing.T) {
	f := &fakeWin{area: box{0, 0, 1920, 1040}, scale: 1, x: 100, y: 50, w: 1200, h: 800, minW: 420, minH: 360}
	d := newTestDock(f)
	if err := d.dock("right"); err != nil {
		t.Fatal(err)
	}
	if f.x != 1560 || f.y != 0 || f.w != 360 || f.h != 1040 || !f.onTop || f.minW != dockMinWidth || d.docked() != "right" {
		t.Errorf("docked window wrong: %+v", f)
	}
	// Moving to the other edge keeps the remembered full window.
	if err := d.dock("left"); err != nil {
		t.Fatal(err)
	}
	if f.x != 0 || d.docked() != "left" {
		t.Errorf("moved window wrong: %+v", f)
	}
	d.undock()
	if f.x != 100 || f.y != 50 || f.w != 1200 || f.h != 800 || f.onTop || f.minW != fullMinWidth || d.docked() != "" {
		t.Errorf("restored window wrong: %+v", f)
	}
	d.undock() // not docked: nothing happens
}

func TestDockRestoresMaximisedAndOnTop(t *testing.T) {
	f := &fakeWin{area: box{0, 0, 1600, 860}, scale: 1, x: 10, y: 20, w: 1000, h: 700, maximed: true, onTop: true}
	d := newTestDock(f)
	d.onTop = true
	if err := d.dock("left"); err != nil {
		t.Fatal(err)
	}
	if f.maximed || len(f.calls) == 0 || f.calls[0] != "unmax" {
		t.Errorf("a maximised window must be restored first: %+v", f)
	}
	d.setOnTop(false)
	if f.onTop {
		t.Error("keep on top should turn off while docked")
	}
	d.undock()
	if !f.maximed || !f.onTop || f.x != 10 || f.w != 1000 {
		t.Errorf("maximised and on-top state not restored: %+v", f)
	}
}

func TestDockNoScreen(t *testing.T) {
	d := newTestDock(&fakeWin{noArea: true})
	if err := d.dock("left"); err == nil {
		t.Error("no screen should fail")
	}
	if d.docked() != "" {
		t.Error("a failed dock must not count as docked")
	}
}

func TestDockOnSecondScaledMonitor(t *testing.T) {
	f := &fakeWin{area: box{2560, -200, 2880, 1560}, scale: 1.5, x: 2700, y: 100, w: 1800, h: 1200}
	d := newTestDock(f)
	if err := d.dock("right"); err != nil {
		t.Fatal(err)
	}
	if f.x != 2560+2880-540 || f.y != -200 || f.w != 540 || f.h != 1560 {
		t.Errorf("docked on the second monitor wrong: %+v", f)
	}
	d.undock()
	if f.x != 2700 || f.y != 100 || f.w != 1800 || f.h != 1200 {
		t.Errorf("restored on the second monitor wrong: %+v", f)
	}
}

func TestDockFailureLeavesWindowAsItWas(t *testing.T) {
	f := &fakeWin{area: box{0, 0, 1600, 860}, scale: 1, x: 10, y: 20, w: 1000, h: 700, maximed: true, minW: fullMinWidth, minH: fullMinHeight}
	f.placeErr = errors.New("denied")
	d := newTestDock(f)
	err := d.dock("left")
	if err == nil {
		t.Fatal("a failed move must be reported")
	}
	if d.docked() != "" || f.onTop || !f.maximed || f.minW != fullMinWidth || f.x != 10 || f.w != 1000 {
		t.Errorf("window not left as it was: %+v", f)
	}
}
