package main

import "testing"

func TestDockRect(t *testing.T) {
	scr := screenInfo{W: 1920, H: 1080}
	bar := insets{Bottom: 40}
	cases := []struct {
		name  string
		scr   screenInfo
		in    insets
		side  string
		width int
		want  box
	}{
		{"left", scr, bar, "left", 360, box{0, 0, 360, 1040}},
		{"right", scr, bar, "right", 360, box{1560, 0, 360, 1040}},
		{"taskbar on the left", scr, insets{Left: 60}, "left", 360, box{60, 0, 360, 1080}},
		{"taskbar on the right", scr, insets{Right: 60}, "right", 360, box{1500, 0, 360, 1080}},
		{"taskbar on top", scr, insets{Top: 40}, "right", 360, box{1560, 40, 360, 1040}},
		{"narrow screen", screenInfo{W: 300, H: 500}, insets{}, "right", 360, box{0, 0, 300, 500}},
	}
	for _, c := range cases {
		got, err := dockRect(c.scr, c.in, c.side, c.width)
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v, %v; want %+v", c.name, got, err, c.want)
		}
	}
	if _, err := dockRect(scr, insets{}, "top", 360); err == nil {
		t.Error("a side other than left or right should fail")
	}
	if _, err := dockRect(scr, insets{Left: 1000, Right: 920}, "left", 360); err == nil {
		t.Error("a screen with no work area should fail")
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
	screens        []screenInfo
	x, y, w, h     int
	minW, minH     int
	onTop, maximed bool
	calls          []string
}

func (f *fakeWin) Screens() ([]screenInfo, error) { return f.screens, nil }
func (f *fakeWin) Position() (int, int)           { return f.x, f.y }
func (f *fakeWin) Size() (int, int)               { return f.w, f.h }
func (f *fakeWin) SetPosition(x, y int)           { f.x, f.y = x, y }
func (f *fakeWin) SetSize(w, h int)               { f.w, f.h = w, h }
func (f *fakeWin) SetMinSize(w, h int)            { f.minW, f.minH = w, h }
func (f *fakeWin) SetOnTop(on bool)               { f.onTop = on }
func (f *fakeWin) Maximised() bool                { return f.maximed }
func (f *fakeWin) Maximise()                      { f.maximed = true; f.calls = append(f.calls, "max") }
func (f *fakeWin) Unmaximise()                    { f.maximed = false; f.calls = append(f.calls, "unmax") }

func newTestDock(f *fakeWin) *dockState {
	d := newDockState(f)
	d.work = func(screenInfo) insets { return insets{Bottom: 40} }
	return d
}

func TestDockAndRestore(t *testing.T) {
	f := &fakeWin{screens: []screenInfo{{Current: true, W: 1920, H: 1080}}, x: 100, y: 50, w: 1200, h: 800, minW: 420, minH: 360}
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
	f := &fakeWin{screens: []screenInfo{{Primary: true, W: 1600, H: 900}}, x: 10, y: 20, w: 1000, h: 700, maximed: true, onTop: true}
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
	d := newTestDock(&fakeWin{})
	if err := d.dock("left"); err == nil {
		t.Error("no screens should fail")
	}
	if d.docked() != "" {
		t.Error("a failed dock must not count as docked")
	}
}
