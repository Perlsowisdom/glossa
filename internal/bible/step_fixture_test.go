package bible

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/licence"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

// TestWriteSTEPFixture builds the small modules the interlinear e2e file (frontend/e2e/interlinear.e2e.mjs) opens, from
// word lines written here in the STEP format (not copied from the data files): a Hebrew module with Genesis 1 and a
// generated Psalm 119 (176 verses), a Greek one with John 1 and a generated John 6, and the same Greek text as a module
// installed before the interlinear change. It runs only when GLOSSA_STEP_FIXTURE_DIR names the folder to write to.
func TestWriteSTEPFixture(t *testing.T) {
	dir := os.Getenv("GLOSSA_STEP_FIXTURE_DIR")
	if dir == "" {
		t.Skip("GLOSSA_STEP_FIXTURE_DIR is not set")
	}
	lib := NewLibrary(dir)
	defer lib.Close()
	ctx := context.Background()
	lic := MustLicence(licence.CreativeCommons, "CC-BY-4.0")
	lic.Attribution = "Test fixture in the STEPBible data format, CC BY 4.0"
	origin := func(item string) string {
		return "https://raw.githubusercontent.com/STEPBible/STEPBible-Data/master#" + item
	}
	install := func(id, name, abbr, lang, item, text string) {
		_, _, err := lib.InstallSTEP(ctx, InstallOptions{ID: id, Name: name, Abbreviation: abbr, Language: lang, Versification: "english",
			Source: origin(item), Licence: lic, Replace: true}, []io.Reader{strings.NewReader(text)})
		if err != nil {
			t.Fatal(err)
		}
	}
	install("tahot", "Hebrew Old Testament (test fixture)", "TAHOT", "hbo", "TAHOT", fixtureHebrew())
	install("tagnt", "Greek New Testament (test fixture)", "TAGNT", "grc", "TAGNT", fixtureGreek())

	// A tagged English Bible (KJV-style words with Strong's numbers) for the reverse interlinear: Genesis 1:1-3 and John 1:1-3.
	var eng []Entry
	for v := 1; v <= 3; v++ {
		eng = append(eng,
			Entry{ID: verse.ID(1001000 + v), Markup: `<w lemma="strong:H07225">In the beginning</w> <w lemma="strong:H0430">God</w> <w lemma="strong:H01254">created</w> ` +
				`<w lemma="strong:H0853">the</w> <w lemma="strong:H08064">heaven</w> and <w lemma="strong:H0853">the</w> <w lemma="strong:H0776">earth</w>.`},
			Entry{ID: verse.ID(43001000 + v), Markup: `<w lemma="strong:G1722">In</w> <w lemma="strong:G0746">the beginning</w> <w lemma="strong:G1510">was</w> ` +
				`<w lemma="strong:G3588">the</w> <w lemma="strong:G3056">Word</w>, and the Word was with <w lemma="strong:G2316">God</w>.`})
	}
	if _, _, err := lib.InstallEntries(ctx, InstallOptions{ID: "kjvs", Name: "King James Version with Strong's (test fixture)", Abbreviation: "KJVS", Language: "en",
		Licence: MustLicence(licence.PublicDomain, ""), Replace: true}, "osis", func(emit func(Entry) error) error {
		for _, e := range eng {
			if err := emit(e); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// The same Greek text as the importer made it before the interlinear change: no version, and no t, l, u, p, e or SBL-only words.
	install("stepold", "Greek New Testament, old copy (test fixture)", "TAGNT-old", "grc", "TAGNT", fixtureGreek())
	mod, err := lib.Get("stepold")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := mod.db.Query(`SELECT id, end_id, text, markup FROM verses`)
	if err != nil {
		t.Fatal(err)
	}
	var vs []Verse
	strip := regexp.MustCompile(` (t|l|u|p|e)="[^"]*"|<y [^>]*>[^<]*</y>`)
	for rows.Next() {
		var v Verse
		if err := rows.Scan(&v.ID, &v.End, &v.Text, &v.Markup); err != nil {
			t.Fatal(err)
		}
		v.Markup = strip.ReplaceAllString(v.Markup, "")
		vs = append(vs, v)
	}
	rows.Close()
	old := mod.Meta
	old.Version, old.Interlinear = "", ""
	old.CreatedAt = time.Now().Unix()
	lib.Remove("stepold")
	if err := lib.place(ctx, old, vs, nil, false); err != nil {
		t.Fatal(err)
	}
}

const tahotHead = "TAHOT fixture\nEng (Heb) Ref & Type\tHebrew\tTransliteration\tTranslation\tdStrongs\tGrammar\tMeaning Variants\tSpelling Variants\tRoot dStrong+Instance\tAlt Strongs+Instance\tConjoin word\tExpanded Strong tags\n"
const tagntHead = "TAGNT fixture\nWord & Type\tGreek\tEnglish translation\tdStrongs = Grammar\tDictionary form =  Gloss\tEditions\n"

func fixtureHebrew() string {
	// Genesis 1:1-3, then a Psalm 119 made of the same few words, so a long chapter can be timed.
	gen := [][]string{
		{"בְּ/רֵאשִׁ֖ית", "be./re.Shit", "in/ beginning", "H9003/{H7225G}", "HR/Ncfsa", "H9003=ב=in/{H7225G=רֵאשִׁית=: beginning»first}"},
		{"בָּרָ֣א", "ba.Ra'", "he created", "{H1254A}", "HVqp3ms", "{H1254A=בָּרָא=to create}"},
		{"אֱלֹהִ֑ים", "'e.lo.Him", "God", "{H0430G}", "HNcmpa", "{H0430G=אֱלֹהִים=God}"},
		{"אֵ֥ת", "'et", "<obj.>", "{H0853}", "HTo", "{H0853=אֵת=<obj.>}"},
		{"הַ/שָּׁמַ֖יִם", "ha./sha.Ma.yim", "the/ heavens", "H9009/{H8064G}", "HTd/Ncmpa", "H9009=ה=the/{H8064G=שָׁמַיִם=heavens}"},
		{"וְ/אֵ֥ת", "ve./'et", "and/ <obj.>", "H9002/{H0853}", "HC/To", "H9002=ו=and/{H0853=אֵת=<obj.>}"},
		{"הָ/אָֽרֶץ׃", "ha./'A.rets", "the/ earth", "H9009/{H0776G}", "HTd/Ncfsa", "H9009=ה=the/{H0776G=אֶרֶץ=earth}"},
	}
	word := func(ref string, n int, w []string) string {
		return fmt.Sprintf("%s#%02d=L\t%s\t%s\t%s\t%s\t%s\t\t\t\t\t\t%s\n", ref, n, w[0], w[1], w[2], w[3], w[4], w[5])
	}
	var b strings.Builder
	b.WriteString(tahotHead)
	for v := 1; v <= 3; v++ {
		for i, w := range gen {
			b.WriteString(word(fmt.Sprintf("Gen.1.%d", v), i+1, w))
		}
	}
	for v := 1; v <= 176; v++ {
		for i := 0; i < 7; i++ {
			b.WriteString(word(fmt.Sprintf("Psa.119.%d", v), i+1, gen[(v+i)%len(gen)]))
		}
	}
	return b.String()
}

func fixtureGreek() string {
	jn := [][]string{
		{"Ἐν (En)", "In", "G1722=PREP", "ἐν=in"},
		{"ἀρχῇ (archē)", "[the] beginning", "G0746=N-DSF", "ἀρχή=beginning"},
		{"ἦν (ēn)", "was", "G1510=V-IAI-3S", "εἰμί=I am"},
		{"ὁ (ho)", "the", "G3588=T-NSM", "ὁ=the"},
		{"Λόγος (Logos)", "Word", "G3056=N-NSM", "λόγος=word"},
		{"θεὸν (theon)", "God", "G2316=N-ASM-T", "θεός=God"},
	}
	word := func(ref string, n int, w []string) string {
		ed := "NA28+NA27+SBL"
		if ref == "Jhn.1.1" && n == 3 {
			ed = "NA28+NA27" // "was": a Nestle-Aland word the SBL edition (as the fixture has it) lacks
		}
		return fmt.Sprintf("%s#%02d=NKO\t%s\t%s\t%s\t%s\t%s\n", ref, n, w[0], w[1], w[2], w[3], ed)
	}
	var b strings.Builder
	b.WriteString(tagntHead)
	for v := 1; v <= 3; v++ {
		for i, w := range jn {
			b.WriteString(word(fmt.Sprintf("Jhn.1.%d", v), i+1, w))
		}
		if v == 1 { // a word only the SBL edition has (as the fixture has it), last in John 1:1
			b.WriteString("Jhn.1.1#07=O\tκαὶ (kai)\tand\tG2532=CONJ\tκαί=and\tSBL+WH\n")
		}
	}
	for v := 1; v <= 71; v++ {
		for i := 0; i < 9; i++ {
			b.WriteString(word(fmt.Sprintf("Jhn.6.%d", v), i+1, jn[(v+i)%len(jn)]))
		}
	}
	return b.String()
}
