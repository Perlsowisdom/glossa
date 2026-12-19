package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestReserveAISendRolls(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	day := int64(24 * 60 * 60 * 1000)
	g, _ := s.ReserveAISend(ctx, "book", "b", 0, 1*day, 100, 70, false)
	if g.Granted != 70 {
		t.Fatalf("granted %d", g.Granted)
	}
	if g, _ = s.ReserveAISend(ctx, "book", "b", 0, 2*day, 100, 70, false); g.Granted != 30 || g.Oldest != 1*day {
		t.Fatalf("part: %+v", g)
	}
	if g, _ = s.ReserveAISend(ctx, "book", "b", 0, 3*day, 100, 5, true); g.Granted != 0 {
		t.Fatalf("full window granted %d", g.Granted)
	}
	if g, _ = s.ReserveAISend(ctx, "book", "b", 3*day, 40*day, 100, 100, true); g.Granted != 100 {
		t.Fatalf("after the window: %+v", g)
	}
	if g, _ = s.ReserveAISend(ctx, "book", "other", 0, 3*day, 100, 5, false); g.Granted != 5 {
		t.Fatalf("another work shares the count: %+v", g)
	}
}
