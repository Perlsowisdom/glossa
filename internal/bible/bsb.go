package bible

import (
	"bufio"
	"context"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/verse"
)

// The Berean Standard Bible translation tables (bereanbible.com/bsb_tables.tsv, public domain since 30 April 2023;
// docs/sources/bsb-tables.md) give one row for each phrase of the BSB, in English order, with the original word it
// translates: the word, its transliteration, its parsing, its Strong's number and its place in the original text. That is
// a true alignment, so the installed module's words say which original word each one translates, not just which number.
//
// The columns used (the first row names them): 0 Heb Sort, 1 Greek Sort (the word's place in the whole Hebrew or Greek
// text; the other column is 0 or 999999), 4 Language (Hebrew, Aramaic or Greek), 5 the original word, 7 transliteration,
// 8 parsing, 10 Strong's number in Hebrew, 11 in Greek, 12 the verse ("Genesis 1:1", on a verse's first row only),
// 13 heading, 15 paragraph, 17 text before, 18 the BSB phrase, 19 punctuation after, 20 closing quote, 21 footnote,
// 22 text at the end. A row whose phrase is "-", ". . ." or "vvv" is an original word the BSB does not translate there.

// BSBVersion is the Version a module made by InstallBSB has.
const BSBVersion = "bsb-1"

// The attributes of a <w> element of such a module, besides s (the Strong's number of the original word, H7225 or G1722):
//
//	o   the original word's place in its verse, counting from 1 (the words the tables list for the verse, in original order)
//	ow  the original word as written
//	ot  its transliteration
//	om  its parsing, as the tables give it
const (
	BSBAttrOrder    = "o"
	BSBAttrWord     = "ow"
	BSBAttrTranslit = "ot"
	BSBAttrMorph    = "om"
)

var bsbRef = regexp.MustCompile(`^(.+) ([0-9]+):([0-9]+)$`)

type bsbRow struct {
	f   []string
	key int // place in the original text
}

// InstallBSB makes one English Bible module from the translation tables file.
func (l *Library) InstallBSB(ctx context.Context, o InstallOptions, r io.Reader) (Meta, []string, error) {
	o.Version = BSBVersion
	b := newBuilder()
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	var group []bsbRow
	var ref string
	flush := func() {
		if len(group) > 0 {
			writeBSBVerse(b, ref, group)
		}
		group = group[:0]
	}
	for n := 0; sc.Scan(); n++ {
		if n%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return Meta{}, nil, err
			}
		}
		line := strings.TrimRight(sc.Text(), "\r")
		if n == 0 {
			line = strings.TrimPrefix(line, "\xef\xbb\xbf")
		}
		f := strings.Split(line, "\t")
		if len(f) < 23 || n == 0 {
			continue // the column names, or a short line
		}
		if f[12] != "" {
			flush()
			ref = strings.TrimSpace(f[12])
		}
		if ref == "" {
			continue
		}
		key := 0
		if f[4] == "Greek" {
			key, _ = strconv.Atoi(f[1])
		} else {
			key, _ = strconv.Atoi(f[0])
		}
		group = append(group, bsbRow{f: f, key: key})
	}
	if err := sc.Err(); err != nil {
		return Meta{}, nil, err
	}
	flush()
	b.endVerse()
	return l.finish(ctx, o, Doc{}, b)
}

var bsbSkipped = map[string]bool{"": true, "-": true, ". . .": true, "vvv": true}

func bsbText(s string) string {
	return strings.TrimSpace(unescape(stripTags(s)))
}

func writeBSBVerse(b *builder, ref string, rows []bsbRow) {
	m := bsbRef.FindStringSubmatch(ref)
	var id verse.ID
	if m != nil {
		if bk, ok := verse.LookupBook(m[1]); ok {
			c, _ := strconv.Atoi(m[2])
			v, _ := strconv.Atoi(m[3])
			id, _ = verse.Make(bk.Number, c, v)
		}
	}
	if id <= 0 {
		b.warn("%s: not a verse", ref)
		return
	}
	// The place of each original word in the verse: its rank among the verse's original words.
	var order []int
	for i, r := range rows {
		if r.f[5] != "" {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, c int) bool { return rows[order[a]].key < rows[order[c]].key })
	place := map[int]int{}
	for p, i := range order {
		place[i] = p + 1
	}
	first := rows[0].f
	if h := bsbText(first[13]); h != "" {
		b.openSpan("h", "", true, true)
		b.addText(h)
		b.closeSpan("h")
	}
	if first[15] != "" {
		b.paragraph()
	}
	b.startVerse(id, id)
	glue := true            // no space before the next word
	put := func(s string) { // punctuation or a quote mark: stuck to the word before it
		if s != "" {
			b.addText(s)
		}
	}
	for i, r := range rows {
		f := r.f
		if i > 0 && f[15] != "" {
			b.paragraph()
		}
		if q := strings.TrimSpace(f[17]); q != "" && !strings.Contains(q, "<") {
			if !glue {
				b.addText(" ")
			}
			b.addText(q)
			glue = true
		}
		phrase := strings.NewReplacer("[", "", "]", "").Replace(strings.TrimSpace(f[18]))
		if !bsbSkipped[phrase] {
			attrs := ""
			if f[5] != "" {
				prefix, num := "H", f[10]
				if f[4] == "Greek" {
					prefix, num = "G", f[11]
				}
				s := ""
				if num = strings.TrimSpace(num); num != "" {
					s = normStrong(prefix + num)
				}
				attrs = attr("s", s) + attr(BSBAttrOrder, strconv.Itoa(place[i])) + attr(BSBAttrWord, f[5]) +
					attr(BSBAttrTranslit, f[7]) + attr(BSBAttrMorph, f[8])
				if s != "" {
					b.strong([]string{s})
				}
			}
			if !glue {
				b.addText(" ")
			}
			b.openSpan("w", attrs, false, false)
			b.addText(phrase)
			b.closeSpan("w")
			glue = false
		}
		put(strings.TrimSpace(f[19]))
		put(strings.TrimSpace(f[20]))
		put(bsbText(f[22]))
		if note := bsbText(f[21]); note != "" {
			b.openSpan("f", "", true, false)
			b.addText(note)
			b.closeSpan("f")
		}
		if f[19] != "" || f[20] != "" || f[22] != "" {
			glue = false
		}
	}
}
