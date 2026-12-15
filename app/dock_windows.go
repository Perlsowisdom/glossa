//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const spiGetWorkArea = 0x0030

type winRect struct{ Left, Top, Right, Bottom int32 }

// workInsets is the taskbar's share of the primary screen: the difference between the screen and the system's work
// area (SPI_GETWORKAREA, in physical pixels), turned into logical pixels. Other screens have none counted: the call
// only describes the primary one.
func workInsets(s screenInfo) insets {
	if !s.Primary || s.PhysW <= 0 || s.PhysH <= 0 || s.W <= 0 || s.H <= 0 {
		return insets{}
	}
	var wa winRect
	proc := windows.NewLazySystemDLL("user32.dll").NewProc("SystemParametersInfoW")
	if ok, _, _ := proc.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0); ok == 0 {
		return insets{}
	}
	sx, sy := float64(s.PhysW)/float64(s.W), float64(s.PhysH)/float64(s.H)
	in := insets{
		Left:   int(float64(wa.Left)/sx + 0.5),
		Top:    int(float64(wa.Top)/sy + 0.5),
		Right:  int(float64(int32(s.PhysW)-wa.Right)/sx + 0.5),
		Bottom: int(float64(int32(s.PhysH)-wa.Bottom)/sy + 0.5),
	}
	if in.Left < 0 || in.Top < 0 || in.Right < 0 || in.Bottom < 0 {
		return insets{}
	}
	return in
}
