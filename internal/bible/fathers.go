package bible

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The Church Fathers commentary (github.com/narski00/bible-commentaries, from the Historical Christian Faith
// database) is a SWORD commentary whose entries hold several excerpts, each a record separator, a JSON header and the
// excerpt. The header is turned into a readable line, so each excerpt says who wrote it and where. Machine
// translations are left out, because a reader cannot cite them.

const excerptMark = "\x1e"

// latestFreeYear is the newest translation kept: later ones may still be in copyright, whatever the package says.
const latestFreeYear = 1930

type excerptHead struct {
	Author      string          `json:"a"`
	About       string          `json:"ax"`
	Year        int             `json:"y"`
	Source      string          `json:"src"`
	AI          bool            `json:"mt"`
	Translation *int            `json:"q"`  // a row of the package's table of translators
	EndVerse    int             `json:"v2"` // where the passage commented on ends, when after this verse
	EndChapter  int             `json:"c2"`
	Pointer     json.RawMessage `json:"p"` // a note filed under an earlier chapter
}

// translators reads the package's table of [translator, year, edition] and says which rows to keep: those dated to
// latestFreeYear or before, and undated volumes of a printed series (the Ante-Nicene and Nicene Fathers).
func translators(dir string) ([]bool, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "works.json"))
	if err != nil {
		return nil, fmt.Errorf("bible: the commentary lists no translators: %w", err)
	}
	var works struct {
		Rows [][]string `json:"tr"`
	}
	if err := json.Unmarshal(raw, &works); err != nil {
		return nil, fmt.Errorf("bible: the commentary's list of translators: %w", err)
	}
	keep := make([]bool, len(works.Rows))
	for i, r := range works.Rows {
		if len(r) < 3 {
			continue
		}
		year, edition := r[1], r[2]
		if len(year) < 4 {
			keep[i] = year == "" && strings.Contains(edition, "Nicene")
			continue
		}
		n, err := strconv.Atoi(year[:4])
		keep[i] = err == nil && n <= latestFreeYear
	}
	return keep, nil
}

// labelExcerpts rewrites an entry's excerpt records as ThML, leaving out machine translations and those that keep does
// not allow; an entry without records is returned as it is, and one with nothing left is empty. keep nil allows every
// translation by a person.
func labelExcerpts(entry string, keep []bool) string {
	if !strings.Contains(entry, excerptMark) {
		return entry
	}
	parts := strings.Split(entry, excerptMark)
	var b strings.Builder
	b.WriteString(parts[0])
	for _, p := range parts[1:] {
		var head excerptHead
		d := json.NewDecoder(strings.NewReader(p))
		if err := d.Decode(&head); err != nil || head.Pointer != nil || head.AI {
			continue
		}
		if q := head.Translation; keep != nil && q != nil && (*q < 0 || *q >= len(keep) || !keep[*q]) {
			continue
		}
		line := []string{head.Author}
		if head.About != "" {
			line[0] += " " + head.About
		}
		if head.Year > 0 && head.Year < 9999 {
			line = append(line, "AD "+strconv.Itoa(head.Year))
		}
		if head.Source != "" {
			line = append(line, head.Source)
		}
		said := strings.Join(line, ", ")
		switch {
		case head.EndChapter > 0:
			said += fmt.Sprintf(" (to %d:%d)", head.EndChapter, head.EndVerse)
		case head.EndVerse > 0:
			said += fmt.Sprintf(" (to verse %d)", head.EndVerse)
		}
		b.WriteString("<p><b>" + html.EscapeString(said) + "</b></p><p>" + p[d.InputOffset():] + "</p>")
	}
	return b.String()
}
