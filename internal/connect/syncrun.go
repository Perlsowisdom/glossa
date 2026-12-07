package connect

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// The shared part of keeping a connection in step (T46 part 3, built in T48 so connections only plug in): one
// runner for "Sync now" and for the sync once at the start of each session, one summary line, and one list of
// the conflicts that need the person. Connections change items only through their own commands; the runner
// never shows a dialog and never blocks start.

// SyncReason says why a sync runs.
type SyncReason string

const (
	SyncNow   SyncReason = "now"   // the person pressed Sync now
	SyncStart SyncReason = "start" // once when Glossa opens
	SyncAll   SyncReason = "all"   // Sync now, looking at everything again and not only what changed (a button the plugin declared)
)

// Conflict is an item that changed on both sides. Glossa asks the person, with the two excerpts.
type Conflict struct {
	Source        string `json:"source" desc:"The connection's id"`
	Kind          string `json:"kind" enum:"note,sermon,highlight,book"`
	ItemID        string `json:"item_id"`
	Title         string `json:"title"`
	GlossaExcerpt string `json:"glossa_excerpt"`
	TheirsExcerpt string `json:"theirs_excerpt"`
	// Choices words the three choices for this item when the connection's own words fit better than the usual ones
	// (a connection that only brings things in: "Use Readwise's text", "Keep mine"). Keys are glossa, theirs and both.
	Choices map[string]ChoiceWords `json:"choices,omitempty"`
	// Removed is set when the other side's item is gone (deleted or in its bin). The person is then offered
	// "Send again" (choice glossa) and "Unlink" (choice theirs) instead of the usual three. Nothing is deleted.
	Removed bool `json:"removed,omitempty"`
}

// ChoiceWords is one choice's label and the sentence under it.
type ChoiceWords struct {
	Label string `json:"label"`
	Hint  string `json:"hint,omitempty"`
}

// ItemRef names a Glossa item.
type ItemRef struct {
	Kind   string `json:"kind" enum:"note,sermon,highlight,book"`
	ItemID string `json:"item_id"`
}

// SyncOutcome is what one sync did.
type SyncOutcome struct {
	Checked      int
	UpdatedThere int
	UpdatedHere  int
	Conflicts    []Conflict
	// Skipped is set when the sync could not run and that is not a failure (the other program is not open when
	// Glossa starts). It says why in a sentence; no summary is shown, and the card keeps the sentence.
	Skipped string
	// Changed are the Glossa items the sync changed, so an open page can reload (or count as changed, when the
	// person has unsaved edits in it).
	Changed []ItemRef
}

// Choices for settling a conflict.
const (
	KeepGlossas = "glossa"
	KeepTheirs  = "theirs"
	KeepBoth    = "both"
)

// Syncer is an optional extra for a connection that can keep items in step (like DisableHook). Changes are
// decided with syncutil.Decide, so every connection follows the same rule.
type Syncer interface {
	// Usable says whether it can sync now: it is on and signed in, with a vault or key where one is needed.
	Usable(ctx context.Context, env *command.Env) bool
	Sync(ctx context.Context, env *command.Env, reason SyncReason) (SyncOutcome, error)
	// Resolve settles one conflict with one of the choices above.
	Resolve(ctx context.Context, env *command.Env, c Conflict, choice string) error
}

// SyncSource is one connection that can sync, as the runner sees it.
type SyncSource struct {
	ID     string
	Name   string
	Syncer Syncer
	// OnOpenOff makes the sync when Glossa opens start turned off for this connection (the person can turn it on).
	OnOpenOff bool
}

// SyncProvider lists the sources at the moment of asking, so plugins turned on or off are found.
type SyncProvider func() []SyncSource

// Runner runs the syncs.
type Runner struct {
	svc *Service

	mu        sync.Mutex
	providers []SyncProvider
	prepare   []func(context.Context, *command.Env)
	busy      map[string]*sync.Mutex
	conflicts map[string][]Conflict
	last      map[string]string
	started   bool
}

func newRunner(s *Service) *Runner {
	return &Runner{svc: s, busy: map[string]*sync.Mutex{}, conflicts: map[string][]Conflict{}, last: map[string]string{}}
}

// AddSyncPrepare adds something to run before the runner looks at its sources (once per library each session is the
// plugin host's own business): it is how the plugins that ship with Glossa are installed, and what the connections
// they replace kept is carried into them, before the first sync of a session.
func (s *Service) AddSyncPrepare(p func(ctx context.Context, env *command.Env)) {
	s.runner.mu.Lock()
	s.runner.prepare = append(s.runner.prepare, p)
	s.runner.mu.Unlock()
}

func (r *Runner) prep(ctx context.Context, env *command.Env) {
	r.mu.Lock()
	ps := append([]func(context.Context, *command.Env){}, r.prepare...)
	r.mu.Unlock()
	for _, p := range ps {
		p(ctx, env)
	}
}

// AddSyncProvider adds plugins (or anything else) as sources.
func (s *Service) AddSyncProvider(p SyncProvider) {
	s.runner.mu.Lock()
	s.runner.providers = append(s.runner.providers, p)
	s.runner.mu.Unlock()
}

// Runner is the sync runner.
func (s *Service) Runner() *Runner { return s.runner }

// withSwitch makes a Go connection usable only while its own switch is on.
type goSource struct {
	svc  *Service
	id   string
	sync Syncer
}

func (g goSource) Usable(ctx context.Context, env *command.Env) bool {
	cfg, err := g.svc.Config(ctx, env, g.id)
	return err == nil && cfg.Enabled && g.sync.Usable(ctx, env)
}
func (g goSource) Sync(ctx context.Context, env *command.Env, r SyncReason) (SyncOutcome, error) {
	if _, err := g.svc.Require(ctx, env, g.id); err != nil {
		return SyncOutcome{}, err
	}
	return g.sync.Sync(ctx, env, r)
}
func (g goSource) Resolve(ctx context.Context, env *command.Env, c Conflict, choice string) error {
	return g.sync.Resolve(ctx, env, c, choice)
}

func (r *Runner) sources() []SyncSource {
	var out []SyncSource
	for _, c := range r.svc.reg.List() {
		if sy, ok := c.(Syncer); ok {
			out = append(out, SyncSource{ID: c.ID(), Name: c.Name(), Syncer: goSource{r.svc, c.ID(), sy}})
		}
	}
	r.mu.Lock()
	ps := append([]SyncProvider(nil), r.providers...)
	r.mu.Unlock()
	for _, p := range ps {
		out = append(out, p()...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (r *Runner) find(id string) (SyncSource, bool) {
	for _, s := range r.sources() {
		if s.ID == id {
			return s, true
		}
	}
	return SyncSource{}, false
}

const syncOpenPrefix = "connect.sync_on_open."

// onOpen reads the per-device switch "Sync with <name> when Glossa opens". It is on unless turned off.
func (r *Runner) onOpen(ctx context.Context, env *command.Env, id string, dflt bool) bool {
	if env == nil || env.Store == nil {
		return false
	}
	var raw string
	err := env.Store.QueryRow(ctx, `SELECT value_json FROM settings WHERE key = ?`, syncOpenPrefix+id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		return dflt
	}
	var v struct {
		On bool `json:"on"`
	}
	if json.Unmarshal([]byte(raw), &v) != nil {
		return dflt
	}
	return v.On
}

func (r *Runner) setOnOpen(ctx context.Context, env *command.Env, id string, on bool) error {
	raw, _ := json.Marshal(struct {
		On bool `json:"on"`
	}{on})
	key := syncOpenPrefix + id
	return env.Store.Write(ctx, "connect.sync.set_on_open", func(tx *store.Tx) error {
		k := store.Row{"key": key}
		if _, err := tx.Get("settings", k); errors.Is(err, store.ErrNotFound) {
			return tx.Create("settings", store.Row{"key": key, "value_json": string(raw)})
		} else if err != nil {
			return err
		}
		return tx.Update("settings", k, store.Row{"value_json": string(raw)})
	})
}

// SyncRun is what one sync said.
type SyncRun struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Message   string     `json:"message" desc:"The one summary line, such as \"Synced 12 with Any: 3 updated there, 2 updated here, 1 needs you\""`
	Failed    bool       `json:"failed,omitempty"`
	Skipped   string     `json:"skipped,omitempty" desc:"Why nothing was synced, when that is not a failure"`
	Changed   []ItemRef  `json:"changed" desc:"The Glossa items this sync changed, so an open page can reload"`
	Conflicts []Conflict `json:"conflicts"`
}

// Summary is the one line a sync ends with.
func Summary(name string, o SyncOutcome) string {
	checked := o.Checked
	if checked < o.UpdatedThere+o.UpdatedHere+len(o.Conflicts) {
		checked = o.UpdatedThere + o.UpdatedHere + len(o.Conflicts)
	}
	var parts []string
	if o.UpdatedThere > 0 {
		parts = append(parts, fmt.Sprintf("%d updated there", o.UpdatedThere))
	}
	if o.UpdatedHere > 0 {
		parts = append(parts, fmt.Sprintf("%d updated here", o.UpdatedHere))
	}
	if n := len(o.Conflicts); n > 0 {
		parts = append(parts, fmt.Sprintf("%d needs you", n))
		if n > 1 {
			parts[len(parts)-1] = fmt.Sprintf("%d need you", n)
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("Synced %d with %s: nothing had changed", checked, name)
	}
	return fmt.Sprintf("Synced %d with %s: %s", checked, name, strings.Join(parts, ", "))
}

// run syncs one source. A second sync with the same connection while one runs is refused, not queued.
func (r *Runner) run(ctx context.Context, env *command.Env, src SyncSource, reason SyncReason) (SyncRun, error) {
	r.mu.Lock()
	mu := r.busy[src.ID]
	if mu == nil {
		mu = &sync.Mutex{}
		r.busy[src.ID] = mu
	}
	r.mu.Unlock()
	if !mu.TryLock() {
		return SyncRun{}, command.Errorf("busy", "Already syncing with %s.", src.Name)
	}
	defer mu.Unlock()
	res := SyncRun{ID: src.ID, Name: src.Name, Conflicts: []Conflict{}, Changed: []ItemRef{}}
	out, err := src.Syncer.Sync(ctx, env, reason)
	if err != nil {
		res.Failed = true
		var ce *command.Error
		msg := err.Error()
		if errors.As(err, &ce) {
			msg = ce.Message
		}
		res.Message = fmt.Sprintf("Could not sync with %s. %s", src.Name, msg)
		return res, err
	}
	if out.Skipped != "" {
		res.Skipped = out.Skipped
		if reason != SyncStart {
			res.Message = out.Skipped
		}
		r.mu.Lock()
		r.last[src.ID] = out.Skipped
		r.mu.Unlock()
		return res, nil
	}
	for i := range out.Conflicts {
		out.Conflicts[i].Source = src.ID
	}
	res.Message = Summary(src.Name, out)
	res.Conflicts = append(res.Conflicts, out.Conflicts...)
	res.Changed = append(res.Changed, out.Changed...)
	r.mu.Lock()
	r.conflicts[src.ID] = out.Conflicts // the list of a connection is what its latest sync found
	r.last[src.ID] = res.Message
	r.mu.Unlock()
	r.saveLast(ctx, env, src.ID)
	return res, nil
}

const syncLastPrefix = "connect.sync_last."

// saveLast remembers when a sync last finished, per device, for "Last synced: …".
func (r *Runner) saveLast(ctx context.Context, env *command.Env, id string) {
	if env == nil || env.Store == nil {
		return
	}
	raw, _ := json.Marshal(struct {
		At int64 `json:"at"`
	}{time.Now().UnixMilli()})
	key := syncLastPrefix + id
	_ = env.Store.Write(ctx, "connect.sync_last", func(tx *store.Tx) error {
		k := store.Row{"key": key}
		if _, err := tx.Get("settings", k); errors.Is(err, store.ErrNotFound) {
			return tx.Create("settings", store.Row{"key": key, "value_json": string(raw)})
		} else if err != nil {
			return err
		}
		return tx.Update("settings", k, store.Row{"value_json": string(raw)})
	})
}

// lastAt is when the last sync finished (Unix milliseconds), or 0.
func (r *Runner) lastAt(ctx context.Context, env *command.Env, id string) int64 {
	if env == nil || env.Store == nil {
		return 0
	}
	var raw string
	if env.Store.QueryRow(ctx, `SELECT value_json FROM settings WHERE key = ?`, syncLastPrefix+id).Scan(&raw) != nil {
		return 0
	}
	var v struct {
		At int64 `json:"at"`
	}
	_ = json.Unmarshal([]byte(raw), &v)
	return v.At
}

// Start runs the sync of each usable connection whose switch is on, once per session. It is for the app to
// call after the library loads, in the background: it never blocks, never shows a dialog, and reports failures
// in the summaries instead of stopping.
func (r *Runner) Start(ctx context.Context, env *command.Env) []SyncRun {
	r.prep(ctx, env)
	r.mu.Lock()
	if r.started {
		r.mu.Unlock()
		return nil
	}
	r.started = true
	r.mu.Unlock()
	var runs []SyncRun
	for _, src := range r.sources() {
		if !r.onOpen(ctx, env, src.ID, !src.OnOpenOff) || !src.Syncer.Usable(ctx, env) {
			continue
		}
		res, err := r.run(ctx, env, src, SyncStart)
		if err != nil {
			slog.Warn("sync when opening failed", "connection", src.ID, "error", err)
		}
		if res.Message != "" {
			runs = append(runs, res)
		}
	}
	return runs
}

// commands ------------------------------------------------------------------------------------------------

// SyncInfo is a connection that can sync.
type SyncInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Usable    bool   `json:"usable" desc:"On and signed in: Sync now can run"`
	OnOpen    bool   `json:"on_open" desc:"Whether it syncs when Glossa opens (per device)"`
	Last      string `json:"last,omitempty" desc:"What the last sync this session said"`
	LastAt    int64  `json:"last_at,omitempty" desc:"When the last sync finished (Unix milliseconds), kept on this device"`
	Conflicts int    `json:"conflicts" desc:"How many items wait for a decision"`
}

func (r *Runner) list(ctx context.Context, env *command.Env, _ struct{}) ([]SyncInfo, error) {
	r.prep(ctx, env)
	out := []SyncInfo{}
	for _, s := range r.sources() {
		r.mu.Lock()
		last, n := r.last[s.ID], len(r.conflicts[s.ID])
		r.mu.Unlock()
		out = append(out, SyncInfo{ID: s.ID, Name: s.Name, Usable: s.Syncer.Usable(ctx, env), OnOpen: r.onOpen(ctx, env, s.ID, !s.OnOpenOff), Last: last, LastAt: r.lastAt(ctx, env, s.ID), Conflicts: n})
	}
	return out, nil
}

// SyncNowParams chooses the connection and whether to look at everything again.
type SyncNowParams struct {
	ID  string `json:"id" required:"true" desc:"Connection ID, from connect.sync.list"`
	All bool   `json:"all,omitempty" desc:"Look at everything again, not only what changed since the last sync (for a connection that offers it, such as importing everything from Readwise again)"`
}

func (r *Runner) syncNow(ctx context.Context, env *command.Env, p SyncNowParams) (SyncRun, error) {
	r.prep(ctx, env)
	src, ok := r.find(p.ID)
	if !ok {
		return SyncRun{}, command.Errorf("not_found", "no connection %q can sync", p.ID)
	}
	if !src.Syncer.Usable(ctx, env) {
		return SyncRun{}, command.Errorf("off", "%s is not ready to sync. Turn it on and finish its settings first.", src.Name)
	}
	reason := SyncNow
	if p.All {
		reason = SyncAll
	}
	res, err := r.run(ctx, env, src, reason)
	if err != nil {
		var ce *command.Error
		if errors.As(err, &ce) {
			return res, ce
		}
		return res, command.Errorf("failed", "%s", res.Message)
	}
	return res, nil
}

// SyncOnOpenParams is the switch.
type SyncOnOpenParams struct {
	ID string `json:"id" required:"true" desc:"The connection's id"`
	On bool   `json:"on" desc:"Sync with this connection when Glossa opens"`
}

func (r *Runner) setOpen(ctx context.Context, env *command.Env, p SyncOnOpenParams) ([]SyncInfo, error) {
	if _, ok := r.find(p.ID); !ok {
		return nil, command.Errorf("not_found", "no connection %q can sync", p.ID)
	}
	if err := r.setOnOpen(ctx, env, p.ID, p.On); err != nil {
		return nil, err
	}
	return r.list(ctx, env, struct{}{})
}

// StartOut is what the sync at the start of a session said.
type StartOut struct {
	Runs []SyncRun `json:"runs"`
}

func (r *Runner) start(ctx context.Context, env *command.Env, _ struct{}) (StartOut, error) {
	runs := r.Start(ctx, env)
	if runs == nil {
		runs = []SyncRun{}
	}
	return StartOut{Runs: runs}, nil
}

// ConflictsOut is the one list of conflicts.
type ConflictsOut struct {
	Conflicts []Conflict `json:"conflicts"`
}

func (r *Runner) conflictList(context.Context, *command.Env, struct{}) (ConflictsOut, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := ConflictsOut{Conflicts: []Conflict{}}
	for _, s := range r.sourcesLocked() {
		out.Conflicts = append(out.Conflicts, r.conflicts[s]...)
	}
	return out, nil
}

func (r *Runner) sourcesLocked() []string {
	ids := make([]string, 0, len(r.conflicts))
	for id := range r.conflicts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// ResolveParams settles one conflict.
type ResolveParams struct {
	ID     string `json:"id" required:"true" desc:"The connection"`
	Kind   string `json:"kind" required:"true" desc:"What kind of item it is: note or sermon"`
	ItemID string `json:"item_id" required:"true" desc:"The item's id"`
	Choice string `json:"choice" required:"true" enum:"glossa,theirs,both" desc:"Keep Glossa's, keep theirs, or keep both"`
}

func (r *Runner) resolve(ctx context.Context, env *command.Env, p ResolveParams) (ConflictsOut, error) {
	src, ok := r.find(p.ID)
	if !ok {
		return ConflictsOut{}, command.Errorf("not_found", "no connection %q can sync", p.ID)
	}
	r.mu.Lock()
	var c *Conflict
	for i := range r.conflicts[p.ID] {
		if x := r.conflicts[p.ID][i]; x.Kind == p.Kind && x.ItemID == p.ItemID {
			c = &x
			break
		}
	}
	r.mu.Unlock()
	if c == nil {
		return ConflictsOut{}, command.Errorf("not_found", "that item is not waiting for a decision")
	}
	if err := src.Syncer.Resolve(ctx, env, *c, p.Choice); err != nil {
		return ConflictsOut{}, err
	}
	r.mu.Lock()
	kept := r.conflicts[p.ID][:0:0]
	for _, x := range r.conflicts[p.ID] {
		if !(x.Kind == p.Kind && x.ItemID == p.ItemID) {
			kept = append(kept, x)
		}
	}
	r.conflicts[p.ID] = kept
	r.mu.Unlock()
	return r.conflictList(ctx, env, struct{}{})
}

func (r *Runner) commands() []command.Command {
	return []command.Command{
		command.Define("connect.sync.list", "List the connections that can sync, whether each is ready, whether it syncs when Glossa opens, and what its last sync said. Never uses the network.", false, r.list),
		command.Define("connect.sync.now", "Sync with one connection now and say in one line what changed. Items that changed on both sides are not touched: they go to the conflict list.", false, r.syncNow),
		command.Define("connect.sync.set_on_open", "Turn \"Sync with this connection when Glossa opens\" on or off, for this device. It is on by default.", false, r.setOpen),
		command.Define("connect.sync.start", "Run the sync that happens once at the start of a session, for each ready connection whose switch is on. The app calls it in the background after the library loads; a second call in the same session does nothing.", false, r.start),
		command.Define("connect.sync.conflicts", "List the items that changed on both sides during a sync and wait for a decision.", false, r.conflictList),
		command.Define("connect.sync.resolve", "Settle one conflict: keep Glossa's text, keep the other side's, or keep both.", false, r.resolve),
	}
}
