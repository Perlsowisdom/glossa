//go:build !windows

package main

// workInsets: off Windows the whole screen is used (the window system keeps its bars out of the way itself).
func workInsets(screenInfo) insets { return insets{} }
