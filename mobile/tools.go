//go:build tools

package mobile

// gomobile bind needs its support package in this module (BSD-3).
import _ "golang.org/x/mobile/bind"
