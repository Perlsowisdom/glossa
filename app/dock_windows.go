//go:build windows

package main

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// On Windows the window is placed with Win32 directly, in physical pixels on the whole desktop. Wails' own
// WindowSetPosition adds the work area's corner and takes physical pixels while WindowSetSize takes logical ones, which
// is wrong on the taskbar's side, on a second monitor and when the screen is scaled.

const (
	monitorDefaultToNearest = 2
	swpNoZOrder             = 0x0004
	swpNoActivate           = 0x0010
	dwmwaExtendedFrameBound = 9
)

var (
	dwmapi                 = windows.NewLazySystemDLL("dwmapi.dll")
	procMonitorFromWindow  = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfo     = user32.NewProc("GetMonitorInfoW")
	procGetWindowRect      = user32.NewProc("GetWindowRect")
	procSetWindowPos       = user32.NewProc("SetWindowPos")
	procGetDpiForWindow    = user32.NewProc("GetDpiForWindow")
	procDwmGetWindowAttrib = dwmapi.NewProc("DwmGetWindowAttribute")
)

type winRect struct{ Left, Top, Right, Bottom int32 }

type monitorInfo struct {
	Size    uint32
	Monitor winRect
	Work    winRect
	Flags   uint32
}

func (r winRect) box() box {
	return box{int(r.Left), int(r.Top), int(r.Right - r.Left), int(r.Bottom - r.Top)}
}

// WorkArea is the work area (the monitor without the taskbar) of the monitor the window is on, in physical pixels on
// the desktop, and that monitor's scale (its DPI over 96).
func (w wailsWindow) WorkArea() (box, float64, error) {
	h, err := ownWindow() // screenshot_windows.go: the largest visible window of this process
	if err != nil {
		return box{}, 1, err
	}
	mon, _, _ := procMonitorFromWindow.Call(h, monitorDefaultToNearest)
	if mon == 0 {
		return box{}, 1, errors.New("the window's monitor was not found")
	}
	info := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return box{}, 1, errors.New("the monitor's size could not be read")
	}
	scale := 1.0
	if procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(h); dpi != 0 {
			scale = float64(dpi) / 96
		}
	}
	return info.Work.box(), scale, nil
}

// borders is how far the window rectangle reaches past the visible frame on each side (the invisible resize borders).
func borders(h uintptr) (outer winRect, l, t, r, b int) {
	procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&outer)))
	var frame winRect
	if hr, _, _ := procDwmGetWindowAttrib.Call(h, dwmwaExtendedFrameBound, uintptr(unsafe.Pointer(&frame)), unsafe.Sizeof(frame)); hr == 0 {
		l, t, r, b = int(frame.Left-outer.Left), int(frame.Top-outer.Top), int(outer.Right-frame.Right), int(outer.Bottom-frame.Bottom)
	}
	return
}

// Bounds is the window's visible frame (what Place takes back), so a window put back where it was does not drift.
func (w wailsWindow) Bounds() box {
	h, err := ownWindow() // screenshot_windows.go: the largest visible window of this process
	if err != nil {
		return box{}
	}
	outer, l, t, r, b := borders(h)
	o := outer.box()
	return box{o.X + l, o.Y + t, o.W - l - r, o.H - t - b}
}

// Place puts the window's visible frame on b (the invisible resize borders reach outside it).
func (w wailsWindow) Place(b box) error {
	h, err := ownWindow() // screenshot_windows.go: the largest visible window of this process
	if err != nil {
		return err
	}
	_, l, t, r, bt := borders(h)
	target := growForBorders(b, l, t, r, bt)
	if ok, _, e := procSetWindowPos.Call(h, 0, uintptr(target.X), uintptr(target.Y), uintptr(target.W), uintptr(target.H), swpNoZOrder|swpNoActivate); ok == 0 {
		return e
	}
	return nil
}
