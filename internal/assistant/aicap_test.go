package assistant

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/licence"
)

type fakeUsage struct {
	size int
	sent []struct {
		at time.Time
		n  int
	}
}

func (f *fakeUsage) Size(context.Context, Ref) int { return f.size }
func (f *fakeUsage) Reserve(_ context.Context, _ Ref, since, now time.Time, capChars, want int, all bool) (Grant, error) {
	used, oldest := 0, time.Time{}
	for _, s := range f.sent {
		if !s.at.Before(since) {
			used += s.n
			if oldest.IsZero() || s.at.Before(oldest) {
				oldest = s.at
			}
		}
	}
	g := min(want, max(0, capChars-used))
	if all && g < want {
		g = 0
	}
	if g > 0 {
		f.sent = append(f.sent, struct {
			at time.Time
			n  int
		}{now, g})
		if oldest.IsZero() {
			oldest = now
		}
	}
	return Grant{Granted: g, Oldest: oldest}, nil
}

func TestCapCutsThenRefusesThenFreesUp(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	f := &fakeUsage{size: 2000} // 5% = 100 characters
	g := Gate{Usage: f, Now: func() time.Time { return now }}
	l := lic(t, licence.PublicDomain)
	l.Type, l.SPDX = licence.CreativeCommons, "CC-BY-ND-4.0" // Free to read: capped
	l.Print, l.Export = nil, nil
	text := strings.Repeat("a", 60)
	ref := BookRef("b1")
	if o := g.BookOf(ref, "T", l, text); o.Refused || o.Shortened {
		t.Fatalf("first send: %+v", o)
	}
	if o := g.BookOf(ref, "T", l, text); o.Refused || !o.Shortened || !strings.HasPrefix(o.Text, strings.Repeat("a", 40)) || strings.HasPrefix(o.Text, strings.Repeat("a", 41)) {
		t.Fatalf("second send should be cut to 40: %+v", o)
	}
	o := g.BookOf(ref, "T", l, text)
	if !o.Refused || !strings.Contains(o.Notice, "frees up from 19 January") {
		t.Fatalf("third send: %+v", o)
	}
	now = now.AddDate(0, 0, 31)
	if o := g.BookOf(ref, "T", l, text); o.Refused {
		t.Fatalf("the window did not roll: %+v", o)
	}
}

func TestCapNeverAppliesToLocalOrUncapped(t *testing.T) {
	f := &fakeUsage{size: 10}
	capped := lic(t, licence.PersonalPurchase)
	if o := (Gate{Local: true, Usage: f}).BookOf(BookRef("b"), "T", capped, "hello"); len(f.sent) != 0 || o.Refused {
		t.Fatalf("a local model was counted or refused: %+v", o)
	}
	if o := (Gate{Local: true, Usage: f}).countedFile(BookRef("b"), "T", capped); len(f.sent) != 0 || o.Refused {
		t.Fatalf("a file for a local model was counted or refused: %+v", o)
	}
	free := lic(t, licence.PublicDomain)
	if o := (Gate{Usage: f}).WorkOf(ModuleRef("m"), "M", free, "hello"); len(f.sent) != 0 || o.Refused {
		t.Fatalf("a free work was counted or refused: %+v", o)
	}
}

func TestCappedWorkWithoutNameIsRefused(t *testing.T) {
	l := lic(t, licence.PersonalPurchase)
	if o := (Gate{Usage: &fakeUsage{size: 1000}}).Book("T", l, "x"); o.Text != "" && !o.Refused {
		t.Fatalf("an unnamed capped work went through: %+v", o)
	}
}
