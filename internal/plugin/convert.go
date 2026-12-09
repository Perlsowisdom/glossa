package plugin

import "github.com/Perlsowisdom/glossa/internal/annotations"

// What a plugin sees of an item is a plain shape, not the command's own: camelCase names, and only what a
// connection needs. These converters are the one place that shape is made.

func refDisplay(v any) string {
	if m, ok := v.(map[string]any); ok {
		return str(m["display"])
	}
	return ""
}

func tagsOf(v any) []any {
	if t, ok := v.([]any); ok {
		return t
	}
	return []any{}
}

func noteForPlugin(n map[string]any) map[string]any {
	return map[string]any{
		"id": n["id"], "kind": "note", "title": str(n["title"]), "body": str(n["body"]), "tags": tagsOf(n["tags"]),
		"passage": refDisplay(n["ref"]), "bookId": str(n["item_id"]), "bookTitle": str(n["item_title"]), "location": n["locator"], "folderId": str(n["folder_id"]),
		"createdAt": n["created_at"], "updatedAt": n["updated_at"],
	}
}

func documentForPlugin(d map[string]any) map[string]any {
	passages := []any{}
	if list, ok := d["passages"].([]any); ok {
		for _, p := range list {
			passages = append(passages, refDisplay(p))
		}
	}
	return map[string]any{
		"id": d["id"], "kind": "sermon", "docKind": str(d["kind"]), "title": str(d["title"]), "body": str(d["body"]), "tags": tagsOf(d["tags"]),
		"passage": refDisplay(d["passage"]), "passages": passages, "preachedOn": str(d["preached_on"]), "theme": str(d["theme"]),
		"folderId": str(d["folder_id"]), "createdAt": d["created_at"], "updatedAt": d["updated_at"],
	}
}

// highlightForPlugin is the one place a highlight is turned into the plain shape. The Readium
// annotation shape (ADR 0018) is glossa.items.annotations; this plain shape stays so that plugins written before it keep working.
func highlightForPlugin(h map[string]any, notesByBook map[string][]map[string]any) map[string]any {
	out := map[string]any{
		"id": h["id"], "kind": "highlight", "text": str(h["text"]), "passage": str(h["ref"]), "style": str(h["style"]),
		"bookId": str(h["item_id"]), "bookTitle": str(h["item_title"]), "createdAt": h["created_at"], "location": h["locator"],
	}
	// The id the highlight has in the Readium set items.annotations gives (the one it came with, else the one Glossa makes for it).
	if a := str(h["annotation_id"]); a != "" {
		out["annotationId"] = a
	} else if id := str(h["id"]); id != "" {
		out["annotationId"] = annotations.NewID(id)
	}
	if u, ok := h["updated_at"]; ok {
		out["updatedAt"] = u
	}
	if n := str(h["note"]); n != "" {
		out["importedNote"] = n
	}
	if t, ok := h["tags"]; ok {
		out["tags"] = t
	}
	notes := []map[string]any{}
	loc := obj(h["locator"])
	for _, n := range notesByBook[str(h["item_id"])] {
		// A note belongs to a highlight when it sits at the same place in the book.
		if nl := obj(n["location"]); nl["section"] != nil && nl["section"] == loc["section"] && nl["para"] == loc["para"] {
			notes = append(notes, n)
		}
	}
	out["notes"] = notes
	return out
}
