package windowlink

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func testLink(t *testing.T, pid int, now *time.Time, dir string) *Link {
	return &Link{Dir: filepath.Join(dir, "window"), PID: pid, Now: func() time.Time { return *now }}
}

func TestParseMode(t *testing.T) {
	cases := []struct {
		args []string
		want Mode
	}{
		{nil, Main},
		{[]string{"--window", "library"}, Library},
		{[]string{"--window=library"}, Library},
		{[]string{"--screenshot", "x.png", "--window", "library"}, Library},
		{[]string{"--window", "other"}, Main},
		{[]string{"--window"}, Main},
		{[]string{"library"}, Main},
	}
	for _, c := range cases {
		if got := ParseMode(c.args); got != c.want {
			t.Errorf("%v: %q, want %q", c.args, got, c.want)
		}
	}
}

func TestLibraryWindowStartsNoServices(t *testing.T) {
	if (ServicesFor(Library) != Services{}) {
		t.Errorf("library window starts services: %+v", ServicesFor(Library))
	}
	m := ServicesFor(Main)
	if !(m.Problems && m.Backup && m.Sync && m.Rescan && m.Updates && m.API && m.Heart) {
		t.Errorf("main window misses a service: %+v", m)
	}
}

func TestHeartbeat(t *testing.T) {
	now := time.Now()
	l := testLink(t, 1, &now, t.TempDir())
	if l.MainAlive() {
		t.Fatal("alive with no heartbeat")
	}
	if err := l.Beat(); err != nil {
		t.Fatal(err)
	}
	if !l.MainAlive() {
		t.Fatal("not alive after a beat")
	}
	now = now.Add(AliveFor + time.Second)
	if l.MainAlive() {
		t.Fatal("alive with a stale heartbeat")
	}
	l.Beat()
	l.StopBeat()
	if l.MainAlive() {
		t.Fatal("alive after StopBeat")
	}
	os.WriteFile(filepath.Join(l.Dir, aliveName), []byte("junk"), 0o644)
	if l.MainAlive() {
		t.Fatal("alive on junk")
	}
}

func TestOpenRequests(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	lib := testLink(t, 2, &now, dir)
	main := testLink(t, 1, &now, dir)

	if err := lib.PostOpen(`{"kind":"book","itemId":"b1"}`); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Millisecond)
	if err := lib.PostOpen(`{"kind":"book","itemId":"b2"}`); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "nope", "[1]", "null", `"x"`} {
		if lib.PostOpen(bad) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	got := main.TakeOpens()
	if len(got) != 2 || string(got[0]) != `{"kind":"book","itemId":"b1"}` || string(got[1]) != `{"kind":"book","itemId":"b2"}` {
		t.Fatalf("got %s", got)
	}
	if again := main.TakeOpens(); len(again) != 0 {
		t.Errorf("requests not removed: %s", again)
	}
}

func TestOpenRequestsIgnoreStaleOversizedAndForeignFiles(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	l := testLink(t, 1, &now, dir)
	l.PostOpen(`{"itemId":"old"}`)
	now = now.Add(MaxAge + time.Second)
	l.PostOpen(`{"itemId":"new"}`)
	os.WriteFile(filepath.Join(l.Dir, "open-9-9.json"), []byte(`{"kind":"quit","spec":{"a":1},"at":`+strconv.FormatInt(now.UnixMilli(), 10)+`}`), 0o644)
	os.WriteFile(filepath.Join(l.Dir, "open-9-8.json"), make([]byte, MaxRequest+1), 0o644)
	os.WriteFile(filepath.Join(l.Dir, "open-9-7.json"), []byte("{"), 0o644)
	os.WriteFile(filepath.Join(l.Dir, "other.json"), []byte("{}"), 0o644)
	got := l.TakeOpens()
	if len(got) != 1 || string(got[0]) != `{"itemId":"new"}` {
		t.Fatalf("got %s", got)
	}
	if _, err := os.Stat(filepath.Join(l.Dir, "other.json")); err != nil {
		t.Error("removed a file that is not a request")
	}
	if left, _ := filepath.Glob(filepath.Join(l.Dir, "open-*")); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestChangedIgnoresOwnStamp(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	a := testLink(t, 1, &now, dir)
	b := testLink(t, 2, &now, dir)
	lastA, lastB := "", ""
	var ch bool
	if lastA, ch = a.ChangedByOther(lastA); ch {
		t.Fatal("change with no stamp")
	}
	a.Changed()
	if lastA, ch = a.ChangedByOther(lastA); ch {
		t.Error("a saw its own change")
	}
	if lastB, ch = b.ChangedByOther(lastB); !ch {
		t.Error("b missed a's change")
	}
	if _, ch = b.ChangedByOther(lastB); ch {
		t.Error("b saw the same change twice")
	}
	now = now.Add(time.Second)
	b.Changed()
	if _, ch = a.ChangedByOther(lastA); !ch {
		t.Error("a missed b's change")
	}
}

func TestChangesLibrary(t *testing.T) {
	for id, want := range map[string]bool{
		"library.add": true, "collection.create": true, "facet.set": true, "library.items": false,
		"note.save": false, "sync.auto": false,
	} {
		writes := id != "library.items"
		if got := ChangesLibrary(id, writes); got != want {
			t.Errorf("%s: %v", id, got)
		}
	}
}

func TestBounds(t *testing.T) {
	now := time.Now()
	l := testLink(t, 1, &now, t.TempDir())
	if _, ok := l.LoadBounds(); ok {
		t.Fatal("bounds from nothing")
	}
	want := Bounds{X: -1200, Y: 40, W: 900, H: 700}
	if err := l.SaveBounds(want); err != nil {
		t.Fatal(err)
	}
	if got, ok := l.LoadBounds(); !ok || got != want {
		t.Fatalf("got %+v %v", got, ok)
	}
	l.SaveBounds(Bounds{W: 160, H: 28}) // minimised: not kept
	if got, _ := l.LoadBounds(); got != want {
		t.Errorf("a minimised size was saved: %+v", got)
	}
	os.WriteFile(filepath.Join(l.Dir, geomName), []byte(`{"W":1,"H":1}`), 0o644)
	if _, ok := l.LoadBounds(); ok {
		t.Error("unusable bounds accepted")
	}
}

func TestPlaceOK(t *testing.T) {
	screens := [][2]int{{1920, 1080}}
	for b, want := range map[Bounds]bool{
		{X: 10, Y: 10, W: 900, H: 700}:    true,
		{X: 1900, Y: 10, W: 900, H: 700}:  false,
		{X: -1200, Y: 40, W: 900, H: 700}: false,
		{X: 10, Y: 1070, W: 900, H: 700}:  false,
	} {
		if got := b.PlaceOK(screens); got != want {
			t.Errorf("%+v: %v", b, got)
		}
	}
	if (Bounds{X: 0, Y: 0, W: 900, H: 700}).PlaceOK(nil) {
		t.Error("placed with no screens")
	}
}
