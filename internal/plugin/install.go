package plugin

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Limits on what a plugin folder or zip may hold.
const (
	MaxFiles      = 200
	MaxFileBytes  = 5 << 20
	MaxTotalBytes = 20 << 20
)

var errTooBig = errors.New("it holds too much (more than 200 files or 20 MB)")

// copyOut keeps count of what has been written, so a zip that lies about its sizes cannot fill the disk.
type budget struct{ files, bytes int64 }

func (b *budget) file(size int64) error {
	b.files++
	b.bytes += size
	if b.files > MaxFiles || b.bytes > MaxTotalBytes || size > MaxFileBytes {
		return errTooBig
	}
	return nil
}

// safeEntry checks one name from a zip: a relative path inside the folder, with no "..", drive, backslash or
// stream name.
func safeEntry(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("the file name %q is not allowed", name)
	}
	clean := path.Clean(name)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("the file name %q is not allowed", name)
	}
	return clean, nil
}

// UnzipSafely unpacks a plugin zip into dest. It refuses paths outside dest, links, repeated names, and
// archives with too many files or too much data (counting what is really written, not what the headers say).
// A zip whose only content is one folder is unpacked from inside that folder.
func UnzipSafely(zipPath, dest string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return errors.New("that is not a zip file Glossa can read")
	}
	defer zr.Close()
	if len(zr.File) > MaxFiles*2 {
		return errTooBig
	}
	prefix := commonFolder(zr.File)
	seen := map[string]bool{}
	var b budget
	for _, f := range zr.File {
		name, err := safeEntry(f.Name)
		if err != nil {
			return err
		}
		if f.Mode()&(fs.ModeSymlink|fs.ModeIrregular|fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket) != 0 {
			return fmt.Errorf("the zip holds a link or special file (%s), which is not allowed", name)
		}
		name = strings.TrimPrefix(name, prefix)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("the zip holds %s twice", name)
		}
		seen[key] = true
		target := filepath.Join(dest, filepath.FromSlash(name))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := b.file(int64(f.UncompressedSize64)); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := extractOne(f, target, &b); err != nil {
			return err
		}
	}
	return nil
}

func extractOne(f *zip.File, target string, b *budget) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(rc, MaxFileBytes+1))
	cerr := out.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	if n > MaxFileBytes {
		return errTooBig
	}
	b.bytes += n - int64(f.UncompressedSize64) // the real size replaces what the header said
	if b.bytes > MaxTotalBytes {
		return errTooBig
	}
	return nil
}

// commonFolder is "dir/" when every entry is inside one folder that holds plugin.json, else "".
func commonFolder(files []*zip.File) string {
	prefix := ""
	hasManifest := false
	for _, f := range files {
		name := strings.TrimPrefix(path.Clean(strings.ReplaceAll(f.Name, "\\", "/")), "/")
		if name == "plugin.json" {
			return ""
		}
		first, rest, ok := strings.Cut(name, "/")
		if !ok && f.FileInfo().IsDir() {
			first, rest, ok = name, "", true
		}
		if !ok {
			return ""
		}
		if prefix == "" {
			prefix = first + "/"
		} else if prefix != first+"/" {
			return ""
		}
		if rest == "plugin.json" {
			hasManifest = true
		}
	}
	if hasManifest {
		return prefix
	}
	return ""
}

// CopyFolder copies a plugin folder into dest, with the same limits as a zip, and refuses links.
func CopyFolder(src, dest string) error {
	var b budget
	root, err := os.Stat(src)
	if err != nil || !root.IsDir() {
		return errors.New("that is not a folder")
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if rel == "." {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		if st.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return fmt.Errorf("the folder holds a link (%s), which is not allowed", filepath.ToSlash(rel))
		}
		target := filepath.Join(dest, rel)
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return os.MkdirAll(target, 0o755)
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("%s is not an ordinary file", filepath.ToSlash(rel))
		}
		if err := b.file(st.Size()); err != nil {
			return err
		}
		return copyFile(p, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, io.LimitReader(in, MaxFileBytes+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// copyFS copies a folder from an embedded file system.
func copyFS(fsys fs.FS, root, dest string) error {
	return fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, root), "/")
		if rel == "" {
			return nil
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}

// stage unpacks a plugin folder or zip into a new folder next to the installed plugins and returns it.
// The caller removes it.
func (m *Manager) stage(src string) (string, error) {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(m.dir, ".staging-")
	if err != nil {
		return "", err
	}
	st, err := os.Stat(src)
	switch {
	case err != nil:
		err = errors.New("that file or folder cannot be found")
	case st.IsDir():
		err = CopyFolder(src, dir)
	case strings.HasSuffix(strings.ToLower(src), ".zip"):
		err = UnzipSafely(src, dir)
	default:
		err = errors.New("choose a plugin folder or a .zip file")
	}
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}
