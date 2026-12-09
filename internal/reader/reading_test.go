package reader

import (
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/store"
)

// clock makes the beats' clock a variable the test moves.
func clock(e *env, at *int64) { e.svc.ms = func() int64 { return *at } }

func beat(e *env, book string) store.ReadingSession {
	var s store.ReadingSession
	e.must("book.reading_beat", map[string]any{"item_id": book}, &s)
	return s
}

func sessions(e *env, since int64) []store.ReadingSession {
	var list []store.ReadingSession
	e.must("book.reading_sessions", map[string]any{"since": since}, &list)
	return list
}

// A session counts the time between beats that follow each other closely; a long silence ends it, and a beat on its own
// counts for nothing.
func TestReadingSessionsCountOnlyBeatsThatFollowEachOther(t *testing.T) {
	e := setup(t)
	book := e.items["epub"]
	at := int64(1_000_000)
	clock(e, &at)

	beat(e, book) // opens a session
	if got := sessions(e, 0); len(got) != 0 {
		t.Fatalf("a lone beat is listed: %+v", got)
	}
	at += 15_000
	beat(e, book)
	at += 15_000
	s := beat(e, book)
	if s.Seconds != 30 || s.StartedAt != 1_000_000 || s.EndedAt != at {
		t.Fatalf("after three beats: %+v", s)
	}
	// The person stopped for a few minutes: the gap is not reading time, and the next beat starts a new session.
	at += 5 * 60_000
	beat(e, book)
	at += 15_000
	beat(e, book)
	got := sessions(e, 0)
	if len(got) != 2 || got[0].Seconds != 30 || got[1].Seconds != 15 || got[0].ItemID != book {
		t.Fatalf("sessions %+v", got)
	}
	// since keeps only what ended at or after it.
	if got := sessions(e, got[1].EndedAt); len(got) != 1 {
		t.Fatalf("since: %+v", got)
	}
	// A clock set back changes nothing.
	at -= 10 * 60_000
	before := sessions(e, 0)
	beat(e, book)
	if after := sessions(e, 0); len(after) != len(before) || after[len(after)-1] != before[len(before)-1] {
		t.Fatalf("a beat from the past changed %+v to %+v", before, after)
	}
	e.fails("book.reading_beat", map[string]any{"item_id": "nope"}, "not_found")
}

// A lone beat that nothing follows does not pile up rows: the next lone beat reuses it.
func TestReadingLoneBeatsReuseTheirRow(t *testing.T) {
	e := setup(t)
	book := e.items["epub"]
	at := int64(5_000_000)
	clock(e, &at)
	for i := 0; i < 5; i++ {
		beat(e, book)
		at += 10 * 60_000
	}
	var n int
	if err := e.st.QueryRow(t.Context(), `SELECT COUNT(*) FROM reading_sessions`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d rows for five lone beats, %v", n, err)
	}
}

type placeOut struct {
	ItemID, Format, CFI string
	Saved               bool
	Spine, Page         *int
	Para                int
	UpdatedAt           int64 `json:"updated_at"`
}

func placeOf(e *env, book string) placeOut {
	var p struct {
		ItemID    string `json:"item_id"`
		Saved     bool   `json:"saved"`
		Format    string `json:"format"`
		Spine     *int   `json:"spine"`
		CFI       string `json:"cfi"`
		Page      *int   `json:"page"`
		Para      int    `json:"para"`
		UpdatedAt int64  `json:"updated_at"`
	}
	e.must("book.place", map[string]any{"item_id": book}, &p)
	return placeOut{p.ItemID, p.Format, p.CFI, p.Saved, p.Spine, p.Page, p.Para, p.UpdatedAt}
}

func TestReadingPlaceOfAnEPUBAndAPDF(t *testing.T) {
	e := setup(t)
	book := e.items["epub"]
	if p := placeOf(e, book); p.Saved || p.Spine != nil {
		t.Fatalf("a book never opened has a place: %+v", p)
	}
	// Chapter two, second paragraph ("All things work together...").
	e.must("book.set_position", map[string]any{"item_id": book, "section": 2, "para": 2}, nil)
	p := placeOf(e, book)
	if !p.Saved || p.Format != "epub" || p.Spine == nil || *p.Spine != 1 || p.Para != 2 || p.UpdatedAt == 0 {
		t.Fatalf("place %+v", p)
	}
	if !strings.HasPrefix(p.CFI, "epubcfi(/6/4[c2]!/") || !strings.HasSuffix(p.CFI, ")") {
		t.Fatalf("cfi %q", p.CFI)
	}
	// Moving to another chapter and back by the CFI lands on the same paragraph.
	e.must("book.set_place", map[string]any{"item_id": book, "spine": 0}, nil)
	if q := placeOf(e, book); *q.Spine != 0 || q.Para != 0 {
		t.Fatalf("after spine 0: %+v", q)
	}
	var moved Place
	e.must("book.set_place", map[string]any{"item_id": book, "cfi": p.CFI}, &moved)
	if q := placeOf(e, book); *q.Spine != 1 || q.Para != 2 || q.CFI != p.CFI {
		t.Fatalf("after the CFI: %+v, was %+v", q, p)
	}
	// A CFI that does not fit the chapter still moves to the chapter; a chapter that is not there is refused.
	e.must("book.set_place", map[string]any{"item_id": book, "spine": 0, "cfi": "epubcfi(/6/2!/4/99/1:0)"}, nil)
	if q := placeOf(e, book); *q.Spine != 0 || q.Para != 0 {
		t.Fatalf("a CFI that fits nothing: %+v", q)
	}
	e.fails("book.set_place", map[string]any{"item_id": book, "spine": 9}, "not_found")
	e.fails("book.set_place", map[string]any{"item_id": book}, "bad_params")

	pdf := e.items["pdf"]
	e.must("book.set_place", map[string]any{"item_id": pdf, "page": 1}, nil)
	if q := placeOf(e, pdf); q.Format != "pdf" || q.Page == nil || *q.Page != 1 || q.CFI != "" {
		t.Fatalf("pdf place %+v", q)
	}
	var pos Position
	e.must("book.set_position", map[string]any{"item_id": pdf, "section": 2}, &pos)
	e.fails("book.set_place", map[string]any{"item_id": pdf, "page": 2}, "not_found")
	e.fails("book.set_place", map[string]any{"item_id": pdf}, "bad_params")
	// It is the reader's own position: book.open shows it, and the change is in the history under book.set_position.
	var open Book
	e.must("book.open", map[string]any{"item_id": pdf}, &open)
	if open.Position == nil || open.Position.Section != 2 {
		t.Fatalf("book.open: %+v", open.Position)
	}
	var cmd string
	if err := e.st.QueryRow(t.Context(), `SELECT command FROM changes WHERE object_type = 'settings' ORDER BY rowid DESC LIMIT 1`).Scan(&cmd); err != nil || cmd != "book.set_position" {
		t.Fatalf("the move was logged as %q, %v", cmd, err)
	}
}
