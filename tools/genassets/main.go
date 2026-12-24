// Command genassets writes the app and Store icons from the SVGs in build/icon/: the PNGs in build/icon/png and
// build/icon/glossa-icon.ico, then the Windows icon (build/windows/icon.ico), the macOS icon (build/darwin/icon.icns),
// build/appicon.png, the MSIX tiles in build/msix/Assets and the Store listing logos in docs/store.
//
// The SVGs are the user's approved files and are never edited here. Every picture is drawn straight from an SVG at
// its own size: glossa-icon-small.svg up to 24 px, glossa-icon.svg above. Everything else this command writes is
// generated, so don't edit it by hand. Wide tiles and splash screens put the icon in the middle of a navy
// (#14213D) background.
//
//	cd tools && go run ./genassets <repo root>
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
)

// navy is the icon's background colour, used around the icon on wide tiles and splash screens.
var navy = color.NRGBA{0x14, 0x21, 0x3D, 0xFF}

// pngSizes are the pictures kept in build/icon/png (scripts/package-linux.sh reads them).
var pngSizes = []int{16, 20, 24, 32, 40, 44, 48, 50, 64, 96, 128, 150, 256, 310, 512, 1024, 1080, 2160}

// icoSizes are the pictures in the Windows icon.
var icoSizes = []int{16, 20, 24, 32, 48, 64, 128, 256}

type icons struct {
	dir   string // build/icon
	cache map[int]image.Image
}

// square gives the icon at size x size.
func (s *icons) square(size int) image.Image {
	if img, ok := s.cache[size]; ok {
		return img
	}
	name := "glossa-icon.svg"
	if size <= 24 {
		name = "glossa-icon-small.svg"
	}
	img, err := render(filepath.Join(s.dir, name), size)
	if err != nil {
		log.Fatal(err)
	}
	s.cache[size] = img
	return img
}

// wide puts the icon, iconSize tall, in the middle of a w x h navy background.
func (s *icons) wide(w, h, iconSize int) image.Image {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{navy}, image.Point{}, draw.Src)
	x, y := (w-iconSize)/2, (h-iconSize)/2
	draw.Draw(dst, image.Rect(x, y, x+iconSize, y+iconSize), s.square(iconSize), image.Point{}, draw.Over)
	return dst
}

func pngBytes(img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		log.Fatal(err)
	}
	return b.Bytes()
}

func write(path string, data []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote", path)
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: genassets <repo root>")
	}
	root := os.Args[1]
	src := filepath.Join(root, "build", "icon")
	s := &icons{dir: src, cache: map[int]image.Image{}}

	for _, size := range pngSizes {
		write(filepath.Join(src, "png", fmt.Sprintf("glossa-icon-%d.png", size)), pngBytes(s.square(size)))
	}
	icoPNGs := map[int][]byte{}
	for _, size := range icoSizes {
		icoPNGs[size] = pngBytes(s.square(size))
	}
	ico := buildICO(icoSizes, icoPNGs)
	write(filepath.Join(src, "glossa-icon.ico"), ico)
	write(filepath.Join(root, "build", "windows", "icon.ico"), ico)
	write(filepath.Join(root, "build", "appicon.png"), pngBytes(s.square(512)))

	// The macOS icon: the same pictures in an .icns file, sizes 16 to 1024.
	pngs := map[int][]byte{}
	for _, e := range icnsEntries {
		pngs[e.size] = pngBytes(s.square(e.size))
	}
	write(filepath.Join(root, "build", "darwin", "icon.icns"), buildICNS(pngs))

	assets := filepath.Join(root, "build", "msix", "Assets")
	squares := []struct {
		name string
		size int
	}{
		{"StoreLogo", 50}, {"StoreLogo.scale-200", 100},
		{"Square44x44Logo", 44}, {"Square44x44Logo.scale-200", 88},
		{"Square44x44Logo.targetsize-24_altform-unplated", 24},
		{"Square44x44Logo.targetsize-48_altform-unplated", 48},
		{"Square44x44Logo.targetsize-256_altform-unplated", 256},
		{"SmallTile", 71}, {"SmallTile.scale-200", 142},
		{"Square150x150Logo", 150}, {"Square150x150Logo.scale-200", 300},
		{"LargeTile", 310}, {"LargeTile.scale-200", 620},
	}
	for _, a := range squares {
		write(filepath.Join(assets, a.name+".png"), pngBytes(s.square(a.size)))
	}
	wides := []struct {
		name       string
		w, h, icon int
	}{
		{"Wide310x150Logo", 310, 150, 96}, {"Wide310x150Logo.scale-200", 620, 300, 192},
		{"SplashScreen", 620, 300, 150}, {"SplashScreen.scale-200", 1240, 600, 300},
	}
	for _, a := range wides {
		write(filepath.Join(assets, a.name+".png"), pngBytes(s.wide(a.w, a.h, a.icon)))
	}

	// Store listing logos (Partner Center asks for these as uploads): 1080 and 2160 px box art and a 300 px logo.
	write(filepath.Join(root, "docs", "store", "logo-300.png"), pngBytes(s.square(300)))
	write(filepath.Join(root, "docs", "store", "logo-1080.png"), pngBytes(s.square(1080)))
	write(filepath.Join(root, "docs", "store", "logo-2160.png"), pngBytes(s.square(2160)))
}
