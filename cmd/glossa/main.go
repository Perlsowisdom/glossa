// Command glossa runs Glossa commands from the terminal, over a JSON channel and as an MCP server.
//
//	glossa commands             list every command as JSON
//	glossa help [--all] [id]    list commands, or describe one: text on a terminal, JSON otherwise;
//	                            commands only Glossa's interface uses are listed only with --all
//	glossa describe <id>        describe one command
//	glossa run <id> [params]    run a command; params is JSON, - to read JSON from stdin, or key=value pairs
//	glossa version              print the version (set at build time from the git tag)
//	glossa serve                read one JSON request per line on stdin, write one response per line
//	glossa mcp                  serve core tools, find_command and run_command to an MCP client over stdio
//	glossa mcp-assistant        serve only the AI assistant's read-only tools over stdio
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/appdir"
	"github.com/Perlsowisdom/glossa/internal/assistant"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/all"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/mcp"
	"github.com/Perlsowisdom/glossa/internal/store"
)

const usage = "usage: glossa [-library path] [-format auto|text|json] commands | help [--all] [id] | describe <id> | run <id> [params | key=value ...] | serve | mcp | mcp-assistant | version"

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "glossa:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("glossa", flag.ContinueOnError)
	lib := fs.String("library", defaultLibrary(), "path to library.db")
	format := fs.String("format", "auto", "output of help and describe: auto, text or json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	args = fs.Args()
	if len(args) == 0 {
		return errors.New(usage)
	}
	if args[0] == "version" {
		_, err := fmt.Fprintln(stdout, core.Version)
		return err
	}
	text, err := wantText(*format, stdout)
	if err != nil {
		return err
	}
	reg := all.Registry(filepath.Dir(*lib), secrets.OS())
	out := json.NewEncoder(stdout)
	out.SetIndent("", "  ")

	switch args[0] {
	case "commands":
		return out.Encode(reg.List())
	case "help":
		showAll, rest := helpArgs(args[1:])
		if len(rest) > 1 {
			return errors.New("usage: glossa help [--all] [id]")
		}
		if len(rest) == 1 {
			return describe(reg, rest[0], text, out, stdout)
		}
		list := helpList(reg.List(), showAll)
		if text {
			return writeHelp(stdout, list, showAll)
		}
		return out.Encode(list)
	case "describe":
		if len(args) != 2 {
			return errors.New("usage: glossa describe <id>")
		}
		return describe(reg, args[1], text, out, stdout)
	case "run":
		if len(args) < 2 {
			return errors.New("usage: glossa run <id> [params | key=value ...]")
		}
		params, err := runParams(args[2:], stdin)
		if err != nil {
			return err
		}
		env, closeEnv, err := openEnv(*lib)
		if err != nil {
			return err
		}
		defer closeEnv()
		res, err := reg.Run(context.Background(), env, args[1], params)
		if err != nil {
			var ce *command.Error
			if errors.As(err, &ce) && ce.Code == "unknown_command" {
				return unknownCommand(reg, args[1])
			}
			return err
		}
		return out.Encode(res)
	case "serve":
		env, closeEnv, err := openEnv(*lib)
		if err != nil {
			return err
		}
		defer closeEnv()
		return serve(reg, env, stdin, stdout)
	case "mcp":
		env, closeEnv, err := openEnv(*lib)
		if err != nil {
			return err
		}
		defer closeEnv()
		// The core tools pass book text through the licence gate, as mcp-assistant does (docs/mcp.md).
		s := &mcp.Server{Reg: reg, Env: env, Name: "glossa", Version: core.Version, Core: assistant.CoreTools(reg, env), Gate: assistant.TextGate(reg, env)}
		return s.Serve(context.Background(), stdin, stdout)
	case "mcp-assistant":
		// Only the assistant's read-only tools, through the licence gate (docs/mcp.md).
		env, closeEnv, err := openEnv(*lib)
		if err != nil {
			return err
		}
		defer closeEnv()
		return assistant.ServeMCP(context.Background(), reg, env, core.Version, stdin, stdout)
	}
	return fmt.Errorf("unknown subcommand %q", args[0])
}

func describe(reg *command.Registry, id string, text bool, out *json.Encoder, w io.Writer) error {
	d, ok := reg.Describe(id)
	if !ok {
		return unknownCommand(reg, id)
	}
	if text {
		return writeDescription(w, d)
	}
	return out.Encode(d)
}

// unknownCommand is the error for an id that is not a command, with the nearest ids if there are any.
func unknownCommand(reg *command.Registry, id string) error {
	if near := reg.Nearest(id, nil); len(near) > 0 {
		return fmt.Errorf("no command %q; did you mean %s?", id, strings.Join(near, ", "))
	}
	return fmt.Errorf("no command %q (glossa help lists them)", id)
}

// helpArgs splits help's arguments into the --all flag and the rest.
func helpArgs(args []string) (all bool, rest []string) {
	for _, a := range args {
		if a == "--all" || a == "-all" {
			all = true
		} else {
			rest = append(rest, a)
		}
	}
	return all, rest
}

// helpList is the commands help shows: without the ones only Glossa's interface uses, unless all.
func helpList(list []command.Description, all bool) []command.Description {
	if all {
		return list
	}
	out := make([]command.Description, 0, len(list))
	for _, d := range list {
		if !d.Internal {
			out = append(out, d)
		}
	}
	return out
}

// runParams reads parameters from one JSON argument, - for stdin, or key=value arguments.
func runParams(args []string, stdin io.Reader) (json.RawMessage, error) {
	if len(args) == 0 {
		return json.RawMessage("{}"), nil
	}
	if len(args) == 1 {
		switch {
		case args[0] == "-":
			b, err := io.ReadAll(stdin)
			return json.RawMessage(b), err
		case strings.HasPrefix(args[0], "{") || !strings.Contains(args[0], "="):
			return json.RawMessage(args[0]), nil
		}
	}
	return keyValueParams(args)
}

// keyValueParams builds a JSON object from key=value pairs. A value is JSON when it parses as
// JSON and a string otherwise; a dotted key such as a.b=1 makes a nested object.
func keyValueParams(args []string) (json.RawMessage, error) {
	root := map[string]any{}
	for _, a := range args {
		key, val, ok := strings.Cut(a, "=")
		if !ok || key == "" {
			return nil, fmt.Errorf("parameter %q is not key=value", a)
		}
		var v any = val
		if json.Valid([]byte(val)) {
			v = json.RawMessage(val)
		}
		parts := strings.Split(key, ".")
		m := root
		for _, p := range parts[:len(parts)-1] {
			next, ok := m[p].(map[string]any)
			if !ok {
				next = map[string]any{}
				m[p] = next
			}
			m = next
		}
		m[parts[len(parts)-1]] = v
	}
	return json.Marshal(root)
}

// Request and Response are the JSON channel's messages, one per line.
type Request struct {
	ID      any             `json:"id,omitempty"`
	Command string          `json:"command"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type Response struct {
	ID     any            `json:"id,omitempty"`
	Result any            `json:"result,omitempty"`
	Error  *command.Error `json:"error,omitempty"`
}

func serve(reg *command.Registry, env *command.Env, stdin io.Reader, stdout io.Writer) error {
	in := bufio.NewScanner(stdin)
	in.Buffer(make([]byte, 1<<20), 64<<20)
	out := json.NewEncoder(stdout)
	for in.Scan() {
		line := in.Bytes()
		if len(line) == 0 {
			continue
		}
		var req Request
		var resp Response
		if err := json.Unmarshal(line, &req); err != nil {
			resp.Error = command.Errorf("bad_request", "%v", err)
		} else {
			resp.ID = req.ID
			var err error
			if req.Command == "commands" {
				resp.Result = reg.List()
			} else if resp.Result, err = reg.Run(context.Background(), env, req.Command, req.Params); err != nil {
				errors.As(err, &resp.Error)
			}
		}
		if err := out.Encode(resp); err != nil {
			return err
		}
	}
	return in.Err()
}

func openEnv(path string) (*command.Env, func(), error) {
	s, err := store.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return &command.Env{Store: s}, func() { s.Close() }, nil
}

func defaultLibrary() string {
	if p := appdir.Getenv("GLOSSA_LIBRARY"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(appdir.DataDir(dir, log.Printf), "library.db")
}
