package bible

import (
	"encoding/json"
	"html"
	"strconv"
	"strings"
)

// The Church Fathers commentary (github.com/narski00/bible-commentaries, from the Historical Christian Faith
// database) is a SWORD commentary whose entries hold several excerpts, each a record separator, a JSON header and the
// excerpt. The header is turned into a readable line, so each excerpt says who wrote it, where, and whether it is a
// machine translation.

const excerptMark = "\x1e"

type excerptHead struct {
	Author string `json:"a"`
	About  string `json:"ax"`
	Year   int    `json:"y"`
	Source string `json:"src"`
	AI     bool   `json:"mt"`
}

// labelExcerpts rewrites an entry's excerpt records as ThML; other entries are returned as they are.
func labelExcerpts(entry string) string {
	if !strings.Contains(entry, excerptMark) {
		return entry
	}
	parts := strings.Split(entry, excerptMark)
	var b strings.Builder
	b.WriteString(parts[0])
	for _, p := range parts[1:] {
		var head excerptHead
		d := json.NewDecoder(strings.NewReader(p))
		if err := d.Decode(&head); err != nil {
			b.WriteString(p)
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
		if head.AI {
			said += " [AI translation]"
		}
		b.WriteString("<p><b>" + html.EscapeString(said) + "</b></p><p>" + p[d.InputOffset():] + "</p>")
	}
	return b.String()
}
