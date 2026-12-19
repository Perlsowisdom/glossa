package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// Commands a plugin adds (T67b). A plugin declares them in plugin.json ("commands") and answers them with its
// command(id, args, context) handler. Glossa lists each as plugin.<pluginId>.<id> in the registry only while the
// plugin is installed and on, so find_command, run_command, the local API and the CLI see exactly what is on.
//
// What Glossa marks, because it cannot see what the code does:
//   - writes: the command says so, or the plugin has a permission that can change the library (items.write, books.add, links);
//   - text: the plugin has text.read, so what it returns goes through the licence gate when another program runs it;
//   - never secret and never internal: a plugin command is offered like any ordinary command, and a plugin has no way to run
//     another command by name (glossa.items and the rest are fixed calls), so a plugin command cannot reach one.

// CommandPrefix is the start of the ids of a plugin's commands: "plugin.<pluginId>.".
func CommandPrefix(pluginID string) string { return "plugin." + pluginID + "." }

// CommandResult is what a plugin's command returns: a sentence or two for a person or a model, and optional structured data.
type CommandResult struct {
	Text string `json:"text"`
	Data any    `json:"data,omitempty"`
}

// maxCommandResult is the most a command may return, in bytes of JSON.
const maxCommandResult = 1 << 20

// commandSchema is the parameters of a plugin's command, as find_command shows them.
func commandSchema(c Command) *command.Schema {
	s := &command.Schema{Type: "object"}
	names := make([]string, 0, len(c.Args))
	for n := range c.Args {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		a := c.Args[n]
		if s.Properties == nil {
			s.Properties = map[string]*command.Schema{}
		}
		s.Properties[n] = &command.Schema{Type: a.Type, Description: a.Description, Enum: a.Enum}
		if a.Required {
			s.Required = append(s.Required, n)
		}
	}
	return s
}

// checkArgs reads the arguments a caller gave and holds them to what the command declared: no others, the right types,
// the required ones present, a choice among the allowed values.
func checkArgs(c Command, raw json.RawMessage) (map[string]any, error) {
	args := map[string]any{}
	if t := bytes.TrimSpace(raw); len(t) > 0 && string(t) != "null" {
		d := json.NewDecoder(bytes.NewReader(t))
		d.UseNumber()
		if err := d.Decode(&args); err != nil {
			return nil, command.Errorf("bad_params", "%s: the arguments must be a JSON object: %v", c.ID, err)
		}
	}
	for n, v := range args {
		a, ok := c.Args[n]
		if !ok {
			return nil, command.Errorf("bad_params", "%s has no argument %q", c.ID, n)
		}
		switch a.Type {
		case "string":
			s, ok := v.(string)
			if !ok {
				return nil, command.Errorf("bad_params", "%s: %s must be text", c.ID, n)
			}
			if len(a.Enum) > 0 && !slices.Contains(a.Enum, s) {
				return nil, command.Errorf("bad_params", "%s: %s must be one of %s", c.ID, n, strings.Join(a.Enum, ", "))
			}
			if len(s) > 100000 {
				return nil, command.Errorf("bad_params", "%s: %s is too long", c.ID, n)
			}
		case "boolean":
			if _, ok := v.(bool); !ok {
				return nil, command.Errorf("bad_params", "%s: %s must be true or false", c.ID, n)
			}
		case "number", "integer":
			num, ok := v.(json.Number)
			if !ok {
				return nil, command.Errorf("bad_params", "%s: %s must be a number", c.ID, n)
			}
			f, err := num.Float64()
			if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
				return nil, command.Errorf("bad_params", "%s: %s must be a number", c.ID, n)
			}
			if a.Type == "integer" && f != math.Trunc(f) {
				return nil, command.Errorf("bad_params", "%s: %s must be a whole number", c.ID, n)
			}
		}
	}
	for n, a := range c.Args {
		if _, ok := args[n]; !ok && a.Required {
			return nil, command.Errorf("bad_params", "%s: %s is required", c.ID, n)
		}
	}
	return args, nil
}

// pluginCommands makes the registry entries for one installed plugin's commands.
func (m *Manager) pluginCommands(e entry) []command.Command {
	var out []command.Command
	for _, c := range e.Manifest.Commands {
		c := c
		id := CommandPrefix(e.Manifest.ID) + c.ID
		cmd := command.Dynamic(id, c.Description, e.Manifest.WritesFor(c), commandSchema(c), func(ctx context.Context, env *command.Env, raw json.RawMessage) (any, error) {
			return m.runPluginCommand(ctx, env, e.Manifest.ID, c, raw)
		})
		cmd.Text = slices.Contains(e.Manifest.Permissions, PermTextRead)
		out = append(out, cmd)
	}
	return out
}

// syncCommands makes the registry hold the commands of this plugin if it is installed and on, and none otherwise.
func (m *Manager) syncCommands(id string) {
	if m.reg == nil || !idRe.MatchString(id) {
		return
	}
	var cmds []command.Command
	if e, err := m.load(id); err == nil && e.State.Enabled && !m.AllOff() && e.Manifest.Kind != KindTheme && e.Manifest.Kind != KindSync {
		cmds = m.pluginCommands(e)
	}
	m.reg.ReplaceArea(CommandPrefix(id), cmds...)
}

// syncAllCommands does syncCommands for every installed plugin (at start, and when the master switch moves).
func (m *Manager) syncAllCommands() {
	if m.reg == nil {
		return
	}
	for _, e := range m.installed() {
		m.syncCommands(e.Manifest.ID)
	}
}

// runPluginCommand runs one command of a plugin. It is not a call the person started: the plugin may not ask the person
// anything (ui.dialog) or move the window (ui.open) while it runs, whatever else the plugin is doing at the time.
func (m *Manager) runPluginCommand(ctx context.Context, env *command.Env, pluginID string, c Command, raw json.RawMessage) (any, error) {
	args, err := checkArgs(c, raw)
	if err != nil {
		return nil, err
	}
	m.Prepare(ctx, env)
	e, err := m.load(pluginID)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(commandIDs(e.Manifest), c.ID) {
		return nil, command.Errorf("unknown_command", "%s no longer has the command %q", e.Manifest.Name, c.ID)
	}
	rt, err := m.runtime(env, pluginID)
	if err != nil {
		return nil, pluginError(err)
	}
	if !rt.Has("command") {
		return nil, command.Errorf("failed", "%s has no code to answer commands with.", e.Manifest.Name)
	}
	inv, err := rt.StartArgs("command", []any{c.ID, args, map[string]any{"via": "command"}}, false)
	if err != nil {
		return nil, pluginError(err)
	}
	for {
		ev, err := inv.Next(ctx)
		if err != nil {
			return nil, pluginError(err)
		}
		if ev.Kind != "done" {
			continue
		}
		if ev.Err != nil {
			return nil, pluginError(ev.Err)
		}
		return commandResult(c.ID, ev.Result)
	}
}

func commandIDs(m Manifest) []string {
	out := make([]string, len(m.Commands))
	for i, c := range m.Commands {
		out[i] = c.ID
	}
	return out
}

// commandResult shapes what the handler returned: {text, data}, a plain string (the text), or any other value (the data).
func commandResult(id string, raw json.RawMessage) (any, error) {
	if len(raw) > maxCommandResult {
		return nil, command.Errorf("failed", "%s: the result is bigger than %d KB.", id, maxCommandResult>>10)
	}
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || string(t) == "null" {
		return CommandResult{}, nil
	}
	var s string
	if json.Unmarshal(t, &s) == nil {
		return CommandResult{Text: s}, nil
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(t, &obj) == nil {
		_, hasText := obj["text"]
		_, hasData := obj["data"]
		if hasText || hasData {
			var out CommandResult
			if hasText {
				if err := json.Unmarshal(obj["text"], &out.Text); err != nil {
					return nil, command.Errorf("failed", "%s: the text it returned is not text.", id)
				}
			}
			if hasData && string(obj["data"]) != "null" {
				var d any
				_ = json.Unmarshal(obj["data"], &d)
				out.Data = d
			}
			return out, nil
		}
	}
	var d any
	if err := json.Unmarshal(t, &d); err != nil {
		return nil, command.Errorf("failed", "%s: the result could not be read: %v", id, err)
	}
	return CommandResult{Data: d}, nil
}

// CommandInfo is a command of a plugin as the interface shows it.
type CommandInfo struct {
	ID          string `json:"id" desc:"The command's id as other apps use it: plugin.<plugin>.<name>"`
	Description string `json:"description"`
	Writes      bool   `json:"writes"`
}

func commandInfos(m Manifest) []CommandInfo {
	var out []CommandInfo
	for _, c := range m.Commands {
		out = append(out, CommandInfo{ID: CommandPrefix(m.ID) + c.ID, Description: c.Description, Writes: m.WritesFor(c)})
	}
	return out
}

// DescribeCommands is the install screen's line about a plugin's commands, or "" when it adds none.
func DescribeCommands(m Manifest) string {
	if len(m.Commands) == 0 {
		return ""
	}
	ids := make([]string, len(m.Commands))
	for i, c := range m.Commands {
		ids[i] = c.ID
	}
	line := fmt.Sprintf("Adds commands other apps can run: %s.", strings.Join(ids, ", "))
	for _, c := range m.Commands {
		if m.WritesFor(c) {
			return line + " Some of them can change your library."
		}
	}
	return line
}
