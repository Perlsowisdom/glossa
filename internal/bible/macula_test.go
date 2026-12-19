package bible

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/licence"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

// The fixtures in testdata are the first rows of Clear Bible's MACULA tables (CC BY 4.0, © Biblica, Inc): Matthew 1:1-3 of the
// Greek (SBLGNT and Nestle 1904) and Genesis 1:1-5 of the Hebrew.

func maculaFile(t *testing.T, name string) io.Reader {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReader(string(data))
}

func installMacula(t *testing.T, lib *Library, id, item, lang string, hebrew bool, files ...io.Reader) Meta {
	t.Helper()
	m, _, err := lib.InstallMacula(context.Background(), InstallOptions{ID: id, Name: item, Language: lang, Licence: MustLicence(licence.CreativeCommons, "CC-BY-4.0"),
		Versification: map[bool]string{true: "hebrew", false: "english"}[hebrew],
		Source:        "https://raw.githubusercontent.com/Clear-Bible/macula/abc#" + item}, hebrew, files)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func verseMarkup(t *testing.T, mod *Module, id verse.ID) string {
	t.Helper()
	vs, err := mod.Read(context.Background(), verse.Range{Start: id, End: id})
	if err != nil || len(vs) != 1 {
		t.Fatalf("read %d: %v %v", id, vs, err)
	}
	return vs[0].Markup
}

func TestMaculaGreek(t *testing.T) {
	lib := NewLibrary(t.TempDir())
	t.Cleanup(lib.Close)
	m := installMacula(t, lib, "msbl", "MACULA-SBLGNT", "grc", false, maculaFile(t, "macula-greek-sblgnt-sample.tsv"))
	if m.Version != MaculaVersion {
		t.Errorf("version %q", m.Version)
	}
	mod, err := lib.Get("msbl")
	if err != nil {
		t.Fatal(err)
	}
	if mod.Interlinear != "ready" || mod.Tagged {
		t.Errorf("interlinear %q, tagged %v", mod.Interlinear, mod.Tagged)
	}
	if t0, ok := OriginalTestament(mod.Meta); !ok || t0 != 1 {
		t.Errorf("original testament %d %v", t0, ok)
	}
	mk := verseMarkup(t, mod, 40001001)
	for _, want := range []string{
		`<w s="G976" m="N-NSF" g="[The] book" l="βίβλος">Βίβλος</w>`,
		`<w s="G1138" m="N-PRI" g="of David" l="Δαυίδ">Δαυὶδ</w>`,
		`<w s="G11" m="N-PRI" g="of Abraham" l="Ἀβραάμ">Ἀβραάμ.</w>`, // the punctuation after the word is kept with it
	} {
		if !strings.Contains(mk, want) {
			t.Errorf("Matt 1:1 lacks %s in %s", want, mk)
		}
	}
	// Nothing from the columns that are not CC BY: no Louw-Nida numbers, domains or Mandarin glosses.
	for _, bad := range []string{"33.38", "033005", "谱", "93.169a"} {
		if strings.Contains(mk, bad) {
			t.Errorf("markup has %q: %s", bad, mk)
		}
	}
	vs, _ := mod.Read(context.Background(), verse.Range{Start: 40001001, End: 40001001})
	if !strings.HasPrefix(vs[0].Text, "Βίβλος γενέσεως Ἰησοῦ") {
		t.Errorf("text = %q", vs[0].Text)
	}
	// The Nestle 1904 table has no Cherith English column filled: the Berean gloss is used.
	n := installMacula(t, lib, "mn1904", "MACULA-N1904", "grc", false, maculaFile(t, "macula-greek-n1904-sample.tsv"))
	if n.Version != MaculaVersion {
		t.Errorf("version %q", n.Version)
	}
	nm, _ := lib.Get("mn1904")
	if !strings.Contains(verseMarkup(t, nm, 40001001), `g="of Jesus"`) {
		t.Errorf("N1904: %s", verseMarkup(t, nm, 40001001))
	}
}

func TestMaculaHebrew(t *testing.T) {
	lib := NewLibrary(t.TempDir())
	t.Cleanup(lib.Close)
	installMacula(t, lib, "mwlc", "MACULA-WLC", "hbo", true, maculaFile(t, "macula-hebrew-sample.tsv"))
	mod, err := lib.Get("mwlc")
	if err != nil {
		t.Fatal(err)
	}
	if mod.Interlinear != "ready" || mod.Tagged || mod.Versification != "hebrew" {
		t.Errorf("interlinear %q, tagged %v, versification %q", mod.Interlinear, mod.Tagged, mod.Versification)
	}
	if t0, ok := OriginalTestament(mod.Meta); !ok || t0 != 0 {
		t.Errorf("original testament %d %v", t0, ok)
	}
	mk := verseMarkup(t, mod, 1001001)
	for _, want := range []string{
		// a prefix and a stem: split at the prefix, one gloss and one number for each part (the prefix has none), the stem's
		// number, grammar and lemma for the word
		`<w s="H7225" m="HR/Ncfsa" g="in/beginning" t="bə/rēʾšiyṯ" l=`,
		`" p="/H7225">`,
		`<w s="H1254" m="HVqp3ms" g="created" t="bārāʾ" l=`,
		// the particle with no English: its gloss is the source's own
		`g="(et)"`,
		// the sof pasuq stays on the last word of the verse
		`׃</w>`,
	} {
		if !strings.Contains(mk, want) {
			t.Errorf("Gen 1:1 lacks %s in %s", want, mk)
		}
	}
	for _, bad := range []string{"002003003004", "006653001001000", "ἐν", "起初"} {
		if strings.Contains(mk, bad) {
			t.Errorf("markup has %q (a column that is not CC BY): %s", bad, mk)
		}
	}
}

// A word with a pronominal suffix (the sample has none): made-up rows in the layout of the table.
func TestMaculaHebrewSuffix(t *testing.T) {
	const tbl = "xml:id\tref\tclass\ttext\ttransliteration\tafter\tstrongnumberx\tstronglemma\tenglish\tgloss\tmorph\tlang\tlemma\n" +
		"o1\tGEN 1:1!1\tcj\tוְ\tvə\t\t2050b\tוְ\tand\tand\tC\tH\tוְ\n" +
		"o2\tGEN 1:1!1\tnoun\tדְּבָרוֹ\tdəḇārô\t־\t1697\tדָּבָר\tword\tword\tNcmsc\tH\tדָּבָר\n" +
		"o3\tGEN 1:1!1\tpron\tוֹ\tô\t־\t\t\this\this\tSp3ms\tH\t\n"
	lib := NewLibrary(t.TempDir())
	t.Cleanup(lib.Close)
	installMacula(t, lib, "mwlc", "MACULA-WLC", "hbo", true, strings.NewReader(tbl))
	mod, _ := lib.Get("mwlc")
	mk := verseMarkup(t, mod, 1001001)
	for _, want := range []string{`<w s="H1697" m="HC/Ncmsc/Sp3ms" g="and/word/his" t="və/dəḇārô/ô" l=`, `" p="/H1697/">`, `־</w>`, `/`} {
		if !strings.Contains(mk, want) {
			t.Errorf("markup %s lacks %s", mk, want)
		}
	}
	if strings.Contains(mk, "H1697\"") && strings.Count(mk, "H1697") != 2 {
		t.Errorf("the number should be on s and p only: %s", mk)
	}
}

// The person's choice of original text decides which installed text the reverse interlinear takes its words from.
func TestReverseChosenOriginal(t *testing.T) {
	e := &env{t: t, r: command.NewRegistry(), dir: t.TempDir(), src: t.TempDir()}
	lib := NewLibrary(e.dir)
	t.Cleanup(lib.Close)
	RegisterLibrary(e.r, lib)
	installMacula(t, lib, "msbl", "MACULA-SBLGNT", "grc", false, maculaFile(t, "macula-greek-sblgnt-sample.tsv"))
	installMacula(t, lib, "mn1904", "MACULA-N1904", "grc", false, maculaFile(t, "macula-greek-n1904-sample.tsv"))
	installMacula(t, lib, "mwlc", "MACULA-WLC", "hbo", true, maculaFile(t, "macula-hebrew-sample.tsv"))
	eng := []Entry{
		{ID: 40001001, Markup: `<w lemma="strong:G0976">The book</w> of the <w lemma="strong:G1078">generation</w>`},
		{ID: 1001001, Markup: `<w lemma="strong:H07225">In the beginning</w>`},
	}
	if _, _, err := lib.InstallEntries(context.Background(), InstallOptions{ID: "kjvm", Name: "KJV", Language: "en", Licence: MustLicence(licence.PublicDomain, "")}, "osis",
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
	of := func(ref, old, nw string) ReverseVerse {
		var r ReverseResult
		e.must("bible.reverse", map[string]any{"module": "kjvm", "ref": ref, "original_old": old, "original_new": nw}, &r)
		if len(r.Verses) != 1 {
			t.Fatalf("result %+v", r)
		}
		return r.Verses[0]
	}
	if v := of("Matt 1:1", "", "mn1904"); v.Original != "mn1904" {
		t.Errorf("chosen mn1904: %+v", v)
	}
	if v := of("Matt 1:1", "", "msbl"); v.Original != "msbl" {
		t.Errorf("chosen msbl: %+v", v)
	}
	if v := of("Matt 1:1", "", ""); v.Original == "" {
		t.Errorf("default: %+v", v)
	}
	// A choice that is not installed, or a text of the other testament, is ignored.
	if v := of("Matt 1:1", "", "nothere"); v.Original == "" || v.Original == "nothere" {
		t.Errorf("missing choice: %+v", v)
	}
	if v := of("Gen 1:1", "mn1904", ""); v.Original != "mwlc" {
		t.Errorf("Greek chosen for the Old Testament: %+v", v)
	}
	if v := of("Gen 1:1", "mwlc", ""); v.Original != "mwlc" || len(v.Words) != 1 || v.Words[0].Originals[0].Strong != "H7225" {
		t.Errorf("Hebrew: %+v", v)
	}
	v := of("Matt 1:1", "", "mn1904")
	if len(v.Words) == 0 || len(v.Words[0].Originals) == 0 || v.Words[0].Originals[0].Gloss != "[The] book" {
		t.Errorf("words: %+v", v.Words)
	}
}
