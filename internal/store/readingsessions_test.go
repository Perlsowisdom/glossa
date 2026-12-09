package store

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"
)

// A library made before reading sessions keeps its data when it migrates, and the new table starts empty.
func TestReadingSessionsMigrationKeepsOldData(t *testing.T) {
	db := rawDB(t)
	before := fstest.MapFS{}
	files, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Name() >= "0022" {
			continue
		}
		body, err := fs.ReadFile(migrations, "migrations/"+f.Name())
		if err != nil {
			t.Fatal(err)
		}
		before["migrations/"+f.Name()] = &fstest.MapFile{Data: body}
	}
	if err := applyMigrations(db, before, "migrations"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO settings (key, value_json) VALUES ('reader.position.b1', '{"section":3}')`); err != nil {
		t.Fatal(err)
	}
	if err := applyMigrations(db, migrations, "migrations"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM settings WHERE key = 'reader.position.b1'`); n != 1 {
		t.Fatalf("the old position is gone")
	}
	if n := count(t, db, `SELECT COUNT(*) FROM reading_sessions`); n != 0 {
		t.Fatalf("the new table has %d rows", n)
	}
}

// Reading time stays on this device: writing a session logs no change, so nothing about it can be sent by sync.
func TestReadingSessionsAreNeverLoggedOrSynced(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	before, _ := s.CountLocalChanges(ctx, "")
	if err := s.PutReadingSession(ctx, ReadingSession{ID: "a", ItemID: "b1", StartedAt: 1000, EndedAt: 61000, Seconds: 60}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s.db, `SELECT COUNT(*) FROM changes WHERE object_type = 'reading_sessions'`); n != 0 {
		t.Fatalf("%d changes were logged for reading time", n)
	}
	if after, _ := s.CountLocalChanges(ctx, ""); after != before {
		t.Fatalf("local changes went from %d to %d", before, after)
	}
	counts, err := s.CountObjects(ctx)
	if err != nil || counts["reading_sessions"] != 0 {
		t.Fatalf("reading sessions count as objects to sync: %v %v", counts, err)
	}
	last, ok, err := s.LastReadingSession(ctx, "b1")
	if err != nil || !ok || last.Seconds != 60 {
		t.Fatalf("last session %+v %v %v", last, ok, err)
	}
	list, err := s.ReadingSessions(ctx, 50000, 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v %v", list, err)
	}
	if list, _ = s.ReadingSessions(ctx, 70000, 10); len(list) != 0 {
		t.Fatalf("a session that ended before since is listed: %+v", list)
	}
}
