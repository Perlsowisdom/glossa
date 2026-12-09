package plugin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeBF is a BookFusion on a free loopback port, shaped only from docs/sources/bookfusion-api.md. The plugin keeps asking for
// www.bookfusion.com, as it does for real; the host sends that one name to this server (HostMapEnv's mechanism), so a test can never
// reach the real BookFusion. It records every request, and fails the test for a client id other than "glossa".

const bfToken = "bf-token-do-not-leak"

type bfBook struct {
	ID      int
	Title   string
	Authors []string
	Formats []string
	Files   map[string][]byte // "epub" -> bytes
}

type fakeBF struct {
	t    *testing.T
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []string
	// what the plugin sent, by request ("POST /path")
	bodies map[string][]map[string]any

	books []bfBook
	hls   map[int]map[int]map[string]any // book -> highlight id -> fields
	next  int
	pos   map[int]map[string]any
	track []map[string]any

	// signing in
	interval    int
	pending     int    // polls answered "authorization_pending" before the token
	mode        string // "" (works), "refused", "expired", "noclient"
	polls       int
	clientIDs   []string
	who         string
	otherHost   string // downloads point here instead
	offline     bool   // the connection is cut
	perPage     int    // pages of this many (books and highlights), when set
	hlFail      bool   // creating a highlight answers 500
	trackStatus int
}

func newFakeBF(t *testing.T) *fakeBF {
	f := &fakeBF{t: t, hls: map[int]map[int]map[string]any{}, next: 100, pos: map[int]map[string]any{}, bodies: map[string][]map[string]any{}, who: "reader@example.com"}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeBF) addr() string { return f.srv.Listener.Addr().String() }

func (f *fakeBF) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reqs...)
}

func (f *fakeBF) count(prefix string) int {
	n := 0
	for _, r := range f.requests() {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeBF) sent(key string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.bodies[key]...)
}

func (f *fakeBF) setOffline(v bool) {
	f.mu.Lock()
	f.offline = v
	f.mu.Unlock()
}

// highlight puts a highlight on a book as BookFusion would have it; fields are merged over the usual ones.
func (f *fakeBF) highlight(book int, fields map[string]any) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	h := map[string]any{"id": f.next, "book_id": book, "note": "", "color": "#FFFF33", "added_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z", "chapter_index": 0}
	for k, v := range fields {
		h[k] = v
	}
	if f.hls[book] == nil {
		f.hls[book] = map[int]map[string]any{}
	}
	f.hls[book][f.next] = h
	return f.next
}

// edit changes a highlight the way someone using BookFusion would.
func (f *fakeBF) edit(book, id int, fields map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, v := range fields {
		f.hls[book][id][k] = v
	}
}

func (f *fakeBF) remove(book, id int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.hls[book], id)
}

func (f *fakeBF) all(book int) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []int
	for id := range f.hls[book] {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	var out []map[string]any
	for _, id := range ids {
		out = append(out, f.hls[book][id])
	}
	return out
}

func (f *fakeBF) setPos(book int, p map[string]any) {
	f.mu.Lock()
	f.pos[book] = p
	f.mu.Unlock()
}

func (f *fakeBF) position(book int) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pos[book]
}

func (f *fakeBF) tracked() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.track...)
}

func (f *fakeBF) reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func (f *fakeBF) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.offline {
		panic(http.ErrAbortHandler)
	}
	f.reqs = append(f.reqs, r.Method+" "+r.URL.Path)
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	f.bodies[r.Method+" "+r.URL.Path] = append(f.bodies[r.Method+" "+r.URL.Path], body)
	if !strings.Contains(r.Header.Get("Accept"), "api_version=10") && strings.HasPrefix(r.URL.Path, "/api/") {
		f.t.Errorf("%s %s: Accept is %q, not the API version the note says", r.Method, r.URL.Path, r.Header.Get("Accept"))
	}
	path := r.URL.Path
	switch {
	case path == "/api/user/auth/device" && r.Method == "POST":
		f.device(w, body)
		return
	case path == "/api/user/auth/token" && r.Method == "POST":
		f.token(w, body)
		return
	}
	if f.file(w, r) {
		return
	}
	if strings.HasPrefix(path, "/api/") && r.Header.Get("Authorization") != "Bearer "+bfToken {
		f.reply(w, 401, map[string]any{"error": "unauthorized"})
		return
	}
	f.api(w, r, path, body)
}

func (f *fakeBF) device(w http.ResponseWriter, body map[string]any) {
	id, _ := body["client_id"].(string)
	f.clientIDs = append(f.clientIDs, id)
	if id == "koreader" {
		f.t.Errorf("the plugin posed as koreader")
	}
	if f.mode == "noclient" {
		f.reply(w, 400, map[string]any{"error": "invalid_client"})
		return
	}
	f.reply(w, 200, map[string]any{"device_code": "dev-123", "user_code": "ABCD-EFGH", "verification_uri": "https://www.bookfusion.com/device", "interval": f.interval, "expires_in": 600})
}

func (f *fakeBF) token(w http.ResponseWriter, body map[string]any) {
	f.polls++
	if body["grant_type"] != "urn:ietf:params:oauth:grant-type:device_code" || body["device_code"] != "dev-123" || body["client_id"] != "glossa" {
		f.reply(w, 400, map[string]any{"error": "invalid_request"})
		return
	}
	switch {
	case f.mode == "refused":
		f.reply(w, 400, map[string]any{"error": "access_denied"})
	case f.mode == "expired":
		f.reply(w, 400, map[string]any{"error": "expired_token"})
	case f.pending > 0:
		f.pending--
		f.reply(w, 400, map[string]any{"error": "authorization_pending"})
	default:
		f.reply(w, 200, map[string]any{"access_token": bfToken, "token_type": "Bearer", "user": map[string]any{"email": f.who}})
	}
}

func (f *fakeBF) page(w http.ResponseWriter, body map[string]any, list []map[string]any) []map[string]any {
	page := 1
	if p, ok := body["page"].(float64); ok {
		page = int(p)
	}
	per := f.perPage
	if per == 0 {
		per = 1000
	}
	if pp, ok := body["per_page"].(float64); ok && f.perPage == 0 {
		per = int(pp)
	}
	w.Header().Set("current-page", strconv.Itoa(page))
	w.Header().Set("current-per-page", strconv.Itoa(per))
	w.Header().Set("total-count", strconv.Itoa(len(list)))
	lo, hi := (page-1)*per, page*per
	if lo > len(list) {
		lo = len(list)
	}
	if hi > len(list) {
		hi = len(list)
	}
	return list[lo:hi]
}

func (f *fakeBF) api(w http.ResponseWriter, r *http.Request, path string, body map[string]any) {
	switch {
	case path == "/api/user/books/search" && r.Method == "POST":
		q := strings.ToLower(fmt.Sprint(body["query"]))
		if body["query"] == nil {
			q = ""
		}
		var list []map[string]any
		for _, b := range f.books {
			if q != "" && !strings.Contains(strings.ToLower(b.Title+" "+strings.Join(b.Authors, " ")), q) {
				continue
			}
			list = append(list, map[string]any{"id": b.ID, "title": b.Title, "authors": b.Authors, "format": strings.Join(b.Formats, ","), "formats": b.Formats, "language": "en", "published_at": "1535-01-01"})
		}
		f.reply(w, 200, f.page(w, body, list))
	case strings.HasPrefix(path, "/api/user/books/") && strings.HasSuffix(path, "/download") && r.Method == "POST":
		id, _ := strconv.Atoi(strings.Split(path, "/")[4])
		host := "https://www.bookfusion.com"
		if f.otherHost != "" {
			host = "https://" + f.otherHost
		}
		f.reply(w, 200, map[string]any{"url": fmt.Sprintf("%s/files/%d.%v", host, id, body["content_type"])})
	case strings.HasPrefix(path, "/api/user/books/") && strings.HasSuffix(path, "/reading_position"):
		id, _ := strconv.Atoi(strings.Split(path, "/")[4])
		if r.Method == "GET" {
			if p := f.pos[id]; p != nil {
				f.reply(w, 200, p)
			} else {
				f.reply(w, 404, map[string]any{"error": "not_found"})
			}
			return
		}
		p := map[string]any{}
		for k, v := range body {
			p[k] = v
		}
		if p["updated_at"] == nil {
			p["updated_at"] = time.Now().UTC().Format(time.RFC3339)
		}
		f.pos[id] = p
		f.reply(w, 200, p)
	case path == "/api/user/highlights/search" && r.Method == "POST":
		book := int(body["book_id"].(float64))
		var ids []int
		for id := range f.hls[book] {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		var list []map[string]any
		for _, id := range ids {
			list = append(list, f.hls[book][id])
		}
		f.reply(w, 200, f.page(w, body, list))
	case path == "/api/user/highlights" && r.Method == "POST":
		if f.hlFail {
			f.reply(w, 500, map[string]any{"error": "boom"})
			return
		}
		f.next++
		h := map[string]any{"id": f.next, "updated_at": time.Now().UTC().Format(time.RFC3339)}
		for k, v := range body {
			h[k] = v
		}
		book := int(body["book_id"].(float64))
		if f.hls[book] == nil {
			f.hls[book] = map[int]map[string]any{}
		}
		f.hls[book][f.next] = h
		f.reply(w, 201, map[string]any{"id": f.next})
	case strings.HasPrefix(path, "/api/user/highlights/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(path, "/api/user/highlights/"))
		for book, m := range f.hls {
			h, ok := m[id]
			if !ok {
				continue
			}
			switch r.Method {
			case "PATCH":
				for k, v := range body {
					if k == "color" || k == "note" {
						h[k] = v
					} else {
						f.t.Errorf("PATCH sent %q, which the note does not list", k)
					}
				}
				h["updated_at"] = time.Now().UTC().Format(time.RFC3339)
				f.reply(w, 200, h)
			case "DELETE":
				delete(f.hls[book], id)
				w.WriteHeader(204)
			}
			return
		}
		f.reply(w, 404, map[string]any{"error": "not_found"})
	case path == "/api/user/reading/track" && r.Method == "POST":
		if f.trackStatus != 0 {
			f.reply(w, f.trackStatus, nil)
			return
		}
		recs, _ := body["records"].([]any)
		for _, x := range recs {
			f.track = append(f.track, x.(map[string]any))
		}
		f.reply(w, 200, map[string]any{})
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, path)
		f.reply(w, 404, nil)
	}
}

// The file download (no Authorization needed by the fake: BookFusion's address is for the file itself).
func (f *fakeBF) file(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/files/") {
		return false
	}
	name := strings.TrimPrefix(r.URL.Path, "/files/")
	idStr, ext, _ := strings.Cut(name, ".")
	id, _ := strconv.Atoi(idStr)
	for _, b := range f.books {
		if b.ID == id && b.Files[ext] != nil {
			w.Write(b.Files[ext])
			return true
		}
	}
	w.WriteHeader(404)
	return true
}
