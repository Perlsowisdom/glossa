package licence

import "testing"

func TestAICapNeverLooserWithoutPermission(t *testing.T) {
	l := Licence{Type: PersonalPurchase}
	if p, d := l.AICap(); p != 5 || d != 30 {
		t.Fatalf("default cap = %v%% in %d days", p, d)
	}
	if _, err := l.WithAICap(10, 0, false, "2026-12-18"); err == nil {
		t.Fatal("a looser cap was accepted without permission")
	}
	l, err := l.WithAICap(2, 0, false, "2026-12-18")
	if err != nil || l.AICapConfirmed != "" {
		t.Fatalf("a tighter cap: %v, confirmed %q", err, l.AICapConfirmed)
	}
	if l, err = l.WithAICap(8, 0, true, "2026-12-18"); err != nil || l.AICapConfirmed == "" {
		t.Fatalf("permission not recorded: %v", err)
	}
	// A stored cap above the default is ignored when nothing confirms it, and the export limit is a ceiling.
	loose := Licence{Type: PersonalPurchase, AICapPercent: 50, Export: &Limit{Percent: 3}}
	if p, _ := loose.AICap(); p != 3 {
		t.Fatalf("cap = %v, want the export limit 3", p)
	}
}

func TestAICappedKinds(t *testing.T) {
	if (Licence{Type: PublicDomain, Share: true, Store: true}).AICapped() {
		t.Fatal("public domain is capped")
	}
	if !(Licence{Type: PersonalPurchase}).AICapped() {
		t.Fatal("a personal copy is not capped")
	}
}
