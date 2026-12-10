package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/dop251/goja"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/picture"
)

// glossa.text (the text.read permission, T67a): a plugin reads a Bible passage or part of a library book. The text is the result of
// the library's own commands, and it only reaches the plugin after it has passed the licence gate that the MCP server and the local API
// use for other programs (assistant.TextGate, given to the manager as a function because the assistant package imports this one).
// With no gate there is no text: the plugin gets an error, never the unchecked text.

// ResultGate limits the result of command id (run with params) to what the licences of its sources allow, as assistant.TextGate does.
type ResultGate func(ctx context.Context, id string, params json.RawMessage, result any) (any, error)

// Text reads Bible and book text for a plugin. What it returns has been through the licence gate.
type Text interface {
	Passage(ctx context.Context, ref, bible string) (map[string]any, error)
	// Book reads one section of a book (section from 1), or, when query is set, the best matches for it inside the book.
	Book(ctx context.Context, bookID string, section int, query string) (map[string]any, error)
}

// maxTextChars is the most text one call gives a plugin, whatever the licence allows.
const maxTextChars = 60000

var bookIDRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,80}$`)

// registryText reads text through the library's own commands and the gate.
type registryText struct {
	reg  *command.Registry
	env  *command.Env
	gate ResultGate
}

// NewRegistryText reads text for a plugin from the registry's commands, each result passing through gate. A nil gate gives no text.
func NewRegistryText(reg *command.Registry, env *command.Env, gate ResultGate) Text {
	return registryText{reg: reg, env: env, gate: gate}
}

// plainFail turns a command's error into one worded for the person.
func plainFail(err error) error {
	var ce *command.Error
	if errors.As(err, &ce) {
		return errors.New(ce.Message)
	}
	return err
}

// run runs a command and returns its result, as a tree of plain values, after the gate.
func (t registryText) run(ctx context.Context, id string, params map[string]any) (map[string]any, error) {
	if t.gate == nil || t.reg == nil {
		return nil, errors.New("reading text is not available here")
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	res, err := t.reg.Run(ctx, t.env, id, raw)
	if err != nil {
		return nil, plainFail(err)
	}
	gated, err := t.gate(ctx, id, raw, res)
	if err != nil {
		return nil, plainFail(err)
	}
	back, err := json.Marshal(picture.Redact(gated))
	if err != nil {
		return nil, err
	}
	var tree map[string]any
	if err := json.Unmarshal(back, &tree); err != nil {
		// a list (search hits) is wrapped
		var list []any
		if json.Unmarshal(back, &list) != nil {
			return nil, err
		}
		tree = map[string]any{"list": list}
	}
	return tree, nil
}

type bibleInfo struct {
	ID           string `json:"id"`
	Abbreviation string `json:"abbreviation"`
	Licence      struct {
		Store bool `json:"store_allowed"`
	} `json:"licence"`
}

// pickBible finds the Bible asked for (by id or abbreviation), or, with none asked for, the first one a copy may be kept of, as the
// MCP server's default is.
func (t registryText) pickBible(ctx context.Context, want string) (bibleInfo, error) {
	var out []bibleInfo
	if t.gate == nil || t.reg == nil {
		return bibleInfo{}, errors.New("reading text is not available here")
	}
	res, err := t.reg.Run(ctx, t.env, "bible.modules", []byte(`{"kind":"bible"}`))
	if err != nil {
		return bibleInfo{}, plainFail(err)
	}
	raw, _ := json.Marshal(res)
	if err := json.Unmarshal(raw, &out); err != nil {
		return bibleInfo{}, err
	}
	if want != "" {
		for _, m := range out {
			if strings.EqualFold(m.ID, want) || strings.EqualFold(m.Abbreviation, want) {
				return m, nil
			}
		}
		return bibleInfo{}, fmt.Errorf("you have no Bible called %q", want)
	}
	for _, m := range out {
		if m.Licence.Store {
			return m, nil
		}
	}
	if len(out) > 0 {
		return out[0], nil
	}
	return bibleInfo{}, errors.New("no Bibles are installed")
}

func (t registryText) Passage(ctx context.Context, ref, bible string) (map[string]any, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" || len(ref) > 200 {
		return nil, errors.New("a passage needs a reference such as \"John 3:16\"")
	}
	if len(bible) > 80 {
		return nil, errors.New("that is not the name of a Bible")
	}
	m, err := t.pickBible(ctx, bible)
	if err != nil {
		return nil, err
	}
	tree, err := t.run(ctx, "bible.read", map[string]any{"module": m.ID, "ref": ref})
	if err != nil {
		return nil, err
	}
	var verses []any
	var parts []string
	for _, v := range sliceOf(tree["verses"]) {
		vm := obj(v)
		if s := strings.TrimSpace(str(vm["text"])); s != "" {
			verses = append(verses, map[string]any{"ref": str(vm["ref"]), "text": s})
			parts = append(parts, s)
		}
	}
	text, notice := strings.Join(parts, "\n"), str(tree["notice"])
	if text == "" && notice != "" {
		return nil, errors.New(notice)
	}
	if verses == nil {
		verses = []any{}
	}
	out := map[string]any{"ref": firstNonEmpty(str(tree["ref"]), ref), "bible": firstNonEmpty(m.Abbreviation, m.ID), "text": text, "verses": verses}
	if a := str(tree["attribution"]); a != "" {
		out["attribution"] = a
	}
	capText(out, notice)
	return out, nil
}

func (t registryText) Book(ctx context.Context, id string, section int, query string) (map[string]any, error) {
	if !bookIDRe.MatchString(id) {
		return nil, errors.New("that is not a book id")
	}
	if query = strings.TrimSpace(query); query != "" {
		return t.bookSearch(ctx, id, query)
	}
	tree, err := t.run(ctx, "book.section", map[string]any{"item_id": id, "section": max(section, 1)})
	if err != nil {
		return nil, err
	}
	text, notice := strings.TrimSpace(str(tree["text"])), str(tree["notice"])
	if text == "" && notice != "" {
		return nil, errors.New(notice)
	}
	out := map[string]any{"bookId": id, "title": str(tree["title"]), "section": tree["section"], "sections": tree["sections"], "text": text}
	capText(out, notice)
	return out, nil
}

func (t registryText) bookSearch(ctx context.Context, id, query string) (map[string]any, error) {
	if len(query) > 300 {
		return nil, errors.New("a search is up to 300 characters")
	}
	tree, err := t.run(ctx, "search.query", map[string]any{"query": query, "item_ids": []string{id}, "limit": 5})
	if err != nil {
		return nil, err
	}
	hits := []any{}
	var notice string
	for _, h := range sliceOf(tree["hits"]) {
		hm := obj(h)
		notice = firstNonEmpty(notice, str(hm["notice"]))
		if s := strings.TrimSpace(str(hm["snippet"])); s != "" {
			hits = append(hits, map[string]any{"heading": str(hm["heading"]), "text": s})
		}
	}
	if len(hits) == 0 && notice != "" {
		return nil, errors.New(notice)
	}
	out := map[string]any{"bookId": id, "hits": hits}
	capText(out, notice)
	return out, nil
}

func sliceOf(v any) []any { s, _ := v.([]any); return s }

// capText sets the notice, and shortens the text (or the hits' text, together) to maxTextChars.
func capText(out map[string]any, notice string) {
	left := maxTextChars
	cut := func(s string) string {
		if n := utf8.RuneCountInString(s); n > left {
			notice = firstNonEmpty(notice, "Shortened: a plugin gets up to 60,000 characters at a time.")
			s = strings.TrimSpace(string([]rune(s)[:max(left, 0)])) + " …"
			left = 0
			return s
		}
		left -= utf8.RuneCountInString(s)
		return s
	}
	if s, ok := out["text"].(string); ok {
		out["text"] = cut(s)
	}
	left = maxTextChars // the verses repeat the text: each has its own allowance
	if verses, ok := out["verses"].([]any); ok {
		for _, v := range verses {
			vm := obj(v)
			vm["text"] = cut(str(vm["text"]))
		}
	}
	if hits, ok := out["hits"].([]any); ok {
		for _, h := range hits {
			hm := obj(h)
			hm["text"] = cut(str(hm["text"]))
		}
	}
	if notice != "" {
		out["notice"] = notice
	}
}

// textPassage is glossa.text.passage. It runs off the plugin's goroutine.
func (r *Runtime) textPassage(ctx context.Context, ref, bible string) (any, error) {
	if r.svc.Text == nil {
		return nil, errors.New("reading text is not available here")
	}
	return r.svc.Text.Passage(ctx, ref, bible)
}

// textBook is glossa.text.book.
func (r *Runtime) textBook(ctx context.Context, id string, opts map[string]any) (any, error) {
	if r.svc.Text == nil {
		return nil, errors.New("reading text is not available here")
	}
	section := 0
	if v, ok := opts["section"]; ok {
		n, isNum := v.(float64)
		if !isNum || n < 1 || n > 1e6 || n != float64(int(n)) {
			return nil, errors.New("the section is a whole number from 1")
		}
		section = int(n)
	}
	query := str(opts["query"])
	if section > 0 && strings.TrimSpace(query) != "" {
		return nil, errors.New("give a section or a query, not both")
	}
	return r.svc.Text.Book(ctx, id, section, query)
}

// glossa.ui.open ------------------------------------------------------------------------------------------------------------------

// openPlaceKeys are the ways a plugin may say where in a book to open it: the same as the local API takes.
var openPlaceKeys = map[string]bool{"file": true, "spine": true, "page": true, "para": true, "offset": true}

// openRequest turns a plugin's target into the request the local API's open takes (/v1/open), which checks references and ids.
func openRequest(t map[string]any) (map[string]any, error) {
	kind := str(t["kind"])
	req := map[string]any{"kind": kind}
	switch kind {
	case "passage":
		req["ref"] = t["ref"]
		if b, ok := t["bible"]; ok {
			if s, isStr := b.(string); !isStr || len(s) > 80 {
				return nil, errors.New("bible is the name of one of your Bibles")
			}
		}
	case "book":
		req["item"] = t["bookId"]
		if p, ok := t["place"]; ok && p != nil {
			pm, isMap := p.(map[string]any)
			if !isMap {
				return nil, errors.New("place is an object such as { page: 12 }")
			}
			for k, v := range pm {
				if !openPlaceKeys[k] {
					return nil, fmt.Errorf("place can hold file, spine, page, para or offset, not %q", k)
				}
				req[k] = v
			}
		}
	case "note", "sermon":
		req["id"] = t["id"]
	case "search":
		req["query"] = t["query"]
	default:
		return nil, errors.New("kind is one of passage, book, note, sermon, search")
	}
	return req, nil
}

// uiOpen is glossa.ui.open. Like ui.dialog it only works while the person is using the plugin (a menu entry, a button, a dialog they
// answered): a plugin cannot move Glossa's window around on its own.
func (r *Runtime) uiOpen(call goja.FunctionCall) goja.Value {
	t := r.argMap(call, 0)
	if r.person() == nil {
		r.throw("a place can only be opened while the person is using the plugin")
	}
	req, err := openRequest(t)
	if err != nil {
		r.throw("%s", err.Error())
	}
	if r.svc.Open == nil {
		r.throw("there is no window to show it in")
	}
	return r.async(func(ctx context.Context) (any, error) {
		if err := r.svc.Open(ctx, req); err != nil {
			return nil, err
		}
		return nil, nil
	})
}
