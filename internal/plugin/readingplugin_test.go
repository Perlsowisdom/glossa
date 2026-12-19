package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/reader"
)

// The reading permission, against the real reader and a real library.

const readingCode = `glossa.register({
  async pos(id) { return await glossa.reading.position(id); },
  async move(a) { return await glossa.reading.setPosition(a.id, a.place); },
  async sessions(a) { return await glossa.reading.sessions(a || {}); },
  readingChanged(id) { globalThis.heard = (globalThis.heard || []).concat([id]); },
  heardList() { return globalThis.heard || []; },
});`

func readingFolder(id string, perms ...string) map[string]*fstest.MapFile {
	p, _ := json.Marshal(perms)
	return map[string]*fstest.MapFile{
		id + "/plugin.json": {Data: []byte(`{"id":"` + id + `","name":"` + id + `","version":"1.0.0","author":"Test","licence":"MIT","minGlossa":"0.7.0","apiVersion":1,"kind":"tool","main":"main.js","permissions":` + string(p) + `}`)},
		id + "/main.js":     {Data: []byte(readingCode)},
	}
}

type readHost struct {
	t      *testing.T
	m      *Manager
	reg    *command.Registry
	env    *command.Env
	epub   string // the library book
	events []map[string]any
	evMu   sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

type fakeTimer struct {
	at      time.Time
	f       func()
	stopped bool
}

func newReadHost(t *testing.T, plugins ...string) *readHost {
	t.Helper()
	h := &readHost{t: t, reg: command.NewRegistry(), now: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)}
	core.Register(h.reg)
	library.Register(h.reg)
	reader.Register(h.reg)
	h.env = &command.Env{Store: openStore(t)}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "romans.epub"), testEPUB("Romans", "Paul", "Grace upon grace.", "Faith comes by hearing."), 0o644); err != nil {
		t.Fatal(err)
	}
	var f library.Folder
	h.run("library.add_folder", map[string]any{"path": dir}, &f)
	h.run("library.scan", map[string]any{"folder_id": f.ID}, nil)
	var l struct{ Items []struct{ ID string } }
	h.run("library.items", map[string]any{}, &l)
	h.epub = l.Items[0].ID

	files := fstest.MapFS{}
	for _, spec := range plugins { // "id:perm,perm"
		id, perms, _ := strings.Cut(spec, ":")
		var ps []string
		if perms != "" {
			ps = strings.Split(perms, ",")
		}
		for k, v := range readingFolder(id, ps...) {
			files[k] = v
		}
	}
	h.m = NewManager(t.TempDir(), secrets.NewMemory(), h.reg, files)
	h.m.Limits = fastLimits()
	h.m.Emit = func(name string, data any) {
		if m, ok := data.(map[string]any); ok && name == "book:moved" {
			h.evMu.Lock()
			h.events = append(h.events, m)
			h.evMu.Unlock()
		}
	}
	h.m.watchReading(h.reg)
	// The one-minute window runs on a clock the test moves.
	h.m.reading.now = func() time.Time { return h.now }
	h.m.reading.after = func(d time.Duration, f func()) func() {
		ft := &fakeTimer{at: h.now.Add(d), f: f}
		h.timers = append(h.timers, ft)
		return func() { ft.stopped = true }
	}
	t.Cleanup(h.m.Close)
	for _, spec := range plugins {
		id, _, _ := strings.Cut(spec, ":")
		if _, err := h.m.addBack(context.Background(), h.env, IDParams{ID: id}); err != nil {
			t.Fatal(err)
		}
		if _, err := h.m.enable(context.Background(), h.env, IDParams{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func (h *readHost) run(id string, params, out any) {
	h.t.Helper()
	raw, _ := json.Marshal(params)
	res, err := h.reg.Run(context.Background(), h.env, id, raw)
	if err != nil {
		h.t.Fatalf("%s: %v", id, err)
	}
	if out != nil {
		b, _ := json.Marshal(res)
		_ = json.Unmarshal(b, out)
	}
}

// advance moves the clock and runs the calls that were waiting for it.
func (h *readHost) advance(d time.Duration) {
	h.now = h.now.Add(d)
	for _, ft := range h.timers {
		if !ft.stopped && !ft.at.After(h.now) {
			ft.stopped = true
			ft.f()
		}
	}
	h.m.rwg.Wait()
}

func (h *readHost) call(id, handler string, arg any) (json.RawMessage, error) {
	h.t.Helper()
	rt, err := h.m.runtime(h.env, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return rt.Call(context.Background(), handler, arg)
}

func (h *readHost) heard(id string) []string {
	h.t.Helper()
	out, err := h.call(id, "heardList", nil)
	if err != nil {
		h.t.Fatal(err)
	}
	var l []string
	_ = json.Unmarshal(out, &l)
	return l
}

func TestReadingIsRefusedWithoutThePermission(t *testing.T) {
	h := newReadHost(t, "nope:items.read")
	for _, c := range [][2]any{{"pos", h.epub}, {"move", map[string]any{"id": h.epub, "place": map[string]any{"spine": 0}}}, {"sessions", nil}} {
		_, err := h.call("nope", c[0].(string), c[1])
		if err == nil || !strings.Contains(err.Error(), "didn't ask for permission to see and set where you are in your books, and how long you read") {
			t.Errorf("%v: %v", c[0], err)
		}
	}
	var place struct{ Saved bool }
	h.run("book.place", map[string]any{"item_id": h.epub}, &place)
	if place.Saved {
		t.Fatal("a refused move moved the book")
	}
}

func TestReadingPositionIsReadAndMovedThroughTheReader(t *testing.T) {
	h := newReadHost(t, "reader:reading")
	out, err := h.call("reader", "pos", h.epub)
	if err != nil || string(out) != "null" {
		t.Fatalf("a book never opened: %s %v", out, err)
	}
	h.run("book.set_position", map[string]any{"item_id": h.epub, "section": 1, "para": 2}, nil)
	out, err = h.call("reader", "pos", h.epub)
	var p map[string]any
	_ = json.Unmarshal(out, &p)
	if err != nil || p["format"] != "epub" || p["spine"] != float64(0) || !strings.HasPrefix(p["cfi"].(string), "epubcfi(/6/2[c1]!/") || p["updatedAt"].(float64) == 0 || p["bookId"] != h.epub {
		t.Fatalf("position %s %v", out, err)
	}
	if _, has := p["para"]; has {
		t.Error("Glossa's own paragraph number reached the plugin")
	}
	// Move it by the CFI it gave, to the same place, then by spine alone to the chapter's start.
	if _, err := h.call("reader", "move", map[string]any{"id": h.epub, "place": map[string]any{"spine": 0}}); err != nil {
		t.Fatal(err)
	}
	var open struct{ Position *reader.Position }
	h.run("book.open", map[string]any{"item_id": h.epub}, &open)
	if open.Position == nil || open.Position.Section != 1 || open.Position.Para != 0 {
		t.Fatalf("after spine 0: %+v", open.Position)
	}
	if _, err := h.call("reader", "move", map[string]any{"id": h.epub, "place": map[string]any{"cfi": p["cfi"]}}); err != nil {
		t.Fatal(err)
	}
	h.run("book.open", map[string]any{"item_id": h.epub}, &open)
	if open.Position.Para != 2 {
		t.Fatalf("after the CFI: %+v", open.Position)
	}
	// Bad places are refused with a sentence.
	for _, place := range []map[string]any{{"spine": 7}, {"spine": -1}, {"page": 0}, {"colour": "red"}, {}} {
		if _, err := h.call("reader", "move", map[string]any{"id": h.epub, "place": place}); err == nil {
			t.Errorf("%v was accepted", place)
		}
	}
	// The move is in the change history under the reader's own command.
	var cmd string
	if err := h.env.Store.QueryRow(context.Background(), `SELECT command FROM changes WHERE object_type = 'settings' ORDER BY rowid DESC LIMIT 1`).Scan(&cmd); err != nil || cmd != "book.set_position" {
		t.Fatalf("logged as %q %v", cmd, err)
	}
}

// The reader follows a move only if the person has not moved since it was asked for: the event carries when it was asked.
func TestAMoveToldToTheInterfaceCarriesWhenItWasAskedFor(t *testing.T) {
	h := newReadHost(t, "reader:reading")
	before := time.Now().UnixMilli()
	if _, err := h.call("reader", "move", map[string]any{"id": h.epub, "place": map[string]any{"spine": 0}}); err != nil {
		t.Fatal(err)
	}
	h.evMu.Lock()
	defer h.evMu.Unlock()
	if len(h.events) != 1 {
		t.Fatalf("%d events", len(h.events))
	}
	ev := h.events[0]
	asked, _ := ev["asked_at"].(int64)
	if ev["item_id"] != h.epub || ev["section"] != 1 || asked < before || asked > time.Now().UnixMilli() {
		t.Fatalf("event %v (asked %d, before %d)", ev, asked, before)
	}
}

func TestReadingSessionsAreListedFromASinceTime(t *testing.T) {
	h := newReadHost(t, "reader:reading")
	at := time.Now().UnixMilli()
	h.run("book.reading_beat", map[string]any{"item_id": h.epub}, nil)
	time.Sleep(1100 * time.Millisecond)
	h.run("book.reading_beat", map[string]any{"item_id": h.epub}, nil)
	out, err := h.call("reader", "sessions", map[string]any{"since": at})
	var list []map[string]any
	_ = json.Unmarshal(out, &list)
	if err != nil || len(list) != 1 || list[0]["bookId"] != h.epub || list[0]["seconds"].(float64) < 1 || list[0]["start"].(float64) < float64(at) || list[0]["end"].(float64) < list[0]["start"].(float64) || list[0]["id"] == "" {
		t.Fatalf("sessions %s %v", out, err)
	}
	out, _ = h.call("reader", "sessions", map[string]any{"since": time.Now().UnixMilli() + 60000})
	if string(out) != "[]" {
		t.Fatalf("since the future: %s", out)
	}
}

// readingChanged: heard by the plugins that have the permission, not by the one that made the change, and at most once a minute
// for a book, with the last change delivered when the minute is up.
func TestReadingChangedIsDebouncedToOnceAMinutePerBook(t *testing.T) {
	h := newReadHost(t, "a:reading", "b:reading", "c:items.read")
	move := func(para int) {
		h.run("book.set_position", map[string]any{"item_id": h.epub, "section": 1, "para": para}, nil)
		h.m.rwg.Wait()
	}
	move(1)
	if got := h.heard("a"); len(got) != 1 || got[0] != h.epub {
		t.Fatalf("a heard %v", got)
	}
	if got := h.heard("c"); len(got) != 0 {
		t.Fatalf("a plugin without the permission was told: %v", got)
	}
	// Ten more changes in the same minute are one call, at the end of the minute.
	for i := 0; i < 10; i++ {
		h.advance(2 * time.Second)
		move(1 + i%2)
	}
	if got := h.heard("a"); len(got) != 1 {
		t.Fatalf("inside the minute a heard %v", got)
	}
	h.advance(41 * time.Second) // 20 s + 41 s: the minute is over
	if got := h.heard("a"); len(got) != 2 {
		t.Fatalf("after the minute a heard %v", got)
	}
	// A quiet minute later, a change goes through at once; a different book has its own minute.
	h.advance(2 * time.Minute)
	move(2)
	if got := h.heard("a"); len(got) != 3 || len(h.heard("b")) != 3 {
		t.Fatalf("after a quiet minute a heard %v", got)
	}
	// A change that nothing else follows is not repeated.
	h.advance(5 * time.Minute)
	if got := h.heard("a"); len(got) != 3 {
		t.Fatalf("a quiet book was called again: %v", got)
	}
}

func TestAPluginIsNotToldOfItsOwnMoveButOthersAre(t *testing.T) {
	h := newReadHost(t, "a:reading", "b:reading")
	if _, err := h.call("a", "move", map[string]any{"id": h.epub, "place": map[string]any{"spine": 0}}); err != nil {
		t.Fatal(err)
	}
	h.m.rwg.Wait()
	if got := h.heard("a"); len(got) != 0 {
		t.Fatalf("a heard of its own move: %v", got)
	}
	if got := h.heard("b"); len(got) != 1 {
		t.Fatalf("b heard %v", got)
	}
}

func TestSessionsCountingTriggersReadingChanged(t *testing.T) {
	h := newReadHost(t, "a:reading")
	h.run("book.reading_beat", map[string]any{"item_id": h.epub}, nil)
	h.m.rwg.Wait()
	if got := h.heard("a"); len(got) != 1 {
		t.Fatalf("a beat did not tell the plugin: %v", got)
	}
}

// A plugin that is turned off, or whose permission was not approved, is never started or called.
func TestReadingChangedSkipsPluginsThatAreOffOrNotApproved(t *testing.T) {
	h := newReadHost(t, "a:reading")
	if _, err := h.m.disable(context.Background(), h.env, IDParams{ID: "a"}); err != nil {
		t.Fatal(err)
	}
	h.run("book.set_position", map[string]any{"item_id": h.epub, "section": 1}, nil)
	h.m.rwg.Wait()
	h.m.mu.Lock()
	n := len(h.m.rts)
	h.m.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d plugins running", n)
	}
}

func TestTheDebouncerWaitsForTheEndOfTheWindowAndStopsAtClose(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var timers []func()
	d := newDebouncer(time.Minute)
	d.now = func() time.Time { return now }
	d.after = func(_ time.Duration, f func()) func() { timers = append(timers, f); return func() {} }
	n := 0
	for i := 0; i < 5; i++ {
		d.note("k", func() { n++ })
	}
	if n != 1 || len(timers) != 1 {
		t.Fatalf("runs %d, waiting %d", n, len(timers))
	}
	d.close()
	timers[0]()
	if n != 1 {
		t.Fatalf("a call ran after close: %d", n)
	}
}

// The install screen says what reading lets a plugin do, in plain words, and an update that adds it is flagged and asked about again.
func TestTheInstallScreenSaysWhatReadingDoesAndAnUpdateThatAddsItAsksAgain(t *testing.T) {
	want := "See and set where you are in your books, and how long you read."
	if got := DescribePerm("reading"); got != want {
		t.Fatalf("install screen: %q", got)
	}
	if got := newPermissions(fixturePerms, append(append([]string{}, fixturePerms...), "reading")); len(got) != 1 || got[0] != want {
		t.Fatalf("what an update adds: %v", got)
	}

	f := newFakeStore(t)
	v1 := f.add("fixture-connection", KindConnection, "1.0.0", fixturePerms, fixtureZip(t, "1.0.0", ""))
	f.publish(v1)
	g := storeMgr(t, f)
	if _, err := g.storeInstall("fixture-connection", v1["sha256"].(string)); err != nil {
		t.Fatal(err)
	}
	v2 := f.add("fixture-connection", KindConnection, "1.1.0", append(append([]string{}, fixturePerms...), "reading"), fixtureZip(t, "1.1.0", "reading"))
	f.publish(v2)
	item := g.storeIndex(t).Items[0]
	if !item.Update || len(item.MorePermissions) != 1 || item.MorePermissions[0] != want {
		t.Fatalf("the store list does not flag the update: %+v", item)
	}
	chk, err := g.m.storeCheck(context.Background(), g.env, StoreParams{ID: "fixture-connection"})
	if err != nil || len(chk.MorePerms) != 1 || chk.MorePerms[0] != want {
		t.Fatalf("the install screen does not flag the update: %+v %v", chk, err)
	}
	// Until the person approves it, the installed copy keeps what it had: it is not granted reading.
	e, err := g.m.load("fixture-connection")
	if err != nil || slices.Contains(e.State.Granted, "reading") {
		t.Fatalf("granted %v %v", e.State.Granted, err)
	}
}

// A sync plugin sees encrypted files only, so it cannot ask for reading; a theme asks for nothing.
func TestReadingIsNotForSyncPluginsOrThemes(t *testing.T) {
	m := good()
	m.Kind, m.Permissions = KindSync, []string{"reading"}
	if probs := m.validatePermissions(); !has(probs, "cannot ask for") {
		t.Fatalf("%v", probs)
	}
	if !slices.Contains(CommandWrites, PermReading) {
		t.Fatal("a command of a plugin that can move your place is not marked as writing")
	}
}
