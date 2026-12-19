package assistant

import (
	"context"
	"fmt"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/licence"
	"github.com/Perlsowisdom/glossa/internal/reader"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// NewGate is the gate for one route to a model. A model on this computer is never capped or counted; for an online one,
// the counts live in library.db so that every route (the assistant, the MCP server, the local API, plugins) adds to the same total.
func NewGate(local bool, run Runner, env *command.Env) Gate {
	g := Gate{Local: local}
	if !local && env != nil && env.Store != nil {
		g.Usage = storeUsage{st: env.Store, run: run}
	}
	return g
}

// storeUsage counts in library.db. Sizes come from the work itself, once, and are kept.
type storeUsage struct {
	st  *store.Store
	run Runner
}

func (u storeUsage) Size(ctx context.Context, ref Ref) int {
	if n, ok, err := u.st.WorkSize(ctx, ref.Kind, ref.ID); err == nil && ok {
		return n
	}
	n := u.measure(ctx, ref)
	if n > 0 {
		_ = u.st.PutWorkSize(ctx, ref.Kind, ref.ID, n)
	}
	return n
}

// measure is a Bible or reference work's text in characters, or a library book's length as the reader counts it.
func (u storeUsage) measure(ctx context.Context, ref Ref) int {
	if u.run == nil {
		return 0
	}
	if ref.Kind == "module" {
		var r struct {
			Chars int `json:"chars"`
		}
		if u.run(ctx, "bible.text_size", map[string]any{"module": ref.ID}, &r) != nil {
			return 0
		}
		return r.Chars
	}
	var r struct {
		TotalPages int `json:"total_pages"`
	}
	if u.run(ctx, "book.excerpt", map[string]any{"item_id": ref.ID}, &r) != nil {
		return 0
	}
	return r.TotalPages * reader.CharsPerPage
}

func (u storeUsage) Reserve(ctx context.Context, ref Ref, since, now time.Time, capChars, want int, all bool) (Grant, error) {
	g, err := u.st.ReserveAISend(ctx, ref.Kind, ref.ID, since.UnixMilli(), now.UnixMilli(), capChars, want, all)
	out := Grant{Granted: g.Granted}
	if g.Oldest > 0 {
		out.Oldest = time.UnixMilli(g.Oldest)
	}
	return out, err
}

// ---- assistant.ai_usage ----

// UsageParams names a work for assistant.ai_usage.
type UsageParams struct {
	Kind string `json:"kind" required:"true" enum:"book,module" desc:"book for a library item, module for a Bible or reference work"`
	ID   string `json:"id" required:"true" desc:"The library item's or module's id"`
}

// UsageResult is how much of a work went to online models lately.
type UsageResult struct {
	Capped      bool    `json:"capped" desc:"False for a work with no cap (Free to use, Open with credit, no limits)"`
	Line        string  `json:"line,omitempty" desc:"For the licence details, such as: AI: 2% of 5% used in the last 30 days"`
	UsedChars   int     `json:"used_chars"`
	SizeChars   int     `json:"size_chars" desc:"The work's text in characters; 0 when not known (then the cap is 20 pages)"`
	CapChars    int     `json:"cap_chars"`
	UsedPercent float64 `json:"used_percent"`
	CapPercent  float64 `json:"cap_percent"`
	Days        int     `json:"days"`
	FreesOn     string  `json:"frees_on,omitempty" desc:"The date (YYYY-MM-DD) the oldest send leaves the window, when any is in it"`
}

func (s *service) aiUsage(ctx context.Context, env *command.Env, p UsageParams) (UsageResult, error) {
	d := &Deps{Run: RegistryRunner(s.reg, env)}
	var l licence.Licence
	switch p.Kind {
	case "book":
		it, _, err := d.itemLicence(ctx, p.ID)
		if err != nil {
			return UsageResult{}, err
		}
		l = it
	case "module":
		ms, err := d.modules(ctx, "all")
		if err != nil {
			return UsageResult{}, err
		}
		found := false
		for _, m := range ms {
			if m.ID == p.ID {
				l, found = m.Licence, true
			}
		}
		if !found {
			return UsageResult{}, command.Errorf("not_found", "no module %q", p.ID)
		}
	default:
		return UsageResult{}, command.Errorf("bad_params", "kind is book or module")
	}
	if !l.AICapped() {
		return UsageResult{}, nil
	}
	u := storeUsage{st: env.Store, run: d.Run}
	ref := Ref{p.Kind, p.ID}
	size := u.Size(ctx, ref)
	pc, days := l.AICap()
	res := UsageResult{Capped: true, SizeChars: size, CapChars: CapChars(l, size), CapPercent: pc, Days: days}
	used, oldest, err := env.Store.AISent(ctx, ref.Kind, ref.ID, time.Now().AddDate(0, 0, -days).UnixMilli())
	if err != nil {
		return res, err
	}
	res.UsedChars = used
	if size > 0 {
		res.UsedPercent = float64(int(float64(used)/float64(size)*1000+0.5)) / 10
	} else if res.CapChars > 0 {
		res.UsedPercent = float64(int(float64(used)/float64(res.CapChars)*pc*10+0.5)) / 10
	}
	if oldest > 0 {
		res.FreesOn = time.UnixMilli(oldest).AddDate(0, 0, days).Format("2006-01-02")
	}
	res.Line = fmt.Sprintf("AI: %s%% of %s%% used in the last %d days", licence.FormatPercent(res.UsedPercent), licence.FormatPercent(pc), days)
	return res, nil
}
