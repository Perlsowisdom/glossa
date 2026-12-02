package plugin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAny serves the part of the Any app's own API (Any API 1.0) that Glossa uses, shaped from the description
// of it (docs/sources/any-api.md), on a free loopback port, and records every request. It fails the test at once
// when Glossa makes a request it must never make: a delete, a sign-in or shut-down, anything about access,
// invites or accounts, any write to a type, property, part or dataset definition, or any write the Any plugin
// is not meant to make.

const (
	spaceA     = "space-a"
	spaceB     = "space-b"
	pageTypeID = "bafy-page-type"
	sermonType = "bafy-sermon-type"
	taskType   = "bafy-task-type"
)

type fakeObj struct {
	ID, Space, Name, Markdown string
	Rev, Version              int
	Binned                    bool
	Type                      string
	Vals                      map[string]map[string]any // owner (a type) -> property id -> value
}

type fakeAny struct {
	t    *testing.T
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []string
	auth []string // the Authorization header of each request, in step with reqs

	objs   map[string]*fakeObj
	nextID int
	rev    int

	pageCap      int    // the most records a query returns, whatever limit is asked
	refuse       bool   // answers 401 to everything: Any refuses Glossa
	account      string // the account open in Any, as GET /v1/health says
	titleHeading bool   // the heading Any might put at the top of the text
	conflictNext bool   // the next markdown write is answered 409
	realTypes    bool   // the types list is like the real Any app's: no page entry at all

	rejectProps string // when set, every property write is rejected with this reason (on a 200)
	rejectName  bool   // a rename through the page's own values is rejected
	noRename    bool   // a rename answers 404, as if the route did not exist
	spaces      []map[string]any
}

// The properties of the two supertags the fake has, in the shapes the description gives: a kind, an xFormat
// that may hold options, and for a list the kind of its items.
func fakeProps() map[string][]map[string]any {
	return map[string][]map[string]any{
		sermonType: {
			{"id": "p-passages", "name": "Passages", "kind": "string", "scope": "synced"},
			{"id": "p-topics", "name": "Topics", "kind": "array", "items": map[string]any{"kind": "string"},
				"xFormat": map[string]any{"options": []any{map[string]any{"id": "o-faith", "name": "Faith"}, map[string]any{"id": "o-hope", "name": "Hope"}}}},
			{"id": "p-preached", "name": "Preached", "kind": "datetime"},
			{"id": "p-words", "name": "Words", "kind": "number"},
			{"id": "p-done", "name": "Done", "kind": "boolean"},
			{"id": "p-kind", "name": "Kind", "kind": "string", "xFormat": map[string]any{"options": []any{map[string]any{"id": "o-sermon", "name": "Sermon"}, map[string]any{"id": "o-lesson", "name": "Lesson"}}}},
			{"id": "p-related", "name": "Related", "kind": "string", "xFormat": map[string]any{"relation": map[string]any{"targetTypes": []any{"page"}}}},
		},
		taskType: {
			{"id": "t-title", "name": "Task title", "kind": "string"},
			{"id": "t-free", "name": "Labels", "kind": "array", "items": map[string]any{"kind": "string"}},
		},
	}
}

func newFakeAny(t *testing.T) *fakeAny {
	f := &fakeAny{t: t, objs: map[string]*fakeObj{}, pageCap: 100, account: "acct-1"}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAny) port() int {
	n, _ := strconv.Atoi(f.srv.URL[strings.LastIndex(f.srv.URL, ":")+1:])
	return n
}

func (f *fakeAny) addr() string { return "127.0.0.1:" + strconv.Itoa(f.port()) }

func (f *fakeAny) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reqs...)
}

func (f *fakeAny) forget() {
	f.mu.Lock()
	f.reqs = nil
	f.auth = nil
	f.mu.Unlock()
}

// count says how many requests so far match method and a pattern of the path.
func (f *fakeAny) count(method, pattern string) int {
	re := regexp.MustCompile(pattern)
	n := 0
	for _, r := range f.seen() {
		if m, p, _ := strings.Cut(r, " "); m == method && re.MatchString(p) {
			n++
		}
	}
	return n
}

func (f *fakeAny) tick(o *fakeObj) {
	f.rev++
	o.Rev = f.rev
	o.Version++
}

func (f *fakeAny) record(o *fakeObj) map[string]any {
	typ := o.Type
	if typ == "" {
		typ = pageTypeID
	}
	m := map[string]any{"id": o.ID,
		"modifiedAt": map[string]any{"$date": time.UnixMilli(1700000000000 + int64(o.Rev)).UTC().Format(time.RFC3339Nano)},
		"any":        map[string]any{"name": o.Name, "type": typ, "collections": []any{}}}
	if o.Binned {
		m["bin"] = map[string]any{"movedAt": map[string]any{"$date": "2026-11-28T00:00:00Z"}, "movedBy": "someone"}
	}
	for owner, vals := range o.Vals {
		cp := map[string]any{}
		for k, v := range vals {
			cp[k] = v
		}
		m[owner] = cp
	}
	return m
}

func (f *fakeAny) errorOut(w http.ResponseWriter, code int, ecode, msg string) {
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": ecode, "message": msg}})
}

var (
	objPath    = `^/v1/spaces/[^/]+/objects/[^/]+`
	allowWrite = []*regexp.Regexp{
		regexp.MustCompile(objPath + `/editor/editor_blocks/markdown$`),
		regexp.MustCompile(`^/v1/spaces/[^/]+/objects$`),
		regexp.MustCompile(`^/v1/spaces/[^/]+/objects/query$`),
		regexp.MustCompile(`^/v1/spaces/[^/]+/search$`),
		regexp.MustCompile(`^/v1/spaces/[^/]+/properties/[^/]+/type/[^/]+$`),
		regexp.MustCompile(`^/v1/spaces/[^/]+/properties/[^/]+/set/[^/]+$`),
	}
	neverTouch = regexp.MustCompile(`/auth|/shutdown|/acl/|/invite|/account|/delete-records|/guest-key|/members|/devices|/bundles|/local|/processes|/identities`)
	definition = regexp.MustCompile(`^/v1/spaces/[^/]+/(types|collections)(/|$)|/datasets|/parts|/indexes`)
)

// forbidden says why a request must never be made, or "".
func forbidden(method, path string) string {
	switch {
	case method == "DELETE":
		return "a delete"
	case neverTouch.MatchString(path):
		return "a sign-in, shut-down, access, invite or account address"
	}
	if method == "GET" {
		return ""
	}
	if definition.MatchString(path) {
		return "a write to a type, property, part or dataset definition"
	}
	for _, re := range allowWrite {
		if re.MatchString(path) {
			return ""
		}
	}
	return "a write the Any plugin is not meant to make"
}

func (f *fakeAny) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, r.Method+" "+r.URL.Path)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	w.Header().Set("Content-Type", "application/json")
	raw, _ := io.ReadAll(r.Body)
	var in map[string]any
	json.Unmarshal(raw, &in)
	p := r.URL.Path
	if why := forbidden(r.Method, p); why != "" {
		f.t.Errorf("forbidden request: %s %s (%s)", r.Method, p, why)
		f.errorOut(w, 405, "method.not_allowed", "no")
		return
	}
	if f.refuse {
		f.errorOut(w, 401, "auth.required", "unauthorized")
		return
	}
	parts := strings.Split(strings.Trim(p, "/"), "/") // v1 spaces {s} ...
	switch {
	case p == "/v1/health" && r.Method == "GET":
		json.NewEncoder(w).Encode(map[string]any{"status": "ok", "version": "1.0", "account": f.account})
	case p == "/v1/spaces" && r.Method == "GET":
		list := f.spaces
		if list == nil {
			list = []map[string]any{
				{"id": spaceA, "name": "Study", "type": "space", "spaceType": "personal", "status": "active"},
				{"id": spaceB, "name": "Church", "type": "space", "spaceType": "shared", "status": "active"}}
		}
		json.NewEncoder(w).Encode(map[string]any{"spaces": list})
	case len(parts) == 4 && parts[3] == "types" && r.Method == "GET":
		json.NewEncoder(w).Encode(map[string]any{"types": f.typeList()})
	case len(parts) == 6 && parts[3] == "types" && parts[5] == "properties" && r.Method == "GET":
		defs, ok := fakeProps()[parts[4]]
		if !ok {
			f.errorOut(w, 404, "type.not_found", "no such type")
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"properties": defs})
	case len(parts) == 5 && parts[3] == "objects" && parts[4] == "query" && r.Method == "POST":
		f.query(w, parts[2], in)
	case len(parts) == 4 && parts[3] == "search" && r.Method == "POST":
		f.search(w, parts[2], in)
	case len(parts) == 4 && parts[3] == "objects" && r.Method == "POST":
		f.create(w, parts[2], in)
	case len(parts) == 5 && parts[3] == "objects" && r.Method == "GET":
		o := f.find(parts[2], parts[4])
		if o == nil {
			f.errorOut(w, 404, "object.not_found", "no such object")
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"objectId": o.ID, "record": f.record(o)})
	case len(parts) == 8 && parts[3] == "objects" && parts[5] == "editor" && parts[6] == "editor_blocks" && parts[7] == "markdown":
		f.markdown(w, r, parts[2], parts[4], in)
	case len(parts) == 7 && parts[3] == "properties" && parts[5] == "type" && r.Method == "POST":
		o := f.find(parts[2], parts[4])
		if o == nil {
			f.errorOut(w, 404, "object.not_found", "no such object")
			return
		}
		o.Type = parts[6]
		f.tick(o)
		json.NewEncoder(w).Encode(map[string]any{"changeId": "c1", "rejections": []any{}})
	case len(parts) == 7 && parts[3] == "properties" && parts[5] == "set" && r.Method == "POST":
		f.setProps(w, parts[2], parts[4], parts[6], in)
	default:
		f.errorOut(w, 404, "route.not_found", "no route "+p)
	}
}

func (f *fakeAny) typeList() []any {
	if f.realTypes {
		// Like the real Any app: plain documents are typed "page", which is not listed.
		return []any{
			map[string]any{"id": "any", "name": "Any", "xKey": "any", "builtIn": true},
			map[string]any{"id": "spaceIndex", "name": "Space Index", "xKey": "spaceIndex", "builtIn": true},
			map[string]any{"id": "type", "name": "Type", "xKey": "type", "builtIn": true},
			map[string]any{"id": "collection", "name": "Collection", "xKey": "collection", "builtIn": true},
			map[string]any{"id": sermonType, "name": "Sermon notes", "xKey": "sermon_notes"},
			map[string]any{"id": taskType, "name": "Task", "xKey": "task"},
		}
	}
	return []any{
		map[string]any{"id": "bafy-note-type", "name": "Note", "xKey": "note", "builtIn": true},
		map[string]any{"id": pageTypeID, "name": "Page", "xKey": "page", "builtIn": true},
		map[string]any{"id": "any", "name": "Any", "xKey": "any", "builtIn": true},
		map[string]any{"id": sermonType, "name": "Sermon notes", "xKey": "sermon_notes"},
		map[string]any{"id": taskType, "name": "Task", "xKey": "task"},
	}
}

func (f *fakeAny) find(space, id string) *fakeObj {
	if o := f.objs[id]; o != nil && o.Space == space {
		return o
	}
	return nil
}

func (f *fakeAny) pageTypeWanted() string {
	if f.realTypes {
		return "page"
	}
	return pageTypeID
}

func (f *fakeAny) matches(o *fakeObj, filter any) bool {
	m, _ := filter.(map[string]any)
	want, _ := m["any.type"].(string)
	typ := o.Type
	if typ == "" {
		typ = f.pageTypeWanted()
	}
	return want == "" || want == typ
}

func (f *fakeAny) query(w http.ResponseWriter, space string, in map[string]any) {
	var list []*fakeObj
	for _, o := range f.objs {
		if o.Space == space && f.matches(o, in["filter"]) {
			list = append(list, o)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Rev > list[j].Rev })
	off, _ := in["offset"].(float64)
	lim, _ := in["limit"].(float64)
	if lim <= 0 || int(lim) > f.pageCap {
		lim = float64(f.pageCap)
	}
	end := min(int(off)+int(lim), len(list))
	start := min(int(off), end)
	recs := []any{}
	for _, o := range list[start:end] {
		recs = append(recs, f.record(o))
	}
	json.NewEncoder(w).Encode(map[string]any{"records": recs, "total": len(list), "hasNext": end < len(list)})
}

func (f *fakeAny) search(w http.ResponseWriter, space string, in map[string]any) {
	q, _ := in["query"].(string)
	if q == "" {
		f.errorOut(w, 400, "request.missing_field", "query is required")
		return
	}
	var list []*fakeObj
	for _, o := range f.objs {
		if o.Space == space && f.matches(o, in["filter"]) && strings.Contains(strings.ToLower(o.Name+" "+o.Markdown), strings.ToLower(q)) {
			list = append(list, o)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	hits := []any{}
	for _, o := range list {
		h := map[string]any{"objectId": o.ID, "dataset": "editor_blocks", "data": o.Markdown, "score": 1.0}
		hits = append(hits, h, h) // two chunks of one page: Glossa lists it once
	}
	json.NewEncoder(w).Encode(map[string]any{"hits": hits, "mode": "hybrid"})
}

func (f *fakeAny) create(w http.ResponseWriter, space string, in map[string]any) {
	typ, _ := in["type"].(string)
	if typ != f.pageTypeWanted() && typ != sermonType && typ != taskType {
		f.errorOut(w, 400, "request.invalid_field", "unknown type "+typ)
		return
	}
	props, _ := in["initialProperties"].(map[string]any)
	owner, _ := props["any"].(map[string]any)
	name, _ := owner["name"].(string)
	if _, top := in["name"]; top || name == "" {
		f.errorOut(w, 400, "request.invalid_field", "the name goes in initialProperties.any.name")
		return
	}
	f.nextID++
	o := &fakeObj{ID: "obj-" + strconv.Itoa(f.nextID), Space: space, Name: name, Vals: map[string]map[string]any{}}
	if typ != f.pageTypeWanted() {
		o.Type = typ
	}
	rejected := []any{}
	for ow, v := range props {
		if ow == "any" {
			continue
		}
		vals, _ := v.(map[string]any)
		for pid, val := range vals {
			if f.rejectProps != "" {
				rejected = append(rejected, map[string]any{"opIndex": 0, "reason": f.rejectProps})
				continue
			}
			if o.Vals[ow] == nil {
				o.Vals[ow] = map[string]any{}
			}
			o.Vals[ow][pid] = val
		}
	}
	f.tick(o)
	f.objs[o.ID] = o
	w.WriteHeader(201)
	json.NewEncoder(w).Encode(map[string]any{"objectId": o.ID, "rejections": rejected})
}

func (f *fakeAny) setProps(w http.ResponseWriter, space, id, owner string, in map[string]any) {
	o := f.find(space, id)
	if o == nil {
		f.errorOut(w, 404, "object.not_found", "no such object")
		return
	}
	patch, _ := in["patch"].(map[string]any)
	keys := make([]string, 0, len(patch))
	for k := range patch {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rej := []any{}
	if owner == "any" {
		if f.noRename {
			f.errorOut(w, 404, "route.not_found", "no such owner")
			return
		}
		for i, k := range keys {
			if k != "name" || f.rejectName {
				rej = append(rej, map[string]any{"opIndex": i, "reason": "the name cannot be changed here"})
				continue
			}
			o.Name, _ = patch[k].(string)
		}
		f.tick(o)
		json.NewEncoder(w).Encode(map[string]any{"changeId": "c2", "rejections": rej})
		return
	}
	known := map[string]bool{}
	for _, d := range fakeProps()[owner] {
		known[d["id"].(string)] = true
	}
	for i, k := range keys {
		switch {
		case f.rejectProps != "":
			rej = append(rej, map[string]any{"opIndex": i, "reason": f.rejectProps})
		case !known[k]:
			rej = append(rej, map[string]any{"opIndex": i, "reason": "no such property"})
		default:
			if o.Vals[owner] == nil {
				o.Vals[owner] = map[string]any{}
			}
			o.Vals[owner][k] = patch[k]
		}
	}
	f.tick(o)
	json.NewEncoder(w).Encode(map[string]any{"changeId": "c3", "rejections": rej})
}

func (f *fakeAny) markdown(w http.ResponseWriter, r *http.Request, space, id string, in map[string]any) {
	o := f.find(space, id)
	if o == nil {
		f.errorOut(w, 404, "object.not_found", "no such object")
		return
	}
	version := func() string { return fmt.Sprintf("v%d", o.Version) }
	switch r.Method {
	case "GET":
		md := o.Markdown
		if f.titleHeading {
			md = "# " + o.Name + "\n\n" + md
		}
		json.NewEncoder(w).Encode(map[string]any{"content": md, "version": version()})
	case "PUT":
		if v, ok := in["ifVersion"].(string); f.conflictNext || (ok && v != version()) {
			f.conflictNext = false
			w.WriteHeader(409)
			json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "markdown.conflict", "message": "changed"}})
			return
		}
		o.Markdown, _ = in["content"].(string)
		f.tick(o)
		json.NewEncoder(w).Encode(map[string]any{"version": version(), "unchanged": 0})
	default:
		f.errorOut(w, 405, "method.not_allowed", "no")
	}
}

// edit changes a page the way the person would in Any.
func (f *fakeAny) edit(id, name, markdown string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.objs[id]
	o.Name, o.Markdown = name, markdown
	f.tick(o)
}

// setVal sets a property value as the person would in Any.
func (f *fakeAny) setVal(id, owner, prop string, v any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.objs[id]
	if o.Vals[owner] == nil {
		o.Vals[owner] = map[string]any{}
	}
	o.Vals[owner][prop] = v
	f.tick(o)
}

func (f *fakeAny) bin(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objs[id].Binned = true
}

func (f *fakeAny) page(id string) fakeObj {
	f.mu.Lock()
	defer f.mu.Unlock()
	return *f.objs[id]
}

func (f *fakeAny) add(space, name, markdown string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	o := &fakeObj{ID: "obj-" + strconv.Itoa(f.nextID), Space: space, Name: name, Markdown: markdown, Vals: map[string]map[string]any{}}
	f.tick(o)
	f.objs[o.ID] = o
	return o.ID
}

// addTyped adds a page of a supertag (typ), as a page made with a supertag in Any.
func (f *fakeAny) addTyped(space, name, markdown, typ string) string {
	id := f.add(space, name, markdown)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objs[id].Type = typ
	return id
}

func (f *fakeAny) pages(space string) []fakeObj {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeObj
	for _, o := range f.objs {
		if o.Space == space {
			out = append(out, *o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// newOtherServer is a program that answers /v1/spaces but is not Any (no list of spaces). It returns its address.
func newOtherServer(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"hello":"I am something else"}`)
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://")
}

func TestTheFakeRefusesWhatMustNeverBeAsked(t *testing.T) {
	cases := map[string]string{
		"DELETE /v1/spaces/s/objects/o":                           "a delete",
		"POST /v1/auth":                                           "sign-in",
		"POST /v1/shutdown":                                       "shut-down",
		"POST /v1/spaces/s/acl/add":                               "access",
		"POST /v1/spaces/s/invites":                               "invite",
		"PUT /v1/account/icon":                                    "account",
		"POST /v1/spaces/s/types":                                 "definition",
		"PATCH /v1/spaces/s/types/t/properties/p":                 "definition",
		"POST /v1/spaces/s/types/t/properties":                    "definition",
		"POST /v1/spaces/s/collections/c/properties":              "definition",
		"POST /v1/spaces/s/types/t/parts":                         "definition",
		"POST /v1/spaces/s/types/t/datasets/d/fields":             "definition",
		"POST /v1/spaces/s/objects/o/chat/messages":               "not meant",
		"POST /v1/spaces/s/delete-records":                        "access",
		"POST /v1/spaces/s/upsert":                                "not meant",
		"PATCH /v1/spaces/s":                                      "not meant",
		"POST /v1/spaces/s/properties/o/collections/c":            "not meant",
		"POST /v1/spaces/s/objects/o/editor/editor_blocks/blocks": "not meant",
	}
	for k, want := range cases {
		m, p, _ := strings.Cut(k, " ")
		if why := forbidden(m, p); why == "" || !strings.Contains(why, want) {
			t.Errorf("%s: %q", k, why)
		}
	}
	for _, k := range []string{"GET /v1/spaces", "GET /v1/spaces/s/types", "GET /v1/spaces/s/types/t/properties", "POST /v1/spaces/s/objects", "POST /v1/spaces/s/objects/query",
		"POST /v1/spaces/s/search", "PUT /v1/spaces/s/objects/o/editor/editor_blocks/markdown", "POST /v1/spaces/s/properties/o/type/t", "POST /v1/spaces/s/properties/o/set/t"} {
		m, p, _ := strings.Cut(k, " ")
		if why := forbidden(m, p); why != "" {
			t.Errorf("%s was refused: %s", k, why)
		}
	}
}
