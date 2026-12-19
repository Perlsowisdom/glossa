package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// The reading permission (T68a, ADR 0017 addendum): a plugin sees where the person is in a book and how long they read, and can
// move the place in a book. Everything goes through four commands of the reader that only the plugin host may reach, and only for
// a plugin that has the permission; Glossa itself sends none of it anywhere.

// readingCommands are the commands glossa.reading reaches.
var readingCommands = map[string]bool{"book.place": true, "book.set_place": true, "book.reading_sessions": true}

const (
	maxSessionsListed = 5000
	maxCFILen         = 2000
)

type actorKey struct{}

// withActor says which plugin made a change, so that it is not told of its own change (readingChanged).
func withActor(ctx context.Context, plugin string) context.Context {
	return context.WithValue(ctx, actorKey{}, plugin)
}

func actorOf(ctx context.Context) string { p, _ := ctx.Value(actorKey{}).(string); return p }

// readingPlace is the plugin's view of a place: the format, the chapter or page counted from 0, a CFI for an EPUB, and when the
// place was saved. Glossa's own paragraph number stays inside Glossa.
func readingPlace(bookID string, v any) any {
	o := obj(v)
	if o["saved"] != true {
		return nil
	}
	out := map[string]any{"bookId": bookID, "format": o["format"], "updatedAt": o["updated_at"]}
	for from, to := range map[string]string{"spine": "spine", "cfi": "cfi", "page": "page"} {
		if o[from] != nil {
			out[to] = o[from]
		}
	}
	return out
}

// readingPosition is glossa.reading.position: where the book is saved to open, or null for a book never opened.
func (r *Runtime) readingPosition(ctx context.Context, bookID string) (any, error) {
	v, err := r.runItem(ctx, "book.place", map[string]any{"item_id": bookID})
	if err != nil {
		return nil, err
	}
	return readingPlace(bookID, v), nil
}

// readingSetPosition is glossa.reading.setPosition. The move is the reader's own book.set_position, so it is in the change history
// like any move. askedAt is when the plugin asked: the reader follows a move only when the person has not moved since.
func (r *Runtime) readingSetPosition(ctx context.Context, bookID string, place map[string]any, askedAt int64) (any, error) {
	p := map[string]any{"item_id": bookID, "asked_at": askedAt}
	for k, v := range place {
		switch k {
		case "spine", "page":
			n, ok := v.(float64)
			if !ok || n < 0 || n != float64(int(n)) || n > 1e7 {
				return nil, fmt.Errorf("%s is a whole number from 0", k)
			}
			p[k] = int(n)
		case "cfi":
			s, ok := v.(string)
			if !ok || len(s) > maxCFILen {
				return nil, fmt.Errorf("cfi is text of up to %d characters", maxCFILen)
			}
			p[k] = s
		default:
			return nil, fmt.Errorf("%q is not part of a place (use spine, cfi or page)", k)
		}
	}
	v, err := r.runItem(withActor(ctx, r.m.ID), "book.set_place", p)
	if err != nil {
		return nil, err
	}
	return readingPlace(bookID, v), nil
}

// readingSessions is glossa.reading.sessions: the sessions that ended at or after since, oldest first.
func (r *Runtime) readingSessions(ctx context.Context, opts map[string]any) (any, error) {
	p := map[string]any{}
	if n, ok := opts["since"].(float64); ok && n > 0 {
		p["since"] = int64(n)
	}
	if n, ok := opts["limit"].(float64); ok && n >= 1 {
		p["limit"] = int(min(n, maxSessionsListed))
	}
	v, err := r.runItem(ctx, "book.reading_sessions", p)
	if err != nil {
		return nil, err
	}
	list, _ := v.([]any)
	out := make([]map[string]any, 0, len(list))
	for _, e := range list {
		s := obj(e)
		out = append(out, map[string]any{"id": s["id"], "bookId": s["item_id"], "start": s["started_at"], "end": s["ended_at"], "seconds": s["seconds"]})
	}
	return out, nil
}

// readingChanged: telling the plugins ---------------------------------------------------------------------------------

// ReadingWindow is the least time between two calls of a plugin's readingChanged for one book.
const ReadingWindow = time.Minute

// debouncer lets one thing through at once and then at most once in a window per key. A change that arrives inside the window
// is not lost: one call is kept for the end of the window, so the plugin hears of the last change within a minute.
type debouncer struct {
	window time.Duration
	now    func() time.Time
	after  func(d time.Duration, f func()) (stop func())

	mu      sync.Mutex
	last    map[string]time.Time
	pending map[string]func() // a call waiting for the end of the window, with how to cancel it
	closed  bool
}

func newDebouncer(window time.Duration) *debouncer {
	return &debouncer{window: window, now: time.Now, last: map[string]time.Time{}, pending: map[string]func(){},
		after: func(d time.Duration, f func()) func() {
			t := time.AfterFunc(d, f)
			return func() { t.Stop() }
		}}
}

// note says the key changed. run is called at once if the window is open, or once when it ends if it is not. It is called on its
// own goroutine, never while the lock is held.
func (d *debouncer) note(key string, run func()) {
	d.mu.Lock()
	if d.closed || d.pending[key] != nil {
		d.mu.Unlock()
		return
	}
	now := d.now()
	last, seen := d.last[key]
	if !seen || now.Sub(last) >= d.window {
		d.last[key] = now
		d.prune(now)
		d.mu.Unlock()
		run()
		return
	}
	d.pending[key] = d.after(last.Add(d.window).Sub(now), func() {
		d.mu.Lock()
		delete(d.pending, key)
		if d.closed {
			d.mu.Unlock()
			return
		}
		d.last[key] = d.now()
		d.mu.Unlock()
		run()
	})
	d.mu.Unlock()
}

// prune forgets keys that have been quiet for many windows, so the map does not grow with every book ever opened.
func (d *debouncer) prune(now time.Time) {
	if len(d.last) < 256 {
		return
	}
	for k, t := range d.last {
		if d.pending[k] == nil && now.Sub(t) > 10*d.window {
			delete(d.last, k)
		}
	}
}

// close drops the calls that are waiting.
func (d *debouncer) close() {
	d.mu.Lock()
	d.closed = true
	for k, stop := range d.pending {
		stop()
		delete(d.pending, k)
	}
	d.mu.Unlock()
}

// watchReading hooks the manager to the reader's commands: plugins with the reading permission hear that a position or a session
// changed, and an open book hears that a plugin moved it.
func (m *Manager) watchReading(r *command.Registry) {
	for _, id := range []string{"book.set_position", "book.set_place", "book.reading_beat"} {
		r.AfterRun(id, m.readingHook)
	}
	r.AfterRun("book.set_place", m.movedHook)
}

// readingHook hears that a position or a session changed (the reader's commands, through Registry.AfterRun) and tells the plugins
// that asked for it: those that are on, hold the reading permission as the person approved it, and are not the plugin that made the
// change. Each hears of a book at most once a minute.
func (m *Manager) readingHook(ctx context.Context, env *command.Env, params json.RawMessage, result any) {
	if env == nil || env.Store == nil || m.AllOff() {
		return
	}
	var p struct {
		ItemID string `json:"item_id"`
	}
	if json.Unmarshal(params, &p) != nil || p.ItemID == "" {
		return
	}
	actor := actorOf(ctx)
	for _, e := range m.installed() {
		if !e.State.Enabled || e.Manifest.Kind == KindTheme || e.Manifest.Kind == KindSync || e.Manifest.ID == actor {
			continue
		}
		if !slices.Contains(e.grantedNow(), PermReading) || !slices.Contains(e.Manifest.Permissions, PermReading) {
			continue
		}
		id, book := e.Manifest.ID, p.ItemID
		m.reading.note(id+"|"+book, func() { m.deliverReading(env, id, book) })
	}
}

// deliverReading calls the plugin's readingChanged(bookId), if it has one. It never fails anything: a plugin that is slow, stopped
// or has no such handler is simply not told.
func (m *Manager) deliverReading(env *command.Env, id, book string) {
	m.rwg.Add(1)
	go func() {
		defer m.rwg.Done()
		rt, err := m.runtime(env, id)
		if err != nil || !rt.Has("readingChanged") {
			return
		}
		ctx, cancel := context.WithTimeout(m.rctx, 30*time.Second)
		defer cancel()
		if _, err := rt.Call(ctx, "readingChanged", book); err != nil && m.rctx.Err() == nil {
			logLine("warn", id, "its readingChanged() did not finish: "+err.Error())
		}
	}()
}

// movedEvent tells the interface that a plugin (or anything else) moved a book's saved place, so an open book can follow it when the
// person has not moved since askedAt (the interface decides).
func (m *Manager) movedHook(_ context.Context, _ *command.Env, params json.RawMessage, result any) {
	if m.Emit == nil {
		return
	}
	var p struct {
		ItemID  string `json:"item_id"`
		AskedAt int64  `json:"asked_at"`
	}
	if json.Unmarshal(params, &p) != nil || p.ItemID == "" {
		return
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return
	}
	var pl struct {
		Spine     *int  `json:"spine"`
		Page      *int  `json:"page"`
		Para      int   `json:"para"`
		UpdatedAt int64 `json:"updated_at"`
	}
	if json.Unmarshal(raw, &pl) != nil {
		return
	}
	section := 0
	switch {
	case pl.Spine != nil:
		section = *pl.Spine + 1
	case pl.Page != nil:
		section = *pl.Page + 1
	default:
		section = 1
	}
	asked := p.AskedAt
	if asked == 0 {
		asked = pl.UpdatedAt
	}
	m.Emit("book:moved", map[string]any{"item_id": p.ItemID, "section": section, "para": pl.Para, "asked_at": asked})
}
