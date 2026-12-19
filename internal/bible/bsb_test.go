package bible

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/licence"
)

// bsbEnv installs the fixture (Genesis 1:1-3 and John 1:1-3 of the translation tables file) as the BSB.
func bsbEnv(t *testing.T) (*env, Meta) {
	t.Helper()
	e := &env{t: t, r: command.NewRegistry(), dir: t.TempDir(), src: t.TempDir()}
	lib := NewLibrary(e.dir)
	t.Cleanup(lib.Close)
	RegisterLibrary(e.r, lib)
	f, err := os.Open("testdata/bsb_tables_sample.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, warns, err := lib.InstallBSB(context.Background(), InstallOptions{ID: "bsb", Name: "Berean Standard Bible", Abbreviation: "BSB",
		Language: "en", Licence: MustLicence(licence.PublicDomain, "")}, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 0 {
		t.Errorf("warnings: %v", warns)
	}
	return e, m
}

func TestInstallBSB(t *testing.T) {
	e, m := bsbEnv(t)
	if m.VerseCount != 6 || m.Version != BSBVersion {
		t.Errorf("meta = %+v", m)
	}
	vs := e.read("bsb", "Gen 1:1-3").Verses
	if len(vs) != 3 || vs[0].Text != "In the beginning God created the heavens and the earth." {
		t.Fatalf("Genesis 1:1: %+v", vs)
	}
	if !strings.HasPrefix(vs[0].Markup, `<h>The Creation</h>`) {
		t.Errorf("heading missing: %s", vs[0].Markup)
	}
	if !strings.Contains(vs[0].Markup, `<w s="H7225" o="1" ow="`) || !strings.Contains(vs[0].Markup, `ot="bə·rê·šîṯ" om="Prep-b | N-fs">In the beginning</w>`) {
		t.Errorf("first word: %s", vs[0].Markup)
	}
	// The BSB puts "created" before "the heavens" and the Hebrew puts the verb first: the position is the Hebrew one.
	if !strings.Contains(vs[0].Markup, `<w s="H1254" o="2"`) || !strings.Contains(vs[0].Markup, `<w s="H430" o="3"`) {
		t.Errorf("positions: %s", vs[0].Markup)
	}
	// "-" (the untranslated direct object marker) is not in the text, but takes its place in the count.
	if !strings.Contains(vs[0].Markup, `<w s="H8064" o="5"`) {
		t.Errorf("untranslated word's place: %s", vs[0].Markup)
	}
	if vs[2].Text != "And God said, “Let there be light,” and there was light." {
		t.Errorf("Genesis 1:3 = %q", vs[2].Text)
	}
	j := e.read("bsb", "John 1:1").Verses
	if len(j) != 1 || j[0].Text != "In the beginning was the Word, and the Word was with God, and the Word was God." {
		t.Fatalf("John 1:1: %+v", j)
	}
	if !strings.Contains(j[0].Markup, `<w s="G746" o="2" ow="`) || !strings.Contains(j[0].Markup, `ot="archē" om="N-DFS">the beginning</w>`) {
		t.Errorf("Greek word: %s", j[0].Markup)
	}
	// The last English word, "God", is the Greek's 14th: the Greek ends "was God" the other way round.
	if !strings.Contains(j[0].Markup, `<w s="G2316" o="14"`) {
		t.Errorf("last word: %s", j[0].Markup)
	}
	var mods []Meta
	e.must("bible.modules", map[string]any{}, &mods)
	if len(mods) != 1 || !mods[0].Tagged {
		t.Errorf("modules = %+v", mods)
	}
}

func TestReverseAligned(t *testing.T) {
	e, _ := bsbEnv(t) // no Hebrew or Greek text is installed: the alignment is all it needs
	r := reverseOf(e, "bsb", "Gen 1:1")
	if len(r.Verses) != 1 || r.Verses[0].Original != "bsb" {
		t.Fatalf("result = %+v", r)
	}
	ws := r.Verses[0].Words
	if len(ws) != 6 { // the untranslated direct object marker has no English word
		t.Fatalf("words = %+v", ws)
	}
	if o := ws[0].Originals; len(o) != 1 || o[0].Strong != "H7225" || o[0].Order != 1 || o[0].Translit != "bə·rê·šîṯ" || o[0].Morph != "Prep-b | N-fs" || !strings.HasPrefix(o[0].Text, "ב") || !strings.Contains(o[0].Text, "ית") {
		t.Errorf("first = %+v", ws[0])
	}
	if o := ws[1].Originals[0]; ws[1].Index != 1 || o.Strong != "H430" || o.Order != 3 {
		t.Errorf("God = %+v", ws[1])
	}
	if o := ws[2].Originals[0]; o.Strong != "H1254" || o.Order != 2 {
		t.Errorf("created = %+v", ws[2])
	}
	g := reverseOf(e, "bsb", "John 1:1").Verses[0]
	// The repeated "the Word", "was" and "God": each its own original, not the nth use of the number.
	var orders []int
	for _, w := range g.Words {
		orders = append(orders, w.Originals[0].Order)
	}
	if len(orders) != 16 || orders[4] != 5 || orders[15] != 14 || orders[14] != 15 {
		t.Errorf("orders = %v", orders)
	}
}
