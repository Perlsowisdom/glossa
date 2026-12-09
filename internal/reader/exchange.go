package reader

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/annotations"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/licence"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// Highlights go out and come in as Readium Annotations (ADR 0018, internal/annotations). This file is the export and
// what both directions share; import.go places what a file holds.

type ExportParams struct {
	ItemID string `json:"item_id,omitempty" desc:"The library book whose highlights to export"`
	FileID string `json:"file_id,omitempty" desc:"Which of the book's files; the first readable one when omitted"`
	Module string `json:"module,omitempty" desc:"Or a Bible (bible.modules): its highlights on verses"`
	Path   string `json:"path,omitempty" desc:"Where to write the .annotation file; without it the file's text comes back in data"`
}

type ExportResult struct {
	Count         int    `json:"count" desc:"Highlights in the file"`
	Title         string `json:"title" desc:"The book or Bible the file is for"`
	Path          string `json:"path,omitempty" desc:"The file written"`
	FileName      string `json:"file_name" desc:"A name for the file, ending .annotation"`
	Data          string `json:"data,omitempty" desc:"The file's text, when no path was given"`
	QuotesLeftOut bool   `json:"quotes_left_out,omitempty" desc:"The book's or Bible's licence does not allow this much of its text in a file, so the file holds places only"`
}

func (s *service) exportCmd(ctx context.Context, env *command.Env, p ExportParams) (ExportResult, error) {
	if env.Store == nil {
		return ExportResult{}, command.Errorf("unavailable", "no library is open")
	}
	if (p.ItemID == "") == (p.Module == "") {
		return ExportResult{}, command.Errorf("bad_params", "highlight.export: give item_id (a book) or module (a Bible)")
	}
	var set annotations.Set
	var res ExportResult
	var err error
	if p.ItemID != "" {
		set, res, err = s.exportBook(ctx, env, p)
	} else {
		set, res, err = s.exportBible(ctx, env, p.Module)
	}
	if err != nil {
		return ExportResult{}, err
	}
	raw, err := json.MarshalIndent(set, "", "  ")
	if err != nil {
		return ExportResult{}, err
	}
	res.Count, res.Title = len(set.Items), set.About.Title
	res.FileName = fileNameFor(set.About.Title)
	if p.Path == "" {
		res.Data = string(raw)
		return res, nil
	}
	path := p.Path
	if !strings.EqualFold(filepath.Ext(path), annotations.Extension) {
		path += annotations.Extension
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return ExportResult{}, command.Errorf("failed", "the file could not be written: %v", err)
	}
	res.Path = path
	return res, nil
}

// fileNameFor is a safe file name for a set: its title, then ".annotation".
func fileNameFor(title string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(title) {
		switch {
		case r < 32, strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	name := strings.Join(strings.Fields(b.String()), " ")
	if len(name) > 80 {
		name = strings.TrimSpace(name[:80])
	}
	if name == "" {
		name = "highlights"
	}
	return name + annotations.Extension
}

// hlRow is a live highlight as read for exchange.
type hlRow struct {
	id, style string
	created   int64
	itemID    string
	loc       *Anchor       // a book highlight's place
	vloc      *verseLocator // a Bible highlight on exact words
	vs, ve    int64         // the verses
	hasVerses bool
}

func (r hlRow) colourLook() (string, string) { return annotations.SplitStyle(r.style) }

// highlightRows reads the live highlights (not ink) of one book, or of the Bible verses when itemID is "".
func highlightRows(ctx context.Context, st *store.Store, itemID string) ([]hlRow, error) {
	q := `SELECT h.id, h.style, h.created_at, COALESCE(a.item_id, ''), a.locator_json, a.verse_start, a.verse_end
		FROM highlights h JOIN anchors a ON a.id = h.anchor_id WHERE h.deleted_at IS NULL AND h.style <> ?`
	args := []any{inkStyle}
	if itemID != "" {
		q += ` AND a.item_id = ? ORDER BY json_extract(a.locator_json, '$.section'), json_extract(a.locator_json, '$.page'),
			json_extract(a.locator_json, '$.para'), json_extract(a.locator_json, '$.offset'), h.created_at, h.id`
		args = append(args, itemID)
	} else {
		q += ` AND a.item_id IS NULL AND a.verse_start IS NOT NULL ORDER BY a.verse_start, json_extract(a.locator_json, '$.range.start.offset'), h.created_at, h.id`
	}
	rows, err := st.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []hlRow
	for rows.Next() {
		var r hlRow
		var loc sql.NullString
		var vs, ve sql.NullInt64
		if err := rows.Scan(&r.id, &r.style, &r.created, &r.itemID, &loc, &vs, &ve); err != nil {
			return nil, err
		}
		r.vs, r.ve, r.hasVerses = vs.Int64, ve.Int64, vs.Valid && ve.Valid
		if loc.Valid && loc.String != "" {
			if itemID != "" {
				var a Anchor
				if json.Unmarshal([]byte(loc.String), &a) == nil {
					r.loc = &a
				}
			} else {
				var v verseLocator
				if json.Unmarshal([]byte(loc.String), &v) == nil && !v.Range.empty() {
					r.vloc = &v
				}
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// extra is what highlight_extras keeps for a highlight.
type extra struct {
	annotationID string
	note         string
	tags         []string
	original     json.RawMessage
}

// loadExtras reads the extras of every highlight in one book (itemID) or on Bible verses (itemID "").
func loadExtras(ctx context.Context, st *store.Store, itemID string) (map[string]extra, error) {
	q := `SELECT x.highlight_id, x.annotation_id, x.note_md, x.tags_json, x.extra_json FROM highlight_extras x
		JOIN highlights h ON h.id = x.highlight_id JOIN anchors a ON a.id = h.anchor_id WHERE h.deleted_at IS NULL AND `
	var args []any
	if itemID != "" {
		q += `a.item_id = ?`
		args = append(args, itemID)
	} else {
		q += `a.item_id IS NULL`
	}
	rows, err := st.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]extra{}
	for rows.Next() {
		var id, tags, orig string
		var x extra
		if err := rows.Scan(&id, &x.annotationID, &x.note, &tags, &orig); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tags), &x.tags)
		if orig != "" && orig != "{}" {
			x.original = json.RawMessage(orig)
		}
		out[id] = x
	}
	return out, rows.Err()
}

// placeNote is the text of the Glossa notes at one place in a book, and their tags: a note belongs to a highlight when
// it sits at the same place.
type placeNote struct {
	md   []string
	tags []string
}

func noteKey(section, para, off int) string { return fmt.Sprintf("%d/%d/%d", section, para, off) }

func loadPlaceNotes(ctx context.Context, st *store.Store, itemID string) (map[string]*placeNote, error) {
	rows, err := st.Query(ctx, `SELECT n.id, n.body_md, a.locator_json FROM notes n JOIN anchors a ON a.id = n.anchor_id
		WHERE n.deleted_at IS NULL AND a.item_id = ? AND a.locator_json IS NOT NULL ORDER BY n.created_at, n.id`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*placeNote{}
	var ids []string
	keys := map[string]string{}
	for rows.Next() {
		var id, body, loc string
		if err := rows.Scan(&id, &body, &loc); err != nil {
			return nil, err
		}
		var a Anchor
		if json.Unmarshal([]byte(loc), &a) != nil || a.Para < 1 {
			continue
		}
		k := noteKey(a.Section, a.Para, a.Offset)
		pn := out[k]
		if pn == nil {
			pn = &placeNote{}
			out[k] = pn
		}
		if strings.TrimSpace(body) != "" {
			pn.md = append(pn.md, strings.TrimSpace(body))
		}
		ids = append(ids, id)
		keys[id] = k
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		trows, err := st.Query(ctx, `SELECT tag FROM note_tags WHERE note_id = ? ORDER BY tag`, id)
		if err != nil {
			return nil, err
		}
		for trows.Next() {
			var tag string
			if err := trows.Scan(&tag); err != nil {
				trows.Close()
				return nil, err
			}
			out[keys[id]].tags = append(out[keys[id]].tags, tag)
		}
		trows.Close()
	}
	return out, nil
}

// markBase fills what every highlight has in common.
func markBase(r hlRow, x extra, pn *placeNote) annotations.Mark {
	colour, look := r.colourLook()
	m := annotations.Mark{ID: r.id, Created: time.UnixMilli(r.created), Colour: colour, Look: look,
		AnnotationID: x.annotationID, Original: x.original, Note: x.note, Tags: x.tags}
	if pn != nil {
		if m.Note == "" {
			m.Note = strings.Join(pn.md, "\n\n")
		}
		m.Tags = mergeTags(m.Tags, pn.tags)
	}
	return m
}

func mergeTags(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range append(append([]string{}, a...), b...) {
		if t = strings.TrimSpace(t); t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

var mediaTypes = map[string]string{"epub": "application/epub+zip", "pdf": "application/pdf", "docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"html": "text/html", "md": "text/markdown", "txt": "text/plain"}

// aboutBook is what a file says about a library book.
func aboutBook(b book) annotations.About {
	a := annotations.About{Title: b.item.Title, Format: mediaTypes[b.file.Format], Publisher: b.item.Publisher}
	if b.item.Subtitle != "" {
		a.Title += ": " + b.item.Subtitle
	}
	if isbn := cleanISBN(b.item.ISBN); isbn != "" {
		a.Identifier = []string{"urn:isbn:" + isbn}
	}
	for _, p := range b.item.People {
		if p.Role == "author" {
			a.Creator = append(a.Creator, p.Name)
		}
	}
	if b.item.Year > 0 {
		a.Date = strconv.Itoa(b.item.Year)
	}
	return a
}

// quoteChars counts the text the quotes of a set of marks copy out of a book.
func quoteChars(marks []annotations.Mark) int {
	n := 0
	for _, m := range marks {
		n += len([]rune(m.Quote.Exact + m.Quote.Prefix + m.Quote.Suffix))
	}
	return n
}

// licenceAllows says whether the licence lets this much text into a file; when it does not, the quotes are dropped
// and only places go out. totalPages is the length of the whole work, for percentage limits (0 if unknown).
func licenceAllows(lic licence.Licence, chars, totalPages int) bool {
	return lic.Check(licence.Request{Action: licence.Export, Pages: pages(chars), TotalPages: totalPages}).Allowed
}

func (s *service) exportBook(ctx context.Context, env *command.Env, p ExportParams) (annotations.Set, ExportResult, error) {
	b, err := s.open(ctx, env, p.ItemID, p.FileID)
	if err != nil {
		return annotations.Set{}, ExportResult{}, err
	}
	rows, err := highlightRows(ctx, env.Store, b.item.ID)
	if err != nil {
		return annotations.Set{}, ExportResult{}, err
	}
	extras, err := loadExtras(ctx, env.Store, b.item.ID)
	if err != nil {
		return annotations.Set{}, ExportResult{}, err
	}
	notes, err := loadPlaceNotes(ctx, env.Store, b.item.ID)
	if err != nil {
		return annotations.Set{}, ExportResult{}, err
	}
	t, err := openText(b)
	if err != nil {
		return annotations.Set{}, ExportResult{}, err
	}
	defer t.Close()
	marks := make([]annotations.Mark, 0, len(rows))
	for _, r := range rows {
		if r.loc == nil {
			continue
		}
		var pn *placeNote
		if r.loc.Para > 0 {
			pn = notes[noteKey(r.loc.Section, r.loc.Para, r.loc.Offset)]
		}
		m := markBase(r, extras[r.id], pn)
		t.markFor(r, &m)
		marks = append(marks, m)
	}
	res := ExportResult{}
	lic := effectiveLicence(b.item)
	total := 0
	if lic.Export != nil && lic.Export.Percent > 0 {
		if total, err = s.bookPages(b); err != nil {
			return annotations.Set{}, ExportResult{}, err
		}
	}
	if n := quoteChars(marks); n > 0 && !licenceAllows(lic, n, total) {
		res.QuotesLeftOut = true
		for i := range marks {
			marks[i].Quote = annotations.Quote{}
		}
	}
	items := make([]annotations.Annotation, len(marks))
	for i, m := range marks {
		items[i] = annotations.ToAnnotation(m)
	}
	return annotations.NewSet(aboutBook(b), items, "", versionString(), time.Now()), res, nil
}

// versionString names the app in the file's generator.
var versionString = func() string { return core.Version }

// markFor fills what a book highlight says about its place and words.
func (t *bookText) markFor(r hlRow, m *annotations.Mark) {
	a := r.loc
	if t.b.file.Format == "pdf" {
		t.pdfMark(a, m)
		return
	}
	m.Source = filepath.Base(t.b.file.RelPath)
	m.Quote.Exact = a.Text
	ch, err := t.chapter(a.Section)
	if err != nil {
		return
	}
	if ch.href != "" {
		m.Source = ch.href
	}
	if h := strings.TrimSpace(ch.r.heading); h != "" {
		m.Headings = []annotations.Heading{{Level: 1, Txt: h}}
	}
	sp, ok := a.span()
	if !ok {
		return
	}
	i1, ok1 := ch.doc.Index(sp.start.para-1, sp.start.off)
	i2, ok2 := ch.doc.Index(sp.end.para-1, sp.end.off)
	if !ok1 || !ok2 || i1 >= i2 {
		return
	}
	m.Quote = ch.doc.QuoteAt(i1, i2)
	prog := float64(int64(float64(i1)/float64(max(ch.doc.Len(), 1))*1e6+0.5)) / 1e6
	m.Progression = &prog
	if t.e == nil {
		return
	}
	if r1, ok1 := rawAt(ch.r.runs, sp.start.para, sp.start.off, false); ok1 {
		if r2, ok2 := rawAt(ch.r.runs, sp.end.para, sp.end.off, true); ok2 && r2 > r1 {
			m.Chapter = &annotations.ChapterRef{Spine: a.Section - 1, Start: r1, End: r2}
		}
	}
	p1, o1, f1 := cfiAt(ch.r.runs, sp.start.para, sp.start.off, false)
	p2, o2, f2 := cfiAt(ch.r.runs, sp.end.para, sp.end.off, true)
	if f1 && f2 {
		m.CFI = &annotations.CFIRange{Start: pointOf(p1, o1), End: pointOf(p2, o2)}
	}
}

func pointOf(path []int, off int) annotations.Point {
	p := annotations.Point{Offset: off}
	for _, n := range path {
		p.Steps = append(p.Steps, annotations.Step{N: n})
	}
	return p
}

func (t *bookText) pdfMark(a *Anchor, m *annotations.Mark) {
	m.Page = strconv.Itoa(a.Page)
	if a.Page >= 1 {
		idx := a.Page - 1
		m.PageIndex = &idx
	}
	m.Source = filepath.Base(t.b.file.RelPath) + "#page=" + m.Page
	m.Quote.Exact = strings.TrimSpace(a.Text)
	for _, r := range a.Rects {
		m.Boxes = append(m.Boxes, annotations.Fractions(r))
	}
	if doc := t.pdfPages()[a.Page]; doc != nil && m.Quote.Exact != "" {
		if hits := doc.FindAll(annotations.Quote{Exact: m.Quote.Exact}); len(hits) == 1 {
			m.Quote = doc.QuoteAt(hits[0].A, hits[0].B)
		}
	}
}

// cleanISBN keeps the digits (and a final X) of an ISBN.
func cleanISBN(s string) string {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "urn:")
	s = strings.TrimPrefix(s, "isbn:")
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if r >= '0' && r <= '9' || r == 'X' {
			b.WriteRune(r)
		}
	}
	if n := b.Len(); n != 10 && n != 13 {
		return ""
	}
	return b.String()
}
