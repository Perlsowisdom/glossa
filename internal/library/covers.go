package library

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/gif" // register decoders
	"image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

const (
	defaultCoverHeight = 300
	maxCoverFile       = 20 << 20
	maxCoverPixels     = 40_000_000
)

// coverDir is the local-only folder of cached thumbnails; empty until RegisterCovers is called.
var coverDir string

// RegisterCovers adds library.cover. Thumbnails are cached in dataDir/covers and never synced.
func RegisterCovers(r *command.Registry, dataDir string) {
	coverDir = filepath.Join(dataDir, "covers")
	r.Add(command.Define("library.cover", "Get a small picture of a book's cover, as an image data URL, "+
		"or none when the book has no cover.", false, cover))
}

// CoverParams selects a book and a thumbnail size.
type CoverParams struct {
	ItemID string `json:"item_id" required:"true" desc:"The id of the book"`
	Size   int    `json:"size,omitempty" desc:"Height in pixels (default 300)"`
}

// CoverResult is a thumbnail or a note that there is none.
type CoverResult struct {
	None    bool   `json:"none,omitempty"`
	DataURL string `json:"data_url,omitempty" desc:"data:image/jpeg;base64,..."`
}

func cover(ctx context.Context, env *command.Env, p CoverParams) (CoverResult, error) {
	if err := needStore(env); err != nil {
		return CoverResult{}, err
	}
	if coverDir == "" {
		return CoverResult{None: true}, nil
	}
	h := p.Size
	if h <= 0 {
		h = defaultCoverHeight
	}
	h = min(h, 1000)
	st, err := newStatus(ctx, env.Store)
	if err != nil {
		return CoverResult{}, err
	}
	rows, err := queryRows(ctx, env.Store, `SELECT folder_id, rel_path, format, COALESCE(sha256, '') AS sha
		FROM files WHERE item_id = ? AND deleted_at IS NULL ORDER BY rel_path`, p.ItemID)
	if err != nil {
		return CoverResult{}, err
	}
	for _, r := range rows {
		dir := st.paths[str(r["folder_id"])]
		if dir == "" {
			continue
		}
		file := filepath.Join(dir, filepath.FromSlash(str(r["rel_path"])))
		return coverOf(p.ItemID, file, str(r["format"]), str(r["sha"]), h), nil
	}
	return CoverResult{None: true}, nil
}

// coverOf answers from the cache when it can, else reads the cover from the file and caches it.
func coverOf(itemID, file, format, sha string, h int) CoverResult {
	if len(sha) > 12 {
		sha = sha[:12]
	}
	if sha == "" {
		sha = "nosha"
	}
	base := filepath.Join(coverDir, fmt.Sprintf("%s-%s", itemID, sha))
	if h != defaultCoverHeight {
		base += fmt.Sprintf("-h%d", h)
	}
	if b, err := os.ReadFile(base + ".jpg"); err == nil {
		return dataURL(b)
	}
	if _, err := os.Stat(base + ".none"); err == nil {
		return CoverResult{None: true}
	}
	src := coverSource(file, format)
	var thumb []byte
	if src != nil {
		thumb = thumbnail(src, h)
	}
	if err := os.MkdirAll(coverDir, 0o755); err == nil {
		dropOld(itemID, sha)
		if thumb != nil {
			_ = os.WriteFile(base+".jpg", thumb, 0o644)
		} else {
			_ = os.WriteFile(base+".none", nil, 0o644)
		}
	}
	if thumb == nil {
		return CoverResult{None: true}
	}
	return dataURL(thumb)
}

func dataURL(b []byte) CoverResult {
	return CoverResult{DataURL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)}
}

// dropOld removes thumbnails of the item made from an earlier version of its file.
func dropOld(itemID, sha string) {
	old, _ := filepath.Glob(filepath.Join(coverDir, itemID+"-*"))
	for _, f := range old {
		if !strings.HasPrefix(filepath.Base(f), itemID+"-"+sha) {
			os.Remove(f)
		}
	}
}

// pruneCovers removes thumbnails whose book is gone.
func pruneCovers(ctx context.Context, s *store.Store) {
	if coverDir == "" {
		return
	}
	entries, err := os.ReadDir(coverDir)
	if err != nil || len(entries) == 0 {
		return
	}
	ids, err := queryStrings(ctx, s, `SELECT id FROM items WHERE deleted_at IS NULL`)
	if err != nil {
		return
	}
	live := map[string]bool{}
	for _, id := range ids {
		live[id] = true
	}
	for _, e := range entries {
		name := e.Name()
		if itemOfCover(name, live) != "" {
			continue
		}
		os.Remove(filepath.Join(coverDir, name))
	}
}

// itemOfCover finds the live item id a thumbnail name starts with, or "".
func itemOfCover(name string, live map[string]bool) string {
	for i := len(name) - 1; i > 0; i-- {
		if name[i] == '-' && live[name[:i]] {
			return name[:i]
		}
	}
	return ""
}

// coverSource returns the raw cover image bytes of a book file, or nil.
func coverSource(file, format string) []byte {
	dir := filepath.Dir(file)
	for _, n := range []string{"cover.jpg", "cover.jpeg", "cover.png"} {
		if b := readLimited(filepath.Join(dir, n)); b != nil {
			return b
		}
	}
	switch format {
	case "epub":
		return epubCover(file)
	case "docx":
		return docxCover(file)
	}
	return nil
}

func readLimited(file string) []byte {
	fi, err := os.Stat(file)
	if err != nil || fi.IsDir() || fi.Size() > maxCoverFile {
		return nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return b
}

func zipImage(zr *zip.Reader, name string) []byte {
	for _, f := range zr.File {
		if f.Name == name {
			if f.UncompressedSize64 > maxCoverFile {
				return nil
			}
			r, err := f.Open()
			if err != nil {
				return nil
			}
			defer r.Close()
			b, _ := io.ReadAll(io.LimitReader(r, maxCoverFile))
			return b
		}
	}
	return nil
}

func docxCover(file string) []byte {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return nil
	}
	defer zr.Close()
	for _, n := range []string{"docProps/thumbnail.jpeg", "docProps/thumbnail.jpg", "docProps/thumbnail.png"} {
		if b := zipImage(&zr.Reader, n); b != nil {
			return b
		}
	}
	return nil
}

func epubCover(file string) []byte {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return nil
	}
	defer zr.Close()
	b, err := zipEntry(&zr.Reader, "META-INF/container.xml")
	if err != nil {
		return nil
	}
	var c struct {
		Rootfiles []struct {
			FullPath string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if xml.Unmarshal(b, &c) != nil || len(c.Rootfiles) == 0 {
		return nil
	}
	opfPath := path.Clean(c.Rootfiles[0].FullPath)
	if b, err = zipEntry(&zr.Reader, opfPath); err != nil {
		return nil
	}
	href := opfCoverHref(b)
	if href == "" {
		return nil
	}
	return zipImage(&zr.Reader, path.Join(path.Dir(opfPath), href))
}

// opfCoverHref finds the cover image's path in a package document: an EPUB 3 cover-image item, else
// the item an EPUB 2 cover meta names, else an image whose id or path says cover.
func opfCoverHref(b []byte) string {
	var pkg struct {
		Meta []xmlElem `xml:"metadata>meta"`
		Item []xmlElem `xml:"manifest>item"`
	}
	if xml.Unmarshal(b, &pkg) != nil {
		return ""
	}
	isImage := func(e xmlElem) bool { return strings.HasPrefix(e.attr("media-type"), "image/") }
	for _, e := range pkg.Item {
		if isImage(e) && strings.Contains(" "+e.attr("properties")+" ", " cover-image ") {
			return unescapeHref(e.attr("href"))
		}
	}
	for _, m := range pkg.Meta {
		if m.attr("name") != "cover" {
			continue
		}
		for _, e := range pkg.Item {
			if e.attr("id") == m.attr("content") && isImage(e) {
				return unescapeHref(e.attr("href"))
			}
		}
	}
	for _, e := range pkg.Item {
		if isImage(e) && (strings.Contains(strings.ToLower(e.attr("id")), "cover") ||
			strings.Contains(strings.ToLower(e.attr("href")), "cover")) {
			return unescapeHref(e.attr("href"))
		}
	}
	return ""
}

func unescapeHref(h string) string {
	if u, err := url.PathUnescape(h); err == nil {
		return u
	}
	return h
}

// thumbnail scales an image to the given height and encodes it as JPEG, or returns nil.
func thumbnail(src []byte, h int) []byte {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxCoverPixels {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil
	}
	w := cfg.Width * h / cfg.Height
	if cfg.Height <= h {
		w, h = cfg.Width, cfg.Height
	}
	if w < 1 {
		w = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	if jpeg.Encode(&out, dst, &jpeg.Options{Quality: 80}) != nil {
		return nil
	}
	return out.Bytes()
}
