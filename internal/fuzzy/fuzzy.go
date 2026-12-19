// Package fuzzy turns the words a person types into an FTS5 query that forgives other word forms
// (love finds loved, loveth, loving) and misspellings (beleive finds believe). It reads the words an
// FTS5 index holds through an fts5vocab table, so it works on existing indexes without rebuilding
// them. Phrase and raw-syntax searches are left exact.
package fuzzy

import (
	"context"
	"database/sql"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Words splits a query into words where the indexes' tokenizer does: at anything but a letter, digit
// or accent.
func Words(q string) []string {
	return strings.FieldsFunc(q, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r)
	})
}

// Exact is the query without forgiveness: each word quoted, so punctuation is safe. mode is all, any,
// phrase or fts (raw FTS5 syntax).
func Exact(q, mode string) string {
	switch mode {
	case "fts":
		return q
	case "phrase":
		return `"` + strings.Join(strings.Fields(strings.ReplaceAll(q, `"`, "")), " ") + `"`
	}
	words := Words(q)
	for i, w := range words {
		words[i] = quote(w)
	}
	return join(words, mode)
}

// QueryFunc runs a query: a *sql.DB's, a *sql.Conn's or the library store's.
type QueryFunc func(ctx context.Context, query string, args ...any) (*sql.Rows, error)

// Match is the forgiving query for q. vocab is a table or view with a term column that lists the
// words an FTS5 index holds, such as an fts5vocab table. Each word matches itself, its other forms
// in the index and, when the index does not hold the word, words it begins (it may be unfinished)
// and its closest spellings. For phrase and fts modes it is Exact.
func Match(ctx context.Context, query QueryFunc, vocab, q, mode string) (string, error) {
	if mode == "phrase" || mode == "fts" {
		return Exact(q, mode), nil
	}
	words := Words(q)
	for i, w := range words {
		terms, err := expand(ctx, query, vocab, w)
		if err != nil {
			return "", err
		}
		for j, t := range terms {
			terms[j] = quote(t)
		}
		words[i] = "(" + strings.Join(terms, " OR ") + ")"
	}
	return join(words, mode), nil
}

func join(words []string, mode string) string {
	if mode == "any" {
		return strings.Join(words, " OR ")
	}
	return strings.Join(words, " AND ")
}

func quote(w string) string { return `"` + strings.ReplaceAll(w, `"`, "") + `"` }

// Limits on how many index words one typed word may stand for.
const (
	maxForms    = 24
	maxSpelling = 4
	scanRows    = 50000
)

// expand is the index words that w stands for: w itself, its forms, and, when the index lacks w,
// words that begin with it (a word still being typed) and its nearest spellings.
func expand(ctx context.Context, c QueryFunc, vocab, w string) ([]string, error) {
	w = fold(w)
	if w == "" {
		return []string{""}, nil
	}
	stem := Stem(w)
	out := []string{w}
	seen := map[string]bool{w: true}
	known := false
	add := func(t string) {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	// Forms: index words with the same stem. They all begin with the stem's first letters.
	forms, err := terms(ctx, c, vocab, prefix(stem, len([]rune(stem))), maxForms*8)
	if err != nil {
		return nil, err
	}
	for _, t := range forms {
		if t == w {
			known = true
		} else if Stem(t) == stem && len(out) < maxForms {
			add(t)
		}
	}
	if known || len(out) > 1 || len([]rune(w)) < 3 {
		return out, nil
	}
	// Neither the word nor a form of it is in the index: it may be unfinished, or misspelled.
	started, err := terms(ctx, c, vocab, w, maxForms)
	if err != nil {
		return nil, err
	}
	for _, t := range started {
		add(t)
	}
	if len(out) > 1 || len([]rune(w)) < 4 {
		return out, nil
	}
	// shortcut: a misspelling must share its first letter with the word meant, which keeps the scan
	// to one letter's words; widen it if people report first-letter typos being missed.
	near, err := terms(ctx, c, vocab, prefix(w, 1), scanRows)
	if err != nil {
		return nil, err
	}
	best, limit := []string{}, allowed(w)
	for _, t := range near {
		d := Distance(w, t, limit)
		if d > limit {
			continue
		}
		if d < limit {
			best, limit = nil, d
		}
		best = append(best, t)
	}
	for i, t := range best {
		if i == maxSpelling {
			break
		}
		add(t)
	}
	return out, nil
}

// allowed is how many edits a word of w's length may have: one for short words, two for long.
func allowed(w string) int {
	if len([]rune(w)) >= 8 {
		return 2
	}
	return 1
}

func prefix(s string, n int) string {
	r := []rune(s)
	return string(r[:min(n, len(r))])
}

// terms is up to n index words that begin with p, in order.
func terms(ctx context.Context, c QueryFunc, vocab, p string, n int) ([]string, error) {
	rows, err := c(ctx, `SELECT term FROM `+vocab+` WHERE term >= ? AND term < ? LIMIT ?`, p, p+"\U0010FFFF", n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// fold lowercases w and strips its accents, as the indexes' unicode61 remove_diacritics tokenizer does.
func fold(w string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	s, _, err := transform.String(t, w)
	if err != nil {
		s = w
	}
	return strings.ToLower(strings.TrimFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
}

// suffixes are English endings, the Bible's older ones included, longest first.
var suffixes = []string{"ings", "ing", "eth", "est", "edst", "ed", "es", "ers", "er", "s"}

// Stem is w without a common English ending, so that a word's forms share one stem: love, loves,
// loved, loveth and loving all stem to "lov". Short words are kept whole.
func Stem(w string) string {
	r := []rune(w)
	for _, s := range suffixes {
		n := len([]rune(s))
		// kiss, Jesus and genesis do not end in a plural s.
		if s == "s" && (strings.HasSuffix(w, "ss") || strings.HasSuffix(w, "us") || strings.HasSuffix(w, "is")) {
			continue
		}
		if len(r)-n >= 3 && strings.HasSuffix(w, s) {
			r = r[:len(r)-n]
			break
		}
	}
	if len(r) >= 4 && r[len(r)-1] == 'e' {
		r = r[:len(r)-1]
	}
	// A doubled last letter (sinned, running) stands for one.
	if n := len(r); n >= 4 && r[n-1] == r[n-2] && !strings.ContainsRune("aeiouls", r[n-1]) {
		r = r[:n-1]
	}
	return string(r)
}

// Distance is the number of single-letter edits (insert, delete, change, or swap of two neighbours)
// between a and b, or limit+1 once it is clearly more than limit.
func Distance(a, b string, limit int) int {
	x, y := []rune(a), []rune(b)
	if d := len(x) - len(y); d > limit || -d > limit {
		return limit + 1
	}
	prev2 := make([]int, len(y)+1)
	prev := make([]int, len(y)+1)
	cur := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur[0] = i
		low := cur[0]
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
			low = min(low, cur[j])
		}
		if low > limit {
			return limit + 1
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return min(prev[len(y)], limit+1)
}
