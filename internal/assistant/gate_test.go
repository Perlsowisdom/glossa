package assistant

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Perlsowisdom/glossa/internal/licence"
)

func lic(t *testing.T, ty licence.Type) licence.Licence {
	t.Helper()
	l, err := licence.Defaults(ty, "")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestGateOpenTextGoesFreely(t *testing.T) {
	long := strings.Repeat("word ", 5000)
	for _, g := range []Gate{{}, {Local: true}} {
		if r := g.Work("KJV", lic(t, licence.PublicDomain), long); r.Text != long || r.Shortened || r.Refused {
			t.Fatalf("public domain changed: %+v", r.Notice)
		}
		if r := g.Book("Open book", lic(t, licence.PublicDomain), long); r.Text != long {
			t.Fatal("open book changed")
		}
	}
}

func TestGateShortensToQuoteLimit(t *testing.T) {
	l := lic(t, licence.PersonalPurchase) // a percentage limit: one page of quotation
	long := strings.Repeat("grace ", 1000)
	r := Gate{}.Work("NETfree", l, long)
	if !r.Shortened || r.Refused || utf8.RuneCountInString(r.Text) > QuoteLimit(l)+2 || !strings.Contains(r.Notice, "NETfree") {
		t.Fatalf("got %d chars, %+v", utf8.RuneCountInString(r.Text), r.Notice)
	}
	l.Export = &licence.Limit{Pages: 2}
	if QuoteLimit(l) != 4000 {
		t.Fatal(QuoteLimit(l))
	}
	short := "For God so loved the world"
	if r := (Gate{}).Work("X", l, short); r.Text != short || r.Shortened {
		t.Fatal("short text was changed")
	}
}

func TestGateRefusesWhatMayNotBeKept(t *testing.T) {
	l := lic(t, licence.PublicDomain)
	l.Store = false
	if r := (Gate{Local: true}).Work("Live", l, "text"); !r.Refused || r.Text != "" {
		t.Fatalf("%+v", r)
	}
}

func TestGatePersonalCopiesOnlyToLocal(t *testing.T) {
	for _, ty := range []licence.Type{licence.PersonalPurchase, licence.Unknown} {
		l := lic(t, ty)
		if !Personal(l) {
			t.Fatalf("%s is not personal", ty)
		}
		r := Gate{Local: false}.Book("My Commentary", l, "some text")
		if !r.Refused || r.Text != "" || !strings.Contains(r.Notice, "personal copy") {
			t.Fatalf("online: %+v", r)
		}
		r = Gate{Local: true}.Book("My Commentary", l, "some text")
		if r.Refused || r.Text != "some text" {
			t.Fatalf("local: %+v", r)
		}
	}
	if Personal(lic(t, licence.CreativeCommons)) {
		t.Fatal("CC is not personal")
	}
}

func TestLocalMeansThisComputer(t *testing.T) {
	loc, _ := preset("local")
	cus, _ := preset("custom")
	oai, _ := preset("openai")
	cases := []struct {
		p    Preset
		addr string
		want bool
	}{
		{loc, "http://localhost:11434/v1", true},
		{loc, "http://127.0.0.1:1234/v1", true},
		{loc, "http://192.168.1.5:11434/v1", false},
		{cus, "http://[::1]:8080/v1", true},
		{cus, "https://example.com/v1", false},
		{oai, "http://127.0.0.1:9999/v1", false}, // an online provider stays online wherever it points
	}
	for _, c := range cases {
		if got := local(c.p, c.addr); got != c.want {
			t.Errorf("%s %s: %v", c.p.ID, c.addr, got)
		}
	}
}

// oldPersonal is the rule the gate used before licences had four kinds: Plain() named a licence
// "Personal copy". It is kept here, frozen, to show the kinds changed no answer.
func oldPersonal(l licence.Licence) bool {
	switch l.Type {
	case licence.PublicDomain, licence.CreativeCommons, licence.OwnWork:
		return false
	case licence.OpenOther:
		return !l.Share
	}
	return true
}

// TestKindsLoosenNothing walks every licence type, SPDX id, flag and limit combination and checks
// that the gate, and Check for print, export and share, answer as they did before the four kinds.
func TestKindsLoosenNothing(t *testing.T) {
	limits := []*licence.Limit{nil, {Pages: 3}, {Percent: 10}, {Pages: 2, Percent: 50}}
	types := append(append([]licence.Type{}, licence.Types...), "mystery", "")
	spdxs := []string{"", "CC0-1.0", "CC-BY-4.0", "CC-BY-SA-4.0", "CC-BY-NC-4.0", "CC-BY-ND-4.0", "CC-BY-NC-ND-4.0", "GFDL-1.3"}
	bools := []bool{false, true}
	text := strings.Repeat("grace ", 3000)
	n := 0
	for _, ty := range types {
		for _, spdx := range spdxs {
			for _, commercial := range bools {
				for _, share := range bools {
					for _, store := range bools {
						for _, pl := range limits {
							for _, el := range limits {
								l := licence.Licence{Type: ty, SPDX: spdx, Commercial: commercial, Share: share, Store: store, Print: pl, Export: el}
								n++
								if Personal(l) != oldPersonal(l) {
									t.Fatalf("%+v: Personal %v, was %v", l, Personal(l), oldPersonal(l))
								}
								if (l.Kind() == licence.KindPersonal) != oldPersonal(l) || (l.Plain() == "Personal copy") != oldPersonal(l) {
									t.Fatalf("%+v: kind %s", l, l.Kind())
								}
								// What the gate sends depends on the licence only through Personal, Store, Share and Export.
								for _, local := range bools {
									g := Gate{Local: local}
									wantRefusedBook := (oldPersonal(l) && !local) || !l.Store
									if r := g.Book("B", l, text); r.Refused != wantRefusedBook {
										t.Fatalf("%+v local=%v: Book refused=%v", l, local, r.Refused)
									}
									wantRefusedFile := oldPersonal(l) || !l.Store || !l.Share || l.Export != nil
									if r := g.File("B", l); r.Refused != wantRefusedFile {
										t.Fatalf("%+v: File refused=%v", l, r.Refused)
									}
									if r := g.Work("W", l, text); r.Refused != !l.Store {
										t.Fatalf("%+v: Work refused=%v", l, r.Refused)
									}
								}
								// Check is not touched by kinds: sharing and limits follow the flags alone.
								if d := l.Check(licence.Request{Action: licence.Share}); d.Allowed != l.Share {
									t.Fatalf("%+v: share %v", l, d.Allowed)
								}
								if d := l.Check(licence.Request{Action: licence.Print, Pages: 1000, TotalPages: 100000}); d.Allowed && pl != nil && pl.Pages > 0 && pl.Pages < 1000 {
									t.Fatalf("%+v: print allowed over its limit", l)
								}
								if d := l.Check(licence.Request{Action: licence.Export, Pages: 1, TotalPages: 100000, Commercial: true}); d.Allowed && !l.Commercial {
									t.Fatalf("%+v: commercial export allowed", l)
								}
							}
						}
					}
				}
			}
		}
	}
	t.Logf("%d licences checked", n)
}

// Choosing a kind in the editor never gives a licence that allows more than the matching type's
// defaults did.
func TestChoosingAKindAppliesTheTypeDefaults(t *testing.T) {
	for k, want := range map[licence.Kind]licence.Type{
		licence.KindFree: licence.PublicDomain, licence.KindOpen: licence.CreativeCommons,
		licence.KindRead: licence.CreativeCommons, licence.KindPersonal: licence.PersonalPurchase,
	} {
		got, err := licence.FromKind(k, "")
		if err != nil || got.Type != want {
			t.Fatalf("%s: %+v %v", k, got, err)
		}
		def, _ := licence.Defaults(want, got.SPDX)
		for _, a := range []licence.Request{{Action: licence.Share}, {Action: licence.Print, Pages: 50, TotalPages: 100},
			{Action: licence.Export, Pages: 50, TotalPages: 100}, {Action: licence.Export, Pages: 1, TotalPages: 100, Commercial: true}} {
			if got.Check(a).Allowed != def.Check(a).Allowed {
				t.Fatalf("%s: %+v answers differently from the defaults of %s", k, a, want)
			}
		}
	}
}
