package localapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/goleak"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/all"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/localapi"
	"github.com/Perlsowisdom/glossa/internal/store"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

// rig is the real listener on a random loopback port, a real library and a fake person who answers the
// window by hand.
type rig struct {
	t      *testing.T
	dir    string
	svc    *localapi.Service
	store  *store.Store
	reg    *command.Registry
	client *http.Client

	mu     sync.Mutex
	events []event
	answer func(id string) // called when an app asks; nil leaves it waiting
}

type event struct {
	name string
	data any
}

func newRig(t *testing.T) *rig {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	reg, _, svc := all.RegistryFull(dir, secrets.NewMemory())
	r := &rig{t: t, dir: dir, svc: svc, store: s, reg: reg,
		client: &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 20 * time.Second}}
	svc.Port = 0 // any free port, so tests never meet a real Glossa
	svc.ApproveTimeout, svc.CallTimeout = 3*time.Second, 5*time.Second
	svc.Attach(reg, &command.Env{Store: s}, "test", r.emit, nil)
	t.Cleanup(func() {
		svc.Stop()
		r.client.CloseIdleConnections()
		reg.Close()
		s.Close()
	})
	return r
}

func (r *rig) emit(name string, data any) {
	r.mu.Lock()
	r.events = append(r.events, event{name, data})
	answer := r.answer
	r.mu.Unlock()
	if m, ok := data.(map[string]any); ok && name == localapi.EventAsk && answer != nil {
		go answer(m["id"].(string))
	}
}

func (r *rig) seen(name string) []any {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []any
	for _, e := range r.events {
		if e.name == name {
			out = append(out, e.data)
		}
	}
	return out
}

func (r *rig) on() int {
	r.t.Helper()
	if err := r.svc.SetEnabled(true); err != nil {
		r.t.Fatal(err)
	}
	return r.svc.Status().Port
}

func (r *rig) call(method, path, token string, body any) (int, map[string]any, http.Header) {
	r.t.Helper()
	return r.callHost(method, path, token, body, "")
}

func (r *rig) callHost(method, path, token string, body any, host string) (int, map[string]any, http.Header) {
	r.t.Helper()
	port := r.svc.Status().Port
	var rd io.Reader
	if b, ok := body.([]byte); ok {
		rd = bytes.NewReader(b)
	} else if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://127.0.0.1:"+strconv.Itoa(port)+path, rd)
	if err != nil {
		r.t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var out map[string]any
	json.Unmarshal(b, &out)
	return resp.StatusCode, out, resp.Header
}

func errCode(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

// connect asks for levels and has the person allow or deny it.
func (r *rig) connect(name string, allow bool, levels ...string) (int, map[string]any) {
	r.t.Helper()
	r.mu.Lock()
	r.answer = func(id string) {
		if err := r.svc.Answer(id, allow); err != nil {
			r.t.Error(err)
		}
	}
	r.mu.Unlock()
	st, m, _ := r.call("POST", "/v1/connect", "", map[string]any{"name": name, "levels": levels})
	return st, m
}

func (r *rig) token(name string, levels ...string) string {
	r.t.Helper()
	st, m := r.connect(name, true, levels...)
	tok, _ := m["token"].(string)
	if st != 200 || tok == "" {
		r.t.Fatalf("connect = %d %v", st, m)
	}
	return tok
}

func TestOffMeansNothingListens(t *testing.T) {
	r := newRig(t)
	if st := r.svc.Status(); st.Enabled || st.Running {
		t.Fatalf("status = %+v", st)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "localapi-port.json")); err == nil {
		t.Fatal("a port file exists while off")
	}
	port := r.on()
	b, err := os.ReadFile(filepath.Join(r.dir, "localapi-port.json"))
	if err != nil || !strings.Contains(string(b), strconv.Itoa(port)) {
		t.Fatalf("port file = %s, %v", b, err)
	}
	if st, m, _ := r.call("GET", "/v1/me", "", nil); st != 401 || errCode(m) != "no_token" {
		t.Fatalf("no token = %d %v", st, m)
	}
	if err := r.svc.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	if c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second); err == nil {
		c.Close()
		t.Fatal("still listening after the switch went off")
	}
	if _, err := os.Stat(filepath.Join(r.dir, "localapi-port.json")); err == nil {
		t.Fatal("the port file stayed after stopping")
	}
}

func TestOnlyLoopbackHostsAreAnswered(t *testing.T) {
	r := newRig(t)
	port := strconv.Itoa(r.on())
	for _, host := range []string{"evil.example:" + port, "127.0.0.1", "127.0.0.1:1", "192.168.1.5:" + port, "localhost.evil.com:" + port} {
		if st, m, _ := r.callHost("GET", "/v1/me", "", nil, host); st != 403 || errCode(m) != "bad_host" {
			t.Errorf("Host %q = %d %v", host, st, m)
		}
	}
	for _, host := range []string{"127.0.0.1:" + port, "localhost:" + port, "[::1]:" + port} {
		if st, m, _ := r.callHost("GET", "/v1/me", "", nil, host); st != 401 {
			t.Errorf("Host %q = %d %v", host, st, m)
		}
	}
	// No preflight is answered and no CORS header is ever sent.
	st, _, h := r.call("OPTIONS", "/v1/connect", "", nil)
	if st != 405 || h.Get("Access-Control-Allow-Origin") != "" || h.Get("Access-Control-Allow-Methods") != "" {
		t.Errorf("preflight = %d %v", st, h)
	}
	if st, _, h := r.call("GET", "/v1/me", "", nil); st != 401 || h.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("answer has CORS headers: %v", h)
	}
	// A plain-form POST (what a web page can send without a preflight) is refused.
	req, _ := http.NewRequest("POST", "http://127.0.0.1:"+port+"/v1/connect", strings.NewReader(`{"name":"x","levels":["open"]}`))
	req.Header.Set("Content-Type", "text/plain")
	resp, err := r.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 415 {
		t.Errorf("text/plain POST = %d", resp.StatusCode)
	}
}

func TestConnectAllowGivesATokenAndOnlyItsHashIsKept(t *testing.T) {
	r := newRig(t)
	r.on()
	tok := r.token("Reading Helper", "open", "read")
	asks := r.seen(localapi.EventAsk)
	if len(asks) != 1 {
		t.Fatalf("asks = %v", asks)
	}
	a := asks[0].(map[string]any)
	if a["name"] != "Reading Helper" || a["wants"] != "open passages and books in Glossa / read your library" {
		t.Fatalf("the window was asked %v", a)
	}
	if st, m, _ := r.call("GET", "/v1/me", tok, nil); st != 200 || m["name"] != "Reading Helper" {
		t.Fatalf("me = %d %v", st, m)
	}
	b, err := os.ReadFile(filepath.Join(r.dir, "localapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), tok) {
		t.Fatal("the token itself is stored")
	}
	if !strings.Contains(string(b), `"hash"`) {
		t.Fatalf("no hash stored: %s", b)
	}
	apps := r.svc.Apps()
	if len(apps) != 1 || apps[0].Name != "Reading Helper" || strings.Join(apps[0].Levels, ",") != "open,read" || apps[0].ConnectedAt == 0 {
		t.Fatalf("apps = %+v", apps)
	}
	// The approval survives a restart of the app: a new service reads the same file.
	again := localapi.New(r.dir)
	if len(again.Apps()) != 1 {
		t.Fatal("the connected app was not kept")
	}
	// Remove ends the token at once.
	if err := r.svc.Remove(apps[0].ID); err != nil {
		t.Fatal(err)
	}
	if st, m, _ := r.call("GET", "/v1/me", tok, nil); st != 401 || errCode(m) != "bad_token" {
		t.Fatalf("after Remove = %d %v", st, m)
	}
}

func TestConnectDenyAndTimeoutGiveNoToken(t *testing.T) {
	r := newRig(t)
	r.on()
	st, m := r.connect("Nosy", false, "read")
	if st != 403 || errCode(m) != "denied" || m["token"] != nil || len(r.svc.Apps()) != 0 {
		t.Fatalf("deny = %d %v", st, m)
	}
	r.mu.Lock()
	r.answer = nil
	r.mu.Unlock()
	r.svc.ApproveTimeout = 200 * time.Millisecond
	if st, m, _ := r.call("POST", "/v1/connect", "", map[string]any{"name": "Slow", "levels": []string{"read"}}); st != 408 || errCode(m) != "timed_out" {
		t.Fatalf("timeout = %d %v", st, m)
	}
	if len(r.svc.Pending()) != 0 || len(r.svc.Apps()) != 0 {
		t.Fatal("a question or app was left behind")
	}
	for _, bad := range []map[string]any{{"name": "", "levels": []string{"read"}}, {"name": "A", "levels": []string{}}, {"name": "A", "levels": []string{"root"}}} {
		if st, _, _ := r.call("POST", "/v1/connect", "", bad); st != 400 {
			t.Errorf("%v = %d", bad, st)
		}
	}
}

func TestLevelsAreEnforced(t *testing.T) {
	r := newRig(t)
	r.on()
	open := r.token("Opener", "open")
	read := r.token("Reader", "read")
	write := r.token("Writer", "write")
	both := r.token("Editor", "read", "write")

	// open
	if st, m, _ := r.call("POST", "/v1/open", open, map[string]any{"kind": "search", "query": "grace"}); st != 200 {
		t.Fatalf("open = %d %v", st, m)
	}
	if ev := r.seen(localapi.EventOpen); len(ev) != 1 || ev[0].(map[string]any)["search"] != "grace" {
		t.Fatalf("open events = %v", ev)
	}
	if st, _, _ := r.call("POST", "/v1/open", read, map[string]any{"kind": "search", "query": "x"}); st != 403 {
		t.Errorf("a read token opened something: %d", st)
	}
	if st, m, _ := r.call("POST", "/v1/open", open, map[string]any{"kind": "passage", "ref": "John 3:16"}); st != 200 {
		t.Errorf("passage = %d %v", st, m)
	}
	if st, _, _ := r.call("POST", "/v1/open", open, map[string]any{"kind": "passage", "ref": "not a passage at all"}); st != 400 {
		t.Errorf("bad passage = %d", st)
	}
	if st, _, _ := r.call("POST", "/v1/open", open, map[string]any{"kind": "note", "id": "../x/y"}); st != 400 {
		t.Errorf("bad note id = %d", st)
	}
	// an open token reads nothing
	if st, _, _ := r.call("POST", "/v1/tools/list_notes", open, map[string]any{}); st != 403 {
		t.Errorf("open token read: %d", st)
	}
	if st, _, _ := r.call("GET", "/v1/tools", open, nil); st != 403 {
		t.Errorf("open token listed tools: %d", st)
	}

	// read: core read tools and read-only commands yes; writes no
	if st, m, _ := r.call("POST", "/v1/tools/list_notes", read, map[string]any{}); st != 200 {
		t.Fatalf("read list_notes = %d %v", st, m)
	}
	if st, m, _ := r.call("POST", "/v1/tools/find_command", read, map[string]any{"query": "note"}); st != 200 {
		t.Fatalf("find_command = %d %v", st, m)
	}
	if st, m, _ := r.call("POST", "/v1/tools/run_command", read, map[string]any{"id": "note.search", "params": map[string]any{}}); st != 200 {
		t.Fatalf("read command = %d %v", st, m)
	}
	for _, c := range []struct{ path, body string }{
		{"/v1/tools/write_note", `{"body":"x"}`},
		{"/v1/tools/add_highlight", `{"ref":"John 3:16"}`},
		{"/v1/tools/run_command", `{"id":"note.create","params":{"body":"x"}}`},
	} {
		if st, m, _ := r.call("POST", c.path, read, json.RawMessage(c.body)); st != 403 || errCode(m) != "not_allowed" {
			t.Errorf("read token %s = %d %v", c.path, st, m)
		}
	}
	// write only: writes yes, reads no
	if st, m, _ := r.call("POST", "/v1/tools/run_command", write, map[string]any{"id": "note.search", "params": map[string]any{}}); st != 403 {
		t.Errorf("write-only token read: %d %v", st, m)
	}
	if st, m, _ := r.call("POST", "/v1/tools/write_note", write, map[string]any{"body": "From the writer"}); st != 200 {
		t.Fatalf("write_note = %d %v", st, m)
	}

	// Never: secret, internal and text-refused commands, whatever was granted.
	for _, id := range []string{"apibible.set_key", "sync.unlock", "localapi.settings", "localapi.answer", "plugin.install", "library.set_licence", "book.file", "assistant.config.set"} {
		st, m, _ := r.call("POST", "/v1/tools/run_command", both, map[string]any{"id": id, "params": map[string]any{}})
		if st != 403 || errCode(m) != "unavailable" {
			t.Errorf("%s = %d %v", id, st, m)
		}
	}
	if st, _, _ := r.call("POST", "/v1/tools/nothing", both, map[string]any{}); st != 404 {
		t.Errorf("unknown tool = %d", st)
	}
	if len(r.svc.Apps()) != 4 {
		t.Fatalf("apps = %v", r.svc.Apps())
	}
}

func TestWritesAreRecordedUnderTheAppsName(t *testing.T) {
	r := newRig(t)
	r.on()
	tok := r.token("Sermon Prep", "read", "write")
	st, m, _ := r.call("POST", "/v1/tools/run_command", tok, map[string]any{"id": "note.create", "params": map[string]any{"body": "Hello"}})
	if st != 200 {
		t.Fatalf("note.create = %d %v", st, m)
	}
	data, _ := m["data"].(map[string]any)
	id, _ := data["id"].(string)
	if id == "" {
		t.Fatalf("no id in %v", m)
	}
	h, err := r.store.History(context.Background(), "notes", id)
	if err != nil || len(h) == 0 {
		t.Fatalf("history = %v, %v", h, err)
	}
	for _, c := range h {
		if c.Command != "note.create via Sermon Prep" {
			t.Errorf("change logged as %q", c.Command)
		}
	}
	// A change made in the app itself carries no app name.
	if _, err := r.reg.Run(context.Background(), &command.Env{Store: r.store}, "note.update", json.RawMessage(`{"id":"`+id+`","body":"Mine"}`)); err != nil {
		t.Fatal(err)
	}
	h, _ = r.store.History(context.Background(), "notes", id)
	if last := h[len(h)-1]; last.Command != "note.update" {
		t.Errorf("own change logged as %q", last.Command)
	}
	// And it can be undone like any other: restore the first change.
	if _, err := r.reg.Run(context.Background(), &command.Env{Store: r.store}, "history.restore", json.RawMessage(`{"object_type":"notes","object_id":"`+id+`","change_id":"`+h[0].ID+`"}`)); err != nil {
		t.Fatal(err)
	}
}

func TestBookTextGoesThroughTheLicenceGate(t *testing.T) {
	r := newRig(t)
	r.on()
	tok := r.token("Reader", "read")
	// A text command runs only with a gate: it is not refused as "no licence check is available".
	st, m, _ := r.call("POST", "/v1/tools/run_command", tok, map[string]any{"id": "search.query", "params": map[string]any{"query": "grace"}})
	if st == 403 && strings.Contains(strings.ToLower(m["error"].(map[string]any)["message"].(string)), "licence check") {
		t.Fatalf("no gate on text commands: %v", m)
	}
	// Text that cannot be gated is refused.
	st, m, _ = r.call("POST", "/v1/tools/run_command", tok, map[string]any{"id": "book.verse_text", "params": map[string]any{}})
	if st != 403 || errCode(m) != "unavailable" {
		t.Errorf("book.verse_text = %d %v", st, m)
	}
}

func TestManyWrongTokensPauseConnectionRequests(t *testing.T) {
	r := newRig(t)
	r.svc.Pause = 400 * time.Millisecond
	r.on()
	good := r.token("Fine", "read")
	for i := 0; i < 10; i++ {
		if st, _, _ := r.call("GET", "/v1/me", "glsa_wrong", nil); st != 401 {
			t.Fatalf("wrong token = %d", st)
		}
	}
	st, m, h := r.call("POST", "/v1/connect", "", map[string]any{"name": "Late", "levels": []string{"read"}})
	if st != 429 || errCode(m) != "paused" || h.Get("Retry-After") == "" {
		t.Fatalf("during the pause = %d %v", st, m)
	}
	// An app that already has a token is not locked out.
	if st, _, _ := r.call("GET", "/v1/me", good, nil); st != 200 {
		t.Errorf("good token during the pause = %d", st)
	}
	time.Sleep(450 * time.Millisecond)
	if st, _ := r.connect("Late", true, "read"); st != 200 {
		t.Errorf("after the pause = %d", st)
	}
}

func TestLimitsOnRequestsAndTime(t *testing.T) {
	r := newRig(t)
	r.on()
	tok := r.token("Big", "read")
	big := []byte(`{"id":"note.search","params":{"query":"` + strings.Repeat("a", 2<<20) + `"}}`)
	if st, m, _ := r.call("POST", "/v1/tools/run_command", tok, big); st != 413 || errCode(m) != "too_large" {
		t.Errorf("a 2 MiB request = %d %v", st, m)
	}
	if st, _, _ := r.call("POST", "/v1/tools/find_command", tok, []byte(`{not json`)); st != 400 {
		t.Errorf("bad JSON = %d", st)
	}
}

func TestStopEndsWaitingQuestions(t *testing.T) {
	r := newRig(t)
	r.on()
	done := make(chan int, 1)
	port := r.svc.Status().Port
	go func() {
		// A plain request, not r.call: Stop may close the connection before an answer is written (an error, not
		// a status), and r.call's t.Fatal must not run outside the test's goroutine.
		resp, err := r.client.Post("http://127.0.0.1:"+strconv.Itoa(port)+"/v1/connect", "application/json",
			strings.NewReader(`{"name":"Waiting","levels":["read"]}`))
		if err != nil {
			done <- 0
			return
		}
		resp.Body.Close()
		done <- resp.StatusCode
	}()
	for i := 0; i < 100 && len(r.svc.Pending()) == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if len(r.svc.Pending()) != 1 {
		t.Fatal("no question waiting")
	}
	r.svc.Stop()
	select {
	case st := <-done:
		if st == 200 {
			t.Fatal("connected after stopping")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the request was not ended by Stop")
	}
}

func TestPortFallsBackWhenTheDefaultIsTaken(t *testing.T) {
	r := newRig(t)
	if localapi.New(t.TempDir()).Port != localapi.DefaultPort {
		t.Fatal("the default port is not the fixed one")
	}
	taken, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	want := taken.Addr().(*net.TCPAddr).Port
	r.svc.Port = want
	got := r.on()
	if got == want || got < want || got >= want+10 {
		t.Fatalf("listening on %d with %d taken", got, want)
	}
	if st, _, _ := r.call("GET", "/v1/me", "", nil); st != 401 {
		t.Fatalf("the fallback port does not answer: %d", st)
	}
}
