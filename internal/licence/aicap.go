package licence

import (
	"fmt"
	"strconv"
)

// The rolling cap on how much of a work may go to online AI models (T118, ADR 0029).
const (
	DefaultAICapPercent = 5.0 // of the work
	DefaultAICapDays    = 30  // in any stretch of this many days
	maxAICapDays        = 365
)

// AICapped reports whether the work's text counts against the cap: a Free to read or Personal copy
// work, or any work whose licence limits printing or exporting. Free to use and Open, with credit
// work has none.
func (l Licence) AICapped() bool {
	k := l.Kind()
	return k == KindRead || k == KindPersonal || l.Print != nil || l.Export != nil
}

// AICap is the cap that holds: the percentage of the work, and the days it is counted over. The
// person may lower the percentage or lengthen the days at any time; a looser one holds only for
// their own work or with the rights holder's permission (AICapConfirmed). The percentage is never
// above the licence's own export percentage.
func (l Licence) AICap() (percent float64, days int) {
	percent, days = DefaultAICapPercent, DefaultAICapDays
	loosen := l.Type == OwnWork || l.AICapConfirmed != ""
	if p := l.AICapPercent; p > 0 && p <= 100 && (p < percent || loosen) {
		percent = p
	}
	if d := l.AICapDays; d > 0 && d <= maxAICapDays && (d > days || loosen) {
		days = d
	}
	if e := l.Export; e != nil && e.Percent > 0 && e.Percent < percent {
		percent = e.Percent
	}
	return percent, days
}

// WithAICap returns the licence with the person's cap (a zero value leaves that part as it is). A cap
// that sends no more than the one now holding can always be set. A looser one is accepted for the
// person's own work, or when they confirm permission from the rights holder; that is recorded with
// its date (today, as 2006-01-02).
func (l Licence) WithAICap(percent float64, days int, permission bool, today string) (Licence, error) {
	if percent < 0 || percent > 100 || days < 0 || days > maxAICapDays {
		return l, fmt.Errorf("licence: the cap is a percentage up to 100 over 1 to %d days", maxAICapDays)
	}
	curP, curD := l.AICap()
	if percent == 0 {
		percent = curP
	}
	if days == 0 {
		days = curD
	}
	if percent > curP || days < curD {
		if l.Type != OwnWork && !permission {
			return l, fmt.Errorf("licence: the cap is %s%% in %d days; to allow more than that, confirm you have permission from the rights holder", FormatPercent(curP), curD)
		}
		l.AICapConfirmed = today
	}
	l.AICapPercent, l.AICapDays = percent, days
	return l, nil
}

// FormatPercent writes a percentage without a trailing ".0".
func FormatPercent(p float64) string { return strconv.FormatFloat(p, 'f', -1, 64) }
