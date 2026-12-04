package plugin

import (
	"context"
	"encoding/base64"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// A theme is a plugin of kind "theme": a stylesheet that may set only Glossa's design tokens (the custom
// properties at the top of frontend/src/style.css, listed in docs/themes.md), inside :root, the light and dark
// selectors and a high-contrast selector, plus @font-face for fonts bundled in the theme. Everything else is
// dropped when the theme is checked, and the install screen says what was dropped. There is no CSS parser
// library: the grammar accepted here is small, and it fails closed.

// ThemeTokens are the design tokens a theme may set. A test checks that this list, frontend/src/style.css and
// docs/themes.md agree.
var ThemeTokens = []string{
	"--bg", "--panel", "--fg", "--muted", "--line", "--accent", "--accent-fg", "--focus",
	"--ok", "--ok-bg", "--warn", "--warn-bg", "--bad", "--bad-bg", "--mark", "--reading",
	"--rail-bg", "--rail-hover", "--rail-on", "--tip-bg", "--tip-fg",
	"--fill", "--fill-fg", "--fill-soft", "--fill-soft-fg", "--track", "--knob", "--well", "--well-on", "--hover", "--shadow-sm",
	"--chip-bg", "--chip-line", "--chip-line-hover", "--ghost-hover",
	"--verse", "--faint", "--saved", "--quote-bg", "--text",
	"--pop-bg", "--pop-line", "--pop-shadow", "--bar-bg", "--bar-line",
	"--hl-yellow", "--hl-green", "--hl-blue", "--hl-pink", "--hl-purple", "--hl-orange",
	"--hl-yellow-bg", "--hl-green-bg", "--hl-blue-bg", "--hl-pink-bg", "--hl-purple-bg", "--hl-orange-bg",
}

var allowedSelectors = map[string]bool{
	`:root`:                                                 true,
	`:root[data-theme="light"]`:                             true,
	`:root[data-theme="dark"]`:                              true,
	`:root:not([data-theme="light"])`:                       true,
	`:root[data-contrast="more"]`:                           true,
	`:root[data-theme="light"][data-contrast="more"]`:       true,
	`:root[data-theme="dark"][data-contrast="more"]`:        true,
	`:root:not([data-theme="light"])[data-contrast="more"]`: true,
}

var allowedMedia = map[string]bool{
	`(prefers-color-scheme: dark)`:  true,
	`(prefers-color-scheme: light)`: true,
	`(prefers-contrast: more)`:      true,
}

// Fonts bundled in a theme.
const (
	MaxFontBytes = 2 << 20
	MaxFonts     = 6
)

var fontExt = map[string]string{".woff2": "font/woff2", ".woff": "font/woff", ".ttf": "font/ttf", ".otf": "font/otf"}

var (
	unsafeValue = regexp.MustCompile(`(?i)url\s*\(|image-set|image\s*\(|element\s*\(|expression|javascript:|@|\\|<|>|\{|\}`)
	spaceRe     = regexp.MustCompile(`\s+`)
)

func isToken(name string) bool {
	for _, t := range ThemeTokens {
		if t == name {
			return true
		}
	}
	return false
}

type cssNode struct {
	at      string // at-rule name without the @, or ""
	prelude string
	body    string
}

// splitTop reads CSS into top-level nodes. Comments are removed; strings, parentheses and braces nest.
func splitTop(css string) []cssNode {
	css = stripComments(css)
	var out []cssNode
	i := 0
	for i < len(css) {
		start := i
		var quote byte
		pdepth := 0
		for i < len(css) {
			c := css[i]
			if quote != 0 {
				if c == '\\' {
					i++
				} else if c == quote {
					quote = 0
				}
			} else if c == '"' || c == '\'' {
				quote = c
			} else if c == '(' {
				pdepth++
			} else if c == ')' && pdepth > 0 {
				pdepth--
			} else if pdepth == 0 && (c == ';' || c == '{') {
				break
			}
			i++
		}
		n := cssNode{prelude: strings.TrimSpace(css[start:min(i, len(css))])}
		if i < len(css) && css[i] == '{' {
			bodyStart := i + 1
			depth := 1
			i++
			quote = 0
			for i < len(css) && depth > 0 {
				c := css[i]
				if quote != 0 {
					if c == '\\' {
						i++
					} else if c == quote {
						quote = 0
					}
				} else if c == '"' || c == '\'' {
					quote = c
				} else if c == '{' {
					depth++
				} else if c == '}' {
					depth--
				}
				i++
			}
			end := i - 1
			if depth != 0 {
				end = len(css)
			}
			n.body = css[bodyStart:max(bodyStart, min(end, len(css)))]
		} else {
			i++ // the ';'
		}
		if strings.HasPrefix(n.prelude, "@") {
			name, rest, _ := strings.Cut(n.prelude[1:], " ")
			n.at, n.prelude = strings.ToLower(name), strings.TrimSpace(rest)
		}
		if n.at != "" || n.prelude != "" || strings.TrimSpace(n.body) != "" {
			out = append(out, n)
		}
	}
	return out
}

func stripComments(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '/' && i+1 < len(s) && s[i+1] == '*' {
			j := strings.Index(s[i+2:], "*/")
			if j < 0 {
				break
			}
			i += j + 3
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// splitDecls splits a declaration block at semicolons outside strings and parentheses.
func splitDecls(body string) [][2]string {
	var out [][2]string
	var quote byte
	depth, start := 0, 0
	flush := func(end int) {
		d := strings.TrimSpace(body[start:end])
		if name, val, ok := strings.Cut(d, ":"); ok {
			out = append(out, [2]string{strings.ToLower(strings.TrimSpace(name)), strings.TrimSpace(val)})
		} else if d != "" {
			out = append(out, [2]string{d, ""})
		}
	}
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')' && depth > 0:
			depth--
		case c == ';' && depth == 0:
			flush(i)
			start = i + 1
		}
	}
	flush(len(body))
	return out
}

func normSelector(s string) string {
	s = strings.ReplaceAll(spaceRe.ReplaceAllString(strings.TrimSpace(s), " "), "'", `"`)
	return strings.ReplaceAll(s, ` [`, `[`)
}

type themeFilter struct {
	fontOK  func(rel string) bool // is this a font file bundled in the theme
	dropped []string
	seen    map[string]bool
	out     strings.Builder
	fonts   int
}

func (f *themeFilter) drop(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	if !f.seen[msg] && len(f.dropped) < 40 {
		f.seen[msg] = true
		f.dropped = append(f.dropped, msg)
	}
}

func short(s string) string {
	s = spaceRe.ReplaceAllString(strings.TrimSpace(s), " ")
	if r := []rune(s); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return s
}

// FilterTheme keeps only what a theme may do. fontOK says whether a relative path is a font file bundled in
// the theme (nil: none are). It returns the cleaned CSS and what was dropped, in plain words.
func FilterTheme(css string, fontOK func(string) bool) (string, []string) {
	f := &themeFilter{fontOK: fontOK, seen: map[string]bool{}}
	f.rules(splitTop(css), false)
	return strings.TrimSpace(f.out.String()), f.dropped
}

func (f *themeFilter) rules(nodes []cssNode, inMedia bool) {
	for _, n := range nodes {
		switch {
		case n.at == "import":
			f.drop("An @import (a theme cannot load other files)")
		case n.at == "font-face" && !inMedia:
			f.fontFace(n)
		case n.at == "media" && !inMedia:
			p := normSelector(n.prelude)
			if !allowedMedia[p] {
				f.drop("The condition @media %s", short(p))
				continue
			}
			inner := &themeFilter{fontOK: f.fontOK, seen: f.seen}
			inner.rules(splitTop(n.body), true)
			f.dropped = append(f.dropped, inner.dropped...)
			if body := strings.TrimSpace(inner.out.String()); body != "" {
				fmt.Fprintf(&f.out, "@media %s {\n%s\n}\n", p, body)
			}
		case n.at != "":
			f.drop("The rule @%s", n.at)
		default:
			f.qualified(n)
		}
	}
}

func (f *themeFilter) qualified(n cssNode) {
	var keep []string
	for _, sel := range strings.Split(n.prelude, ",") {
		s := normSelector(sel)
		if allowedSelectors[s] {
			keep = append(keep, s)
		} else {
			f.drop("The selector %s (a theme may only style :root and its light, dark and high-contrast versions)", short(s))
		}
	}
	if len(keep) == 0 {
		return
	}
	var decls []string
	for _, d := range splitDecls(n.body) {
		name, val := d[0], d[1]
		switch {
		case name == "color-scheme":
			if v := strings.ToLower(val); v == "light" || v == "dark" {
				decls = append(decls, "  color-scheme: "+v+";")
			} else {
				f.drop("The value of color-scheme (use light or dark)")
			}
		case !isToken(name):
			f.drop("The property %s (a theme may only set design tokens)", short(name))
		case val == "" || unsafeValue.MatchString(val) || len(val) > 400:
			f.drop("The value of %s (it has something other than a colour, size or font name)", name)
		default:
			decls = append(decls, "  "+name+": "+val+";")
		}
	}
	if len(decls) > 0 {
		fmt.Fprintf(&f.out, "%s {\n%s\n}\n", strings.Join(keep, ",\n"), strings.Join(decls, "\n"))
	}
}

var urlRe = regexp.MustCompile(`(?i)^url\(\s*(?:"([^"]*)"|'([^']*)'|([^)\s]*))\s*\)(\s*format\(\s*(?:"[a-z0-9-]+"|'[a-z0-9-]+')\s*\))?$`)

var fontFamilyRe = regexp.MustCompile(`^("[^"{};<>\\]{1,60}"|'[^'{};<>\\]{1,60}'|[A-Za-z0-9 _-]{1,60})$`)

var unicodeRangeRe = regexp.MustCompile(`^[Uu]\+[0-9A-Fa-f?-]+(\s*,\s*[Uu]\+[0-9A-Fa-f?-]+)*$`)

func (f *themeFilter) fontFace(n cssNode) {
	var family string
	var srcs, other []string
	for _, d := range splitDecls(n.body) {
		name, val := d[0], d[1]
		switch name {
		case "font-family":
			if !fontFamilyRe.MatchString(val) {
				f.drop("An @font-face with a font name Glossa cannot use")
				return
			}
			family = val
		case "src":
			for _, part := range splitCommas(val) {
				p := strings.TrimSpace(part)
				if m := urlRe.FindStringSubmatch(p); m != nil {
					rel := firstNonEmpty(m[1], firstNonEmpty(m[2], m[3]))
					if !f.fontFile(rel) {
						f.drop("A font file %s (only font files bundled in the theme may be used)", short(rel))
						return
					}
					srcs = append(srcs, p)
				} else if strings.HasPrefix(strings.ToLower(p), "local(") && !unsafeValue.MatchString(p) {
					srcs = append(srcs, p)
				} else {
					f.drop("A font source %s (only font files bundled in the theme may be used)", short(p))
					return
				}
			}
		case "font-weight", "font-style", "font-display", "font-stretch":
			if !unsafeValue.MatchString(val) && len(val) < 40 {
				other = append(other, "  "+name+": "+val+";")
			}
		case "unicode-range":
			if unicodeRangeRe.MatchString(val) {
				other = append(other, "  unicode-range: "+val+";")
			}
		default:
			f.drop("The property %s in @font-face", short(name))
		}
	}
	if family == "" || len(srcs) == 0 {
		f.drop("An @font-face with no font name or no file")
		return
	}
	if f.fonts++; f.fonts > MaxFonts {
		f.drop("More than %d fonts", MaxFonts)
		return
	}
	fmt.Fprintf(&f.out, "@font-face {\n  font-family: %s;\n  src: %s;\n%s\n}\n", family, strings.Join(srcs, ", "), strings.Join(other, "\n"))
}

func splitCommas(s string) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')' && depth > 0:
			depth--
		case c == ',' && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func (f *themeFilter) fontFile(rel string) bool {
	if f.fontOK == nil || !safeFileName(rel) {
		return false
	}
	if _, ok := fontExt[strings.ToLower(path.Ext(rel))]; !ok {
		return false
	}
	return f.fontOK(rel)
}

// checkTheme runs a theme's stylesheet through the filter and records what was dropped.
func checkTheme(dir string, m Manifest, r Report) Report {
	if m.Theme == "" || !safeFileName(m.Theme) {
		return r
	}
	raw, err := readPluginFile(dir, m.Theme, MaxThemeBytes)
	if err != nil {
		r.Problems = append(r.Problems, fmt.Sprintf("The stylesheet %s %s.", m.Theme, err))
		return r
	}
	css, dropped := FilterTheme(string(raw), func(rel string) bool {
		b, err := readPluginFile(dir, rel, MaxFontBytes)
		return err == nil && len(b) > 0
	})
	r.Theme, r.Dropped = css, dropped
	if !strings.Contains(css, "--") {
		r.Problems = append(r.Problems, "The stylesheet sets none of Glossa's design tokens, so the theme would change nothing.")
	}
	return r
}

// ThemeInfo is an installed theme.
type ThemeInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	CSS  string `json:"css" desc:"The cleaned stylesheet, with its fonts inlined"`
}

// ThemesOut is plugin.themes' result.
type ThemesOut struct {
	Themes []ThemeInfo `json:"themes"`
}

func (m *Manager) themes(ctx context.Context, env *command.Env, _ struct{}) (ThemesOut, error) {
	out := ThemesOut{Themes: []ThemeInfo{}}
	if m.AllOff() {
		return out, nil
	}
	for _, e := range m.installed() {
		if e.Manifest.Kind != KindTheme || !e.State.Enabled {
			continue
		}
		rep := checkTheme(e.Dir, e.Manifest, Report{Manifest: e.Manifest})
		if !rep.OK() {
			continue
		}
		out.Themes = append(out.Themes, ThemeInfo{ID: e.Manifest.ID, Name: e.Manifest.Name, CSS: inlineFonts(e.Dir, rep.Theme)})
	}
	return out, nil
}

var fontURL = regexp.MustCompile(`url\(\s*(?:"([^"]*)"|'([^']*)'|([^)\s]*))\s*\)`)

// inlineFonts replaces each bundled font file's path with the file's own bytes, so the page needs no
// address for it.
func inlineFonts(dir, css string) string {
	return fontURL.ReplaceAllStringFunc(css, func(u string) string {
		m := fontURL.FindStringSubmatch(u)
		rel := firstNonEmpty(m[1], firstNonEmpty(m[2], m[3]))
		b, err := readPluginFile(dir, rel, MaxFontBytes)
		if err != nil {
			return `local("")`
		}
		mime := fontExt[strings.ToLower(path.Ext(rel))]
		return fmt.Sprintf(`url("data:%s;base64,%s")`, mime, base64.StdEncoding.EncodeToString(b))
	})
}
