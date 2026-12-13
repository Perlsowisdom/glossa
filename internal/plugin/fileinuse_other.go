//go:build !windows

package plugin

import "syscall"

// isWindowsFileInUse is false away from Windows, where a file that is open can still be deleted.
func isWindowsFileInUse(syscall.Errno) bool { return false }
