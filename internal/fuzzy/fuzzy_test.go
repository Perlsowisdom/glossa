package fuzzy

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestStemJoinsForms(t *testing.T) {
	for _, group := range [][]string{
		{"love", "loves", "loved", "loveth", "loving"},
		{"believe", "believed", "believeth", "believing"},
		{"sin", "sins", "sinned", "sinneth"},
		{"kiss", "kissed", "kisses"},
	} {
		for _, w := range group[1:] {
			if Stem(w) != Stem(group[0]) {
				t.Errorf("Stem(%q) = %q, want %q like %q", w, Stem(w), Stem(group[0]), group[0])
			}
		}
	}
	if Stem("jesus") != "jesus" {
		t.Errorf("Stem(jesus) = %q", Stem("jesus"))
	}
}

func TestDistance(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"beleive", "believe", 1}, // swapped neighbours
		{"nebuchadnezer", "nebuchadnezzar", 2},
		{"grace", "grace", 0},
		{"grace", "graces", 1},
		{"abc", "xyzuvw", 3},
	} {
		if got := Distance(c.a, c.b, 2); got != c.want {
			t.Errorf("Distance(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestMatch(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range []string{
		`CREATE VIRTUAL TABLE t USING fts5(text, tokenize='unicode61 remove_diacritics 2')`,
		`CREATE VIRTUAL TABLE v USING fts5vocab(t, row)`,
		`INSERT INTO t(text) VALUES ('God so loved the world'), ('Lord, I believe; help thou mine unbelief'),
			('Nebuchadnezzar the king made an image of gold'), ('the lovely things'), ('Moïse')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	count := func(match string) int {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM t WHERE t MATCH ?`, match).Scan(&n); err != nil {
			t.Fatalf("%s: %v", match, err)
		}
		return n
	}
	for _, c := range []struct {
		q, mode string
		want    int
	}{
		{"love world", "all", 1},    // a form: loved; lovely is not one
		{"beleive", "all", 1},       // a misspelling
		{"Nebuchadnezer", "all", 1}, // two letters wrong in a long name
		{"nebuch", "all", 1},        // still being typed
		{"love xyzzy", "any", 1},    // any word
		{"love xyzzy", "all", 0},    // every word
		{"moise", "all", 1},         // accents folded
		{"love the", "phrase", 0},   // a phrase stays exact
		{"so loved the", "phrase", 1},
	} {
		m, err := Match(ctx, db.QueryContext, "v", c.q, c.mode)
		if err != nil {
			t.Fatal(err)
		}
		if got := count(m); got != c.want {
			t.Errorf("%q (%s) as %s: %d hits, want %d", c.q, c.mode, m, got, c.want)
		}
	}
}
