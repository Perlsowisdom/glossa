package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lintOf(t *testing.T, m Manifest, code string) []string {
	t.Helper()
	return Lint(m, code)
}

func TestLintNamesMissingHandlersAndInventedCalls(t *testing.T) {
	m := good()
	m.Menus = []Menu{{ID: "go", Label: "Go", Where: []string{"note"}}}
	m.Settings = &Card{Buttons: []Button{{ID: "b", Label: "B"}}}
	got := strings.Join(lintOf(t, m, `glossa.register({ ready() { return true; } });`), "\n")
	for _, want := range []string{`"menu" handler`, `"button" handler`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}
	code := `
// glossa.nothing.here is only a comment, and "glossa.com" only text
glossa.register({ async menu() { await glossa.items.lisst("note"); glossa.ui.notice("hi"); glossa.bogus(); glossa.log("x"); }, button() {} });`
	got = strings.Join(lintOf(t, m, code), "\n")
	if !strings.Contains(got, "glossa.items.lisst") || !strings.Contains(got, "glossa.bogus") || strings.Contains(got, "nothing") || strings.Contains(got, "glossa.com") || strings.Contains(got, "glossa.ui") || strings.Contains(got, "glossa.log") {
		t.Fatalf("%s", got)
	}
}

func TestLintLeavesTheShippedPluginsAlone(t *testing.T) {
	for _, m := range (&Manager{builtin: BuiltIn()}).builtins() {
		code, err := os.ReadFile(filepath.Join("builtin", m.ID, "main.js"))
		if err != nil {
			t.Fatal(err)
		}
		if got := Lint(m, string(code)); len(got) != 0 {
			t.Errorf("%s: %v", m.ID, got)
		}
	}
}
