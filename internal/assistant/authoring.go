package assistant

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Perlsowisdom/glossa/docs"
	"github.com/Perlsowisdom/glossa/internal/plugin"
)

// Writing plugins and themes (ADR 0017, ADR 0011). The authoring guide is not part of the system prompt: the
// model asks for it with plugin_authoring_guide when the person asks for a plugin or a theme, so ordinary chats
// are not made longer. It is built from files embedded in the binary and from the plugin host's own lists, so it
// cannot drift from what the install check accepts.

//go:embed authoring
var authoringFS embed.FS

// guideSkip are the parts of plugins.md the assistant has no use for: how a person manages plugins in Settings, the
// plugins that ship with Glossa, sync plugins (the assistant writes none), how a person asks the assistant for one,
// how a person tests by hand, the privacy promise, the wording the install screen uses for each permission (the guide lists it already, for the permissions the assistant may ask for), and the short example (the guide ends with a full one as a draft).
var guideSkip = []string{"Where to start", "Managing plugins and themes", "Plugins that ship with Glossa", "A sync plugin",
	"Asking the assistant to write one", "Testing a plugin", "What Glossa promises", "A short example connection",
	"What the install screen says for each permission", "Reference notes", "Reading position and time"}

// MaxGuideBytes is the most the guide may hold, for either kind. A test keeps it under.
const MaxGuideBytes = 48 << 10

// dropSections removes the "## " sections of a Markdown guide with the given titles.
func dropSections(md string, titles []string) string {
	var out []string
	skipping := false
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(line, "## ") {
			skipping = false
			for _, t := range titles {
				if strings.TrimSpace(strings.TrimPrefix(line, "## ")) == t {
					skipping = true
				}
			}
		}
		if !skipping {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// dropMarked removes the parts of glossa.d.ts between a "// guide:skip" line and the next "// guide:end" line, the reference detail
// the assistant needs no more than the sections in guideSkip: it keeps the guide under MaxGuideBytes.
func dropMarked(ts string) string {
	var out []string
	skipping := false
	for _, line := range strings.Split(ts, "\n") {
		switch t := strings.TrimSpace(line); {
		case strings.HasPrefix(t, "// guide:skip"):
			skipping = true
		case strings.HasPrefix(t, "// guide:end"):
			skipping = false
		case !skipping:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func example(dir string, names ...string) string {
	var b strings.Builder
	for _, n := range names {
		raw, err := authoringFS.ReadFile("authoring/" + dir + "/" + n)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "=== %s ===\n%s\n", n, strings.TrimRight(string(raw), "\n"))
	}
	return b.String()
}

const draftFormat = `## How to hand over the draft

1. Write the files, then call check_plugin_draft with them. It checks plugin.json, the permissions, a trial load of the code with no permissions (or the stylesheet of a theme) and installs nothing. Fix every problem it names and check again until it finds none.
2. Then give the person the draft as ONE fenced block that starts with ` + "```plugin" + ` and ends with ` + "```" + `. Each file starts with a line "=== path ===" (for example "=== plugin.json ===" or "=== main.js ===") followed by the file's text exactly as it is. Use the same files you checked, and no other text inside the block. If a file contains a line of three backticks, start the block with four.
3. The block becomes a card with "Install draft", "Save as…" and "Copy". "Install draft" opens Glossa's own install screen, which shows "Not reviewed" and what the plugin asks for, and the person decides there. A plugin lands turned off. You cannot install, turn on or approve anything, so never say you have. Tell the person what the draft does and what it asks for, in plain words.

Files: plugin.json, and main.js for a plugin or theme.css for a theme. A README.md is welcome. Paths are plain names inside the folder, with no "..", no drive letter and no leading slash. A theme has no code and asks for nothing.

Write plain words in plugin.json (name, description, menu labels): no code names, no markup. Use a new id of lowercase letters, digits and dashes. Licence "Apache-2.0" unless the person says otherwise.`

// permissionList lists every permission a plugin.json may declare, in the words the install screen uses. It is
// built from the host's own constants and wording.
func permissionList() string {
	var b strings.Builder
	b.WriteString("## The permissions you may ask for\n\nEach goes in the \"permissions\" list of plugin.json. Ask for as few as the plugin needs: the person reads this list before installing.\n\n")
	for _, p := range []string{plugin.PermItemsRead, plugin.PermItemsWrite, plugin.PermLinks, plugin.PermFolder, plugin.PermSecret,
		plugin.PermSettings, plugin.PermSync, plugin.PermLoopbackAsk, "net:HOST", "net:loopback:PORT"} {
		shown := p
		switch p {
		case "net:HOST":
			shown = "net:api.example.com"
		case "net:loopback:PORT":
			shown = "net:loopback:31310"
		}
		fmt.Fprintf(&b, "- `%s`: %s\n", p, plugin.DescribePerm(shown))
	}
	b.WriteString("\n(`folder:sync` is only for sync plugins and `cite` is not supported yet; do not use them.)\n")
	return b.String()
}

func tokenList() string {
	return "## The design tokens a theme may set\n\n" + "`" + strings.Join(plugin.ThemeTokens, "`, `") + "`\n"
}

// Guide is the authoring context for one kind: "plugin" or "theme".
func Guide(kind string) (string, error) {
	var b strings.Builder
	switch kind {
	case "plugin":
		b.WriteString("# Writing a Glossa plugin\n\nThis is everything you need. Follow it exactly.\n\n")
		b.WriteString(draftFormat + "\n\n")
		b.WriteString(dropSections(docs.Plugins, guideSkip) + "\n\n")
		b.WriteString(permissionList() + "\n")
		b.WriteString("## glossa.d.ts: the types of everything a plugin can call\n\n```ts\n" + strings.TrimSpace(dropMarked(docs.GlossaTypes)) + "\n```\n\n")
		b.WriteString("## An example plugin, as a draft\n\n```plugin\n" + example("example-tool", "plugin.json", "main.js") + "```\n")
	case "theme":
		b.WriteString("# Writing a Glossa theme\n\nThis is everything you need. Follow it exactly.\n\n")
		b.WriteString(draftFormat + "\n\n")
		b.WriteString(docs.Themes + "\n\n")
		b.WriteString(tokenList() + "\n")
		b.WriteString("## An example theme, as a draft\n\n```plugin\n" + example("example-theme", "plugin.json", "theme.css") + "```\n")
	default:
		return "", fmt.Errorf("kind is %q; it must be \"plugin\" or \"theme\"", kind)
	}
	return b.String(), nil
}

func pluginAuthoringGuide(_ context.Context, _ *Deps, raw json.RawMessage) (Result, error) {
	a, err := args[struct {
		Kind string `json:"kind"`
	}](raw)
	if err != nil {
		return Result{}, err
	}
	g, err := Guide(strings.ToLower(strings.TrimSpace(a.Kind)))
	if err != nil {
		return Result{}, err
	}
	return Result{Content: g, Label: "Read the guide to writing a " + strings.ToLower(strings.TrimSpace(a.Kind))}, nil
}

func checkPluginDraft(_ context.Context, _ *Deps, raw json.RawMessage) (Result, error) {
	a, err := args[struct {
		Files []DraftFile `json:"files"`
	}](raw)
	if err != nil {
		return Result{}, err
	}
	res, err := CheckDraft(a.Files)
	if err != nil {
		return Result{}, err
	}
	return Result{Content: res.Text(), Label: res.Label()}, nil
}
