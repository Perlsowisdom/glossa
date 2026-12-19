package licence

import (
	"strings"
	"testing"
)

func TestReadAI(t *testing.T) {
	cases := []struct {
		text string
		want AIUse
	}{
		{"", ""},
		{"Public domain. Copyright 2020 Someone.", ""},
		{"You may copy, distribute and publish this text and send it to AI servers without requesting permission.", AIAllowed},
		{"The text may not be used to train AI models.", AINone},
		{"No part of this work may be used for machine learning or AI training.", AINone},
		{"The rights holder reserves all rights, including text and data mining (TDM) under Article 4 of Directive 2019/790.", AINone},
		{"TDM is prohibited.", AINone},
		{"Use with artificial intelligence tools is governed by the publisher's policy.", AILocal},
		{"The maid said that Aida did not mind.", ""},
		{"Free to share. Text and data mining is not allowed. You may send it to AI servers.", AINone},
	}
	for _, c := range cases {
		got, words := ReadAI(c.text)
		if got != c.want {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
		if got != "" && words == "" {
			t.Errorf("%q: no words kept", c.text)
		}
	}
	if _, w := ReadAI("Fine. Do not use for AI training. Also fine."); w != "Do not use for AI training." {
		t.Errorf("words %q", w)
	}
}

func TestFromRightsKeepsAIWords(t *testing.T) {
	l, ok := FromRights("Licensed under CC BY 4.0. Not to be used for training AI models.")
	if !ok || l.AIUse != AINone || !strings.Contains(l.AIWords, "training AI") || l.AI() != AINone {
		t.Fatalf("%+v", l)
	}
	if !strings.Contains(strings.Join(l.Tags(), ","), TagAINone) || l.AILine() != "AI: never sent" || l.Info().AI != AINone {
		t.Fatalf("%v %s", l.Tags(), l.AILine())
	}
	d := Detect("Not for text and data mining.")
	if d.Kind() != KindPersonal || d.AI() != AINone {
		t.Fatalf("%+v", d)
	}
}

func TestAIFromKind(t *testing.T) {
	for ty, want := range map[Type]AIUse{PublicDomain: AIAllowed, CreativeCommons: AIAllowed, OwnWork: AIAllowed, OpenOther: AIAllowed, PersonalPurchase: AILocal, Unknown: AILocal} {
		l, _ := Defaults(ty, "")
		if l.AI() != want {
			t.Errorf("%s: %s", ty, l.AI())
		}
	}
	if l, _ := Defaults(CreativeCommons, "CC-BY-NC-ND-4.0"); l.AI() != AIAllowed || l.Kind() != KindRead {
		t.Fatal("free to read goes to a model within the quoting limit")
	}
}

// An unconfirmed record never sends more than its kind: stored "allowed" on a personal copy holds as local.
func TestAINeverLoosensWithoutPermission(t *testing.T) {
	l, _ := Defaults(PersonalPurchase, "")
	l.AIUse = AIAllowed
	if l.AI() != AILocal {
		t.Fatal(l.AI())
	}
	if _, err := l.WithAI(AIAllowed, false, "2026-12-18"); err == nil {
		t.Fatal("loosened without permission")
	}
	got, err := l.WithAI(AIAllowed, true, "2026-12-18")
	if err != nil || got.AI() != AIAllowed || got.AIConfirmed != "2026-12-18" {
		t.Fatalf("%+v %v", got, err)
	}
	// Stricter is always allowed and records no date.
	st, err := l.WithAI(AINone, false, "2026-12-18")
	if err != nil || st.AI() != AINone || st.AIConfirmed != "" {
		t.Fatalf("%+v %v", st, err)
	}
	// A personal-copy Bible's quotes already go online (AIStated), so "may be sent" asks nothing;
	// a stated "this computer only" still needs permission to loosen.
	b, _ := Defaults(PersonalPurchase, "")
	if _, err := b.WithWorkAI(AIAllowed, false, "x"); err != nil {
		t.Fatalf("a Bible asked for permission it does not need: %v", err)
	}
	b.AIUse = AILocal
	if _, err := b.WithWorkAI(AIAllowed, false, "x"); err == nil {
		t.Fatal("a Bible's stated rule loosened without permission")
	}
	// Loosening a rule read from the words needs permission too.
	r, _ := FromRights("CC BY 4.0. Do not use for AI training.")
	if _, err := r.WithAI(AIAllowed, false, "x"); err == nil {
		t.Fatal("loosened a quoted rule without permission")
	}
	// Own work may be loosened freely, and the date is recorded.
	o, _ := Defaults(OwnWork, "")
	o.AIUse = AINone
	if g, err := o.WithAI(AIAllowed, false, "2026-12-18"); err != nil || g.AI() != AIAllowed || g.AIConfirmed == "" {
		t.Fatalf("%+v %v", g, err)
	}
	if _, err := l.WithAI("maybe", true, "x"); err == nil {
		t.Fatal("bad value accepted")
	}
}
