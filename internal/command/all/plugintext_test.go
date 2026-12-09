package all

import (
	"slices"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/assistant"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

// A plugin with text.read reads through bible.read, book.section and search.query, so the licence gate must have a rule for each,
// and the manager must have been given the gate and the local API's open.
func TestPluginsAreGivenTheLicenceGateAndTheLocalOpen(t *testing.T) {
	_, pm, _ := RegistryFull(t.TempDir(), secrets.NewMemory())
	if pm.TextGate == nil || pm.Open == nil {
		t.Fatal("the plugin manager has no text gate or no open")
	}
	gated := assistant.GatedTextCommands()
	for _, id := range []string{"bible.read", "book.section", "search.query"} {
		if !slices.Contains(gated, id) {
			t.Errorf("the licence gate has no rule for %s, which glossa.text reads through", id)
		}
	}
}
