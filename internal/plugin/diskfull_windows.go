package plugin

import "syscall"

// isWindowsDiskFull reports Windows' own disk-full errors: ERROR_DISK_FULL (112) and ERROR_HANDLE_DISK_FULL (39).
func isWindowsDiskFull(errno syscall.Errno) bool { return errno == 112 || errno == 39 }
