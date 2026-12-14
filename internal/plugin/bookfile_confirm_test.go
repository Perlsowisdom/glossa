package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/store"
)

// Personal copies with confirmation (ADR 0025 addendum, T95), with a stand-in licence check and a stand-in for the person's answer.

const confirmCode = `glossa.register({
  async info(a) { try { const f = await glossa.books.file(a.id); return { ok: true, size: f.size }; } catch (e) { return { code: e.code || "", msg: e.message }; } },
});`

type confirmRig struct {
	*bookFileRig
	mu      sync.Mutex
	state   string // what the stand-in licence says about the book: "personal", "nostore", "shareable"
	asked   []ConfirmRequest
	answer  string
	onAsk   func() // runs while the question is open (the licence may change)
	allowed StoreFileAllow
}

func newConfirmRig(t *testing.T, answer string) (*confirmRig, string) {
	t.Helper()
	c := &confirmRig{bookFileRig: newBookFileRig(t, nil, "books.file", "net:example.com", "net:drive.example.com"), state: "personal", answer: answer}
	id := c.add(t, "Bought.epub", testEPUB("Bought", "A", "Words."))
	gate := func(_ context.Context, _ string) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		switch c.state {
		case "personal":
			return &PersonalCopyError{Title: "Bought", Reason: errors.New(`Not sent: "Bought" is a personal copy, and its file stays on this computer.`)}
		case "nostore":
			return errors.New(`Not sent: the licence of "Bought" does not allow keeping a copy of it.`)
		}
		return nil
	}
	c.svc.BookFiles = NewRegistryBookFiles(c.reg, c.env, gate)
	c.allowed = StoreFileAllow{Store: c.env.Store}
	c.svc.FileAllow = c.allowed
	c.svc.ConfirmFile = func(_ context.Context, req ConfirmRequest) string {
		c.mu.Lock()
		c.asked = append(c.asked, req)
		fn, ans := c.onAsk, c.answer
		c.mu.Unlock()
		if fn != nil {
			fn()
		}
		return ans
	}
	return c, id
}

func (c *confirmRig) asks() int { c.mu.Lock(); defer c.mu.Unlock(); return len(c.asked) }

type infoOut struct {
	Ok        bool
	Size      int
	Code, Msg string
}

func personInfo(t *testing.T, r *Runtime, id string) infoOut {
	t.Helper()
	out, _, err := callPerson(t, r, "info", map[string]any{"id": id})
	if err != nil {
		t.Fatal(err)
	}
	var o infoOut
	if err := json.Unmarshal([]byte(out), &o); err != nil {
		t.Fatal(out, err)
	}
	return o
}

func syncInfo(t *testing.T, r *Runtime, id string) infoOut {
	t.Helper()
	out, err := call(t, r, "info", map[string]any{"id": id})
	if err != nil {
		t.Fatal(err)
	}
	var o infoOut
	if err := json.Unmarshal([]byte(out), &o); err != nil {
		t.Fatal(out, err)
	}
	return o
}

func TestAPersonalCopyWithNobodyToAskGivesNeedsConfirmationAndNoQuestion(t *testing.T) {
	c, id := newConfirmRig(t, ChoiceOnce)
	r := c.run(t, withPerms("books.file", "net:example.com", "net:drive.example.com"), confirmCode)
	o := syncInfo(t, r, id) // a call the person did not start (a command, or a sync run)
	if o.Ok || o.Code != CodeNeedsConfirmation || c.asks() != 0 {
		t.Fatalf("%+v asked %d", o, c.asks())
	}
	if strings.Contains(o.Msg, "Bought") || o.Code != "needs_confirmation" {
		t.Fatalf("the error says too much: %+v", o)
	}
}

func TestSendThisTimeGivesTheFileAndAsksAgainNextCall(t *testing.T) {
	c, id := newConfirmRig(t, ChoiceOnce)
	r := c.run(t, withPerms("books.file", "net:example.com", "net:drive.example.com"), confirmCode)
	for i := 1; i <= 2; i++ {
		if o := personInfo(t, r, id); !o.Ok || o.Size == 0 || c.asks() != i {
			t.Fatalf("call %d: %+v asked %d", i, o, c.asks())
		}
	}
	if c.allowed.Count(context.Background(), "demo-tool") != 0 {
		t.Fatal("Send this time was remembered")
	}
	// The question is made by Glossa from the book, the plugin and the hosts it declared.
	q := c.asked[0]
	if q.Book != "Bought" || q.Plugin == "" || strings.Join(q.Hosts, ",") != "drive.example.com,example.com" {
		t.Fatalf("%+v", q)
	}
}

func TestAlwaysIsRememberedPerBookAndWorksFromASyncRunToo(t *testing.T) {
	c, id := newConfirmRig(t, ChoiceAlways)
	r := c.run(t, withPerms("books.file", "net:example.com", "net:drive.example.com"), confirmCode)
	if o := personInfo(t, r, id); !o.Ok || c.asks() != 1 {
		t.Fatalf("%+v", o)
	}
	if o := personInfo(t, r, id); !o.Ok || c.asks() != 1 {
		t.Fatalf("asked again: %+v %d", o, c.asks())
	}
	if o := syncInfo(t, r, id); !o.Ok || c.asks() != 1 {
		t.Fatalf("a call with nobody there: %+v %d", o, c.asks())
	}
	// It is for this book and this plugin only.
	other := c.add(t, "Other.epub", testEPUB("Other", "B", "More words."))
	if o := syncInfo(t, r, other); o.Ok || o.Code != CodeNeedsConfirmation {
		t.Fatalf("another book went: %+v", o)
	}
	if c.allowed.Allowed(context.Background(), "another-plugin", id) {
		t.Fatal("another plugin was allowed")
	}
	// It is a per-device setting kept apart from the plugin's own settings, so it does not sync.
	var key string
	if err := c.env.Store.QueryRow(context.Background(), `SELECT key FROM settings WHERE key LIKE '%books-file%'`).Scan(&key); err != nil || !strings.HasPrefix(key, "plugin.device.") {
		t.Fatal(key, err)
	}
	// Forget ("Forget books you allowed") asks again.
	if err := c.allowed.Forget(context.Background(), "demo-tool"); err != nil || c.allowed.Count(context.Background(), "demo-tool") != 0 {
		t.Fatal(err)
	}
	if o := syncInfo(t, r, id); o.Ok || o.Code != CodeNeedsConfirmation {
		t.Fatalf("after Forget: %+v", o)
	}
}

func TestDontSendGivesDeclinedAndNoHandle(t *testing.T) {
	for _, ans := range []string{ChoiceNo, "", "yes please", "ONCE"} {
		c, id := newConfirmRig(t, ans)
		r := c.run(t, withPerms("books.file", "net:example.com", "net:drive.example.com"), confirmCode)
		o := personInfo(t, r, id)
		if o.Ok || o.Code != CodeDeclined || strings.Contains(o.Msg, "Bought") || c.asks() != 1 {
			t.Fatalf("%q: %+v", ans, o)
		}
		if c.allowed.Count(context.Background(), "demo-tool") != 0 {
			t.Fatal("a no was remembered")
		}
	}
}

func TestALicenceThatForbidsKeepingACopyIsRefusedWithNoQuestion(t *testing.T) {
	c, id := newConfirmRig(t, ChoiceAlways)
	c.state = "nostore"
	r := c.run(t, withPerms("books.file", "net:example.com", "net:drive.example.com"), confirmCode)
	if o := personInfo(t, r, id); o.Ok || o.Code != "" || !strings.HasPrefix(o.Msg, "Not sent") || c.asks() != 0 {
		t.Fatalf("%+v asked %d", o, c.asks())
	}
}

func TestAShippedModuleIsRefusedWithNoQuestion(t *testing.T) {
	c, id := newConfirmRig(t, ChoiceAlways)
	r := c.run(t, withPerms("books.file", "net:example.com", "net:drive.example.com"), confirmCode)
	if err := c.env.Store.Write(context.Background(), "test", func(tx *store.Tx) error { return tx.Update("items", store.ByID(id), store.Row{"source": "module"}) }); err != nil {
		t.Fatal(err)
	}
	// Not even a remembered Always opens it.
	_ = c.allowed.Allow(context.Background(), "demo-tool", id)
	if o := personInfo(t, r, id); o.Ok || !strings.Contains(o.Msg, "not a book file in your library") || c.asks() != 0 {
		t.Fatalf("%+v asked %d", o, c.asks())
	}
}

func TestTheLicenceIsReadAgainAfterTheAnswer(t *testing.T) {
	c, id := newConfirmRig(t, ChoiceAlways)
	c.onAsk = func() { c.mu.Lock(); c.state = "nostore"; c.mu.Unlock() } // changed while the dialog was open
	r := c.run(t, withPerms("books.file", "net:example.com", "net:drive.example.com"), confirmCode)
	if o := personInfo(t, r, id); o.Ok || !strings.Contains(o.Msg, "does not allow keeping a copy") {
		t.Fatalf("%+v", o)
	}
	if c.allowed.Count(context.Background(), "demo-tool") != 0 {
		t.Fatal("an Always was kept for a book that was refused")
	}
}

func TestAnAllowedBookIsStillRefusedWhenItsLicenceNowForbidsIt(t *testing.T) {
	c, id := newConfirmRig(t, ChoiceAlways)
	r := c.run(t, withPerms("books.file", "net:example.com", "net:drive.example.com"), confirmCode)
	if o := personInfo(t, r, id); !o.Ok {
		t.Fatalf("%+v", o)
	}
	c.mu.Lock()
	c.state = "nostore"
	c.mu.Unlock()
	if o := syncInfo(t, r, id); o.Ok || !strings.HasPrefix(o.Msg, "Not sent") {
		t.Fatalf("%+v", o)
	}
}

// With no stand-in for the person, the question goes out as an event of the call, made by Glossa, and the answer comes back by its number.
func TestTheQuestionIsAnEventGlossaDrawsAndTheAnswerComesBackByNumber(t *testing.T) {
	c, id := newConfirmRig(t, "")
	c.svc.ConfirmFile = nil
	r := c.run(t, withPerms("books.file", "net:example.com", "net:drive.example.com"), confirmCode)
	inv, err := r.Start("info", map[string]any{"id": id}, true)
	if err != nil {
		t.Fatal(err)
	}
	var out string
	for {
		ev, err := inv.Next(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == "confirm" {
			q := ev.Confirm
			if q == nil || q.ID == 0 || q.Book != "Bought" || len(q.Hosts) != 2 || ev.Dialog != nil {
				t.Fatalf("%+v", q)
			}
			r.ReplyConfirm(q.ID, ChoiceOnce)
		}
		if ev.Kind == "done" {
			out = string(ev.Result)
			break
		}
	}
	if !strings.Contains(out, `"ok":true`) {
		t.Fatal(out)
	}
	// A form the plugin draws (glossa.ui.dialog) cannot answer it: a reply to a form's number reaches no confirmation.
	r.ReplyConfirm(99, ChoiceAlways)
}

func TestRemovingAPluginForgetsTheBooksAllowedAndTheCardCanForgetThem(t *testing.T) {
	ctx := context.Background()
	g := newMgr(t, nil)
	installFixture(t, g)
	a := StoreFileAllow{Store: g.env.Store}
	for _, id := range []string{"fixture-connection", "other-plugin"} {
		if err := a.Allow(ctx, id, "book-1"); err != nil {
			t.Fatal(err)
		}
	}
	var card CardOut
	if err := g.run(t, "plugin.card", IDParams{ID: "fixture-connection"}, &card); err != nil || card.AllowedBooks != 1 {
		t.Fatal(card.AllowedBooks, err)
	}
	// "Forget books you allowed" on the card forgets this plugin's books only.
	if _, err := g.m.forgetFiles(ctx, g.env, IDParams{ID: "fixture-connection"}); err != nil {
		t.Fatal(err)
	}
	if a.Count(ctx, "fixture-connection") != 0 || a.Count(ctx, "other-plugin") != 1 {
		t.Fatal("Forget reached the wrong plugin")
	}
	_ = a.Allow(ctx, "fixture-connection", "book-2")
	if err := g.run(t, "plugin.remove", RemoveParams{ID: "fixture-connection"}, nil); err != nil {
		t.Fatal(err)
	}
	if a.Count(ctx, "fixture-connection") != 0 || a.Count(ctx, "other-plugin") != 1 {
		t.Fatal("uninstalling did not forget the books allowed")
	}
}
