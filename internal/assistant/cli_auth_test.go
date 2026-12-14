package assistant

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fakeEmail = "fake.person@example.test"

// authRig is a service whose Claude Code and Codex are this test program, signed in or out by a
// file. The tests never run the real tools.
func authRig(t *testing.T, tool, login string, signedIn bool, opts ...Option) (*rig, string) {
	t.Helper()
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	if signedIn {
		_ = os.WriteFile(state, []byte("x"), 0o600)
	}
	t.Setenv("GLOSSA_FAKE_CLI", tool)
	t.Setenv("GLOSSA_FAKE_STATE", state)
	t.Setenv("GLOSSA_FAKE_LOGIN", login)
	t.Setenv("GLOSSA_FAKE_ARGS", filepath.Join(dir, "args"))
	detect := func(_ context.Context, p Preset) CLIInfo {
		if os.Getenv("GLOSSA_FAKE_MISSING") != "" {
			return CLIInfo{ID: p.ID, Label: p.Label, InstallURL: "https://example.test/install"}
		}
		return CLIInfo{ID: p.ID, Label: p.Label, Found: true, Path: os.Args[0], InstallURL: "https://example.test/install"}
	}
	g := newRig(t, nil, append([]Option{WithDetect(detect)}, opts...)...)
	return g, filepath.Join(dir, "args")
}

func calls(t *testing.T, f string) string {
	b, _ := os.ReadFile(f)
	return strings.TrimSpace(string(b))
}

func TestClaudeStatusSignedInAndOut(t *testing.T) {
	g, _ := authRig(t, "auth-claude", "ok", true)
	var st CLIStatus
	g.must("assistant.cli.status", map[string]any{"id": "claude-code"}, &st)
	if !st.Installed || !st.SignedIn || st.Account != fakeEmail || st.Plan != "max" || st.Method != "claude.ai" {
		t.Fatalf("%+v", st)
	}
	_ = os.Remove(os.Getenv("GLOSSA_FAKE_STATE"))
	st = CLIStatus{}
	g.must("assistant.cli.status", map[string]any{"id": "claude-code"}, &st)
	if !st.Installed || st.SignedIn || st.Account != "" || st.Plan != "" {
		t.Fatalf("signed out: %+v", st)
	}
}

func TestCodexStatus(t *testing.T) {
	g, _ := authRig(t, "auth-codex", "ok", true)
	var st CLIStatus
	g.must("assistant.cli.status", map[string]any{"id": "codex"}, &st)
	if !st.SignedIn || st.Method != "ChatGPT" || st.Account != "" {
		t.Fatalf("%+v", st)
	}
	_ = os.Remove(os.Getenv("GLOSSA_FAKE_STATE"))
	st = CLIStatus{}
	g.must("assistant.cli.status", map[string]any{"id": "codex"}, &st)
	if st.SignedIn || !st.Installed {
		t.Fatalf("%+v", st)
	}
}

func TestStatusWhenNotInstalled(t *testing.T) {
	g, args := authRig(t, "auth-claude", "ok", true)
	t.Setenv("GLOSSA_FAKE_MISSING", "1")
	var st CLIStatus
	g.must("assistant.cli.status", map[string]any{"id": "claude-code"}, &st)
	if st.Installed || st.SignedIn || st.InstallURL == "" || calls(t, args) != "" {
		t.Fatalf("%+v ran %q", st, calls(t, args))
	}
	for _, id := range []string{"claude-code", "codex"} {
		if err := g.run("assistant.cli.sign_in", map[string]any{"id": id}, nil); err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("%s: %v", id, err)
		}
	}
}

func TestSignInReturnsTheNewStatusAndSignOutUndoesIt(t *testing.T) {
	for _, c := range []struct{ tool, id, login, logout string }{
		{"auth-claude", "claude-code", "auth login --claudeai", "auth logout"},
		{"auth-codex", "codex", "login", "logout"},
	} {
		g, args := authRig(t, c.tool, "ok", false)
		var st CLIStatus
		g.must("assistant.cli.sign_in", map[string]any{"id": c.id}, &st)
		if !st.SignedIn {
			t.Fatalf("%s: %+v", c.id, st)
		}
		st = CLIStatus{}
		g.must("assistant.cli.sign_out", map[string]any{"id": c.id}, &st)
		if st.SignedIn || !st.Installed {
			t.Fatalf("%s: %+v", c.id, st)
		}
		got := calls(t, args)
		if !strings.Contains(got, c.login+"\n") || !strings.HasSuffix(got, c.logout+"\n"+statusLine(c.id)) {
			t.Fatalf("%s ran:\n%s", c.id, got)
		}
	}
}

func statusLine(id string) string {
	if id == "codex" {
		return "login status"
	}
	return "auth status --json"
}

func TestSignInAskingForInputIsAPlainErrorNotAHang(t *testing.T) {
	for _, mode := range []string{"stdin", "prompt"} {
		g, _ := authRig(t, "auth-claude", mode, false, WithAuthTimes(time.Minute, 300*time.Millisecond))
		start := time.Now()
		err := g.run("assistant.cli.sign_in", map[string]any{"id": "claude-code"}, nil)
		if err == nil || !strings.Contains(err.Error(), "terminal") || !strings.Contains(err.Error(), "claude auth login --claudeai") {
			t.Fatalf("%s: %v", mode, err)
		}
		if time.Since(start) > 20*time.Second {
			t.Fatalf("%s took %v", mode, time.Since(start))
		}
		if strings.Contains(err.Error(), fakeEmail) {
			t.Fatalf("the account reached the error: %v", err)
		}
	}
}

func TestSignInFailureNamesTheCommandNotTheToolsOutput(t *testing.T) {
	g, _ := authRig(t, "auth-codex", "fail", false)
	err := g.run("assistant.cli.sign_in", map[string]any{"id": "codex"}, nil)
	if err == nil || !strings.Contains(err.Error(), "codex login") || strings.Contains(err.Error(), fakeEmail) {
		t.Fatalf("%v", err)
	}
}

func TestSignInTimesOut(t *testing.T) {
	g, _ := authRig(t, "auth-claude", "hang", false, WithAuthTimes(500*time.Millisecond, time.Minute))
	err := g.run("assistant.cli.sign_in", map[string]any{"id": "claude-code"}, nil)
	if err == nil || !strings.Contains(err.Error(), "did not finish") || !strings.Contains(err.Error(), "claude auth login --claudeai") {
		t.Fatalf("%v", err)
	}
}

func TestSignInCanBeCancelled(t *testing.T) {
	g, _ := authRig(t, "auth-claude", "hang", false)
	done := make(chan error, 1)
	go func() { done <- g.run("assistant.cli.sign_in", map[string]any{"id": "claude-code"}, nil) }()
	var stopped map[string]bool
	for i := 0; i < 100; i++ {
		time.Sleep(50 * time.Millisecond)
		g.must("assistant.cli.cancel", map[string]any{"id": "claude-code"}, &stopped)
		if stopped["stopped"] {
			break
		}
	}
	if !stopped["stopped"] {
		t.Fatal("nothing was waiting")
	}
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "cancelled") {
			t.Fatalf("%v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the sign-in did not stop")
	}
	g.must("assistant.cli.cancel", map[string]any{"id": "claude-code"}, &stopped)
	if stopped["stopped"] {
		t.Fatal("nothing should be left waiting")
	}
}

func TestOtherToolsAreRefused(t *testing.T) {
	g, args := authRig(t, "auth-claude", "ok", false)
	for _, cmd := range []string{"status", "sign_in", "sign_out", "cancel"} {
		for _, id := range []string{"claude", "openai", "local", "../claude", ""} {
			if err := g.run("assistant.cli."+cmd, map[string]any{"id": id}, nil); err == nil {
				t.Fatalf("%s %q was allowed", cmd, id)
			}
		}
	}
	if calls(t, args) != "" {
		t.Fatalf("a tool ran: %s", calls(t, args))
	}
}

func TestStatusParsingIgnoresWhatItDoesNotKnow(t *testing.T) {
	var st CLIStatus
	parseClaudeStatus(&st, []byte(`{"loggedIn":true,"email":42,"subscriptionType":null,"new":[1]}`))
	if !st.SignedIn || st.Account != "" || st.Plan != "" {
		t.Fatalf("%+v", st)
	}
	st = CLIStatus{}
	parseClaudeStatus(&st, []byte("not json"))
	parseCodexStatus(&st, "Logged in using an API key - sk-abc***xyz", true)
	if !st.SignedIn || st.Method != "API key" || strings.Contains(st.Account+st.Plan+st.Method, "sk-") {
		t.Fatalf("%+v", st)
	}
}
