package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dop251/goja"

	"github.com/Perlsowisdom/glossa/internal/cloudfolder"
	"github.com/Perlsowisdom/glossa/internal/connect/syncutil"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/safefolder"
)

// Every capability of the glossa object is installed here, and every one starts by checking the plugin's
// declared permissions in Go. A call the plugin did not declare throws "This plugin didn't ask for ...".

var permWords = map[string]string{
	PermItemsRead:      "permission to read your items",
	PermItemsWrite:     "permission to change your items",
	PermLinks:          "permission to keep links",
	PermFolder:         "permission to use a folder",
	PermFolderRead:     "permission to read a folder",
	PermBooksAdd:       "permission to add books",
	PermBooksFile:      "permission to read your books' files",
	PermTextRead:       "permission to read Bible and book text",
	PermFolderSync:     "permission to keep sync files in a folder",
	PermSecret:         "permission to keep a key",
	PermSettings:       "permission to keep settings",
	PermSync:           "permission to take part in sync",
	PermCite:           "permission to offer sources to cite",
	PermReading:        "permission to see and set where you are in your books, and how long you read",
	PermHighlightsEdit: "permission to change your highlights",
	PermAuthOAuth:      "permission to sign in to an online account",
}

// need throws unless one of the permissions was declared.
func (r *Runtime) need(perms ...string) {
	for _, p := range perms {
		if r.perms.Has(p) {
			return
		}
	}
	panic(r.vm.NewGoError(fmt.Errorf("This plugin didn't ask for %s.", permWords[perms[0]])))
}

func (r *Runtime) throw(format string, a ...any) {
	panic(r.vm.NewGoError(errors.New(capital(fmt.Sprintf(format, a...)))))
}

func capital(s string) string {
	if s == "" {
		return s
	}
	c, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(c)) + s[n:]
}

// argString reads a string argument.
func (r *Runtime) argString(call goja.FunctionCall, i int, what string) string {
	v := call.Argument(i)
	if goja.IsUndefined(v) || goja.IsNull(v) {
		r.throw("%s is missing", what)
	}
	return v.String()
}

// argMap reads an object argument as plain Go values (an absent one is empty).
func (r *Runtime) argMap(call goja.FunctionCall, i int) map[string]any {
	v := call.Argument(i)
	if goja.IsUndefined(v) || goja.IsNull(v) {
		return map[string]any{}
	}
	raw, err := r.toJSON(v)
	if err != nil {
		r.throw("that value cannot be used")
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		r.throw("that should be an object")
	}
	return m
}

func (r *Runtime) argAny(call goja.FunctionCall, i int) any {
	v := call.Argument(i)
	if goja.IsUndefined(v) {
		return nil
	}
	raw, err := r.toJSON(v)
	if err != nil {
		r.throw("that value cannot be used")
	}
	var out any
	_ = json.Unmarshal(raw, &out)
	return out
}

func (r *Runtime) installServices(g *goja.Object) {
	vm := r.vm
	set := func(parent *goja.Object, name string, fn func(call goja.FunctionCall) goja.Value) {
		_ = parent.Set(name, fn)
	}

	items := vm.NewObject()
	set(items, "list", func(call goja.FunctionCall) goja.Value {
		r.need(PermItemsRead, PermItemsWrite)
		kind, opts := r.argString(call, 0, "The kind"), r.argMap(call, 1)
		return r.async(func(ctx context.Context) (any, error) { return r.itemsList(ctx, kind, opts) })
	})
	set(items, "books", func(call goja.FunctionCall) goja.Value {
		r.need(PermItemsRead, PermItemsWrite)
		opts := r.argMap(call, 0)
		return r.async(func(ctx context.Context) (any, error) { return r.booksList(ctx, opts) })
	})
	set(items, "get", func(call goja.FunctionCall) goja.Value {
		r.need(PermItemsRead, PermItemsWrite)
		kind, id := r.argString(call, 0, "The kind"), r.argString(call, 1, "The id")
		return r.async(func(ctx context.Context) (any, error) { return r.itemsGet(ctx, kind, id) })
	})
	set(items, "create", func(call goja.FunctionCall) goja.Value {
		r.need(PermItemsWrite)
		kind, fields := r.argString(call, 0, "The kind"), r.argMap(call, 1)
		return r.async(func(ctx context.Context) (any, error) { return r.itemsCreate(ctx, kind, fields) })
	})
	set(items, "update", func(call goja.FunctionCall) goja.Value {
		r.need(PermItemsWrite)
		kind, id, fields := r.argString(call, 0, "The kind"), r.argString(call, 1, "The id"), r.argMap(call, 2)
		return r.async(func(ctx context.Context) (any, error) { return r.itemsUpdate(ctx, kind, id, fields) })
	})
	set(items, "annotations", func(call goja.FunctionCall) goja.Value {
		r.need(PermItemsRead, PermItemsWrite)
		opts := r.argMap(call, 0)
		return r.async(func(ctx context.Context) (any, error) { return r.itemsAnnotations(ctx, opts) })
	})
	set(items, "placeAnnotations", func(call goja.FunctionCall) goja.Value {
		r.need(PermItemsWrite)
		data, opts := r.argAny(call, 0), r.argMap(call, 1)
		return r.async(func(ctx context.Context) (any, error) { return r.itemsPlaceAnnotations(ctx, data, opts) })
	})
	set(items, "changeHighlight", func(call goja.FunctionCall) goja.Value {
		r.need(PermHighlightsEdit)
		id, fields := r.argString(call, 0, "The highlight id"), r.argMap(call, 1)
		return r.async(func(ctx context.Context) (any, error) { return r.itemsChangeHighlight(ctx, id, fields) })
	})
	set(items, "binHighlight", func(call goja.FunctionCall) goja.Value {
		r.need(PermHighlightsEdit)
		id := r.argString(call, 0, "The highlight id")
		return r.async(func(ctx context.Context) (any, error) { return r.itemsBinHighlight(ctx, id) })
	})
	set(items, "passages", func(call goja.FunctionCall) goja.Value {
		r.need(PermItemsRead, PermItemsWrite)
		list := r.argAny(call, 0)
		return r.async(func(ctx context.Context) (any, error) { return itemsPassages(list) })
	})
	_ = g.Set("items", items)

	links := vm.NewObject()
	set(links, "get", func(call goja.FunctionCall) goja.Value {
		r.need(PermLinks)
		kind, id := r.linkKind(r.argString(call, 0, "The kind")), r.argString(call, 1, "The item id")
		return r.async(func(ctx context.Context) (any, error) {
			l, err := r.linkStore().Get(ctx, r.m.Links, r.m.ID, kind, id)
			if l == nil || err != nil {
				return nil, err
			}
			return l, nil
		})
	})
	set(links, "list", func(call goja.FunctionCall) goja.Value {
		r.need(PermLinks)
		kind := ""
		if v := call.Argument(0); !goja.IsUndefined(v) && !goja.IsNull(v) {
			kind = r.linkKind(v.String())
		}
		prefix := str(r.argMap(call, 1)["prefix"])
		return r.async(func(ctx context.Context) (any, error) {
			if prefix != "" {
				return r.linkStore().ListPrefix(ctx, r.m.Links, r.m.ID, kind, prefix)
			}
			return r.linkStore().List(ctx, r.m.Links, r.m.ID, kind)
		})
	})
	set(links, "batch", func(call goja.FunctionCall) goja.Value {
		r.need(PermLinks)
		in := r.argMap(call, 0)
		var setL []Link
		var rem []LinkKey
		sets, _ := in["set"].([]any)
		removes, _ := in["remove"].([]any)
		if len(sets)+len(removes) > maxLinkBatch {
			r.throw("a batch of links is up to %d changes", maxLinkBatch)
		}
		for _, e := range sets {
			m := obj(e)
			l := Link{Kind: r.linkKind(str(m["kind"])), ItemID: str(m["itemId"]), OutsideID: str(m["outsideId"]), Fingerprint: str(m["fingerprint"])}
			if l.ItemID == "" || l.OutsideID == "" || len(l.OutsideID) > 500 || len(l.Fingerprint) > 500 {
				r.throw("a link needs an item id and an outsideId of up to 500 characters")
			}
			if m["extra"] != nil {
				raw, _ := json.Marshal(m["extra"])
				if len(raw) > 16<<10 {
					r.throw("a link's extra data is too big")
				}
				l.Extra = raw
			}
			setL = append(setL, l)
		}
		for _, e := range removes {
			m := obj(e)
			rem = append(rem, LinkKey{Kind: r.linkKind(str(m["kind"])), ItemID: str(m["itemId"])})
		}
		return r.async(func(ctx context.Context) (any, error) {
			return nil, r.linkStore().Batch(ctx, r.m.Links, r.m.ID, setL, rem)
		})
	})
	set(links, "set", func(call goja.FunctionCall) goja.Value {
		r.need(PermLinks)
		kind, id, in := r.linkKind(r.argString(call, 0, "The kind")), r.argString(call, 1, "The item id"), r.argMap(call, 2)
		l := Link{Kind: kind, ItemID: id, OutsideID: str(in["outsideId"]), Fingerprint: str(in["fingerprint"])}
		if l.OutsideID == "" || len(l.OutsideID) > 500 || len(l.Fingerprint) > 500 {
			r.throw("a link needs an outsideId of up to 500 characters")
		}
		if in["extra"] != nil {
			raw, _ := json.Marshal(in["extra"])
			if len(raw) > 16<<10 {
				r.throw("a link's extra data is too big")
			}
			l.Extra = raw
		}
		return r.async(func(ctx context.Context) (any, error) { return nil, r.linkStore().Set(ctx, r.m.Links, r.m.ID, l) })
	})
	set(links, "remove", func(call goja.FunctionCall) goja.Value {
		r.need(PermLinks)
		kind, id := r.linkKind(r.argString(call, 0, "The kind")), r.argString(call, 1, "The item id")
		return r.async(func(ctx context.Context) (any, error) {
			return nil, r.linkStore().Remove(ctx, r.m.Links, r.m.ID, kind, id)
		})
	})
	_ = g.Set("links", links)

	reading := vm.NewObject()
	set(reading, "position", func(call goja.FunctionCall) goja.Value {
		r.need(PermReading)
		id := r.argString(call, 0, "The book id")
		return r.async(func(ctx context.Context) (any, error) { return r.readingPosition(ctx, id) })
	})
	set(reading, "setPosition", func(call goja.FunctionCall) goja.Value {
		r.need(PermReading)
		id, place, asked := r.argString(call, 0, "The book id"), r.argMap(call, 1), time.Now().UnixMilli()
		return r.async(func(ctx context.Context) (any, error) { return r.readingSetPosition(ctx, id, place, asked) })
	})
	set(reading, "sessions", func(call goja.FunctionCall) goja.Value {
		r.need(PermReading)
		opts := r.argMap(call, 0)
		return r.async(func(ctx context.Context) (any, error) { return r.readingSessions(ctx, opts) })
	})
	_ = g.Set("reading", reading)

	netObj := vm.NewObject()
	set(netObj, "fetch", func(call goja.FunctionCall) goja.Value {
		if len(r.perms.Hosts) == 0 && len(r.perms.Ports) == 0 && !r.perms.Has(PermLoopbackAsk) {
			r.throw("This plugin didn't ask to talk to anything outside Glossa.")
		}
		u := r.argString(call, 0, "The address")
		var in FetchInit
		if raw := r.argMap(call, 1); len(raw) > 0 {
			b, _ := json.Marshal(raw)
			if err := json.Unmarshal(b, &in); err != nil {
				r.throw("the request is not valid: method and body are text, headers are text pairs, and bodyBytes and multipart are made as the guide says")
			}
		}
		if err := r.resolveUpload(&in); err != nil {
			r.throw("%s", err.Error())
		}
		if r.netc == nil {
			r.netc = newNetClient(r.perms, r.svc.Version, r.svc.Net)
		}
		c := r.netc
		if in.Auth {
			send := r.signedFetch(u)
			return r.async(func(ctx context.Context) (any, error) { return send(ctx, in) })
		}
		return r.async(func(ctx context.Context) (any, error) { return c.fetch(ctx, u, in) })
	})
	set(netObj, "download", func(call goja.FunctionCall) goja.Value {
		if len(r.perms.Hosts) == 0 && len(r.perms.Ports) == 0 && !r.perms.Has(PermLoopbackAsk) {
			r.throw("This plugin didn't ask to talk to anything outside Glossa.")
		}
		u := r.argString(call, 0, "The address")
		var in FetchInit
		if raw := r.argMap(call, 1); len(raw) > 0 {
			b, _ := json.Marshal(raw)
			if err := json.Unmarshal(b, &in); err != nil {
				r.throw("the request is not valid: headers are text pairs")
			}
		}
		in.Method, in.Body, in.BodyBytes, in.Multipart, in.wantBytes = "GET", "", nil, nil, true // a download only asks for a file
		if r.netc == nil {
			r.netc = newNetClient(r.perms, r.svc.Version, r.svc.Net)
		}
		c := r.netc
		do := func(ctx context.Context) (FetchReply, error) { return c.fetch(ctx, u, in) }
		if in.Auth {
			send := r.signedFetch(u)
			do = func(ctx context.Context) (FetchReply, error) { return send(ctx, in) }
		}
		return r.async(func(ctx context.Context) (any, error) {
			rep, err := do(ctx)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"status": rep.Status, "ok": rep.OK, "headers": rep.Headers, "bytes": nil}
			if rep.OK {
				b, err := r.Hold(rep.raw)
				if err != nil {
					return nil, err
				}
				out["bytes"] = b
			}
			return out, nil
		})
	})
	_ = g.Set("net", netObj)

	books := vm.NewObject()
	set(books, "add", func(call goja.FunctionCall) goja.Value {
		r.need(PermBooksAdd)
		in := r.argMap(call, 0)
		handle := str(obj(in["file"])["handle"])
		file := r.heldBytes(obj(in["file"]))
		return r.async(func(ctx context.Context) (any, error) {
			defer r.held.drop(handle) // the file is Glossa's now: let go of the copy the plugin held
			return r.booksAdd(ctx, in, file)
		})
	})
	set(books, "file", func(call goja.FunctionCall) goja.Value {
		r.need(PermBooksFile)
		id := r.argString(call, 0, "The book id")
		inv := r.person() // the call the person started, or nil: a personal copy is asked about only while the person is using the plugin
		return r.async(func(ctx context.Context) (any, error) { return r.booksFile(ctx, inv, id) })
	})
	_ = g.Set("books", books)

	text := vm.NewObject()
	set(text, "passage", func(call goja.FunctionCall) goja.Value {
		r.need(PermTextRead)
		ref, opts := r.argString(call, 0, "The reference"), r.argMap(call, 1)
		return r.async(func(ctx context.Context) (any, error) { return r.textPassage(ctx, ref, str(opts["bible"])) })
	})
	set(text, "book", func(call goja.FunctionCall) goja.Value {
		r.need(PermTextRead)
		id, opts := r.argString(call, 0, "The book id"), r.argMap(call, 1)
		return r.async(func(ctx context.Context) (any, error) { return r.textBook(ctx, id, opts) })
	})
	_ = g.Set("text", text)

	folder := vm.NewObject()
	set(folder, "info", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolder, PermFolderRead)
		return r.async(func(ctx context.Context) (any, error) { return r.folderInfo(ctx) })
	})
	set(folder, "list", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolder, PermFolderRead)
		rel := ""
		if v := call.Argument(0); !goja.IsUndefined(v) {
			rel = v.String()
		}
		return r.async(func(ctx context.Context) (any, error) { return r.folderList(ctx, rel) })
	})
	set(folder, "read", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolder, PermFolderRead)
		rel := r.argString(call, 0, "The path")
		return r.async(func(ctx context.Context) (any, error) { return r.folderRead(ctx, rel) })
	})
	set(folder, "readBytes", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolder, PermFolderRead)
		rel := r.argString(call, 0, "The path")
		return r.async(func(ctx context.Context) (any, error) { return r.folderReadBytes(ctx, rel) })
	})
	set(folder, "write", func(call goja.FunctionCall) goja.Value {
		r.need(PermFolder)
		rel, text := r.argString(call, 0, "The path"), r.argString(call, 1, "The text")
		return r.async(func(ctx context.Context) (any, error) { return nil, r.folderWrite(ctx, rel, text) })
	})
	_ = g.Set("folder", folder)

	r.installSyncFolder(g)

	secret := vm.NewObject()
	set(secret, "get", func(call goja.FunctionCall) goja.Value {
		r.need(PermSecret)
		return r.async(func(ctx context.Context) (any, error) {
			v, err := r.secretStore().Get(SecretName(r.m.ID))
			if errors.Is(err, errNoSecret) {
				return nil, nil
			}
			return v, err
		})
	})
	set(secret, "set", func(call goja.FunctionCall) goja.Value {
		r.need(PermSecret)
		v := r.argString(call, 0, "The value")
		if strings.TrimSpace(v) == "" || len(v) > 4096 {
			r.throw("a key is up to 4096 characters and not empty")
		}
		return r.async(func(ctx context.Context) (any, error) { return nil, r.secretStore().Set(SecretName(r.m.ID), v) })
	})
	set(secret, "clear", func(call goja.FunctionCall) goja.Value {
		r.need(PermSecret)
		return r.async(func(ctx context.Context) (any, error) { return nil, r.secretStore().Delete(SecretName(r.m.ID)) })
	})
	_ = g.Set("secret", secret)

	settings := vm.NewObject()
	set(settings, "get", func(call goja.FunctionCall) goja.Value {
		r.need(PermSettings)
		key := r.argString(call, 0, "The setting")
		f := r.settingField(key)
		return r.async(func(ctx context.Context) (any, error) {
			vals, err := r.svc.Settings.Load(ctx, r.m.ID, f.scope())
			if err != nil {
				return nil, err
			}
			return rawValue(vals[key]), nil
		})
	})
	set(settings, "all", func(call goja.FunctionCall) goja.Value {
		r.need(PermSettings)
		return r.async(func(ctx context.Context) (any, error) {
			out := map[string]any{}
			for _, f := range r.settingFields() {
				vals, err := r.svc.Settings.Load(ctx, r.m.ID, fieldInfo{Field: f}.scope())
				if err != nil {
					return nil, err
				}
				out[f.ID] = rawValue(vals[f.ID])
			}
			return out, nil
		})
	})
	set(settings, "set", func(call goja.FunctionCall) goja.Value {
		r.need(PermSettings)
		key := r.argString(call, 0, "The setting")
		f := r.settingField(key)
		if f.Type == "loopback" {
			r.throw("only the person can type that address, in the plugin's settings")
		}
		if r.m.OAuth != nil && key == r.m.OAuth.ClientIDField {
			r.throw("only the person can type the sign-in's client ID, in the plugin's settings")
		}
		val := r.argAny(call, 1)
		if err := f.check(val); err != nil {
			r.throw("%s", err.Error())
		}
		raw, _ := json.Marshal(val)
		return r.async(func(ctx context.Context) (any, error) {
			vals, err := r.svc.Settings.Load(ctx, r.m.ID, f.scope())
			if err != nil {
				return nil, err
			}
			vals[key] = raw
			return nil, r.svc.Settings.Save(ctx, r.m.ID, f.scope(), vals)
		})
	})
	_ = g.Set("settings", settings)

	sync := vm.NewObject()
	set(sync, "hash", func(call goja.FunctionCall) goja.Value {
		r.need(PermSync)
		parts := make([]string, len(call.Arguments))
		for i, a := range call.Arguments {
			parts[i] = a.String()
		}
		return vm.ToValue(syncutil.Hash(parts...))
	})
	set(sync, "decide", func(call goja.FunctionCall) goja.Value {
		r.need(PermSync)
		a := syncutil.Decide(call.Argument(0).String(), call.Argument(1).String(), call.Argument(2).String(), call.Argument(3).String(), call.Argument(4).ToBoolean())
		return vm.ToValue([]string{"nothing", "keepOther", "keepOwn", "ask"}[a])
	})
	set(sync, "excerpt", func(call goja.FunctionCall) goja.Value {
		r.need(PermSync)
		x, y := syncutil.FromDifference(call.Argument(0).String(), call.Argument(1).String())
		return r.mustValue(map[string]string{"glossa": syncutil.Excerpt(x, 300), "theirs": syncutil.Excerpt(y, 300)})
	})
	_ = g.Set("sync", sync)
}

func (r *Runtime) mustValue(v any) goja.Value {
	jv, err := r.goValue(v)
	if err != nil {
		r.throw("that value cannot be used")
	}
	return jv
}

var errNoSecret = errors.New("no secret")

const maxLinkBatch = 2000

// secretStore wraps the keychain so that a missing key reads as errNoSecret.
func (r *Runtime) secretStore() secretSlot {
	if r.svc.Secret.Store == nil {
		r.throw("there is no password store available")
	}
	return secretSlot{r.svc.Secret}
}

func (r *Runtime) linkStore() Links {
	if r.svc.Links == nil {
		r.throw("there is no library open")
	}
	return r.svc.Links
}

func (r *Runtime) linkKind(k string) string {
	switch k {
	case "note", "sermon", "highlight", "book":
		return k
	case "document":
		return "sermon"
	}
	r.throw("%q is not a kind of item to link (note, sermon, highlight or book)", k)
	return ""
}

func rawValue(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	_ = json.Unmarshal(raw, &v)
	return v
}

// fieldInfo is a declared settings field as the settings API sees it.
type fieldInfo struct {
	Field
	found bool
}

func (f fieldInfo) scope() string {
	if f.Scope == "library" {
		return "library"
	}
	return "device"
}

// check says whether a value fits the field's type.
func (f fieldInfo) check(v any) error {
	if f.Hidden { // kept for the plugin: any JSON value, up to a size
		if raw, _ := json.Marshal(v); len(raw) > 16<<10 {
			return errors.New("that is too big to keep")
		}
		return nil
	}
	switch f.Type {
	case "text":
		s, ok := v.(string)
		if !ok || len(s) > 4096 {
			return errors.New("that setting is text of up to 4096 characters")
		}
	case "checkbox":
		if _, ok := v.(bool); !ok {
			return errors.New("that setting is on or off (true or false)")
		}
	case "select":
		s, _ := v.(string)
		for _, o := range f.Options {
			if o.Value == s {
				return nil
			}
		}
		return errors.New("that is not one of the choices")
	}
	return nil
}

func (r *Runtime) settingFields() []Field {
	var out []Field
	if r.m.Settings != nil {
		for _, f := range r.m.Settings.Fields {
			if f.Type != "secret" && f.Type != "folder" { // a loopback address can be read; only the person types it
				out = append(out, f)
			}
		}
	}
	return out
}

// settingField finds a declared setting. A setting the plugin did not declare in plugin.json is refused.
func (r *Runtime) settingField(key string) fieldInfo {
	if r.svc.Settings == nil {
		r.throw("there is no library open")
	}
	for _, f := range r.settingFields() {
		if f.ID == key {
			return fieldInfo{Field: f, found: true}
		}
	}
	r.throw("%q is not a setting this plugin declared in plugin.json", key)
	return fieldInfo{}
}

// secretSlot adapts the keychain for the secret API.
type secretSlot struct{ s Secret }

func (s secretSlot) Get(name string) (string, error) {
	v, err := s.s.Store.Get(name)
	if errors.Is(err, secrets.ErrNotFound) {
		return "", errNoSecret
	}
	return v, err
}
func (s secretSlot) Set(name, v string) error { return s.s.Store.Set(name, v) }
func (s secretSlot) Delete(name string) error { return s.s.Store.Delete(name) }

// folder ------------------------------------------------------------------------------------------------

const maxFolderFile = 5 << 20

// FolderEntry is one line of glossa.folder.list.
type FolderEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size"`
}

func (r *Runtime) openFolder(ctx context.Context) (*safefolder.Root, error) {
	if r.svc.Folder == nil {
		return nil, safefolder.ErrNoFolder
	}
	p, err := r.svc.Folder.Path(ctx, r.m.ID)
	if err != nil {
		return nil, err
	}
	root, err := r.folder.Open(p)
	if errors.Is(err, safefolder.ErrNoFolder) {
		return nil, errors.New("no folder is chosen yet. The person picks one in this plugin's settings")
	}
	return root, err
}

// folderInfo is glossa.folder.info: which folder is chosen, and whether it can be used. It never throws for a folder
// that is not chosen, is gone or cannot be written to: it says so in "problem", in words for the person.
func (r *Runtime) folderInfo(ctx context.Context) (any, error) {
	out := map[string]any{"chosen": false, "path": "", "name": "", "id": "", "problem": "", "cloud": "", "cloudTip": ""}
	if r.svc.Folder == nil {
		return out, nil
	}
	p, err := r.svc.Folder.Path(ctx, r.m.ID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(p) == "" {
		return out, nil
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	out["chosen"], out["path"], out["name"], out["id"] = true, abs, filepath.Base(abs), safefolder.ID(abs)
	if pl, ok := cloudfolder.Detect(abs); ok { // which cloud service holds it, and what to set there
		out["cloud"], out["cloudTip"] = pl.Name, pl.Tip
	}
	root, err := safefolder.Open(abs)
	if err == nil {
		out["path"] = root.Dir()
		if r.perms.Has(PermFolder) { // a plugin that may only read does not need to write there
			err = root.CanWrite()
		}
	}
	switch {
	case err == nil:
	case errors.Is(err, fs.ErrNotExist):
		out["problem"] = "The folder is not there any more. Choose it again."
	case errors.Is(err, fs.ErrPermission):
		out["problem"] = "Glossa is not allowed to write in the folder. Check its permissions or choose another folder."
	default:
		out["problem"] = "That is not a folder Glossa can use. Choose another."
	}
	return out, nil
}

func (r *Runtime) folderList(ctx context.Context, rel string) (any, error) {
	root, err := r.openFolder(ctx)
	if err != nil {
		return nil, err
	}
	full, err := root.Resolve(rel)
	if err != nil {
		return nil, err
	}
	if st, err := os.Lstat(full); err != nil || !st.IsDir() {
		return nil, errors.New("that is not a folder")
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return nil, err
	}
	clean, _ := safefolder.CleanRel(rel)
	out := []FolderEntry{}
	for _, e := range entries {
		if len(out) >= 5000 {
			break
		}
		st, err := e.Info()
		if err != nil || safefolder.IsLink(st) {
			continue // links are not followed, and not shown
		}
		p := e.Name()
		if clean != "" {
			p = clean + "/" + e.Name()
		}
		out = append(out, FolderEntry{Name: e.Name(), Path: p, Dir: st.IsDir(), Size: st.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (r *Runtime) folderRead(ctx context.Context, rel string) (any, error) {
	root, err := r.openFolder(ctx)
	if err != nil {
		return nil, err
	}
	full, err := root.Resolve(rel)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(full)
	if err != nil {
		return nil, errors.New("there is no such file")
	}
	if !st.Mode().IsRegular() {
		return nil, safefolder.ErrNotFile
	}
	if st.Size() > maxFolderFile {
		return nil, errors.New("that file is bigger than 5 MB")
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(b) {
		return nil, errors.New("that file is not text")
	}
	return string(b), nil
}

// folderReadBytes is glossa.folder.readBytes: a file of any kind, held by Glossa, and the plugin gets a handle to it.
func (r *Runtime) folderReadBytes(ctx context.Context, rel string) (any, error) {
	root, err := r.openFolder(ctx)
	if err != nil {
		return nil, err
	}
	full, err := root.Resolve(rel)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(full)
	if err != nil {
		return nil, errors.New("there is no such file")
	}
	if !st.Mode().IsRegular() {
		return nil, safefolder.ErrNotFile
	}
	if st.Size() > maxHeldFile {
		return nil, errors.New("that file is bigger than 96 MB")
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	return r.Hold(b)
}

func (r *Runtime) folderWrite(ctx context.Context, rel, text string) error {
	if len(text) > maxFolderFile {
		return errors.New("that is bigger than 5 MB")
	}
	root, err := r.openFolder(ctx)
	if err != nil {
		return err
	}
	if clean, err := safefolder.CleanRel(rel); err != nil || clean == "" {
		return safefolder.ErrOutside
	}
	return root.Write(rel, []byte(text))
}
