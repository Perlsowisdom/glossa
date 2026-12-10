package picture

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/gif" // register the decoders DecodeConfig uses
	_ "image/jpeg"
	_ "image/png"
	"strings"
)

// Type is a kind of picture Glossa accepts.
type Type struct {
	Mime string
	Ext  string
}

var (
	typePNG  = Type{"image/png", "png"}
	typeJPEG = Type{"image/jpeg", "jpg"}
	typeGIF  = Type{"image/gif", "gif"}
	typeWebP = Type{"image/webp", "webp"}
	typeSVG  = Type{"image/svg+xml", "svg"}
)

// ExtFor is the file extension for a MIME type ("png"), or "" for one Glossa does not accept.
func ExtFor(mime string) string {
	for _, t := range []Type{typePNG, typeJPEG, typeGIF, typeWebP, typeSVG} {
		if t.Mime == mime {
			return t.Ext
		}
	}
	return ""
}

// MaxPixels is the largest picture (width times height) that is accepted: a small file can still decode to an enormous
// bitmap, which export and display would have to hold in memory.
const MaxPixels = 64_000_000

// sniff tells what a file is from its first bytes, never from its name, and reads its size in pixels. A raster picture
// has to have a header that decodes; an SVG is only recognised here (sanitise reads it properly).
func sniff(data []byte) (t Type, w, h int, ok bool) {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		t = typePNG
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		t = typeJPEG
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		t = typeGIF
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		w, h, ok = webpSize(data)
		return typeWebP, w, h, ok
	case looksLikeSVG(data):
		return typeSVG, 0, 0, true
	default:
		return Type{}, 0, 0, false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return Type{}, 0, 0, false
	}
	return t, cfg.Width, cfg.Height, true
}

func looksLikeSVG(data []byte) bool {
	head := data[:min(len(data), 4096)]
	head = bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))
	s := strings.ToLower(string(head))
	return strings.Contains(s, "<svg")
}

// webpSize reads the size from a WebP file's first chunk: lossy (VP8), lossless (VP8L) or extended (VP8X).
func webpSize(d []byte) (w, h int, ok bool) {
	if len(d) < 30 {
		return 0, 0, false
	}
	switch string(d[12:16]) {
	case "VP8 ":
		if len(d) < 30 || d[23] != 0x9d || d[24] != 0x01 || d[25] != 0x2a {
			return 0, 0, false
		}
		w = int(binary.LittleEndian.Uint16(d[26:28]) & 0x3fff)
		h = int(binary.LittleEndian.Uint16(d[28:30]) & 0x3fff)
	case "VP8L":
		if d[20] != 0x2f {
			return 0, 0, false
		}
		bits := binary.LittleEndian.Uint32(d[21:25])
		w = int(bits&0x3fff) + 1
		h = int((bits>>14)&0x3fff) + 1
	case "VP8X":
		w = (int(d[24]) | int(d[25])<<8 | int(d[26])<<16) + 1
		h = (int(d[27]) | int(d[28])<<8 | int(d[29])<<16) + 1
	default:
		return 0, 0, false
	}
	return w, h, w > 0 && h > 0
}

// stripJPEG removes the metadata segments of a JPEG (Exif, which can hold where a photo was taken, and XMP), keeping
// everything that draws the picture. A file it cannot walk is returned unchanged.
func stripJPEG(d []byte) []byte {
	if len(d) < 4 {
		return d
	}
	out := make([]byte, 0, len(d))
	out = append(out, d[0], d[1]) // SOI
	i := 2
	for i+4 <= len(d) {
		if d[i] != 0xff {
			return d
		}
		m := d[i+1]
		if m == 0xd8 || m == 0x01 || (m >= 0xd0 && m <= 0xd7) {
			out = append(out, d[i], d[i+1])
			i += 2
			continue
		}
		if m == 0xff { // fill byte
			i++
			continue
		}
		n := int(binary.BigEndian.Uint16(d[i+2 : i+4]))
		if n < 2 || i+2+n > len(d) {
			return d
		}
		seg := d[i : i+2+n]
		if m == 0xda { // start of scan: the rest is image data
			return append(out, d[i:]...)
		}
		drop := m == 0xe1 && (bytes.HasPrefix(seg[4:], []byte("Exif\x00")) || bytes.HasPrefix(seg[4:], []byte("http://ns.adobe.com/xap/")))
		if !drop {
			out = append(out, seg...)
		}
		i += 2 + n
	}
	return d
}

// stripPNG removes the text and Exif chunks of a PNG.
func stripPNG(d []byte) []byte {
	if len(d) < 8 {
		return d
	}
	out := append([]byte(nil), d[:8]...)
	i := 8
	for i+12 <= len(d) {
		n := int(binary.BigEndian.Uint32(d[i : i+4]))
		end := i + 12 + n
		if n < 0 || end > len(d) || end < i {
			return d
		}
		switch string(d[i+4 : i+8]) {
		case "tEXt", "zTXt", "iTXt", "eXIf":
		default:
			out = append(out, d[i:end]...)
		}
		i = end
	}
	if i != len(d) {
		return d
	}
	return out
}
