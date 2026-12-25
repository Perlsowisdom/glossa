package bible

import (
	"strings"
	"testing"
)

func TestReadBDB(t *testing.T) {
	const index = `<index xmlns="http://openscriptures.github.com/morphhb/namespace"><part>
		<entry id="bxy"><w xlit="bārāʾ">בָּרָא</w> <pos>V</pos> <def>shape</def><xref bdb="b.cx.aa" strong="1254" aug="a"/></entry>
		<entry id="zzz"><w>נ</w><xref bdb="missing" strong="1"/></entry></part></index>`
	const lexicon = `<lexicon xmlns="http://openscriptures.github.com/morphhb/namespace"><part><section>
		<entry id="b.cx.aa"><w>בָּרָא</w> <def>shape &amp; create</def><sense n="1">of God <ref r="Joel.4.1">Jo 4:1</ref></sense><page p="135"/><status p="1">done</status></entry>
		</section></part></lexicon>`
	heads, err := ReadBDB(strings.NewReader(index), strings.NewReader(lexicon))
	if err != nil {
		t.Fatal(err)
	}
	if len(heads) != 1 {
		t.Fatalf("%d entries, want 1: %+v", len(heads), heads)
	}
	h := heads[0]
	// Joel 4:1 in the Hebrew numbering is Joel 3:1 in English.
	want := `בָּרָא shape &amp; create<p/>1. of God <r o="Joel.3.1">Jo 4:1</r>`
	if h.Strong != "H1254A" || h.Lemma != "בָּרָא" || h.Gloss != "shape" || h.Markup != want {
		t.Errorf("%+v", h)
	}
}
