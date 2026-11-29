package plugin

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestLinksInTheLibraryDatabase(t *testing.T) {
	ctx := context.Background()
	l := StoreLinks{Store: openStore(t)}
	if err := l.Set(ctx, "device", "demo", Link{Kind: "note", ItemID: "n1", OutsideID: "o1", Fingerprint: "f", Extra: json.RawMessage(`{"a":1}`)}); err != nil {
		t.Fatal(err)
	}
	got, err := l.Get(ctx, "device", "demo", "note", "n1")
	if err != nil || got == nil || got.OutsideID != "o1" || string(got.Extra) != `{"a":1}` {
		t.Fatalf("%+v %v", got, err)
	}
	// The same outside item moves to another Glossa item: the old link goes.
	if err := l.Set(ctx, "device", "demo", Link{Kind: "note", ItemID: "n2", OutsideID: "o1"}); err != nil {
		t.Fatal(err)
	}
	if old, _ := l.Get(ctx, "device", "demo", "note", "n1"); old != nil {
		t.Fatal("the old link stayed")
	}
	// Another plugin and another scope do not see it.
	if other, _ := l.Get(ctx, "device", "other", "note", "n2"); other != nil {
		t.Fatal("links leaked between plugins")
	}
	if other, _ := l.Get(ctx, "library", "demo", "note", "n2"); other != nil {
		t.Fatal("links leaked between scopes")
	}
	// Changing a link keeps one row.
	if err := l.Set(ctx, "device", "demo", Link{Kind: "note", ItemID: "n2", OutsideID: "o1", Fingerprint: "new"}); err != nil {
		t.Fatal(err)
	}
	if n, _ := l.CountLinks(ctx, "demo"); n != 1 {
		t.Fatal(n)
	}
	if err := l.Remove(ctx, "device", "demo", "note", "n2"); err != nil {
		t.Fatal(err)
	}
	if err := l.Remove(ctx, "device", "demo", "note", "n2"); err != nil { // removing again is fine
		t.Fatal(err)
	}
	l.Set(ctx, "library", "demo", Link{Kind: "sermon", ItemID: "s1", OutsideID: "x"})
	l.Set(ctx, "device", "demo", Link{Kind: "note", ItemID: "n3", OutsideID: "y"})
	if err := l.RemoveAll(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	if n, _ := l.CountLinks(ctx, "demo"); n != 0 {
		t.Fatal(n)
	}
}

func TestSettingsInTheLibraryDatabase(t *testing.T) {
	ctx := context.Background()
	s := StoreSettings{Store: openStore(t)}
	if v, err := s.Load(ctx, "demo", "device"); err != nil || len(v) != 0 {
		t.Fatal(v, err)
	}
	if err := s.Save(ctx, "demo", "device", map[string]json.RawMessage{"a": json.RawMessage(`1`)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx, "demo", "device", map[string]json.RawMessage{"a": json.RawMessage(`2`)}); err != nil {
		t.Fatal(err)
	}
	v, _ := s.Load(ctx, "demo", "device")
	if string(v["a"]) != "2" {
		t.Fatal(v)
	}
	if lib, _ := s.Load(ctx, "demo", "library"); len(lib) != 0 {
		t.Fatal("scopes are mixed")
	}
	if err := s.DeleteSettings(ctx, "demo"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Load(ctx, "demo", "device"); len(v) != 0 {
		t.Fatal(v)
	}
}
