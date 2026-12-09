package all

import (
	"regexp"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/assistant"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/mcp"
)

var (
	idRE    = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*(\.[a-z][a-z0-9]*(_[a-z0-9]+)*){1,2}$`)
	snakeRE = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
)

// secretNames are parameter names that mean a secret. cite.* uses "key" for a citation key, and
// plugin.set_setting for a settings field's name (it refuses a secret field).
var secretNames = map[string]bool{"key": true, "token": true, "secret": true, "password": true}

func walk(s *command.Schema, path string, f func(path, name string, s *command.Schema)) {
	if s == nil {
		return
	}
	for k, v := range s.Properties {
		f(path+k, k, v)
		walk(v, path+k+".", f)
	}
	walk(s.Items, path, f)
}

// TestEveryCommandFollowsTheRules checks the rules for all registered commands: the id format, every
// parameter named in snake_case and described, one spelling of licence, and a secret or internal command
// never reachable over MCP.
func TestEveryCommandFollowsTheRules(t *testing.T) {
	reg := Registry(t.TempDir(), secrets.NewMemory())
	list := reg.List()
	if len(list) < 200 {
		t.Fatalf("only %d commands registered", len(list))
	}
	for _, d := range list {
		if !idRE.MatchString(d.ID) {
			t.Errorf("%s: an id is area.verb or area.thing.verb, each segment lower snake_case", d.ID)
		}
		if strings.TrimSpace(d.Summary) == "" {
			t.Errorf("%s: no summary", d.ID)
		}
		secretParam := false
		walk(d.Params, "", func(path, name string, s *command.Schema) {
			if !snakeRE.MatchString(name) {
				t.Errorf("%s: parameter %s is not snake_case", d.ID, path)
			}
			if strings.TrimSpace(s.Description) == "" {
				t.Errorf("%s: parameter %s has no description", d.ID, path)
			}
			if strings.Contains(name, "license") {
				t.Errorf("%s: parameter %s: spell it licence", d.ID, path)
			}
			if secretNames[name] && !strings.HasPrefix(d.ID, "cite.") && d.ID != "plugin.set_setting" {
				secretParam = true
			}
		})
		if secretParam && !d.Secret {
			t.Errorf("%s takes a key, token or password but is not marked secret", d.ID)
		}
		if strings.Contains(d.ID, "license") {
			t.Errorf("%s: spell it licence", d.ID)
		}
		if (d.Secret || d.Internal) && mcp.Offered(d) {
			t.Errorf("%s is secret or internal but reachable over MCP", d.ID)
		}
		if d.TextRefused && mcp.Offered(d) {
			t.Errorf("%s is refused over MCP but offered", d.ID)
		}
		if !d.Secret && !d.Internal && !d.TextRefused && !mcp.Offered(d) {
			t.Errorf("%s is not offered over MCP though it is not secret, internal or refused", d.ID)
		}
	}
	for _, id := range []string{"apibible.set_key", "sync.unlock", "plugin.set_secret", "dbl.set_credentials", "connect.set_key", "assistant.config.set"} {
		if d, ok := reg.Describe(id); !ok || !d.Secret {
			t.Errorf("%s must be marked secret", id)
		}
	}
	for _, id := range []string{"app.info", "assistant.chat", "problems.log", "plugin.invoke", "connect.sync.start", "localapi.settings", "localapi.answer", "book.place", "book.set_place", "book.reading_beat", "book.reading_sessions"} {
		if d, ok := reg.Describe(id); !ok || !d.Internal {
			t.Errorf("%s must be marked internal", id)
		}
	}
	for _, id := range []string{"apibible.clear_key", "backup.create", "plugin.install"} {
		if d, _ := reg.Describe(id); !d.Writes {
			t.Errorf("%s changes things, so it must say it writes", id)
		}
	}
}

// TestEveryTextCommandIsGatedOrRefusedOverMCP checks that a command marked as returning book or Bible text
// either has a licence gate for run_command (assistant.TextGate) or is refused over MCP, and never both.
func TestEveryTextCommandIsGatedOrRefusedOverMCP(t *testing.T) {
	reg := Registry(t.TempDir(), secrets.NewMemory())
	gated := map[string]bool{}
	for _, id := range assistant.GatedTextCommands() {
		gated[id] = true
		if d, ok := reg.Describe(id); !ok || !d.Text {
			t.Errorf("%s has a licence gate but is not a marked text command", id)
		}
	}
	marked := 0
	for _, d := range reg.List() {
		if !d.Text {
			continue
		}
		marked++
		switch {
		case d.TextRefused && gated[d.ID]:
			t.Errorf("%s is both refused and gated over MCP", d.ID)
		case !d.TextRefused && !gated[d.ID]:
			t.Errorf("%s returns book or Bible text but has no licence gate and is not refused over MCP", d.ID)
		}
	}
	if marked < 20 {
		t.Errorf("only %d text commands are marked", marked)
	}
}
