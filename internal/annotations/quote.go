package annotations

import (
	"strings"
	"unicode"
	"unicode/utf16"
)

// ContextChars is how much text a TextQuoteSelector carries on each side of the words (ADR 0018).
const ContextChars = 32

// Quote is a TextQuoteSelector's three parts.
type Quote struct {
	Prefix string
	Exact  string
	Suffix string
}

// Doc is the text of one resource of a publication, one string per paragraph. Positions inside it are
// (paragraph, UTF-16 unit) pairs, as the reader counts them, or rune indexes into the whole text, in which the
// paragraphs are joined by a newline.
type Doc struct {
	Paras []string
	runes []rune
	start []int // rune index of each paragraph's first character in runes
}

// NewDoc prepares paragraphs for quoting and finding.
func NewDoc(paras []string) *Doc {
	d := &Doc{Paras: paras}
	for i, p := range paras {
		if i > 0 {
			d.runes = append(d.runes, '\n')
		}
		d.start = append(d.start, len(d.runes))
		d.runes = append(d.runes, []rune(p)...)
	}
	return d
}

// Index turns a paragraph (0-based) and a UTF-16 offset into a rune index; ok is false outside the text.
func (d *Doc) Index(para, off int) (int, bool) {
	if para < 0 || para >= len(d.Paras) || off < 0 {
		return 0, false
	}
	n := 0
	i := 0
	rs := []rune(d.Paras[para])
	for i < len(rs) && n < off {
		n += len(utf16.Encode(rs[i : i+1]))
		i++
	}
	if n < off {
		return 0, false
	}
	return d.start[para] + i, true
}

// Pos is the inverse of Index.
func (d *Doc) Pos(idx int) (para, off int) {
	for p := len(d.start) - 1; p >= 0; p-- {
		if idx >= d.start[p] {
			rs := []rune(d.Paras[p])
			end := min(idx-d.start[p], len(rs))
			return p, len(utf16.Encode(rs[:end]))
		}
	}
	return 0, 0
}

// Len is the length of the text in runes.
func (d *Doc) Len() int { return len(d.runes) }

// Slice is the text from rune index a up to b.
func (d *Doc) Slice(a, b int) string {
	a, b = max(0, a), min(len(d.runes), b)
	if a >= b {
		return ""
	}
	return string(d.runes[a:b])
}

// QuoteAt makes the quote for the words from rune a up to b, with ContextChars either side.
func (d *Doc) QuoteAt(a, b int) Quote {
	a, b = max(0, a), min(len(d.runes), b)
	return Quote{Prefix: d.Slice(a-ContextChars, a), Exact: d.Slice(a, b), Suffix: d.Slice(b, b+ContextChars)}
}

// Found says how a search for a quote went.
type Found int

const (
	NotFound  Found = iota // the words are not there
	Ambiguous              // they are there more than once and the text around them does not say which
	Unique                 // one place
)

// norm is text with every run of whitespace turned into one space, and where each kept character came from.
type norm struct {
	r   []rune
	src []int // index in the original of each rune in r
}

func normalise(rs []rune) norm {
	n := norm{r: make([]rune, 0, len(rs)), src: make([]int, 0, len(rs))}
	space := true // leading whitespace is dropped
	for i, c := range rs {
		if unicode.IsSpace(c) || c == ' ' {
			if !space {
				n.r = append(n.r, ' ')
				n.src = append(n.src, i)
			}
			space = true
			continue
		}
		space = false
		n.r = append(n.r, c)
		n.src = append(n.src, i)
	}
	for len(n.r) > 0 && n.r[len(n.r)-1] == ' ' {
		n.r, n.src = n.r[:len(n.r)-1], n.src[:len(n.src)-1]
	}
	return n
}

func normText(s string) []rune { return normalise([]rune(s)).r }

// collapse turns every run of whitespace into one space but keeps the spaces at the ends, which matter at the
// edge of a prefix or a suffix.
func collapse(s string) []rune {
	var out []rune
	space := false
	for _, c := range s {
		if unicode.IsSpace(c) || c == ' ' {
			space = true
			continue
		}
		if space {
			out = append(out, ' ')
			space = false
		}
		out = append(out, c)
	}
	if space {
		out = append(out, ' ')
	}
	return out
}

// Hit is one place a quote's words occur, with how well the text around it agrees with the quote's prefix and
// suffix (the number of characters that agree).
type Hit struct{ A, B, Score int }

// FindAll lists every place a quote's words occur: [A, B) in runes of the document. Spaces and line breaks are not
// told apart, so a quote from an app that writes text differently still matches.
func (d *Doc) FindAll(q Quote) []Hit {
	want := normText(q.Exact)
	if len(want) == 0 {
		return nil
	}
	hay := normalise(d.runes)
	pre, suf := collapse(q.Prefix), collapse(q.Suffix)
	var out []Hit
	for i := 0; i+len(want) <= len(hay.r); i++ {
		if !runesEqual(hay.r[i:i+len(want)], want) {
			continue
		}
		a, b, _ := d.span(hay, i, len(want))
		out = append(out, Hit{A: a, B: b, Score: commonSuffix(hay.r[:i], pre) + commonPrefix(hay.r[i+len(want):], suf)})
	}
	return out
}

// Choose picks the best of several places by their scores. One place needs no context. With more, the context
// must make one clearly better than the rest; otherwise it is Ambiguous and nothing is guessed.
func Choose(scores []int) (int, Found) {
	switch len(scores) {
	case 0:
		return -1, NotFound
	case 1:
		return 0, Unique
	}
	best, second, at := -1, -1, 0
	for i, s := range scores {
		if s > best {
			second, best, at = best, s, i
		} else if s > second {
			second = s
		}
	}
	if best <= 0 || best == second {
		return -1, Ambiguous
	}
	return at, Unique
}

// Find looks for a quote in the document and picks the place, if it can (see Choose). It returns the rune range
// [a, b) of the words.
func (d *Doc) Find(q Quote) (a, b int, f Found) {
	hits := d.FindAll(q)
	scores := make([]int, len(hits))
	for i, h := range hits {
		scores[i] = h.Score
	}
	i, f := Choose(scores)
	if f != Unique {
		return 0, 0, f
	}
	return hits[i].A, hits[i].B, Unique
}

// span turns a match in the normalised text back into the original's rune range.
func (d *Doc) span(hay norm, at, n int) (int, int, Found) {
	a := hay.src[at]
	b := hay.src[at+n-1] + 1
	return a, b, Unique
}

func runesEqual(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func commonSuffix(text, want []rune) int {
	n := 0
	for n < len(text) && n < len(want) && text[len(text)-1-n] == want[len(want)-1-n] {
		n++
	}
	return n
}

func commonPrefix(text, want []rune) int {
	n := 0
	for n < len(text) && n < len(want) && text[n] == want[n] {
		n++
	}
	return n
}

// Squash collapses whitespace, for comparing two pieces of text.
func Squash(s string) string { return strings.TrimSpace(string(normText(s))) }
