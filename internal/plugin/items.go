package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/verse"
)

// The only commands a plugin's items permissions reach. There is no delete, restore or purge here, and
// nothing in the bin is touched: a deleted item reads as "in the bin" and is left alone.
var (
	itemsReadCommands = map[string]bool{"note.list": true, "note.get": true, "document.list": true, "document.get": true, "highlight.list": true, "library.items": true, "highlight.export": true}
	// note.move is only reached through items.update with a passage: it attaches a note to other verses or frees it.
	// The commands behind items.changeHighlight and items.binHighlight, reached only with the highlights.edit permission.
	highlightEditCommands = map[string]bool{"highlight.update": true, "highlight.set_note": true, "highlight.delete": true}
	itemsWriteCommands    = map[string]bool{"note.create": true, "note.update": true, "note.move": true, "document.create": true, "document.update": true, "highlight.import": true}
)

const (
	maxItemList = 500
	maxBodySize = 2 << 20
	// A list can be read further than one page with an offset; offset and limit together stay under this.
	maxItemReach = 50000
	maxPassages  = 200
)

// itemsAnnotations is glossa.items.annotations: a book's or a Bible's highlights as a Readium AnnotationSet. It reads only,
// and never writes a file: the set comes back as data.
func (r *Runtime) itemsAnnotations(ctx context.Context, opts map[string]any) (any, error) {
	p := map[string]any{}
	copyIf(p, "item_id", opts["bookId"])
	copyIf(p, "module", opts["bible"])
	v, err := r.runItem(ctx, "highlight.export", p)
	if err != nil {
		return nil, err
	}
	out := obj(v)
	var set any
	if err := json.Unmarshal([]byte(str(out["data"])), &set); err != nil {
		return nil, fmt.Errorf("Glossa could not make the file")
	}
	return map[string]any{"set": set, "count": out["count"], "quotesLeftOut": out["quotes_left_out"] == true}, nil
}

// itemsPlaceAnnotations is glossa.items.placeAnnotations. Glossa does the placing, by the same rules as importing a file:
// the plugin gives an AnnotationSet, one annotation or a list of them, and hands over no highlight rows. It can only add:
// nothing that is already in the book is changed or removed, and what cannot be placed goes to the book's Couldn't place list.
// The plugin cannot write a path, and the book is never remembered for the next file: that is the person's to confirm.
func (r *Runtime) itemsPlaceAnnotations(ctx context.Context, data any, opts map[string]any) (any, error) {
	var text string
	switch d := data.(type) {
	case string:
		text = d
	case map[string]any, []any:
		b, err := json.Marshal(d)
		if err != nil {
			return nil, fmt.Errorf("that is not an annotation")
		}
		text = string(b)
	default:
		return nil, fmt.Errorf("give an AnnotationSet, an annotation or a list of annotations")
	}
	if len(text) > maxBodySize*4 {
		return nil, fmt.Errorf("that is too much to place at once")
	}
	p := map[string]any{"data": text}
	copyIf(p, "item_id", opts["bookId"])
	copyIf(p, "module", opts["bible"])
	if b, _ := opts["preview"].(bool); b {
		p["preview"] = true
	}
	v, err := r.runItem(ctx, "highlight.import", p)
	if err != nil {
		return nil, err
	}
	o := obj(v)
	// Only counts and the book come back, never more of a book than the plugin could read already.
	return map[string]any{"added": o["added"], "alreadyThere": o["already_there"], "couldntPlace": o["unplaced"], "notHighlights": o["not_highlights"],
		"bookId": str(obj(o["book"])["item_id"]), "needsBook": o["needs_book"] == true}, nil
}

// itemsChangeHighlight is glossa.items.changeHighlight: a highlight's colour (`style`, one of the six colours) and its note. It reads
// the highlight first, so one in the bin is left alone, and it only changes what is given.
func (r *Runtime) itemsChangeHighlight(ctx context.Context, id string, fields map[string]any) (any, error) {
	if id == "" {
		return nil, fmt.Errorf("give the highlight's id")
	}
	var out any
	if s, ok := fields["style"].(string); ok && s != "" {
		if !highlightColours[s] {
			return nil, fmt.Errorf("the colour must be yellow, green, blue, pink, purple or orange")
		}
		v, err := r.runItem(ctx, "highlight.update", map[string]any{"id": id, "style": s})
		if err != nil {
			return nil, err
		}
		out = v
	}
	if n, ok := fields["note"].(string); ok {
		v, err := r.runItem(ctx, "highlight.set_note", map[string]any{"id": id, "note": n})
		if err != nil {
			return nil, err
		}
		out = v
	}
	if out == nil {
		return nil, fmt.Errorf("give a colour (style) or a note to change")
	}
	return map[string]any{"id": id, "style": str(obj(out)["style"]), "note": str(obj(out)["note"])}, nil
}

var highlightColours = map[string]bool{"yellow": true, "green": true, "blue": true, "pink": true, "purple": true, "orange": true}

// itemsBinHighlight is glossa.items.binHighlight: the highlight goes to the bin, as when the person deletes it, and its history can bring it
// back. A highlight already in the bin is not an error.
func (r *Runtime) itemsBinHighlight(ctx context.Context, id string) (any, error) {
	if id == "" {
		return nil, fmt.Errorf("give the highlight's id")
	}
	if _, err := r.runItem(ctx, "highlight.delete", map[string]any{"id": id}); err != nil {
		if strings.Contains(err.Error(), "is deleted") {
			return map[string]any{"binned": false}, nil
		}
		return nil, err
	}
	return map[string]any{"binned": true}, nil
}

// itemsPassages is glossa.items.passages: each text as Glossa writes the passage it names ("Jn 3:16" is "John 3:16"), or
// "" when Glossa cannot read it as a passage. It changes nothing.
func itemsPassages(in any) ([]string, error) {
	list, ok := in.([]any)
	if !ok {
		return nil, fmt.Errorf("give a list of passages")
	}
	if len(list) > maxPassages {
		return nil, fmt.Errorf("at most %d passages at a time", maxPassages)
	}
	out := make([]string, len(list))
	for i, v := range list {
		s, _ := v.(string)
		if r, err := verse.Parse(strings.TrimSpace(s)); err == nil && len(s) < 200 {
			out[i] = r.String()
		}
	}
	return out, nil
}

// runItem runs one allowed command and returns its result as plain JSON values.
func (r *Runtime) runItem(ctx context.Context, cmd string, params any) (any, error) {
	if !itemsReadCommands[cmd] && !itemsWriteCommands[cmd] && !readingCommands[cmd] && !highlightEditCommands[cmd] {
		return nil, fmt.Errorf("that is not something a plugin may do")
	}
	if highlightEditCommands[cmd] && !r.perms.Has(PermHighlightsEdit) {
		return nil, fmt.Errorf("that is not something a plugin may do")
	}
	if r.svc.Items == nil {
		return nil, fmt.Errorf("there is no library open")
	}
	out, err := r.svc.Items.Run(ctx, cmd, params)
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, err
	}
	return v, nil
}

// itemKind maps what a plugin says ("note", "sermon", "document", "highlight") to a kind.
func itemKind(s string) (string, error) {
	switch s {
	case "note", "sermon", "highlight":
		return s, nil
	case "document":
		return "sermon", nil // sermons, lessons and studies are all documents
	}
	return "", fmt.Errorf("%q is not a kind of item (use note, sermon or highlight)", s)
}

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	return m
}

func str(v any) string { s, _ := v.(string); return s }

func clampLimit(v any) int {
	n, _ := v.(float64)
	switch {
	case n < 1:
		return 100
	case n > maxItemList:
		return maxItemList
	}
	return int(n)
}

// itemsList is glossa.items.list.
func (r *Runtime) itemsList(ctx context.Context, kindName string, opts map[string]any) (any, error) {
	kind, err := itemKind(kindName)
	if err != nil {
		return nil, err
	}
	limit := clampLimit(opts["limit"])
	offset := 0
	if n, _ := opts["offset"].(float64); n >= 1 {
		offset = int(min(n, float64(maxItemReach-limit)))
	}
	if offset <= 0 {
		return r.listKind(ctx, kind, opts, limit)
	}
	// The commands have no offset: ask for everything up to the end of the page and cut the front off.
	list, err := r.listKind(ctx, kind, opts, offset+limit)
	if err != nil {
		return nil, err
	}
	return sliceFrom(list, offset, limit), nil
}

// listKind asks the command for the newest limit items of a kind.
func (r *Runtime) listKind(ctx context.Context, kind string, opts map[string]any, limit int) (any, error) {
	switch kind {
	case "note":
		p := map[string]any{"limit": limit}
		copyIf(p, "ref", opts["passage"])
		copyIf(p, "item_id", opts["bookId"])
		v, err := r.runItem(ctx, "note.list", p)
		if err != nil {
			return nil, err
		}
		return mapList(v, noteForPlugin), nil
	case "sermon":
		p := map[string]any{"limit": limit}
		copyIf(p, "ref", opts["passage"])
		copyIf(p, "query", opts["query"])
		copyIf(p, "kind", opts["docKind"])
		v, err := r.runItem(ctx, "document.list", p)
		if err != nil {
			return nil, err
		}
		return mapList(v, documentForPlugin), nil
	}
	p := map[string]any{"limit": limit}
	copyIf(p, "ref", opts["passage"])
	copyIf(p, "item_id", opts["bookId"])
	copyIf(p, "query", opts["query"])
	v, err := r.runItem(ctx, "highlight.list", p)
	if err != nil {
		return nil, err
	}
	notes := r.notesForBooks(ctx, v)
	return mapList(v, func(h map[string]any) map[string]any { return highlightForPlugin(h, notes) }), nil
}

func sliceFrom(list any, offset, limit int) any {
	items, _ := list.([]map[string]any)
	if offset >= len(items) {
		return []map[string]any{}
	}
	items = items[offset:]
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

const maxBookList = 1000

// booksList is glossa.items.books: the library's books by title, with what is needed to tell one book from
// another and nothing more (its title, subtitle and authors). It reads the catalogue only, never a book's contents.
func (r *Runtime) booksList(ctx context.Context, opts map[string]any) (any, error) {
	p := map[string]any{"limit": maxBookList, "offset": 0}
	if n, _ := opts["limit"].(float64); n >= 1 && n < maxBookList {
		p["limit"] = int(n)
	}
	if n, _ := opts["offset"].(float64); n >= 1 {
		p["offset"] = int(n)
	}
	copyIf(p, "text", opts["query"])
	v, err := r.runItem(ctx, "library.items", p)
	if err != nil {
		return nil, err
	}
	list, _ := obj(v)["items"].([]any)
	out := []map[string]any{}
	for _, e := range list {
		b := obj(e)
		authors := []any{}
		if a, ok := b["authors"].([]any); ok {
			authors = a
		}
		out = append(out, map[string]any{"id": b["id"], "kind": "book", "title": str(b["title"]), "subtitle": str(b["subtitle"]), "authors": authors})
	}
	return out, nil
}

// notesForBooks reads the notes of the books the highlights are in, by book id, so each highlight carries its notes.
func (r *Runtime) notesForBooks(ctx context.Context, highlights any) map[string][]map[string]any {
	out := map[string][]map[string]any{}
	books := []string{}
	seen := map[string]bool{}
	list, _ := highlights.([]any)
	for _, h := range list {
		if id := str(obj(h)["item_id"]); id != "" && !seen[id] && len(books) < 20 {
			seen[id] = true
			books = append(books, id)
		}
	}
	for _, id := range books {
		v, err := r.runItem(ctx, "note.list", map[string]any{"item_id": id, "limit": maxItemList})
		if err != nil {
			continue
		}
		for _, n := range mapList(v, noteForPlugin) {
			out[id] = append(out[id], n)
		}
	}
	return out
}

func copyIf(p map[string]any, key string, v any) {
	if s, ok := v.(string); ok && s != "" {
		p[key] = s
	}
}

func mapList(v any, conv func(map[string]any) map[string]any) []map[string]any {
	out := []map[string]any{}
	list, _ := v.([]any)
	for _, e := range list {
		out = append(out, conv(obj(e)))
	}
	return out
}

// itemsGet is glossa.items.get. An item in the bin is not handed over.
func (r *Runtime) itemsGet(ctx context.Context, kindName, id string) (any, error) {
	kind, err := itemKind(kindName)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "note":
		v, err := r.runItem(ctx, "note.get", map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		if n := obj(v); n["deleted_at"] != nil {
			return nil, fmt.Errorf("that note is in the bin")
		}
		return noteForPlugin(obj(v)), nil
	case "sermon":
		v, err := r.runItem(ctx, "document.get", map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		if d := obj(v); d["deleted_at"] != nil {
			return nil, fmt.Errorf("that document is in the bin")
		}
		return documentForPlugin(obj(v)), nil
	}
	list, err := r.itemsList(ctx, "highlight", map[string]any{"limit": float64(maxItemList)})
	if err != nil {
		return nil, err
	}
	for _, h := range list.([]map[string]any) {
		if h["id"] == id {
			return h, nil
		}
	}
	return nil, fmt.Errorf("no highlight %s", id)
}

// The fields a plugin may set, by the name it uses and the name the command uses.
var (
	noteFields     = map[string]string{"title": "title", "body": "body", "tags": "tags"}
	noteCreateOnly = map[string]string{"passage": "ref", "folderId": "folder_id", "bookId": "item_id"}
	docFields      = map[string]string{"title": "title", "body": "body", "docKind": "kind", "passage": "passage", "passages": "passages", "preachedOn": "preached_on", "theme": "theme"}
	docCreateOnly  = map[string]string{"folderId": "folder_id"}
)

// pickFields turns what the plugin gave into command parameters, refusing a field it may not set.
func pickFields(in map[string]any, allowed ...map[string]string) (map[string]any, error) {
	out := map[string]any{}
	for k, v := range in {
		name := ""
		for _, a := range allowed {
			if n, ok := a[k]; ok {
				name = n
			}
		}
		if name == "" {
			return nil, fmt.Errorf("%q is not a field a plugin can set", k)
		}
		if s, ok := v.(string); ok && len(s) > maxBodySize {
			return nil, fmt.Errorf("%q is too long", k)
		}
		out[name] = v
	}
	return out, nil
}

// itemsCreate is glossa.items.create: a note or a sermon (a document).
func (r *Runtime) itemsCreate(ctx context.Context, kindName string, fields map[string]any) (any, error) {
	kind, err := itemKind(kindName)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "note":
		p, err := pickFields(fields, noteFields, noteCreateOnly)
		if err != nil {
			return nil, err
		}
		if p["item_id"] != nil {
			p["locator"] = map[string]any{"section": 1} // a note on a book as a whole: the first section, where the book's notes panel lists it
		}
		v, err := r.runItem(ctx, "note.create", p)
		if err != nil {
			return nil, err
		}
		return noteForPlugin(obj(v)), nil
	case "sermon":
		p, err := pickFields(fields, docFields, docCreateOnly)
		if err != nil {
			return nil, err
		}
		v, err := r.runItem(ctx, "document.create", p)
		if err != nil {
			return nil, err
		}
		return documentForPlugin(obj(v)), nil
	}
	return nil, fmt.Errorf("a plugin can't create highlights")
}

// itemsUpdate is glossa.items.update. It reads the item first, so nothing in the bin is changed.
func (r *Runtime) itemsUpdate(ctx context.Context, kindName, id string, fields map[string]any) (any, error) {
	kind, err := itemKind(kindName)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "note":
		// A note's passage is changed by moving it; the other fields are an update.
		passage, hasPassage := fields["passage"]
		rest := map[string]any{}
		for k, v := range fields {
			if k != "passage" {
				rest[k] = v
			}
		}
		p, err := pickFields(rest, noteFields)
		if err != nil {
			return nil, err
		}
		if _, err := r.itemsGet(ctx, "note", id); err != nil {
			return nil, err
		}
		p["id"] = id
		v, err := r.runItem(ctx, "note.update", p)
		if err != nil {
			return nil, err
		}
		if hasPassage {
			mv := map[string]any{"id": id, "free": true}
			if s, _ := passage.(string); strings.TrimSpace(s) != "" {
				mv = map[string]any{"id": id, "ref": s}
			}
			if v, err = r.runItem(ctx, "note.move", mv); err != nil {
				return nil, err
			}
		}
		return noteForPlugin(obj(v)), nil
	case "sermon":
		p, err := pickFields(fields, docFields)
		if err != nil {
			return nil, err
		}
		if _, err := r.itemsGet(ctx, "sermon", id); err != nil {
			return nil, err
		}
		p["id"] = id
		v, err := r.runItem(ctx, "document.update", p)
		if err != nil {
			return nil, err
		}
		return documentForPlugin(obj(v)), nil
	}
	return nil, fmt.Errorf("a plugin can't change highlights")
}

// plain trims what an error says down to a sentence the person can read.
func plain(err error) error {
	msg := err.Error()
	if i := strings.Index(msg, ": "); i > 0 && i < 20 && !strings.Contains(msg[:i], " ") {
		msg = msg[i+2:] // "bad_params: note.update: ..." style prefixes
	}
	return fmt.Errorf("%s", msg)
}
