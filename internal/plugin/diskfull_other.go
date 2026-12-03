//go:build !windows

package plugin

import "syscall"

// isWindowsDiskFull is false off Windows, where 112 and 39 mean other things (39 is "folder not empty" on Linux).
func isWindowsDiskFull(syscall.Errno) bool { return false }
