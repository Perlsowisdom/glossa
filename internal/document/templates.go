package document

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// A template is text a new sermon or note can start from. Each is one setting ("template.<id>"), so it is logged and synced
// like any other. A starter Glossa ships is not stored until it is changed or deleted; then its setting takes its place.
const templatePrefix = "template."

type Template struct {
	ID      string `json:"id"`
	Kind    string `json:"kind" desc:"sermon (also lessons and studies) or note"`
	Name    string `json:"name"`
	Body    string `json:"body" desc:"The text it starts with, in Markdown"`
	Starter bool   `json:"starter,omitempty" desc:"Came with Glossa and has not been changed"`
}

type storedTemplate struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Body    string `json:"body"`
	Deleted bool   `json:"deleted,omitempty"`
}

var starters = []Template{
	{ID: "starter-points", Kind: "sermon", Name: "Three points", Starter: true,
		Body: "# Introduction\n\n# First point\n\n# Second point\n\n# Third point\n\n# Conclusion\n"},
	{ID: "starter-text", Kind: "sermon", Name: "Through the text", Starter: true,
		Body: "# Opening\n\n# The setting\n\n# What the text says\n\n# What it means for us\n\n# Closing\n"},
	{ID: "starter-passage", Kind: "note", Name: "Passage notes", Starter: true,
		Body: "# What it says\n\n# What it means\n\n# What to do\n\n# Questions\n"},
}

func starter(id string) (Template, bool) {
	for _, t := range starters {
		if t.ID == id {
			return t, true
		}
	}
	return Template{}, false
}

// A picture is kept only while a note or sermon uses it, so a template cannot hold one.
var templatePicture = regexp.MustCompile(`!\[[^\]]*\]\(picture:[^)]*\)`)

func templateCommands() []command.Command {
	return []command.Command{
		command.Define("template.list", "List the templates a new sermon or note can start from. To use one, give its body to document.create or note.create.", false, templateList),
		command.Define("template.save", "Make a template, or change the one with this id. Pictures are left out.", true, templateSave),
		command.Define("template.delete", "Delete a template. template.restore brings it back.", true, templateDelete),
		command.Define("template.restore", "Bring back a deleted template.", true, templateRestore),
	}
}

type TemplateListParams struct {
	Kind string `json:"kind,omitempty" enum:"sermon,note" desc:"Only templates of this kind"`
}

func templateList(ctx context.Context, env *command.Env, p TemplateListParams) ([]Template, error) {
	if p.Kind != "" && !templateKind(p.Kind) {
		return nil, badTemplateKind()
	}
	rows, err := env.Store.Query(ctx, `SELECT key, value_json FROM settings WHERE substr(key, 1, ?) = ?`, len(templatePrefix), templatePrefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, stored := []Template{}, map[string]bool{}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		id := strings.TrimPrefix(key, templatePrefix)
		stored[id] = true
		var t storedTemplate
		if json.Unmarshal([]byte(raw), &t) != nil || t.Deleted {
			continue
		}
		out = append(out, Template{ID: id, Kind: t.Kind, Name: t.Name, Body: t.Body})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		return a < b || a == b && out[i].ID < out[j].ID
	})
	for _, t := range starters {
		if !stored[t.ID] {
			out = append(out, t)
		}
	}
	if p.Kind == "" {
		return out, nil
	}
	some := []Template{}
	for _, t := range out {
		if t.Kind == p.Kind {
			some = append(some, t)
		}
	}
	return some, nil
}

func templateKind(k string) bool { return k == "sermon" || k == "note" }

func badTemplateKind() error {
	return command.Errorf("bad_params", "a template's kind is sermon or note")
}

type TemplateSaveParams struct {
	ID   string `json:"id,omitempty" desc:"The template to change; leave out to make a new one"`
	Kind string `json:"kind,omitempty" enum:"sermon,note" desc:"What it is for; needed for a new one"`
	Name string `json:"name" required:"true" desc:"What to call it"`
	Body string `json:"body" desc:"The text it starts with, in Markdown"`
}

func templateSave(ctx context.Context, env *command.Env, p TemplateSaveParams) (Template, error) {
	name, err := cleanTitle(p.Name)
	if err != nil {
		return Template{}, err
	}
	if name == "" {
		return Template{}, command.Errorf("bad_params", "a template needs a name")
	}
	if len(p.Body) > maxBody {
		return Template{}, command.Errorf("bad_params", "the text is too long")
	}
	t := Template{ID: p.ID, Kind: p.Kind, Name: name, Body: templatePicture.ReplaceAllString(p.Body, "")}
	if t.ID == "" {
		if !templateKind(t.Kind) {
			return Template{}, badTemplateKind()
		}
		t.ID = store.NewID()
	}
	err = env.Store.Write(ctx, "template.save", func(tx *store.Tx) error {
		if p.ID != "" {
			cur, err := storedOrStarter(tx, p.ID)
			if err != nil {
				return err
			}
			if cur.Deleted {
				return noTemplate(p.ID)
			}
			t.Kind = cur.Kind
		}
		return putTemplate(tx, t.ID, storedTemplate{Kind: t.Kind, Name: t.Name, Body: t.Body})
	})
	if err != nil {
		return Template{}, err
	}
	return t, nil
}

func templateDelete(ctx context.Context, env *command.Env, p IDParams) (struct{}, error) {
	return struct{}{}, markTemplate(ctx, env, "template.delete", p.ID, true)
}

func templateRestore(ctx context.Context, env *command.Env, p IDParams) (struct{}, error) {
	return struct{}{}, markTemplate(ctx, env, "template.restore", p.ID, false)
}

func markTemplate(ctx context.Context, env *command.Env, name, id string, deleted bool) error {
	return env.Store.Write(ctx, name, func(tx *store.Tx) error {
		t, err := storedOrStarter(tx, id)
		if err != nil {
			return err
		}
		if t.Deleted == deleted {
			return noTemplate(id)
		}
		t.Deleted = deleted
		return putTemplate(tx, id, t)
	})
}

func noTemplate(id string) error { return command.Errorf("not_found", "no template %s", id) }

func storedOrStarter(tx *store.Tx, id string) (storedTemplate, error) {
	var t storedTemplate
	row, err := tx.Get("settings", store.Row{"key": templatePrefix + id})
	if errors.Is(err, store.ErrNotFound) {
		if s, ok := starter(id); ok {
			return storedTemplate{Kind: s.Kind, Name: s.Name, Body: s.Body}, nil
		}
		return t, noTemplate(id)
	}
	if err != nil {
		return t, err
	}
	raw, _ := row["value_json"].(string)
	return t, json.Unmarshal([]byte(raw), &t)
}

func putTemplate(tx *store.Tx, id string, t storedTemplate) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	key := store.Row{"key": templatePrefix + id}
	if _, err := tx.Get("settings", key); errors.Is(err, store.ErrNotFound) {
		return tx.Create("settings", store.Row{"key": templatePrefix + id, "value_json": string(raw)})
	} else if err != nil {
		return err
	}
	return tx.Update("settings", key, store.Row{"value_json": string(raw)})
}
