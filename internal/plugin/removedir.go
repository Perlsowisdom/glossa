package plugin

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// removeDir deletes a plugin's folder. On Windows a file cannot be deleted while anything has it open, and a
// plugin's files are opened briefly by others all the time: the interface re-reading the plugin list, a virus
// scanner looking at files just written. So a delete that meets a file in use is tried again for a short while
// before it fails. Anything else fails at once.
func removeDir(dir string) error {
	var err error
	wait := 20 * time.Millisecond
	for deadline := time.Now().Add(removeDirFor); ; {
		if err = os.RemoveAll(dir); err == nil || !fileInUse(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(wait)
		if wait < 250*time.Millisecond {
			wait *= 2
		}
	}
}

// removeDirFor is how long removeDir keeps trying.
var removeDirFor = 5 * time.Second

func fileInUse(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && isWindowsFileInUse(errno)
}
