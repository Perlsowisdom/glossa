package all

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/assistant"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/mcp"
	"github.com/Perlsowisdom/glossa/internal/picture"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// Other programs are told a picture is there and never get it: not the assistant's tools, not MCP's run_command (which the
// local API shares), and the picture commands are the interface's alone.
func TestPicturesAreOnlyPlaceholdersToOtherPrograms(t *testing.T) {
	dir := t.TempDir()
	reg := Registry(dir, secrets.NewMemory())
	t.Cleanup(reg.Close)
	st, err := store.Open(dir + "/library.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	env := &command.Env{Store: st}
	ctx := context.Background()

	png := "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xff\xff?\x00\x05\xfe\x02\xfe\xa7V\x0e\x1d\x00\x00\x00\x00IEND\xaeB`\x82"
	p, err := picture.Add(ctx, st, []byte(png))
	if err != nil {
		t.Fatal(err)
	}
	body := "Notes\n\n" + picture.Ref{ID: p.ID, Caption: "The map"}.Line()
	res, err := reg.Run(ctx, env, "note.create", mustJSON(map[string]any{"title": "T", "body": body}))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(res)
	var note struct {
		ID string `json:"id"`
	}
	json.Unmarshal(b, &note)

	var got struct {
		Body string `json:"body"`
	}
	if err := assistant.RegistryRunner(reg, env)(ctx, "note.get", map[string]any{"id": note.ID}, &got); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Body, "[picture: The map]") || strings.Contains(got.Body, p.ID) {
		t.Errorf("the assistant's tools saw %q", got.Body)
	}

	srv := &mcp.Server{Reg: reg, Env: env, Name: "t", Version: "0"}
	r, err := srv.Call(ctx, "run_command", mustJSON(map[string]any{"id": "note.get", "params": map[string]any{"id": note.ID}}))
	if err != nil {
		t.Fatal(err)
	}
	text, _ := json.Marshal(r)
	if !strings.Contains(string(text), "[picture: The map]") || strings.Contains(string(text), p.ID) {
		t.Errorf("MCP saw %s", text)
	}
	r, _ = srv.Call(ctx, "run_command", mustJSON(map[string]any{"id": "picture.get", "params": map[string]any{"id": p.ID}}))
	text, _ = json.Marshal(r)
	if !strings.Contains(string(text), "only for Glossa's own interface") {
		t.Errorf("picture.get must be internal: %s", text)
	}
	// the interface itself still gets the real text
	res, _ = reg.Run(ctx, env, "note.get", mustJSON(map[string]any{"id": note.ID}))
	b, _ = json.Marshal(res)
	if !strings.Contains(string(b), p.ID) {
		t.Errorf("the interface lost the picture id: %s", b)
	}
	for _, id := range []string{"picture.add", "picture.get", "picture.cleanup"} {
		d, ok := reg.Describe(id)
		if !ok || !d.Internal {
			t.Errorf("%s should be internal", id)
		}
	}
	if d, _ := reg.Describe("picture.add"); !d.Writes {
		t.Error("picture.add changes the library")
	}
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
