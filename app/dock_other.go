//go:build !windows

package main

import (
	"errors"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Off Windows the window is placed in logical pixels, relative to the screen it is on, and the whole screen is the work
// area (the window system keeps its bars out of the way itself).

func (w wailsWindow) WorkArea() (box, float64, error) {
	all, err := runtime.ScreenGetAll(w.ctx)
	if err != nil {
		return box{}, 1, err
	}
	out := make([]screenInfo, 0, len(all))
	for _, s := range all {
		si := screenInfo{Current: s.IsCurrent, Primary: s.IsPrimary, W: s.Size.Width, H: s.Size.Height}
		if si.W == 0 || si.H == 0 { // older reports only had Width and Height
			si.W, si.H = s.Width, s.Height
		}
		out = append(out, si)
	}
	scr, ok := pickScreen(out)
	if !ok {
		return box{}, 1, errors.New("no screen found")
	}
	return box{W: scr.W, H: scr.H}, 1, nil
}

func (w wailsWindow) Bounds() box {
	x, y := runtime.WindowGetPosition(w.ctx)
	wd, h := runtime.WindowGetSize(w.ctx)
	return box{x, y, wd, h}
}

func (w wailsWindow) Place(b box) error {
	runtime.WindowSetSize(w.ctx, b.W, b.H)
	runtime.WindowSetPosition(w.ctx, b.X, b.Y)
	return nil
}
