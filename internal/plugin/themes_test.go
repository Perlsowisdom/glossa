package plugin

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func themeManifest() Manifest {
	return Manifest{ID: "blue-theme", Name: "Blue theme", Version: "1.0.0", Author: "Someone", Licence: "MIT", MinGlossa: "0.7.0",
		APIVersion: 1, Kind: KindTheme, Theme: "theme.css"}
}

func TestTokensMatchStyleCSSAndTheDoc(t *testing.T) {
	css, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "style.css"))
	if err != nil {
		t.Fatal(err)
	}
	// The first :root block holds every token.
	s := string(css)
	start := strings.Index(s, ":root {")
	end := strings.Index(s[start:], "\n}\n")
	block := s[start : start+end]
	re := regexp.MustCompile(`(--[a-z0-9-]+):`)
	var fromCSS []string
	for _, m := range re.FindAllStringSubmatch(block, -1) {
		fromCSS = append(fromCSS, m[1])
	}
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "themes.md"))
	if err != nil {
		t.Fatal(err)
	}
	var fromDoc []string
	for _, m := range regexp.MustCompile("(?m)^\\| `(--[a-z0-9-]+)` \\|").FindAllStringSubmatch(string(doc), -1) {
		fromDoc = append(fromDoc, m[1])
	}
	sets := map[string][]string{"style.css": fromCSS, "docs/themes.md": fromDoc, "ThemeTokens": ThemeTokens}
	norm := func(l []string) string {
		c := append([]string(nil), l...)
		sort.Strings(c)
		return strings.Join(c, " ")
	}
	for name, l := range sets {
		if norm(l) != norm(fromCSS) {
			t.Errorf("%s differs from style.css:\n%s\n%s", name, norm(l), norm(fromCSS))
		}
	}
	// The dark blocks set only tokens in the list too.
	for _, m := range re.FindAllStringSubmatch(s[:strings.Index(s, "* { box-sizing")], -1) {
		if !isToken(m[1]) {
			t.Errorf("style.css sets %s in a theme block, but a theme may not", m[1])
		}
	}
}

func TestAThemeKeepsOnlyTokens(t *testing.T) {
	css := `
@import url("https://example.com/other.css");
:root { --bg: #f4f8fb; --accent: #1d5c8a; background: red; --reading: Georgia, serif; color-scheme: light; }
:root[data-theme='dark'] { --bg: #0e1a24; --panel: url(https://evil.example/x.png); --fg: expression(alert(1)); }
.evil, body { --bg: #000; display: none; }
@media (prefers-color-scheme: dark) { :root:not([data-theme="light"]) { --bg: #101820; } .x { --bg: red; } }
@media (min-width: 10px) { :root { --bg: blue; } }
@media (prefers-contrast: more) { :root { --line: #000; } }
@keyframes spin { from { --bg: red; } }
@font-face { font-family: "Bundled"; src: url("fonts/Bundled.woff2") format("woff2"); font-weight: 400; }
@font-face { font-family: "Remote"; src: url("https://evil.example/f.woff2"); }
@font-face { font-family: "Data"; src: url("data:font/woff2;base64,AAAA"); }
`
	out, dropped := FilterTheme(css, func(rel string) bool { return rel == "fonts/Bundled.woff2" })
	for _, want := range []string{"--bg: #f4f8fb;", "--accent: #1d5c8a;", "--reading: Georgia, serif;", "color-scheme: light;", "--bg: #0e1a24;", "--bg: #101820;",
		"@media (prefers-contrast: more)", "--line: #000;", `font-family: "Bundled"`, `url("fonts/Bundled.woff2") format("woff2")`, `:root[data-theme="dark"]`} {
		if !strings.Contains(out, want) {
			t.Errorf("lost %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"@import", "url(https", "evil", "expression", "background", "display", "blue", "keyframes", "min-width", "Remote", "Data", "--panel", "--fg", "red"} {
		if strings.Contains(out, bad) {
			t.Errorf("kept %q:\n%s", bad, out)
		}
	}
	text := strings.Join(dropped, "\n")
	for _, want := range []string{"@import", ".evil", "background", "--panel", "--fg", "@media (min-width: 10px)", "@keyframes", "font file https://evil.example/f.woff2", "font file data:font/woff2"} {
		if !strings.Contains(text, want) {
			t.Errorf("did not say it dropped %q:\n%s", want, text)
		}
	}
}

func TestAThemeWithNoFontsDropsEveryFontFile(t *testing.T) {
	out, dropped := FilterTheme(`@font-face { font-family: X; src: url(a.woff2); } :root { --bg: #fff; }`, nil)
	if strings.Contains(out, "font-face") || len(dropped) == 0 {
		t.Fatal(out, dropped)
	}
	// A path that leaves the folder is not a bundled font.
	out, _ = FilterTheme(`@font-face { font-family: X; src: url(../a.woff2); }`, func(string) bool { return true })
	if strings.Contains(out, "font-face") {
		t.Fatal(out)
	}
}

func TestACommentOrStringCannotHideARule(t *testing.T) {
	out, _ := FilterTheme(`/* } */ :root { --bg: #fff; /* --fg: red; */ } .x { --bg: "}" ; } body { color: red }`, nil)
	if strings.Contains(out, "body") || strings.Contains(out, "color: red") || strings.Contains(out, "--fg") || !strings.Contains(out, "--bg: #fff;") {
		t.Fatal(out)
	}
}

func TestCheckATheme(t *testing.T) {
	dir := writeDir(t, themeManifest(), map[string]string{
		"theme.css":     `:root { --bg: #eef; background: red; } .x { --fg: red; } @font-face { font-family: "Bundled"; src: url("fonts/b.woff2"); }`,
		"fonts/b.woff2": "not really a font",
	})
	r := Check(dir)
	if !r.OK() || !strings.Contains(r.Theme, "--bg: #eef;") || len(r.Dropped) != 2 {
		t.Fatalf("%+v", r)
	}
	// A theme that sets nothing is a problem.
	dir = writeDir(t, themeManifest(), map[string]string{"theme.css": `body { color: red }`})
	if r := Check(dir); !has(r.Problems, "none of Glossa's design tokens") {
		t.Fatal(r.Problems)
	}
	// A missing stylesheet.
	if r := Check(writeDir(t, themeManifest(), map[string]string{})); !has(r.Problems, "theme.css is missing") {
		t.Fatal(r.Problems)
	}
}

func TestInstalledThemesAreListedWithTheirFontsInlined(t *testing.T) {
	g := newMgr(t, nil)
	dir := writeDir(t, themeManifest(), map[string]string{
		"theme.css":     `:root { --bg: #eef; } @font-face { font-family: "Bundled"; src: url("fonts/b.woff2"); }`,
		"fonts/b.woff2": "FONT",
	})
	var info Info
	if err := g.run(t, "plugin.install", InstallParams{Path: dir, Approved: true}, &info); err != nil {
		t.Fatal(err)
	}
	if !info.Enabled || info.Kind != KindTheme {
		t.Fatalf("a theme is offered once installed: %+v", info)
	}
	out, err := g.m.themes(nil, g.env, struct{}{})
	if err != nil || len(out.Themes) != 1 || out.Themes[0].ID != "blue-theme" {
		t.Fatal(out, err)
	}
	css := out.Themes[0].CSS
	if !strings.Contains(css, "data:font/woff2;base64,") || strings.Contains(css, "fonts/b.woff2") {
		t.Fatal(css)
	}
	g.run(t, "plugin.disable", IDParams{ID: "blue-theme"}, nil)
	if out, _ := g.m.themes(nil, g.env, struct{}{}); len(out.Themes) != 0 {
		t.Fatal("a theme that is off is offered")
	}
}
