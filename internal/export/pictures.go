package export

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/gif" // the decoders that PDF and Word pictures are made with
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/picture"
)

// Pictures (ADR 0021). A note names a picture by its id; when a document is built each one is read from the library once.
// What each format does with it:
//   - Markdown: the pictures are written next to the file, in a folder "<file name> pictures", and linked by relative paths.
//   - HTML (and the preview and print): embedded in the page as data, so one file shows them.
//   - Word: PNG, JPEG and GIF are embedded. SVG and WebP are left as their caption in brackets.
//   - PDF: PNG, JPEG and GIF are drawn. SVG and WebP are left as their caption in brackets, and the export says so.
//
// Word and PDF cannot draw an SVG or a WebP without a decoder Glossa does not carry (a new dependency); the caption line
// keeps the place, and the HTML and Markdown copies show the picture.

// Pic is a picture block of a document.
type Pic struct {
	ID      string
	Caption string
	Width   int // pixels the person dragged it to; 0 for its natural size
	Mime    string
	W, H    int
	Data    []byte // nil when this device does not have the bytes yet
}

func (p *Pic) present() bool { return p != nil && len(p.Data) > 0 }

func (p *Pic) placeholder() string {
	if p.Caption == "" {
		return "[picture]"
	}
	return "[picture: " + p.Caption + "]"
}

// raster says whether Word and PDF can draw the picture.
func (p *Pic) raster() bool {
	return p.present() && (p.Mime == "image/png" || p.Mime == "image/jpeg" || p.Mime == "image/gif")
}

// fileName is the picture's name inside an export's picture folder.
func (p *Pic) fileName() string { return p.ID[:12] + "." + picture.ExtFor(p.Mime) }

// loadPictures reads, once for each picture, what the blocks of the drafts name.
func (bd *builder) loadPictures(drafts []draft) {
	cache := map[string]*Pic{}
	for di := range drafts {
		for ui := range drafts[di].units {
			b := &drafts[di].units[ui].block
			if b.Kind != PictureBlock || b.Pic == nil {
				continue
			}
			if c, ok := cache[b.Pic.ID]; ok {
				b.Pic.Mime, b.Pic.W, b.Pic.H, b.Pic.Data = c.Mime, c.W, c.H, c.Data
				continue
			}
			info, data, ok, err := picture.Bytes(bd.ctx, bd.env.Store, b.Pic.ID)
			c := &Pic{}
			if err == nil {
				c.Mime, c.W, c.H = info.Mime, info.Width, info.Height
				if ok {
					c.Data = data
				}
			}
			if !c.present() {
				bd.warn = append(bd.warn, "A picture is not on this device yet (it is still on its way from another device), so it was left out: "+b.Pic.placeholder())
			}
			cache[b.Pic.ID] = c
			b.Pic.Mime, b.Pic.W, b.Pic.H, b.Pic.Data = c.Mime, c.W, c.H, c.Data
		}
	}
}

// PictureFile is a picture to write beside an exported Markdown file.
type PictureFile struct {
	Name string
	Data []byte
}

// PictureFiles lists each picture of a document once, with the name Markdown links it by.
func PictureFiles(d Doc) []PictureFile {
	seen := map[string]bool{}
	var out []PictureFile
	for _, p := range d.Pieces {
		for _, b := range p.Blocks {
			if b.Kind == PictureBlock && b.Pic.present() && !seen[b.Pic.ID] {
				seen[b.Pic.ID] = true
				out = append(out, PictureFile{b.Pic.fileName(), b.Pic.Data})
			}
		}
	}
	return out
}

func picDir(d Doc) string {
	if d.PicDir != "" {
		return d.PicDir
	}
	return "pictures"
}

// markdownPicture is the Markdown for a picture: an image link to the file beside the export, or the caption in brackets when the
// bytes are not here.
func markdownPicture(d Doc, p *Pic) string {
	if !p.present() {
		return p.placeholder()
	}
	alt := strings.NewReplacer("[", "(", "]", ")", "\n", " ").Replace(p.Caption)
	return "![" + alt + "](" + (&url.URL{Path: picDir(d) + "/" + p.fileName()}).EscapedPath() + ")"
}

func htmlPicture(p *Pic) string {
	if !p.present() {
		return fmt.Sprintf(`<p class="xd-notice" role="note">%s (not on this device yet)</p>`, esc(p.placeholder()))
	}
	style := ""
	if p.Width > 0 {
		style = fmt.Sprintf(` style="width:%dpx;max-width:100%%"`, p.Width)
	}
	img := fmt.Sprintf(`<img src="data:%s;base64,%s" alt="%s"%s>`, p.Mime, base64.StdEncoding.EncodeToString(p.Data), esc(p.Caption), style)
	if p.Caption == "" {
		return `<figure class="xd-par xd-pic">` + img + `</figure>`
	}
	return `<figure class="xd-par xd-pic">` + img + `<figcaption dir="auto">` + esc(p.Caption) + `</figcaption></figure>`
}

// Word -------------------------------------------------------------------------------------------------------------------------

type docxImage struct {
	rid, name string
	data      []byte
	ext       string
}

// image adds a picture to the document's parts and gives the id of its relationship.
func (l *relList) image(p *Pic) (string, string) {
	for _, im := range l.images {
		if im.name == p.ID {
			return im.rid, im.ext
		}
	}
	ext := picture.ExtFor(p.Mime)
	if ext == "jpg" {
		ext = "jpeg"
	}
	im := docxImage{rid: fmt.Sprintf("rIdI%d", len(l.images)+1), name: p.ID, data: p.Data, ext: ext}
	l.images = append(l.images, im)
	return im.rid, im.ext
}

func docxPicture(b *strings.Builder, p *Pic, opt Options, links *relList) {
	if !p.raster() {
		b.WriteString(para("Notice", false, run(p.placeholder(), runStyle{italic: true})))
		return
	}
	rid, _ := links.image(p)
	pw, _, _ := pageSize(opt)
	maxEMU := int64(twips(pw)-2*907) * 635
	w := int64(p.W)
	if p.Width > 0 {
		w = int64(p.Width)
	}
	cx := w * 9525
	cy := cx * int64(p.H) / int64(max(p.W, 1))
	if cx > maxEMU {
		cy = cy * maxEMU / cx
		cx = maxEMU
	}
	n := len(links.images)
	fmt.Fprintf(b, `<w:p><w:pPr><w:keepNext/><w:jc w:val="center"/></w:pPr><w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">`+
		`<wp:extent cx="%d" cy="%d"/><wp:docPr id="%d" name="Picture %d" descr="%s"/>`+
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" noChangeAspect="1"/></wp:cNvGraphicFramePr>`+
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:nvPicPr><pic:cNvPr id="%d" name="Picture %d"/><pic:cNvPicPr/></pic:nvPicPr>`+
		`<pic:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic>`+
		`</a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`, cx, cy, n, n, xesc(p.Caption), n, n, rid, cx, cy)
	if p.Caption != "" {
		b.WriteString(para("Credit", isRTL(p.Caption), run(p.Caption, runStyle{italic: true})))
	}
}

// PDF --------------------------------------------------------------------------------------------------------------------------

// pdfImage is a picture ready to be written to a PDF: JPEG bytes as they are, or raw 8-bit samples.
type pdfImage struct {
	id     string
	w, h   int
	space  string // DeviceRGB or DeviceGray
	jpeg   []byte // DCTDecode data; else samples
	pixels []byte
	alpha  []byte // 8-bit alpha plane, nil when opaque
}

type pdfPlaced struct {
	img        *pdfImage
	x, y, w, h float64
}

func makePDFImage(p *Pic) (*pdfImage, error) {
	if p.Mime == "image/jpeg" {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(p.Data))
		if err == nil {
			switch cfg.ColorModel {
			case color.YCbCrModel:
				return &pdfImage{id: p.ID, w: cfg.Width, h: cfg.Height, space: "DeviceRGB", jpeg: p.Data}, nil
			case color.GrayModel:
				return &pdfImage{id: p.ID, w: cfg.Width, h: cfg.Height, space: "DeviceGray", jpeg: p.Data}, nil
			}
		}
	}
	img, _, err := image.Decode(bytes.NewReader(p.Data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	out := &pdfImage{id: p.ID, w: b.Dx(), h: b.Dy(), space: "DeviceRGB", pixels: make([]byte, 0, b.Dx()*b.Dy()*3)}
	alpha := make([]byte, 0, b.Dx()*b.Dy())
	opaque := true
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a != 0xffff {
				opaque = false
			}
			if a == 0 {
				out.pixels = append(out.pixels, 255, 255, 255)
			} else {
				out.pixels = append(out.pixels, byte((r*0xffff/a)>>8), byte((g*0xffff/a)>>8), byte((bl*0xffff/a)>>8))
			}
			alpha = append(alpha, byte(a>>8))
		}
	}
	if !opaque {
		out.alpha = alpha
	}
	return out, nil
}

// picture lays a picture out across the page: its stored width (never wider than the text), centred, with its caption
// under it; one that cannot be drawn is its caption in brackets.
func (l *layout) picture(p *Pic) {
	if !p.raster() {
		l.missingPics = true
		l.para(l.text(p.placeholder(), false, true, 1, 0.3), 0, l.base*0.6, nil)
		return
	}
	img := l.imageFor(p)
	if img == nil {
		l.para(l.text(p.placeholder(), false, true, 1, 0.3), 0, l.base*0.6, nil)
		return
	}
	w := float64(img.w) * 0.75
	if p.Width > 0 {
		w = float64(p.Width) * 0.75
	}
	w = min(w, l.width())
	h := w * float64(img.h) / float64(img.w)
	if max := l.ph - l.mt - l.mb - l.base*2; h > max {
		w, h = w*max/h, max
	}
	l.need(h)
	x := l.ml + (l.width()-w)/2
	l.cur.images = append(l.cur.images, pdfPlaced{img, x, l.y - h, w, h})
	l.y -= h + l.base*0.3
	if p.Caption != "" {
		l.para(l.text(p.Caption, false, true, 0.85, 0.3), 0, l.base*0.6, nil)
	} else {
		l.y -= l.base * 0.4
	}
}

func (l *layout) imageFor(p *Pic) *pdfImage {
	for _, im := range l.imgs {
		if im.id == p.ID {
			return im
		}
	}
	im, err := makePDFImage(p)
	if err != nil {
		return nil
	}
	l.imgs = append(l.imgs, im)
	return im
}

func (w *pdfWriter) image(n int, im *pdfImage, smask int) {
	dict := fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /%s /BitsPerComponent 8", im.w, im.h, im.space)
	if smask > 0 {
		dict += fmt.Sprintf(" /SMask %d 0 R", smask)
	}
	if im.jpeg != nil {
		w.stream(n, dict+" /Filter /DCTDecode", im.jpeg, false)
		return
	}
	w.stream(n, dict, im.pixels, true)
}

func (w *pdfWriter) alphaImage(n int, im *pdfImage) {
	w.stream(n, fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8", im.w, im.h), im.alpha, true)
}
