package repos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/licence"
)

// The Free Use Bible API (bible.helloao.org, run by AO Lab; the API's code is MIT) serves each
// translation as JSON. Glossa reads available_translations.json for the list and downloads one
// translation's complete.json to install it, converting it to USFM for the usual importer.
// Each translation keeps its own licence; only Public Domain and Creative Commons ones are offered.

const helloaoName = "Free Use Bible API"

func (s *Service) helloaoSource() Source {
	return Source{ID: "helloao", Name: helloaoName, Kind: KindHelloAO, URL: s.helloao}
}

func helloaoComplete(it Item) string { return joinURL(it.base, it.ID, "complete.json") }

// isHelloAO reports whether url is on the Free Use Bible API, the only source Glossa retries.
func (s *Service) isHelloAO(url string) bool {
	return s.helloao != "" && strings.HasPrefix(url, strings.TrimRight(s.helloao, "/")+"/")
}

// withRetry runs f, and for the Free Use Bible API runs it again after each of the service's
// delays when it failed for a reason a later try could cure (a network error, a short body, 429 or
// a 5xx status).
func (s *Service) withRetry(ctx context.Context, url string, f func() error) error {
	if !s.isHelloAO(url) {
		return f()
	}
	for i := 0; ; i++ {
		err := f()
		if err == nil || ctx.Err() != nil || !retryable(err) || i >= len(s.delays) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.delays[i]):
		}
	}
}

func retryable(err error) bool {
	var st *statusError
	var big *tooLarge
	switch {
	case errors.Is(err, errNotFound), errors.As(err, &big), errors.Is(err, context.Canceled):
		return false
	case errors.As(err, &st):
		return st.code == 429 || st.code >= 500
	}
	return true
}

// helloaoTranslation is one entry of available_translations.json.
type helloaoTranslation struct {
	ID                  string        `json:"id"`
	Name                string        `json:"name"`
	EnglishName         string        `json:"englishName"`
	Website             string        `json:"website"`
	LicenseURL          string        `json:"licenseUrl"`
	LicenseNotice       string        `json:"licenseNotice"`
	LicenseNotes        string        `json:"licenseNotes"`
	ShortName           string        `json:"shortName"`
	Language            string        `json:"language"`
	LanguageEnglishName string        `json:"languageEnglishName"`
	AvailableFormats    []string      `json:"availableFormats"`
	CompleteLink        string        `json:"completeTranslationApiLink"`
	NumberOfBooks       int           `json:"numberOfBooks"`
	TotalChapters       int           `json:"totalNumberOfChapters"`
	TotalVerses         int           `json:"totalNumberOfVerses"`
	License             *helloaoTerms `json:"license"`
}

// helloaoTerms is the API's structured summary of a licence, set when it could be detected.
type helloaoTerms struct {
	Attribution   string `json:"attribution"`
	CommercialUse string `json:"commercialUse"`
	Derivatives   string `json:"derivatives"`
	Copyleft      bool   `json:"copyleft"`
	PublicDomain  bool   `json:"publicDomain"`
}

// parseHelloAO reads available_translations.json. A translation whose licence cannot be matched
// to Public Domain or a Creative Commons licence is left out of the list.
func parseHelloAO(src Source, data []byte) ([]Item, error) {
	var list struct {
		Translations []helloaoTranslation `json:"translations"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	if list.Translations == nil {
		return nil, errors.New("available_translations.json has no translations")
	}
	var out []Item
	for _, t := range list.Translations {
		if it, ok := helloaoItem(src, t); ok {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func helloaoItem(src Source, t helloaoTranslation) (Item, bool) {
	if !validItemID(t.ID) {
		return Item{}, false
	}
	lic, ok := helloaoLicence(t)
	if !ok {
		return Item{}, false
	}
	name := firstNonEmpty(t.EnglishName, t.Name, t.ID)
	it := Item{Source: src.ID, SourceName: src.Name, ID: t.ID, Name: name,
		Abbreviation: abbreviation(t.ShortName, t.ID), Kind: "bible",
		Licence: lic.Licence, LicenceClear: lic.Clear, Rights: lic.Rights,
		About:  fmt.Sprintf("%d books, %d chapters, %d verses. Source: %s, %s", t.NumberOfBooks, t.TotalChapters, t.TotalVerses, src.Name, "https://bible.helloao.org/"),
		Origin: strings.TrimRight(src.URL, "/") + "/" + t.ID + "/", base: src.URL, kind: KindHelloAO}
	it.Language, it.LanguageName = lang(t.Language, t.LanguageEnglishName)
	switch {
	case t.NumberOfBooks == 0 || t.TotalVerses == 0:
		it.Reason = helloaoName + " lists no text for it"
	case len(t.AvailableFormats) > 0 && !contains(t.AvailableFormats, "json"):
		it.Reason = helloaoName + " does not offer it as JSON"
	case t.CompleteLink == "":
		it.Reason = helloaoName + " offers no complete download of it"
	default:
		it.Supported = true
	}
	return it, true
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// helloaoLicence maps a translation's licence. Public Domain comes from the API's own publicDomain
// flag; a Creative Commons licence from a creativecommons.org link or a plain "CC BY-SA 4.0" in the
// licence URL or notice, then handled as eBible.org's are: by the licence package's defaults, so
// NC and ND terms are recorded in the licence's SPDX identifier and limits. The API's structured
// summary must not contradict the licence found (it must not forbid commercial use or derivatives
// where the licence found allows them). Anything else cannot be mapped and is not offered.
func helloaoLicence(t helloaoTranslation) (mapped, bool) {
	m := mapped{Clear: true, Rights: helloaoRights(t)}
	var l licence.Licence
	switch {
	case t.License != nil && t.License.PublicDomain:
		l = must(licence.PublicDomain, "")
	default:
		text := t.LicenseURL + " " + t.LicenseNotice
		if cc, _, ok := ccFromPage(text); ok {
			l = cc
		} else if fr, ok := licence.FromRights(t.LicenseNotice); ok && fr.Type == licence.CreativeCommons {
			l = fr
			l.URL = firstNonEmpty(t.LicenseURL)
		} else {
			return mapped{}, false
		}
		if l.Type == licence.PublicDomain && t.License != nil {
			return mapped{}, false // the link says public domain and the summary does not
		}
		id := strings.ToUpper(l.SPDX)
		if t.License != nil && ((t.License.CommercialUse == "not-allowed" && !strings.Contains(id, "-NC")) ||
			(t.License.Derivatives == "not-allowed" && !strings.Contains(id, "-ND"))) {
			return mapped{}, false
		}
	}
	if l.Type != licence.PublicDomain {
		l.Attribution = helloaoAttribution(t, l)
	}
	m.Licence = l.WithAIWords(m.Rights)
	return m, true
}

// helloaoRights is what the source says, with the API's own words.
func helloaoRights(t helloaoTranslation) string {
	var r []string
	add := func(k, v string) {
		if strings.TrimSpace(v) != "" {
			r = append(r, k+": "+strings.TrimSpace(v))
		}
	}
	add("Licence URL", t.LicenseURL)
	add("Licence notice", t.LicenseNotice)
	add("Licence notes", t.LicenseNotes)
	add("Website", t.Website)
	if t.License != nil {
		r = append(r, "Terms detected by the API: attribution "+t.License.Attribution+"; commercial use "+t.License.CommercialUse+
			"; derivatives "+t.License.Derivatives+"; share-alike "+strconv.FormatBool(t.License.Copyleft)+
			"; public domain "+strconv.FormatBool(t.License.PublicDomain))
	}
	r = append(r, "Source: "+helloaoName+" (AO Lab), https://bible.helloao.org/")
	return strings.Join(r, "\n")
}

func helloaoAttribution(t helloaoTranslation, l licence.Licence) string {
	parts := []string{firstNonEmpty(t.LicenseNotice, t.EnglishName, t.Name, t.ID)}
	if l.SPDX != "" {
		parts = append(parts, l.SPDX)
	}
	if l.URL != "" {
		parts = append(parts, l.URL)
	}
	parts = append(parts, "from the "+helloaoName+", bible.helloao.org")
	return strings.Join(parts, ", ")
}

// installHelloAO downloads a translation's complete.json, one download at a time, converts it to
// USFM in a temporary folder and installs that. Nothing reaches the library unless the whole
// download and conversion succeed.
func (s *Service) installHelloAO(ctx context.Context, key string, it Item, o bible.InstallOptions) (bible.Meta, []string, error) {
	s.apiMu.Lock()
	defer s.apiMu.Unlock()
	dir, err := os.MkdirTemp("", "glossa-helloao-*")
	if err != nil {
		return bible.Meta{}, nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "complete.json")
	if _, err := s.download(ctx, key, helloaoComplete(it), path, 0); err != nil {
		return bible.Meta{}, nil, err
	}
	s.setProgress(key, func(p *Progress) { p.Phase = "converting" })
	usfm := filepath.Join(dir, "usfm")
	warnings, err := helloaoToUSFM(path, usfm)
	if err != nil {
		return bible.Meta{}, nil, err
	}
	o.Path, o.Format = usfm, "usfm"
	m, more, err := s.lib.Install(ctx, o)
	return m, append(warnings, more...), err
}

// The JSON of one translation's complete.json that Glossa uses.
type haoComplete struct {
	Books []struct {
		ID       string `json:"id"`
		Chapters []struct {
			Chapter struct {
				Number    int           `json:"number"`
				Content   []haoContent  `json:"content"`
				Footnotes []haoFootnote `json:"footnotes"`
			} `json:"chapter"`
		} `json:"chapters"`
	} `json:"books"`
}

type haoContent struct {
	Type      string          `json:"type"`
	Number    int             `json:"number"`
	Paragraph string          `json:"paragraph"`
	Content   json.RawMessage `json:"content"`
}

type haoFootnote struct {
	NoteID int     `json:"noteId"`
	Text   string  `json:"text"`
	Caller *string `json:"caller"`
}

// haoInline is an item of a verse's or subtitle's content: a string, formatted text, a heading, a
// line break or a footnote reference.
type haoInline struct {
	Text         string
	Poem         int
	WordsOfJesus bool
	Heading      *string
	LineBreak    bool
	Paragraph    string
	NoteID       *int
}

func (h *haoInline) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &h.Text)
	}
	var o struct {
		Text         string  `json:"text"`
		Poem         int     `json:"poem"`
		WordsOfJesus bool    `json:"wordsOfJesus"`
		Heading      *string `json:"heading"`
		LineBreak    bool    `json:"lineBreak"`
		Paragraph    string  `json:"paragraph"`
		NoteID       *int    `json:"noteId"`
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return err
	}
	*h = haoInline{o.Text, o.Poem, o.WordsOfJesus, o.Heading, o.LineBreak, o.Paragraph, o.NoteID}
	return nil
}

// helloaoToUSFM writes one USFM file per book of the downloaded complete.json into dir. Footnotes
// become \f notes, headings \s1 and \d, poetry \q, line breaks and paragraphs their markers, and
// the words of Jesus \wj. Books Glossa has no place for are skipped with a warning.
func helloaoToUSFM(path, dir string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var c haoComplete
	if err := json.NewDecoder(f).Decode(&c); err != nil {
		return nil, fmt.Errorf("the download is not a translation: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var warnings []string
	wrote := 0
	for i, bk := range c.Books {
		if !bible.KnownUSFMBook(bk.ID) || !haoBookID.MatchString(bk.ID) {
			warnings = append(warnings, fmt.Sprintf("book %q is not one Glossa can place; skipped", bk.ID))
			continue
		}
		var w strings.Builder
		fmt.Fprintf(&w, "\\id %s\n", strings.ToUpper(bk.ID))
		for _, ch := range bk.Chapters {
			if err := writeHaoChapter(&w, ch.Chapter.Number, ch.Chapter.Content, ch.Chapter.Footnotes); err != nil {
				return warnings, fmt.Errorf("%s %d: %w", bk.ID, ch.Chapter.Number, err)
			}
		}
		name := filepath.Join(dir, fmt.Sprintf("%03d-%s.usfm", i+1, strings.ToUpper(bk.ID)))
		if err := os.WriteFile(name, []byte(w.String()), 0o644); err != nil {
			return warnings, err
		}
		wrote++
	}
	if wrote == 0 {
		return warnings, errors.New("the download holds no books")
	}
	return warnings, nil
}

var (
	haoLink   = regexp.MustCompile(`\|[1-3]?[A-Za-z]{2,3} [0-9][0-9:,.\-–]*`)
	haoMarker = regexp.MustCompile(`^[a-z]+[0-9]?$`)
	haoBookID = regexp.MustCompile(`^[A-Za-z0-9]{3}$`)
)

// usfmText makes text safe inside USFM: a backslash would start a marker.
func usfmText(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, `\`, " ")), " ")
}

func writeHaoChapter(w *strings.Builder, number int, content []haoContent, notes []haoFootnote) error {
	byID := map[int]haoFootnote{}
	for _, n := range notes {
		byID[n.NoteID] = n
	}
	fmt.Fprintf(w, "\\c %d\n", number)

	note := func(id int) {
		n, ok := byID[id]
		if !ok {
			return
		}
		caller := "+"
		switch {
		case n.Caller == nil:
			caller = "-"
		case *n.Caller != "" && !strings.ContainsAny(*n.Caller, " \\\n"):
			caller = *n.Caller
		}
		fmt.Fprintf(w, "\\f %s \\ft %s\\f*", caller, usfmText(haoLink.ReplaceAllString(n.Text, "")))
	}
	// inline writes a verse's or subtitle's pieces; poetry lines each start a \q paragraph.
	inline := func(raw json.RawMessage) error {
		var items []haoInline
		if err := json.Unmarshal(raw, &items); err != nil {
			return err
		}
		inPoem := false
		for _, it := range items {
			switch {
			case it.NoteID != nil:
				note(*it.NoteID)
			case it.Heading != nil:
				fmt.Fprintf(w, "\n\\s1 %s\n\\p\n", usfmText(*it.Heading))
				inPoem = false
			case it.LineBreak:
				m := "b"
				if it.Paragraph != "" && haoMarker.MatchString(it.Paragraph) && bible.USFMParagraph(it.Paragraph) {
					m = it.Paragraph
				}
				fmt.Fprintf(w, "\n\\%s\n", m)
				inPoem = false
			default:
				t := usfmText(it.Text)
				if t == "" {
					continue
				}
				switch {
				case it.Poem > 0:
					fmt.Fprintf(w, "\n\\q%d\n", min(it.Poem, 4))
					inPoem = true
				case inPoem:
					w.WriteString("\n\\m\n")
					inPoem = false
				}
				if it.WordsOfJesus {
					fmt.Fprintf(w, "\\wj %s\\wj*", t)
				} else {
					w.WriteString(t)
				}
				w.WriteString(" ")
			}
		}
		return nil
	}

	for _, c := range content {
		switch c.Type {
		case "heading":
			var parts []string
			if err := json.Unmarshal(c.Content, &parts); err != nil {
				return err
			}
			if t := usfmText(strings.Join(parts, " ")); t != "" {
				fmt.Fprintf(w, "\\s1 %s\n", t)
			}
		case "line_break":
			m := "b"
			if c.Paragraph != "" && haoMarker.MatchString(c.Paragraph) && bible.USFMParagraph(c.Paragraph) {
				m = c.Paragraph
			}
			fmt.Fprintf(w, "\\%s\n", m)
		case "hebrew_subtitle":
			w.WriteString("\\d ")
			if err := inline(c.Content); err != nil {
				return err
			}
			w.WriteString("\n")
		case "verse":
			fmt.Fprintf(w, "\\v %d ", c.Number)
			if err := inline(c.Content); err != nil {
				return err
			}
			w.WriteString("\n")
		}
	}
	return nil
}
