package reader

import (
	"fmt"
	"os"
	"path"
	"strings"
	"unicode/utf16"

	"github.com/Perlsowisdom/glossa/internal/annotations"
	"github.com/Perlsowisdom/glossa/internal/search"
)

// Exchanging highlights (ADR 0018) needs the words of a book as the reader numbers them: for the quote before
// and after a highlight, for finding a quote again, and for turning an EPUB CFI into a paragraph and a character.

// chapView is one section of a book as text.
type chapView struct {
	r    rendered
	doc  *annotations.Doc // paragraph n of the reader is Paras[n-1]
	href string           // EPUB: the chapter's path as the package lists it
	cfi  string           // EPUB: the chapter's own CFI, as highlights keep it
}

// bookText reads a book's sections as text, each once.
type bookText struct {
	b     book
	e     *epub
	chaps map[int]*chapView
	pages map[int]*annotations.Doc // PDF
	pdfOK bool
}

func openText(b book) (*bookText, error) {
	t := &bookText{b: b, chaps: map[int]*chapView{}}
	if b.file.Format == "epub" {
		e, err := openEPUB(b.file.Path)
		if err != nil {
			return nil, unreadable(err)
		}
		t.e = e
	}
	return t, nil
}

func (t *bookText) Close() {
	if t.e != nil {
		t.e.Close()
	}
}

// sections is the number of sections: EPUB chapters, PDF pages, or 1.
func (t *bookText) sections() int {
	switch {
	case t.e != nil:
		return len(t.e.spine)
	case t.b.file.Format == "pdf":
		return len(t.pdfPages())
	}
	return 1
}

// paraStrings is the text of each numbered paragraph of rendered HTML, in order.
func paraStrings(r rendered) []string {
	units := paraUnits(r.html)
	out := make([]string, r.paras)
	for p := 1; p <= r.paras; p++ {
		out[p-1] = string(utf16.Decode(units[p]))
	}
	return out
}

// chapter gives a reflowable book's section. EPUB sections carry the element paths for CFIs.
func (t *bookText) chapter(n int) (*chapView, error) {
	if c, ok := t.chaps[n]; ok {
		return c, nil
	}
	var c chapView
	switch t.b.file.Format {
	case "epub":
		if n < 1 || n > len(t.e.spine) || !t.e.spine[n-1].html {
			return nil, fmt.Errorf("section %d has no text", n)
		}
		it := t.e.spine[n-1]
		doc, err := t.e.read(it.path)
		if err != nil {
			return nil, err
		}
		// The import needs only the text; an illustrated book's images could fill a phone's memory.
		c.r = sanitizeRuns(doc, epubRes{e: t.e, base: it.path, noData: true}, true)
		c.href, c.cfi = it.href, t.e.cfi(n)
	case "html":
		doc, err := os.ReadFile(t.b.file.Path)
		if err != nil || n != 1 {
			return nil, fmt.Errorf("section %d has no text", n)
		}
		c.r = sanitize(doc, docRes{})
	case "pdf":
		return nil, fmt.Errorf("a PDF has pages, not chapters")
	default:
		if n != 1 {
			return nil, fmt.Errorf("section %d has no text", n)
		}
		secs, err := search.ReadSections(t.b.file.Path, t.b.file.Format)
		if err != nil {
			return nil, err
		}
		var blocks []search.Block
		for _, sec := range secs {
			blocks = append(blocks, sec.Blocks...)
		}
		c.r = blocksHTML(blocks)
	}
	c.doc = annotations.NewDoc(paraStrings(c.r))
	t.chaps[n] = &c
	return &c, nil
}

// pdfPages reads the text of every PDF page, once, as paragraphs of its text blocks. A page that cannot be read is empty.
func (t *bookText) pdfPages() map[int]*annotations.Doc {
	if t.pdfOK {
		return t.pages
	}
	t.pdfOK = true
	t.pages = map[int]*annotations.Doc{}
	secs, err := search.ReadSections(t.b.file.Path, "pdf")
	if err != nil {
		return t.pages
	}
	for i, sec := range secs {
		var paras []string
		for _, bl := range sec.Blocks {
			paras = append(paras, bl.Text)
		}
		t.pages[sectionNumber(sec.Loc, i)] = annotations.NewDoc(paras)
	}
	return t.pages
}

// sectionOfSource finds the section a selector's source names: an EPUB chapter by its path in the package (the
// path alone, a path ending the same way, or the path in the zip). 0 when it names none.
func (t *bookText) sectionOfSource(source string) int {
	if t.e == nil || source == "" {
		return 0
	}
	source, _, _ = strings.Cut(source, "#")
	source = strings.TrimPrefix(path.Clean(strings.ReplaceAll(source, "\\", "/")), "/")
	lower := strings.ToLower(source)
	found := 0
	for i, it := range t.e.spine {
		for _, p := range []string{it.href, it.path} {
			if strings.EqualFold(p, source) {
				return i + 1
			}
			if lp := strings.ToLower(p); lp != "" && (strings.HasSuffix(lower, "/"+lp) || strings.HasSuffix(lp, "/"+lower)) {
				if found == 0 {
					found = i + 1
				}
			}
		}
	}
	return found
}
