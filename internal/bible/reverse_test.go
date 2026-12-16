package bible

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/licence"
)

// reverseEnv installs a small tagged English Bible, the fixture Hebrew and Greek texts and a Greek lexicon.
func reverseEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, r: command.NewRegistry(), dir: t.TempDir(), src: t.TempDir()}
	lib := NewLibrary(e.dir)
	t.Cleanup(lib.Close)
	RegisterLibrary(e.r, lib)
	ctx := context.Background()
	lic := MustLicence(licence.PublicDomain, "")
	step := func(id, item, lang, text string) {
		_, _, err := lib.InstallSTEP(ctx, InstallOptions{ID: id, Name: item, Language: lang, Licence: lic,
			Source: "https://raw.githubusercontent.com/STEPBible/STEPBible-Data/master#" + item}, []io.Reader{strings.NewReader(text)})
		if err != nil {
			t.Fatal(err)
		}
	}
	step("tahot", "TAHOT", "hbo", fixtureHebrew())
	step("tagnt", "TAGNT", "grc", fixtureGreek())
	heads, err := ReadSTEPLexicon(strings.NewReader(tbesgSample), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.InstallHeadwords(ctx, InstallOptions{ID: "tbesg", Name: "Greek lexicon", Kind: KindLexicon}, heads); err != nil {
		t.Fatal(err)
	}
	// Two English words share H853 and one carries two numbers; "the" has none; John 3 has no installed Greek text.
	eng := []Entry{
		{ID: 1001001, Markup: `<w lemma="strong:H07225">In the beginning</w> <w lemma="strong:H0430 strong:H01254">God created</w> the <w lemma="strong:H0853">first</w> ` +
			`<w lemma="strong:H08064">heaven</w> and <w lemma="strong:H0853">second</w> <w lemma="strong:H0776">earth</w>.`},
		{ID: 43001001, Markup: `<w lemma="strong:G1722">In</w> <w lemma="strong:G0746">the beginning</w> <w lemma="strong:G1510">was</w> the <w lemma="strong:G3056">Word</w>`},
		{ID: 43003016, Markup: `<w lemma="strong:G0025">loved</w> <w lemma="strong:G9999">unknown</w> it`},
	}
	if _, _, err := lib.InstallEntries(ctx, InstallOptions{ID: "kjvs", Name: "KJV with Strong's", Language: "en", Licence: lic}, "osis",
		func(emit func(Entry) error) error {
			for _, x := range eng {
				if err := emit(x); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
		t.Fatal(err)
	}
	return e
}

func reverseOf(e *env, module, ref string) ReverseResult {
	e.t.Helper()
	var r ReverseResult
	e.must("bible.reverse", map[string]any{"module": module, "ref": ref}, &r)
	return r
}

func TestTaggedModules(t *testing.T) {
	e := reverseEnv(t)
	var mods []Meta
	e.must("bible.modules", map[string]any{}, &mods)
	tagged := map[string]bool{}
	for _, m := range mods {
		tagged[m.ID] = m.Tagged
	}
	if !tagged["kjvs"] || tagged["tahot"] || tagged["tagnt"] {
		t.Errorf("tagged = %v", tagged)
	}
}

func TestReverseHebrew(t *testing.T) {
	r := reverseOf(reverseEnv(t), "kjvs", "Gen 1:1")
	if len(r.Verses) != 1 || r.Verses[0].Original != "tahot" {
		t.Fatalf("result = %+v", r)
	}
	ws := r.Verses[0].Words
	if len(ws) != 6 {
		t.Fatalf("words = %+v", ws)
	}
	// "In the beginning": the Hebrew word with the prefix, matched through its part number, with its order number.
	first := ws[0].Originals[0]
	if ws[0].Index != 0 || len(ws[0].Originals) != 1 || first.Strong != "H7225" || first.Order != 1 || first.Translit != "be./re.Shit" ||
		first.Lemma != "רֵאשִׁית" || first.Morph != "HR/Ncfsa" || first.Gloss != "in/ beginning" || !strings.Contains(first.Text, "רֵאשִׁ") {
		t.Errorf("first = %+v", ws[0])
	}
	// "God created" has two numbers, so two originals, in the order of the Hebrew (created, then God).
	two := ws[1].Originals
	if len(two) != 2 || two[0].Strong != "H1254" || two[0].Order != 2 || two[1].Strong != "H430" || two[1].Order != 3 {
		t.Errorf("two numbers = %+v", two)
	}
	// The nth use of H853 in English goes with the nth in the Hebrew (words 4, then 6).
	if a, b := ws[2].Originals, ws[4].Originals; len(a) != 1 || a[0].Order != 4 || len(b) != 1 || b[0].Order != 6 {
		t.Errorf("H853 uses = %+v %+v", a, b)
	}
	if ws[3].Originals[0].Order != 5 || ws[5].Originals[0].Order != 7 {
		t.Errorf("heaven, earth = %+v %+v", ws[3], ws[5])
	}
	// "the" and "and" carry no number, so they have no entry; indexes count every <w>.
	if ws[2].Index != 2 || ws[5].Index != 5 {
		t.Errorf("indexes = %d %d", ws[2].Index, ws[5].Index)
	}
}

func TestReverseGreekAndFallbacks(t *testing.T) {
	e := reverseEnv(t)
	g := reverseOf(e, "kjvs", "John 1:1").Verses[0]
	if g.Original != "tagnt" || len(g.Words) != 4 || g.Words[2].Originals[0].Order != 3 || g.Words[2].Originals[0].Text != "ἦν" ||
		g.Words[3].Originals[0].Order != 5 || g.Words[3].Originals[0].Translit != "Logos" {
		t.Errorf("john 1:1 = %+v", g)
	}
	// No Greek text for John 3: the lexicon gives the lemma, transliteration and gloss; an unknown number is the number alone.
	d := reverseOf(e, "kjvs", "John 3:16").Verses[0]
	if d.Original != "" || len(d.Words) != 2 {
		t.Fatalf("john 3:16 = %+v", d)
	}
	if o := d.Words[0].Originals[0]; o.Strong != "G25" || o.Lemma != "ἀγαπάω" || o.Translit != "agapaō" || o.Gloss != "to love" || o.Order != 0 {
		t.Errorf("lexicon = %+v", o)
	}
	if o := d.Words[1].Originals[0]; o.Strong != "G9999" || o.Lemma != "" || o.Order != 0 {
		t.Errorf("number alone = %+v", o)
	}
}

func TestReverseNeedsTags(t *testing.T) {
	e := reverseEnv(t)
	if err := e.run("bible.reverse", map[string]any{"module": "tahot", "ref": "Gen 1:1"}, nil); code(err) != "bad_params" {
		t.Errorf("an untagged module: %v", err)
	}
}

func TestStrongCounts(t *testing.T) {
	e := reverseEnv(t)
	var r StrongCountsResult
	e.must("bible.strongcounts", map[string]any{"module": "kjvs", "book": "Gen"}, &r)
	// Genesis 1:1 of the fixture uses H853 twice and each other number once.
	if r.Counts["H853"] != 2 || r.Counts["H430"] != 1 || r.Counts["H7225"] != 1 || r.Counts["G1722"] != 0 {
		t.Errorf("counts = %v", r.Counts)
	}
	r = StrongCountsResult{}
	e.must("bible.strongcounts", map[string]any{"module": "kjvs", "book": "John"}, &r)
	if r.Counts["G3056"] != 1 || r.Counts["G25"] != 1 || r.Counts["H853"] != 0 {
		t.Errorf("john = %v", r.Counts)
	}
	// The Hebrew text counts a word's prefix parts as well.
	r = StrongCountsResult{}
	e.must("bible.strongcounts", map[string]any{"module": "tahot", "book": "Gen"}, &r)
	if r.Counts["H7225"] < 1 {
		t.Errorf("tahot = %v", r.Counts)
	}
	if err := e.run("bible.strongcounts", map[string]any{"module": "kjvs", "book": "Nowhere"}, nil); err == nil {
		t.Error("an unknown book should fail")
	}
}
