package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command/core"
)

func good() Manifest {
	return Manifest{ID: "demo-tool", Name: "Demo tool", Version: "1.0.0", Author: "Someone", Licence: "MIT", MinGlossa: "0.7.0",
		APIVersion: 1, Kind: KindTool, Main: "main.js", Permissions: []string{"items.read"}}
}

func has(problems []string, sub string) bool {
	for _, p := range problems {
		if strings.Contains(p, sub) {
			return true
		}
	}
	return false
}

// writeDir makes a plugin folder in a temporary directory.
func writeDir(t *testing.T, m Manifest, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	files["plugin.json"] = string(b)
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// setVersion pretends to be that Glossa version until the returned function is called.
func setVersion(v string) func() {
	old := core.Version
	core.Version = v
	return func() { core.Version = old }
}

func TestAGoodManifestHasNoProblems(t *testing.T) {
	if p := good().Validate(CheckOptions{}); len(p) != 0 {
		t.Fatal(p)
	}
}

func TestManifestProblems(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Manifest)
		want string
	}{
		{"no id", func(m *Manifest) { m.ID = "" }, "no id"},
		{"upper case id", func(m *Manifest) { m.ID = "Demo" }, "not allowed"},
		{"underscore id", func(m *Manifest) { m.ID = "my_plugin" }, "not allowed"},
		{"double dash id", func(m *Manifest) { m.ID = "a--b" }, "not allowed"},
		{"built-in id", func(m *Manifest) { m.ID = "readwise" }, "comes with Glossa"},
		{"unknown kind", func(m *Manifest) { m.Kind = "widget" }, "not one Glossa knows"},
		{"no kind", func(m *Manifest) { m.Kind = "" }, "no kind"},
		{"bad version", func(m *Manifest) { m.Version = "1.0" }, "version number"},
		{"bad licence", func(m *Manifest) { m.Licence = "my own terms!" }, "SPDX"},
		{"unknown permission", func(m *Manifest) { m.Permissions = []string{"files.all"} }, "not a permission Glossa knows"},
		{"net with scheme", func(m *Manifest) { m.Permissions = []string{"net:https://x.com"} }, "exact host"},
		{"net with wildcard", func(m *Manifest) { m.Permissions = []string{"net:*.example.com"} }, "exact host"},
		{"net with an address", func(m *Manifest) { m.Permissions = []string{"net:10.0.0.1"} }, "exact host"},
		{"loopback port", func(m *Manifest) { m.Permissions = []string{"net:loopback:99999"} }, "port"},
		{"cite with a core prefix as its id", func(m *Manifest) { m.ID = "lib"; m.Permissions = []string{"cite"} }, "already used for Glossa's own sources"},
		{"cite with another core prefix", func(m *Manifest) { m.ID = "manual"; m.Permissions = []string{"cite"} }, "already used for Glossa's own sources"},
		{"repeated permission", func(m *Manifest) { m.Permissions = []string{"items.read", "items.read"} }, "twice"},
		{"links without a scope", func(m *Manifest) { m.Permissions = []string{"links"} }, "device"},
		{"scope without links", func(m *Manifest) { m.Links = "device" }, "does not ask for the links permission"},
		{"api version", func(m *Manifest) { m.APIVersion = 2 }, "plugin API 2"},
		{"no main", func(m *Manifest) { m.Main = "" }, "needs a main file"},
		{"main outside", func(m *Manifest) { m.Main = "../x.js" }, "not allowed"},
		{"theme with code", func(m *Manifest) { m.Kind = KindTheme; m.Theme = "t.css"; m.Permissions = nil }, "no code"},
		{"menu in the wrong place", func(m *Manifest) {
			m.Menus = []Menu{{ID: "go", Label: "Go", Where: []string{"toolbar"}}}
		}, "not a place"},
		{"menu label with code", func(m *Manifest) {
			m.Menus = []Menu{{ID: "go", Label: "send_to_x()", Where: []string{"note"}}}
		}, "plain words"},
		{"field needs a permission", func(m *Manifest) {
			m.Settings = &Card{Fields: []Field{{ID: "k", Type: "secret", Label: "Key"}}}
		}, "secret permission"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := good()
			c.edit(&m)
			if p := m.Validate(CheckOptions{}); !has(p, c.want) {
				t.Fatalf("want a problem with %q, got %v", c.want, p)
			}
		})
	}
}

func TestABuiltInMayUseABuiltInID(t *testing.T) {
	m := good()
	m.ID = "readwise"
	if p := m.Validate(CheckOptions{BuiltIn: true}); len(p) != 0 {
		t.Fatal(p)
	}
}

func TestMinGlossaAboveTheRunningVersionIsRefused(t *testing.T) {
	defer setVersion("0.7.0")()
	m := good()
	m.MinGlossa = "0.8.0"
	if p := m.Validate(CheckOptions{}); !has(p, "needs Glossa 0.8.0 or newer") {
		t.Fatal(p)
	}
	m.MinGlossa = "0.7.0"
	if p := m.Validate(CheckOptions{}); len(p) != 0 {
		t.Fatal(p)
	}
}

func TestPermissionsAreParsed(t *testing.T) {
	p, err := NewPerms([]string{"items.read", "net:api.readwise.io", "net:loopback:31009", "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if !p.Has("items.read") || p.Has("items.write") || !p.Hosts["api.readwise.io"] || !p.Ports[31009] || p.Hosts["readwise.io"] {
		t.Fatalf("%+v", p)
	}
}

func TestPermissionsInPlainWords(t *testing.T) {
	got := DescribePerms([]string{"items.write", "net:api.readwise.io", "net:loopback:31009"})
	want := []string{"Read and change your notes and sermons. It can't delete anything.", "Talk to api.readwise.io.", "Talk to a program on this computer (port 31009)."}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %q", i, got[i])
		}
	}
}

func TestCheckReadsAFolder(t *testing.T) {
	dir := writeDir(t, good(), map[string]string{"main.js": `glossa.register({ ready() { return true; } });`})
	r := Check(dir)
	if !r.OK() || r.Manifest.ID != "demo-tool" || len(r.Permissions) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestCheckFindsProblemsInPlainWords(t *testing.T) {
	if r := Check(t.TempDir()); !has(r.Problems, "no plugin.json") {
		t.Fatal(r.Problems)
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(`{nope`), 0o644)
	if r := Check(dir); !has(r.Problems, "not valid") {
		t.Fatal(r.Problems)
	}
	if r := Check(writeDir(t, good(), map[string]string{})); !has(r.Problems, "main.js is missing") {
		t.Fatal(r.Problems)
	}
	if r := Check(writeDir(t, good(), map[string]string{"main.js": `this is not javascript (`})); !has(r.Problems, "did not load") {
		t.Fatal(r.Problems)
	}
	if r := Check(writeDir(t, good(), map[string]string{"main.js": `throw new Error("nope")`})); !has(r.Problems, "nope") {
		t.Fatal(r.Problems)
	}
	big := "// " + strings.Repeat("x", MaxCodeBytes+10)
	if r := Check(writeDir(t, good(), map[string]string{"main.js": big})); !has(r.Problems, "bigger than") {
		t.Fatal(r.Problems)
	}
}

func TestCheckStopsCodeThatNeverEndsWhileLoading(t *testing.T) {
	r := Check(writeDir(t, good(), map[string]string{"main.js": `while (true) {}`}))
	if !has(r.Problems, "took too long") {
		t.Fatal(r.Problems)
	}
}
