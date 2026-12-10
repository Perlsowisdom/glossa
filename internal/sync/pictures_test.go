package sync

import (
	"bytes"
	"context"
	"crypto/rand"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/picture"
)

func bigPicture(t *testing.T, extra int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	junk := make([]byte, extra)
	rand.Read(junk) // does not compress, so the pieces really are as big as the picture
	return append(b.Bytes(), junk...)
}

func pictureBlobFiles(t *testing.T, folder string) (n int, biggest int64) {
	t.Helper()
	filepath.Walk(folder, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.Contains(filepath.ToSlash(p), "/blobs/") {
			n++
			biggest = max(biggest, info.Size())
		}
		return nil
	})
	return
}

// A picture travels once however many notes use it, in pieces no bigger than a book's, and a note whose picture has not arrived
// shows as waiting until it does.
func TestPictureTravelsOnceInPiecesAndWaitsWhenMissing(t *testing.T) {
	ctx := context.Background()
	a, b, folder := twoDevices(t)
	p, err := picture.Add(ctx, a.st, bigPicture(t, 9<<20))
	if err != nil {
		t.Fatal(err)
	}
	line := picture.Ref{ID: p.ID, Caption: "Map"}.Line()
	a.mkNote("n1", line)
	a.mkNote("n2", "again\n\n"+line)
	if res := a.sync(); res.Blobs.PicturesSent != 1 || len(res.Blobs.Failed) != 0 {
		t.Fatalf("sent %+v", res.Blobs)
	}
	files, biggest := pictureBlobFiles(t, folder)
	if files != 4 { // three pieces and the manifest, once, for two notes
		t.Fatalf("%d blob files", files)
	}
	if biggest > defaultBlobChunk+1024 {
		t.Fatalf("a file of %d bytes is larger than a piece", biggest)
	}

	// The bytes have not reached the folder yet (the sync service is still copying them).
	stash := t.TempDir()
	es, _ := os.ReadDir(filepath.Join(folder, "Glossa Sync", "blobs"))
	for _, e := range es {
		os.Rename(filepath.Join(folder, "Glossa Sync", "blobs", e.Name()), filepath.Join(stash, e.Name()))
	}
	res := b.sync()
	if res.Blobs.PicturesWaiting != 1 || res.Blobs.PicturesReceived != 0 {
		t.Fatalf("waiting: %+v", res.Blobs)
	}
	info, err := picture.Lookup(ctx, b.st, p.ID)
	if err != nil || info.Present || info.Width != 3 {
		t.Fatalf("the note's picture must be known but not here yet: %+v %v", info, err)
	}
	if body, _, _ := b.note("n1"); body != line {
		t.Fatalf("note: %q", body)
	}
	// The bytes arrive.
	for _, e := range es {
		os.Rename(filepath.Join(stash, e.Name()), filepath.Join(folder, "Glossa Sync", "blobs", e.Name()))
	}
	if res := b.sync(); res.Blobs.PicturesReceived != 1 {
		t.Fatalf("received: %+v", res.Blobs)
	}
	got, data, ok, err := picture.Bytes(ctx, b.st, p.ID)
	if err != nil || !ok || got.Size != int64(len(data)) {
		t.Fatalf("%+v %v %v", got, ok, err)
	}
	orig, _, _ := a.st.PictureData(ctx, p.ID)
	if !bytes.Equal(orig, data) {
		t.Fatal("bytes differ")
	}
	if res := b.sync(); res.Blobs.PicturesSent != 0 || res.Blobs.PicturesReceived != 0 {
		t.Fatalf("a second sync moved a picture again: %+v", res.Blobs)
	}
}

// Deleting for good on one device removes the picture everywhere once nothing uses it, and never while a note still does.
func TestPictureDeletionFollowsUse(t *testing.T) {
	ctx := context.Background()
	a, b, folder := twoDevices(t)
	p, _ := picture.Add(ctx, a.st, bigPicture(t, 1000))
	line := picture.Ref{ID: p.ID}.Line()
	a.mkNote("n1", line)
	a.mkNote("n2", line)
	a.sync()
	b.sync()
	has := func(d *libDev) bool { ok, _ := d.st.HasPictureData(ctx, p.ID); return ok }
	if !has(b) {
		t.Fatal("not received")
	}
	// n1 deleted for good on A; n2 still uses it.
	a.purgeNote("n1")
	if n, _ := picture.Collect(ctx, a.st); n != 0 {
		t.Fatal("removed while n2 uses it")
	}
	a.sync()
	b.sync()
	if !has(a) || !has(b) {
		t.Fatal("a picture a note uses was lost")
	}
	// n2 deleted for good on B: nothing uses it any more.
	b.purgeNote("n2")
	if n, _ := picture.Collect(ctx, b.st); n != 1 {
		t.Fatalf("collected %d", n)
	}
	b.sync()
	a.sync()
	if has(a) || has(b) {
		t.Fatal("the picture stayed on a device")
	}
	if n, _ := pictureBlobFiles(t, folder); n != 0 {
		t.Fatalf("%d blob files left in the folder", n)
	}
}

// A note on one device that still uses a picture another device deleted brings it back.
func TestPictureUsedElsewhereComesBack(t *testing.T) {
	ctx := context.Background()
	a, b, _ := twoDevices(t)
	p, _ := picture.Add(ctx, a.st, bigPicture(t, 1000))
	a.mkNote("n1", picture.Ref{ID: p.ID}.Line())
	a.sync()
	b.sync()
	// B writes a second note with the picture while A removes the first one for good and collects.
	b.at(1000).mkNote("n2", picture.Ref{ID: p.ID}.Line())
	a.at(2000).purgeNote("n1")
	if n, _ := picture.Collect(ctx, a.st); n != 1 {
		t.Fatal("A should have collected it")
	}
	a.sync()
	b.sync()
	a.sync()
	for _, d := range []*libDev{a, b} {
		info, err := picture.Lookup(ctx, d.st, p.ID)
		if err != nil || !info.Present {
			t.Fatalf("%s lost a picture a note uses: %+v %v", d.name, info, err)
		}
		var del any
		d.st.QueryRow(ctx, `SELECT deleted_at FROM pictures WHERE id = ?`, p.ID).Scan(&del)
		if del != nil {
			t.Fatalf("%s still has it marked deleted", d.name)
		}
	}
}
