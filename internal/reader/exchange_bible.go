package reader

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/annotations"
	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

// Bible highlights in a file: a glossa:VerseSelector with the quote (ADR 0018). The highlights are kept in English
// numbering; "KJV" names it in the file.

const kjv = "KJV"

// osisRef writes a verse for a VerseSelector. The end of a chapter is the chapter ("Isa.64").
func osisRef(id verse.ID) string {
	b, ok := verse.BookByNumber(id.Book())
	if !ok {
		return strconv.Itoa(int(id))
	}
	if id.Verse() == verse.EndOfChapter {
		return fmt.Sprintf("%s.%d", b.OSIS, id.Chapter())
	}
	return id.OSIS()
}

// parseOSISRef reads what osisRef writes: Isa.64.3, or Isa.64 for a whole chapter (the first verse as a start, the
// last as an end).
func parseOSISRef(s string, end bool) (verse.ID, bool) {
	parts := strings.Split(strings.TrimSpace(s), ".")
	switch len(parts) {
	case 3:
		r, err := verse.Parse(s)
		if err != nil {
			return 0, false
		}
		return r.Start, true
	case 2:
		b, ok := verse.LookupBook(parts[0])
		c, err := strconv.Atoi(parts[1])
		if !ok || err != nil || c < 1 {
			return 0, false
		}
		v := 1
		if end {
			v = verse.EndOfChapter
		}
		id, err := verse.Make(b.Number, c, v)
		return id, err == nil
	}
	return 0, false
}

// versifications a file may name; Glossa's own English numbering is "KJV".
func systemOf(name string) (verse.System, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "kjv", "english", "eng", "nrsv", "nrsvue", "web", "esv", "niv":
		return verse.English, true
	case "hebrew", "mt", "leningrad", "heb":
		return verse.Hebrew, true
	}
	return "", false
}

func (s *service) moduleMeta(ctx context.Context, env *command.Env, id string) (bible.Meta, bool) {
	res, err := s.reg.Run(ctx, env, "bible.modules", []byte(`{}`))
	if err != nil {
		return bible.Meta{}, false
	}
	raw, _ := json.Marshal(res)
	var list []bible.Meta
	if json.Unmarshal(raw, &list) != nil {
		return bible.Meta{}, false
	}
	for _, m := range list {
		if strings.EqualFold(m.ID, id) || strings.EqualFold(m.Abbreviation, id) {
			return m, true
		}
	}
	return bible.Meta{}, false
}

// moduleList is every installed Bible.
func (s *service) moduleList(ctx context.Context, env *command.Env) []bible.Meta {
	res, err := s.reg.Run(ctx, env, "bible.modules", []byte(`{}`))
	if err != nil {
		return nil
	}
	raw, _ := json.Marshal(res)
	var list []bible.Meta
	_ = json.Unmarshal(raw, &list)
	return list
}

// verseTexts reads the verses from..to of a Bible in English numbering, by verse ID; it is empty when the Bible does
// not have them or is not installed.
func (s *service) verseTexts(ctx context.Context, env *command.Env, module string, from, to verse.ID) map[verse.ID]string {
	out := map[verse.ID]string{}
	if from > to {
		return out
	}
	raw, _ := json.Marshal(map[string]any{"modules": []string{module}, "ref": verse.Range{Start: from, End: to}.String(), "versification": "english"})
	res, err := s.reg.Run(ctx, env, "bible.parallel", raw)
	if err != nil {
		return out
	}
	b, _ := json.Marshal(res)
	var pr bible.ParallelResult
	if json.Unmarshal(b, &pr) != nil || len(pr.Columns) == 0 {
		return out
	}
	for _, v := range pr.Columns[0].Verses {
		id := v.BaseID
		if id == 0 {
			id = v.ID
		}
		if v.Text = strings.Join(strings.Fields(v.Text), " "); v.Text != "" {
			out[id] = v.Text
		}
	}
	return out
}

// verseSpan is the text of some verses joined, with where each verse starts in it.
type verseSpan struct {
	text   []rune
	starts map[verse.ID]int
	ends   map[verse.ID]int
}

func joinVerses(texts map[verse.ID]string) verseSpan {
	ids := make([]verse.ID, 0, len(texts))
	for id := range texts {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	v := verseSpan{starts: map[verse.ID]int{}, ends: map[verse.ID]int{}}
	for i, id := range ids {
		if i > 0 {
			v.text = append(v.text, ' ')
		}
		v.starts[id] = len(v.text)
		v.text = append(v.text, []rune(texts[id])...)
		v.ends[id] = len(v.text)
	}
	return v
}

func (v verseSpan) cut(a, b int) string {
	a, b = max(0, a), min(len(v.text), b)
	if a >= b {
		return ""
	}
	return string(v.text[a:b])
}

// quote makes the quote for a stretch of the span, with context either side.
func (v verseSpan) quote(a, b int) annotations.Quote {
	return annotations.Quote{Prefix: v.cut(a-annotations.ContextChars, a), Exact: v.cut(a, b), Suffix: v.cut(b, b+annotations.ContextChars)}
}

func (s *service) exportBible(ctx context.Context, env *command.Env, module string) (annotations.Set, ExportResult, error) {
	meta, ok := s.moduleMeta(ctx, env, module)
	if !ok {
		return annotations.Set{}, ExportResult{}, command.Errorf("not_found", "no Bible module %q", module)
	}
	rows, err := highlightRows(ctx, env.Store, "")
	if err != nil {
		return annotations.Set{}, ExportResult{}, err
	}
	extras, err := loadExtras(ctx, env.Store, "")
	if err != nil {
		return annotations.Set{}, ExportResult{}, err
	}
	marks := make([]annotations.Mark, 0, len(rows))
	for _, r := range rows {
		if !r.hasVerses {
			continue
		}
		m := markBase(r, extras[r.id], nil)
		s.bibleMark(ctx, env, meta, r, &m)
		marks = append(marks, m)
	}
	res := ExportResult{}
	if n := quoteChars(marks); n > 0 && !licenceAllows(meta.Licence, n, meta.VerseCount*100/charsPerPage) {
		res.QuotesLeftOut = true
		for i := range marks {
			marks[i].Quote = annotations.Quote{}
		}
	}
	items := make([]annotations.Annotation, len(marks))
	for i, m := range marks {
		items[i] = annotations.ToAnnotation(m)
	}
	id := meta.Abbreviation
	if id == "" {
		id = meta.ID
	}
	about := annotations.About{Identifier: []string{id}, Title: meta.Name}
	return annotations.NewSet(about, items, "", versionString(), time.Now()), res, nil
}

// bibleMark fills the verses and the words of a Bible highlight, with the text around it from the Bible.
func (s *service) bibleMark(ctx context.Context, env *command.Env, meta bible.Meta, r hlRow, m *annotations.Mark) {
	start, end := verse.ID(r.vs), verse.ID(r.ve)
	m.Source = fmt.Sprintf("%s.%d", mustOSISBook(start), start.Chapter())
	ref := &annotations.VerseRef{Start: osisRef(start), End: osisRef(end), Versification: kjv}
	m.Verse = ref
	from, to := start, end
	if start.Verse() > 1 {
		from = start - 1
	}
	if end.Verse() != verse.EndOfChapter {
		to = end + 1
	}
	span := joinVerses(s.verseTexts(ctx, env, meta.ID, from, to))
	lastVerse := end
	if end.Verse() == verse.EndOfChapter {
		lastVerse = lastOf(span, start)
	}
	if v := r.vloc; v != nil && strings.EqualFold(v.Module, meta.ID) {
		// Exact words: the offsets count in this Bible's text, so they go in the file.
		a, b := v.Range.Start.Offset, v.Range.End.Offset
		ref.StartOffset, ref.EndOffset = &a, &b
		m.Quote = annotations.Quote{Exact: strings.TrimSpace(v.Quote)}
		if sa, ok := span.starts[verse.ID(v.Range.Start.Verse)]; ok {
			if sb, ok := span.starts[verse.ID(v.Range.End.Verse)]; ok {
				q := span.quote(sa+a, sb+b)
				if m.Quote.Exact == "" {
					m.Quote.Exact = q.Exact
				}
				m.Quote.Prefix, m.Quote.Suffix = q.Prefix, q.Suffix
			}
		}
		return
	}
	if v := r.vloc; v != nil { // words made in another Bible: the verses are the place
		m.Quote.Exact = strings.TrimSpace(v.Quote)
		return
	}
	if a, ok := span.starts[start]; ok {
		if b, ok := span.ends[lastVerse]; ok {
			m.Quote = span.quote(a, b)
		}
	}
}

func mustOSISBook(id verse.ID) string {
	b, _ := verse.BookByNumber(id.Book())
	return b.OSIS
}

// lastOf is the last verse of the span in start's chapter.
func lastOf(v verseSpan, start verse.ID) verse.ID {
	last := start
	for id := range v.ends {
		if id.Book() == start.Book() && id.Chapter() == start.Chapter() && id > last {
			last = id
		}
	}
	return last
}
