package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/library"
)

// testEPUB makes a small but real EPUB: one chapter whose paragraphs are given.
func testEPUB(title, author string, paras ...string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	add("mimetype", "application/epub+zip")
	add("META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`)
	add("OEBPS/content.opf", fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="uid">urn:uuid:%s</dc:identifier><dc:title>%s</dc:title><dc:creator>%s</dc:creator></metadata><manifest><item id="c1" href="text/ch1.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="c1"/></spine></package>`, strings.ReplaceAll(title, " ", "-"), title, author))
	body := "<h1>Chapter One</h1>"
	for _, p := range paras {
		body += "<p>" + p + "</p>"
	}
	add("OEBPS/text/ch1.xhtml", `<?xml version="1.0" encoding="UTF-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>One</title></head><body>`+body+`</body></html>`)
	zw.Close()
	return buf.Bytes()
}

// booksHost is a library, a place books are copied to, a plugin runtime with books.add and a fake web server on this computer.
type booksHost struct {
	t    *testing.T
	reg  *command.Registry
	env  *command.Env
	into string
	web  *httptest.Server
	rt   *Runtime
}

func newBooksHost(t *testing.T, files map[string][]byte, perms ...string) *booksHost {
	t.Helper()
	h := &booksHost{t: t, reg: command.NewRegistry(), into: t.TempDir()}
	core.Register(h.reg)
	library.Register(h.reg)
	h.env = &command.Env{Store: openStore(t)}
	h.web = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(h.web.Close)
	port := h.port()
	perms = append(perms, fmt.Sprintf("net:loopback:%s", port))
	svc := &Services{Version: "0.7.0", Net: NetConfig{Rate: 1000, Burst: 1000}, Books: registryBooks{reg: h.reg, env: h.env, into: h.into}}
	return h.start(svc, perms)
}

func (h *booksHost) port() string { return mustPort(h.web.URL) }

func mustPort(raw string) string {
	u, _ := url.Parse(raw)
	return u.Port()
}

func (h *booksHost) start(svc *Services, perms []string) *booksHost {
	h.t.Helper()
	m := good()
	m.Permissions = perms
	rt, err := NewRuntime(m, `glossa.register({
	  async add(a) { const d = await glossa.net.download(a.url); return d.bytes ? await glossa.books.add({ ...a.book, file: d.bytes }) : { status: d.status, bytes: d.bytes }; },
	  async keep(a) { const d = await glossa.net.download(a.url); globalThis.kept = d.bytes; return d.bytes.size; },
	  async reuse(a) { return await glossa.books.add({ file: globalThis.kept, name: "again.epub" }); },
	  async shape() { return Object.keys(glossa.books); },
	});`, svc, fastLimits())
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(rt.Close)
	h.rt = rt
	return h
}

func (h *booksHost) add(path string, book map[string]any) (map[string]any, error) {
	h.t.Helper()
	out, err := h.rt.Call(context.Background(), "add", map[string]any{"url": h.web.URL + path, "book": book})
	var v map[string]any
	if err == nil {
		_ = json.Unmarshal(out, &v)
	}
	return v, err
}

func (h *booksHost) titles() []string {
	h.t.Helper()
	res, err := h.reg.Run(context.Background(), h.env, "library.items", []byte(`{}`))
	if err != nil {
		h.t.Fatal(err)
	}
	raw, _ := json.Marshal(res)
	var l struct{ Items []struct{ Title string } }
	_ = json.Unmarshal(raw, &l)
	var out []string
	for _, i := range l.Items {
		out = append(out, i.Title)
	}
	return out
}

func TestABookIsAddedLikeOneAddedByHandAndTheSameFileOnlyOnce(t *testing.T) {
	epub := testEPUB("Lectures on Romans", "Martin Luther", "All things work together for good.")
	h := newBooksHost(t, map[string][]byte{"/a.epub": epub}, "books.add")

	first, err := h.add("/a.epub", map[string]any{"name": "Lectures on Romans - Luther.epub", "title": "Romans (from Calibre)", "authors": []string{"M. Luther"}, "year": 1515})
	if err != nil || first["added"] != true || first["bookId"] == "" {
		t.Fatalf("%v %v", first, err)
	}
	// It went through the normal path: the file is in the library folder, and the details the plugin gave are on the new book.
	if _, err := os.Stat(filepath.Join(h.into, "Lectures on Romans - Luther.epub")); err != nil {
		t.Fatal("the file was not copied into the library folder:", err)
	}
	if got := h.titles(); len(got) != 1 || got[0] != "Romans (from Calibre)" {
		t.Fatalf("titles %v", got)
	}

	// The same file again, with other details: it is the library's book already, and nothing about it changes.
	second, err := h.add("/a.epub", map[string]any{"name": "Other name.epub", "title": "Something else"})
	if err != nil || second["alreadyThere"] != true || second["added"] != false || second["bookId"] != first["bookId"] {
		t.Fatalf("%v %v", second, err)
	}
	if got := h.titles(); len(got) != 1 || got[0] != "Romans (from Calibre)" {
		t.Fatalf("a book the library had was changed: %v", got)
	}
	if m, _ := filepath.Glob(filepath.Join(h.into, "*.epub")); len(m) != 1 {
		t.Fatalf("a duplicate was copied in: %v", m)
	}
}

func TestBooksAddRefusesWhatItShould(t *testing.T) {
	epub := testEPUB("Small", "A", "Words.")
	h := newBooksHost(t, map[string][]byte{"/a.epub": epub, "/junk": []byte("this is not a zip file at all")}, "books.add")

	if _, err := h.add("/a.epub", map[string]any{"name": "tool.exe"}); err == nil || !strings.Contains(err.Error(), "not a kind of book Glossa can read") {
		t.Fatalf("an unknown format: %v", err)
	}
	if _, err := h.add("/junk", map[string]any{"name": "fake.epub"}); err == nil || !strings.Contains(err.Error(), "not really EPUB") {
		t.Fatalf("a file that is not what its name says: %v", err)
	}
	old := maxAddBytes
	maxAddBytes = 100
	t.Cleanup(func() { maxAddBytes = old })
	if _, err := h.add("/a.epub", map[string]any{"name": "big.epub"}); err == nil || !strings.Contains(err.Error(), "bigger than") {
		t.Fatalf("an oversized file: %v", err)
	}
	if got := h.titles(); len(got) != 0 {
		t.Fatalf("a refused book was added: %v", got)
	}
	// A page that is not a file gives no handle, so there is nothing to add.
	if v, err := h.add("/missing.epub", map[string]any{"name": "x.epub"}); err != nil || v["status"] != float64(404) || v["bytes"] != nil {
		t.Fatalf("%v %v", v, err)
	}
}

func TestBooksAddNeedsItsPermissionCannotChangeBooksAndHandlesDoNotOutliveTheCall(t *testing.T) {
	epub := testEPUB("Small", "A", "Words.")
	files := map[string][]byte{"/a.epub": epub}

	// Without books.add the call throws, and no book is added.
	h := newBooksHost(t, files)
	if _, err := h.add("/a.epub", map[string]any{"name": "a.epub"}); err == nil || !strings.Contains(err.Error(), "didn't ask for permission to add books") {
		t.Fatalf("%v", err)
	}
	if len(h.titles()) != 0 {
		t.Fatal("a book was added without the permission")
	}

	// With it, the calls are add and file (which needs its own permission): nothing changes or removes a book.
	h = newBooksHost(t, files, "books.add")
	if out, err := h.rt.Call(context.Background(), "shape", nil); err != nil || string(out) != `["add","file"]` {
		t.Fatalf("%s %v", out, err)
	}

	// A handle is let go of when the call that made it ends, and a file handed to add is let go of at once.
	if _, err := h.rt.Call(context.Background(), "keep", map[string]any{"url": h.web.URL + "/a.epub"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.rt.Call(context.Background(), "reuse", nil); err == nil || !strings.Contains(err.Error(), "not data Glossa gave this plugin") {
		t.Fatalf("a handle outlived its call: %v", err)
	}
}

func TestAFolderThatMayOnlyBeReadGivesFilesAndRefusesWrites(t *testing.T) {
	dir := t.TempDir()
	epub := testEPUB("In a folder", "A", "Words.")
	os.WriteFile(filepath.Join(dir, "book.epub"), epub, 0o644)
	os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello"), 0o644)
	g := newRig(t)
	g.folder = dir
	g.svc.Folder = fixedFolder(dir)
	g.svc.Books = registryBooks{reg: newBooksReg(), env: &command.Env{Store: openStore(t)}, into: t.TempDir()}
	r := g.run(t, withPerms("folder:read", "books.add"), `glossa.register({ async go() {
	  const out = {};
	  out.info = (await glossa.folder.info()).problem;
	  out.list = (await glossa.folder.list("")).map((e) => e.name);
	  out.text = await glossa.folder.read("note.txt");
	  const b = await glossa.folder.readBytes("book.epub");
	  out.size = b.size;
	  out.added = (await glossa.books.add({ file: b, name: "book.epub" })).added;
	  out.outside = [];
	  for (const p of ["../x", "/abs", "book.epub/../../x"]) { try { await glossa.folder.readBytes(p); out.outside.push(p); } catch (e) {} }
	  try { await glossa.folder.write("new.txt", "x"); out.wrote = true; } catch (e) { out.wrote = e.message; }
	  return out;
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Info    string
		List    []string
		Text    string
		Size    int
		Added   bool
		Outside []string
		Wrote   any
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	if v.Info != "" || v.Text != "hello" || v.Size != len(epub) || !v.Added || len(v.Outside) != 0 || len(v.List) != 2 {
		t.Fatalf("%s", out)
	}
	if s, _ := v.Wrote.(string); !strings.Contains(s, "didn't ask for permission to use a folder") {
		t.Fatalf("a read-only folder was written to: %v", v.Wrote)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); err == nil {
		t.Fatal("a file was written")
	}
	// Reading a file never made anything in the folder either: it has what it had.
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatalf("the folder changed: %v", entries)
	}
}

func newBooksReg() *command.Registry {
	reg := command.NewRegistry()
	core.Register(reg)
	library.Register(reg)
	return reg
}

func TestFolderReadAndBooksAddAreRefusedForAPluginThatKeepsSyncFiles(t *testing.T) {
	m := good()
	m.Kind = KindSync
	for _, p := range []string{"folder:read", "books.add"} {
		m.Permissions = []string{p}
		if probs := m.Validate(CheckOptions{}); !has(probs, "only sees Glossa's encrypted sync files") {
			t.Errorf("%s: %v", p, probs)
		}
	}
}
