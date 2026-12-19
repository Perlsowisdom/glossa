package bible

import (
	"bufio"
	"context"
	"io"
	"strconv"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/verse"
)

// MACULA Greek and MACULA Hebrew (Clear Bible, github.com/Clear-Bible/macula-greek and macula-hebrew) give a word-level table
// for the SBL Greek New Testament, the Nestle 1904 text and the Westminster Leningrad Codex. Each row is one word (Greek) or
// one morpheme (Hebrew; the rows of one word share the reference "GEN 1:1!3"). Only columns whose licence is clear are read:
//
//	Greek:  ref, text, after, lemma, strong, morph, gloss (the Berean Interlinear's gloss, public domain since 2023), english
//	        (Cherith glosses, CC BY 4.0).
//	Hebrew: ref, text, transliteration, after, strongnumberx, lemma, morph, lang, english (Cherith glosses, CC BY 4.0), gloss.
//
// Never read: the semantic domains and word senses used "with permission" (ln, domain, lexdomain, contextualdomain, coredomain,
// sdbh, extends), the Greek Septuagint equivalents (greek, greekstrong), the Mandarin glosses, frames and participant referents.

// MaculaVersion is the Version a MACULA module is installed with. Its words carry the same attributes as the STEPBible ones
// (s, m, g, t, l and, for a Hebrew word with prefixes or suffixes, u and p), so the interlinear draws it unchanged.
const MaculaVersion = "macula-1"

// maculaRef reads "MAT 1:1!3" as a verse and the word's number in it.
func maculaRef(s string) (verse.ID, string, bool) {
	vs, word, _ := strings.Cut(s, "!")
	code, cv, ok := strings.Cut(vs, " ")
	c, v, ok2 := strings.Cut(cv, ":")
	if !ok || !ok2 {
		return 0, "", false
	}
	book := usfmBooks[code]
	ch, err1 := strconv.Atoi(c)
	vn, err2 := strconv.Atoi(v)
	if book == 0 || err1 != nil || err2 != nil {
		return 0, "", false
	}
	id, err := verse.Make(book, ch, vn)
	return id, word, err == nil
}

// maculaRow is one row of a table, read by column name.
type maculaRow struct {
	cols map[string]int
	f    []string
}

func (r maculaRow) get(name string) string {
	if i, ok := r.cols[name]; ok && i < len(r.f) {
		return strings.TrimSpace(r.f[i])
	}
	return ""
}

// maculaStrong turns "0871a" or "976" into H871 or G976 (the extended letter dropped).
func maculaStrong(prefix, s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return baseStrong(normStrong(prefix + s))
}

// InstallMacula makes one Bible module from a MACULA table (Greek: one file for the SBLGNT or the Nestle 1904 text; Hebrew:
// the Westminster Leningrad Codex), read in order.
func (l *Library) InstallMacula(ctx context.Context, o InstallOptions, hebrew bool, files []io.Reader) (Meta, []string, error) {
	o.Version = MaculaVersion
	b := newBuilder()
	for _, f := range files {
		if err := readMacula(ctx, f, b, hebrew); err != nil {
			return Meta{}, nil, err
		}
	}
	b.endVerse()
	return l.finish(ctx, o, Doc{}, b)
}

// maculaWord is a word as read, before it is written: Greek has one part, Hebrew one for each morpheme.
type maculaWord struct {
	id    verse.ID
	parts []maculaRow
}

func readMacula(ctx context.Context, r io.Reader, b *builder, hebrew bool) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	var cols map[string]int
	var cur maculaWord
	var curKey string
	cure := verse.ID(-1)
	glue := true
	flush := func() {
		if len(cur.parts) == 0 {
			return
		}
		if cur.id != cure {
			b.startVerse(cur.id, cur.id)
			cure, glue = cur.id, true
		}
		glue = writeMaculaWord(b, cur, hebrew, glue)
		cur = maculaWord{}
	}
	for n := 0; sc.Scan(); n++ {
		if n%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		line := strings.TrimSuffix(sc.Text(), "\r")
		if n == 0 {
			line = strings.TrimPrefix(line, "\xef\xbb\xbf")
			cols = map[string]int{}
			for i, name := range strings.Split(line, "\t") {
				cols[strings.TrimSpace(name)] = i
			}
			continue
		}
		if line == "" {
			continue
		}
		row := maculaRow{cols: cols, f: strings.Split(line, "\t")}
		id, _, ok := maculaRef(row.get("ref"))
		if !ok {
			b.warn("%s: not a verse of the Bible", row.get("ref"))
			continue
		}
		// A Greek row is a word by itself; the rows of a Hebrew word share its reference.
		if key := row.get("ref"); !hebrew || key != curKey {
			flush()
			curKey = key
		}
		cur.id = id
		cur.parts = append(cur.parts, row)
	}
	flush()
	return sc.Err()
}

// writeMaculaWord writes one word as a <w> and says whether the next word follows with no space (after a maqqef).
func writeMaculaWord(b *builder, w maculaWord, hebrew, glue bool) bool {
	first := w.parts[0]
	var text, strong, morph, gloss, translit, lemma, split, partStrongs string
	if !hebrew {
		text = first.get("text") + first.get("after") // the punctuation that follows (a space is trimmed away)
		text = strings.TrimSpace(text)
		strong = maculaStrong("G", first.get("strong"))
		morph = first.get("morph")
		gloss = firstNonEmpty(first.get("gloss"), first.get("english"))
		lemma = first.get("lemma")
	} else {
		// The head of a word is its last part that is not a pronominal suffix (morphology starting with S); the parts before
		// it are prefixes. Only the head carries a Strong's number: the prefix particles' numbers in the table are not the
		// ones the interlinear's number line is for.
		head := 0
		for i, p := range w.parts {
			if !strings.HasPrefix(p.get("morph"), "S") {
				head = i
			}
		}
		var texts, glosses, translits, nums, morphs []string
		for i, p := range w.parts {
			t := p.get("text")
			if i == len(w.parts)-1 {
				t += p.get("after") // sof pasuq or maqqef; get has trimmed a plain space
			}
			texts = append(texts, t)
			glosses = append(glosses, firstNonEmpty(p.get("english"), p.get("gloss")))
			if tr := p.get("transliteration"); tr != "" {
				translits = append(translits, tr)
			}
			n := ""
			if i == head {
				n = maculaStrong("H", p.get("strongnumberx"))
			}
			nums = append(nums, n)
			if m := p.get("morph"); m != "" {
				morphs = append(morphs, m)
			}
		}
		hp := w.parts[head]
		strong = nums[head]
		lemma = firstNonEmpty(hp.get("lemma"), hp.get("stronglemma"))
		translit = strings.Join(translits, "/")
		gloss = strings.Join(glosses, "/")
		morph = strings.ToUpper(firstNonEmpty(hp.get("lang"), "H")[:1]) + strings.Join(morphs, "/")
		text = strings.Join(texts, "")
		if len(w.parts) > 1 {
			split, partStrongs = strings.Join(texts, "/"), strings.Join(nums, "/")
		} else {
			gloss = glosses[0]
		}
	}
	if text == "" {
		return glue
	}
	attrs := attr("s", strong) + attr("m", morph) + attr("g", gloss) + attr("t", translit) + attr("l", lemma) + attr("u", split) + attr("p", partStrongs)
	if !glue {
		b.addText(" ")
	}
	b.openSpan("w", attrs, false, false)
	b.addText(text)
	b.closeSpan("w")
	if strong != "" {
		b.strong([]string{strong})
	}
	return strings.HasSuffix(text, "־")
}
