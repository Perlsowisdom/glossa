package annotations

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func generic(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAFilePassesThroughWithEverythingItHad(t *testing.T) {
	// Only the reader-app file is kept field for field: it has no spelling the format allows to change.
	data := fixture(t, "reader-app.annotation")
	set, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(generic(t, data), generic(t, out)) {
		t.Fatalf("the file changed on the way through:\n%s", out)
	}
}

func TestOtherAppsSpellingsAreRead(t *testing.T) {
	set, err := Parse(fixture(t, "fragment-cfi.annotation"))
	if err != nil {
		t.Fatal(err)
	}
	if got := set.About.Identifier; len(got) != 1 || got[0] != "urn:isbn:978-1-234-56789-7" || set.About.Creator[0] != "Anne O'Tater" || set.About.Date != "1865" {
		t.Fatalf("about %+v", set.About)
	}
	p := Read(set.Items[0])
	if p.CFI == nil || p.CFI.Spine != 2 || p.Page != "12" || p.Colour != "green" {
		t.Fatalf("place %+v", p)
	}
	if got := p.CFI.String(); got != "/4/2/2/1,:4,:18" {
		t.Fatalf("CFI written back as %s", got)
	}
}

func TestExportKeepsWhatGlossaDoesNotKnow(t *testing.T) {
	set, err := Parse(fixture(t, "reader-app.annotation"))
	if err != nil {
		t.Fatal(err)
	}
	p := Read(set.Items[0])
	rng, _ := ParseCFI("/4/2/2,/1:4,/1:18")
	prog := 0.25
	a := ToAnnotation(Mark{ID: "h1", AnnotationID: p.ID, Created: p.Created, Colour: "green", Look: "underline", Note: p.Note, Tags: p.Tags,
		Quote: Quote{Prefix: "the second chapter says ", Exact: "light is light", Suffix: " and nothing more"}, Source: p.Source, CFI: &rng,
		Progression: &prog, Original: p.Original})
	raw, _ := json.Marshal(a)
	var got map[string]any
	_ = json.Unmarshal(raw, &got)
	if got["id"] != p.ID || got["x-reader-flag"] != "keep me" || got["creator"] == nil || got["modified"] != "2026-09-21T09:00:00Z" {
		t.Fatalf("annotation lost fields: %s", raw)
	}
	body := got["body"].(map[string]any)
	if body["color"] != "green" || body["highlight"] != "underline" || body["x-reader-body"] == nil || body["value"] != "A *clear* note" {
		t.Fatalf("body %v", body)
	}
	types := map[string]int{}
	for _, s := range got["target"].(map[string]any)["selector"].([]any) {
		types[s.(map[string]any)["type"].(string)]++
	}
	// The selectors Glossa writes are not doubled; the ones it does not know are still there.
	if types[TextQuote] != 1 || types[CFI] != 1 || types[Progression] != 1 || types["CssSelector"] != 1 || types["x-reader:Region"] != 1 {
		t.Fatalf("selectors %v", types)
	}
	if got["target"].(map[string]any)["meta"].(map[string]any)["x-reader-meta"] != "yes" {
		t.Fatal("meta lost a field")
	}
}

func TestIDsAreStableAndLookLikeUUIDs(t *testing.T) {
	a, b := NewID("01HX"), NewID("01HX")
	if a != b || a == NewID("01HY") || !strings.HasPrefix(a, "urn:uuid:") || len(a) != len("urn:uuid:")+36 {
		t.Fatalf("ids %s %s", a, b)
	}
}

func TestACFIRangeRoundTrips(t *testing.T) {
	for _, v := range []string{"/4[body01]/10[para05],/2/1:1,/3:4", "/4/2/1,:3,:9", "/4/2,/2/1:0,/4/3:12"} {
		r, err := ParseCFI(v)
		if err != nil {
			t.Fatalf("%s: %v", v, err)
		}
		again, err := ParseCFI(r.String())
		if err != nil || !reflect.DeepEqual(again.Start, r.Start) || !reflect.DeepEqual(again.End, r.End) {
			t.Fatalf("%s came back as %s (%v)", v, r.String(), err)
		}
	}
	r, _ := ParseCFI("/4/10,/2/1:1,/3:4")
	if len(r.Start.Steps) != 4 || r.Start.Steps[3].N != 1 || r.Start.Offset != 1 || r.End.Steps[2].N != 3 || r.End.Offset != 4 {
		t.Fatalf("range %+v", r)
	}
	for _, bad := range []string{"", "/4,/2", "/x", "/4/2,:1"} {
		if _, err := ParseCFI(bad); err == nil {
			t.Errorf("%q should not read", bad)
		}
	}
}

func TestBoxes(t *testing.T) {
	b := Fractions([4]float64{0.125, 0.4, 0.3, 0.022})
	if b.String() != "percent:12.5,40,30,2.2" {
		t.Fatal(b.String())
	}
	f, ok := b.FractionsOf(0, 0)
	if !ok || f[0] != 0.125 || math.Abs(f[3]-0.022) > 1e-9 {
		t.Fatalf("%v %v", f, ok)
	}
	pt, err := ParseBox("50,50,650,480")
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := pt.FractionsOf(1000, 500); !ok || f[0] != 0.05 || f[1] != 0.1 || f[2] != 0.65 {
		t.Fatalf("points read as %v", f)
	}
	if _, ok := pt.FractionsOf(0, 0); ok {
		t.Fatal("points need the page size")
	}
	if _, err := ParseBox("1,2,3"); err == nil {
		t.Fatal("three numbers are not a box")
	}
}

func TestColoursMapToTheNearestOfSix(t *testing.T) {
	for in, want := range map[string]string{"Orange": "orange", "#ffd400": "yellow", "#2ea8e5": "blue", "#5fb236": "green", "#a28ae5": "purple",
		"#e56eee": "pink", "#f19837": "orange", "red": "orange", "nonsense": "yellow", "": "yellow"} {
		if got := NearestColour(in); got != want {
			t.Errorf("%q -> %s, want %s", in, got, want)
		}
	}
	for style, want := range map[string][2]string{"orange": {"orange", "solid"}, "underline": {"yellow", "underline"},
		"blue-strikethrough": {"blue", "strikethrough"}, "pink-outline": {"pink", "outline"}} {
		c, l := SplitStyle(style)
		if c != want[0] || l != want[1] || StyleName(c, l) != map[bool]string{true: style, false: "yellow-underline"}[style != "underline"] {
			t.Errorf("%s -> %s %s", style, c, l)
		}
	}
}

func TestQuotesUseTheWordsAroundThem(t *testing.T) {
	d := NewDoc([]string{"First: the same words end one", "second: the same words end two", "A last line."})
	// The words occur twice; the context says which.
	a, b, f := d.Find(Quote{Prefix: "second: ", Exact: "the same words", Suffix: " end two"})
	if f != Unique || d.Slice(a, b) != "the same words" || a < len("First: the same words end one") {
		t.Fatalf("found %d %d %v", a, b, f)
	}
	if p, off := d.Pos(a); p != 1 || off != len("second: ") {
		t.Fatalf("at paragraph %d offset %d", p, off)
	}
	// With no context it cannot tell, and says so instead of guessing.
	if _, _, f := d.Find(Quote{Exact: "the same words"}); f != Ambiguous {
		t.Fatalf("no context gave %v", f)
	}
	// Context that fits neither place is no help either.
	if _, _, f := d.Find(Quote{Prefix: "zzz", Exact: "the same words", Suffix: "yyy"}); f != Ambiguous {
		t.Fatalf("wrong context gave %v", f)
	}
	// One place needs no context, and line breaks and spacing are not held against it.
	if a, b, f := d.Find(Quote{Exact: "A   last\nline."}); f != Unique || d.Slice(a, b) != "A last line." {
		t.Fatalf("spacing: %d %d %v", a, b, f)
	}
	if _, _, f := d.Find(Quote{Exact: "not in the book"}); f != NotFound {
		t.Fatal("found words that are not there")
	}
}

func TestMakingAQuoteGivesAboutThirtyTwoCharactersEitherSide(t *testing.T) {
	text := strings.Repeat("abcdefghij", 10)
	d := NewDoc([]string{text})
	q := d.QuoteAt(40, 45)
	if q.Exact != text[40:45] || len(q.Prefix) != ContextChars || len(q.Suffix) != ContextChars || q.Prefix != text[8:40] {
		t.Fatalf("%+v", q)
	}
	if edge := d.QuoteAt(0, 3); edge.Prefix != "" || edge.Exact != "abc" {
		t.Fatalf("%+v", edge)
	}
}

func TestPositionsCountUTF16UnitsAsTheReaderDoes(t *testing.T) {
	d := NewDoc([]string{"a😀b", "second"})
	i, ok := d.Index(0, 3) // a, then the emoji's two units, so before "b"
	if !ok || d.Slice(i, i+1) != "b" {
		t.Fatalf("index %d %v", i, ok)
	}
	if p, off := d.Pos(i); p != 0 || off != 3 {
		t.Fatalf("back to %d %d", p, off)
	}
	if _, ok := d.Index(5, 0); ok {
		t.Fatal("a paragraph that is not there")
	}
}

func TestParseAnyTakesAnAnnotationOrAList(t *testing.T) {
	one := `{"id":"urn:uuid:1","type":"Annotation","created":"2026-01-01T00:00:00Z","target":{"source":"x"},"body":{"type":"TextualBody","value":"v"}}`
	for name, in := range map[string]string{"one": one, "list": "[" + one + "," + one + "]"} {
		s, err := ParseAny([]byte(in))
		if err != nil || len(s.Items) == 0 {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := ParseAny([]byte(`{"type":"Something"}`)); err == nil {
		t.Fatal("a stray object is not a file")
	}
	if _, err := Parse([]byte(`not json`)); err == nil {
		t.Fatal("bad JSON")
	}
}

func TestANewSetCarriesWhatTheFormatNeeds(t *testing.T) {
	set := NewSet(About{Title: "T", Identifier: []string{"urn:isbn:1"}}, nil, "My set", "0.7.0", time.Date(2026, 12, 4, 1, 2, 3, 0, time.UTC))
	raw, _ := json.Marshal(set)
	var got map[string]any
	_ = json.Unmarshal(raw, &got)
	if got["type"] != "AnnotationSet" || got["@context"] != Context || got["generated"] != "2026-12-04T01:02:03Z" || got["items"] == nil ||
		got["generator"].(map[string]any)["type"] != "Software" {
		t.Fatalf("%s", raw)
	}
}
