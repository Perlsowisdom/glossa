package bible

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/verse"
)

// Word lines in the layout of STEPBible's TAHOT and TAGNT (CC BY 4.0), typed by hand for these tests: a few
// public-domain words, not copied from the data files. TAHOT columns: reference, Hebrew, transliteration,
// translation, dStrongs, grammar, variants (two), root, alternative Strong's, conjoin, expanded tags.
const tahotInterlinear = "TAHOT test\n" +
	"Eng (Heb) Ref & Type\tHebrew\tTransliteration\tTranslation\tdStrongs\tGrammar\tMeaning Variants\tSpelling Variants\tRoot dStrong+Instance\tAlt Strongs+Instance\tConjoin word\tExpanded Strong tags\n" +
	"Gen.1.1#01=L\tבְּ/רֵאשִׁ֖ית\tbe./re.Shit\tin/ beginning\tH9003/{H7225G}\tHR/Ncfsa\t\t\tH7225G\tH7225\t\tH9003=ב=in/{H7225G=רֵאשִׁית=: beginning»first:1_beginning}\n" +
	"Gen.1.1#02=L\tבָּרָ֣א\tba.Ra'\the created\t{H1254A}\tHVqp3ms\t\t\tH1254A\tH1254\t\t{H1254A=בָּרָא=to create}\n" +
	"Gen.1.1#03=L\tאֵ֥ת\t'et\t<obj.>\t{H0853}\tHTo\t\t\t\t\t\t{H0853=אֵת=<obj.>}\n" +
	"Gen.1.1#04=L\tוְ/אֵ֖ת\tve.'Et\tand/ <obj.>\tH9002/{H0853}\tHC/To\t\t\t\t\t\t\n"

const tagntInterlinear = "TAGNT test\n" +
	"Word & Type\tGreek\tEnglish translation\tdStrongs = Grammar\tDictionary form =  Gloss\tEditions\n" +
	"Jhn.1.1#01=NKO\tἘν (En)\tIn\tG1722=PREP\tἐν=in\tNA28+NA27\n" +
	"Jhn.1.1#02=NKO\tἀρχῇ (archē)\t[the] beginning\tG0746=N-DSF\tἀρχή=beginning\tNA28+NA27\n" +
	"Jhn.1.1#03=K\tὁ (ho)\tthe\tG3588=T-NSM\tὁ=the\tTR\n" +
	"Jhn.1.1#04=NKO\tΛόγος (Logos)\tWord\tG3056=N-NSM\tλόγος=word\tNA28+NA27\n"

func TestSTEPKeepsInterlinearFields(t *testing.T) {
	lib := NewLibrary(t.TempDir())
	t.Cleanup(lib.Close)
	ctx := context.Background()
	m, _, err := lib.InstallSTEP(ctx, InstallOptions{ID: "step", Name: "STEP", Language: "grc", Source: "https://x/STEPBible-Data#TAGNT"},
		[]io.Reader{strings.NewReader(tahotInterlinear), strings.NewReader(tagntInterlinear)})
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != StepVersion {
		t.Errorf("version %q", m.Version)
	}
	mod, err := lib.Get("step")
	if err != nil {
		t.Fatal(err)
	}
	if mod.Interlinear != "ready" {
		t.Errorf("interlinear = %q", mod.Interlinear)
	}
	read := func(id verse.ID) string {
		vs, err := mod.Read(ctx, verse.Range{Start: id, End: id})
		if err != nil || len(vs) != 1 {
			t.Fatalf("read %d: %v %v", id, vs, err)
		}
		return vs[0].Markup
	}
	heb := read(1001001)
	for _, want := range []string{
		// the word is split at its prefix; the gloss is split to match; each part keeps its Strong's number
		`<w s="H7225" m="HR/Ncfsa" g="in/ beginning" t="be./re.Shit" l="רֵאשִׁית" u="בְּ/רֵאשִׁ֖ית" p="H9003/H7225">בְּרֵאשִׁ֖ית</w>`,
		// no prefix: no u or p
		`<w s="H1254" m="HVqp3ms" g="he created" t="ba.Ra'" l="בָּרָא">`,
		`u="וְ/אֵ֖ת" p="H9002/H853"`,
	} {
		if !strings.Contains(heb, want) {
			t.Errorf("Hebrew markup lacks %s\n%s", want, heb)
		}
	}
	grc := read(43001001)
	for _, want := range []string{
		`<w s="G1722" m="PREP" g="In" t="En" l="ἐν">Ἐν</w>`,
		`<w s="G3056" m="N-NSM" g="Word" t="Logos" l="λόγος">Λόγος</w>`,
	} {
		if !strings.Contains(grc, want) {
			t.Errorf("Greek markup lacks %s\n%s", want, grc)
		}
	}
	if strings.Contains(grc, "G3588") {
		t.Errorf("a word outside the Nestle-Aland text was kept: %s", grc)
	}
}

func TestSTEPOldModuleIsDetected(t *testing.T) {
	lib := NewLibrary(t.TempDir())
	t.Cleanup(lib.Close)
	ctx := context.Background()
	// A module as the importer made it before the interlinear change: no Version, words with s, m and g only.
	old := Meta{ID: "oldstep", Kind: KindBible, Name: "Old TAGNT", Abbreviation: "TAGNT", Language: "grc", Versification: "english",
		Source: "https://raw.githubusercontent.com/STEPBible/STEPBible-Data/master#TAGNT", Books: []string{"John"}, VerseCount: 1, CreatedAt: time.Now().Unix()}
	v := []Verse{{ID: 43001001, End: 43001001, Text: "Ἐν", Markup: `<w s="G1722" m="PREP" g="In">Ἐν</w>`}}
	if err := lib.place(ctx, old, v, nil, false); err != nil {
		t.Fatal(err)
	}
	other := old
	other.ID, other.Source = "kjv", "https://example.org/kjv"
	if err := lib.place(ctx, other, v, nil, false); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"oldstep": "old", "kjv": ""} {
		m, err := lib.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if m.Interlinear != want {
			t.Errorf("%s: interlinear = %q, want %q", id, m.Interlinear, want)
		}
	}
	// An old module still reads: its words keep s, m and g.
	m, _ := lib.Get("oldstep")
	vs, err := m.Read(ctx, verse.Range{Start: 43001001, End: 43001001})
	if err != nil || len(vs) != 1 || !strings.Contains(vs[0].Markup, `g="In"`) {
		t.Errorf("old module: %v %v", vs, err)
	}
}
