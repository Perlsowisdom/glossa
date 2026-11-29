package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) add(level, plugin, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, level+" "+plugin+": "+msg)
}

func (l *logs) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

func fastLimits() Limits {
	return Limits{Step: 300 * time.Millisecond, Call: 2 * time.Second, DialogWait: 5 * time.Second, MaxPending: 4, MaxCode: MaxCodeBytes}
}

func load(t *testing.T, code string, perms ...string) (*Runtime, *logs) {
	t.Helper()
	m := good()
	m.Permissions = perms
	lg := &logs{}
	r, err := NewRuntime(m, code, &Services{Version: "0.7.0", Log: lg.add}, fastLimits())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r, lg
}

func call(t *testing.T, r *Runtime, name string, arg any) (string, error) {
	t.Helper()
	out, err := r.Call(context.Background(), name, arg)
	return string(out), err
}

func TestAHandlerReturnsAValue(t *testing.T) {
	r, _ := load(t, `glossa.register({ add(a) { return { sum: a.x + a.y, version: glossa.version }; } });`)
	out, err := call(t, r, "add", map[string]int{"x": 2, "y": 3})
	if err != nil || out != `{"sum":5,"version":"0.7.0"}` {
		t.Fatal(out, err)
	}
	if !r.Has("add") || r.Has("nothing") {
		t.Fatal("Has")
	}
}

func TestAsyncAndAwaitWork(t *testing.T) {
	r, _ := load(t, `
	  const later = async (v) => { await null; return v * 2; };
	  glossa.register({
	    async run(a) { const x = await later(a); const [p, q] = await Promise.all([later(1), later(2)]); return { x, p, q, spread: {...{a: 1}, b: [1, 2].includes(2)} }; },
	    async fails() { await null; throw new Error("it broke"); }
	  });`)
	out, err := call(t, r, "run", 21)
	if err != nil || out != `{"x":42,"p":2,"q":4,"spread":{"a":1,"b":true}}` {
		t.Fatal(out, err)
	}
	_, err = call(t, r, "fails", nil)
	var pe *Error
	if !errors.As(err, &pe) || pe.Message != "it broke" || pe.Stopped {
		t.Fatalf("%v", err)
	}
	if !strings.Contains(err.Error(), "Demo tool ran into a problem: it broke") {
		t.Fatal(err)
	}
}

func TestACallThatWaitsReturnsAPromiseResolvedOnThePluginGoroutine(t *testing.T) {
	r, _ := load(t, `glossa.register({ async go() { const a = await later(5); const b = await later(a + 1); return b; } });`)
	// Install a test-only function that waits the way glossa.net does.
	done := make(chan struct{})
	r.post(func() {
		_ = r.vm.Set("later", func(n int) any {
			return r.async(func(ctx context.Context) (any, error) { time.Sleep(20 * time.Millisecond); return n, nil })
		})
		close(done)
	})
	<-done
	out, err := call(t, r, "go", nil)
	if err != nil || out != "6" {
		t.Fatal(out, err)
	}
	if r.pending.Load() != 0 {
		t.Fatal("pending calls left:", r.pending.Load())
	}
}

func TestAnEndlessLoopIsStopped(t *testing.T) {
	r, _ := load(t, `glossa.register({ spin() { while (true) {} }, fine() { return 1; } });`)
	start := time.Now()
	_, err := call(t, r, "spin", nil)
	var pe *Error
	if !errors.As(err, &pe) || !pe.Stopped || pe.Message != "Stopped: took too long" {
		t.Fatalf("%v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("it took", time.Since(start))
	}
	if r.Stopped() != "took too long" {
		t.Fatal(r.Stopped())
	}
	// A stopped plugin stays stopped, and says why again.
	if _, err := call(t, r, "fine", nil); err == nil || !strings.Contains(err.Error(), "Stopped: took too long") {
		t.Fatal(err)
	}
}

func TestAnEndlessLoopAfterAnAwaitIsStoppedToo(t *testing.T) {
	r, _ := load(t, `glossa.register({ async spin() { await null; for (;;) {} } });`)
	if _, err := call(t, r, "spin", nil); err == nil || !strings.Contains(err.Error(), "took too long") {
		t.Fatal(err)
	}
}

func TestACallThatNeverFinishesIsStopped(t *testing.T) {
	r, _ := load(t, `glossa.register({ hang() { return new Promise(() => {}); } });`)
	_, err := call(t, r, "hang", nil)
	if err == nil || !strings.Contains(err.Error(), "took too long") {
		t.Fatal(err)
	}
}

func TestTooManyWaitingCallsStopThePlugin(t *testing.T) {
	r, _ := load(t, `glossa.register({ async many() { const all = []; for (let i = 0; i < 10; i++) all.push(slow()); return await Promise.all(all); } });`)
	done := make(chan struct{})
	release := make(chan struct{})
	r.post(func() {
		_ = r.vm.Set("slow", func() any {
			return r.async(func(ctx context.Context) (any, error) {
				select {
				case <-release:
				case <-ctx.Done():
				}
				return 1, nil
			})
		})
		close(done)
	})
	<-done
	_, err := call(t, r, "many", nil)
	close(release)
	if err == nil || !strings.Contains(err.Error(), "used too many waiting calls") {
		t.Fatal(err)
	}
}

func TestCodeThatIsTooBigIsRefused(t *testing.T) {
	lim := fastLimits()
	lim.MaxCode = 100
	_, err := NewRuntime(good(), "// "+strings.Repeat("x", 200), &Services{}, lim)
	if err == nil || !strings.Contains(err.Error(), "the most") {
		t.Fatal(err)
	}
}

func TestAnErrorIsAPlainNoticeAndTheStackGoesToTheLog(t *testing.T) {
	r, lg := load(t, `function deep() { throw new TypeError("bad thing"); } glossa.register({ go() { deep(); } });`)
	_, err := call(t, r, "go", nil)
	var pe *Error
	if !errors.As(err, &pe) || pe.Message != "bad thing" || strings.Contains(pe.Message, "deep") {
		t.Fatalf("%v", err)
	}
	if !strings.Contains(lg.text(), "deep") || !strings.Contains(lg.text(), "bad thing") {
		t.Fatal("the stack is not in the log:", lg.text())
	}
}

func TestThePluginSeesNoFilesNetworkOrProcesses(t *testing.T) {
	r, _ := load(t, `glossa.register({ probe() {
	  const names = ["require", "process", "fetch", "XMLHttpRequest", "WebSocket", "setTimeout", "setInterval", "window", "document", "module", "Buffer", "importScripts", "os", "fs"];
	  return names.filter((n) => typeof globalThis[n] !== "undefined");
	} });`)
	out, err := call(t, r, "probe", nil)
	if err != nil || out != "[]" {
		t.Fatal(out, err)
	}
}

func TestTheGlossaObjectIsFrozen(t *testing.T) {
	r, _ := load(t, `glossa.register({ tamper() {
	  "use strict";
	  let changed = [];
	  try { glossa.version = "9"; changed.push("version"); } catch (e) {}
	  try { glossa.ui.notice = () => {}; changed.push("notice"); } catch (e) {}
	  try { glossa.extra = 1; changed.push("extra"); } catch (e) {}
	  try { delete glossa.ui; changed.push("ui"); } catch (e) {}
	  return { changed, version: glossa.version, frozen: Object.isFrozen(glossa) && Object.isFrozen(glossa.ui) };
	} });`)
	out, err := call(t, r, "tamper", nil)
	if err != nil || out != `{"changed":[],"version":"0.7.0","frozen":true}` {
		t.Fatal(out, err)
	}
}

func TestRegisterOnlyOnce(t *testing.T) {
	_, err := NewRuntime(good(), `glossa.register({}); glossa.register({});`, &Services{}, fastLimits())
	if err == nil || !strings.Contains(err.Error(), "only be called once") {
		t.Fatal(err)
	}
}

func TestLogsNeverHoldASecret(t *testing.T) {
	m := good()
	lg := &logs{}
	svc := &Services{Log: lg.add, Redact: func() []string { return []string{"sk-live-12345"} }}
	r, err := NewRuntime(m, `glossa.register({ go() { console.log("using sk-live-12345 now"); glossa.log("again sk-live-12345"); throw new Error("sk-live-12345 failed"); } });`, svc, fastLimits())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	_, _ = r.Call(context.Background(), "go", nil)
	if strings.Contains(lg.text(), "sk-live-12345") || !strings.Contains(lg.text(), "•••") {
		t.Fatal(lg.text())
	}
}

func TestNoticesAndQuestionsDuringACall(t *testing.T) {
	r, _ := load(t, `glossa.register({ async ask() {
	  glossa.ui.notice("Working on it");
	  const a = await glossa.ui.dialog({ title: "Choose", fields: [{ id: "which", type: "select", label: "Which one", options: [{ value: "a", label: "Alpha" }] }] });
	  return { answer: a };
	} });`)
	inv, err := r.Start("ask", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ev, err := inv.Next(ctx)
	if err != nil || ev.Kind != "notice" || ev.Text != "Working on it" {
		t.Fatalf("%+v %v", ev, err)
	}
	ev, err = inv.Next(ctx)
	if err != nil || ev.Kind != "dialog" || ev.Dialog.Spec.Title != "Choose" {
		t.Fatalf("%+v %v", ev, err)
	}
	// Only one interactive call at a time.
	if _, err := r.Start("ask", nil, true); err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatal(err)
	}
	r.ReplyDialog(ev.Dialog.ID, json.RawMessage(`{"which":"a"}`))
	ev, err = inv.Next(ctx)
	if err != nil || ev.Kind != "done" || ev.Err != nil || string(ev.Result) != `{"answer":{"which":"a"}}` {
		t.Fatalf("%+v %v", ev, err)
	}
	// The next one may start.
	inv2, err := r.Start("ask", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	inv2.Next(ctx)
	ev, _ = inv2.Next(ctx)
	r.ReplyDialog(ev.Dialog.ID, nil) // closed without answering: the plugin gets null
	ev, _ = inv2.Next(ctx)
	if string(ev.Result) != `{"answer":null}` {
		t.Fatalf("%+v", ev)
	}
}

func TestAPluginCannotAskAQuestionOutsideACallThePersonStarted(t *testing.T) {
	r, _ := load(t, `glossa.register({ async ask() { return await glossa.ui.dialog({ title: "Hi", fields: [{ id: "a", type: "text", label: "A" }] }); } });`)
	_, err := call(t, r, "ask", nil)
	if err == nil || !strings.Contains(err.Error(), "can only be asked while the person is using the plugin") {
		t.Fatal(err)
	}
}

func TestNoticeAndFormWordsAreChecked(t *testing.T) {
	r, _ := load(t, `glossa.register({
	  long() { glossa.ui.notice("x".repeat(500)); },
	  code() { glossa.ui.notice("call glossa.items.list() now"); },
	  async badform() { return await glossa.ui.dialog({ title: "Hi", fields: [{ id: "a", type: "script", label: "A" }] }); },
	});`)
	for _, n := range []string{"long", "code"} {
		if _, err := call(t, r, n, nil); err == nil || !strings.Contains(err.Error(), "notice") {
			t.Fatalf("%s: %v", n, err)
		}
	}
	inv, _ := r.Start("badform", nil, true)
	ev, _ := inv.Next(context.Background())
	if ev.Err == nil || !strings.Contains(ev.Err.Error(), "script") {
		t.Fatalf("%+v", ev)
	}
}

func TestANoticeOutsideACallGoesToTheHost(t *testing.T) {
	var got []string
	var mu sync.Mutex
	svc := &Services{Notice: func(p, text string) { mu.Lock(); got = append(got, p+": "+text); mu.Unlock() }}
	r, err := NewRuntime(good(), `glossa.register({ go() { glossa.ui.notice("Done in the background"); } });`, svc, fastLimits())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := r.Call(context.Background(), "go", nil); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0] != "demo-tool: Done in the background" {
		t.Fatal(got)
	}
}

func TestAMissingHandlerIsAPlainError(t *testing.T) {
	r, _ := load(t, `glossa.register({});`)
	if _, err := call(t, r, "ready", nil); err == nil || !strings.Contains(err.Error(), "no \"ready\"") {
		t.Fatal(err)
	}
}
