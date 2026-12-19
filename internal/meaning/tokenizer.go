// Package meaning finds passages by meaning (ADR 0030): it turns text into fingerprints with a small
// model that runs in Go, and compares them.
package meaning

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Tokenizer splits text into WordPiece tokens the way BERT's uncased tokenizer does: clean the
// text, lowercase it, strip accents, split at spaces and punctuation, then break each word into
// the longest pieces in the vocabulary, later pieces marked with "##".
type Tokenizer struct {
	ids map[string]int
	unk int
}

// maxWordChars is the longest word WordPiece breaks into pieces; longer words are unknown.
const maxWordChars = 100

func NewTokenizer(vocab []string) *Tokenizer {
	t := &Tokenizer{ids: make(map[string]int, len(vocab)), unk: -1}
	for i, w := range vocab {
		t.ids[w] = i
	}
	if id, ok := t.ids["[UNK]"]; ok {
		t.unk = id
	}
	return t
}

// IDs is text's token ids, without [CLS] or [SEP]. A word with no pieces in the vocabulary is [UNK].
func (t *Tokenizer) IDs(text string) []int {
	var out []int
	for _, w := range words(text) {
		out = t.pieces(w, out)
	}
	return out
}

var stripAccents = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// words cleans, lowercases and strips accents from text, and splits it into words and single
// punctuation marks.
func words(text string) []string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == 0 || r == 0xFFFD || (unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r'):
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		case isCJK(r) || isPunct(r):
			b.WriteRune(' ')
			b.WriteRune(r)
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	s, _, err := transform.String(stripAccents, strings.ToLower(b.String()))
	if err != nil {
		s = strings.ToLower(b.String())
	}
	return strings.Fields(s)
}

// pieces appends w's WordPiece ids to out.
func (t *Tokenizer) pieces(w string, out []int) []int {
	r := []rune(w)
	if len(r) > maxWordChars {
		return append(out, t.unk)
	}
	start := len(out)
	for i := 0; i < len(r); {
		found := -1
		j := len(r)
		for ; j > i; j-- {
			p := string(r[i:j])
			if i > 0 {
				p = "##" + p
			}
			if id, ok := t.ids[p]; ok {
				found = id
				break
			}
		}
		if found < 0 {
			return append(out[:start], t.unk)
		}
		out = append(out, found)
		i = j
	}
	return out
}

// isPunct is BERT's punctuation: ASCII symbols, and Unicode punctuation.
func isPunct(r rune) bool {
	if (r >= 33 && r <= 47) || (r >= 58 && r <= 64) || (r >= 91 && r <= 96) || (r >= 123 && r <= 126) {
		return true
	}
	return unicode.IsPunct(r)
}

// isCJK is a CJK ideograph, which BERT treats as a word of its own.
func isCJK(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) || (r >= 0x20000 && r <= 0x2A6DF) ||
		(r >= 0x2A700 && r <= 0x2B73F) || (r >= 0x2B740 && r <= 0x2B81F) || (r >= 0x2B820 && r <= 0x2CEAF) ||
		(r >= 0xF900 && r <= 0xFAFF) || (r >= 0x2F800 && r <= 0x2FA1F)
}
