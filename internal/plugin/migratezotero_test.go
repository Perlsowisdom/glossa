package plugin

import (
	"context"
	"errors"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

// The first start after the update (T55a step 3): the Zotero plugin is installed, and what the Go connection kept is carried into
// it, once. Everything here runs against fake servers and a fake credential store.

func (g *zRig) prepare() {
	g.t.Helper()
	delete(g.m.prepared, g.env.Store) // the first start of another session
	g.m.Prepare(context.Background(), g.env)
}

func (g *zRig) pluginOn() bool {
	g.t.Helper()
	e, err := g.m.load("zotero")
	if err != nil {
		g.t.Fatal(err)
	}
	return e.State.Enabled
}

func (g *zRig) oldSwitch() (on, had bool) {
	var conn struct {
		Enabled bool `json:"enabled"`
	}
	had = settingJSON(context.Background(), g.env.Store, oldZoteroEnabled, &conn)
	return conn.Enabled, had
}

func (g *zRig) goConnection(on bool, key string) {
	g.t.Helper()
	if err := saveSettingJSON(context.Background(), g.env.Store, oldZoteroEnabled, map[string]bool{"enabled": on}); err != nil {
		g.t.Fatal(err)
	}
	if key != "" {
		if err := g.keys.Set(oldZoteroKeyName, key); err != nil {
			g.t.Fatal(err)
		}
	}
}

func (g *zRig) secret(name string) string {
	v, _ := g.keys.Get(name)
	return v
}

func TestZoteroMovesOverWhenTheConnectionWasSetUp(t *testing.T) {
	g := newZBare(t)
	g.goConnection(true, zSecretKey)
	writeKept(t, g.env, "zotero:"+zKeyA, zKeyA, `{"id":"zotero:`+zKeyA+`","type":"book","title":"Romans","author":[{"family":"Moo","given":"D."}]}`, "Romans")
	g.local.srv.Close() // the Zotero app is not running: the key is what works

	g.prepare()
	if !g.pluginOn() {
		t.Fatal("the plugin was not turned on")
	}
	if g.secret(SecretName("zotero")) != zSecretKey || g.secret(oldZoteroKeyName) != "" {
		t.Errorf("the key was not moved: plugin %q old %q", g.secret(SecretName("zotero")), g.secret(oldZoteroKeyName))
	}
	if on, had := g.oldSwitch(); !had || on {
		t.Error("the old connection is still on")
	}
	// It works as it did: with the key, through zotero.org; and the kept copy is still there, marked as kept.
	s := g.rs.Search(context.Background(), g.env, "", 30)
	var kept, found int
	for _, x := range s.Sources {
		found++
		if x.Kept {
			kept++
		}
	}
	if found != 3 || kept != 1 || len(s.Notes) != 0 {
		t.Errorf("%+v", s)
	}
	if r := g.web.last(); r.header.Get("Zotero-API-Key") != zSecretKey {
		t.Error("the key was not used")
	}

	// Run again, on the same device: nothing changes, and a key saved since is left alone (the marker says it was done).
	g.keys.Set(oldZoteroKeyName, "another-key")
	g.prepare()
	if g.secret(SecretName("zotero")) != zSecretKey || g.secret(oldZoteroKeyName) != "another-key" || !g.pluginOn() {
		t.Error("a second run changed something")
	}
}

func TestZoteroMovesOverNothingWhenItWasNeverSetUp(t *testing.T) {
	g := newZBare(t)
	g.prepare()
	if g.pluginOn() {
		t.Error("the plugin was turned on for someone who never used Zotero")
	}
	if g.secret(SecretName("zotero")) != "" {
		t.Error("a key appeared from nowhere")
	}
	if _, had := g.oldSwitch(); had {
		t.Error("a setting appeared from nowhere")
	}
	var done map[string]bool
	if !settingJSON(context.Background(), g.env.Store, migrationsKey, &done) || !done["zotero"] {
		t.Error("the move was not recorded as done")
	}
	g.prepare()
	if g.pluginOn() {
		t.Error("the second run turned it on")
	}
}

func TestZoteroMovesAKeyEvenWhenTheConnectionWasOff(t *testing.T) {
	g := newZBare(t)
	g.goConnection(false, zSecretKey)
	g.prepare()
	if g.pluginOn() || g.secret(SecretName("zotero")) != zSecretKey || g.secret(oldZoteroKeyName) != "" {
		t.Errorf("plugin on: %v, plugin key %q, old key %q", g.pluginOn(), g.secret(SecretName("zotero")), g.secret(oldZoteroKeyName))
	}
}

func TestZoteroMovesTheSwitchWhenThereWasNoKey(t *testing.T) {
	g := newZBare(t)
	g.goConnection(true, "")
	g.prepare()
	if !g.pluginOn() || g.secret(SecretName("zotero")) != "" {
		t.Error("the switch or the key is wrong")
	}
	if on, _ := g.oldSwitch(); on {
		t.Error("the old connection is still on")
	}
}

// A key the person already saved in the plugin is never replaced, and an old key that is a different one is never deleted.
func TestZoteroNeverReplacesOrLosesAKey(t *testing.T) {
	g := newZBare(t)
	g.keys.Set(SecretName("zotero"), "key-saved-in-the-plugin")
	g.goConnection(true, zSecretKey)
	g.prepare()
	if g.secret(SecretName("zotero")) != "key-saved-in-the-plugin" || g.secret(oldZoteroKeyName) != zSecretKey {
		t.Errorf("plugin %q old %q", g.secret(SecretName("zotero")), g.secret(oldZoteroKeyName))
	}

	// The same key in both places: the old one goes.
	h := newZBare(t)
	h.keys.Set(SecretName("zotero"), zSecretKey)
	h.goConnection(false, zSecretKey)
	h.prepare()
	if h.secret(SecretName("zotero")) != zSecretKey || h.secret(oldZoteroKeyName) != "" {
		t.Error("the same key in both places was not tidied")
	}
}

// If the credential store cannot be written, nothing is lost and the move is tried again at the next start.
func TestZoteroTriesAgainWhenTheKeyCannotBeMoved(t *testing.T) {
	g := newZBare(t)
	g.goConnection(true, zSecretKey)
	broken := &brokenKeys{Memory: g.keys, fail: true}
	g.m.secrets = broken
	g.prepare()
	if g.secret(oldZoteroKeyName) != zSecretKey || g.pluginOn() {
		t.Error("something was lost or half done")
	}
	var done map[string]bool
	if settingJSON(context.Background(), g.env.Store, migrationsKey, &done) && done["zotero"] {
		t.Fatal("the move was recorded as done")
	}
	broken.fail = false
	g.prepare()
	if g.secret(SecretName("zotero")) != zSecretKey || g.secret(oldZoteroKeyName) != "" || !g.pluginOn() {
		t.Errorf("the second try: plugin %q old %q on %v", g.secret(SecretName("zotero")), g.secret(oldZoteroKeyName), g.pluginOn())
	}
}

// brokenKeys is a credential store that cannot save while fail is true.
type brokenKeys struct {
	*secrets.Memory
	fail bool
}

func (b *brokenKeys) Set(name, value string) error {
	if b.fail {
		return errors.New("the keychain is locked")
	}
	return b.Memory.Set(name, value)
}
