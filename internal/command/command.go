// Package command is the single way to use Glossa. Every feature is a registered command with typed
// parameters and results; the desktop app, the CLI, the JSON channel and the MCP server all call
// commands through a Registry, and each command describes itself so people and agents can find it.
package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/Perlsowisdom/glossa/internal/store"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

// Env is what commands work with.
type Env struct {
	Store *store.Store
	// Books maps a place in a library book to Bible verses. Registry.Run fills it in from the
	// linker registered with SetBookLinker, so callers need not set it.
	Books BookLinker
}

// BookLinker tells which verses a place in a library book typed Bible falls in (locatorJSON is a
// note's or highlight's book place), so a note or highlight there shows with those verses.
type BookLinker interface {
	BookVerses(ctx context.Context, env *Env, itemID, locatorJSON string) (verse.Range, bool)
}

// Error is a command failure with a stable code that callers can act on.
type Error struct {
	Code    string `json:"code"` // bad_params, not_found, unknown_command, unavailable, failed
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Errorf makes an Error.
func Errorf(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Command is one registered action.
type Command struct {
	ID      string
	Summary string
	// Writes is true when the command changes anything: the library (which is logged in the change
	// history), settings, the system keychain or files. Read-only commands leave it false.
	Writes bool
	// Secret marks a command that takes a key, token or password. The CLI runs it; the MCP server
	// never offers it and refuses to run it, so the secret does not pass through another app's model.
	Secret bool
	// Internal marks a command only the interface or Glossa itself uses. The CLI runs it but lists it
	// only with --all; the MCP server never offers it and refuses to run it.
	Internal bool
	// Text marks a command that returns text from a book or a Bible. Over MCP its result goes through the
	// licence gate (the same limits as the AI assistant); the CLI and the interface are unchanged.
	Text bool
	// TextRefused marks a Text command whose result cannot be gated sensibly. The MCP server never offers
	// it and refuses to run it.
	TextRefused bool
	params      any
	result      any
	// schema, when set, is the parameters' schema (a command made at run time has no Go struct to read it from).
	schema *Schema
	run    func(context.Context, *Env, json.RawMessage) (any, error)
}

// Define makes a command from a typed function. P must be a struct (use struct{} for none); its
// fields' json tags name the parameters and desc tags describe them.
func Define[P, R any](id, summary string, writes bool, fn func(context.Context, *Env, P) (R, error)) Command {
	var p P
	var r R
	return Command{
		ID: id, Summary: summary, Writes: writes, params: p, result: r,
		run: func(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
			var params P
			if len(bytes.TrimSpace(raw)) > 0 && string(bytes.TrimSpace(raw)) != "null" {
				d := json.NewDecoder(bytes.NewReader(raw))
				d.DisallowUnknownFields()
				if err := d.Decode(&params); err != nil {
					return nil, Errorf("bad_params", "%s: %v", id, err)
				}
			}
			if err := checkRequired(params); err != nil {
				return nil, Errorf("bad_params", "%s: %v", id, err)
			}
			if writes && env.Store == nil {
				return nil, Errorf("unavailable", "%s needs an open library", id)
			}
			return fn(ctx, env, params)
		},
	}
}

// Dynamic makes a command whose parameters are described by a schema instead of a Go struct, for commands that
// come and go while Glossa runs (a plugin's). run gets the parameters as the caller gave them.
func Dynamic(id, summary string, writes bool, params *Schema, run func(context.Context, *Env, json.RawMessage) (any, error)) Command {
	return Command{ID: id, Summary: summary, Writes: writes, schema: params, run: run}
}

// Registry holds every command. Commands can be added and removed while it is in use (see ReplaceArea).
type Registry struct {
	mu      sync.RWMutex
	cmds    map[string]Command
	books   BookLinker
	closers []func()
	afters  map[string][]func(ctx context.Context, env *Env, params json.RawMessage, result any)
}

// AfterRun registers f to run after the command id has run without an error, with the parameters it was given and what it
// returned. f runs on the caller's goroutine and must not block: start a goroutine for anything slow. It is how the plugin host
// hears that a reading position or a reading session changed.
func (r *Registry) AfterRun(id string, f func(ctx context.Context, env *Env, params json.RawMessage, result any)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.afters == nil {
		r.afters = map[string][]func(context.Context, *Env, json.RawMessage, any){}
	}
	r.afters[id] = append(r.afters[id], f)
}

// OnClose registers something to run when the registry is closed: closing a database, say.
func (r *Registry) OnClose(f func()) { r.closers = append(r.closers, f) }

// Close runs what was registered with OnClose, the last registered first, once. Call it when
// background work has stopped, as the app does at shutdown.
func (r *Registry) Close() {
	closers := r.closers
	r.closers = nil
	for i := len(closers) - 1; i >= 0; i-- {
		closers[i]()
	}
}

// SetBookLinker registers what maps places in books to verses (the reader does this at start-up).
func (r *Registry) SetBookLinker(l BookLinker) {
	r.mu.Lock()
	r.books = l
	r.mu.Unlock()
}

func NewRegistry() *Registry { return &Registry{cmds: map[string]Command{}} }

// match returns the IDs a pattern names: one ID, or an area with a trailing ".*" (every command whose
// ID starts with that area and a dot).
func (r *Registry) match(pattern string) []string { // the caller holds r.mu
	var ids []string
	if area, ok := strings.CutSuffix(pattern, ".*"); ok {
		for id := range r.cmds {
			if strings.HasPrefix(id, area+".") {
				ids = append(ids, id)
			}
		}
	} else if _, ok := r.cmds[pattern]; ok {
		ids = append(ids, pattern)
	}
	if len(ids) == 0 {
		panic("command: no command matches " + pattern)
	}
	return ids
}

func (r *Registry) mark(set func(*Command), patterns []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range patterns {
		for _, id := range r.match(p) {
			c := r.cmds[id]
			set(&c)
			r.cmds[id] = c
		}
	}
}

// MarkWrites says these commands change something (see Command.Writes). A pattern is an ID or "area.*".
// It panics for a pattern that matches nothing, so a renamed command cannot silently lose its mark.
func (r *Registry) MarkWrites(patterns ...string) {
	r.mark(func(c *Command) { c.Writes = true }, patterns)
}

// MarkSecret says these commands take a key, token or password (see Command.Secret).
func (r *Registry) MarkSecret(patterns ...string) {
	r.mark(func(c *Command) { c.Secret = true }, patterns)
}

// MarkInternal says only the interface or Glossa itself uses these commands (see Command.Internal).
func (r *Registry) MarkInternal(patterns ...string) {
	r.mark(func(c *Command) { c.Internal = true }, patterns)
}

// MarkText says these commands return text from books or Bibles (see Command.Text). Over MCP, run_command
// passes their result through the licence gate.
func (r *Registry) MarkText(patterns ...string) {
	r.mark(func(c *Command) { c.Text = true }, patterns)
}

// MarkTextRefused says these commands return book or Bible text that cannot be gated sensibly, so the MCP
// server refuses them (see Command.TextRefused). It also marks them as Text.
func (r *Registry) MarkTextRefused(patterns ...string) {
	r.mark(func(c *Command) { c.Text, c.TextRefused = true, true }, patterns)
}

// Add registers commands. IDs are dotted lowercase names such as "note.create".
func (r *Registry) Add(cmds ...Command) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range cmds {
		checkID(c.ID)
		if _, dup := r.cmds[c.ID]; dup {
			panic("command: duplicate ID " + c.ID)
		}
		r.cmds[c.ID] = c
	}
}

func checkID(id string) {
	if id == "" || strings.ToLower(id) != id || strings.ContainsAny(id, " /") {
		panic(fmt.Sprintf("command: bad ID %q", id))
	}
}

// ReplaceArea makes the commands whose ID starts with prefix (such as "plugin.zotero.") exactly cmds: the ones
// not listed are removed, the new ones added and the others replaced. It is how commands that depend on a switch
// follow it. Every command given must start with prefix.
func (r *Registry) ReplaceArea(prefix string, cmds ...Command) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := range r.cmds {
		if strings.HasPrefix(id, prefix) {
			delete(r.cmds, id)
		}
	}
	for _, c := range cmds {
		checkID(c.ID)
		if !strings.HasPrefix(c.ID, prefix) {
			panic(fmt.Sprintf("command: %q is not in the area %q", c.ID, prefix))
		}
		r.cmds[c.ID] = c
	}
}

// Run executes a command with JSON parameters.
func (r *Registry) Run(ctx context.Context, env *Env, id string, params json.RawMessage) (any, error) {
	r.mu.RLock()
	c, ok := r.cmds[id]
	books := r.books
	afters := r.afters[id]
	r.mu.RUnlock()
	if !ok {
		return nil, Errorf("unknown_command", "no command %q", id)
	}
	if env != nil && env.Books == nil && books != nil {
		e := *env
		e.Books = books
		env = &e
	}
	res, err := c.run(ctx, env, params)
	if err != nil {
		var ce *Error
		if errors.As(err, &ce) {
			return nil, ce
		}
		if errors.Is(err, store.ErrNotFound) {
			return nil, Errorf("not_found", "%v", err)
		}
		return nil, Errorf("failed", "%s: %v", id, err)
	}
	for _, f := range afters {
		f(ctx, env, params, res)
	}
	return res, nil
}

// Description is a command's self-description, as shown to people and agents.
type Description struct {
	ID          string  `json:"id"`
	Summary     string  `json:"summary"`
	Writes      bool    `json:"writes"`
	Secret      bool    `json:"secret,omitempty"`
	Internal    bool    `json:"internal,omitempty"`
	Text        bool    `json:"text,omitempty"`
	TextRefused bool    `json:"text_refused,omitempty"`
	Params      *Schema `json:"params"`
	Result      *Schema `json:"result,omitempty"`
}

// Describe returns one command's description.
func (r *Registry) Describe(id string) (Description, bool) {
	r.mu.RLock()
	c, ok := r.cmds[id]
	r.mu.RUnlock()
	if !ok {
		return Description{}, false
	}
	return describe(c), true
}

func describe(c Command) Description {
	d := Description{ID: c.ID, Summary: c.Summary, Writes: c.Writes, Secret: c.Secret, Internal: c.Internal, Text: c.Text, TextRefused: c.TextRefused, Params: schemaOf(c.params), Result: schemaOf(c.result)}
	if c.schema != nil {
		d.Params = c.schema
	}
	return d
}

// List describes every command, sorted by ID.
func (r *Registry) List() []Description {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.cmds))
	for id := range r.cmds {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]Description, len(ids))
	for i, id := range ids {
		out[i] = describe(r.cmds[id])
	}
	return out
}

// Nearest suggests up to three commands whose IDs look like a mistyped id, for an error message. keep,
// if set, says which commands may be suggested.
func (r *Registry) Nearest(id string, keep func(Description) bool) []string {
	type cand struct {
		id string
		d  int
	}
	var cs []cand
	for _, d := range r.List() {
		if keep != nil && !keep(d) {
			continue
		}
		dist := distance(id, d.ID)
		if dist <= 3 || strings.Contains(d.ID, id) || strings.Contains(id, d.ID) {
			cs = append(cs, cand{d.ID, dist})
		}
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].d != cs[j].d {
			return cs[i].d < cs[j].d
		}
		return cs[i].id < cs[j].id
	})
	var out []string
	for i := 0; i < len(cs) && i < 3; i++ {
		out = append(out, cs[i].id)
	}
	return out
}

// distance is the edit distance between two strings.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			c := 1
			if ra[i-1] == rb[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev = cur
	}
	return prev[len(rb)]
}
