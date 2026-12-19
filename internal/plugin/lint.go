package plugin

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/dop251/goja"
)

// Lint says what is wrong with a plugin's code that loading it does not show: handlers its manifest needs
// and its code does not register, and calls to parts of glossa that do not exist. It runs the code in a
// runtime with no permissions (as TrialLoad does) and touches nothing. The in-app assistant's checking tool
// shows its findings next to Check's.
func Lint(m Manifest, code string) []string {
	trial := m
	trial.Permissions = nil
	lim := DefaultLimits
	lim.Step = time.Second
	r, err := NewRuntime(trial, code, &Services{Version: "trial"}, lim)
	if err != nil {
		return nil // Check already says why it does not load
	}
	defer r.Close()
	var out []string
	for _, h := range needed(m) {
		if !r.Has(h.name) {
			out = append(out, fmt.Sprintf("The code registers no %q handler, but %s. Add it to glossa.register({ ... }).", h.name, h.why))
		}
	}
	shape := r.apiShape()
	return append(out, unknownCalls(code, shape)...)
}

type neededHandler struct{ name, why string }

func needed(m Manifest) []neededHandler {
	var out []neededHandler
	for _, e := range m.Menus {
		if e.Action == "" {
			out = append(out, neededHandler{"menu", "plugin.json declares menu entries"})
			break
		}
	}
	if len(m.Commands) > 0 {
		out = append(out, neededHandler{"command", "plugin.json declares commands"})
	}
	if m.Settings != nil && len(m.Settings.Buttons) > 0 {
		hasOwn := false
		for _, b := range m.Settings.Buttons {
			hasOwn = hasOwn || b.Action == ""
		}
		if hasOwn {
			out = append(out, neededHandler{"button", "plugin.json declares buttons"})
		}
	}
	if slices.Contains(m.Permissions, PermSync) {
		out = append(out, neededHandler{"sync", "it asks for the sync permission"})
	}
	if m.Kind == KindSync {
		for _, n := range []string{"list", "read", "create", "replace", "remove", "removeAll"} {
			out = append(out, neededHandler{n, "a sync plugin keeps Glossa's files through it"})
		}
	}
	return out
}

// apiShape is what the glossa object holds: each part and the names inside it (none for a function).
func (r *Runtime) apiShape() map[string][]string {
	shape := map[string][]string{}
	done := make(chan struct{})
	if !r.post(func() {
		defer close(done)
		g, ok := r.vm.Get("glossa").(*goja.Object)
		if !ok {
			return
		}
		for _, k := range g.Keys() {
			shape[k] = nil
			c, ok := g.Get(k).(*goja.Object)
			if !ok {
				continue
			}
			if _, fn := goja.AssertFunction(c); fn {
				continue
			}
			shape[k] = c.Keys()
		}
	}) {
		return nil
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		return nil
	}
	return shape
}

var glossaCall = regexp.MustCompile(`(?:^|[^\w$.])glossa\.([A-Za-z_$][\w$]*)(?:\.([A-Za-z_$][\w$]*))?`)

// unknownCalls finds uses of glossa.x and glossa.x.y in code (leaving out comments and text) that glossa does
// not have, so a misspelt or invented call is named before the plugin runs.
func unknownCalls(code string, shape map[string][]string) []string {
	if len(shape) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range glossaCall.FindAllStringSubmatch(blankTextAndComments(code), -1) {
		part, name := m[1], m[2]
		call := "glossa." + part
		inner, known := shape[part]
		switch {
		case !known:
		case name == "" || len(inner) == 0:
			continue
		case slices.Contains(inner, name):
			continue
		default:
			call += "." + name
		}
		if seen[call] {
			continue
		}
		seen[call] = true
		out = append(out, fmt.Sprintf("The code calls %s, which does not exist. See glossa.d.ts for what glossa has.", call))
	}
	sort.Strings(out)
	return out
}

// blankTextAndComments replaces comments and the inside of quoted text with spaces, keeping everything else.
func blankTextAndComments(s string) string {
	b := []byte(s)
	blank := func(from, to int) {
		for i := from; i < to && i < len(b); i++ {
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
	}
	for i := 0; i < len(b); {
		switch c := b[i]; {
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			j := i
			for j < len(b) && b[j] != '\n' {
				j++
			}
			blank(i, j)
			i = j
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			j := strings.Index(string(b[i+2:]), "*/")
			end := len(b)
			if j >= 0 {
				end = i + 2 + j + 2
			}
			blank(i, end)
			i = end
		case c == '"' || c == '\'' || c == '`':
			j := i + 1
			for j < len(b) && b[j] != c {
				if b[j] == 92 { // a backslash
					j++
				} else if c != '`' && b[j] == '\n' {
					break
				}
				j++
			}
			blank(i+1, j)
			i = j + 1
		default:
			i++
		}
	}
	return string(b)
}

// SafeEntryName checks a file name from outside (a zip entry, a draft): a plain relative path inside the
// plugin folder with no "..", drive, backslash or stream name. It returns the cleaned name.
func SafeEntryName(name string) (string, error) { return safeEntry(name) }
