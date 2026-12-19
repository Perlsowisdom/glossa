package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/appdir"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/mcp"
)

// coreReads are the assistant's tools that "glossa mcp" offers as core tools, in this order. They are
// the assistant's own, so they run through the same licence gate; the plugin-authoring tools are not
// among them.
var coreReads = []string{"search_library", "read_passage", "list_bibles", "read_book", "list_notes", "read_note",
	"list_sermons", "read_sermon", "list_highlights", "passage_report", "word_report", "look_up_word"}

// CoreMCPTools are the core tools of "glossa mcp": the assistant's twelve read-only tools, each running
// through d's gate, then the writes people do most (write_note and add_highlight).
func CoreMCPTools(d *Deps) []mcp.Custom {
	byName := map[string]mcp.Custom{}
	for _, c := range MCPTools(d) {
		byName[c.Name] = c
	}
	var out []mcp.Custom
	for _, n := range coreReads {
		if c, ok := byName[n]; ok {
			out = append(out, c)
		}
	}
	return append(out, writeNoteTool(d), addHighlightTool(d))
}

// CoreTools is CoreMCPTools for an MCP client, which is an online model: personal copies of books are
// withheld and quoting limits apply, as in "glossa mcp-assistant". GLOSSA_ASSISTANT_BIBLE names the Bible
// open in the Reader, if any.
func CoreTools(reg *command.Registry, env *command.Env) []mcp.Custom {
	return CoreMCPTools(&Deps{Run: RegistryRunner(reg, env), Gate: NewGate(false, RegistryRunner(reg, env), env), Bible: appdir.Getenv("GLOSSA_ASSISTANT_BIBLE")})
}

func writeNoteTool(d *Deps) mcp.Custom {
	return mcp.Custom{
		Name:        "write_note",
		Description: "Write a note: create one, or change one of the user's notes when you give its id. Changes the library.",
		Writes:      true,
		InputSchema: obj(map[string]any{
			"id":    str("The note to change; leave out to create a new note"),
			"title": str("The note's title"),
			"body":  str("The note's text, in Markdown"),
			"ref":   str("A passage to attach a new note to, e.g. \"John 3:16\"; not for changing a note"),
			"tags":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "The note's tags; when changing a note, its complete set"},
		}),
		Call: func(ctx context.Context, raw json.RawMessage) (string, bool) {
			a, err := args[struct {
				ID    string    `json:"id"`
				Title *string   `json:"title"`
				Body  *string   `json:"body"`
				Ref   string    `json:"ref"`
				Tags  *[]string `json:"tags"`
			}](raw)
			if err != nil {
				return "Error: " + err.Error(), true
			}
			p := map[string]any{}
			if a.Title != nil {
				p["title"] = *a.Title
			}
			if a.Body != nil {
				p["body"] = *a.Body
			}
			if a.Tags != nil {
				p["tags"] = *a.Tags
			}
			id := "note.create"
			if a.ID != "" {
				if a.Ref != "" {
					return "Error: a note's passage can't be changed here; leave ref out, or create a new note", true
				}
				id, p["id"] = "note.update", a.ID
			} else {
				if a.Body == nil || strings.TrimSpace(*a.Body) == "" {
					return "Error: a new note needs a body", true
				}
				if a.Ref != "" {
					p["ref"] = a.Ref
				}
			}
			var n struct {
				ID string `json:"id"`
			}
			if err := d.Run(ctx, id, p, &n); err != nil {
				return "Error: " + err.Error(), true
			}
			verb := "Created"
			if a.ID != "" {
				verb = "Updated"
			}
			return fmt.Sprintf("%s note %s.", verb, n.ID), false
		},
	}
}

func addHighlightTool(d *Deps) mcp.Custom {
	return mcp.Custom{
		Name:        "add_highlight",
		Description: "Highlight Bible verses for the user. Changes the library.",
		Writes:      true,
		InputSchema: obj(map[string]any{
			"ref":   str("The verses, e.g. \"John 3:16-17\""),
			"style": str("A colour: yellow (default), green, blue, pink, purple or orange; add -underline, -strikethrough or -outline for that mark in the colour"),
		}, "ref"),
		Call: func(ctx context.Context, raw json.RawMessage) (string, bool) {
			a, err := args[struct {
				Ref   string `json:"ref"`
				Style string `json:"style"`
			}](raw)
			if err != nil {
				return "Error: " + err.Error(), true
			}
			if strings.TrimSpace(a.Ref) == "" {
				return "Error: add_highlight needs a ref", true
			}
			p := map[string]any{"ref": a.Ref}
			if a.Style != "" {
				p["style"] = a.Style
			}
			var h struct {
				ID string `json:"id"`
			}
			if err := d.Run(ctx, "highlight.create", p, &h); err != nil {
				return "Error: " + err.Error(), true
			}
			return fmt.Sprintf("Highlighted %s (highlight %s).", a.Ref, h.ID), false
		},
	}
}
