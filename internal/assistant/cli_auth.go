package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// Subscription sign-in through the tools (T96, ADR 0011 addendum).
//
// Glossa never signs in to Claude or ChatGPT itself and never reads, copies or keeps what Claude
// Code or Codex keep to stay signed in. It only runs the person's own, installed tool, which does
// its own sign-in (and opens the browser itself): `claude auth status --json`, `claude auth login
// --claudeai`, `claude auth logout`, and for Codex `codex login status`, `codex login`, `codex logout`
// (the commands in Codex's public documentation, github.com/openai/codex). Nothing the tool prints
// is logged or put in an error: the account name goes only to the Model page, in the result.

// CLIStatus is whether a command-line tool is installed and signed in.
type CLIStatus struct {
	ID         string `json:"id" desc:"claude-code or codex"`
	Label      string `json:"label"`
	Installed  bool   `json:"installed"`
	SignedIn   bool   `json:"signedIn"`
	Account    string `json:"account,omitempty" desc:"Who the tool is signed in as, when it says so"`
	Plan       string `json:"plan,omitempty" desc:"The subscription, only when the tool says so"`
	Method     string `json:"method,omitempty" desc:"How it is signed in (a subscription or an API key), when the tool says so"`
	InstallURL string `json:"install_url,omitempty"`
}

// authKind is the tool's own commands.
type authKind struct {
	status, login, logout []string
	terminal, logoutTerm  string // what to type in a terminal, shown when the tool needs one
}

var authKinds = map[string]authKind{
	"claude-code": {
		status:   []string{"auth", "status", "--json"},
		login:    []string{"auth", "login", "--claudeai"},
		logout:   []string{"auth", "logout"},
		terminal: "claude auth login --claudeai", logoutTerm: "claude auth logout",
	},
	"codex": {
		status:   []string{"login", "status"},
		login:    []string{"login"},
		logout:   []string{"logout"},
		terminal: "codex login", logoutTerm: "codex logout",
	},
}

const (
	statusTimeout = 20 * time.Second
	defaultSignIn = 5 * time.Minute
)

// authTimes are the waits, replaced in tests.
type authTimes struct {
	signIn time.Duration // how long a sign-in may wait for the person at the browser
	prompt time.Duration // if set (tests only), how long a question on the tool's output may stand before it is taken as needing a terminal
}

// WithAuthTimes changes how long sign-in waits, for tests.
func WithAuthTimes(signIn, prompt time.Duration) Option {
	return func(s *service) { s.times = authTimes{signIn, prompt} }
}

type authState struct {
	mu      sync.Mutex
	running map[string]context.CancelFunc
}

type CLIIDParams struct {
	ID string `json:"id" required:"true" desc:"claude-code or codex"`
}

func (s *service) authTarget(ctx context.Context, p CLIIDParams) (Preset, authKind, CLIInfo, error) {
	k, ok := authKinds[p.ID]
	if !ok {
		return Preset{}, k, CLIInfo{}, command.Errorf("invalid", "%q is not a tool Glossa signs in through. Use claude-code or codex.", p.ID)
	}
	for _, pr := range Presets {
		if pr.ID == p.ID && pr.CLI {
			return pr, k, s.detect(ctx, pr), nil
		}
	}
	return Preset{}, k, CLIInfo{}, command.Errorf("invalid", "%q is not a tool Glossa signs in through.", p.ID)
}

func (s *service) cliStatus(ctx context.Context, _ *command.Env, p CLIIDParams) (CLIStatus, error) {
	pr, k, info, err := s.authTarget(ctx, p)
	if err != nil {
		return CLIStatus{}, err
	}
	return s.statusOf(ctx, pr, k, info), nil
}

// statusOf asks the tool. A tool that cannot answer counts as signed out; the answer never holds more
// than the account, plan and method the tool itself names.
func (s *service) statusOf(ctx context.Context, pr Preset, k authKind, info CLIInfo) CLIStatus {
	st := CLIStatus{ID: pr.ID, Label: pr.Label, InstallURL: info.InstallURL}
	if !info.Found {
		return st
	}
	st.Installed = true
	ctx, stop := context.WithTimeout(ctx, statusTimeout)
	defer stop()
	cmd := exec.CommandContext(ctx, info.Path, k.status...)
	cmd.Env = toolEnv(info.Path)
	var out, errb bytes.Buffer
	cmd.Stdout = &limitWriter{w: &out, n: 64 << 10}
	cmd.Stderr = &limitWriter{w: &errb, n: 64 << 10}
	prepare(cmd)
	cmd.WaitDelay = 3 * time.Second
	runErr := cmd.Run()
	if pr.ID == "codex" {
		parseCodexStatus(&st, out.String()+"\n"+errb.String(), runErr == nil)
	} else {
		parseClaudeStatus(&st, out.Bytes())
	}
	return st
}

// parseClaudeStatus reads `claude auth status --json`: loggedIn, authMethod and, when signed in,
// email and subscriptionType. A field that is missing or of another kind is ignored.
func parseClaudeStatus(st *CLIStatus, out []byte) {
	var m map[string]json.RawMessage
	if json.Unmarshal(bytes.TrimSpace(out), &m) != nil {
		return
	}
	str := func(k string) string {
		var v string
		if json.Unmarshal(m[k], &v) != nil {
			return ""
		}
		return strings.TrimSpace(v)
	}
	var in bool
	if json.Unmarshal(m["loggedIn"], &in) != nil || !in {
		return
	}
	st.SignedIn = true
	st.Account = str("email")
	st.Plan = str("subscriptionType")
	if st.Plan == "" {
		st.Plan = str("plan")
	}
	st.Method = str("authMethod")
}

// parseCodexStatus reads `codex login status`: it exits 0 and says "Logged in using ChatGPT" or
// "Logged in using an API key" (with the key hidden; that part is never kept), or says it is not
// logged in. Codex names no account.
func parseCodexStatus(st *CLIStatus, text string, ok bool) {
	low := strings.ToLower(text)
	if !ok || strings.Contains(low, "not logged in") || !strings.Contains(low, "logged in") {
		return
	}
	st.SignedIn = true
	switch {
	case strings.Contains(low, "chatgpt"):
		st.Method = "ChatGPT"
	case strings.Contains(low, "api key"):
		st.Method = "API key"
	}
}

// asksForInput is a line the tool ends on without a newline, or ends with a colon or question mark,
// that reads like a request for something typed or pasted.
var asksForInput = regexp.MustCompile(`(?i)\b(paste|enter|type|input|press|code|password|passphrase|email)\b.*[:?>]\s*$`)

// tail keeps the end of what a tool prints, for noticing a question it waits on.
type tail struct {
	mu   sync.Mutex
	buf  []byte
	seen int // bytes written so far
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seen += len(b)
	t.buf = append(t.buf, b...)
	if len(t.buf) > 512 {
		t.buf = t.buf[len(t.buf)-512:]
	}
	return len(b), nil
}

// asking reports whether the last line looks like a question, and how much has been printed.
func (t *tail) asking() (bool, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := strings.TrimRight(string(t.buf), " \t\r\n")
	if i := strings.LastIndexAny(s, "\r\n"); i >= 0 {
		s = s[i+1:]
	}
	return asksForInput.MatchString(s), t.seen
}

func needsTerminal(label, cmd string) *command.Error {
	return command.Errorf("unavailable", "%s needs a terminal to sign in from here. Open a terminal and run: %s. When it finishes, choose Refresh.", label, cmd)
}

func (s *service) cliSignIn(ctx context.Context, _ *command.Env, p CLIIDParams) (CLIStatus, error) {
	pr, k, info, err := s.authTarget(ctx, p)
	if err != nil {
		return CLIStatus{}, err
	}
	if !info.Found {
		return CLIStatus{}, command.Errorf("unavailable", "%s was not found on this computer. Install it (%s), then try again.", pr.Label, info.InstallURL)
	}
	s.auth.mu.Lock()
	if s.auth.running == nil {
		s.auth.running = map[string]context.CancelFunc{}
	}
	if s.auth.running[pr.ID] != nil {
		s.auth.mu.Unlock()
		return CLIStatus{}, command.Errorf("unavailable", "Signing in to %s is already waiting for you. Finish it in your browser, or cancel it first.", pr.Label)
	}
	total := s.times.signIn
	if total <= 0 {
		total = defaultSignIn
	}
	// Off unless set (tests): Claude Code's own login may show a "paste the code" line while it waits for the
	// browser, so a standing question is not by itself a sign it needs a terminal. Stdin is empty, the wait is
	// capped, and the person can cancel.
	gap := s.times.prompt
	rctx, cancel := context.WithTimeout(ctx, total)
	s.auth.running[pr.ID] = cancel
	s.auth.mu.Unlock()
	defer func() {
		cancel()
		s.auth.mu.Lock()
		delete(s.auth.running, pr.ID)
		s.auth.mu.Unlock()
	}()

	// Standard input is empty (the null device): a tool that asks a question gets the end of input
	// at once rather than waiting for a keyboard nobody is at.
	cmd := exec.CommandContext(rctx, info.Path, k.login...)
	cmd.Env = toolEnv(info.Path)
	var seen tail
	cmd.Stdout, cmd.Stderr = &seen, &seen
	prepare(cmd) // no console window on Windows
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Start(); err != nil {
		return CLIStatus{}, command.Errorf("unavailable", "Could not start %s. Run %s in a terminal instead.", pr.Label, k.terminal)
	}
	asked := make(chan struct{})
	done := make(chan struct{})
	go func() { // a question the tool leaves standing means it wants a keyboard
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		var since time.Time
		last := -1
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			if gap <= 0 {
				continue
			}
			q, n := seen.asking()
			if !q || n != last {
				since, last = time.Now(), n
				continue
			}
			if time.Since(since) >= gap {
				close(asked)
				cancel()
				return
			}
		}
	}()
	werr := cmd.Wait()
	close(done)

	select {
	case <-asked:
		return CLIStatus{}, needsTerminal(pr.Label, k.terminal)
	default:
	}
	if errors.Is(rctx.Err(), context.DeadlineExceeded) {
		return CLIStatus{}, command.Errorf("unavailable", "Sign-in to %s did not finish within %s. Try again, or run %s in a terminal.", pr.Label, human(total), k.terminal)
	}
	if rctx.Err() != nil { // the person's Cancel, or the app closing
		return CLIStatus{}, command.Errorf("cancelled", "Sign-in to %s was cancelled.", pr.Label)
	}
	st := s.statusOf(ctx, pr, k, info)
	if werr != nil && !st.SignedIn {
		return CLIStatus{}, command.Errorf("unavailable", "%s could not sign in from here. Run %s in a terminal, then choose Refresh.", pr.Label, k.terminal)
	}
	return st, nil
}

func human(d time.Duration) string {
	if d >= time.Minute && d%time.Minute == 0 {
		n := int(d / time.Minute)
		if n == 1 {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", n)
	}
	return d.Round(time.Second).String()
}

func (s *service) cliCancel(ctx context.Context, _ *command.Env, p CLIIDParams) (map[string]bool, error) {
	if _, _, _, err := s.authTarget(ctx, p); err != nil {
		return nil, err
	}
	s.auth.mu.Lock()
	stop := s.auth.running[p.ID]
	s.auth.mu.Unlock()
	if stop == nil {
		return map[string]bool{"stopped": false}, nil
	}
	stop()
	return map[string]bool{"stopped": true}, nil
}

func (s *service) cliSignOut(ctx context.Context, _ *command.Env, p CLIIDParams) (CLIStatus, error) {
	pr, k, info, err := s.authTarget(ctx, p)
	if err != nil {
		return CLIStatus{}, err
	}
	if !info.Found {
		return CLIStatus{}, command.Errorf("unavailable", "%s was not found on this computer.", pr.Label)
	}
	lctx, stop := context.WithTimeout(ctx, statusTimeout)
	defer stop()
	cmd := exec.CommandContext(lctx, info.Path, k.logout...)
	cmd.Env = toolEnv(info.Path)
	prepare(cmd)
	cmd.WaitDelay = 3 * time.Second
	werr := cmd.Run()
	st := s.statusOf(ctx, pr, k, info)
	if st.SignedIn {
		if werr != nil {
			return CLIStatus{}, command.Errorf("unavailable", "%s did not sign out. Run %s in a terminal.", pr.Label, k.logoutTerm)
		}
	}
	return st, nil
}
