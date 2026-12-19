package assistant

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/Perlsowisdom/glossa/internal/licence"
	"github.com/Perlsowisdom/glossa/internal/reader"
)

// The rolling cap (T118, ADR 0029): how much of a work may go to online models in a stretch of days.

// UnknownSizeCap is the cap, in characters, of a work whose size is not known: 20 pages.
const UnknownSizeCap = 20 * reader.CharsPerPage

// Ref names a work whose sends are counted: Kind is "book" (a library item) or "module" (a Bible or reference work).
type Ref struct{ Kind, ID string }

func BookRef(id string) Ref   { return Ref{"book", id} }
func ModuleRef(id string) Ref { return Ref{"module", id} }

// Grant is what Usage.Reserve allowed.
type Grant struct {
	Granted int       // characters recorded as sent
	Oldest  time.Time // the oldest send still in the window; zero when there is none
}

// Usage keeps the counts. The real one is in library.db (storeUsage) so that the MCP server, which runs in its own process, shares them.
type Usage interface {
	// Size is the work's text in characters, or 0 when it is not known.
	Size(ctx context.Context, ref Ref) int
	// Reserve records up to want characters as sent, as far as the window since holds at most capChars in all; with all, want or nothing.
	Reserve(ctx context.Context, ref Ref, since, now time.Time, capChars, want int, all bool) (Grant, error)
}

func (g Gate) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// CapChars is the cap in characters of a work of size characters (0: not known).
func CapChars(l licence.Licence, size int) int {
	if size <= 0 {
		return UnknownSizeCap
	}
	p, _ := l.AICap()
	return int(float64(size) * p / 100)
}

// active says whether the cap applies to text the gate is about to send.
func (g Gate) active(l licence.Licence) bool {
	return !g.Local && g.Usage != nil && l.AICapped()
}

// counted applies the cap to text the other rules let through.
func (g Gate) counted(ref Ref, name string, l licence.Licence, out Gated) Gated {
	if !g.active(l) || out.Refused || out.Text == "" {
		return out
	}
	if ref.ID == "" {
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: %s could not be matched to its share for online AI models.", name)}
	}
	ctx := context.Background()
	capChars, days, now := CapChars(l, g.Usage.Size(ctx, ref)), capDays(l), g.now()
	want := utf8.RuneCountInString(out.Text)
	gr, err := g.Usage.Reserve(ctx, ref, now.AddDate(0, 0, -days), now, capChars, want, false)
	switch {
	case err != nil:
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the share of %s for online AI models could not be checked.", name)}
	case gr.Granted >= want:
		return out
	case gr.Granted <= 0:
		return Gated{Refused: true, Notice: usedUp(name, l, gr, days)}
	}
	out.Text, out.Shortened = cut(out.Text, gr.Granted), true
	out.Notice = joinNotice(out.Notice, "Shortened to the part of "+name+"'s share for online AI models that is left. "+freesUp(gr, days)+".")
	return out
}

// countedFile counts a whole file that is about to leave the computer: it goes only if the work's whole size fits the cap.
func (g Gate) countedFile(ref Ref, title string, l licence.Licence) Gated {
	if g.Usage == nil || !l.AICapped() {
		return Gated{}
	}
	if ref.ID == "" {
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: %q could not be matched to its share for online AI models.", title)}
	}
	ctx := context.Background()
	size := g.Usage.Size(ctx, ref)
	capChars, days, now := CapChars(l, size), capDays(l), g.now()
	p, _ := l.AICap()
	if size <= 0 || size > capChars {
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the whole file of %q is more than the share of it (%s%%) that may go to online AI models.", title, licence.FormatPercent(p))}
	}
	gr, err := g.Usage.Reserve(ctx, ref, now.AddDate(0, 0, -days), now, capChars, size, true)
	switch {
	case err != nil:
		return Gated{Refused: true, Notice: fmt.Sprintf("Not sent: the share of %q for online AI models could not be checked.", title)}
	case gr.Granted < size:
		return Gated{Refused: true, Notice: usedUp(title, l, gr, days)}
	}
	return Gated{}
}

func capDays(l licence.Licence) int { _, d := l.AICap(); return d }

func usedUp(name string, l licence.Licence, gr Grant, days int) string {
	p, _ := l.AICap()
	period := "this month's share"
	if days != 30 {
		period = fmt.Sprintf("the share for %d days", days)
	}
	return fmt.Sprintf("Not sent: %s of %s for online AI models (%s%%) is used up. %s, or use a model on this computer.", period, name, licence.FormatPercent(p), freesUp(gr, days))
}

// freesUp says when the oldest send leaves the window.
func freesUp(gr Grant, days int) string {
	if gr.Oldest.IsZero() {
		return "It frees up later"
	}
	return "It frees up from " + gr.Oldest.AddDate(0, 0, days).Format("2 January")
}

func joinNotice(a, b string) string {
	if a == "" {
		return b
	}
	return a + " " + b
}

// Probe is the gate for asking only whether a work would be refused outright, before its text is read: nothing it
// lets through is counted.
func (g Gate) Probe() Gate { g.Usage = nil; return g }
