package repos

import (
	"strings"
	"unicode"

	"golang.org/x/text/language"
)

// defaultOrder is the order the user has not changed: the Free Use Bible API, CrossWire,
// STEPBible, then eBible.org. Every other source follows, in the order it was added.
var defaultOrder = []string{"helloao", "crosswire", "stepbible", "ebible"}

// ItemRef names an item in a catalogue.
type ItemRef struct {
	Source     string `json:"source"`
	SourceName string `json:"source_name,omitempty"`
	ID         string `json:"id"`
}

// normaliseOrder returns a complete source order: the IDs of order that name a source, once each,
// then the sources it misses (the default order first, then the rest as listed).
func normaliseOrder(order []string, srcs []Source) []string {
	known := map[string]bool{}
	for _, s := range srcs {
		known[s.ID] = true
	}
	out := make([]string, 0, len(srcs))
	seen := map[string]bool{}
	add := func(id string) {
		if known[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range order {
		add(id)
	}
	for _, id := range defaultOrder {
		add(id)
	}
	for _, s := range srcs {
		add(s.ID)
	}
	return out
}

// sortSources returns srcs in the given order.
func sortSources(srcs []Source, order []string) []Source {
	by := map[string]Source{}
	for _, s := range srcs {
		by[s.ID] = s
	}
	out := make([]Source, 0, len(srcs))
	for _, id := range normaliseOrder(order, srcs) {
		out = append(out, by[id])
	}
	return out
}

// dupKey is what two catalogue items must share to count as the same translation: the kind, the
// base language and the normalised abbreviation (the normalised name when there is none). It is
// empty when the item has neither.
func dupKey(it Item) string {
	lang := dupLang(it.Language)
	abbr := normAbbr(it.Abbreviation, lang)
	if abbr == "" {
		abbr = "name:" + normAbbr(it.Name, "")
	}
	if abbr == "name:" {
		return ""
	}
	return it.Kind + "|" + lang + "|" + abbr
}

// dupLang reduces a language tag to its base language in the two-letter form where there is one
// ("en", "eng" and "en-US" all become "en").
func dupLang(tag string) string {
	if t, err := language.Parse(tag); err == nil {
		if b, _ := t.Base(); b.String() != "und" {
			return b.String()
		}
	}
	return baseLang(tag)
}

// normAbbr case-folds s, removes everything but letters and digits, and strips a leading ISO 639-3
// language code of the item's language ("engKJV" and "eng-kjv" become "kjv"). It strips only the
// three-letter code, and only when something longer than one letter is left, so a short
// abbreviation that merely begins with the two-letter code ("ESV" in Spanish) is untouched.
func normAbbr(s, lang string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if lang != "" {
		if tag, err := language.Parse(lang); err == nil {
			if base, _ := tag.Base(); base.String() != "und" {
				if three := strings.ToLower(base.ISO3()); three != "" && len(out) >= len(three)+2 && strings.HasPrefix(out, three) {
					out = out[len(three):]
				}
			}
		}
	}
	return out
}

// markDuplicates finds the items that a more preferred source also offers. order lists the source
// IDs, most preferred first. It returns, for each such item's index in items, the item that
// replaces it. Items of one source are never duplicates of each other, items with different
// abbreviations are never merged, and an installed item is never hidden.
func markDuplicates(items []Item, order []string) map[int]ItemRef {
	rank := map[string]int{}
	for i, id := range order {
		rank[id] = i
	}
	rankOf := func(id string) int {
		if r, ok := rank[id]; ok {
			return r
		}
		return len(order)
	}
	best := map[string]int{} // key -> index of the item from the most preferred source
	keys := make([]string, len(items))
	for i, it := range items {
		k := dupKey(it)
		keys[i] = k
		if k == "" {
			continue
		}
		if j, ok := best[k]; !ok || rankOf(it.Source) < rankOf(items[j].Source) {
			best[k] = i
		}
	}
	out := map[int]ItemRef{}
	for i, it := range items {
		if keys[i] == "" || it.Installed {
			continue
		}
		j := best[keys[i]]
		if items[j].Source == it.Source {
			continue
		}
		out[i] = ItemRef{Source: items[j].Source, SourceName: items[j].SourceName, ID: items[j].ID}
	}
	return out
}
