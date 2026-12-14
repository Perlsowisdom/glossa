package plugin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"testing"
)

type upSeen struct {
	mu      sync.Mutex
	method  string
	ctype   string
	length  int64
	sum     string
	n       int64
	body    []byte
	keepAll bool
}

// uploadWeb serves GET /file/<n> (n bytes, a counter pattern) and records what a PUT or POST sends.
func uploadWeb(t *testing.T, g *rig, keep bool) *upSeen {
	t.Helper()
	up := &upSeen{keepAll: keep}
	cfg, _ := fakeWeb(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			w.Write(pattern(sizeOf(r.URL.Path)))
			return
		}
		h := sha256.New()
		var buf bytes.Buffer
		var dst io.Writer = h
		if up.keepAll {
			dst = io.MultiWriter(h, &buf)
		}
		n, _ := io.Copy(dst, r.Body)
		up.mu.Lock()
		up.method, up.ctype, up.length, up.n, up.sum, up.body = r.Method, r.Header.Get("Content-Type"), r.ContentLength, n, hex.EncodeToString(h.Sum(nil)), buf.Bytes()
		up.mu.Unlock()
		w.WriteHeader(200)
	}))
	g.svc.Net = cfg
	return up
}

func sizeOf(p string) int {
	n := 0
	for _, c := range p[strings.LastIndex(p, "/")+1:] {
		n = n*10 + int(c-'0')
	}
	return n
}

func pattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i>>8)
	}
	return b
}

const upCode = `glossa.register({
  async grab(a) { globalThis.f = (await glossa.net.download("https://example.com/file/" + a.n)).bytes; return globalThis.f.size; },
  async put(a) { const f = (await glossa.net.download("https://example.com/file/" + a.n)).bytes; const r = await glossa.net.fetch("https://example.com/up", { method: "PUT", headers: { "Content-Type": "application/epub+zip" }, bodyBytes: f }); return r.status; },
  async putStale(a) { const r = await glossa.net.fetch("https://example.com/up", { method: "PUT", bodyBytes: globalThis.f }); return r.status; },
  async both(a) { const f = (await glossa.net.download("https://example.com/file/" + a.n)).bytes; return await glossa.net.fetch("https://example.com/up", { method: "PUT", body: "x", bodyBytes: f }); },
  async multi(a) { const f = (await glossa.net.download("https://example.com/file/" + a.n)).bytes; const r = await glossa.net.fetch("https://example.com/up", { method: "POST", headers: { "Content-Type": "ignored" },
      multipart: { parts: [ { headers: { "Content-Type": "application/json; charset=UTF-8" }, text: '{"name":"a.epub"}' }, { headers: { "Content-Type": "application/epub+zip" }, bytes: f } ] } }); return r.status; },
  async form(a) { const f = (await glossa.net.download("https://example.com/file/" + a.n)).bytes; const r = await glossa.net.fetch("https://example.com/up", { method: "POST", multipart: { type: "form-data", boundary: "XyZ-1", parts: [ { headers: { "Content-Disposition": 'form-data; name="file"; filename="a.bin"' }, bytes: f } ] } }); return r.status; },
  async both2(a) { const f = (await glossa.net.download("https://example.com/file/" + a.n)).bytes; return await glossa.net.fetch("https://example.com/up", { method: "POST", bodyBytes: f, multipart: { parts: [ { text: "x" } ] } }); },
  async fake(a) { return await glossa.net.fetch("https://example.com/up", { method: "PUT", bodyBytes: { handle: "b99", size: 3 } }); },
  async elsewhere(a) { const f = (await glossa.net.download("https://example.com/file/" + a.n)).bytes; return await glossa.net.fetch("https://other.example.org/up", { method: "PUT", bodyBytes: f }); },
  async get(a) { const f = (await glossa.net.download("https://example.com/file/" + a.n)).bytes; return await glossa.net.fetch("https://example.com/up", { method: "GET", bodyBytes: f }); },
});`

func upRig(t *testing.T, keep bool) (*Runtime, *rig, *upSeen) {
	g := newRig(t)
	up := uploadWeb(t, g, keep)
	return g.run(t, withPerms("net:example.com"), upCode), g, up
}

func TestUploadHandleBodyArrivesByteForByte(t *testing.T) {
	r, _, up := upRig(t, true)
	if out, err := call(t, r, "put", map[string]any{"n": 100000}); err != nil || out != "200" {
		t.Fatal(out, err)
	}
	if !bytes.Equal(up.body, pattern(100000)) || up.method != "PUT" || up.ctype != "application/epub+zip" || up.length != 100000 {
		t.Fatalf("got %d bytes, %s, %q, length %d", len(up.body), up.method, up.ctype, up.length)
	}
}

func TestUploadMultipartParses(t *testing.T) {
	r, _, up := upRig(t, true)
	if out, err := call(t, r, "multi", map[string]any{"n": 5000}); err != nil || out != "200" {
		t.Fatal(out, err)
	}
	mt, params, err := mime.ParseMediaType(up.ctype)
	if err != nil || mt != "multipart/related" || params["boundary"] == "" {
		t.Fatal(up.ctype, err)
	}
	if up.length != int64(len(up.body)) {
		t.Fatal("length", up.length, len(up.body))
	}
	mr := multipart.NewReader(bytes.NewReader(up.body), params["boundary"])
	p1, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := io.ReadAll(p1)
	if p1.Header.Get("Content-Type") != "application/json; charset=UTF-8" || string(b1) != `{"name":"a.epub"}` {
		t.Fatal(p1.Header, string(b1))
	}
	p2, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := io.ReadAll(p2)
	if p2.Header.Get("Content-Type") != "application/epub+zip" || !bytes.Equal(b2, pattern(5000)) {
		t.Fatal(p2.Header, len(b2))
	}
	if _, err := mr.NextPart(); err != io.EOF {
		t.Fatal("a third part", err)
	}
}

func TestUploadFormDataAndBoundary(t *testing.T) {
	r, _, up := upRig(t, true)
	if out, err := call(t, r, "form", map[string]any{"n": 300}); err != nil || out != "200" {
		t.Fatal(out, err)
	}
	mt, params, _ := mime.ParseMediaType(up.ctype)
	if mt != "multipart/form-data" || params["boundary"] != "XyZ-1" {
		t.Fatal(up.ctype)
	}
	p, err := multipart.NewReader(bytes.NewReader(up.body), "XyZ-1").NextPart()
	if err != nil || p.FileName() != "a.bin" || p.FormName() != "file" {
		t.Fatal(err)
	}
}

func TestUploadTwoBodyKindsIsAnError(t *testing.T) {
	r, _, up := upRig(t, false)
	for _, name := range []string{"both", "both2", "get"} {
		if _, err := call(t, r, name, map[string]any{"n": 10}); err == nil {
			t.Fatal(name, "was allowed")
		}
	}
	if up.method != "" {
		t.Fatal("something was sent")
	}
}

func TestUploadUndeclaredHostAndBadHandles(t *testing.T) {
	r, g, up := upRig(t, false)
	if _, err := call(t, r, "elsewhere", map[string]any{"n": 10}); err == nil || !strings.Contains(err.Error(), "didn't ask") {
		t.Fatal(err)
	}
	if _, err := call(t, r, "fake", nil); err == nil || !strings.Contains(err.Error(), "not data Glossa gave") {
		t.Fatal(err)
	}
	if out, err := call(t, r, "grab", map[string]any{"n": 10}); err != nil || out != "10" {
		t.Fatal(out, err)
	}
	// the call that made the handle is over: the next call may not use it
	if _, err := call(t, r, "putStale", nil); err == nil || !strings.Contains(err.Error(), "not data Glossa gave") {
		t.Fatal(err)
	}
	_ = g
	if up.method != "" {
		t.Fatal("something was sent")
	}
}

func TestUploadSizeCap(t *testing.T) {
	var in FetchInit
	in.parts = []mpPart{{data: make([]byte, 1)}}
	in.BodyBytes = &Bytes{}
	in.bodyRaw = make([]byte, 1)
	if err := checkUpload("PUT", in); err != nil {
		t.Fatal(err)
	}
	// resolveUpload refuses a body over the cap, text parts included
	g := newRig(t)
	r := g.run(t, withPerms("net:example.com"), `glossa.register({})`)
	big := strings.Repeat("a", 1<<20)
	mp := &MultipartBody{}
	for i := 0; i < 16; i++ {
		s := big
		mp.Parts = append(mp.Parts, MultipartPart{Text: &s})
	}
	if err := r.resolveUpload(&FetchInit{Method: "POST", Multipart: mp}); err != nil {
		t.Fatal("16 MB is within the cap", err)
	}
	// 7 handles of 16 MB plus text parts go over 96 MB
	var parts []MultipartPart
	for i := 0; i < 7; i++ {
		b, err := r.Hold(make([]byte, 16<<20))
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, MultipartPart{Bytes: &b})
	}
	if err := r.resolveUpload(&FetchInit{Method: "POST", Multipart: &MultipartBody{Parts: parts}}); err == nil || !strings.Contains(err.Error(), "too big") {
		t.Fatal(err)
	}
}

func TestUploadLargeHandleIsNotCopied(t *testing.T) {
	g := newRig(t)
	up := uploadWeb(t, g, false)
	c := newNetClient(Perms{Hosts: map[string]bool{"example.com": true}}, "0.7.0", g.svc.Net)
	defer c.idleClose()
	const n = 20 << 20
	data := pattern(n)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	rep, err := c.fetch(context.Background(), "https://example.com/up", FetchInit{Method: "PUT", BodyBytes: &Bytes{}, bodyRaw: data})
	runtime.ReadMemStats(&after)
	if err != nil || rep.Status != 200 {
		t.Fatal(rep.Status, err)
	}
	sum := sha256.Sum256(data)
	if up.n != n || up.sum != hex.EncodeToString(sum[:]) {
		t.Fatal("the 20 MB body did not arrive intact", up.n)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 8<<20 {
		t.Fatalf("sending a 20 MB handle allocated %d MB", grew>>20)
	}
}
func TestUploadBodyIsReadInPieces(t *testing.T) {
	data := pattern(20 << 20)
	newBody, size, _, err := uploadBody(FetchInit{bodyRaw: data})
	if err != nil || size != int64(len(data)) {
		t.Fatal(err)
	}
	cr := &maxRead{r: newBody()}
	if _, err := io.Copy(io.Discard, cr); err != nil || cr.max > 64<<10 {
		t.Fatal(err, cr.max)
	}
	// and a multipart body never joins its parts into one slice
	nb, size, ct, err := uploadBody(FetchInit{Multipart: &MultipartBody{}, parts: []mpPart{{data: []byte("{}")}, {data: data}}})
	if err != nil || !strings.HasPrefix(ct, "multipart/related") {
		t.Fatal(err, ct)
	}
	got, _ := io.ReadAll(nb())
	if int64(len(got)) != size {
		t.Fatal("length", len(got), size)
	}
	if _, err := json.Marshal(ct); err != nil {
		t.Fatal(err)
	}
}

type maxRead struct {
	r   io.Reader
	max int
}

func (m *maxRead) Read(p []byte) (int, error) {
	n, err := m.r.Read(p)
	if n > m.max {
		m.max = n
	}
	return n, err
}
