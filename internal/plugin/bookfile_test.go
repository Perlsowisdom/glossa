package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// These tests cover books.file (ADR 0025) with a stand-in licence check. The real one (assistant.BookFileGate) is tested in
// bookfile_gate_test.go, outside this package, because the assistant package imports this one.

const bookFileCode = `glossa.register({
  async info(a) { const f = await glossa.books.file(a.id); return { keys: Object.keys(f).sort(), fileKeys: Object.keys(f.file).sort(), name: f.name, size: f.size, format: f.format, handleSize: f.file.size }; },
  async send(a) { const f = await glossa.books.file(a.id); const r = await glossa.net.fetch("https://example.com/up", { method: "PUT", bodyBytes: f.file }); return r.status; },
  async sendForm(a) { const f = await glossa.books.file(a.id); const r = await glossa.net.fetch("https://example.com/up", { method: "POST", multipart: { parts: [ { headers: { "Content-Type": "application/epub+zip" }, bytes: f.file } ] } }); return r.status; },
  async many(a) { let n = 0; for (let i = 0; i < 12; i++) { await glossa.books.file(a.id); n++; } return n; },
  async text(a) { const f = await glossa.books.file(a.id); try { return "got " + String(f.file.handle.length) + (f.file.bytes ? " bytes?!" : ""); } catch (e) { return e.message; } },
});`

type bookFileRig struct {
	*rig
	reg  *command.Registry
	env  *command.Env
	into string
	got  chan []byte
	mu   sync.Mutex
	seen int
}

// newBookFileRig is a library with books in it, a plugin with the given permissions and a fake web server that keeps what is put to it.
// refuse lists the book ids the stand-in licence check refuses.
func newBookFileRig(t *testing.T, refuse map[string]string, perms ...string) *bookFileRig {
	t.Helper()
	b := &bookFileRig{rig: newRig(t), reg: newBooksReg(), got: make(chan []byte, 8), into: t.TempDir()}
	b.env = &command.Env{Store: openStore(t)}
	cfg, _ := fakeWeb(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") { // keep the file part only
			if i := bytes.Index(body, []byte("\r\n\r\n")); i >= 0 {
				body = body[i+4:]
				if j := bytes.LastIndex(body, []byte("\r\n--")); j >= 0 {
					body = body[:j]
				}
			}
		}
		b.mu.Lock()
		b.seen++
		b.mu.Unlock()
		b.got <- body
		w.WriteHeader(200)
	}))
	b.svc.Net = cfg
	b.svc.Books = registryBooks{reg: b.reg, env: b.env, into: b.into}
	gate := func(_ context.Context, id string) error {
		if why, ok := refuse[id]; ok {
			return errors.New(why)
		}
		return nil
	}
	b.svc.BookFiles = NewRegistryBookFiles(b.reg, b.env, gate)
	return b
}

func (b *bookFileRig) add(t *testing.T, name string, data []byte) string {
	t.Helper()
	got, err := b.svc.Books.Add(context.Background(), NewBook{Name: name, Data: data, Title: name})
	if err != nil || got.ID == "" {
		t.Fatal(got, err)
	}
	return got.ID
}

func TestABookTheLibraryHoldsGivesItsFileAsAHandleThatCanBeSent(t *testing.T) {
	b := newBookFileRig(t, nil, "books.file", "net:example.com")
	epub := testEPUB("Lectures on Romans", "Martin Luther", "All things work together for good.")
	id := b.add(t, "Romans.epub", epub)
	r := b.run(t, withPerms("books.file", "net:example.com"), bookFileCode)

	out, err := call(t, r, "info", map[string]any{"id": id})
	if err != nil {
		t.Fatal(err)
	}
	var info struct {
		Keys, FileKeys []string
		Name, Format   string
		Size           int
		HandleSize     int
	}
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		t.Fatal(err)
	}
	// The plugin gets the name, the size and the format, and a handle with nothing in it to read.
	if strings.Join(info.Keys, ",") != "file,format,name,size" || strings.Join(info.FileKeys, ",") != "handle,size" ||
		info.Name != "Romans.epub" || info.Format != "epub" || info.Size != len(epub) || info.HandleSize != len(epub) {
		t.Fatalf("%s", out)
	}

	// Sent with bodyBytes, the file arrives byte for byte; so it does as a part of a multipart body.
	if s, err := call(t, r, "send", map[string]any{"id": id}); err != nil || s != "200" {
		t.Fatal(s, err)
	}
	if got := <-b.got; !bytes.Equal(got, epub) {
		t.Fatalf("the server got %d bytes, not the %d of the book", len(got), len(epub))
	}
	if s, err := call(t, r, "sendForm", map[string]any{"id": id}); err != nil || s != "200" {
		t.Fatal(s, err)
	}
	if got := <-b.got; !bytes.Equal(got, epub) {
		t.Fatalf("multipart: the server got %d bytes, not the %d of the book", len(got), len(epub))
	}
}

func TestABookWhoseLicenceRefusesGivesAPlainErrorAndNoHandle(t *testing.T) {
	why := `Not sent: "Bought" is a personal copy, and its file stays on this computer.`
	b := newBookFileRig(t, nil, "books.file", "net:example.com")
	epub := testEPUB("Bought", "A", "Words.")
	id := b.add(t, "Bought.epub", epub)
	b.svc.BookFiles = NewRegistryBookFiles(b.reg, b.env, func(context.Context, string) error { return errors.New(why) })
	r := b.run(t, withPerms("books.file", "net:example.com"), bookFileCode)
	for _, fn := range []string{"info", "send", "text"} {
		out, err := call(t, r, fn, map[string]any{"id": id})
		if err == nil || !strings.Contains(err.Error(), "personal copy") || out != "" {
			t.Fatalf("%s: %q %v", fn, out, err)
		}
	}
	if b.seen != 0 {
		t.Fatal("a refused book was sent")
	}
	// With no licence check at all (nothing wired), there is no file either.
	b.svc.BookFiles = NewRegistryBookFiles(b.reg, b.env, nil)
	r2 := b.run(t, withPerms("books.file", "net:example.com"), bookFileCode)
	if _, err := call(t, r2, "info", map[string]any{"id": id}); err == nil || !strings.Contains(err.Error(), "not available here") {
		t.Fatalf("%v", err)
	}
}

func TestBooksFileNeedsItsPermissionAndRefusesWhatItShould(t *testing.T) {
	b := newBookFileRig(t, nil, "books.file", "net:example.com")
	id := b.add(t, "A.epub", testEPUB("A", "B", "Words."))

	// Without books.file, and with only books.add or text.read, it throws.
	for _, perms := range [][]string{{"net:example.com"}, {"books.add", "text.read", "net:example.com"}} {
		r := b.run(t, withPerms(perms...), bookFileCode)
		if _, err := call(t, r, "info", map[string]any{"id": id}); err == nil || !strings.Contains(err.Error(), "didn't ask for permission to read your books' files") {
			t.Fatalf("%v: %v", perms, err)
		}
	}
	r := b.run(t, withPerms("books.file", "net:example.com"), bookFileCode)
	for id, want := range map[string]string{"no-such-book": "No item no-such-book", "../../etc": "not a book id", "": "not a book id"} {
		if _, err := call(t, r, "info", map[string]any{"id": id}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", id, err)
		}
	}

	// An item that is not a book file the library holds (a module, a note) is refused whatever its licence says.
	for _, set := range []store.Row{{"kind": "bible"}, {"source": "module"}, {"module_id": "web"}} {
		if err := b.env.Store.Write(context.Background(), "test", func(tx *store.Tx) error { return tx.Update("items", store.ByID(id), set) }); err != nil {
			t.Fatal(err)
		}
		if _, err := call(t, r, "info", map[string]any{"id": id}); err == nil || !strings.Contains(err.Error(), "not a book file in your library") {
			t.Errorf("%v: %v", set, err)
		}
		b.env.Store.Write(context.Background(), "test", func(tx *store.Tx) error {
			return tx.Update("items", store.ByID(id), store.Row{"kind": "book", "source": "import", "module_id": nil})
		})
	}
	if _, err := call(t, r, "info", map[string]any{"id": id}); err != nil {
		t.Fatal("the book was refused after being put back", err)
	}
}

func TestABookBiggerThanAPluginMayHoldGivesAPlainErrorAndHandlesAreLimited(t *testing.T) {
	b := newBookFileRig(t, nil, "books.file", "net:example.com")
	id := b.add(t, "A.epub", testEPUB("A", "B", "Words."))
	r := b.run(t, withPerms("books.file", "net:example.com"), bookFileCode)

	// Eight handles at once, as for net.download: the ninth is refused in plain words.
	if _, err := call(t, r, "many", map[string]any{"id": id}); err == nil || !strings.Contains(err.Error(), "holds too much data at once") {
		t.Fatalf("%v", err)
	}

	old := maxBookFile
	maxBookFile = 100
	t.Cleanup(func() { maxBookFile = old })
	if _, err := call(t, r, "info", map[string]any{"id": id}); err == nil || !strings.Contains(err.Error(), "bigger than") {
		t.Fatalf("%v", err)
	}
}

func TestBooksFileIsRefusedForAPluginThatKeepsSyncFiles(t *testing.T) {
	m := good()
	m.Kind = KindSync
	m.Permissions = []string{"books.file"}
	if probs := m.Validate(CheckOptions{}); !has(probs, "only sees Glossa's encrypted sync files") {
		t.Fatal(probs)
	}
	if _, err := ParsePerm("books.file"); err != nil {
		t.Fatal(err)
	}
}

func TestTheInstallScreenSaysWhatBooksFileDoes(t *testing.T) {
	got := DescribePerm("books.file")
	if !strings.HasPrefix(got, "Read your books' files, to send them somewhere.") || !strings.Contains(got, "A personal copy goes only after Glossa asks you") {
		t.Fatal(got)
	}
}
