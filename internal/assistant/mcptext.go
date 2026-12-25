package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/licence"
	"github.com/Perlsowisdom/glossa/internal/mcp"
	"github.com/Perlsowisdom/glossa/internal/plugin"
)

// textGates are the commands marked as returning book or Bible text (command.MarkText) that run_command
// can run: each one's result passes through the licence gate, as the core tools' text does. A marked
// command with no entry here must be marked refused (command.MarkTextRefused); the test in
// internal/command/all checks that every marked command is one or the other.
var textGates = map[string]func(ctx context.Context, d *Deps, params json.RawMessage, v any) (any, error){
	"book.section":          gateBookSection,
	"book.excerpt":          gateBookExcerpt,
	"search.query":          gateSearchHits,
	"search.refs":           gateSearchHits,
	"highlight.list":        gateHighlights,
	"highlight.export":      stripFields("data"),
	"bible.read":            gateBiblePassage,
	"bible.parallel":        gateBibleParallel,
	"bible.search":          gateBibleHits,
	"bible.grammar":         gateGrammar,
	"search.meaning":        gateMeaningHits,
	"lexicon.lookup":        gateLexicon,
	"word.study":            gateWordStudy,
	"reference.for_passage": gateForPassage,
	"report.passage":        gateReportResult("passage"),
	"report.word":           gateReportResult("word"),
	"report.topic":          gateReportResult("topic"),
	"export.preview":        stripFields("body", "css", "html"),
	"export.make":           stripFields("body", "css", "html"),
}

// GatedTextCommands lists the commands whose text TextGate limits, sorted.
func GatedTextCommands() []string {
	out := make([]string, 0, len(textGates))
	for id := range textGates {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// TextGate is the licence gate for "glossa mcp"'s run_command: the result of a command marked as returning
// book or Bible text is limited as the core tools' text is (Gate{Local: false}: quoting limits, personal
// copies withheld). Licences are read fresh for each call, so a change the person makes holds at once.
func TextGate(reg *command.Registry, env *command.Env) mcp.ResultGate {
	return func(ctx context.Context, id string, params json.RawMessage, result any) (any, error) {
		f, ok := textGates[id]
		if !ok && isPluginCommand(id) {
			f, ok = gatePluginResult, true
		}
		if !ok {
			return nil, fmt.Errorf("no licence check for %s", id)
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return nil, err
		}
		var tree any
		if err := json.Unmarshal(raw, &tree); err != nil {
			return nil, err
		}
		d := &Deps{Run: RegistryRunner(reg, env), Gate: NewGate(false, RegistryRunner(reg, env), env)}
		return f(ctx, d, params, tree)
	}
}

// BookFileGate is the licence check for a book's whole file leaving the computer (a plugin with books.file). It reads the book's licence
// fresh for each call and returns a plain error, worded for the person, when the licence does not let a copy of the file go.
func BookFileGate(reg *command.Registry, env *command.Env) func(ctx context.Context, itemID string) error {
	return func(ctx context.Context, itemID string) error {
		d := &Deps{Run: RegistryRunner(reg, env), Gate: NewGate(false, RegistryRunner(reg, env), env)}
		l, title, err := d.itemLicence(ctx, itemID)
		if err != nil {
			return err
		}
		if title == "" {
			title = itemID
		}
		if g := d.Gate.FileOf(BookRef(itemID), title, l); g.Refused {
			// A personal copy that may be kept, with no limit on copying it out, goes only if the person confirms (ADR 0025, T95):
			// the plugin host asks. Everything else that is refused stays refused, with no question.
			if Personal(l) && l.Store && l.Export == nil {
				return &plugin.PersonalCopyError{Title: title, Reason: errors.New(g.Notice)}
			}
			return errors.New(g.Notice)
		}
		return nil
	}
}

type tree = map[string]any

// isPluginCommand says whether id is one a plugin added (plugin.<plugin>.<name>; Glossa's own plugin.* commands have one dot).
func isPluginCommand(id string) bool {
	return strings.HasPrefix(id, "plugin.") && strings.Count(id, ".") == 2
}

// maxPluginResult is the most text, and the most data in characters of JSON, a plugin's command may send to another program.
const maxPluginResult = 60000

// gatePluginResult limits what a plugin's command returns when it has text.read (its commands are marked as returning text).
// The plugin got any book or Bible text through glossa.text, which applies the licence gate to each read, so the licences are
// already kept; here the whole result is held to the size of one text read, so that the commands cannot be used to carry out more
// than a gated read could. A result with no text and no data in the usual shape passes as it is, within that size.
func gatePluginResult(_ context.Context, _ *Deps, _ json.RawMessage, v any) (any, error) {
	m, ok := v.(tree)
	if !ok {
		return v, nil
	}
	if s, ok := m["text"].(string); ok {
		if cut, short := Budget(s, maxPluginResult); short {
			m["text"] = cut
			m["notice"] = "The text was shortened to the size one licensed read may give."
		}
	}
	if d, ok := m["data"]; ok {
		if b, err := json.Marshal(d); err != nil || len(b) > maxPluginResult {
			delete(m, "data")
			m["notice"] = "The data was left out: it was larger than one licensed read may give."
		}
	}
	return m, nil
}

func str_(m tree, k string) string { s, _ := m[k].(string); return s }

func list(v any) []tree {
	var out []tree
	if xs, ok := v.([]any); ok {
		for _, x := range xs {
			if m, ok := x.(tree); ok {
				out = append(out, m)
			}
		}
	}
	return out
}

func notice(m tree, g Gated) {
	if g.Notice != "" {
		m["notice"] = g.Notice
	}
}

// stripFields leaves out fields that hold the text itself; what the command wrote or counted stays.
func stripFields(names ...string) func(context.Context, *Deps, json.RawMessage, any) (any, error) {
	return func(_ context.Context, _ *Deps, _ json.RawMessage, v any) (any, error) {
		if m, ok := v.(tree); ok {
			left := false
			for _, n := range names {
				if s, ok := m[n].(string); ok && s != "" {
					left = true
				}
				delete(m, n)
			}
			if left {
				m["notice"] = "The text itself is not sent to this app: it is in the file the command wrote, if it wrote one. Read it in Glossa."
			}
		}
		return v, nil
	}
}

// moduleIndex lists every installed Bible and reference work by ID. A module that is not found counts as
// one with the cautious default licence.
func (d *Deps) moduleIndex(ctx context.Context) (func(id string) moduleMeta, error) {
	ms, err := d.modules(ctx, "all")
	if err != nil {
		return nil, err
	}
	byID := map[string]moduleMeta{}
	for _, m := range ms {
		byID[m.ID] = m
	}
	return func(id string) moduleMeta {
		if m, ok := byID[id]; ok {
			return m
		}
		m := moduleMeta{ID: id}
		m.Licence, _ = licence.Defaults(licence.Unknown, "")
		return m
	}, nil
}

// cutVerses limits the texts of one work's verses, taken together, to what the gate lets through. It
// returns the texts to send (verses after the limit are empty) and what the gate did.
func cutTexts(texts []string, g Gated) []string {
	out := make([]string, len(texts))
	if g.Refused {
		return out
	}
	if !g.Shortened {
		copy(out, texts)
		return out
	}
	left := len([]rune(strings.TrimSuffix(g.Text, " …")))
	for i, t := range texts {
		r := []rune(t)
		if len(r) <= left {
			out[i] = t
			left -= len(r) + 1
			if left <= 0 {
				break
			}
			continue
		}
		if left > 0 {
			out[i] = strings.TrimSpace(string(r[:left])) + " …"
		}
		break
	}
	return out
}

// gateEntries limits entries holding Bible or reference text from one work: text (and snippet, markup)
// of the entries taken together.
func gateEntries(entries []tree, g func(string) Gated, fields ...string) Gated {
	texts := make([]string, len(entries))
	for i, e := range entries {
		texts[i] = str_(e, "text")
	}
	gt := g(strings.Join(texts, "\n"))
	cut := cutTexts(texts, gt)
	for i, e := range entries {
		if cut[i] == texts[i] && !gt.Refused {
			continue
		}
		e["text"] = cut[i]
		for _, f := range fields {
			delete(e, f)
		}
	}
	return gt
}

func gateBiblePassageTree(g0 Gate, m tree, mod func(string) moduleMeta) {
	meta := mod(str_(m, "module"))
	verses := list(m["verses"])
	g := gateEntries(verses, func(s string) Gated { return g0.WorkOf(ModuleRef(meta.ID), meta.short(), meta.Licence, s) }, "markup")
	if g.Refused || g.Shortened {
		m["notice"] = g.Notice
		if g.Refused {
			delete(m, "attribution")
		}
	}
}

func gateBiblePassage(ctx context.Context, d *Deps, _ json.RawMessage, v any) (any, error) {
	m, ok := v.(tree)
	if !ok {
		return v, nil
	}
	mod, err := d.moduleIndex(ctx)
	if err != nil {
		return nil, err
	}
	gateBiblePassageTree(d.Gate, m, mod)
	return m, nil
}

func gateBibleParallel(ctx context.Context, d *Deps, _ json.RawMessage, v any) (any, error) {
	m, ok := v.(tree)
	if !ok {
		return v, nil
	}
	mod, err := d.moduleIndex(ctx)
	if err != nil {
		return nil, err
	}
	for _, col := range list(m["columns"]) {
		gateBiblePassageTree(d.Gate, col, mod)
	}
	return m, nil
}

// gateBibleHits limits a Bible search's hits one work at a time, the hits of a work taken together.
func gateBibleHits(ctx context.Context, d *Deps, _ json.RawMessage, v any) (any, error) {
	hits := list(v)
	mod, err := d.moduleIndex(ctx)
	if err != nil {
		return nil, err
	}
	by := map[string][]tree{}
	for _, h := range hits {
		by[str_(h, "module")] = append(by[str_(h, "module")], h)
	}
	for id, hs := range by {
		meta := mod(id)
		g := gateEntries(hs, func(s string) Gated { return d.Gate.WorkOf(ModuleRef(meta.ID), meta.short(), meta.Licence, s) }, "snippet")
		if g.Refused || g.Shortened {
			for _, h := range hs {
				h["notice"] = g.Notice
			}
		}
	}
	return v, nil
}

// gateGrammar gates a grammar search's verses as Bible hits; a work that is cut also loses its matched words.
func gateGrammar(ctx context.Context, d *Deps, _ json.RawMessage, v any) (any, error) {
	m, ok := v.(tree)
	if !ok {
		return v, nil
	}
	mod, err := d.moduleIndex(ctx)
	if err != nil {
		return nil, err
	}
	by := map[string][]tree{}
	for _, h := range list(m["hits"]) {
		by[str_(h, "module")] = append(by[str_(h, "module")], h)
	}
	for id, hs := range by {
		meta := mod(id)
		g := gateEntries(hs, func(s string) Gated { return d.Gate.WorkOf(ModuleRef(meta.ID), meta.short(), meta.Licence, s) }, "snippet", "words")
		if g.Refused || g.Shortened {
			m["notice"] = g.Notice
		}
	}
	return m, nil
}

// gateMeaningHits gates the verses of a search by meaning as Bible hits; the person's own notes pass.
func gateMeaningHits(ctx context.Context, d *Deps, p json.RawMessage, v any) (any, error) {
	var verses []any
	for _, h := range list(v) {
		if str_(h, "kind") == "verse" {
			verses = append(verses, h)
		}
	}
	if _, err := gateBibleHits(ctx, d, p, verses); err != nil {
		return nil, err
	}
	return v, nil
}

func gateLexicon(ctx context.Context, d *Deps, _ json.RawMessage, v any) (any, error) {
	entries := list(v)
	mod, err := d.moduleIndex(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		meta := mod(str_(e, "module"))
		g := d.Gate.WorkOf(ModuleRef(meta.ID), meta.short(), meta.Licence, plain(str_(e, "text")))
		if g.Refused || g.Shortened || g.Text != str_(e, "text") {
			e["text"] = g.Text
			delete(e, "markup")
		}
		notice(e, g)
	}
	return v, nil
}

func gateWordStudy(ctx context.Context, d *Deps, _ json.RawMessage, v any) (any, error) {
	m, ok := v.(tree)
	if !ok {
		return v, nil
	}
	mod, err := d.moduleIndex(ctx)
	if err != nil {
		return nil, err
	}
	for _, b := range list(m["bibles"]) {
		meta := mod(str_(b, "module"))
		var words []string
		for _, r := range list(b["renderings"]) {
			words = append(words, str_(r, "text"))
		}
		if g := d.Gate.WorkOf(ModuleRef(meta.ID), meta.short(), meta.Licence, strings.Join(words, " ")); g.Refused || g.Shortened {
			b["renderings"] = []any{}
			b["notice"] = g.Notice
		}
	}
	return m, nil
}

func gateForPassage(ctx context.Context, d *Deps, _ json.RawMessage, v any) (any, error) {
	m, ok := v.(tree)
	if !ok {
		return v, nil
	}
	mod, err := d.moduleIndex(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range list(m["commentaries"]) {
		meta := mod(str_(c, "module"))
		entries := list(c["entries"])
		g := gateEntries(entries, func(s string) Gated { return d.Gate.WorkOf(ModuleRef(meta.ID), meta.short(), meta.Licence, s) }, "markup")
		if g.Refused || g.Shortened {
			c["notice"] = g.Notice
		}
	}
	return m, nil
}

// gateBookText limits text of one library book (gated whole), by the licence of item itemID.
func (d *Deps) bookGate(ctx context.Context, itemID string) (func(string) Gated, error) {
	l, title, err := d.itemLicence(ctx, itemID)
	if err != nil {
		return nil, err
	}
	if title == "" {
		title = itemID
	}
	return func(s string) Gated { return d.Gate.BookOf(BookRef(itemID), title, l, s) }, nil
}

func gateBookSection(ctx context.Context, d *Deps, params json.RawMessage, v any) (any, error) {
	m, ok := v.(tree)
	if !ok {
		return v, nil
	}
	html := str_(m, "html")
	if html == "" {
		return v, nil // a PDF page: its size only
	}
	var p struct {
		ItemID string `json:"item_id"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}
	g, err := d.bookGate(ctx, p.ItemID)
	if err != nil {
		return nil, err
	}
	gt := g(plain(html))
	text, _ := Budget(gt.Text, maxResult)
	delete(m, "html")
	m["text"] = text
	notice(m, gt)
	return m, nil
}

func gateBookExcerpt(ctx context.Context, d *Deps, _ json.RawMessage, v any) (any, error) {
	m, ok := v.(tree)
	if !ok {
		return v, nil
	}
	var l licence.Licence
	if raw, err := json.Marshal(m["licence"]); err == nil {
		if err := json.Unmarshal(raw, &l); err != nil {
			return nil, err
		}
	}
	title := str_(m, "title")
	blocks := list(m["blocks"])
	texts := make([]string, len(blocks))
	for i, b := range blocks {
		texts[i] = str_(b, "text")
	}
	gt := d.Gate.BookOf(BookRef(str_(m, "item_id")), title, l, strings.Join(texts, "\n"))
	if !gt.Refused && !gt.Shortened {
		return m, nil
	}
	cut := cutTexts(texts, gt)
	kept := []any{}
	for i, b := range blocks {
		if cut[i] == "" {
			continue
		}
		b["text"] = cut[i]
		kept = append(kept, b)
	}
	m["blocks"] = kept
	m["notice"] = gt.Notice
	return m, nil
}

// gateSearchHits limits the snippets of search.query and search.refs one book's licence at a time.
func gateSearchHits(ctx context.Context, d *Deps, _ json.RawMessage, v any) (any, error) {
	m, ok := v.(tree)
	if !ok {
		return v, nil
	}
	for _, h := range list(m["hits"]) {
		g, err := d.bookGate(ctx, str_(h, "item_id"))
		if err != nil {
			return nil, err
		}
		gt := g(plain(str_(h, "snippet")))
		h["snippet"] = gt.Text
		notice(h, gt)
	}
	return m, nil
}

func gateHighlights(ctx context.Context, d *Deps, params json.RawMessage, v any) (any, error) {
	hls := list(v)
	var asked struct {
		Module string `json:"module"`
	}
	_ = json.Unmarshal(params, &asked)
	var mod func(string) moduleMeta
	for _, h := range hls {
		if str_(h, "text") == "" && h["parts"] == nil {
			continue
		}
		var gt Gated
		if id := str_(h, "item_id"); id != "" {
			g, err := d.bookGate(ctx, id)
			if err != nil {
				return nil, err
			}
			gt = g(str_(h, "text"))
		} else {
			if mod == nil {
				var err error
				if mod, err = d.moduleIndex(ctx); err != nil {
					return nil, err
				}
			}
			// A highlight's text is in the Bible its range was made in, or else the one asked for.
			want := str_(h, "module")
			if want == "" {
				want = asked.Module
			}
			meta := mod(want)
			if want == "" {
				meta, _ = d.pickBibleFor(ctx, "")
			}
			gt = d.Gate.WorkOf(ModuleRef(meta.ID), meta.short(), meta.Licence, str_(h, "text"))
		}
		if gt.Refused || gt.Shortened {
			h["text"] = gt.Text
			delete(h, "parts")
		}
		notice(h, gt)
	}
	return v, nil
}

// pickBibleFor finds the Bible a whole-verse highlight's text is in when none is named: the first one
// that may be kept, as read_passage does, or the cautious default.
func (d *Deps) pickBibleFor(ctx context.Context, want string) (moduleMeta, bool) {
	ms, err := d.modules(ctx, "bible")
	if err == nil {
		if m, ok := d.pickBible(ms, want); ok {
			return m, true
		}
	}
	m := moduleMeta{}
	m.Licence, _ = licence.Defaults(licence.Unknown, "")
	return m, false
}

// gateReportResult turns a report into the text the assistant's report tool gives, each entry limited by
// its work's licence.
func gateReportResult(what string) func(context.Context, *Deps, json.RawMessage, any) (any, error) {
	return func(ctx context.Context, d *Deps, params json.RawMessage, v any) (any, error) {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		var rep reportData
		if err := json.Unmarshal(raw, &rep); err != nil {
			return nil, err
		}
		var p map[string]any
		_ = json.Unmarshal(params, &p)
		res, err := gateReport(ctx, d, rep, p, what)
		if err != nil {
			return nil, err
		}
		out := tree{"title": rep.Title, "content": res.Content}
		if res.Notice != "" {
			out["notice"] = res.Notice
		}
		return out, nil
	}
}
