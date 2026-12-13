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
	"Jhn.1.1#01=NKO\tἘν (En)\tIn\tG1722=PREP\tἐν=in\tNA28+NA27+SBL\n" +
	"Jhn.1.1#02=NKO\tἀρχῇ (archē)\t[the] beginning\tG0746=N-DSF\tἀρχή=beginning\tNA28+NA27+SBL\n" +
	"Jhn.1.1#03=K\tὁ (ho)\tthe\tG3588=T-NSM\tὁ=the\tTR\n" +
	"Jhn.1.1#04=NKO\tΛόγος (Logos)\tWord\tG3056=N-NSM\tλόγος=word\tNA28+NA27+SBL\n"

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

// Made-up TAGNT rows (not from the data files) for which Greek words are kept, and which edition each is in.
// The Word Type is lower case on the "River" word, as it is for about a thousand real words that NA27 or NA28 print.
const tagntEditions = "TAGNT test\n" +
	"Word & Type\tGreek\tEnglish translation\tdStrongs = Grammar\tDictionary form =  Gloss\tEditions\n" +
	"Mat.3.6#01=NKO\tἐν (en)\tin\tG1722=PREP\tἐν=in\tNA28+NA27+Tyn+SBL+WH+Treg+TR+Byz\n" +
	"Mat.3.6#02=no\tτῷ (tō)\tthe\tG3588=T-DSM\tὁ=the\tNA28+NA27+Tyn+SBL+WH+Treg\n" +
	"Mat.3.6#03=N(k)O\tκαί (kai)\tand\tG2532=CONJ\tκαί=and\tNA28+NA27+Tyn+WH\n" +
	"Mat.3.6#04=O\tπρῶτον (prōton)\tfirst\tG4413=ADV\tπρῶτος=first\tSBL+WH\n" +
	"Mat.3.6#05=K\tτοῦ (tou)\tof the\tG3588=T-GSM\tὁ=the\tTR+Byz\n" +
	"Mat.3.6#06=n(o)\tΛόγος (Logos)\tWord\tG3056=N-NSM\tλόγος=word\tNA27+SBL»1\n" +
	"Mat.3.7#01=NKO\tἘν (En)\tIn\tG1722=PREP\tἐν=in\n" +
	"Mat.3.7#02=K\tὁ (ho)\tthe\tG3588=T-NSM\tὁ=the\n" +
	"Mat.3.8#01=O\tμόνον (monon)\tonly\tG3441=ADV\tμόνος=only\tSBL\n"

func TestSTEPKeepsWordsByEdition(t *testing.T) {
	lib := NewLibrary(t.TempDir())
	t.Cleanup(lib.Close)
	ctx := context.Background()
	if _, _, err := lib.InstallSTEP(ctx, InstallOptions{ID: "ed", Name: "STEP", Language: "grc", Source: "https://x/STEPBible-Data#TAGNT"},
		[]io.Reader{strings.NewReader(tagntEditions)}); err != nil {
		t.Fatal(err)
	}
	mod, err := lib.Get("ed")
	if err != nil {
		t.Fatal(err)
	}
	if mod.Editions != "ready" {
		t.Errorf("editions = %q", mod.Editions)
	}
	read := func(id verse.ID) Verse {
		vs, err := mod.Read(ctx, verse.Range{Start: id, End: id})
		if err != nil || len(vs) != 1 {
			t.Fatalf("read %d: %v %v", id, vs, err)
		}
		return vs[0]
	}
	v := read(40003006)
	// A lower-case type is kept when NA27 or NA28 has the word; a word only in TR is not; a word only the SBL edition has
	// is in the markup (as <y>) and not in the text; a Nestle-Aland word the SBL edition lacks is flagged e="N".
	if v.Text != "ἐν τῷ καί Λόγος" {
		t.Errorf("text = %q", v.Text)
	}
	for _, want := range []string{
		`<w s="G3588" m="T-DSM" g="the" t="tō" l="ὁ">τῷ</w>`,
		`<w s="G2532" m="CONJ" g="and" t="kai" l="καί" e="N">καί</w>`,
		`<y s="G4413" m="ADV" g="first" t="prōton" l="πρῶτος"> πρῶτον</y>`,
		`<w s="G3056" m="N-NSM" g="Word" t="Logos" l="λόγος">Λόγος</w>`, // SBL»1: the SBL edition has it, displaced
	} {
		if !strings.Contains(v.Markup, want) {
			t.Errorf("markup lacks %s\n%s", want, v.Markup)
		}
	}
	if strings.Contains(v.Markup, "τοῦ") {
		t.Errorf("a TR-only word was kept: %s", v.Markup)
	}
	// With no Editions column the Word Type decides, as before.
	if v := read(40003007); v.Text != "Ἐν" {
		t.Errorf("fallback text = %q", v.Text)
	}
	// A verse that holds only SBL words still exists, with the SBL word in its markup.
	if v := read(40003008); v.Text != "" || !strings.Contains(v.Markup, "<y ") {
		t.Errorf("SBL-only verse: %+v", v)
	}
	// Searching and the Strong's index never see the SBL-only word.
	if hits, err := mod.SearchStrong(ctx, "G4413", verse.Range{Start: 40001001, End: 40028020}, 10); err != nil || len(hits) != 0 {
		t.Errorf("SBL-only word indexed: %v %v", hits, err)
	}
}

func TestSTEPOldVersionHasNoEditions(t *testing.T) {
	for v, want := range map[string]string{"step-3": "ready", "step-2": "old", "": "old"} {
		m := Meta{Kind: KindBible, Version: v, Source: "https://raw.githubusercontent.com/STEPBible/STEPBible-Data/master#TAGNT"}
		if got := editionsState(m); got != want {
			t.Errorf("version %q: %q, want %q", v, got, want)
		}
	}
	if got := editionsState(Meta{Kind: KindBible, Version: "step-3", Source: "https://x/STEPBible-Data#TAHOT"}); got != "" {
		t.Errorf("TAHOT: %q", got)
	}
	if got := interlinearState(Meta{Kind: KindBible, Version: "step-2", Source: "https://x/STEPBible-Data#TAGNT"}); got != "ready" {
		t.Errorf("step-2 interlinear: %q", got)
	}
}
