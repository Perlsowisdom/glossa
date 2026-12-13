package bible

import (
	"bufio"
	"context"
	"io"
	"regexp"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/verse"
)

// STEPBible data (github.com/STEPBible/STEPBible-Data, CC BY 4.0, Tyndale House Cambridge) is
// tab-separated text with explanatory headers. Word lines of the tagged texts start with a
// reference such as "Gen.1.1#01=L" (TAHOT, the Hebrew Old Testament, in English verse numbering,
// with the Hebrew numbering in brackets: "Psa.3.1(3.2)#01=L") or "Mat.1.1#01=NKO" (TAGNT, the Greek
// New Testament; the letters say which editions have the word). Lexicon lines start with an
// extended Strong's number such as "G0026" or "H0001G".

var stepWord = regexp.MustCompile(`^([1-3]?[A-Z][a-z]{1,2})\.([0-9]+)\.([0-9]+)[^#\t]*#[0-9]+=([^\t]*)\t`)

// StepText says which tagged text a file holds.
type StepText string

const (
	StepHebrew StepText = "tahot"
	StepGreek  StepText = "tagnt"
)

// StepVersion is the Version a TAHOT or TAGNT module is installed with. Version 1 (the Version left empty)
// kept only s, m and g on each word; "step-2" also keeps the transliteration (t), the lemma (l) and, for a
// Hebrew word with prefixes or suffixes, the word split at its "/" (u) and the Strong's number of each part (p).
// A module installed before that is "old": it still reads, but has no such lines (Meta.Interlinear).
// "step-3" decides which Greek words to keep from the Editions column (NA27 or NA28), and records the SBL
// edition: a word the SBL edition lacks has e="N", and a word only the SBL edition has is written as a <y>
// element, in the markup only (never in the verse's text), so the Nestle-Aland reading is unchanged for
// everything that does not ask for the SBL one (Meta.Editions).
const StepVersion = "step-3"

// stepVersionLines is the last version before step-3: it has the interlinear lines but not the SBL edition.
const stepVersionLines = "step-2"

// InstallSTEP makes one Bible module from STEPBible tagged-text files (TAHOT and/or TAGNT), read
// in order. Each word becomes a <w> element with its Strong's number, morphology and gloss, and the
// transliteration, lemma and word parts the interlinear display (docs/adr/0022) draws.
func (l *Library) InstallSTEP(ctx context.Context, o InstallOptions, files []io.Reader) (Meta, []string, error) {
	o.Version = StepVersion
	b := newBuilder()
	for _, f := range files {
		if err := readSTEPText(ctx, f, b); err != nil {
			return Meta{}, nil, err
		}
	}
	b.endVerse()
	return l.finish(ctx, o, Doc{}, b)
}

func readSTEPText(ctx context.Context, r io.Reader, b *builder) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	cur := verse.ID(-1)
	glue := false // the last word ended with a maqqef, so no space follows
	for n := 0; sc.Scan(); n++ {
		if n%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		line := sc.Text()
		m := stepWord.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		f := strings.Split(line, "\t")
		id, err := STEPRef(m[1] + "." + m[2] + "." + m[3])
		if err != nil {
			b.warn("%s: %v", m[0], err)
			continue
		}
		greek := id.Book() >= 40
		na, sblOnly, flag := true, false, ""
		if greek {
			na, sblOnly, flag = stepEdition(f, m[4])
			if !na && !sblOnly {
				continue // in neither the Nestle-Aland text nor the SBL edition
			}
		}
		if id != cur {
			b.startVerse(id, id)
			cur, glue = id, true
		}
		w := stepFields(f, greek)
		word, strong := w.word, w.strong
		if word == "" {
			continue
		}
		attrs := attr("s", strong) + attr("m", w.morph) + attr("g", w.gloss) +
			attr("t", w.translit) + attr("l", w.lemma) + attr("u", w.parts) + attr("p", w.partStrongs)
		if sblOnly {
			// Only the SBL edition has this word: it is in the markup, not in the text.
			b.openSpan("y", attrs, true, false)
			b.addText(" " + word)
			b.closeSpan("y")
			glue = false
			continue
		}
		if !glue {
			b.addText(" ")
		}
		b.openSpan("w", attrs+attr("e", flag), false, false)
		b.addText(word)
		b.closeSpan("w")
		if strong != "" {
			b.strong([]string{strong})
		}
		glue = strings.HasSuffix(word, "־")
	}
	return sc.Err()
}

// stepEdition says which Greek reading a TAGNT word line belongs to, from its Editions column (the sixth): na when
// NA27 or NA28 has the word, sblOnly when the SBL edition has it and neither NA does, and flag "N" when a Nestle-Aland
// word is not in the SBL edition. A displaced word ("SBL»1") is in the edition. Without the column (a line cut
// short, or an empty one) the Word Type decides, as it did before step-3: a capital N is a Nestle-Aland word.
func stepEdition(f []string, wordType string) (na, sblOnly bool, flag string) {
	if len(f) < 6 || strings.TrimSpace(f[5]) == "" {
		return strings.Contains(wordType, "N"), false, ""
	}
	var sbl bool
	for _, e := range strings.Split(f[5], "+") {
		e, _, _ = strings.Cut(e, "»")
		e, _, _ = strings.Cut(e, "«")
		switch strings.TrimSpace(e) {
		case "NA27", "NA28":
			na = true
		case "SBL":
			sbl = true
		}
	}
	if na && !sbl {
		flag = "N"
	}
	return na, sbl && !na, flag
}

var braced = regexp.MustCompile(`\{([HG][0-9]+[A-Za-z]?)\}`)

// stepLemma finds the lexical form in a TAHOT expanded tag: "H9003=ב=in/{H7225G=רֵאשִׁית=: beginning»first}".
var stepLemma = regexp.MustCompile(`\{[HG][0-9]+[A-Za-z]?=([^=}]+)=`)

// stepWordFields are what one word line gives. parts is the word split at its prefixes and suffixes with "/"
// (only when it has some), and partStrongs the Strong's number of each part, also "/" joined.
type stepWordFields struct {
	word, strong, morph, gloss string
	translit, lemma            string
	parts, partStrongs         string
}

// stepFields picks the word, its main Strong's number (without the extended letter), its
// morphology code, its English gloss, its transliteration and its lemma from a word line.
func stepFields(f []string, greek bool) stepWordFields {
	get := func(i int) string {
		if i < len(f) {
			return strings.TrimSpace(f[i])
		}
		return ""
	}
	if greek {
		word, rest, _ := strings.Cut(get(1), " (")
		translit := strings.TrimSuffix(strings.TrimSpace(rest), ")")
		code := get(3)
		num, mo, _ := strings.Cut(code, "=")
		if i := strings.LastIndex(strings.ReplaceAll(num, "«", "|"), "|"); i >= 0 {
			num = strings.ReplaceAll(num, "«", "|")[i+1:]
		}
		lemma, _, _ := strings.Cut(get(4), "=")
		return stepWordFields{word: word, strong: baseStrong(normStrong(num)), morph: mo, gloss: get(2),
			translit: translit, lemma: strings.TrimSpace(lemma)}
	}
	w := stepWordFields{word: strings.NewReplacer("/", "", `\`, "").Replace(get(1)), gloss: get(3), morph: get(5), translit: get(2)}
	if m := braced.FindStringSubmatch(get(4)); m != nil {
		w.strong = baseStrong(normStrong(m[1]))
	}
	if m := stepLemma.FindStringSubmatch(get(11)); m != nil {
		w.lemma = strings.TrimSpace(m[1])
	}
	if raw := strings.ReplaceAll(get(1), `\`, ""); strings.Contains(raw, "/") {
		w.parts = raw
		var nums []string
		for _, p := range strings.Split(get(4), "/") {
			n := strings.Trim(strings.TrimSpace(p), "{}")
			if n != "" {
				n = baseStrong(normStrong(n))
			}
			nums = append(nums, n)
		}
		w.partStrongs = strings.Join(nums, "/")
	}
	return w
}

var stepLexLine = regexp.MustCompile(`^([HG][0-9]{4}[A-Za-z]?)\t`)

// ReadSTEPLexicon reads a STEPBible brief lexicon (TBESH or TBESG). Each line becomes an entry
// keyed by its Strong's number. With meanings false only the gloss is kept, not the definition.
func ReadSTEPLexicon(r io.Reader, meanings bool) ([]Headword, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	var out []Headword
	for sc.Scan() {
		line := sc.Text()
		if !stepLexLine.MatchString(line) {
			continue
		}
		f := strings.Split(line, "\t")
		for len(f) < 8 {
			f = append(f, "")
		}
		// eStrong, dStrong ("H0001G = …"), uStrong, word, transliteration, morphology, gloss, meaning
		d, _, _ := strings.Cut(f[1], " ")
		h := Headword{Key: strings.TrimSpace(d), Strong: normStrong(f[0]), Lemma: strings.TrimSpace(f[3]),
			Translit: strings.TrimSpace(f[4]), Morph: strings.TrimSpace(f[5]), Gloss: strings.TrimSpace(f[6])}
		if h.Key == "" {
			h.Key = f[0]
		}
		if meanings {
			h.Text, h.Markup = stepMeaning(f[7])
		}
		if h.Text == "" {
			h.Text, h.Markup = h.Gloss, esc(h.Gloss)
		}
		out = append(out, h)
	}
	return out, sc.Err()
}

var (
	stepRef  = regexp.MustCompile(`<ref='([^']*)'>(.*?)</ref>`)
	stepTags = regexp.MustCompile(`<[^>]*>`)
	stepBR   = regexp.MustCompile(`(?i)<br\s*/?>`)
)

// stepMeaning turns a lexicon definition's light HTML into Glossa markup: <br> becomes a
// paragraph, <ref='Jhn.13.35'> a reference, and other tags are dropped.
func stepMeaning(s string) (string, string) {
	s = strings.ReplaceAll(strings.TrimSpace(s), "__", "")
	var text, markup strings.Builder
	parts := stepBR.Split(s, -1)
	for i, p := range parts {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if i > 0 && markup.Len() > 0 {
			markup.WriteString("<p/>")
			text.WriteString(" ")
		}
		last := 0
		for _, m := range stepRef.FindAllStringSubmatchIndex(p, -1) {
			plain := clean(p[last:m[0]])
			text.WriteString(plain)
			markup.WriteString(esc(plain))
			label := clean(p[m[4]:m[5]])
			target := ""
			first, _, _ := strings.Cut(p[m[2]:m[3]], ";")
			if id, err := STEPRef(strings.TrimRight(strings.TrimSpace(first), ".")); err == nil {
				target = id.OSIS()
			}
			text.WriteString(label)
			markup.WriteString("<r" + attr("o", target) + ">" + esc(label) + "</r>")
			last = m[1]
		}
		plain := clean(p[last:])
		text.WriteString(plain)
		markup.WriteString(esc(plain))
	}
	return squeeze(text.String()), squeeze(markup.String())
}

func clean(s string) string { return unescape(stepTags.ReplaceAllString(s, "")) }
