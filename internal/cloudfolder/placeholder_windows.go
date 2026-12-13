package cloudfolder

import "syscall"

func onlineOnly(p string) bool {
	u, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return false
	}
	a, err := syscall.GetFileAttributes(u)
	if err != nil {
		return false
	}
	return isPlaceholderAttr(a)
}
