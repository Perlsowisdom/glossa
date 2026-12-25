package bible

import (
	"context"
	"maps"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

// bible.grammar finds words by their dictionary form and their parsing, in the Bibles whose words carry grammar codes.
// It reads the words of each verse's markup, so it works on the modules already installed.

func registerGrammar(r *command.Registry, c cmds) {
	r.Add(command.Define("bible.grammar", "Find Hebrew, Aramaic or Greek words by dictionary form and grammar (for example every aorist "+
		"passive participle of a word), with how often they occur in each book.", false, c.grammar))
}

type GrammarParams struct {
	Word   string `json:"word,omitempty" desc:"The word to find: its Greek or Hebrew dictionary form (accents and vowel points are ignored), a Strong's number, or, with a lexicon installed, its transliteration. Any word when omitted"`
	POS    string `json:"pos,omitempty" enum:"noun,verb,adjective,article,pronoun,preposition,conjunction,adverb,particle,interjection,suffix" desc:"Part of speech"`
	Tense  string `json:"tense,omitempty" enum:"present,imperfect,future,aorist,perfect,pluperfect" desc:"Greek tense"`
	Voice  string `json:"voice,omitempty" enum:"active,middle,passive,middle or passive" desc:"Greek voice; middle and passive include the deponents of that form"`
	Mood   string `json:"mood,omitempty" enum:"indicative,subjunctive,optative,imperative,infinitive,participle" desc:"Greek mood"`
	Stem   string `json:"stem,omitempty" enum:"qal,niphal,piel,pual,hiphil,hophal,hithpael,nithpael,hothpaal,polel,polal,hithpolel,hishtaphel,tiphil,peal,peil,hithpeel,ithpeel,pael,ithpaal,hithpaal,aphel,haphel,shaphel" desc:"Hebrew or Aramaic verb stem"`
	Form   string `json:"form,omitempty" enum:"perfect,sequential perfect,imperfect,sequential imperfect,conjunctive imperfect,cohortative,jussive,imperative,participle,passive participle,infinitive absolute,infinitive construct" desc:"Hebrew or Aramaic verb form"`
	Person string `json:"person,omitempty" enum:"first,second,third" desc:"Grammatical person"`
	Gender string `json:"gender,omitempty" enum:"masculine,feminine,neuter,common" desc:"Grammatical gender"`
	Number string `json:"number,omitempty" enum:"singular,plural,dual" desc:"Grammatical number"`
	Case   string `json:"case,omitempty" enum:"nominative,genitive,dative,accusative,vocative" desc:"Greek case"`
	State  string `json:"state,omitempty" enum:"absolute,construct,determined" desc:"Hebrew or Aramaic state"`

	Modules       []string `json:"modules,omitempty" desc:"Bibles to search; the installed Hebrew and Greek texts when omitted"`
	Ref           string   `json:"ref,omitempty" desc:"Only verses in this reference, e.g. \"Rom\" or \"John 3-5\""`
	Versification string   `json:"versification,omitempty" desc:"Numbering of ref: english (default) or hebrew"`
	Limit         int      `json:"limit,omitempty" desc:"Most verses listed (default 200); the counts are always of all of them"`
}

// GrammarWord is one word that matched.
type GrammarWord struct {
	Word    string `json:"word"`
	Lemma   string `json:"lemma,omitempty"`
	Strong  string `json:"strong,omitempty"`
	Morph   string `json:"morph,omitempty" desc:"Grammar code, as the source gives it"`
	Parsing string `json:"parsing,omitempty" desc:"The grammar code in words"`
	Gloss   string `json:"gloss,omitempty"`
}

// GrammarHit is a verse with at least one matching word.
type GrammarHit struct {
	Module  string        `json:"module"`
	ID      verse.ID      `json:"id"`
	Ref     string        `json:"ref"`
	Text    string        `json:"text"`
	Snippet string        `json:"snippet,omitempty" desc:"Text with the matching words wrapped in <mark></mark>"`
	Words   []GrammarWord `json:"words"`
}

type BookCount struct {
	Book  string `json:"book" desc:"OSIS ID"`
	Name  string `json:"name"`
	Words int    `json:"words"`
}

type GrammarResult struct {
	Modules []string     `json:"modules" desc:"The Bibles searched"`
	Words   int          `json:"words" desc:"Matching words in all of them"`
	Verses  int          `json:"verses" desc:"Verses with a match"`
	Books   []BookCount  `json:"books" desc:"Matching words by book, in Bible order"`
	Hits    []GrammarHit `json:"hits" desc:"The first verses, in Bible order"`
}

// grammarQuery is what a word must be to match.
type grammarQuery struct {
	want    parsing
	grammar bool
	lemma   string            // folded; "" when the word was given by number
	strongs map[string]bool   // base Strong's numbers that are the word
	testamt int               // -1 both, 0 Old, 1 New: where a match can be
	folded  map[string]string // lemmas already folded: a text repeats them thousands of times
}

func (q grammarQuery) word() bool { return q.lemma != "" || len(q.strongs) > 0 }

// match returns the parsing to show for a word that matches.
func (q grammarQuery) match(w markupWord) (string, bool) {
	if q.word() && !q.sameWord(w) {
		return "", false
	}
	parts := parseMorph(w.attrs["m"])
	if q.grammar {
		ok := false
		for _, p := range parts {
			ok = ok || q.fits(p)
		}
		if !ok {
			return "", false
		}
	}
	said := make([]string, len(parts))
	for i, p := range parts {
		said[i] = p.String()
	}
	return strings.Join(said, " + "), true
}

func (q grammarQuery) sameWord(w markupWord) bool {
	if q.lemma != "" && q.fold(w.attrs["l"]) == q.lemma {
		return true
	}
	// Each of a tagged English word's numbers, and each part of a Hebrew word: a number finds the prefixes too.
	for _, n := range append(strings.Fields(w.attrs["s"]), strings.Split(w.attrs["p"], "/")...) {
		if q.strongs[baseStrong(normStrong(n))] {
			return true
		}
	}
	return false
}

func (q grammarQuery) fold(s string) string {
	f, ok := q.folded[s]
	if !ok {
		f = fold(s)
		q.folded[s] = f
	}
	return f
}

// fits says whether one part of a word has every feature asked for.
func (q grammarQuery) fits(p parsing) bool {
	w := q.want
	// A suffix's person and number are not the word's own: they count only when suffixes are asked for.
	if p.pos == "suffix" && w.pos != "suffix" {
		return false
	}
	for _, f := range [][2]string{{w.pos, p.pos}, {w.stem, p.stem}, {w.tense, p.tense}, {w.voice, p.voice}, {w.mood, p.mood},
		{w.form, p.form}, {w.person, p.person}, {w.gender, p.gender}, {w.number, p.number}, {w.wcase, p.wcase}, {w.state, p.state}} {
		if f[0] != "" && f[0] != f[1] {
			return false
		}
	}
	return true
}

func (c cmds) grammarQuery(ctx context.Context, p GrammarParams) (grammarQuery, error) {
	low := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
	q := grammarQuery{testamt: -1, strongs: map[string]bool{}, folded: map[string]string{}, want: parsing{pos: low(p.POS), stem: low(p.Stem), tense: low(p.Tense),
		voice: low(p.Voice), mood: low(p.Mood), form: low(p.Form), person: low(p.Person), gender: low(p.Gender),
		number: low(p.Number), wcase: low(p.Case), state: low(p.State)}}
	q.grammar = q.want != parsing{}
	// Tense, voice, mood and case are only Greek's; stem, verb form and state only Hebrew's and Aramaic's.
	if w := q.want; w.tense+w.voice+w.mood+w.wcase != "" {
		q.testamt = 1
	} else if w.stem+w.form+w.state != "" {
		q.testamt = 0
	}
	word := strings.TrimSpace(p.Word)
	if word == "" {
		if !q.grammar {
			return q, command.Errorf("bad_params", "bible.grammar: give a word or some grammar to find")
		}
		return q, nil
	}
	if n := normStrong(word); n != "" {
		q.strongs[baseStrong(n)] = true
		q.testamt = testamentOfStrong(n)
		return q, nil
	}
	script := scriptTestament(word)
	if script >= 0 {
		q.lemma, q.testamt = fold(word), script
	}
	// The lexicons give the word's number, for Bibles whose words have no dictionary form, and read a transliteration.
	mods, err := c.modulesOf(nil, KindLexicon)
	if err != nil {
		return q, err
	}
	for _, m := range mods {
		var found []string
		if script >= 0 {
			hs, err := m.Lookup(ctx, "", word, 20)
			if err != nil {
				return q, command.Errorf("failed", "%s: %v", m.ID, err)
			}
			for _, h := range hs {
				found = append(found, h.Strong)
			}
		} else if found, err = m.byTranslit(ctx, word); err != nil {
			return q, command.Errorf("failed", "%s: %v", m.ID, err)
		}
		for _, n := range found {
			if n = normStrong(n); n != "" {
				q.strongs[baseStrong(n)] = true
			}
		}
	}
	if !q.word() {
		return q, command.Errorf("not_found", "%q is not in an installed lexicon: type the word in Greek or Hebrew, or give its Strong's number", word)
	}
	return q, nil
}

// byTranslit lists the Strong's numbers of the entries transliterated as word, ignoring accents and marks.
func (m *Module) byTranslit(ctx context.Context, word string) ([]string, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT strong, translit FROM entries WHERE strong != '' AND translit != ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	want := plainLatin(word)
	var out []string
	for rows.Next() {
		var strong, translit string
		if err := rows.Scan(&strong, &translit); err != nil {
			return nil, err
		}
		if plainLatin(translit) == want {
			out = append(out, strong)
		}
	}
	return out, rows.Err()
}

// plainLatin drops the accents, length marks and syllable dots of a transliteration.
func plainLatin(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) && unicode.Is(unicode.Latin, r) {
			return r
		}
		return -1
	}, fold(s))
}

func testamentOfStrong(n string) int {
	if strings.HasPrefix(n, "G") {
		return 1
	}
	return 0
}

// scriptTestament says which testament a word's letters belong to, or -1 for other letters.
func scriptTestament(s string) int {
	for _, r := range s {
		if unicode.Is(unicode.Hebrew, r) {
			return 0
		}
		if unicode.Is(unicode.Greek, r) {
			return 1
		}
	}
	return -1
}

// grammarModules are the Bibles searched when none are named: one Hebrew and one Greek text, the STEPBible one
// first (as bible.reverse chooses), and failing any, the Bibles with Strong's numbers (some carry grammar codes).
func (c cmds) grammarModules(testament int) ([]string, error) {
	all, err := c.l.List()
	if err != nil {
		return nil, err
	}
	var best [2]string
	var rank [2]int
	var tagged []string
	for _, m := range all {
		if t, ok := OriginalTestament(m); ok {
			r := 1
			if strings.HasSuffix(m.Source, "#TAHOT") || strings.HasSuffix(m.Source, "#TAGNT") {
				r = 2
				if m.Version == StepVersion {
					r = 3
				}
			}
			if r > rank[t] {
				best[t], rank[t] = m.ID, r
			}
			continue
		}
		if m.Kind != KindBible {
			continue
		}
		if mod, err := c.l.Get(m.ID); err == nil && mod.Tagged {
			tagged = append(tagged, m.ID)
		}
	}
	var out []string
	for t, id := range best {
		if id != "" && (testament < 0 || testament == t) {
			out = append(out, id)
		}
	}
	if best[0] == "" && best[1] == "" {
		out = tagged
	}
	if len(out) == 0 {
		return nil, command.Errorf("not_found", "searching by grammar needs a Hebrew or Greek text: get one under Bibles")
	}
	return out, nil
}

func (c cmds) grammar(ctx context.Context, _ *command.Env, p GrammarParams) (GrammarResult, error) {
	out := GrammarResult{Modules: []string{}, Books: []BookCount{}, Hits: []GrammarHit{}}
	q, err := c.grammarQuery(ctx, p)
	if err != nil {
		return out, err
	}
	if p.Limit <= 0 {
		p.Limit = 200
	}
	r := verse.Range{Start: 0, End: 999_999_999}
	if p.Ref != "" {
		if r, err = parseRef(p.Ref); err != nil {
			return out, err
		}
	}
	ids := p.Modules
	if len(ids) == 0 {
		if ids, err = c.grammarModules(q.testamt); err != nil {
			return out, err
		}
	}
	books := map[int]int{}
	for _, id := range ids {
		m, err := c.module(id)
		if err != nil {
			return out, err
		}
		scope := r
		if p.Ref != "" {
			scope = m.ToModuleRange(ctx, r, system(p.Versification))
		}
		if err := m.grammarSearch(ctx, q, scope, p.Limit, &out, books); err != nil {
			return out, command.Errorf("failed", "%s: %v", id, err)
		}
		out.Modules = append(out.Modules, id)
	}
	sort.SliceStable(out.Hits, func(i, j int) bool { return out.Hits[i].ID < out.Hits[j].ID })
	if len(out.Hits) > p.Limit {
		out.Hits = out.Hits[:p.Limit]
	}
	for _, n := range slices.Sorted(maps.Keys(books)) {
		if b, ok := verse.BookByNumber(n); ok {
			out.Books = append(out.Books, BookCount{Book: b.OSIS, Name: b.Name, Words: books[n]})
		}
	}
	return out, nil
}

// grammarSearch adds one module's matches to out. It keeps up to limit verses of this module; every match is counted.
func (m *Module) grammarSearch(ctx context.Context, q grammarQuery, r verse.Range, limit int, out *GrammarResult, books map[int]int) error {
	rows, err := m.db.QueryContext(ctx, `SELECT id, text, markup FROM verses WHERE id <= ? AND end_id >= ? ORDER BY id`,
		int64(r.End), int64(r.Start))
	if err != nil {
		return err
	}
	defer rows.Close()
	kept := 0
	for rows.Next() {
		var id verse.ID
		var text, markup string
		if err := rows.Scan(&id, &text, &markup); err != nil {
			return err
		}
		words := wordsOf(markup)
		var found []GrammarWord
		marked := make([]bool, len(words))
		for i, w := range words {
			said, ok := q.match(w)
			if !ok {
				continue
			}
			marked[i] = true
			found = append(found, GrammarWord{Word: w.text, Lemma: w.attrs["l"], Strong: w.attrs["s"], Morph: w.attrs["m"],
				Parsing: said, Gloss: w.attrs["g"]})
		}
		if len(found) == 0 {
			continue
		}
		out.Words += len(found)
		out.Verses++
		books[id.Book()] += len(found)
		if kept < limit {
			kept++
			out.Hits = append(out.Hits, GrammarHit{Module: m.ID, ID: id, Ref: id.String(), Text: text,
				Snippet: markWords(text, words, marked), Words: found})
		}
	}
	return rows.Err()
}

// markWords wraps the marked words of a verse in <mark></mark>, finding each word in the text in order. A word the
// text does not have (one only the SBL edition has is in the markup alone) is passed over.
func markWords(text string, words []markupWord, marked []bool) string {
	var b strings.Builder
	done, from := 0, 0
	for i, w := range words {
		at := strings.Index(text[from:], w.text)
		if at < 0 || w.text == "" {
			continue
		}
		start := from + at
		from = start + len(w.text)
		if marked[i] {
			b.WriteString(text[done:start])
			b.WriteString("<mark>" + w.text + "</mark>")
			done = from
		}
	}
	b.WriteString(text[done:])
	return b.String()
}
