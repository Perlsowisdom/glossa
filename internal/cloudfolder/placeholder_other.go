//go:build !windows

package cloudfolder

import "runtime"

// onlineOnly is the ".icloud" stand-in check on macOS, and false elsewhere (Linux has no cloud app that leaves one).
func onlineOnly(p string) bool { return runtime.GOOS == "darwin" && iCloudStubExists(p) }
