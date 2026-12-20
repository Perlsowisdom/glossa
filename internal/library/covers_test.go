package library

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testImage(t *testing.T, w, h int, asPNG bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{200, 30, 30, 255})
		}
	}
	var b bytes.Buffer
	var err error
	if asPNG {
		err = png.Encode(&b, img)
	} else {
		err = jpeg.Encode(&b, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func writeZipBytes(t *testing.T, file string, entries map[string][]byte) {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for n, body := range entries {
		w, _ := zw.Create(n)
		w.Write(body)
	}
	zw.Close()
	if err := os.WriteFile(file, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func useCoverDir(t *testing.T) {
	t.Helper()
	old := coverDir
	coverDir = filepath.Join(t.TempDir(), "covers")
	t.Cleanup(func() { coverDir = old })
}

func decodeURL(t *testing.T, r CoverResult) image.Config {
	t.Helper()
	const p = "data:image/jpeg;base64,"
	if r.None || !strings.HasPrefix(r.DataURL, p) {
		t.Fatalf("expected a cover, got %+v", r)
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(r.DataURL, p))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestCoverCalibreSibling(t *testing.T) {
	useCoverDir(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "metadata.opf"), "<package/>")
	if err := os.WriteFile(filepath.Join(dir, "cover.jpg"), testImage(t, 600, 900, false), 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "Book.pdf")
	writeFile(t, file, "%PDF-1.4")
	cfg := decodeURL(t, coverOf("it1", file, "pdf", "abcdef0123456789", 300))
	if cfg.Height != 300 || cfg.Width != 200 {
		t.Fatalf("thumbnail is %dx%d, want 200x300", cfg.Width, cfg.Height)
	}
	// The cache answers after the source is gone.
	os.Remove(filepath.Join(dir, "cover.jpg"))
	decodeURL(t, coverOf("it1", file, "pdf", "abcdef0123456789", 300))
}

func TestCoverEPUB3AndEPUB2(t *testing.T) {
	useCoverDir(t)
	dir := t.TempDir()
	img := testImage(t, 100, 150, true)
	opf3 := `<package><metadata/><manifest><item id="x" href="img%20s/c.png" media-type="image/png" properties="cover-image"/></manifest></package>`
	opf2 := `<package><metadata><meta name="cover" content="c1"/></metadata><manifest><item id="c1" href="pic.png" media-type="image/png"/></manifest></package>`
	for name, tc := range map[string]struct {
		opf, entry string
	}{"three.epub": {opf3, "OEBPS/img s/c.png"}, "two.epub": {opf2, "OEBPS/pic.png"}} {
		file := filepath.Join(dir, name)
		writeZipBytes(t, file, map[string][]byte{
			"META-INF/container.xml": []byte(containerXML),
			"OEBPS/content.opf":      []byte(tc.opf),
			tc.entry:                 img,
		})
		cfg := decodeURL(t, coverOf(name, file, "epub", "sha-"+name, 300))
		if cfg.Width != 100 || cfg.Height != 150 {
			t.Fatalf("%s: small cover should keep its size, got %dx%d", name, cfg.Width, cfg.Height)
		}
	}
}

func TestCoverDOCXThumbnail(t *testing.T) {
	useCoverDir(t)
	file := filepath.Join(t.TempDir(), "a.docx")
	writeZipBytes(t, file, map[string][]byte{"docProps/thumbnail.jpeg": testImage(t, 80, 100, false)})
	decodeURL(t, coverOf("d1", file, "docx", "feedfeedfeedfeed", 300))
}

func TestCoverNoneIsCachedAndNewFileReplaces(t *testing.T) {
	useCoverDir(t)
	file := filepath.Join(t.TempDir(), "a.txt")
	writeFile(t, file, "hello")
	if r := coverOf("n1", file, "txt", "aaaaaaaaaaaa", 300); !r.None {
		t.Fatalf("a text file has no cover, got %+v", r)
	}
	if _, err := os.Stat(filepath.Join(coverDir, "n1-aaaaaaaaaaaa.none")); err != nil {
		t.Fatal("none marker not written")
	}
	// A changed file (new sha) is looked at again and the old marker goes.
	writeFile(t, filepath.Join(filepath.Dir(file), "cover.png"), string(testImage(t, 10, 10, true)))
	decodeURL(t, coverOf("n1", file, "txt", "bbbbbbbbbbbb", 300))
	if _, err := os.Stat(filepath.Join(coverDir, "n1-aaaaaaaaaaaa.none")); err == nil {
		t.Fatal("old marker kept")
	}
}

func TestCoverRefusesHugeImage(t *testing.T) {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 7000, 7000)))
	if thumbnail(b.Bytes(), 300) != nil {
		t.Fatal("a 49 megapixel image should be refused")
	}
}

func TestPruneCoversKeepsLiveBooks(t *testing.T) {
	useCoverDir(t)
	r, env := setup(t)
	dir := t.TempDir()
	writeEPUB(t, filepath.Join(dir, "a.epub"), epubOPF)
	addAndScan(t, r, env, dir)
	var items ItemsResult
	must(t, r, env, "library.items", obj{}, &items)
	if len(items.Items) != 1 {
		t.Fatalf("want 1 book, got %d", len(items.Items))
	}
	id := items.Items[0].ID
	os.MkdirAll(coverDir, 0o755)
	live, gone := filepath.Join(coverDir, id+"-aaaaaaaaaaaa.jpg"), filepath.Join(coverDir, "gone-bbbbbbbbbbbb.none")
	writeFile(t, live, "x")
	writeFile(t, gone, "")
	pruneCovers(t.Context(), env.Store)
	if _, err := os.Stat(live); err != nil {
		t.Fatal("live thumbnail removed")
	}
	if _, err := os.Stat(gone); err == nil {
		t.Fatal("orphan thumbnail kept")
	}
}
