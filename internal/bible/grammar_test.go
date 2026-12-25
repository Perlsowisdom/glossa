package bible

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestParseMorph(t *testing.T) {
	said := func(code string) string {
		var out []string
		for _, p := range parseMorph(code) {
			out = append(out, p.String())
		}
		return strings.Join(out, " + ")
	}
	for code, want := range map[string]string{
		"V-2AAP-NSM":         "verb aorist active participle nominative masculine singular",
		"V-AOI-3S-ATT":       "verb aorist passive indicative third person singular",
		"robinson:V-PAM-2P":  "verb present active imperative second person plural",
		"P-1GS":              "pronoun first person genitive singular",
		"CONJ + G1565=D-APM": "conjunction + pronoun accusative masculine plural",
		"HR/Ncfsa":           "preposition + noun feminine singular absolute",
		"Hc/Vqw3ms":          "conjunction + verb qal sequential imperfect third person masculine singular",
		"HTd/Vhrmpa":         "article + verb hiphil participle masculine plural absolute",
		"HR/Vqcc":            "preposition + verb qal infinitive construct",
		"AVqp3mp":            "verb peal perfect third person masculine plural",
		"oshm:HNcmsc/Sp3ms":  "noun masculine singular construct + suffix third person masculine singular",
		"strongMorph:TH8804": "",
		"packard:V-AAI-3S":   "",
	} {
		if got := said(code); got != want {
			t.Errorf("%s: %q, want %q", code, got, want)
		}
	}
}

func TestGrammarSearch(t *testing.T) {
	lib := NewLibrary(t.TempDir())
	t.Cleanup(lib.Close)
	ctx := context.Background()
	for id, src := range map[string]string{"tahot": tahotInterlinear, "tagnt": tagntInterlinear} {
		o := InstallOptions{ID: id, Name: id, Source: "https://x/STEPBible-Data#" + strings.ToUpper(id)}
		if _, _, err := lib.InstallSTEP(ctx, o, []io.Reader{strings.NewReader(src)}); err != nil {
			t.Fatal(err)
		}
	}
	lex := []Headword{{Key: "G0746", Strong: "G746", Lemma: "ἀρχή", Translit: "archē"}}
	if _, err := lib.InstallHeadwords(ctx, InstallOptions{ID: "lex", Name: "lex", Kind: KindLexicon}, lex); err != nil {
		t.Fatal(err)
	}
	c := cmds{lib}
	for _, tc := range []struct {
		name string
		p    GrammarParams
		want string // the matched words
	}{
		{"lemma without accents or points", GrammarParams{Word: "ברא"}, "בָּרָ֣א"},
		{"Strong's number of a prefix", GrammarParams{Word: "H9003"}, "בְּרֵאשִׁ֖ית"},
		{"transliteration through the lexicon", GrammarParams{Word: "arche"}, "ἀρχῇ"},
		{"grammar of one part of a Hebrew word", GrammarParams{POS: "preposition"}, "בְּרֵאשִׁ֖ית Ἐν"},
		{"grammar and word together", GrammarParams{Word: "λόγος", Case: "nominative"}, "Λόγος"},
		{"grammar the word does not have", GrammarParams{Word: "λόγος", Case: "dative"}, ""},
		{"a Hebrew stem", GrammarParams{Stem: "qal", Form: "perfect"}, "בָּרָ֣א"},
		{"a run of books", GrammarParams{POS: "preposition", Ref: "Matt–Rev"}, "Ἐν"},
	} {
		res, err := c.grammar(ctx, nil, tc.p)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		var got []string
		for _, h := range res.Hits {
			for _, w := range h.Words {
				got = append(got, w.Word)
				if !strings.Contains(h.Snippet, "<mark>"+w.Word+"</mark>") {
					t.Errorf("%s: %q is not marked in %q", tc.name, w.Word, h.Snippet)
				}
			}
		}
		if strings.Join(got, " ") != tc.want || res.Words != len(got) {
			t.Errorf("%s: %q (%d), want %q", tc.name, got, res.Words, tc.want)
		}
	}
	if _, err := c.grammar(ctx, nil, GrammarParams{}); err == nil {
		t.Error("a search for nothing was accepted")
	}
}
