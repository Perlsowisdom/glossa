package picture

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func pngBytes(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func addNote(t *testing.T, st *store.Store, id, body string) {
	t.Helper()
	err := st.Write(context.Background(), "note.create", func(tx *store.Tx) error {
		return tx.Create("notes", store.Row{"id": id, "body_md": body, "created_at": 1, "updated_at": 1})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func setBody(t *testing.T, st *store.Store, id, body string) {
	t.Helper()
	err := st.Write(context.Background(), "note.update", func(tx *store.Tx) error {
		return tx.Update("notes", store.ByID(id), store.Row{"body_md": body})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func purgeNote(t *testing.T, st *store.Store, id string) {
	t.Helper()
	err := st.Write(context.Background(), "bin.purge", func(tx *store.Tx) error { return tx.Purge("notes", store.ByID(id)) })
	if err != nil {
		t.Fatal(err)
	}
}

func TestAddKeepsOnceAndRefusesBadFiles(t *testing.T) {
	ctx, st := context.Background(), newStore(t)
	data := pngBytes(t, 4, 3, color.RGBA{200, 0, 0, 255})
	a, err := Add(ctx, st, data)
	if err != nil {
		t.Fatal(err)
	}
	if a.Mime != "image/png" || a.Width != 4 || a.Height != 3 || a.Existed {
		t.Fatalf("%+v", a)
	}
	b, err := Add(ctx, st, data)
	if err != nil || b.ID != a.ID || !b.Existed {
		t.Fatalf("same bytes must be the same picture: %+v %v", b, err)
	}
	var n int
	st.QueryRow(ctx, `SELECT COUNT(*) FROM pictures`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d rows", n)
	}
	// logged
	h, _ := st.History(ctx, "pictures", a.ID)
	if len(h) == 0 || h[0].Command != "picture.add" {
		t.Fatalf("history %+v", h)
	}
	if _, err := Add(ctx, st, []byte("just some text")); err == nil {
		t.Fatal("text accepted as a picture")
	}
	if _, err := Add(ctx, st, []byte("\x89PNG\r\n\x1a\nnot really")); err == nil {
		t.Fatal("a broken PNG was accepted")
	}
}

func TestLimitNamesTheLimit(t *testing.T) {
	ctx, st := context.Background(), newStore(t)
	big := append(pngBytes(t, 2, 2, color.Black), make([]byte, MaxBytes)...)
	_, err := Add(ctx, st, big)
	ce, ok := err.(*command.Error)
	if !ok || ce.Code != "too_large" || !strings.Contains(ce.Message, "10 MB") {
		t.Fatalf("%v", err)
	}
	// exactly at the limit is fine
	atLimit := append(pngBytes(t, 2, 2, color.Black), make([]byte, MaxBytes-len(pngBytes(t, 2, 2, color.Black)))...)
	if _, err := Add(ctx, st, atLimit); err != nil {
		t.Fatalf("a picture of exactly 10 MB: %v", err)
	}
}

func TestCommandsRoundTrip(t *testing.T) {
	r := command.NewRegistry()
	Register(r)
	st := newStore(t)
	env := &command.Env{Store: st}
	data := pngBytes(t, 2, 2, color.White)
	res, err := r.Run(context.Background(), env, "picture.add", []byte(`{"data":"`+base64.StdEncoding.EncodeToString(data)+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	id := res.(AddResult).ID
	got, err := r.Run(context.Background(), env, "picture.get", []byte(`{"id":"`+id+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	back, _ := base64.StdEncoding.DecodeString(got.(GetResult).Data)
	if !bytes.Equal(back, data) {
		t.Fatal("bytes differ")
	}
}

func TestSVGIsCleaned(t *testing.T) {
	evil := `<?xml version="1.0"?><!DOCTYPE svg [<!ENTITY x "y">]>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:ink="http://inkscape" viewBox="0 0 200 100" onload="alert(1)">
<script>alert(1)</script><style>@import url(http://evil/x.css);</style>
<a xlink:href="javascript:alert(1)"><rect id="r" x="1" y="2" width="30" height="40" fill="red" onclick="bad()" style="fill:blue;background:url(http://evil/p.png)"/></a>
<foreignObject><div xmlns="http://www.w3.org/1999/xhtml">hi</div></foreignObject>
<image href="http://evil/p.png" width="5" height="5"/>
<image href="data:image/png;base64,AAAA" width="5" height="5"/>
<use xlink:href="#r"/><use href="http://evil/#x"/>
<animate attributeName="href" values="javascript:alert(1)"/>
<ink:thing a="b"/>
<circle cx="5" cy="5" r="2" fill="url(#g)" stroke="url(http://evil/x)"/>
<text x="1" y="1">Hello &amp; <tspan>world</tspan></text>
</svg>`
	clean, w, h, err := sanitiseSVG([]byte(evil))
	if err != nil {
		t.Fatal(err)
	}
	if w != 200 || h != 100 {
		t.Fatalf("size %d x %d", w, h)
	}
	s := string(clean)
	for _, bad := range []string{"script", "alert", "onload", "onclick", "evil", "javascript", "foreignObject", "style>", "@import", "animate", "inkscape", "DOCTYPE", "ENTITY", "<a"} {
		if strings.Contains(s, bad) {
			t.Errorf("%q survived:\n%s", bad, s)
		}
	}
	for _, good := range []string{`<rect id="r"`, `fill="red"`, "fill:blue", `href="#r"`, `data:image/png;base64,AAAA`, `fill="url(#g)"`, "Hello &amp; <tspan>world</tspan>"} {
		if !strings.Contains(s, good) {
			t.Errorf("%q was lost:\n%s", good, s)
		}
	}
	// the cleaned file is what is stored and hashed
	ctx, st := context.Background(), newStore(t)
	res, err := Add(ctx, st, []byte(evil))
	if err != nil {
		t.Fatal(err)
	}
	_, stored, _, _ := Bytes(ctx, st, res.ID)
	if bytes.Contains(stored, []byte("script")) {
		t.Fatal("the stored copy still has a script")
	}
	if _, _, _, err := sanitiseSVG([]byte("<svg")); err == nil {
		t.Fatal("broken XML accepted")
	}
	if _, _, _, err := sanitiseSVG([]byte(`<html><body/></html>`)); err == nil {
		t.Fatal("a non-SVG root accepted")
	}
}

func TestJPEGMetadataIsStripped(t *testing.T) {
	jpg := []byte("\xff\xd8\xff\xe1\x00\x0aExif\x00\x00\x01\x02\xff\xdb\x00\x04\x00\x00\xff\xda\x00\x02ABC")
	out := stripJPEG(jpg)
	if bytes.Contains(out, []byte("Exif")) || !bytes.Contains(out, []byte("\xff\xdb")) || !bytes.HasSuffix(out, []byte("ABC")) {
		t.Fatalf("% x", out)
	}
}

func TestRefsAndPlaceholder(t *testing.T) {
	id := strings.Repeat("ab", 32)
	r := Ref{ID: id, Caption: `A [map] of "Paul" \ trips`, Width: 480}
	got, ok := ParseLine(r.Line())
	if !ok || got != (Ref{ID: id, Caption: `A [map] of "Paul" \ trips`, Width: 480}) {
		t.Fatalf("%q %+v", r.Line(), got)
	}
	md := "Intro\n\n" + Ref{ID: id, Caption: "Map"}.Line() + "\n\n" + Ref{ID: id}.Line()
	if Text(md) != "Intro\n\n[picture: Map]\n\n[picture]" {
		t.Fatalf("%q", Text(md))
	}
	if len(IDs(md)) != 1 {
		t.Fatal("IDs lists a picture once")
	}
}

// A picture two notes share stays while either uses it; one in the bin counts; deleting for good frees it.
func TestCollectDeleteRules(t *testing.T) {
	ctx, st := context.Background(), newStore(t)
	p, _ := Add(ctx, st, pngBytes(t, 2, 2, color.Black))
	line := Ref{ID: p.ID, Caption: "x"}.Line()
	addNote(t, st, "n1", "one\n\n"+line)
	addNote(t, st, "n2", "two\n\n"+line)
	live := func() bool {
		var n int
		st.QueryRow(ctx, `SELECT COUNT(*) FROM pictures WHERE id = ? AND deleted_at IS NULL`, p.ID).Scan(&n)
		ok, _ := st.HasPictureData(ctx, p.ID)
		if (n == 1) != ok {
			t.Fatalf("row live=%v but bytes=%v", n == 1, ok)
		}
		return ok
	}
	// n1 goes to the bin and is purged: n2 still uses it.
	purgeNote(t, st, "n1")
	if n, err := Collect(ctx, st); err != nil || n != 0 || !live() {
		t.Fatalf("a picture another note uses was removed: %d %v", n, err)
	}
	// n2 is in the bin (soft deleted): a note in the bin still uses it.
	if err := st.Write(ctx, "note.delete", func(tx *store.Tx) error { return tx.Delete("notes", store.ByID("n2")) }); err != nil {
		t.Fatal(err)
	}
	if n, _ := Collect(ctx, st); n != 0 || !live() {
		t.Fatal("a picture a note in the bin uses was removed")
	}
	// deleted for good: nothing uses it
	purgeNote(t, st, "n2")
	if n, err := Collect(ctx, st); err != nil || n != 1 || live() {
		t.Fatalf("not removed: %d %v", n, err)
	}
	// adding the same bytes again brings it back
	again, err := Add(ctx, st, pngBytes(t, 2, 2, color.Black))
	if err != nil || again.ID != p.ID || !live() {
		t.Fatalf("re-adding: %+v %v", again, err)
	}
}

// A picture taken out of a note while editing is kept while the note's history can bring it back, and goes with the note.
func TestHistoryKeepsPictureUntilNoteIsPurged(t *testing.T) {
	ctx, st := context.Background(), newStore(t)
	p, _ := Add(ctx, st, pngBytes(t, 2, 2, color.Black))
	addNote(t, st, "n1", Ref{ID: p.ID}.Line())
	setBody(t, st, "n1", "no picture now")
	if n, _ := Collect(ctx, st); n != 0 {
		t.Fatal("a picture the history can restore was removed")
	}
	purgeNote(t, st, "n1")
	if n, _ := Collect(ctx, st); n != 1 {
		t.Fatalf("removed %d after the note was purged", n)
	}
}

func TestReconcileRevivesAPictureANoteUses(t *testing.T) {
	ctx, st := context.Background(), newStore(t)
	p, _ := Add(ctx, st, pngBytes(t, 2, 2, color.Black))
	addNote(t, st, "n1", Ref{ID: p.ID}.Line())
	// another device deleted it
	if err := st.Write(ctx, "picture.cleanup", func(tx *store.Tx) error { return tx.Delete("pictures", store.ByID(p.ID)) }); err != nil {
		t.Fatal(err)
	}
	if err := Reconcile(ctx, st); err != nil {
		t.Fatal(err)
	}
	info, err := Lookup(ctx, st, p.ID)
	if err != nil || !info.Present {
		t.Fatalf("%+v %v", info, err)
	}
	var del any
	st.QueryRow(ctx, `SELECT deleted_at FROM pictures WHERE id = ?`, p.ID).Scan(&del)
	if del != nil {
		t.Fatal("still deleted")
	}
}
