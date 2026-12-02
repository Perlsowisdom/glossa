package connect

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/store"
)

type fakeSyncer struct {
	mu       sync.Mutex
	usable   bool
	calls    []SyncReason
	outcome  SyncOutcome
	err      error
	hold     chan struct{} // when set, Sync waits for it
	started  chan struct{}
	resolved []string
}

func (f *fakeSyncer) Usable(context.Context, *command.Env) bool { return f.usable }
func (f *fakeSyncer) Sync(_ context.Context, _ *command.Env, r SyncReason) (SyncOutcome, error) {
	f.mu.Lock()
	f.calls = append(f.calls, r)
	f.mu.Unlock()
	if f.started != nil {
		f.started <- struct{}{}
	}
	if f.hold != nil {
		<-f.hold
	}
	return f.outcome, f.err
}
func (f *fakeSyncer) Resolve(_ context.Context, _ *command.Env, c Conflict, choice string) error {
	f.mu.Lock()
	f.resolved = append(f.resolved, c.ItemID+":"+choice)
	f.mu.Unlock()
	return nil
}

// fakeConn is a Go connection that can sync; the runner finds it through the registry.
type fakeConn struct {
	id, name string
	*fakeSyncer
}

func (c fakeConn) ID() string                                       { return c.id }
func (c fakeConn) Name() string                                     { return c.name }
func (c fakeConn) SignIn() SignIn                                   { return SignInApp }
func (c fakeConn) Capabilities() []Capability                       { return []Capability{CanImport} }
func (c fakeConn) Sends() string                                    { return "Nothing." }
func (c fakeConn) Key() *KeyInfo                                    { return nil }
func (c fakeConn) Test(context.Context, Config) (TestResult, error) { return TestResult{OK: true}, nil }

type runnerRig struct {
	reg *command.Registry
	env *command.Env
	svc *Service
}

func newRunnerRig(t *testing.T, conns ...Connection) *runnerRig {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	reg := command.NewRegistry()
	svc := Register(reg, secrets.NewMemory(), conns...)
	return &runnerRig{reg: reg, env: &command.Env{Store: s}, svc: svc}
}

func (g *runnerRig) run(t *testing.T, id string, params any, out any) error {
	t.Helper()
	raw, _ := json.Marshal(params)
	res, err := g.reg.Run(context.Background(), g.env, id, raw)
	if err != nil {
		return err
	}
	if out != nil {
		b, _ := json.Marshal(res)
		return json.Unmarshal(b, out)
	}
	return nil
}

func (g *runnerRig) turnOn(t *testing.T, id string) {
	t.Helper()
	if err := g.run(t, "connect.enable", map[string]string{"id": id}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSummaryLine(t *testing.T) {
	cases := []struct {
		o    SyncOutcome
		want string
	}{
		{SyncOutcome{Checked: 12, UpdatedThere: 3, UpdatedHere: 2, Conflicts: []Conflict{{}}}, "Synced 12 with Any: 3 updated there, 2 updated here, 1 needs you"},
		{SyncOutcome{Checked: 5}, "Synced 5 with Any: nothing had changed"},
		{SyncOutcome{Checked: 4, Conflicts: []Conflict{{}, {}}}, "Synced 4 with Any: 2 need you"},
		{SyncOutcome{UpdatedHere: 2}, "Synced 2 with Any: 2 updated here"},
	}
	for _, c := range cases {
		if got := Summary("Any", c.o); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

func TestSyncNowSaysWhatChanged(t *testing.T) {
	fs := &fakeSyncer{usable: true, outcome: SyncOutcome{Checked: 12, UpdatedThere: 3, UpdatedHere: 2,
		Conflicts: []Conflict{{Kind: "note", ItemID: "n1", Title: "A note", GlossaExcerpt: "mine", TheirsExcerpt: "theirs"}}}}
	g := newRunnerRig(t, fakeConn{"fake", "Fake", fs})
	g.turnOn(t, "fake")
	var run SyncRun
	if err := g.run(t, "connect.sync_now", map[string]string{"id": "fake"}, &run); err != nil {
		t.Fatal(err)
	}
	if run.Message != "Synced 12 with Fake: 3 updated there, 2 updated here, 1 needs you" || len(run.Conflicts) != 1 || run.Conflicts[0].Source != "fake" {
		t.Fatalf("%+v", run)
	}
	if len(fs.calls) != 1 || fs.calls[0] != SyncNow {
		t.Fatal(fs.calls)
	}
	var list ConflictsOut
	g.run(t, "connect.sync_conflicts", nil, &list)
	if len(list.Conflicts) != 1 || list.Conflicts[0].ItemID != "n1" {
		t.Fatal(list)
	}
	// Keep both settles it and takes it off the list.
	if err := g.run(t, "connect.sync_resolve", ResolveParams{ID: "fake", Kind: "note", ItemID: "n1", Choice: "both"}, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Conflicts) != 0 || len(fs.resolved) != 1 || fs.resolved[0] != "n1:both" {
		t.Fatalf("%v %v", list, fs.resolved)
	}
	if err := g.run(t, "connect.sync_resolve", ResolveParams{ID: "fake", Kind: "note", ItemID: "n1", Choice: "both"}, nil); err == nil {
		t.Fatal("a settled conflict was settled again")
	}
}

func TestSyncNowNeedsTheConnectionOn(t *testing.T) {
	g := newRunnerRig(t, fakeConn{"fake", "Fake", &fakeSyncer{usable: true}})
	if err := g.run(t, "connect.sync_now", map[string]string{"id": "fake"}, nil); err == nil || !strings.Contains(err.Error(), "not ready") {
		t.Fatal(err)
	}
	var l []SyncInfo
	g.run(t, "connect.sync_list", nil, &l)
	if len(l) != 1 || l[0].Usable || !l[0].OnOpen {
		t.Fatalf("%+v", l)
	}
	if err := g.run(t, "connect.sync_now", map[string]string{"id": "nothing"}, nil); err == nil {
		t.Fatal("a connection that cannot sync was synced")
	}
}

func TestOneSyncAtATimePerConnection(t *testing.T) {
	fs := &fakeSyncer{usable: true, hold: make(chan struct{}), started: make(chan struct{}, 1)}
	g := newRunnerRig(t, fakeConn{"fake", "Fake", fs})
	g.turnOn(t, "fake")
	done := make(chan error, 1)
	go func() { done <- g.run(t, "connect.sync_now", map[string]string{"id": "fake"}, nil) }()
	<-fs.started
	err := g.run(t, "connect.sync_now", map[string]string{"id": "fake"}, nil)
	if err == nil || !strings.Contains(err.Error(), "Already syncing with Fake.") {
		t.Fatal(err)
	}
	close(fs.hold)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the first sync did not finish")
	}
}

func TestSyncWhenGlossaOpens(t *testing.T) {
	a := &fakeSyncer{usable: true, outcome: SyncOutcome{Checked: 2, UpdatedHere: 1}}
	b := &fakeSyncer{usable: true}
	c := &fakeSyncer{usable: false} // on, but not ready
	d := &fakeSyncer{usable: true}  // ready, but its connection is off
	bad := &fakeSyncer{usable: true, err: errors.New("it is not answering")}
	g := newRunnerRig(t, fakeConn{"a", "Alpha", a}, fakeConn{"b", "Beta", b}, fakeConn{"c", "Gamma", c}, fakeConn{"d", "Delta", d}, fakeConn{"e", "Epsilon", bad})
	for _, id := range []string{"a", "b", "c", "e"} {
		g.turnOn(t, id)
	}
	// Beta's per-device switch is off.
	if err := g.run(t, "connect.sync_set_on_open", SyncOnOpenParams{ID: "b", On: false}, nil); err != nil {
		t.Fatal(err)
	}
	var out StartOut
	if err := g.run(t, "connect.sync_start", nil, &out); err != nil {
		t.Fatal(err)
	}
	if len(a.calls) != 1 || a.calls[0] != SyncStart || len(b.calls) != 0 || len(c.calls) != 0 || len(d.calls) != 0 || len(bad.calls) != 1 {
		t.Fatalf("a=%v b=%v c=%v d=%v e=%v", a.calls, b.calls, c.calls, d.calls, bad.calls)
	}
	if len(out.Runs) != 2 || out.Runs[0].Message != "Synced 2 with Alpha: 1 updated here" || !out.Runs[1].Failed || !strings.Contains(out.Runs[1].Message, "Could not sync with Epsilon") {
		t.Fatalf("%+v", out.Runs)
	}
	// Once per session: a second start does nothing.
	g.run(t, "connect.sync_start", nil, &out)
	if len(out.Runs) != 0 || len(a.calls) != 1 {
		t.Fatalf("it ran twice: %+v %v", out.Runs, a.calls)
	}
	// The switch is kept per device, and on by default.
	var l []SyncInfo
	g.run(t, "connect.sync_list", nil, &l)
	for _, i := range l {
		if i.ID == "b" && i.OnOpen || i.ID == "a" && !i.OnOpen {
			t.Fatalf("%+v", i)
		}
	}
	if !store.PerDevice("settings", `["connect.sync_on_open.b"]`) {
		t.Fatal("the switch would travel to other devices")
	}
}

func TestASkippedSyncIsQuietAndLastSyncedIsKeptOnThisDevice(t *testing.T) {
	fs := &fakeSyncer{usable: true, outcome: SyncOutcome{Skipped: "Any wasn't open when Glossa started."}}
	g := newRunnerRig(t, fakeConn{"fake", "Fake", fs})
	g.turnOn(t, "fake")
	var out StartOut
	if err := g.run(t, "connect.sync_start", nil, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Runs) != 0 {
		t.Fatalf("a skipped sync showed a summary: %+v", out.Runs)
	}
	var l []SyncInfo
	g.run(t, "connect.sync_list", nil, &l)
	if l[0].Last != "Any wasn't open when Glossa started." || l[0].LastAt != 0 {
		t.Fatalf("a skipped sync counts as synced: %+v", l[0])
	}
	// Pressing Sync now says why it skipped.
	var run SyncRun
	g.run(t, "connect.sync_now", map[string]string{"id": "fake"}, &run)
	if run.Message != "Any wasn't open when Glossa started." {
		t.Fatalf("%+v", run)
	}
	// A real sync keeps its time, per device, and the items it changed.
	fs.outcome = SyncOutcome{Checked: 1, UpdatedHere: 1, Changed: []ItemRef{{Kind: "note", ItemID: "n1"}}}
	g.run(t, "connect.sync_now", map[string]string{"id": "fake"}, &run)
	if len(run.Changed) != 1 || run.Changed[0].ItemID != "n1" {
		t.Fatalf("%+v", run)
	}
	g.run(t, "connect.sync_list", nil, &l)
	if l[0].LastAt == 0 {
		t.Fatal("the time of the last sync was not kept")
	}
	if !store.PerDevice("settings", `["connect.sync_last.fake"]`) {
		t.Fatal("the time would travel to other devices")
	}
}

// A connection that only brings things in can start with the sync at open turned off, and can be asked to look at
// everything again; the person can still turn the switch on.
func TestASourceCanStartWithTheSyncAtOpenOffAndBeAskedForEverything(t *testing.T) {
	f := &fakeSyncer{usable: true, outcome: SyncOutcome{Checked: 3, UpdatedHere: 1}}
	g := newRunnerRig(t)
	g.svc.AddSyncProvider(func() []SyncSource {
		return []SyncSource{{ID: "in", Name: "Inbound", Syncer: f, OnOpenOff: true}}
	})
	var out StartOut
	if err := g.run(t, "connect.sync_start", nil, &out); err != nil || len(f.calls) != 0 {
		t.Fatalf("it synced at open although its default is off: %v %v", f.calls, err)
	}
	var l []SyncInfo
	g.run(t, "connect.sync_list", nil, &l)
	if len(l) != 1 || l[0].OnOpen {
		t.Fatalf("%+v", l)
	}
	var run SyncRun
	if err := g.run(t, "connect.sync_now", SyncNowParams{ID: "in", All: true}, &run); err != nil || len(f.calls) != 1 || f.calls[0] != SyncAll || run.Message != "Synced 3 with Inbound: 1 updated here" {
		t.Fatalf("%v %+v %v", f.calls, run, err)
	}
}
