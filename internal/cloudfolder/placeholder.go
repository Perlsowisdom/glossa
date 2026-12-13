package cloudfolder

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The attributes Windows gives a file a cloud app has not downloaded. Reading them does not start a download.
const (
	attrOffline         = 0x00001000 // FILE_ATTRIBUTE_OFFLINE
	attrRecallOnOpen    = 0x00040000 // FILE_ATTRIBUTE_RECALL_ON_OPEN
	attrRecallOnDataAcc = 0x00400000 // FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS
)

// isPlaceholderAttr says whether Windows file attributes mark a file that is only in the cloud.
func isPlaceholderAttr(a uint32) bool {
	return a&(attrOffline|attrRecallOnOpen|attrRecallOnDataAcc) != 0
}

// OnlineOnlyError says a file is only in the cloud: the cloud app has not downloaded it to this computer.
type OnlineOnlyError struct{ Path string }

func (e *OnlineOnlyError) Error() string { return OnlineOnlyMessage }

// Check returns an *OnlineOnlyError when the file at p is only in the cloud, and nil otherwise (also when it cannot be
// told). It never opens the file, so it never starts a download.
func Check(p string) error {
	if OnlineOnly(p) {
		return &OnlineOnlyError{Path: p}
	}
	return nil
}

// OnlineOnly reports whether the file at p is a placeholder for a file that is only in the cloud. On Windows it reads the
// file's attributes (recall on data access, recall on open, offline). On macOS it looks for the ".name.icloud" stand-in
// iCloud leaves in place of the file. Elsewhere it is false.
func OnlineOnly(p string) bool { return onlineOnly(p) }

// ICloudStubFor is the name iCloud gives the stand-in for a file that is only in iCloud: a dot, the file's name and
// ".icloud".
func ICloudStubFor(name string) string { return "." + name + ".icloud" }

// IsICloudStub says whether a file name is an iCloud stand-in, so the file it stands for is only in the cloud.
func IsICloudStub(name string) bool {
	return len(name) > len(".x.icloud") && strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".icloud")
}

// iCloudStubExists says whether iCloud left a stand-in for the file at p and the file itself is not there.
func iCloudStubExists(p string) bool {
	dir, name := filepath.Split(p)
	if _, err := os.Lstat(p); err == nil {
		return false
	}
	_, err := os.Lstat(filepath.Join(dir, ICloudStubFor(name)))
	return err == nil
}

// CountOnlineOnly counts the files under dir that are only in the cloud, looking at no more than limit entries. It
// reads names and attributes only. A folder it cannot read counts as none.
func CountOnlineOnly(dir string, limit int) int {
	n, seen := 0, 0
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if seen++; seen > limit {
			return fs.SkipAll
		}
		if d.IsDir() {
			return nil
		}
		if IsICloudStub(d.Name()) || onlineOnly(p) {
			n++
		}
		return nil
	})
	return n
}
