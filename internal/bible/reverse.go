package bible

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

// Reverse interlinear (docs/adr/0022, addendum for T108): for each Strong's-tagged word of an English Bible, the original
// word or words behind it. The match is by Strong's number against the installed STEPBible TAHOT or TAGNT verse at the
// same reference: the nth use of a number in the English verse goes with the nth use in the original. A Bible whose words
// carry the original word they translate (the Berean Standard Bible, T115a) is not guessed at: its alignment is used. Where no original
// text is installed, or nothing in it matches, an installed Strong's dictionary gives the lemma, transliteration and gloss,
// and failing that only the number is returned.

func registerReverse(r *command.Registry, c cmds) {
	r.Add(command.Define("bible.reverse", "For a Strong's-tagged Bible and a passage, give each tagged word's original-language "+
		"words (surface form, transliteration, lemma, grammar, gloss and word order), from the installed STEPBible Hebrew or Greek text, "+
		"or from a Strong's dictionary where that has nothing.", false, c.reverse))
	r.Add(command.Define("bible.strongcounts", "For a Bible with Strong's numbers (an English one, or the STEPBible Hebrew or Greek text) and one book, "+
		"how many times each Strong's number is used in the book. The interlinear's Reader's Edition uses it to hide helps for frequent words.", false, c.strongCounts))
}

type ReverseParams struct {
	Module string `json:"module" required:"true" desc:"A Bible with Strong's numbers (tagged in bible.modules)"`
	Ref    string `json:"ref" required:"true" desc:"A reference, e.g. \"Gen 1\" or \"John 1:1-3\", in the numbering given by versification"`

	Versification string `json:"versification,omitempty" desc:"Numbering of ref: english (default) or hebrew"`

	OriginalOld string `json:"original_old,omitempty" desc:"The installed Hebrew text (a module ID: STEPBible TAHOT or MACULA Hebrew) to take the Old Testament's original words from; empty for the default (TAHOT)"`
	OriginalNew string `json:"original_new,omitempty" desc:"The installed Greek text (a module ID: STEPBible TAGNT or a MACULA Greek text) to take the New Testament's original words from; empty for the default (TAGNT)"`
}

// preferred is the original text chosen for a testament (0 Old, 1 New).
func (p ReverseParams) preferred(testament int) string {
	if testament == 0 {
		return p.OriginalOld
	}
	return p.OriginalNew
}

// Original is one original-language word behind an English word.
type Original struct {
	Strong   string `json:"strong" desc:"The Strong's number the English word is tagged with that this word answers"`
	Text     string `json:"text,omitempty" desc:"The original word as written; empty when only a dictionary entry or the number is known"`
	Translit string `json:"translit,omitempty"`
	Lemma    string `json:"lemma,omitempty"`
	Morph    string `json:"morph,omitempty" desc:"Grammar code, as the source gives it"`
	Gloss    string `json:"gloss,omitempty" desc:"The original word's English gloss"`
	Order    int    `json:"order,omitempty" desc:"1-based position of the word in the original verse; 0 when there is no original text"`
}

// ReverseWord is one tagged English word of a verse.
type ReverseWord struct {
	Index     int        `json:"index" desc:"Which <w> element of the verse's markup this is, counting from 0 (every <w>, tagged or not)"`
	Originals []Original `json:"originals"`
}

type ReverseVerse struct {
	ID       verse.ID      `json:"id"`
	Original string        `json:"original,omitempty" desc:"The module the original words come from; empty when none has this verse"`
	Words    []ReverseWord `json:"words"`
}

type ReverseResult struct {
	Module string         `json:"module"`
	Ref    string         `json:"ref"`
	Verses []ReverseVerse `json:"verses"`
}

var (
	wordOpen = regexp.MustCompile(`(?s)<w(?: ([^>]*))?>(.*?)</w>`)
	attrRe   = regexp.MustCompile(`([a-z]+)="([^"]*)"`)
)

// markupWord is a <w> element read from a verse's markup.
type markupWord struct {
	attrs map[string]string
	text  string
}

var noteTags = []string{"<f", "<x", "<h"}

// notes are the parts of a verse's markup that hold no words of the text: footnotes, cross-references and headings.
var notes = []*regexp.Regexp{regexp.MustCompile(`(?s)<f(?: [^>]*)?>.*?</f>`), regexp.MustCompile(`(?s)<x(?: [^>]*)?>.*?</x>`), regexp.MustCompile(`(?s)<h(?: [^>]*)?>.*?</h>`)}

// wordsOf lists the <w> words of a verse's markup, in order, leaving out those in notes and headings (the display counts the same way).
func wordsOf(markup string) []markupWord {
	var out []markupWord
	for i, re := range notes {
		// Most verses have no note or heading: looking for one first saves running the expression over every verse.
		if strings.Contains(markup, noteTags[i]) {
			markup = re.ReplaceAllString(markup, "")
		}
	}
	for _, m := range wordOpen.FindAllStringSubmatch(markup, -1) {
		w := markupWord{attrs: map[string]string{}, text: strings.TrimSpace(unescape(stripTags(m[2])))}
		for _, a := range attrRe.FindAllStringSubmatch(m[1], -1) {
			w.attrs[a[1]] = unescape(a[2])
		}
		out = append(out, w)
	}
	return out
}

// originalKeys are the base numbers an original word answers to: its own and, for a Hebrew word with prefixes, each part's.
func originalKeys(w markupWord) []string {
	var keys []string
	seen := map[string]bool{}
	add := func(s string) {
		s = baseStrong(normStrong(s))
		if s != "" && !seen[s] {
			seen[s] = true
			keys = append(keys, s)
		}
	}
	add(w.attrs["s"])
	for _, p := range strings.Split(w.attrs["p"], "/") {
		add(p)
	}
	return keys
}

// matchOriginals pairs each English word's numbers with original words. english and original are the verses' words in
// order; the result is for each English word (by position) its originals, in the order of the original verse.
func matchOriginals(english, original []markupWord) [][]Original {
	queues := map[string][]int{} // base number -> original word indexes, in order
	for i, w := range original {
		for _, k := range originalKeys(w) {
			queues[k] = append(queues[k], i)
		}
	}
	used := map[string]int{}
	out := make([][]Original, len(english))
	for i, e := range english {
		var picked []int
		firstKey := map[int]string{}
		for _, n := range strings.Fields(e.attrs["s"]) {
			k := baseStrong(normStrong(n))
			if k == "" {
				continue
			}
			nth := used[k]
			used[k]++
			q := queues[k]
			if nth >= len(q) {
				continue
			}
			idx := q[nth]
			if _, dup := firstKey[idx]; !dup {
				firstKey[idx] = k
				picked = append(picked, idx)
			}
		}
		sortInts(picked)
		for _, idx := range picked {
			o := original[idx]
			out[i] = append(out[i], Original{Strong: firstKey[idx], Text: o.text, Translit: o.attrs["t"], Lemma: o.attrs["l"],
				Morph: o.attrs["m"], Gloss: o.attrs["g"], Order: idx + 1})
		}
	}
	return out
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j-1] > a[j]; j-- {
			a[j-1], a[j] = a[j], a[j-1]
		}
	}
}

// OriginalSuffixes are the endings of a module's Source (the dataset's item name after the "#") that mark an installed
// original-language text with the interlinear's word attributes, and the testament each is for.
var originalSuffixes = map[string]int{ // 0 Old Testament, 1 New Testament
	"#TAHOT": 0, "#MACULA-WLC": 0, "#TAGNT": 1, "#MACULA-SBLGNT": 1, "#MACULA-N1904": 1,
}

// OriginalTestament says whether a module is one of the installed original texts (STEPBible TAHOT or TAGNT, MACULA Hebrew
// or Greek) and for which testament: 0 the Old, 1 the New.
func OriginalTestament(m Meta) (int, bool) {
	if m.Kind != KindBible {
		return 0, false
	}
	for suf, t := range originalSuffixes {
		if strings.HasSuffix(m.Source, suf) {
			return t, true
		}
	}
	return 0, false
}

// originalModule picks the installed original text that holds a book: the Hebrew for the Old Testament, the Greek for the
// New. prefer is the module the person chose for that testament; it is used when it is installed and holds the book,
// and otherwise the STEPBible text is (as before), and failing that any other original text.
func (c cmds) originalModule(book int, prefer string) *Module {
	all, err := c.l.List()
	if err != nil {
		return nil
	}
	want := 1
	if book <= 39 {
		want = 0
	}
	osis := ""
	if b, ok := verse.BookByNumber(book); ok {
		osis = b.OSIS
	}
	var best *Module
	rank := func(m *Module) int { // higher is better
		switch {
		case prefer != "" && m.ID == prefer:
			return 4
		case strings.HasSuffix(m.Source, "#TAHOT") || strings.HasSuffix(m.Source, "#TAGNT"):
			if m.Version == StepVersion {
				return 3
			}
			return 2
		}
		return 1
	}
	for _, m := range all {
		if t, ok := OriginalTestament(m); !ok || t != want {
			continue
		}
		if osis != "" && len(m.Books) > 0 && !slices.Contains(m.Books, osis) {
			continue
		}
		mod, err := c.l.Get(m.ID)
		if err != nil {
			continue
		}
		if best == nil || rank(mod) > rank(best) {
			best = mod
		}
	}
	return best
}

func (c cmds) reverse(ctx context.Context, _ *command.Env, p ReverseParams) (ReverseResult, error) {
	m, err := c.module(p.Module)
	if err != nil {
		return ReverseResult{}, err
	}
	if !m.Tagged {
		return ReverseResult{}, command.Errorf("bad_params", "%s has no Strong's numbers, so it has no reverse interlinear", m.ID)
	}
	r, err := parseRef(p.Ref)
	if err != nil {
		return ReverseResult{}, err
	}
	vs, err := m.Read(ctx, m.ToModuleRange(ctx, r, system(p.Versification)))
	if err != nil {
		return ReverseResult{}, err
	}
	out := ReverseResult{Module: m.ID, Ref: r.String(), Verses: []ReverseVerse{}}
	// The original verses, one query for each text the passage needs, found by the verse's English-numbered ID.
	type src struct {
		mod   *Module
		verse map[verse.ID][]markupWord
	}
	srcs := map[int]*src{} // by testament: 0 Old, 1 New
	// A verse whose words carry an alignment (the BSB's, docs/modules.md) needs no original text to be matched against.
	aligned := map[verse.ID]bool{}
	for _, v := range vs {
		for _, w := range wordsOf(v.Markup) {
			if w.attrs[BSBAttrOrder] != "" {
				aligned[v.ID] = true
				break
			}
		}
	}
	for _, v := range vs {
		if aligned[v.ID] {
			continue
		}
		eng := m.FromModule(ctx, v.ID, verse.English)
		t := 0
		if eng.Book() >= 40 {
			t = 1
		}
		if srcs[t] == nil {
			srcs[t] = &src{mod: c.originalModule(eng.Book(), p.preferred(t))}
			srcs[t].verse = map[verse.ID][]markupWord{}
			if sm := srcs[t].mod; sm != nil {
				lo, hi := verse.ID(-1), verse.ID(0)
				for _, w := range vs {
					if aligned[w.ID] {
						continue
					}
					if e := m.FromModule(ctx, w.ID, verse.English); e.Book() < 40 == (t == 0) {
						id := sm.ToModule(ctx, e, verse.English)
						if lo < 0 || id < lo {
							lo = id
						}
						if id > hi {
							hi = id
						}
					}
				}
				ov, err := sm.Read(ctx, verse.Range{Start: lo, End: hi})
				if err != nil {
					return out, err
				}
				for _, o := range ov {
					srcs[t].verse[o.ID] = wordsOf(o.Markup)
				}
			}
		}
	}
	dict := &dictCache{c: c, ctx: ctx, seen: map[string]*Original{}}
	for _, v := range vs {
		eng := m.FromModule(ctx, v.ID, verse.English)
		t := 0
		if eng.Book() >= 40 {
			t = 1
		}
		rv := ReverseVerse{ID: v.ID, Words: []ReverseWord{}}
		english := wordsOf(v.Markup)
		var matched [][]Original
		if aligned[v.ID] {
			rv.Original = m.ID
		} else if s := srcs[t]; s != nil && s.mod != nil {
			if ow, ok := s.verse[s.mod.ToModule(ctx, eng, verse.English)]; ok && len(ow) > 0 {
				rv.Original = s.mod.ID
				matched = matchOriginals(english, ow)
			}
		}
		for i, e := range english {
			if o, ok := alignedOriginal(e, dict); ok {
				rv.Words = append(rv.Words, ReverseWord{Index: i, Originals: []Original{o}})
				continue
			}
			nums := strongsIn(e.attrs["s"])
			if len(nums) == 0 {
				continue // a supplied word, or "and" folded into a Hebrew prefix: nothing to show
			}
			os := []Original{}
			if matched != nil {
				os = matched[i]
			}
			if len(os) == 0 {
				for _, n := range nums {
					os = append(os, dict.get(n))
				}
			}
			rv.Words = append(rv.Words, ReverseWord{Index: i, Originals: os})
		}
		out.Verses = append(out.Verses, rv)
	}
	return out, nil
}

// alignedOriginal reads the original word an English word is aligned with (attributes o, ow, ot, om and s), for a module
// like the Berean Standard Bible whose words carry one. The lemma and gloss come from an installed Strong's dictionary.
func alignedOriginal(e markupWord, dict *dictCache) (Original, bool) {
	n, err := strconv.Atoi(e.attrs[BSBAttrOrder])
	if err != nil || n < 1 {
		return Original{}, false
	}
	o := Original{Strong: normStrong(e.attrs["s"]), Text: e.attrs[BSBAttrWord], Translit: e.attrs[BSBAttrTranslit],
		Morph: e.attrs[BSBAttrMorph], Order: n}
	if o.Strong != "" {
		d := dict.get(o.Strong)
		o.Lemma, o.Gloss = d.Lemma, d.Gloss
		if o.Translit == "" {
			o.Translit = d.Translit
		}
	}
	return o, true
}

// strongsIn lists the valid numbers in a word's s attribute.
func strongsIn(s string) []string {
	var out []string
	for _, n := range strings.Fields(s) {
		if k := normStrong(n); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// dictCache looks numbers up in the installed Strong's dictionaries and lexicons, once for each number.
type dictCache struct {
	c    cmds
	ctx  context.Context
	mods []*Module
	done bool
	seen map[string]*Original
}

func (d *dictCache) get(n string) Original {
	if o, ok := d.seen[n]; ok {
		return *o
	}
	o := &Original{Strong: n}
	d.seen[n] = o
	if !d.done {
		d.done = true
		d.mods, _ = d.c.modulesOf(nil, KindDictionary, KindLexicon)
	}
	base := baseStrong(n)
	for _, m := range d.mods {
		var lemma, translit, gloss string
		err := m.db.QueryRowContext(d.ctx, `SELECT lemma, translit, gloss FROM entries
			WHERE strong = ? OR strong >= ? AND strong < ? ORDER BY strong LIMIT 1`, base, base+"A", base+"[").Scan(&lemma, &translit, &gloss)
		if err == nil && (lemma != "" || translit != "" || gloss != "") {
			o.Lemma, o.Translit, o.Gloss = lemma, translit, gloss
			break
		}
	}
	return *o
}

type StrongCountsParams struct {
	Module string `json:"module" required:"true" desc:"A Bible with Strong's numbers, or the STEPBible Hebrew or Greek text"`
	Book   string `json:"book" required:"true" desc:"A book, e.g. \"Gen\" or \"John\""`

	Versification string `json:"versification,omitempty" desc:"Numbering of book: english (default) or hebrew"`
}

type StrongCountsResult struct {
	Module string         `json:"module"`
	Book   string         `json:"book"`
	Counts map[string]int `json:"counts" desc:"Strong's number (without a letter suffix) to the number of words of the book tagged with it"`
}

// strongCounts counts the uses of each Strong's number in one book: every word counts once for each different number it
// carries (a Hebrew word counts for its own number and for each of its prefix and suffix parts).
func (c cmds) strongCounts(ctx context.Context, _ *command.Env, p StrongCountsParams) (StrongCountsResult, error) {
	m, err := c.module(p.Module)
	if err != nil {
		return StrongCountsResult{}, err
	}
	r, err := parseRef(p.Book)
	if err != nil {
		return StrongCountsResult{}, err
	}
	vs, err := m.Read(ctx, m.ToModuleRange(ctx, r, system(p.Versification)))
	if err != nil {
		return StrongCountsResult{}, err
	}
	out := StrongCountsResult{Module: m.ID, Book: r.String(), Counts: map[string]int{}}
	for _, v := range vs {
		for _, w := range wordsOf(v.Markup) {
			seen := map[string]bool{}
			for _, n := range strongsIn(w.attrs["s"]) {
				seen[baseStrong(n)] = true
			}
			for _, n := range strings.Split(w.attrs["p"], "/") {
				if k := baseStrong(normStrong(n)); k != "" {
					seen[k] = true
				}
			}
			for k := range seen {
				out.Counts[k]++
			}
		}
	}
	return out, nil
}
