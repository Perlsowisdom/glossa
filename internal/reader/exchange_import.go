package reader

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/Perlsowisdom/glossa/internal/annotations"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

const maxAnnotationFile = 64 << 20

type ImportParams struct {
	Path     string `json:"path,omitempty" desc:"An .annotation file"`
	Data     string `json:"data,omitempty" desc:"Or the file's text, or one annotation, or a list of annotations"`
	ItemID   string `json:"item_id,omitempty" desc:"The library book to put the highlights on. Without it, Glossa uses the book it remembers or can tell by ISBN or title, and asks first when it only has a guess"`
	FileID   string `json:"file_id,omitempty" desc:"Which of the book's files; the first readable one when omitted"`
	Module   string `json:"module,omitempty" desc:"For a Bible file: the installed Bible whose words exact highlights are read in"`
	Preview  bool   `json:"preview,omitempty" desc:"Only say what would happen: nothing is added"`
	Remember bool   `json:"remember,omitempty" desc:"With item_id: remember that this file's book is that book, so the person is not asked again"`
}

// ImportAbout is what the file says about its book.
type ImportAbout struct {
	Title      string   `json:"title,omitempty"`
	Authors    []string `json:"authors,omitempty"`
	Identifier []string `json:"identifier,omitempty"`
}

type UnplacedPreview struct {
	Text   string `json:"text"`
	Reason string `json:"reason"`
}

type ImportResult struct {
	Title         string            `json:"title,omitempty" desc:"The file's own title"`
	Kind          string            `json:"kind" enum:"book,bible"`
	Count         int               `json:"count" desc:"Annotations in the file"`
	About         ImportAbout       `json:"about"`
	Book          *BookMatch        `json:"book,omitempty" desc:"The library book the highlights go on, or the one Glossa suggests"`
	NeedsBook     bool              `json:"needs_book,omitempty" desc:"Nothing was added: say which book (item_id), or confirm the suggestion"`
	Module        string            `json:"module,omitempty" desc:"A Bible file: the installed Bible that matches the file, when there is one"`
	Preview       bool              `json:"preview,omitempty"`
	Added         int               `json:"added" desc:"Highlights added (with preview, that would be added)"`
	AlreadyThere  int               `json:"already_there" desc:"Highlights the book already has, which are not added again"`
	Unplaced      int               `json:"unplaced" desc:"Highlights that could not be placed: they go to the book's Couldn't place list"`
	NotHighlights int               `json:"not_highlights,omitempty" desc:"Annotations that mark no words (bookmarks)"`
	Examples      []UnplacedPreview `json:"unplaced_examples,omitempty" desc:"The first few that could not be placed"`
}

func readFileData(p ImportParams) ([]byte, error) {
	switch {
	case p.Data != "" && p.Path != "":
		return nil, command.Errorf("bad_params", "highlight.import: give path or data, not both")
	case p.Data != "":
		if len(p.Data) > maxAnnotationFile {
			return nil, command.Errorf("bad_params", "highlight.import: that is too much to read at once")
		}
		return []byte(p.Data), nil
	case p.Path != "":
		fi, err := os.Stat(p.Path)
		if err != nil {
			return nil, command.Errorf("not_found", "that file is not there")
		}
		if fi.Size() > maxAnnotationFile {
			return nil, command.Errorf("bad_params", "that file is too big to be a highlights file")
		}
		return os.ReadFile(p.Path)
	}
	return nil, command.Errorf("bad_params", "highlight.import: give path or data")
}

func (s *service) importCmd(ctx context.Context, env *command.Env, p ImportParams) (ImportResult, error) {
	if env.Store == nil {
		return ImportResult{}, command.Errorf("unavailable", "no library is open")
	}
	data, err := readFileData(p)
	if err != nil {
		return ImportResult{}, err
	}
	set, err := annotations.ParseAny(data)
	if err != nil {
		return ImportResult{}, command.Errorf("bad_params", "%v", err)
	}
	res := ImportResult{Title: set.Title, Kind: "book", Count: len(set.Items), Preview: p.Preview,
		About: ImportAbout{Title: set.About.Title, Authors: set.About.Creator, Identifier: set.About.Identifier}}
	if len(set.Items) > 100000 {
		return res, command.Errorf("bad_params", "that file has too many highlights")
	}
	for _, a := range set.Items {
		for _, sel := range a.Target.Selector {
			if sel.Type() == annotations.Verse {
				res.Kind = "bible"
			}
		}
	}
	if res.Kind == "bible" {
		return s.importBible(ctx, env, p, set, res)
	}
	return s.importBook(ctx, env, p, set, res)
}

// An import is first worked out (what each annotation becomes) and then, unless it is a preview, written in one
// step. These are what it works out.
type newHighlight struct {
	anchor   Anchor
	verses   *verse.Range // a Bible highlight's verses
	linked   *verse.Range // the verses a Bible-type book's highlight falls in
	bibleLoc *verseLocator
	style    string
	created  int64
	itemID   string
	extra    *extraRow
}

type extraRow struct {
	annotationID string
	note         string
	tags         []string
	original     json.RawMessage
}

type unplacedRow struct {
	itemID, source, text, reason string
	raw                          json.RawMessage
}

func firstChars(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}

func (res *ImportResult) noteUnplaced(text, reason string) {
	res.Unplaced++
	if len(res.Examples) < 5 {
		res.Examples = append(res.Examples, UnplacedPreview{Text: firstChars(text, 160), Reason: reason})
	}
}

func styleFor(pl annotations.Place) string { return annotations.StyleName(pl.Colour, pl.Look) }

func millis(pl annotations.Place) int64 {
	if pl.Created.IsZero() {
		return now()
	}
	return pl.Created.UnixMilli()
}

func extraOf(pl annotations.Place) *extraRow {
	return &extraRow{annotationID: pl.ID, note: pl.Note, tags: pl.Tags, original: pl.Original}
}

// write puts the worked-out highlights, the unplaced ones and the remembered match in the library in one step.
func (s *service) writeImport(ctx context.Context, env *command.Env, news []newHighlight, unplaced []unplacedRow, about *annotations.About, itemID string) error {
	if len(news) == 0 && len(unplaced) == 0 && about == nil {
		return nil
	}
	return env.Store.Write(ctx, "highlight.import", func(tx *store.Tx) error {
		for _, n := range news {
			anchor := store.Row{"id": store.NewID()}
			switch {
			case n.verses != nil:
				anchor["verse_start"], anchor["verse_end"], anchor["versification"] = int64(n.verses.Start), int64(n.verses.End), string(verse.English)
				if n.bibleLoc != nil {
					raw, _ := json.Marshal(n.bibleLoc)
					anchor["locator_json"] = string(raw)
				}
			default:
				raw, _ := json.Marshal(n.anchor)
				anchor["item_id"], anchor["locator_json"] = n.itemID, string(raw)
				if n.linked != nil {
					anchor["verse_start"], anchor["verse_end"], anchor["versification"] = int64(n.linked.Start), int64(n.linked.End), string(verse.English)
				}
			}
			if err := tx.Create("anchors", anchor); err != nil {
				return err
			}
			hid := store.NewID()
			if err := tx.Create("highlights", store.Row{"id": hid, "anchor_id": anchor["id"], "style": n.style, "created_at": n.created}); err != nil {
				return err
			}
			if x := n.extra; x != nil {
				tags, _ := json.Marshal(nonNil(x.tags))
				orig := "{}"
				if len(x.original) > 0 {
					orig = string(x.original)
				}
				if err := tx.Create("highlight_extras", store.Row{"highlight_id": hid, "annotation_id": x.annotationID, "note_md": x.note,
					"tags_json": string(tags), "extra_json": orig, "updated_at": now()}); err != nil {
					return err
				}
			}
		}
		for _, u := range unplaced {
			row := store.Row{"id": store.NewID(), "source": u.source, "text": u.text, "annotation_json": string(u.raw), "reason": u.reason, "created_at": now()}
			if u.itemID != "" {
				row["item_id"] = u.itemID
			}
			if err := tx.Create("unplaced_highlights", row); err != nil {
				return err
			}
		}
		if about != nil {
			return rememberMatch(tx, *about, itemID, now())
		}
		return nil
	})
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Books ------------------------------------------------------------------------------------------------------------

type chapterSpans map[int][][2]int // the rune ranges already highlighted, by section

var pageRe = regexp.MustCompile(`(?i)(?:#|\b)page=(\d+)|(\d+)$`)

// pageOf reads the page a PDF annotation is on: from "#page=N" in the source, else the page in meta, else a number
// at the end of the source.
func pageOf(pl annotations.Place) int {
	if pl.PageIndex >= 0 {
		return pl.PageIndex + 1 // a glossa:PageSelector counts pages from 0
	}
	if m := regexp.MustCompile(`(?i)page=(\d+)`).FindStringSubmatch(pl.Source); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(pl.Page)); err == nil && n > 0 {
		return n
	}
	if m := regexp.MustCompile(`(\d+)$`).FindStringSubmatch(strings.TrimSuffix(pl.Source, "/")); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// placedBook is where an annotation lands in a book.
type placedBook struct {
	section int
	a, b    int // rune range in the chapter (reflowable books)
	page    int // PDF
	rects   [][4]float64
	text    string
}

func squash(s string) string { return annotations.Squash(s) }

// placeBook finds the place of an annotation in a book: the most exact selector first (the CFI, the boxes on the
// page), then the quote with the words around it. reason says in plain words why it could not.
func (s *service) placeBook(t *bookText, pl annotations.Place) (placedBook, string) {
	if t.b.file.Format == "pdf" {
		return placePDF(t, pl)
	}
	sec := 0
	if pl.CFI != nil && pl.CFI.Spine > 0 && pl.CFI.Spine <= t.sections() {
		sec = pl.CFI.Spine
	}
	if sec == 0 && pl.Chapter != nil && pl.Chapter.Spine+1 <= t.sections() && t.e != nil {
		sec = pl.Chapter.Spine + 1
	}
	if sec == 0 {
		sec = t.sectionOfSource(pl.Source)
	}
	if t.e == nil && t.sections() == 1 {
		sec = 1
	}
	// 1. The CFI, when the words it points at are the words the file quotes.
	if pl.CFI != nil && t.e != nil && sec > 0 {
		if ch, err := t.chapter(sec); err == nil {
			if got, ok := cfiPlace(ch, pl.CFI); ok {
				if !pl.HasQuote || squash(ch.doc.Slice(got[0], got[1])) == squash(pl.Quote.Exact) {
					return placedBook{section: sec, a: got[0], b: got[1]}, ""
				}
			}
		}
	}
	// 1b. The chapter and the offsets in its text, on the same condition: where they disagree with the words, the words decide.
	if c := pl.Chapter; c != nil && t.e != nil && c.Spine+1 >= 1 && c.Spine+1 <= t.sections() {
		if ch, err := t.chapter(c.Spine + 1); err == nil {
			if got, ok := rawPlace(ch, c.Start, c.End); ok {
				if !pl.HasQuote || squash(ch.doc.Slice(got[0], got[1])) == squash(pl.Quote.Exact) {
					return placedBook{section: c.Spine + 1, a: got[0], b: got[1]}, ""
				}
			}
		}
	}
	if !pl.HasQuote {
		return placedBook{}, "Its place in the book could not be read, and it has no words to look for."
	}
	// 2. The quote: in the chapter the file names, else anywhere in the book.
	type cand struct {
		sec int
		hit annotations.Hit
	}
	var cands []cand
	gather := func(n int) {
		ch, err := t.chapter(n)
		if err != nil {
			return
		}
		for _, h := range ch.doc.FindAll(pl.Quote) {
			cands = append(cands, cand{n, h})
		}
	}
	if sec > 0 {
		gather(sec)
	}
	if len(cands) == 0 {
		cands = cands[:0]
		for n := 1; n <= t.sections(); n++ {
			if n != sec {
				gather(n)
			}
		}
	}
	scores := make([]int, len(cands))
	for i, c := range cands {
		scores[i] = c.hit.Score
	}
	i, found := annotations.Choose(scores)
	switch found {
	case annotations.Unique:
		return placedBook{section: cands[i].sec, a: cands[i].hit.A, b: cands[i].hit.B}, ""
	case annotations.Ambiguous:
		return placedBook{}, "The words appear more than once in this book, and the words around them do not say which."
	}
	return placedBook{}, "These words are not in this book."
}

// cfiPlace turns a CFI range into rune positions in the chapter.
func cfiPlace(ch *chapView, r *annotations.CFIRange) ([2]int, bool) {
	steps := func(p annotations.Point) []int {
		out := make([]int, len(p.Steps))
		for i, s := range p.Steps {
			out[i] = s.N
		}
		return out
	}
	p1, o1, ok1 := positionOf(ch.r.runs, steps(r.Start), r.Start.Offset, false)
	p2, o2, ok2 := positionOf(ch.r.runs, steps(r.End), r.End.Offset, true)
	if !ok1 || !ok2 {
		return [2]int{}, false
	}
	a, ok1 := ch.doc.Index(p1-1, o1)
	b, ok2 := ch.doc.Index(p2-1, o2)
	if !ok1 || !ok2 || a >= b {
		return [2]int{}, false
	}
	return [2]int{a, b}, true
}

// rawPlace turns offsets into the chapter's body text (UTF-16 units) into rune positions in the chapter.
func rawPlace(ch *chapView, start, end int) ([2]int, bool) {
	p1, o1, ok1 := paraOfRaw(ch.r.runs, start, false)
	p2, o2, ok2 := paraOfRaw(ch.r.runs, end, true)
	if !ok1 || !ok2 {
		return [2]int{}, false
	}
	a, ok1 := ch.doc.Index(p1-1, o1)
	b, ok2 := ch.doc.Index(p2-1, o2)
	if !ok1 || !ok2 || a >= b {
		return [2]int{}, false
	}
	return [2]int{a, b}, true
}

func placePDF(t *bookText, pl annotations.Place) (placedBook, string) {
	page := pageOf(pl)
	if page < 1 || page > t.sections() {
		return placedBook{}, "The page it is on is not in this book."
	}
	if len(pl.Boxes) == 0 {
		pl.Boxes = pl.PageBoxes
	}
	if len(pl.Boxes) == 0 {
		return placedBook{}, "It has no place on the page, and a PDF cannot be searched for words to mark."
	}
	var w, h float64
	var rects [][4]float64
	for _, b := range pl.Boxes {
		if !b.Percent && w == 0 {
			if sec, err := pdfSection(t.b.file.Path, page); err == nil {
				w, h = sec.Width, sec.Height
			}
		}
		f, ok := b.FractionsOf(w, h)
		if !ok {
			return placedBook{}, "Its place on the page is in units Glossa cannot read."
		}
		for i := range f {
			if f[i] < 0 || f[i] > 1.01 {
				return placedBook{}, "Its place on the page is outside the page."
			}
		}
		rects = append(rects, f)
	}
	return placedBook{section: page, page: page, rects: rects, text: strings.TrimSpace(pl.Quote.Exact)}, ""
}

func (s *service) importBook(ctx context.Context, env *command.Env, p ImportParams, set annotations.Set, res ImportResult) (ImportResult, error) {
	itemID, how := p.ItemID, "given"
	var match BookMatch
	if itemID != "" {
		m, ok := s.bookMatch(ctx, env, itemID, how)
		if !ok {
			return res, command.Errorf("not_found", "no item %s", itemID)
		}
		match = m
	} else {
		m, ok := s.findBook(ctx, env, set.About)
		if !ok {
			res.NeedsBook = true
			return res, nil
		}
		match, itemID = m, m.ItemID
		if m.How != "remembered" {
			res.NeedsBook = true // a guess: the person confirms it first
		}
	}
	res.Book = &match
	b, err := s.open(ctx, env, itemID, p.FileID)
	if err != nil {
		return res, err
	}
	if res.NeedsBook && !p.Preview {
		return res, nil
	}
	t, err := openText(b)
	if err != nil {
		return res, err
	}
	defer t.Close()

	rows, err := highlightRows(ctx, env.Store, itemID)
	if err != nil {
		return res, err
	}
	have := map[string]bool{} // annotation ids already in the book, placed or not
	ex, err := loadExtras(ctx, env.Store, itemID)
	if err != nil {
		return res, err
	}
	for _, x := range ex {
		if x.annotationID != "" {
			have[x.annotationID] = true
		}
	}
	urows, err := env.Store.Query(ctx, `SELECT COALESCE(json_extract(annotation_json, '$.id'), '') FROM unplaced_highlights WHERE item_id = ?`, itemID)
	if err != nil {
		return res, err
	}
	for urows.Next() {
		var id string
		if urows.Scan(&id) == nil && id != "" {
			have[id] = true
		}
	}
	urows.Close()

	// What the book already marks, so a new highlight never takes words from one that is there.
	covered := chapterSpans{}
	pdfCovered := map[int][][4]float64{}
	for _, r := range rows {
		if r.loc == nil {
			continue
		}
		if b.file.Format == "pdf" {
			pdfCovered[r.loc.Page] = append(pdfCovered[r.loc.Page], r.loc.Rects...)
			continue
		}
		if sp, ok := r.loc.span(); ok {
			if ch, err := t.chapter(r.loc.Section); err == nil {
				i1, ok1 := ch.doc.Index(sp.start.para-1, sp.start.off)
				i2, ok2 := ch.doc.Index(sp.end.para-1, sp.end.off)
				if ok1 && ok2 && i1 < i2 {
					covered[r.loc.Section] = append(covered[r.loc.Section], [2]int{i1, i2})
				}
			}
		}
	}

	var news []newHighlight
	var unplaced []unplacedRow
	for _, a := range set.Items {
		pl := annotations.Read(a)
		if pl.Bookmark {
			res.NotHighlights++
			continue
		}
		if pl.ID != "" && have[pl.ID] {
			res.AlreadyThere++
			continue
		}
		if pl.ID != "" {
			have[pl.ID] = true
		}
		at, reason := s.placeBook(t, pl)
		if reason != "" {
			res.noteUnplaced(pl.Quote.Exact, reason)
			unplaced = append(unplaced, unplacedRow{itemID: itemID, source: pl.Source, text: strings.TrimSpace(pl.Quote.Exact), reason: reason, raw: pl.Original})
			continue
		}
		made, err := s.newBookHighlights(ctx, env, t, b, itemID, pl, at, covered, pdfCovered)
		if err != nil {
			return res, err
		}
		if len(made) == 0 {
			res.AlreadyThere++
			continue
		}
		res.Added++
		news = append(news, made...)
	}
	if p.Preview {
		return res, nil
	}
	var remember *annotations.About
	if p.Remember && p.ItemID != "" {
		remember = &set.About
	}
	if err := s.writeImport(ctx, env, news, unplaced, remember, itemID); err != nil {
		return res, err
	}
	return res, nil
}

// newBookHighlights turns one placed annotation into the highlights to add: the parts of its words that no highlight
// there already marks. Nothing already in the book is changed or taken away.
func (s *service) newBookHighlights(ctx context.Context, env *command.Env, t *bookText, b book, itemID string, pl annotations.Place, at placedBook,
	covered chapterSpans, pdfCovered map[int][][4]float64) ([]newHighlight, error) {
	base := newHighlight{itemID: itemID, style: styleFor(pl), created: millis(pl), extra: extraOf(pl)}
	if t.b.file.Format == "pdf" {
		fresh := false
		for _, r := range at.rects {
			if !boxCovered(r, pdfCovered[at.page]) {
				fresh = true
			}
		}
		if !fresh {
			return nil, nil
		}
		pdfCovered[at.page] = append(pdfCovered[at.page], at.rects...)
		base.anchor = Anchor{Section: at.page, Page: at.page, Rects: at.rects, Text: at.text}
		return []newHighlight{base}, nil
	}
	ch, err := t.chapter(at.section)
	if err != nil {
		return nil, err
	}
	pieces := [][2]int{{at.a, at.b}}
	for _, ex := range covered[at.section] {
		var next [][2]int
		for _, pc := range pieces {
			if ex[1] <= pc[0] || pc[1] <= ex[0] {
				next = append(next, pc)
				continue
			}
			if pc[0] < ex[0] {
				next = append(next, [2]int{pc[0], ex[0]})
			}
			if ex[1] < pc[1] {
				next = append(next, [2]int{ex[1], pc[1]})
			}
		}
		pieces = next
	}
	var out []newHighlight
	for _, pc := range pieces {
		a, bb := trimSpace(ch.doc, pc[0], pc[1])
		if a >= bb {
			continue
		}
		p1, o1 := ch.doc.Pos(a)
		p2, o2 := ch.doc.Pos(bb)
		n := base
		if len(out) > 0 {
			n.extra = nil // the first piece carries the note, the tags and the file's id
		}
		n.anchor = Anchor{Section: at.section, CFI: ch.cfi, Para: p1 + 1, Offset: o1, EndPara: p2 + 1, EndOffset: o2,
			Text: strings.Join(strings.Fields(ch.doc.Slice(a, bb)), " ")}
		if vr, ok := s.bookVerses(ctx, env, itemID, n.anchor); ok {
			n.linked = &vr
		}
		out = append(out, n)
		covered[at.section] = append(covered[at.section], [2]int{a, bb})
	}
	return out, nil
}

func trimSpace(d *annotations.Doc, a, b int) (int, int) {
	for a < b && unicode.IsSpace([]rune(d.Slice(a, a+1))[0]) {
		a++
	}
	for b > a && unicode.IsSpace([]rune(d.Slice(b-1, b))[0]) {
		b--
	}
	return a, b
}

// boxCovered says whether a box on a page is mostly inside the boxes already there.
func boxCovered(r [4]float64, others [][4]float64) bool {
	area := r[2] * r[3]
	if area <= 0 {
		return true
	}
	for _, o := range others {
		w := min(r[0]+r[2], o[0]+o[2]) - max(r[0], o[0])
		h := min(r[1]+r[3], o[1]+o[3]) - max(r[1], o[1])
		if w > 0 && h > 0 && w*h >= 0.6*area {
			return true
		}
	}
	return false
}

// Bibles -----------------------------------------------------------------------------------------------------------

func (s *service) importBible(ctx context.Context, env *command.Env, p ImportParams, set annotations.Set, res ImportResult) (ImportResult, error) {
	aboutID := ""
	if len(set.About.Identifier) > 0 {
		aboutID = set.About.Identifier[0]
	}
	if m, ok := s.moduleMeta(ctx, env, aboutID); ok && aboutID != "" {
		res.Module = m.ID
	}
	module := p.Module
	if module == "" {
		module = res.Module
	}
	meta, haveMeta := s.moduleMeta(ctx, env, module)
	if module != "" && !haveMeta {
		return res, command.Errorf("not_found", "no Bible module %q", module)
	}
	// Exact words go in only when the file's Bible is the one chosen: the offsets count in its text.
	exactOK := haveMeta && aboutID != "" && (strings.EqualFold(aboutID, meta.ID) || strings.EqualFold(aboutID, meta.Abbreviation))

	ex, err := loadExtras(ctx, env.Store, "")
	if err != nil {
		return res, err
	}
	have := map[string]bool{}
	for _, x := range ex {
		if x.annotationID != "" {
			have[x.annotationID] = true
		}
	}
	urows, err := env.Store.Query(ctx, `SELECT COALESCE(json_extract(annotation_json, '$.id'), '') FROM unplaced_highlights WHERE item_id IS NULL`)
	if err != nil {
		return res, err
	}
	for urows.Next() {
		var id string
		if urows.Scan(&id) == nil && id != "" {
			have[id] = true
		}
	}
	urows.Close()

	var news []newHighlight
	var unplaced []unplacedRow
	whole := map[verse.Range]bool{}
	var ranged []VerseRange
	for _, a := range set.Items {
		pl := annotations.Read(a)
		if pl.Bookmark {
			res.NotHighlights++
			continue
		}
		if pl.ID != "" && have[pl.ID] {
			res.AlreadyThere++
			continue
		}
		if pl.ID != "" {
			have[pl.ID] = true
		}
		r, why := s.bibleRange(ctx, env, pl, meta.ID)
		if why != "" {
			res.noteUnplaced(pl.Quote.Exact, why)
			unplaced = append(unplaced, unplacedRow{source: pl.Source, text: strings.TrimSpace(pl.Quote.Exact), reason: why, raw: pl.Original})
			continue
		}
		n := newHighlight{verses: &r, style: styleFor(pl), created: millis(pl), extra: extraOf(pl)}
		var rng *VerseRange
		if v := pl.Verse; v != nil && exactOK && v.StartOffset != nil && r.End.Verse() != verse.EndOfChapter {
			cand := VerseRange{Start: TextPoint{Verse: int64(r.Start), Offset: *v.StartOffset}, End: TextPoint{Verse: int64(r.End), Offset: *v.EndOffset}}
			if validRange("highlight.import", cand, meta.ID, pl.Quote.Exact) == nil {
				rng = &cand
			}
		}
		existing, err := queryHighlights(ctx, env.Store, ` AND a.item_id IS NULL AND a.verse_start <= ? AND a.verse_end >= ?`, int64(r.End), int64(r.Start))
		if err != nil {
			return res, err
		}
		dup := false
		if rng != nil {
			for _, h := range existing {
				dup = dup || h.Range != nil && h.Module == meta.ID && h.Range.overlaps(*rng)
			}
			for _, o := range ranged {
				dup = dup || o.overlaps(*rng)
			}
			n.bibleLoc = &verseLocator{Range: *rng, Module: meta.ID, Quote: strings.TrimSpace(pl.Quote.Exact)}
		} else {
			for _, h := range existing {
				dup = dup || h.Range == nil && h.Start == int64(r.Start) && h.End == int64(r.End)
			}
			dup = dup || whole[r]
		}
		if dup {
			res.AlreadyThere++
			continue
		}
		if rng != nil {
			ranged = append(ranged, *rng)
		} else {
			whole[r] = true
		}
		res.Added++
		news = append(news, n)
	}
	if p.Preview {
		return res, nil
	}
	return res, s.writeImport(ctx, env, news, unplaced, nil, "")
}

// bibleRange finds the verses of an annotation: its glossa:VerseSelector first; without one (a file from another
// app), the quote is looked for in the chapter the source names, in the Bible given.
func (s *service) bibleRange(ctx context.Context, env *command.Env, pl annotations.Place, module string) (verse.Range, string) {
	if v := pl.Verse; v != nil {
		sys, ok := systemOf(v.Versification)
		start, ok1 := parseOSISRef(v.Start, false)
		end, ok2 := parseOSISRef(v.End, true)
		if !ok || !ok1 || !ok2 || end < start {
			return verse.Range{}, "Its verses are written in a way Glossa cannot read."
		}
		r := verse.Range{Start: start, End: end}
		if sys != verse.English {
			conv, err := verse.ConvertRange(r, sys, verse.English)
			if err != nil {
				return verse.Range{}, "Its verses use a numbering Glossa cannot change to its own."
			}
			r = conv
		}
		return r, ""
	}
	if !pl.HasQuote || module == "" {
		return verse.Range{}, "It has no verses, and there is no Bible chosen to look for its words in."
	}
	chap, ok := parseOSISRef(pl.Source, false)
	if !ok {
		if rr, err := verse.Parse(pl.Source); err == nil {
			chap, ok = rr.Start, true
		}
	}
	if !ok {
		return verse.Range{}, "It does not say which chapter it is in."
	}
	first, _ := verse.Make(chap.Book(), chap.Chapter(), 1)
	last, _ := verse.Make(chap.Book(), chap.Chapter(), verse.EndOfChapter)
	texts := s.verseTexts(ctx, env, module, first, last)
	if len(texts) == 0 {
		return verse.Range{}, "The chapter it is in is not in the Bible chosen."
	}
	var ids []verse.ID
	var paras []string
	for id := first; id <= last; id++ {
		if t, ok := texts[id]; ok {
			ids = append(ids, id)
			paras = append(paras, t)
		}
	}
	doc := annotations.NewDoc(paras)
	hits := doc.FindAll(pl.Quote)
	scores := make([]int, len(hits))
	for i, h := range hits {
		scores[i] = h.Score
	}
	i, found := annotations.Choose(scores)
	switch found {
	case annotations.Unique:
		p1, _ := doc.Pos(hits[i].A)
		p2, _ := doc.Pos(max(hits[i].B-1, hits[i].A))
		return verse.Range{Start: ids[p1], End: ids[p2]}, ""
	case annotations.Ambiguous:
		return verse.Range{}, "The words appear more than once in the chapter, and the words around them do not say which."
	}
	return verse.Range{}, "These words are not in that chapter of the Bible chosen."
}

// Couldn't place ---------------------------------------------------------------------------------------------------

type UnplacedParams struct {
	ItemID string `json:"item_id,omitempty" desc:"The book"`
	Bible  bool   `json:"bible,omitempty" desc:"Or the Bible highlights that could not be placed"`
}

type UnplacedHighlight struct {
	ID        string `json:"id"`
	ItemID    string `json:"item_id,omitempty"`
	ItemTitle string `json:"item_title,omitempty"`
	Text      string `json:"text" desc:"The highlighted words, as the file gave them"`
	Note      string `json:"note,omitempty"`
	Reason    string `json:"reason" desc:"Why it could not be placed, in plain words"`
	CreatedAt int64  `json:"created_at"`
}

func (s *service) unplacedList(ctx context.Context, env *command.Env, p UnplacedParams) ([]UnplacedHighlight, error) {
	if env.Store == nil {
		return nil, command.Errorf("unavailable", "no library is open")
	}
	q := `SELECT u.id, COALESCE(u.item_id, ''), COALESCE(i.title, ''), u.text, COALESCE(json_extract(u.annotation_json, '$.body.value'), ''), u.reason, u.created_at
		FROM unplaced_highlights u LEFT JOIN items i ON i.id = u.item_id`
	var args []any
	switch {
	case p.ItemID != "":
		q += ` WHERE u.item_id = ?`
		args = append(args, p.ItemID)
	case p.Bible:
		q += ` WHERE u.item_id IS NULL`
	}
	rows, err := env.Store.Query(ctx, q+` ORDER BY u.created_at, u.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UnplacedHighlight{}
	for rows.Next() {
		var u UnplacedHighlight
		if err := rows.Scan(&u.ID, &u.ItemID, &u.ItemTitle, &u.Text, &u.Note, &u.Reason, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

type UnplacedRemoveParams struct {
	ID string `json:"id" required:"true" desc:"The id of the unplaced highlight"`
}

// unplacedRemove forgets a highlight that could not be placed. It is the person's own list; the original file is
// untouched, and the removal is in the history like any other change.
func (s *service) unplacedRemove(ctx context.Context, env *command.Env, p UnplacedRemoveParams) (struct{}, error) {
	return struct{}{}, env.Store.Write(ctx, "highlight.unplaced.remove", func(tx *store.Tx) error {
		return tx.Delete("unplaced_highlights", store.ByID(p.ID))
	})
}
