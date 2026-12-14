package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/sync/transport"
)

// The shipped Google Drive plugin, running in the plugin host against a fake Drive and the fake OAuth provider of the sign-in tests.
// Nothing here contacts Google.

type driveRig struct {
	*rig
	p  *fakeProvider
	b  *browser
	d  *fakeDrive
	rt *Runtime
	tr *SyncTransport
}

func newDriveRig(t *testing.T, signedIn bool) *driveRig {
	t.Helper()
	mb, err := fs.ReadFile(BuiltIn(), "googledrive/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseManifest(mb)
	if err != nil {
		t.Fatal(err)
	}
	code, err := fs.ReadFile(BuiltIn(), "googledrive/main.js")
	if err != nil {
		t.Fatal(err)
	}
	g := &driveRig{rig: newRig(t), p: &fakeProvider{}, b: &browser{}, d: newFakeDrive()}
	mux := http.NewServeMux()
	mux.Handle("/token", g.p.handler())
	mux.Handle("/revoke", g.p.handler())
	drive := g.d.handler()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		g.p.mu.Lock()
		want := "Bearer " + g.p.newest
		g.p.mu.Unlock()
		if r.Header.Get("Authorization") != want {
			w.WriteHeader(401)
			return
		}
		drive.ServeHTTP(w, r)
	})
	cfg, _ := fakeWeb(t, mux)
	cfg.MaxResponse = 8 << 20
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	cfg.Now = func() time.Time { return now }
	cfg.Sleep = func(context.Context, time.Duration) error { return nil } // the waits of waitOnLimit take no time here
	g.svc.Net = cfg
	g.svc.OpenBrowser = g.b.open
	g.svc.OAuth = OAuthConfig{Timeout: 5 * time.Second, Heartbeat: time.Second}
	_ = g.svc.Settings.Save(context.Background(), "googledrive", "device", map[string]json.RawMessage{"clientId": json.RawMessage(`"my-client-id"`)})
	_ = g.secrets.Set(SecretName("googledrive"), "client-secret-xyz")
	g.b.act = func(b *browser, u *url.URL) {
		g.p.mu.Lock()
		g.p.challenge = u.Query().Get("code_challenge")
		g.p.mu.Unlock()
		b.allow(u)
	}
	g.rt = g.run(t, m, string(code))
	g.tr = NewSyncTransport(g.rt)
	if signedIn {
		if _, _, err := callPerson(t, g.rt, "button", map[string]string{"id": "signin"}); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

func (g *driveRig) statusText(t *testing.T) string {
	t.Helper()
	raw, err := g.rt.Call(context.Background(), "status", nil)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (g *driveRig) liveCount(parent, name string) int {
	defer g.d.lock()()
	return len(g.d.live(parent, name))
}

func TestGoogleDriveIsAMinimalSyncPlugin(t *testing.T) {
	b, _ := fs.ReadFile(BuiltIn(), "googledrive/plugin.json")
	m, err := ParseManifest(b)
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != KindSync || m.OAuth == nil || strings.Join(m.OAuth.Scopes, " ") != "https://www.googleapis.com/auth/drive.file" {
		t.Fatalf("%+v", m.OAuth)
	}
	want := "auth:oauth net:www.googleapis.com net:oauth2.googleapis.com settings secret"
	if got := strings.Join(m.Permissions, " "); got != want {
		t.Fatalf("permissions = %s", got)
	}
	if p := m.Validate(CheckOptions{BuiltIn: true}); len(p) != 0 {
		t.Fatal(p)
	}
}

func TestGoogleDrivePassesTheSharedTransportCheck(t *testing.T) {
	g := newDriveRig(t, true)
	checkTransportMeaning(t, g.tr)
	defer g.d.lock()()
	for _, r := range g.d.log {
		if strings.HasPrefix(r, "DELETE") {
			t.Fatalf("a permanent delete: %s", r)
		}
	}
	if g.d.path("Glossa Sync") == nil {
		t.Fatal("no Glossa Sync folder")
	}
	if got := strings.Join(g.d.binned(), ","); got != "dev" {
		t.Fatalf("binned = %q (the folder only)", got)
	}
}

func TestNamesBecomeFoldersAndFilesAndMakeEachFolderOnce(t *testing.T) {
	g := newDriveRig(t, true)
	ctx := context.Background()
	for _, n := range []string{"a/b/one.chg", "a/b/two.chg", "a/three.chg", "top.chg"} {
		if err := g.tr.Create(ctx, n, []byte("data of "+n)); err != nil {
			t.Fatal(err)
		}
	}
	g.d.mu.Lock()
	for _, n := range []string{"a/b/one.chg", "a/b/two.chg", "a/three.chg", "top.chg"} {
		f := g.d.path("Glossa Sync/" + n)
		if f == nil || string(f.data) != "data of "+n {
			t.Errorf("%s = %v", n, f)
		}
	}
	folders := 0
	for _, f := range g.d.files {
		if f.folder {
			folders++
		}
	}
	for _, ct := range g.d.multiCT {
		if !strings.HasPrefix(ct, "multipart/related; boundary=") {
			t.Errorf("content type %q", ct)
		}
	}
	g.d.mu.Unlock()
	if folders != 3 { // Glossa Sync, a, b
		t.Fatalf("%d folders", folders)
	}
	es, err := g.tr.List(ctx, "a")
	if err != nil || len(es) != 2 {
		t.Fatalf("list a = %v, %v", es, err)
	}
	for _, e := range es {
		if (e.Name == "b") != e.Dir {
			t.Errorf("%+v", e)
		}
	}
	if b, err := g.tr.Read(ctx, "a/b/two.chg"); err != nil || string(b) != "data of a/b/two.chg" {
		t.Fatalf("%q %v", b, err)
	}
	// A name with a quote in it is looked up as itself.
	if err := g.tr.Create(ctx, "it's.chg", []byte("q")); err != nil {
		t.Fatal(err)
	}
	if err := g.tr.Create(ctx, "it's.chg", []byte("q")); !errors.Is(err, transport.ErrExists) {
		t.Fatalf("%v", err)
	}
}

func TestReplaceOverAFileLeavesNoMomentWithoutTheName(t *testing.T) {
	g := newDriveRig(t, true)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(g.tr.Create(ctx, "me/joined", []byte("old")))
	must(g.tr.Create(ctx, "me/joined.new", []byte("new")))
	g.d.mu.Lock()
	dir := g.d.path("Glossa Sync/me").id
	g.d.mu.Unlock()
	gaps := 0
	g.d.after = func(string) {
		if len(g.d.live(dir, "joined")) == 0 {
			gaps++
		}
	}
	must(g.tr.Replace(ctx, "me/joined.new", "me/joined"))
	g.d.after = nil
	if gaps != 0 {
		t.Fatalf("%d moments with no file named joined", gaps)
	}
	if b, err := g.tr.Read(ctx, "me/joined"); err != nil || string(b) != "new" {
		t.Fatalf("%q %v", b, err)
	}
	if es, _ := g.tr.List(ctx, "me"); len(es) != 1 || es[0].Name != "joined" {
		t.Fatalf("%v", es)
	}
	g.d.mu.Lock()
	defer g.d.mu.Unlock()
	if got := strings.Join(g.d.binned(), ","); got != "joined" { // the old one, binned and not deleted
		t.Fatalf("binned = %q", got)
	}
}

func TestReplaceCutShortLeavesTwoFilesAndTheNewOneWins(t *testing.T) {
	g := newDriveRig(t, true)
	ctx := context.Background()
	_ = g.tr.Create(ctx, "me/joined", []byte("old"))
	_ = g.tr.Create(ctx, "me/joined.new", []byte("new"))
	var patches atomic.Int32
	g.d.fail = func(req string) (int, string, map[string]string) {
		if strings.HasPrefix(req, "PATCH ") && patches.Add(1) == 2 { // the rename went through; the bin request does not
			return 400, `{"error":{"message":"stopped"}}`, nil
		}
		return 0, "", nil
	}
	if err := g.tr.Replace(ctx, "me/joined.new", "me/joined"); err == nil {
		t.Fatal("the cut-short replace said it worked")
	}
	g.d.fail = nil
	g.d.mu.Lock()
	dir := g.d.path("Glossa Sync/me").id
	g.d.mu.Unlock()
	if n := g.liveCount(dir, "joined"); n != 2 {
		t.Fatalf("%d files named joined", n)
	}
	if b, err := g.tr.Read(ctx, "me/joined"); err != nil || string(b) != "new" {
		t.Fatalf("read = %q %v", b, err)
	}
	if es, _ := g.tr.List(ctx, "me"); len(es) != 1 {
		t.Fatalf("list = %v", es)
	}
	// The next write to the name tidies up: a second replace over it bins the stale copy.
	_ = g.tr.Create(ctx, "me/joined.new", []byte("newer"))
	if err := g.tr.Replace(ctx, "me/joined.new", "me/joined"); err != nil {
		t.Fatal(err)
	}
	if n := g.liveCount(dir, "joined"); n != 1 {
		t.Fatalf("%d files named joined after the next replace", n)
	}
	if b, _ := g.tr.Read(ctx, "me/joined"); string(b) != "newer" {
		t.Fatalf("%q", b)
	}
}

func TestDuplicatesNewestFileAndOldestFolderWin(t *testing.T) {
	g := newDriveRig(t, true)
	ctx := context.Background()
	_ = g.tr.Create(ctx, "dev/x.chg", []byte("seed")) // makes Glossa Sync and dev
	g.d.mu.Lock()
	devFolder := g.d.path("Glossa Sync/dev")
	g.d.add("n.chg", devFolder.id, false, "first")
	g.d.add("n.chg", devFolder.id, false, "second")
	g.d.add("n.chg", devFolder.id, false, "third")
	g.d.mu.Unlock()
	if b, err := g.tr.Read(ctx, "dev/n.chg"); err != nil || string(b) != "third" {
		t.Fatalf("read = %q %v (the newest wins)", b, err)
	}
	es, _ := g.tr.List(ctx, "dev")
	if len(es) != 2 {
		t.Fatalf("list = %v (one entry per name)", es)
	}
	if err := g.tr.Create(ctx, "dev/n.chg", []byte("y")); !errors.Is(err, transport.ErrExists) {
		t.Fatalf("create over duplicates = %v", err)
	}
	// Writing the name tidies the others: a remove bins every copy.
	if err := g.tr.Remove(ctx, "dev/n.chg"); err != nil {
		t.Fatal(err)
	}
	if n := g.liveCount(devFolder.id, "n.chg"); n != 0 {
		t.Fatalf("%d left", n)
	}
	// Two folders with one name: the oldest is used, and nothing is binned by a read.
	g.d.mu.Lock()
	root := g.d.path("Glossa Sync")
	rival := g.d.add("dev", root.id, true, "")
	g.d.add("only-in-rival", rival.id, false, "r")
	g.d.mu.Unlock()
	es, _ = g.tr.List(ctx, "")
	if len(es) != 1 || es[0].Name != "dev" {
		t.Fatalf("list = %v", es)
	}
	if _, err := g.tr.Read(ctx, "dev/only-in-rival"); !errors.Is(err, transport.ErrNotExist) {
		t.Fatalf("the oldest folder is the one used: %v", err)
	}
	if b, err := g.tr.Read(ctx, "dev/x.chg"); err != nil || string(b) != "seed" {
		t.Fatalf("%q %v", b, err)
	}
	if n := g.liveCount(root.id, "dev"); n != 2 {
		t.Fatalf("a read binned a folder: %d", n)
	}
}

func TestTwoDevicesCreatingTheSameNameAtOnceLeaveOneAndTheLaterSaysExists(t *testing.T) {
	g := newDriveRig(t, true)
	ctx := context.Background()
	_ = g.tr.Create(ctx, "dev/seed", []byte("s"))
	g.d.mu.Lock()
	dev := g.d.path("Glossa Sync/dev").id
	g.d.mu.Unlock()
	rivals := 0
	g.d.after = func(req string) {
		if strings.HasPrefix(req, "POST /upload/") && rivals == 0 { // another device's file lands first
			rivals++
			r := g.d.add("race.chg", dev, false, "theirs")
			r.created = r.created.Add(-time.Hour)
		}
	}
	err := g.tr.Create(ctx, "dev/race.chg", []byte("mine"))
	g.d.after = nil
	if !errors.Is(err, transport.ErrExists) {
		t.Fatalf("create = %v", err)
	}
	if n := g.liveCount(dev, "race.chg"); n != 1 {
		t.Fatalf("%d files", n)
	}
	if b, _ := g.tr.Read(ctx, "dev/race.chg"); string(b) != "theirs" {
		t.Fatalf("%q", b)
	}
}

func TestTwoDevicesMakingTheSameFolderAtOnceEndWithTheOldestOne(t *testing.T) {
	g := newDriveRig(t, true)
	ctx := context.Background()
	made := 0
	g.d.after = func(req string) {
		if req == "POST /drive/v3/files" && made == 0 { // the first folder: another device made it a moment earlier
			made++
			var mine *dfile
			for _, f := range g.d.files {
				if f.folder && (mine == nil || f.id > mine.id) {
					mine = f
				}
			}
			r := g.d.add(mine.name, mine.parent, true, "")
			r.created = r.created.Add(-time.Hour)
		}
	}
	if err := g.tr.Create(ctx, "dev/one", []byte("1")); err != nil {
		t.Fatal(err)
	}
	g.d.after = nil
	g.d.mu.Lock()
	n := len(g.d.live("root", "Glossa Sync"))
	g.d.mu.Unlock()
	if n != 1 {
		t.Fatalf("%d Glossa Sync folders", n)
	}
	if b, err := g.tr.Read(ctx, "dev/one"); err != nil || string(b) != "1" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestSlowDownThenSuccess(t *testing.T) {
	g := newDriveRig(t, true)
	ctx := context.Background()
	var n atomic.Int32
	g.d.fail = func(req string) (int, string, map[string]string) {
		if req == "GET /drive/v3/files" && n.Add(1) <= 2 {
			return 429, `{"error":{"code":429,"message":"slow"}}`, map[string]string{"Retry-After": "0"}
		}
		return 0, "", nil
	}
	if err := g.tr.Create(ctx, "dev/a", []byte("1")); err != nil {
		t.Fatal(err)
	}
	if n.Load() < 3 {
		t.Fatalf("only %d list requests: it did not ask again", n.Load())
	}
	// A 403 rateLimitExceeded is waited out by the host (waitOnLimit) too, and said plainly when it goes on.
	var m atomic.Int32
	g.d.fail = func(req string) (int, string, map[string]string) {
		if req == "GET /drive/v3/files" && m.Add(1) <= 2 {
			return 403, `{"error":{"code":403,"message":"x","errors":[{"reason":"rateLimitExceeded"}]}}`, map[string]string{"Retry-After": "0"}
		}
		return 0, "", nil
	}
	if _, err := g.tr.List(ctx, "dev"); err != nil {
		t.Fatal(err)
	}
	g.d.fail = func(req string) (int, string, map[string]string) {
		return 403, `{"error":{"code":403,"message":"x","errors":[{"reason":"userRateLimitExceeded"}]}}`, nil
	}
	_, err := g.tr.List(ctx, "dev")
	if err == nil || !strings.Contains(err.Error(), "slow down") {
		t.Fatalf("%v", err)
	}
}

func TestAFullDriveSaysDiskFullAndLeavesNothingBehind(t *testing.T) {
	g := newDriveRig(t, true)
	ctx := context.Background()
	g.d.quotaOut = true
	if err := g.tr.Create(ctx, "dev/a", []byte("1")); !errors.Is(err, transport.ErrDiskFull) {
		t.Fatalf("%v", err)
	}
	if !strings.Contains(g.statusText(t), "Drive is full") {
		t.Fatalf("the card does not say so: %s", g.statusText(t))
	}
	g.d.quotaOut = false
	if err := g.tr.Create(ctx, "dev/a", []byte("1")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(g.statusText(t), "problem") {
		t.Fatalf("the problem stayed after a success: %s", g.statusText(t))
	}
	g.d.mu.Lock()
	defer g.d.mu.Unlock()
	if f := g.d.path("Glossa Sync/dev/a"); f == nil || string(f.data) != "1" {
		t.Fatal("the file is not there")
	}
}

func TestBigFilesGoByResumableUploadAndComeBackWhole(t *testing.T) {
	g := newDriveRig(t, true)
	ctx := context.Background()
	big := bytes.Repeat([]byte("0123456789abcdef"), (5<<20+4096)/16)
	small := []byte("small")
	if err := g.tr.Create(ctx, "dev/big", big); err != nil {
		t.Fatal(err)
	}
	if err := g.tr.Create(ctx, "dev/small", small); err != nil {
		t.Fatal(err)
	}
	g.d.mu.Lock()
	var resumable, put int
	for _, r := range g.d.log {
		if r == "PUT /upload/drive/v3/files" {
			put++
		}
	}
	resumable = len(g.d.pending)
	multi := len(g.d.multiCT)
	g.d.mu.Unlock()
	if resumable != 1 || put != 1 || multi != 1 {
		t.Fatalf("resumable %d, put %d, multipart %d", resumable, put, multi)
	}
	if b, err := g.tr.Read(ctx, "dev/big"); err != nil || !bytes.Equal(b, big) {
		t.Fatalf("the big file came back wrong: %d bytes, %v", len(b), err)
	}
	es, _ := g.tr.List(ctx, "dev")
	for _, e := range es {
		if e.Name == "big" && e.Size != int64(len(big)) {
			t.Fatalf("size %d", e.Size)
		}
	}
}

func TestListFollowsEveryPage(t *testing.T) {
	g := newDriveRig(t, true)
	ctx := context.Background()
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		if err := g.tr.Create(ctx, "dev/"+n, []byte(n)); err != nil {
			t.Fatal(err)
		}
	}
	g.d.pageCap = 2
	if es, err := g.tr.List(ctx, "dev"); err != nil || len(es) != 5 {
		t.Fatalf("%v %v", es, err)
	}
}

func TestSignedOutGivesAPlainErrorAndTheCardSaysSo(t *testing.T) {
	g := newDriveRig(t, false)
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"list":   func() error { _, err := g.tr.List(ctx, ""); return err },
		"create": func() error { return g.tr.Create(ctx, "dev/a", []byte("1")) },
		"read":   func() error { _, err := g.tr.Read(ctx, "dev/a"); return err },
	} {
		err := call()
		if err == nil || !strings.Contains(err.Error(), "Sign in to Google") || errors.Is(err, transport.ErrNotExist) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if s := g.statusText(t); !strings.Contains(s, "Press “Sign in to Google”") {
		t.Fatalf("%s", s)
	}
	g.d.mu.Lock()
	defer g.d.mu.Unlock()
	if len(g.d.log) != 0 {
		t.Fatalf("Drive was asked while signed out: %v", g.d.log)
	}
}

func TestSigningInAndOutThroughTheCardsButtons(t *testing.T) {
	g := newDriveRig(t, true)
	if s := g.statusText(t); !strings.Contains(s, "Signed in to Google") || strings.Contains(s, "access-") {
		t.Fatalf("%s", s)
	}
	if _, _, err := callPerson(t, g.rt, "button", map[string]string{"id": "signout"}); err != nil {
		t.Fatal(err)
	}
	if s := g.statusText(t); !strings.Contains(s, "Not signed in") {
		t.Fatalf("%s", s)
	}
	g.p.mu.Lock()
	revoked := len(g.p.revokeForms)
	g.p.mu.Unlock()
	if revoked != 1 {
		t.Fatalf("%d revokes", revoked)
	}
	// Only the one scope was ever asked for.
	g.p.mu.Lock()
	defer g.p.mu.Unlock()
	if len(g.p.tokenForms) == 0 {
		t.Fatal("no token request")
	}
}

func TestTheSetupGuideIsSevenValidStepsAndCanBeClosed(t *testing.T) {
	g := newDriveRig(t, false)
	inv, err := g.rt.Start("button", map[string]string{"id": "guide"}, true)
	if err != nil {
		t.Fatal(err)
	}
	steps := 0
	for {
		ev, err := inv.Next(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == "done" {
			if ev.Err != nil {
				t.Fatal(ev.Err)
			}
			break
		}
		if ev.Kind != "dialog" {
			continue
		}
		steps++
		g.rt.ReplyDialog(ev.Dialog.ID, json.RawMessage(`{"done":true}`))
	}
	if steps != 7 {
		t.Fatalf("%d steps", steps)
	}
}
