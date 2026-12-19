// Package mcp serves a command registry over the Model Context Protocol (JSON-RPC 2.0 on stdio,
// one JSON message per line). It offers a few core tools for the most common tasks, then a gateway:
// find_command searches the registry and run_command runs any command found, so the tool list stays
// short however many commands there are. The server adds no features of its own. Commands marked
// secret or internal are never offered and never run.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/picture"
)

// Supported protocol versions, newest first. The server echoes the client's version when it is
// listed and otherwise offers the newest.
var versions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

// Server exposes the core tools and, through find_command and run_command, the commands in Reg.
type Server struct {
	Reg     *command.Registry
	Env     *command.Env
	Name    string
	Version string

	// Core are the tools for the most common tasks, one call each. They are offered before the gateway.
	// Whoever builds them decides what they return (the assistant's tools pass book text through the
	// licence gate).
	Core []Custom

	// Only, when set, offers just these tools and no gateway (the assistant mode: a fixed, read-only
	// list). Reg and Env may then be nil.
	Only []Custom

	// Gate passes the result of a command marked as returning book or Bible text through the licence
	// gate before run_command returns it. Without one, such commands are refused: nothing reaches the
	// model ungated.
	Gate ResultGate

	tools  []tool
	custom map[string]Custom
	once   sync.Once
}

// ResultGate limits the result of command id (run with params) to what its sources' licences allow. An
// error means the text could not be gated, and nothing is returned.
type ResultGate func(ctx context.Context, id string, params json.RawMessage, result any) (any, error)

// Custom is a tool the server offers on its own, not a registered command.
type Custom struct {
	Name        string
	Description string
	InputSchema map[string]any
	// Call runs the tool; isError marks a failure the model should read and may retry.
	Call func(ctx context.Context, args json.RawMessage) (text string, isError bool)
	// Writes marks a tool that changes the library, so clients do not treat it as read-only.
	Writes bool
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations annotations    `json:"annotations"`
}

type annotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    bool   `json:"readOnlyHint"`
	DestructiveHint bool   `json:"destructiveHint"`
}

func (s *Server) build() {
	s.tools, s.custom = nil, map[string]Custom{}
	add := func(c Custom) {
		s.custom[c.Name] = c
		s.tools = append(s.tools, tool{Name: c.Name, Description: c.Description, InputSchema: c.InputSchema,
			Annotations: annotations{Title: c.Name, ReadOnlyHint: !c.Writes}})
	}
	if s.Only != nil {
		for _, c := range s.Only {
			add(c)
		}
		return
	}
	for _, c := range s.Core {
		add(c)
	}
	s.tools = append(s.tools,
		tool{Name: toolFind, Description: findDescription, InputSchema: findSchema,
			Annotations: annotations{Title: toolFind, ReadOnlyHint: true}},
		tool{Name: toolRun, Description: runDescription, InputSchema: runSchema,
			Annotations: annotations{Title: toolRun, DestructiveHint: true}})
}

func inputSchema(p *command.Schema) map[string]any {
	m := schemaMap(p)
	m["type"] = "object"
	if _, ok := m["properties"]; !ok {
		m["properties"] = map[string]any{}
	}
	return m
}

func schemaMap(s *command.Schema) map[string]any {
	m := map[string]any{}
	if s == nil {
		return m
	}
	if s.Type != "" && s.Type != "any" {
		m["type"] = s.Type
	}
	if s.Description != "" {
		m["description"] = s.Description
	}
	if len(s.Properties) > 0 {
		props := map[string]any{}
		for k, v := range s.Properties {
			props[k] = schemaMap(v)
		}
		m["properties"] = props
		m["additionalProperties"] = false
	}
	if len(s.Required) > 0 {
		m["required"] = s.Required
	}
	if s.Items != nil {
		m["items"] = schemaMap(s.Items)
	}
	if len(s.Enum) > 0 {
		m["enum"] = s.Enum
	}
	return m
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve reads requests from in and writes responses to out until in ends or ctx is done.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	s.build()
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := sc.Bytes()
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		if resp := s.handle(ctx, line); resp != nil {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}

// handle returns nil when no response is due.
func (s *Server) handle(ctx context.Context, line []byte) *response {
	null := json.RawMessage("null")
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		if _, isType := err.(*json.UnmarshalTypeError); isType {
			return fail(null, codeInvalidRequest, "invalid request")
		}
		return fail(null, codeParse, "parse error: "+err.Error())
	}
	if req.Method == "" {
		if req.ID == nil { // junk
			return fail(null, codeInvalidRequest, "invalid request")
		}
		return nil // a response to a request we never sent
	}
	if req.ID == nil { // notification
		return nil
	}
	if req.JSONRPC != "2.0" {
		return fail(req.ID, codeInvalidRequest, `jsonrpc must be "2.0"`)
	}
	result, rerr := s.dispatch(ctx, req)
	if rerr != nil {
		return &response{JSONRPC: "2.0", ID: req.ID, Error: rerr}
	}
	return &response{JSONRPC: "2.0", ID: req.ID, Result: result}
}

func fail(id json.RawMessage, code int, msg string) *response {
	return &response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
}

func (s *Server) dispatch(ctx context.Context, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return s.initialize(req.Params)
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.tools}, nil
	case "tools/call":
		return s.call(ctx, req.Params)
	}
	return nil, &rpcError{codeMethodNotFound, "method not found: " + req.Method}
}

func (s *Server) initialize(raw json.RawMessage) (any, *rpcError) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, &rpcError{codeInvalidParams, "invalid initialize params"}
	}
	version := versions[0]
	for _, v := range versions {
		if v == p.ProtocolVersion {
			version = v
		}
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
		"instructions":    instructions(s.Only != nil),
	}, nil
}

func (s *Server) call(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &p); err != nil || p.Name == "" {
		return nil, &rpcError{codeInvalidParams, "tools/call needs a tool name"}
	}
	if c, ok := s.custom[p.Name]; ok {
		if len(p.Arguments) == 0 {
			p.Arguments = json.RawMessage("{}")
		}
		text, isErr := c.Call(ctx, p.Arguments)
		return toolResult(text, nil, isErr), nil
	}
	if s.Only != nil || (p.Name != toolFind && p.Name != toolRun) {
		return nil, &rpcError{codeInvalidParams, "unknown tool: " + p.Name}
	}
	if len(p.Arguments) == 0 {
		p.Arguments = json.RawMessage("{}")
	}
	if p.Name == toolFind {
		return s.find(p.Arguments)
	}
	return s.runCommand(ctx, p.Arguments)
}

// runCommand is run_command: it runs any command find_command can list and refuses the rest.
func (s *Server) runCommand(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	var a struct {
		ID     string          `json:"id"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(raw, &a); err != nil || a.ID == "" {
		return toolResult("bad_params: run_command needs an id, and params if the command takes any", nil, true), nil
	}
	text := false
	if d, ok := s.Reg.Describe(a.ID); ok {
		switch {
		case d.Secret:
			return toolResult("unavailable: "+a.ID+" takes a key, token or password. Type this in Glossa's Settings; it isn't sent through other apps.", nil, true), nil
		case d.Internal:
			return toolResult("unavailable: "+a.ID+" is only for Glossa's own interface. Use find_command to see what other apps can run.", nil, true), nil
		case d.TextRefused:
			return toolResult("unavailable: "+a.ID+" returns book or Bible text in a form that can't be limited by the text's licence, so it isn't sent through other apps. Use the core tools (read_passage, read_book, search_library) or open it in Glossa.", nil, true), nil
		case d.Text && s.Gate == nil:
			return toolResult("unavailable: "+a.ID+" returns book or Bible text, and no licence check is available to limit it.", nil, true), nil
		}
		text = d.Text
	}
	// The desktop asks before an export overwrites a file; another app gets no such question, so it
	// may not overwrite one.
	var over struct {
		Replace bool `json:"replace"`
	}
	if a.ID == "export.make" && json.Unmarshal(a.Params, &over) == nil && over.Replace {
		return toolResult("unavailable: other apps can't overwrite a file. Leave out replace, or give a path that doesn't exist yet.", nil, true), nil
	}
	res, err := s.Reg.Run(ctx, s.Env, a.ID, a.Params)
	if err != nil {
		msg := err.Error()
		if ce, ok := err.(*command.Error); ok {
			msg = ce.Code + ": " + ce.Message
			if ce.Code == "unknown_command" {
				if near := s.Reg.Nearest(a.ID, offered); len(near) > 0 {
					msg += ". Did you mean " + strings.Join(near, ", ") + "?"
				}
			}
		}
		return toolResult(msg, nil, true), nil
	}
	if text {
		if res, err = s.Gate(ctx, a.ID, a.Params, res); err != nil {
			return toolResult("unavailable: the licence check of "+a.ID+"'s text failed, so nothing is sent: "+err.Error(), nil, true), nil
		}
	}
	// Other apps are told a picture is there, never given it (ADR 0021).
	b, err := json.Marshal(picture.Redact(res))
	if err != nil {
		return nil, &rpcError{codeInternal, err.Error()}
	}
	var structured any
	if len(b) > 0 && b[0] == '{' {
		structured = json.RawMessage(b)
	}
	return toolResult(string(b), structured, false), nil
}

func toolResult(text string, structured any, isError bool) map[string]any {
	m := map[string]any{
		"content": []any{map[string]any{"type": "text", "text": text}},
		"isError": isError,
	}
	if structured != nil {
		m["structuredContent"] = structured
	}
	return m
}

// ToolInfo describes one tool the server offers, for a caller that is not an MCP client.
type ToolInfo struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
	Writes      bool           `json:"writes"`
}

// Result is what a tool returned: its text, the same as JSON when it is a JSON object, and whether it failed.
type Result struct {
	Text    string
	Data    json.RawMessage
	IsError bool
}

// Tools lists the tools the server offers: the core tools, find_command and run_command.
func (s *Server) Tools() []ToolInfo {
	s.once.Do(s.build)
	out := make([]ToolInfo, len(s.tools))
	for i, t := range s.tools {
		out[i] = ToolInfo{t.Name, t.Description, t.InputSchema, !t.Annotations.ReadOnlyHint}
	}
	return out
}

// Call runs a tool by name as tools/call does, with all its rules (secret, internal and refused commands
// are never run, and book text goes through Gate). The error is for a call that is not valid at all.
func (s *Server) Call(ctx context.Context, name string, args json.RawMessage) (Result, error) {
	s.once.Do(s.build)
	raw, err := json.Marshal(map[string]any{"name": name, "arguments": args})
	if err != nil {
		return Result{}, err
	}
	res, rerr := s.call(ctx, raw)
	if rerr != nil {
		return Result{}, &CallError{Code: rerr.Code, Message: rerr.Message}
	}
	m, _ := res.(map[string]any)
	var out Result
	if c, ok := m["content"].([]any); ok && len(c) > 0 {
		if t, ok := c[0].(map[string]any); ok {
			out.Text, _ = t["text"].(string)
		}
	}
	out.IsError, _ = m["isError"].(bool)
	if d, ok := m["structuredContent"].(json.RawMessage); ok {
		out.Data = d
	}
	return out, nil
}

// CallError is a call that is not valid: an unknown tool or bad arguments.
type CallError struct {
	Code    int
	Message string
}

func (e *CallError) Error() string { return e.Message }
