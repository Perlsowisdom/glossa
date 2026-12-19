package licence

import (
	"reflect"
	"strings"
	"testing"
)

func TestKindsOfTheDefaults(t *testing.T) {
	cases := []struct {
		t    Type
		spdx string
		want Kind
		tags []string
	}{
		{PublicDomain, "", KindFree, []string{}},
		{OwnWork, "", KindFree, []string{}},
		{CreativeCommons, "CC0-1.0", KindFree, []string{}},
		{CreativeCommons, "CC-BY-4.0", KindOpen, []string{TagCredit}},
		{CreativeCommons, "CC-BY-SA-4.0", KindOpen, []string{TagCredit, TagSameLicence}},
		{CreativeCommons, "CC-BY-ND-4.0", KindRead, []string{TagCredit, TagNoChanges}},
		{CreativeCommons, "CC-BY-NC-4.0", KindRead, []string{TagCredit, TagNoChanges, TagNotForSale}},
		{CreativeCommons, "CC-BY-NC-ND-4.0", KindRead, []string{TagCredit, TagNoChanges, TagNotForSale}},
		{CreativeCommons, "", KindRead, []string{TagCredit, TagNoChanges}}, // version unknown: the narrower kind
		{OpenOther, "GFDL-1.3", KindOpen, []string{TagCredit, TagNotForSale}},
		{PersonalPurchase, "", KindPersonal, []string{"quote limit 10%"}},
		{Unknown, "", KindPersonal, []string{"quote limit 10%"}},
	}
	for _, c := range cases {
		l, err := Defaults(c.t, c.spdx)
		if err != nil {
			t.Fatal(err)
		}
		if l.Kind() != c.want {
			t.Errorf("%s %s: kind %s, want %s", c.t, c.spdx, l.Kind(), c.want)
		}
		if l.Plain() != c.want.Name() {
			t.Errorf("%s %s: Plain %q", c.t, c.spdx, l.Plain())
		}
		want := strings.Join(c.tags, "|")
		if got := strings.TrimSuffix(strings.Join(l.Tags(), "|"), ""); strings.TrimSpace(got) != strings.TrimSpace(want) {
			t.Errorf("%s %s: tags %q, want %q", c.t, c.spdx, got, want)
		}
	}
	// Open other that does not allow sharing is a personal copy, as it always was.
	if k := (Licence{Type: OpenOther, Store: true}).Kind(); k != KindPersonal {
		t.Errorf("open_other without sharing is %s", k)
	}
	if k := (Licence{Type: "mystery"}).Kind(); k != KindPersonal {
		t.Errorf("unknown type is %s", k)
	}
}

func TestQuoteLimitTag(t *testing.T) {
	l, _ := Defaults(PersonalPurchase, "")
	l.Export = &Limit{Pages: 5}
	if got := l.Tags(); !reflect.DeepEqual(got, []string{"quote limit 5 pages"}) {
		t.Fatal(got)
	}
}

func TestKindWords(t *testing.T) {
	for _, k := range Kinds {
		if k.Name() == "" || k.Sentence() == "" {
			t.Errorf("%s has no words", k)
		}
	}
	if l := (Licence{Type: PublicDomain}); l.Info().Name != "Free to use" || l.Info().Tags == nil {
		t.Fatalf("%+v", l.Info())
	}
}

// Choosing a kind gives today's Defaults for the matching type, never anything looser, and the
// licence it makes shows as the kind that was chosen.
func TestFromKind(t *testing.T) {
	for _, c := range []struct {
		k    Kind
		spdx string
		want Licence
	}{
		{KindFree, "", must(Defaults(PublicDomain, ""))},
		{KindFree, "CC0-1.0", must(Defaults(CreativeCommons, "CC0-1.0"))},
		{KindOpen, "", must(Defaults(CreativeCommons, "CC-BY-4.0"))},
		{KindOpen, "CC-BY-SA-3.0", must(Defaults(CreativeCommons, "CC-BY-SA-3.0"))},
		{KindOpen, "CC-BY-NC-4.0", must(Defaults(CreativeCommons, "CC-BY-4.0"))}, // does not fit: ignored
		{KindOpen, "GFDL-1.3", must(Defaults(OpenOther, "GFDL-1.3"))},
		{KindRead, "", must(Defaults(CreativeCommons, "CC-BY-NC-ND-4.0"))},
		{KindRead, "CC-BY-ND-4.0", must(Defaults(CreativeCommons, "CC-BY-ND-4.0"))},
		{KindRead, "CC-BY-4.0", must(Defaults(CreativeCommons, "CC-BY-NC-ND-4.0"))}, // does not fit: ignored
		{KindPersonal, "", must(Defaults(PersonalPurchase, ""))},
	} {
		got, err := FromKind(c.k, c.spdx)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %q: %+v, want %+v", c.k, c.spdx, got, c.want)
		}
		if got.Kind() != c.k {
			t.Errorf("%s %q shows as %s", c.k, c.spdx, got.Kind())
		}
	}
	if _, err := FromKind("other", ""); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func must(l Licence, err error) Licence {
	if err != nil {
		panic(err)
	}
	return l
}

// A Bible that is a personal copy says what the gate does with its text: quotes may go to any model unless a stricter rule is stated.
func TestWorkInfoMatchesTheGate(t *testing.T) {
	l, _ := Defaults(PersonalPurchase, "")
	if got := l.WorkInfo().AI; got != AIAllowed {
		t.Errorf("personal Bible: %q, want allowed", got)
	}
	l.AIUse = AINone
	if got := l.WorkInfo(); got.AI != AINone || got.AILine != "AI: never sent" {
		t.Errorf("stated none: %+v", got)
	}
}
