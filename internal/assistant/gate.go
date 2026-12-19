package assistant

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Perlsowisdom/glossa/internal/licence"
	"github.com/Perlsowisdom/glossa/internal/reader"
)

// Gate decides how much of a work's text may reach the model. Every tool that returns text from
// a Bible, a reference work or a library book passes it through here. The rules are those for
// quoting into a note (document.quote): open text goes freely, limited text only up to its quoting
// limit, and a work whose licence forbids keeping a copy not at all. On top of that, the text of a
// personal copy of a library book goes only to a model on this computer. Last, the licence's own AI
// rule (licence.Licence.AI, ai_use) holds: text whose licence says "none" never goes to a model, and
// text marked "local" goes only to a model on this computer. The rule only ever adds a refusal to
// the above, except for a personal copy whose person confirmed permission from the rights holder.
//
// Last comes the rolling cap (aicap.go): for text that goes to an online model, from a work whose licence
// is capped, the characters sent in the last days may not pass the cap. The cap only ever shortens or
// refuses text the rules above let through. The callers name the work (WorkOf, BookOf, FileOf) so its
// sends can be counted; a gate with a Usage refuses a capped work it was not told the name of.
type Gate struct {
	Local bool // the provider runs on this computer

	Usage Usage            // the counts of what went to online models; nil counts nothing (tests, a local model)
	Now   func() time.Time // the clock for the window; time.Now when nil
}

// Gated is text after the gate.
type Gated struct {
	Text      string `json:"text"`
	Shortened bool   `json:"shortened,omitempty"`
	Refused   bool   `json:"refused,omitempty"`
	Notice    string `json:"notice,omitempty" desc:"What the gate did, in words, for the model and the person"`
}

// QuoteLimit is the most characters of a work one result may hold, or 0 for no limit; the same
// measure document.quote uses.
func QuoteLimit(l licence.Licence) int {
	if l.Export == nil {
		return 0
	}
	if l.Export.Pages > 0 {
		return l.Export.Pages * reader.CharsPerPage
	}
	return reader.CharsPerPage
}

// Work gates the text of a Bible or reference work.
func (g Gate) Work(name string, l licence.Licence, text string) Gated {
	return g.WorkOf(Ref{}, name, l, text)
}

// WorkOf is Work for the work named by ref, so that what it sends counts towards its cap.
func (g Gate) WorkOf(ref Ref, name string, l licence.Licence, text string) Gated {
	if !l.Store {
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the licence of %s does not allow keeping a copy of its text.", name)}
	}
	// Bibles and reference works were never held back as personal copies, so only a rule the licence states counts.
	if g, refused := g.aiRefusal(name, l, l.AIStated()); refused {
		return g
	}
	return g.counted(ref, name, l, limit(name, l, text))
}

// Book gates the text of a library book.
func (g Gate) Book(title string, l licence.Licence, text string) Gated {
	return g.BookOf(Ref{}, title, l, text)
}

// BookOf is Book for the book named by ref, so that what it sends counts towards its cap.
func (g Gate) BookOf(ref Ref, title string, l licence.Licence, text string) Gated {
	ai := l.AI()
	if Personal(l) && !g.Local && ai != licence.AIAllowed { // allowed only when the person confirmed permission (AI)
		if ai == licence.AINone {
			return g.noAI(title, l)
		}
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: %q is a personal copy, and its text goes only to a model on this computer.", title)}
	}
	if !l.Store {
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the licence of %q does not allow keeping a copy of its text.", title)}
	}
	if g, refused := g.aiRefusal(title, l, ai); refused {
		return g
	}
	return g.counted(ref, title, l, limit(title, l, text))
}

// File gates a whole book file that would leave the computer (a plugin sending it to an online service). It is stricter than Book, because
// the whole work goes, not a quotation: a personal copy never goes (there is no local exception, the file is leaving), nothing goes whose
// licence does not allow keeping a copy, and nothing goes whose licence does not allow giving copies to others. There is no quoting limit
// that could make a whole file acceptable, so a work with an export limit is refused too.
func (g Gate) File(title string, l licence.Licence) Gated {
	return g.FileOf(Ref{}, title, l)
}

// FileOf is File for the book named by ref, so that the file counts towards its cap.
func (g Gate) FileOf(ref Ref, title string, l licence.Licence) Gated {
	if Personal(l) {
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: %q is a personal copy, and its file stays on this computer.", title)}
	}
	if !l.Store {
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the licence of %q does not allow keeping a copy of it.", title)}
	}
	if !l.Share {
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the licence of %q does not allow giving copies to others.", title)}
	}
	if l.Export != nil {
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the licence of %q limits how much of it may be copied out, so the whole file may not go.", title)}
	}
	// The file leaves the computer, so a rule that keeps text off models or on this computer keeps the file here.
	if r := l.AI(); r != licence.AIAllowed {
		if r == licence.AINone {
			return g.noAI(title, l)
		}
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the licence of %q allows its text only on a model on this computer, and its file stays on this computer.%s", title, quoted(l))}
	}
	return g.countedFile(ref, title, l)
}

// aiRefusal applies a licence's AI rule: none refuses everything, local refuses a model that is not on this computer.
func (g Gate) aiRefusal(name string, l licence.Licence, rule licence.AIUse) (Gated, bool) {
	switch {
	case rule == licence.AINone:
		return g.noAI(name, l), true
	case rule == licence.AILocal && !g.Local:
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the licence of %s allows its text only on a model on this computer.%s", name, quoted(l))}, true
	}
	return Gated{}, false
}

func (Gate) noAI(name string, l licence.Licence) Gated {
	return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the licence of %s does not allow its text to go to an AI model.%s", name, quoted(l))}
}

// quoted adds the words of the licence about AI, when it has any.
func quoted(l licence.Licence) string {
	if l.AIWords == "" {
		return ""
	}
	return fmt.Sprintf(" It says: %q", l.AIWords)
}

// Personal reports whether a licence makes a work a personal copy (unknown licences count).
func Personal(l licence.Licence) bool { return l.Kind() == licence.KindPersonal }

func limit(name string, l licence.Licence, text string) Gated {
	max := QuoteLimit(l)
	if max == 0 || utf8.RuneCountInString(text) <= max {
		return Gated{Text: text}
	}
	return Gated{Text: cut(text, max), Shortened: true,
		Notice: fmt.Sprintf("Shortened to about %d characters, the quoting limit of %s's licence. Ask for fewer verses or a smaller part to read more.", max, name)}
}

// cut keeps at most max characters, ending at a word break when one is near.
func cut(s string, max int) string {
	n := 0
	for i := range s {
		if n == max {
			out := s[:i]
			if j := strings.LastIndexAny(out, " \n"); j > len(out)*3/4 {
				out = out[:j]
			}
			return strings.TrimRight(out, " \n") + " …"
		}
		n++
	}
	return s
}

// Budget shortens text the gate has already passed, such as a long note, so one result cannot
// fill the model's context.
func Budget(text string, max int) (string, bool) {
	if utf8.RuneCountInString(text) <= max {
		return text, false
	}
	return cut(text, max), true
}
