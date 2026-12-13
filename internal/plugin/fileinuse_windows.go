package plugin

import "syscall"

// isWindowsFileInUse reports the errors Windows gives for a file another program has open: ERROR_ACCESS_DENIED (5),
// ERROR_SHARING_VIOLATION (32) and ERROR_LOCK_VIOLATION (33).
func isWindowsFileInUse(errno syscall.Errno) bool { return errno == 5 || errno == 32 || errno == 33 }
