// Package annotations turns Glossa highlights into the Readium Annotations format and back (ADR 0018). The
// copy of the format it follows is recorded in docs/sources/readium-annotations.md. It knows nothing about the
// library or the database: it works on the file's JSON, on plain text, and on small values the caller fills in.
//
// A file passes through unchanged where Glossa has nothing to say about it: every object keeps the fields and
// selectors it does not know (Extra), and they are written back out.
package annotations

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// MediaType and Extension are what the format names for a file of annotations.
const (
	MediaType = "application/rd-annotations+json"
	Extension = ".annotation"
	Context   = "http://www.w3.org/ns/anno.jsonld"
)

// Extra holds the fields of an object that this package does not know.
type Extra map[string]json.RawMessage

func decode(data []byte, into any, known ...string) (Extra, error) {
	if err := json.Unmarshal(data, into); err != nil {
		return nil, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	for _, k := range known {
		delete(all, k)
	}
	if len(all) == 0 {
		return nil, nil
	}
	return all, nil
}

func encode(v any, extra Extra) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil || len(extra) == 0 {
		return b, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	for k, x := range extra {
		if _, ok := m[k]; !ok {
			m[k] = x
		}
	}
	return json.Marshal(m)
}

// Set is an AnnotationSet: the file.
type Set struct {
	Context   json.RawMessage `json:"@context,omitempty"`
	ID        string          `json:"id,omitempty"`
	Type      string          `json:"type"`
	Generator json.RawMessage `json:"generator,omitempty"`
	Generated string          `json:"generated,omitempty"`
	Title     string          `json:"title,omitempty"`
	About     About           `json:"about"`
	Items     []Annotation    `json:"items"`
	Extra     Extra           `json:"-"`
}

type setAlias Set

var setKnown = []string{"@context", "id", "type", "generator", "generated", "title", "about", "items"}

func (s *Set) UnmarshalJSON(data []byte) error {
	var a setAlias
	x, err := decode(data, &a, setKnown...)
	if err != nil {
		return err
	}
	*s = Set(a)
	s.Extra = x
	return nil
}

func (s Set) MarshalJSON() ([]byte, error) {
	if s.Items == nil {
		s.Items = []Annotation{}
	}
	return encode(setAlias(s), s.Extra)
}

// About is what a set says about the publication it is for, in Dublin Core terms.
type About struct {
	Identifier []string `json:"dc:identifier,omitempty"`
	Title      string   `json:"dc:title,omitempty"`
	Format     string   `json:"dc:format,omitempty"`
	Publisher  string   `json:"dc:publisher,omitempty"`
	Creator    []string `json:"dc:creator,omitempty"`
	Date       string   `json:"dc:date,omitempty"`
	Extra      Extra    `json:"-"`
}

type aboutAlias About

var aboutKnown = []string{"dc:identifier", "dc:title", "dc:format", "dc:publisher", "dc:creator", "dc:date"}

func (a *About) UnmarshalJSON(data []byte) error {
	// Other apps write a single string where the format says an array, and a number for the year.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for _, k := range []string{"dc:identifier", "dc:creator"} {
		if v, ok := raw[k]; ok && len(v) > 0 && v[0] == '"' {
			raw[k] = json.RawMessage("[" + string(v) + "]")
		}
	}
	if v, ok := raw["dc:date"]; ok && len(v) > 0 && v[0] != '"' {
		raw["dc:date"] = json.RawMessage(`"` + strings.Trim(string(v), `"`) + `"`)
	}
	fixed, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	var al aboutAlias
	x, err := decode(fixed, &al, aboutKnown...)
	if err != nil {
		return err
	}
	*a = About(al)
	a.Extra = x
	return nil
}

func (a About) MarshalJSON() ([]byte, error) { return encode(aboutAlias(a), a.Extra) }

// Annotation is one highlight, note or bookmark.
type Annotation struct {
	Context    json.RawMessage `json:"@context,omitempty"`
	ID         string          `json:"id,omitempty"`
	Type       string          `json:"type"`
	Motivation string          `json:"motivation,omitempty"`
	Created    string          `json:"created,omitempty"`
	Modified   string          `json:"modified,omitempty"`
	Creator    json.RawMessage `json:"creator,omitempty"`
	Target     Target          `json:"target"`
	Body       *Body           `json:"body,omitempty"`
	Extra      Extra           `json:"-"`
}

type annAlias Annotation

var annKnown = []string{"@context", "id", "type", "motivation", "created", "modified", "creator", "target", "body"}

func (a *Annotation) UnmarshalJSON(data []byte) error {
	var al annAlias
	x, err := decode(data, &al, annKnown...)
	if err != nil {
		return err
	}
	*a = Annotation(al)
	a.Extra = x
	return nil
}

func (a Annotation) MarshalJSON() ([]byte, error) { return encode(annAlias(a), a.Extra) }

// Target says which part of which resource of the publication is annotated.
type Target struct {
	Source   string     `json:"source,omitempty"`
	Selector []Selector `json:"selector,omitempty"`
	Meta     *Meta      `json:"meta,omitempty"`
	Extra    Extra      `json:"-"`
}

type targetAlias Target

func (t *Target) UnmarshalJSON(data []byte) error {
	var al targetAlias
	x, err := decode(data, &al, "source", "selector", "meta")
	if err != nil {
		return err
	}
	*t = Target(al)
	t.Extra = x
	return nil
}

func (t Target) MarshalJSON() ([]byte, error) { return encode(targetAlias(t), t.Extra) }

// Meta helps place an annotation and show where it is.
type Meta struct {
	Headings []Heading `json:"headings,omitempty"`
	Page     string    `json:"page,omitempty"`
	Extra    Extra     `json:"-"`
}

type metaAlias Meta

func (m *Meta) UnmarshalJSON(data []byte) error {
	// "page" is a string in the format; some apps write a number.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if v, ok := raw["page"]; ok && len(v) > 0 && v[0] != '"' {
		raw["page"] = json.RawMessage(`"` + strings.Trim(string(v), `"`) + `"`)
	}
	fixed, _ := json.Marshal(raw)
	var al metaAlias
	x, err := decode(fixed, &al, "headings", "page")
	if err != nil {
		return err
	}
	*m = Meta(al)
	m.Extra = x
	return nil
}

func (m Meta) MarshalJSON() ([]byte, error) { return encode(metaAlias(m), m.Extra) }

// Heading is one ancestor heading of the annotation.
type Heading struct {
	Level int    `json:"level,omitempty"`
	Txt   string `json:"txt,omitempty"`
}

// Body is the note and the look of an annotation.
type Body struct {
	Type          string   `json:"type,omitempty"`
	Value         string   `json:"value"`
	Format        string   `json:"format,omitempty"`
	Color         string   `json:"color,omitempty"`
	Highlight     string   `json:"highlight,omitempty"`
	Language      string   `json:"language,omitempty"`
	TextDirection string   `json:"textDirection,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	Extra         Extra    `json:"-"`
}

type bodyAlias Body

var bodyKnown = []string{"type", "value", "format", "color", "highlight", "language", "textDirection", "tags"}

func (b *Body) UnmarshalJSON(data []byte) error {
	var al bodyAlias
	x, err := decode(data, &al, bodyKnown...)
	if err != nil {
		return err
	}
	*b = Body(al)
	b.Extra = x
	return nil
}

func (b Body) MarshalJSON() ([]byte, error) { return encode(bodyAlias(b), b.Extra) }

// Selector is one selector. It is kept as the file has it, so selectors of kinds Glossa does not know, and
// the fields of the ones it does, pass through.
type Selector map[string]json.RawMessage

// Selector types.
const (
	TextQuote   = "TextQuoteSelector"
	CFI         = "EPUBCFISelector"
	Fragment    = "FragmentSelector"
	Progression = "ProgressionSelector"
	Spatial     = "SpatialSelector"
	Verse       = "glossa:VerseSelector"
	// Chapter and Page are Glossa's own places for what other reading apps keep (T68a, ADR 0017 addendum): an EPUB highlight's
	// chapter by number and by UTF-16 offsets into the chapter's text, and a PDF highlight's page by number and corners.
	Chapter = "glossa:ChapterSelector"
	Page    = "glossa:PageSelector"
)

// NewSelector makes a selector from a type and key/value pairs.
func NewSelector(typ string, kv ...any) Selector {
	s := Selector{}
	s.set("type", typ)
	for i := 0; i+1 < len(kv); i += 2 {
		s.set(kv[i].(string), kv[i+1])
	}
	return s
}

func (s Selector) set(key string, v any) {
	b, _ := json.Marshal(v)
	s[key] = b
}

// Type is the selector's type.
func (s Selector) Type() string { return s.Str("type") }

// Str reads a string field ("" when it is missing or not a string).
func (s Selector) Str(key string) string {
	var v string
	if raw, ok := s[key]; ok {
		_ = json.Unmarshal(raw, &v)
	}
	return v
}

// Num reads a number field.
func (s Selector) Num(key string) (float64, bool) {
	var v float64
	raw, ok := s[key]
	if !ok || json.Unmarshal(raw, &v) != nil {
		return 0, false
	}
	return v, true
}

// Parse reads a file. It accepts only an AnnotationSet, the file format.
func Parse(data []byte) (Set, error) {
	var s Set
	if err := json.Unmarshal(data, &s); err != nil {
		return Set{}, fmt.Errorf("that is not an annotation file: %v", err)
	}
	if s.Type != "AnnotationSet" {
		return Set{}, errors.New("that is not an annotation file (it is not an AnnotationSet)")
	}
	return s, nil
}

// ParseAny reads what a plugin hands over: a whole AnnotationSet, one Annotation, or a list of annotations.
// The set's about is empty for the last two.
func ParseAny(data []byte) (Set, error) {
	trimmed := strings.TrimSpace(string(data))
	switch {
	case strings.HasPrefix(trimmed, "["):
		var items []Annotation
		if err := json.Unmarshal(data, &items); err != nil {
			return Set{}, fmt.Errorf("those are not annotations: %v", err)
		}
		return Set{Type: "AnnotationSet", Items: items}, nil
	case strings.HasPrefix(trimmed, "{"):
		var probe struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(data, &probe); err != nil {
			return Set{}, fmt.Errorf("that is not an annotation: %v", err)
		}
		if probe.Type == "Annotation" {
			var a Annotation
			if err := json.Unmarshal(data, &a); err != nil {
				return Set{}, fmt.Errorf("that is not an annotation: %v", err)
			}
			return Set{Type: "AnnotationSet", Items: []Annotation{a}}, nil
		}
		return Parse(data)
	}
	return Set{}, errors.New("give an annotation file, an annotation, or a list of annotations")
}
