package assistant

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/docs"
	"github.com/Perlsowisdom/glossa/internal/plugin"
)

func exampleFiles(t *testing.T, dir string, names ...string) []DraftFile {
	t.Helper()
	var out []DraftFile
	for _, n := range names {
		b, err := authoringFS.ReadFile("authoring/" + dir + "/" + n)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, DraftFile{Path: n, Content: string(b)})
	}
	return out
}

func problems(t *testing.T, files []DraftFile) string {
	t.Helper()
	c, err := CheckDraft(files)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(c.Problems, "\n")
}

func TestTheGuideLoadsOnlyWhenAskedAndStaysSmall(t *testing.T) {
	// An ordinary chat carries a short system prompt and no guide.
	var bodies []string
	g := newRig(t, func(body map[string]any) step {
		b, _ := json.Marshal(body)
		bodies = append(bodies, string(b))
		return step{text: []string{"Fine."}}
	})
	g.setUp("openai")
	g.must("assistant.chat", map[string]any{"message": "Who wrote Romans?"}, nil)
	for _, b := range bodies {
		if strings.Contains(b, "glossa.register") || strings.Contains(b, "design tokens a theme") {
			t.Fatal("an ordinary chat carries the authoring guide")
		}
	}
	for _, kind := range []string{"plugin", "theme"} {
		guide, err := Guide(kind)
		if err != nil {
			t.Fatal(err)
		}
		if len(guide) > MaxGuideBytes {
			t.Errorf("the %s guide is %d KB; keep it under %d KB (trim the examples first)", kind, len(guide)>>10, MaxGuideBytes>>10)
		}
		t.Logf("%s guide: %d bytes", kind, len(guide))
	}
	if _, err := Guide("other"); err == nil {
		t.Fatal("an unknown kind was accepted")
	}
}

func TestTheGuideListsWhatTheHostAccepts(t *testing.T) {
	guide, _ := Guide("plugin")
	for _, p := range []string{plugin.PermItemsRead, plugin.PermItemsWrite, plugin.PermLinks, plugin.PermFolder, plugin.PermSecret, plugin.PermSettings, plugin.PermSync, plugin.PermLoopbackAsk} {
		if !strings.Contains(guide, "`"+p+"`") || !strings.Contains(guide, plugin.DescribePerm(p)) {
			t.Errorf("the guide leaves out %s", p)
		}
	}
	if strings.Contains(guide, "## A sync plugin") || !strings.Contains(guide, "PluginHandlers") {
		t.Error("the guide holds the wrong parts of plugins.md and glossa.d.ts")
	}
	theme, _ := Guide("theme")
	for _, tok := range plugin.ThemeTokens {
		if !strings.Contains(theme, "`"+tok+"`") {
			t.Errorf("the theme guide leaves out %s", tok)
		}
	}
}

func TestTheExamplesInTheGuidePassTheCheck(t *testing.T) {
	for dir, names := range map[string][]string{"example-tool": {"plugin.json", "main.js"}, "example-theme": {"plugin.json", "theme.css"}} {
		if p := problems(t, exampleFiles(t, dir, names...)); p != "" {
			t.Errorf("%s: %s", dir, p)
		}
	}
}

func TestTheCheckFindsWhatInstallingWouldRefuse(t *testing.T) {
	tool := func(edit func(string) string, code string) []DraftFile {
		f := exampleFiles(t, "example-tool", "plugin.json", "main.js")
		f[0].Content = edit(f[0].Content)
		if code != "" {
			f[1].Content = code
		}
		return f
	}
	same := func(s string) string { return s }
	theme := func(css string) []DraftFile {
		f := exampleFiles(t, "example-theme", "plugin.json", "theme.css")
		f[1].Content = css
		return f
	}
	for name, c := range map[string]struct {
		files []DraftFile
		want  string
	}{
		"a bad manifest":     {tool(func(s string) string { return strings.Replace(s, `"id": "word-count"`, `"id": "Word Count"`, 1) }, ""), "id"},
		"a permission typo":  {tool(func(s string) string { return strings.Replace(s, "items.read", "items.reed", 1) }, ""), "items.reed"},
		"a syntax error":     {tool(same, "glossa.register({ menu( { }"), "did not load"},
		"a missing handler":  {tool(same, `glossa.register({ ready() { return true; } });`), `"menu" handler`},
		"an unknown call":    {tool(same, `glossa.register({ async menu() { await glossa.items.fetchAll("note"); } });`), "glossa.items.fetchAll"},
		"an import":          {theme("@import url(\"https://example.com/a.css\");\n:root { --bg: #fff; }"), "leave out"},
		"a remote url":       {theme(":root { --bg: url(\"https://example.com/a.png\"); --fg: #000; }"), "leave out"},
		"a script in a rule": {theme(":root { --bg: #fff; background: expression(alert(1)); }"), "leave out"},
	} {
		got := problems(t, c.files)
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: %q does not say %q", name, got, c.want)
		}
	}
}

func TestNoToolCanInstallEnableOrGrant(t *testing.T) {
	d := &Deps{Run: func(_ context.Context, id string, _, _ any) error {
		t.Errorf("a plugin tool ran the command %s", id)
		return nil
	}}
	for _, tl := range Tools() {
		if strings.Contains(tl.Def.Name, "install") || strings.Contains(tl.Def.Name, "enable") || strings.Contains(tl.Def.Name, "grant") {
			t.Errorf("%s looks like an install", tl.Def.Name)
		}
	}
	files, _ := json.Marshal(map[string]any{"files": exampleFiles(t, "example-tool", "plugin.json", "main.js")})
	for name, args := range map[string]string{"plugin_authoring_guide": `{"kind":"plugin"}`, "check_plugin_draft": string(files)} {
		r := RunTool(context.Background(), d, name, args)
		if strings.HasPrefix(r.Content, "Error: ") {
			t.Errorf("%s: %s", name, r.Content)
		}
	}
	// Checking leaves nothing behind in the temporary folder.
	before, _ := filepath.Glob(filepath.Join(os.TempDir(), "glossa-draft-*"))
	RunTool(context.Background(), d, "check_plugin_draft", string(files))
	if after, _ := filepath.Glob(filepath.Join(os.TempDir(), "glossa-draft-*")); len(after) != len(before) {
		t.Fatal("the check left a folder behind")
	}
}

func TestADraftWithUnsafePathsOrTooMuchIsRefused(t *testing.T) {
	ok := DraftFile{Path: "plugin.json", Content: "{}"}
	for _, path := range []string{"../plugin.json", "a/../../x.js", "/etc/x", `C:\x.js`, `a\b.js`, "c:x.js", "x.js:stream", "", ".", "con.js", "aux", "dir/nul.txt", "name."} {
		if _, err := CleanDraft([]DraftFile{ok, {Path: path, Content: "x"}}); err == nil {
			t.Errorf("the path %q was accepted", path)
		}
	}
	if _, err := CleanDraft([]DraftFile{ok, {Path: "PLUGIN.json"}}); err == nil {
		t.Error("the same name in another case was accepted")
	}
	if _, err := CleanDraft([]DraftFile{{Path: "main.js", Content: strings.Repeat("x", plugin.MaxFileBytes+1)}}); err == nil {
		t.Error("a file over the limit was accepted")
	}
	many := make([]DraftFile, plugin.MaxFiles+1)
	for i := range many {
		many[i] = DraftFile{Path: "f" + strings.Repeat("a", i%5) + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + ".txt"}
	}
	if _, err := CleanDraft(many); err == nil {
		t.Error("too many files were accepted")
	}
	got, err := CleanDraft([]DraftFile{ok, {Path: "./sub//main.js"}})
	if err != nil || got[1].Path != "sub/main.js" {
		t.Errorf("%v %v", got, err)
	}
	// Nothing outside the temporary folder is reachable through staging or discarding.
	g := newRig(t, nil)
	var out StagedDraft
	g.must("assistant.draft.stage", map[string]any{"files": exampleFiles(t, "example-tool", "plugin.json", "main.js")}, &out)
	if _, err := os.Stat(filepath.Join(out.Path, "main.js")); err != nil {
		t.Fatal(err)
	}
	if r := plugin.Check(out.Path); !r.OK() {
		t.Fatal(r.Problems)
	}
	for _, bad := range []string{t.TempDir(), filepath.Join(out.Path, ".."), os.TempDir(), filepath.Join(out.Path, "sub")} {
		if _, err := g.reg.Run(g.ctx, g.env, "assistant.draft.discard", mustJSON(map[string]any{"path": bad})); err == nil {
			t.Errorf("discarding %s was allowed", bad)
		}
	}
	g.must("assistant.draft.discard", map[string]any{"path": out.Path}, nil)
	if _, err := os.Stat(out.Path); err == nil {
		t.Fatal("the staged folder is still there")
	}
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func TestASavedDraftIsAFolderOrAZipThatInstallsLikeAnyOther(t *testing.T) {
	g := newRig(t, nil)
	files := exampleFiles(t, "example-theme", "plugin.json", "theme.css")
	root := t.TempDir()
	var saved SavedDraft
	g.must("assistant.draft.save", map[string]any{"files": files, "format": "folder", "to": root}, &saved)
	if saved.Path != filepath.Join(root, "warm-paper") || !plugin.Check(saved.Path).OK() {
		t.Fatalf("%+v", saved)
	}
	if _, err := g.reg.Run(g.ctx, g.env, "assistant.draft.save", mustJSON(map[string]any{"files": files, "format": "folder", "to": root})); err == nil {
		t.Error("a folder that is there was written over")
	}
	g.must("assistant.draft.save", map[string]any{"files": files, "format": "zip", "to": filepath.Join(root, "warm")}, &saved)
	if !strings.HasSuffix(saved.Path, "warm.zip") {
		t.Fatal(saved.Path)
	}
	dest := t.TempDir()
	if err := plugin.UnzipSafely(saved.Path, dest); err != nil || !plugin.Check(dest).OK() {
		t.Fatal(err)
	}
}

func TestAModelCanWriteAndCheckADraftInOneChat(t *testing.T) {
	files := exampleFiles(t, "example-tool", "plugin.json", "main.js")
	args, _ := json.Marshal(map[string]any{"files": files})
	var seen []string
	g := newRig(t, func(body map[string]any) step {
		role, content := lastMessage(body)
		seen = append(seen, role)
		switch {
		case role == "user":
			return step{calls: [][2]string{{"plugin_authoring_guide", `{"kind":"plugin"}`}}}
		case strings.HasPrefix(content, "# Writing a Glossa plugin"):
			return step{calls: [][2]string{{"check_plugin_draft", string(args)}}}
		}
		return step{text: []string{"It checks out.\n\n```plugin\n=== plugin.json ===\n{}\n```\n"}}
	})
	g.setUp("openai")
	var res ChatResult
	g.must("assistant.chat", map[string]any{"message": "Write me a plugin that counts words"}, &res)
	if len(res.Tools) != 2 || !strings.Contains(res.Tools[1].Label, "no problems") || !strings.Contains(res.Reply, "```plugin") {
		t.Fatalf("%+v %s", res.Tools, res.Reply)
	}
}

// Reference detail the assistant does not need is marked in glossa.d.ts and left out of the guide, so the guide stays under its cap.
func TestMarkedPartsOfTheTypesAreLeftOutOfTheGuide(t *testing.T) {
	if strings.Count(docs.GlossaTypes, "// guide:skip") != strings.Count(docs.GlossaTypes, "// guide:end") {
		t.Fatal("a guide:skip in glossa.d.ts has no guide:end")
	}
	guide, _ := Guide("plugin")
	for _, gone := range []string{"GlossaReading", "ReadingSession", "guide:skip", "guide:end", "glossa:ChapterSelector"} {
		if strings.Contains(guide, gone) {
			t.Errorf("the guide holds %q", gone)
		}
	}
	if !strings.Contains(guide, "interface GlossaItems") || !strings.Contains(guide, "readonly ui: GlossaUi;") {
		t.Error("the guide lost what is not marked")
	}
	if got := dropMarked("a\n// guide:skip x\nb\n// guide:end\nc"); got != "a\nc" {
		t.Errorf("dropMarked gave %q", got)
	}
}
