package plugin

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

// What the Go connection to Zotero kept, and where. Written down here so the plugin can read it, whatever happens to the Go
// code (T55b removes it): these are the names it used in library.db and the credential store.
const (
	oldZoteroEnabled = "connect.zotero"     // {"enabled": bool}, per device
	oldZoteroKeyName = "connect.zotero.key" // the credential store: the zotero.org key
)

// migrateZotero carries what the Go connection to Zotero kept into the Zotero plugin, once per device:
//   - the zotero.org key, from its old credential-store name to the plugin's slot, and the old one removed (only once the
//     plugin's slot holds it: a key the person already saved in the plugin is never replaced, and an old key that is not the
//     same as that one is left where it is rather than deleted);
//   - the plugin turned on, and the old connection turned off, when the connection was on (two sources of the same sources
//     would list each item twice).
//
// The plugin has no other settings (the addresses the Go connection read from the environment were for tests). The copies kept in
// cite_items stay as they are, and keys stay "zotero:<item key>", so a document that cites a source renders as before, from the
// kept copy when Zotero cannot be reached. The marker is written last, so a run that stopped half way is run again; it is safe
// to run twice, and on every device that has the synced tables, because each device moves its own key and its own switch.
func (m *Manager) migrateZotero(ctx context.Context, env *command.Env) error {
	var done map[string]bool
	if !settingJSON(ctx, env.Store, migrationsKey, &done) {
		done = map[string]bool{}
	}
	if done["zotero"] {
		return nil
	}
	if _, err := m.load("zotero"); err != nil {
		return nil // removed on this device: nothing to carry into; tried again if it is added back
	}
	var conn struct {
		Enabled bool `json:"enabled"`
	}
	hadConn := settingJSON(ctx, env.Store, oldZoteroEnabled, &conn)

	if m.secrets != nil {
		if err := m.moveZoteroKey(); err != nil {
			return err
		}
	}
	if hadConn && conn.Enabled {
		if _, err := m.setEnabled(ctx, env, "zotero", true); err != nil {
			return err
		}
		if err := saveSettingJSON(ctx, env.Store, oldZoteroEnabled, map[string]bool{"enabled": false}); err != nil {
			return err
		}
	}
	done["zotero"] = true
	return saveSettingJSON(ctx, env.Store, migrationsKey, done)
}

func (m *Manager) moveZoteroKey() error {
	old, _ := m.secrets.Get(oldZoteroKeyName)
	if old == "" {
		return nil
	}
	have, _ := m.secrets.Get(SecretName("zotero"))
	if have == "" {
		if err := m.secrets.Set(SecretName("zotero"), old); err != nil {
			return err
		}
		have = old
	}
	if have != old {
		slog.Warn("the Zotero key from the connection was not moved: the plugin already has a key of its own")
		return nil
	}
	if err := m.secrets.Delete(oldZoteroKeyName); err != nil && !errors.Is(err, secrets.ErrNotFound) {
		return err
	}
	return nil
}
