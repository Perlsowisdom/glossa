package document

import (
	"path/filepath"
	"strings"
	"testing"
)

func (e *env) templates(kind string) map[string]Template {
	e.t.Helper()
	var list []Template
	e.must("template.list", map[string]any{"kind": kind}, &list)
	out := map[string]Template{}
	for _, t := range list {
		if t.Kind != kind {
			e.t.Errorf("%s listed under %s", t.Kind, kind)
		}
		out[t.ID] = t
	}
	return out
}

func TestTemplateMadeChangedDeletedRestored(t *testing.T) {
	e := setup(t)
	var made Template
	e.must("template.save", map[string]any{"kind": "sermon", "name": " Mine ", "body": "# One\n\n![a map](picture:abc)\n"}, &made)
	if made.Name != "Mine" || strings.Contains(made.Body, "picture:") || !strings.Contains(made.Body, "# One") {
		t.Fatalf("made = %+v", made)
	}
	if _, ok := e.templates("note")[made.ID]; ok {
		t.Fatal("a sermon template is offered for notes")
	}
	// Its kind stays when it is changed.
	e.must("template.save", map[string]any{"id": made.ID, "kind": "note", "name": "Mine", "body": "# Two\n"}, nil)
	if got := e.templates("sermon")[made.ID]; got.Body != "# Two\n" {
		t.Fatalf("changed = %+v", got)
	}
	e.must("template.delete", map[string]any{"id": made.ID}, nil)
	if _, ok := e.templates("sermon")[made.ID]; ok {
		t.Fatal("still listed after deleting")
	}
	if c := code(e.run("template.save", map[string]any{"id": made.ID, "name": "x"}, nil)); c != "not_found" {
		t.Errorf("changing a deleted template: %q", c)
	}
	e.must("template.restore", map[string]any{"id": made.ID}, nil)
	if got := e.templates("sermon")[made.ID]; got.Body != "# Two\n" {
		t.Fatalf("restored = %+v", got)
	}
}

func TestNoTemplatesShipped(t *testing.T) {
	e := setup(t)
	var list []Template
	e.must("template.list", map[string]any{}, &list)
	if len(list) != 0 {
		t.Fatalf("a new library has templates: %+v", list)
	}
}

func TestTemplateSharedAsAFile(t *testing.T) {
	e := setup(t)
	var made, got Template
	e.must("template.save", map[string]any{"kind": "note", "name": "Week: 1/2", "body": "# Ask\n"}, &made)
	var out TemplateExportResult
	e.must("template.export", map[string]any{"id": made.ID, "path": filepath.Join(t.TempDir(), "shared")}, &out)
	if out.FileName != "Week 12.glossa-template" || !strings.HasSuffix(out.Path, "shared.glossa-template") {
		t.Fatalf("exported = %+v", out)
	}
	// Someone else's library takes it in as their own.
	other := setup(t)
	other.must("template.import", map[string]any{"path": out.Path}, &got)
	if got.ID == made.ID || got.Kind != "note" || got.Name != made.Name || got.Body != made.Body {
		t.Fatalf("imported = %+v", got)
	}
	for name, data := range map[string]string{
		"not json": "hello", "another format": `{"format":"x","version":1,"kind":"note","name":"a"}`,
		"a newer version": `{"format":"glossa-template","version":2,"kind":"note","name":"a"}`,
		"no kind":         `{"format":"glossa-template","version":1,"name":"a"}`,
	} {
		if c := code(other.run("template.import", map[string]any{"data": data}, nil)); c != "bad_params" {
			t.Errorf("%s: %q", name, c)
		}
	}
}

func TestTemplateRefusals(t *testing.T) {
	e := setup(t)
	for name, p := range map[string]map[string]any{
		"no name": {"kind": "note", "name": " "}, "no kind": {"name": "x"}, "unknown kind": {"kind": "poem", "name": "x"},
	} {
		if c := code(e.run("template.save", p, nil)); c != "bad_params" {
			t.Errorf("%s: %q", name, c)
		}
	}
	for _, id := range []string{"template.delete", "template.restore"} {
		if c := code(e.run(id, map[string]any{"id": "nope"}, nil)); c != "not_found" {
			t.Errorf("%s of an unknown template: %q", id, c)
		}
	}
}
