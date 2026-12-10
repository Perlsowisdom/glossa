package export_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/picture"
)

func samplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := 0; x < 40; x++ {
		for y := 0; y < 20; y++ {
			img.Set(x, y, color.RGBA{uint8(x * 6), 40, 160, 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

const sampleSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><script>x()</script><rect width="10" height="10" fill="red"/></svg>`

func (e *env) addPicture(data []byte) picture.AddResult {
	e.t.Helper()
	r, err := picture.Add(context.Background(), e.env.Store, data) //nolint
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

// A note's pictures reach every export: Markdown writes them beside the file and links them, HTML embeds them, Word and
// PDF draw PNG, JPEG and GIF and keep the caption of an SVG, and nothing carries the SVG's script.
func TestPicturesInEveryExport(t *testing.T) {
	e := setup(t)
	p := e.addPicture(samplePNG(t))
	s := e.addPicture([]byte(sampleSVG))
	body := "Before\n\n" + picture.Ref{ID: p.ID, Caption: "Paul's journeys", Width: 300}.Line() + "\n\n" + picture.Ref{ID: s.ID, Caption: "Diagram"}.Line() + "\n\nAfter"
	var note struct{ ID string }
	e.must("note.create", map[string]any{"title": "Maps", "body": body}, &note)
	src := []map[string]any{{"kind": "note", "id": note.ID}}

	res, md := e.make("md", src, nil)
	dir := filepath.Join(filepath.Dir(res.Path), strings.TrimSuffix(filepath.Base(res.Path), ".md")+" pictures")
	name := p.ID[:12] + ".png"
	if !bytes.Contains(md, []byte("(Maps%20pictures/"+name+")")) || !strings.Contains(string(md), "![Paul's journeys]") {
		t.Errorf("Markdown does not link the picture:\n%s", md)
	}
	written, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || !bytes.Equal(written, samplePNG(t)) {
		t.Errorf("the picture was not written beside the file: %v", err)
	}
	svgFile, err := os.ReadFile(filepath.Join(dir, s.ID[:12]+".svg"))
	if err != nil || bytes.Contains(svgFile, []byte("script")) {
		t.Errorf("exported SVG: %v %s", err, svgFile)
	}

	_, page := e.make("html", src, nil)
	if !bytes.Contains(page, []byte(`<img src="data:image/png;base64,`+base64.StdEncoding.EncodeToString(samplePNG(t))[:40])) ||
		!bytes.Contains(page, []byte("<figcaption")) || bytes.Contains(page, []byte("x()")) {
		t.Errorf("HTML does not embed the pictures:\n%.600s", page)
	}

	_, docx := e.make("docx", src, nil)
	z, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatal(err)
	}
	var media, doc int
	var docXML string
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "word/media/") {
			media++
		}
		if f.Name == "word/document.xml" {
			rc, _ := f.Open()
			var b bytes.Buffer
			b.ReadFrom(rc)
			docXML = b.String()
			doc++
		}
	}
	if media != 1 || !strings.Contains(docXML, "<w:drawing>") || !strings.Contains(docXML, "[picture: Diagram]") {
		t.Errorf("Word: %d media files; drawing=%v\n%.400s", media, strings.Contains(docXML, "<w:drawing>"), docXML)
	}

	res2, pdfData := e.make("pdf", src, nil)
	if !bytes.HasPrefix(pdfData, []byte("%PDF-")) || !bytes.Contains(pdfData, []byte("/Subtype /Image")) {
		t.Errorf("the PDF has no image")
	}
	if len(res2.Warnings) == 0 || !strings.Contains(strings.Join(res2.Warnings, " "), "SVG") {
		t.Errorf("the PDF should say the SVG was left as its caption: %v", res2.Warnings)
	}
}

// A picture whose bytes are still on their way is left out with a warning and its caption, not an error.
func TestExportWithPictureNotHereYet(t *testing.T) {
	e := setup(t)
	p := e.addPicture(samplePNG(t))
	e.env.Store.DeletePictureData(context.Background(), p.ID) //nolint
	var note struct{ ID string }
	e.must("note.create", map[string]any{"title": "Maps", "body": picture.Ref{ID: p.ID, Caption: "Map"}.Line()}, &note)
	res, md := e.make("md", []map[string]any{{"kind": "note", "id": note.ID}}, nil)
	if !bytes.Contains(md, []byte("[picture: Map]")) || len(res.Warnings) == 0 {
		t.Errorf("%s %v", md, res.Warnings)
	}
}
