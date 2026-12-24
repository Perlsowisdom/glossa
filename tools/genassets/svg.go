package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"regexp"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// oksvg leaves a rectangle square when it has rx and no ry; SVG says ry then equals rx.
var rxOnly = regexp.MustCompile(`\brx="([^"]*)"`)

// render draws an SVG file at size x size pixels on a transparent background.
func render(path string, size int) (image.Image, error) {
	svg, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	svg = rxOnly.ReplaceAll(svg, []byte(`rx="$1" ry="$1"`))
	icon, err := oksvg.ReadIconStream(bytes.NewReader(svg), oksvg.StrictErrorMode)
	if err != nil {
		return nil, err
	}
	icon.SetTarget(0, 0, float64(size), float64(size))
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	icon.Draw(rasterx.NewDasher(size, size, rasterx.NewScannerGV(size, size, img, img.Bounds())), 1)
	return img, nil
}

// buildICO writes an .ico file of PNG-compressed pictures, one per size (16 to 256).
func buildICO(sizes []int, pngs map[int][]byte) []byte {
	var out, body bytes.Buffer
	le := binary.LittleEndian
	binary.Write(&out, le, []uint16{0, 1, uint16(len(sizes))}) // reserved, type "icon", count
	offset := 6 + 16*len(sizes)
	for _, size := range sizes {
		data := pngs[size]
		// Width, height (a byte each, so 256 is written as 0), palette size, reserved.
		out.Write([]byte{byte(size), byte(size), 0, 0})
		binary.Write(&out, le, []uint16{1, 32}) // planes, bits per pixel
		binary.Write(&out, le, []uint32{uint32(len(data)), uint32(offset + body.Len())})
		body.Write(data)
	}
	out.Write(body.Bytes())
	return out.Bytes()
}
