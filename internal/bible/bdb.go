package bible

import (
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/verse"
)

// The Open Scriptures Hebrew Lexicon (github.com/openscriptures/HebrewLexicon, CC BY 4.0; Brown, Driver and Briggs'
// own text is public domain) keeps the lexicon in BrownDriverBriggs.xml, entries with ids, and ties those ids to
// words and Strong's numbers in LexicalIndex.xml.

type bdbText struct{ text, markup string }

// ReadBDB reads the two files into lexicon entries: one for each word of the index that has an entry in BDB.
func ReadBDB(index, lexicon io.Reader) ([]Headword, error) {
	entries, err := readBDBEntries(lexicon)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Parts []struct {
			Entries []struct {
				W struct {
					Xlit string `xml:"xlit,attr"`
					Text string `xml:",chardata"`
				} `xml:"w"`
				POS  string `xml:"pos"`
				Def  string `xml:"def"`
				Xref struct {
					BDB    string `xml:"bdb,attr"`
					Strong string `xml:"strong,attr"`
					Aug    string `xml:"aug,attr"`
				} `xml:"xref"`
			} `xml:"entry"`
		} `xml:"part"`
	}
	if err := xml.NewDecoder(index).Decode(&doc); err != nil {
		return nil, err
	}
	var out []Headword
	for _, p := range doc.Parts {
		for _, e := range p.Entries {
			t, ok := entries[e.Xref.BDB]
			if !ok || t.text == "" {
				continue
			}
			h := Headword{Lemma: strings.TrimSpace(e.W.Text), Translit: e.W.Xlit, Morph: e.POS, Gloss: squeeze(e.Def), Text: t.text, Markup: t.markup}
			h.Key = h.Lemma
			if e.Xref.Strong != "" {
				h.Strong = normStrong("H" + e.Xref.Strong + strings.ToUpper(e.Xref.Aug))
				h.Key = h.Strong
			}
			out = append(out, h)
		}
	}
	// The index is not in homonym order: sorted by number and letter, a lookup lists a word's senses as BDB does.
	slices.SortStableFunc(out, func(a, b Headword) int { return strings.Compare(a.Strong, b.Strong) })
	if len(out) == 0 {
		return nil, errors.New("bible: no lexicon entries in the download")
	}
	return out, nil
}

// readBDBEntries turns each <entry> of BrownDriverBriggs.xml into text and markup: a sense starts a paragraph with its
// number, and a verse reference (given in the Hebrew numbering) points at the English-numbered verse. The page marks and
// the editors' status notes are left out.
func readBDBEntries(r io.Reader) (map[string]bdbText, error) {
	d := xml.NewDecoder(r)
	out := map[string]bdbText{}
	var id string
	var text, markup strings.Builder
	write := func(s string) {
		text.WriteString(s)
		markup.WriteString(esc(s))
	}
	open := 0 // references not yet closed
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "entry":
				id = attrs(t)["id"]
				text.Reset()
				markup.Reset()
			case "status", "page":
				if err := d.Skip(); err != nil {
					return nil, err
				}
			case "sense":
				if markup.Len() > 0 {
					markup.WriteString("<p/>")
					text.WriteString(" ")
				}
				if n := attrs(t)["n"]; n != "" {
					write(n + ". ")
				}
			case "ref":
				markup.WriteString("<r" + attr("o", englishRef(attrs(t)["r"])) + ">")
				open++
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "ref":
				markup.WriteString("</r>")
				open--
			case "entry":
				out[id] = bdbText{squeeze(text.String()), squeeze(markup.String())}
				id = ""
			}
		case xml.CharData:
			if id != "" {
				write(string(t))
			}
		}
	}
}

// englishRef gives the English-numbered OSIS id of the first verse of a Hebrew-numbered reference, or "".
func englishRef(ref string) string {
	first, _, _ := strings.Cut(ref, "-")
	id, err := osisVerse(first)
	if err != nil {
		return ""
	}
	if e, err := verse.Convert(id, verse.Hebrew, verse.English); err == nil {
		id = e
	}
	return id.OSIS()
}
