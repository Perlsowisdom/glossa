package mobile

import (
	"encoding/json"
	"strings"
	"testing"

	"go.uber.org/goleak"
)

func TestStartRunClose(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	c, err := Start(t.TempDir(), "UTC", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	list, err := c.Commands()
	if err != nil || !strings.Contains(list, `"bible.read"`) {
		t.Fatalf("Commands: %v", err)
	}
	out, err := c.Run("bible.modules", "{}")
	if err != nil || !json.Valid([]byte(out)) {
		t.Fatalf("bible.modules: %q, %v", out, err)
	}
	if _, err := c.Run("no.such", "{}"); err == nil {
		t.Fatal("an unknown command must fail")
	}
}
