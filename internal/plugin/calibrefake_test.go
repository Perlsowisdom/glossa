package plugin

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// fakeCalibre is a content server on a free loopback port, shaped from Calibre's manual: the OPDS catalogue as OPDS 2 JSON with the
// catalogue's own search link, /get/<FORMAT>/<id>/<library> downloads, the sign-in the manual describes (Digest, or Basic), and the
// viewer's highlight addresses. It records every request, and fails the test at once for anything that could change a book: the plugin
// may only GET, and POST only the highlight address.

type calBook struct {
	ID     int
	Title  string
	Author string
	Files  map[string][]byte // FORMAT -> bytes
}

type fakeCalibre struct {
	t    *testing.T
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []string

	books []calBook
	anns  map[string][]map[string]any // "1-EPUB" -> the highlights the viewer keeps for it

	user, pass  string // the server asks for these (Digest) when set
	basic       bool   // ask for Basic instead
	noHighlight bool   // the highlight addresses answer 404, as a server that does not share them does
	posts       int    // highlight posts received
}

const calibreLibrary = "Library"

func newFakeCalibre(t *testing.T, books ...calBook) *fakeCalibre {
	f := &fakeCalibre{t: t, books: books, anns: map[string][]map[string]any{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeCalibre) port() string { return mustPort(f.srv.URL) }
func (f *fakeCalibre) addr() string { return "127.0.0.1:" + f.port() }

func (f *fakeCalibre) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reqs...)
}

func (f *fakeCalibre) count(prefix string) int {
	n := 0
	for _, r := range f.requests() {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeCalibre) setAnnotations(book int, format string, list ...map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.anns[fmt.Sprintf("%d-%s", book, format)] = list
}

func (f *fakeCalibre) annotations(book int, format string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.anns[fmt.Sprintf("%d-%s", book, format)]...)
}

func md5hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

var digestPart = regexp.MustCompile(`(\w+)=(?:"([^"]*)"|([^\s,]+))`)

// signedIn checks the Authorization header the way the manual says a client signs in.
func (f *fakeCalibre) signedIn(r *http.Request) bool {
	h := r.Header.Get("Authorization")
	if f.basic {
		u, p, ok := r.BasicAuth()
		return ok && u == f.user && p == f.pass
	}
	if !strings.HasPrefix(h, "Digest ") {
		return false
	}
	got := map[string]string{}
	for _, m := range digestPart.FindAllStringSubmatch(h[7:], -1) {
		v := m[2]
		if v == "" {
			v = m[3]
		}
		got[m[1]] = v
	}
	if got["username"] != f.user || got["uri"] != r.URL.RequestURI() {
		return false
	}
	ha1 := md5hex(f.user + ":calibre:" + f.pass)
	ha2 := md5hex(r.Method + ":" + got["uri"])
	want := md5hex(ha1 + ":" + got["nonce"] + ":" + got["nc"] + ":" + got["cnonce"] + ":" + got["qop"] + ":" + ha2)
	return got["response"] == want && got["nonce"] == "n0nce"
}

func (f *fakeCalibre) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.reqs = append(f.reqs, r.Method+" "+r.URL.RequestURI())
	f.mu.Unlock()
	if r.Method != "GET" && !(r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/book-update-annotations/")) {
		f.t.Errorf("the plugin made a request that could change something in Calibre: %s %s", r.Method, r.URL.Path)
		http.Error(w, "no", 405)
		return
	}
	if f.user != "" && !f.signedIn(r) {
		if f.basic {
			w.Header().Set("WWW-Authenticate", `Basic realm="calibre"`)
		} else {
			w.Header().Set("WWW-Authenticate", `Digest realm="calibre", nonce="n0nce", qop="auth", opaque="op"`)
		}
		http.Error(w, "sign in", 401)
		return
	}
	p := r.URL.Path
	switch {
	case p == "/opds":
		f.json(w, map[string]any{
			"metadata":   map[string]any{"title": "Calibre"},
			"links":      []any{map[string]any{"rel": "search", "href": "/opds/search{?query}", "type": "application/opds+json", "templated": true}},
			"navigation": []any{map[string]any{"title": "All books", "href": "/opds/navcatalog/allbooks", "type": "application/opds+json"}},
		})
	case p == "/opds/navcatalog/allbooks":
		f.json(w, f.feed(""))
	case p == "/opds/search":
		f.json(w, f.feed(strings.ToLower(r.URL.Query().Get("query"))))
	case strings.HasPrefix(p, "/get/"):
		var format string
		var id int
		var lib string
		if _, err := fmt.Sscanf(strings.ReplaceAll(p[len("/get/"):], "/", " "), "%s %d %s", &format, &id, &lib); err != nil {
			http.NotFound(w, r)
			return
		}
		for _, b := range f.books {
			if b.ID == id && b.Files[format] != nil {
				w.Write(b.Files[format])
				return
			}
		}
		http.NotFound(w, r)
	case strings.HasPrefix(p, "/book-get-annotations/"):
		if f.noHighlight {
			http.NotFound(w, r)
			return
		}
		key := p[strings.LastIndex(p, "/")+1:]
		f.mu.Lock()
		list := f.anns[key]
		f.mu.Unlock()
		f.json(w, map[string]any{"highlight": list})
	case strings.HasPrefix(p, "/book-update-annotations/"):
		if f.noHighlight {
			http.NotFound(w, r)
			return
		}
		key := p[strings.LastIndex(p, "/")+1:]
		body, _ := io.ReadAll(r.Body)
		var in struct {
			Highlight []map[string]any `json:"highlight"`
		}
		if err := json.Unmarshal(body, &in); err != nil {
			http.Error(w, "bad", 400)
			return
		}
		f.mu.Lock()
		f.posts++
		cur := f.anns[key]
	next:
		for _, h := range in.Highlight { // merged by uuid, as the viewer does
			for i := range cur {
				if cur[i]["uuid"] == h["uuid"] {
					cur[i] = h
					continue next
				}
			}
			cur = append(cur, h)
		}
		f.anns[key] = cur
		f.mu.Unlock()
		f.json(w, map[string]any{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeCalibre) json(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/opds+json")
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fakeCalibre) feed(query string) map[string]any {
	var pubs []any
	for _, b := range f.books {
		if query != "" && !strings.Contains(strings.ToLower(b.Title+" "+b.Author), query) {
			continue
		}
		var links []any
		for _, format := range []string{"EPUB", "PDF", "MOBI"} {
			if b.Files[format] == nil {
				continue
			}
			typ := map[string]string{"EPUB": "application/epub+zip", "PDF": "application/pdf", "MOBI": "application/x-mobipocket-ebook"}[format]
			links = append(links, map[string]any{"rel": "http://opds-spec.org/acquisition", "href": fmt.Sprintf("/get/%s/%d/%s", format, b.ID, calibreLibrary), "type": typ})
		}
		pubs = append(pubs, map[string]any{
			"metadata": map[string]any{"title": b.Title, "author": []any{map[string]any{"name": b.Author}}, "published": "1515-01-01T00:00:00+00:00", "language": "en"},
			"links":    links,
		})
	}
	return map[string]any{"metadata": map[string]any{"title": "Books"}, "publications": pubs}
}
