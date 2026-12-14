package plugin

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A fake Google Drive v3 API for the Google Drive plugin's tests: folders, files, duplicates, the bin, multipart and resumable uploads,
// storage and rate-limit errors. It runs on the TLS server of fakeWeb, so nothing leaves this computer. It keeps every request it saw.

type dfile struct {
	id, name, parent  string
	folder            bool
	data              []byte
	created, modified time.Time
	trashed           bool
}

type fakeDrive struct {
	mu       sync.Mutex
	files    map[string]*dfile
	n        int
	clock    time.Time
	pending  map[string]map[string]any // resumable sessions
	log      []string                  // "METHOD path" of every request
	multiCT  []string                  // Content-Type of every multipart upload
	scopeHdr []string                  // Authorization seen on Drive requests
	pageCap  int                       // 0: everything in one page
	quotaOut bool                      // uploads answer storageQuotaExceeded
	// fail answers a request itself (a status and a body) when it returns a status; it sees the request's "METHOD path".
	fail func(req string) (int, string, map[string]string)
	// after runs once a request that changed something has been answered, for a test that wants to stop "halfway".
	after func(req string)
}

func newFakeDrive() *fakeDrive {
	return &fakeDrive{files: map[string]*dfile{}, pending: map[string]map[string]any{}, clock: time.Date(2020, 1, 1, 9, 0, 0, 0, time.UTC)}
}

func (d *fakeDrive) tick() time.Time {
	d.clock = d.clock.Add(time.Second)
	return d.clock
}

func (d *fakeDrive) add(name, parent string, folder bool, data string) *dfile {
	d.n++
	t := d.tick()
	f := &dfile{id: fmt.Sprintf("id%d", d.n), name: name, parent: parent, folder: folder, data: []byte(data), created: t, modified: t}
	d.files[f.id] = f
	return f
}

func (d *fakeDrive) effectivelyTrashed(f *dfile) bool {
	for ; f != nil; f = d.files[f.parent] {
		if f.trashed {
			return true
		}
	}
	return false
}

// live is the files named name in a folder, not in the bin.
func (d *fakeDrive) live(parent, name string) []*dfile {
	var out []*dfile
	for _, f := range d.files {
		if f.parent == parent && f.name == name && !d.effectivelyTrashed(f) {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

func (d *fakeDrive) lock() func() { d.mu.Lock(); return d.mu.Unlock }

// path finds a folder or file by its names below My Drive ("Glossa Sync/dev/one.chg"); the first live match.
func (d *fakeDrive) path(p string) *dfile {
	parent := "root"
	var cur *dfile
	for _, seg := range strings.Split(p, "/") {
		m := d.live(parent, seg)
		if len(m) == 0 {
			return nil
		}
		cur = m[0]
		parent = cur.id
	}
	return cur
}

func (d *fakeDrive) binned() (out []string) {
	for _, f := range d.files {
		if f.trashed {
			out = append(out, f.name)
		}
	}
	sort.Strings(out)
	return
}

func rfc(t time.Time) string { return t.Format("2006-01-02T15:04:05.000Z") }

func (d *fakeDrive) meta(f *dfile, fields string) map[string]any {
	m := map[string]any{"id": f.id}
	set := func(k string, v any) {
		if strings.Contains(fields, k) {
			m[k] = v
		}
	}
	set("name", f.name)
	set("createdTime", rfc(f.created))
	set("modifiedTime", rfc(f.modified))
	if f.folder {
		set("mimeType", "application/vnd.google-apps.folder")
	} else {
		set("mimeType", "application/octet-stream")
		set("size", strconv.Itoa(len(f.data)))
	}
	return m
}

func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func driveErr(w http.ResponseWriter, status int, reason, msg string) {
	jsonOut(w, status, map[string]any{"error": map[string]any{"code": status, "message": msg, "errors": []map[string]string{{"reason": reason}}}})
}

var (
	qName   = regexp.MustCompile(`name='((?:[^'\\]|\\.)*)'`)
	qParent = regexp.MustCompile(`'([^']+)' in parents`)
)

func unq(s string) string { return strings.NewReplacer(`\'`, `'`, `\\`, `\`).Replace(s) }

func (d *fakeDrive) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		defer d.mu.Unlock()
		req := r.Method + " " + r.URL.Path
		d.log = append(d.log, req)
		d.scopeHdr = append(d.scopeHdr, r.Header.Get("Authorization"))
		if d.fail != nil {
			if status, body, hdr := d.fail(req); status != 0 {
				for k, v := range hdr {
					w.Header().Set(k, v)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = io.WriteString(w, body)
				return
			}
		}
		changed := r.Method != "GET"
		defer func() {
			if changed && d.after != nil {
				d.after(req)
			}
		}()
		switch {
		case r.URL.Path == "/drive/v3/files" && r.Method == "GET":
			d.list(w, r)
		case r.URL.Path == "/drive/v3/files" && r.Method == "POST":
			var b struct {
				Name     string   `json:"name"`
				MimeType string   `json:"mimeType"`
				Parents  []string `json:"parents"`
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			f := d.add(b.Name, b.Parents[0], b.MimeType == "application/vnd.google-apps.folder", "")
			jsonOut(w, 200, d.meta(f, r.URL.Query().Get("fields")))
		case strings.HasPrefix(r.URL.Path, "/drive/v3/files/"):
			d.one(w, r, strings.TrimPrefix(r.URL.Path, "/drive/v3/files/"))
		case r.URL.Path == "/upload/drive/v3/files":
			d.upload(w, r)
		default:
			w.WriteHeader(404)
		}
	})
}

func (d *fakeDrive) list(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	q := qs.Get("q")
	var out []*dfile
	for _, f := range d.files {
		if d.effectivelyTrashed(f) {
			continue
		}
		if m := qParent.FindStringSubmatch(q); m != nil && f.parent != m[1] {
			continue
		}
		if m := qName.FindStringSubmatch(q); m != nil && f.name != unq(m[1]) {
			continue
		}
		if strings.Contains(q, "mimeType='application/vnd.google-apps.folder'") && !f.folder {
			continue
		}
		if strings.Contains(q, "mimeType!='application/vnd.google-apps.folder'") && f.folder {
			continue
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	start := 0
	if t := qs.Get("pageToken"); t != "" {
		start, _ = strconv.Atoi(t)
	}
	end := len(out)
	next := ""
	if d.pageCap > 0 && start+d.pageCap < end {
		end, next = start+d.pageCap, strconv.Itoa(start+d.pageCap)
	}
	var files []map[string]any
	for _, f := range out[start:end] {
		files = append(files, d.meta(f, qs.Get("fields")))
	}
	res := map[string]any{"files": files}
	if next != "" {
		res["nextPageToken"] = next
	}
	jsonOut(w, 200, res)
}

func (d *fakeDrive) one(w http.ResponseWriter, r *http.Request, id string) {
	f := d.files[id]
	if f == nil {
		driveErr(w, 404, "notFound", "File not found: "+id)
		return
	}
	switch r.Method {
	case "GET":
		if r.URL.Query().Get("alt") != "media" {
			jsonOut(w, 200, d.meta(f, r.URL.Query().Get("fields")))
			return
		}
		_, _ = w.Write(f.data)
	case "PATCH":
		var b struct {
			Name         *string `json:"name"`
			Trashed      *bool   `json:"trashed"`
			ModifiedTime *string `json:"modifiedTime"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		qs := r.URL.Query()
		if b.Name != nil {
			f.name = *b.Name
		}
		if b.Trashed != nil {
			f.trashed = *b.Trashed
		}
		if p := qs.Get("addParents"); p != "" && qs.Get("removeParents") == f.parent {
			f.parent = p
		}
		if b.ModifiedTime != nil {
			if t, err := time.Parse(time.RFC3339, *b.ModifiedTime); err == nil {
				f.modified = t
			}
		} else {
			f.modified = d.tick()
		}
		jsonOut(w, 200, d.meta(f, qs.Get("fields")))
	default: // DELETE would be a permanent delete: the plugin never sends it, and the test checks the log
		w.WriteHeader(405)
	}
}

func (d *fakeDrive) upload(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	switch {
	case r.Method == "POST" && qs.Get("uploadType") == "multipart":
		ct := r.Header.Get("Content-Type")
		d.multiCT = append(d.multiCT, ct)
		mt, params, err := mime.ParseMediaType(ct)
		if err != nil || mt != "multipart/related" {
			driveErr(w, 400, "badContent", "not multipart/related")
			return
		}
		mr := multipart.NewReader(r.Body, params["boundary"])
		first, err1 := mr.NextPart()
		if err1 != nil {
			driveErr(w, 400, "badContent", "two parts needed")
			return
		}
		var meta map[string]any
		_ = json.NewDecoder(first).Decode(&meta)
		second, err2 := mr.NextPart()
		if err2 != nil {
			driveErr(w, 400, "badContent", "two parts needed")
			return
		}
		data, _ := io.ReadAll(second)
		d.finish(w, meta, data, qs.Get("fields"))
	case r.Method == "POST" && qs.Get("uploadType") == "resumable":
		var meta map[string]any
		_ = json.NewDecoder(r.Body).Decode(&meta)
		id := fmt.Sprintf("session%d", len(d.pending)+1)
		d.pending[id] = meta
		w.Header().Set("Location", "https://www.googleapis.com/upload/drive/v3/files?uploadType=resumable&upload_id="+url.QueryEscape(id))
		w.WriteHeader(200)
	case r.Method == "PUT":
		meta := d.pending[qs.Get("upload_id")]
		if meta == nil {
			driveErr(w, 404, "notFound", "no such upload")
			return
		}
		data, _ := io.ReadAll(r.Body)
		d.finish(w, meta, data, "id")
	default:
		w.WriteHeader(405)
	}
}

func (d *fakeDrive) finish(w http.ResponseWriter, meta map[string]any, data []byte, fields string) {
	if d.quotaOut {
		driveErr(w, 403, "storageQuotaExceeded", "The user's Drive storage quota has been exceeded.")
		return
	}
	parents, _ := meta["parents"].([]any)
	parent := "root"
	if len(parents) > 0 {
		parent = parents[0].(string)
	}
	f := d.add(fmt.Sprint(meta["name"]), parent, false, string(data))
	jsonOut(w, 200, d.meta(f, fields))
}
