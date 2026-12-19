package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// The first start after an update. Prepare installs the plugins that ship with Glossa, once, and moves what the
// connections it replaces kept into them. It runs the first time the library is used in a session (any plugin
// command, and the runner's sync at start, call it), so the app itself runs nothing at start.

// Prepare is called before anything uses plugins. It is safe to call often and to run twice.
func (m *Manager) Prepare(ctx context.Context, env *command.Env) {
	if env == nil || env.Store == nil {
		return
	}
	m.prepMu.Lock()
	defer m.prepMu.Unlock()
	if m.prepared[env.Store] {
		return
	}
	m.prepared[env.Store] = true
	m.ensureBuiltIns(ctx, env)
	if err := m.migrateAny(ctx, env); err != nil {
		slog.Warn("could not carry Any over to its plugin; it will be tried again next time", "error", err)
		delete(m.prepared, env.Store)
	}
	if err := m.migrateReadwise(ctx, env); err != nil {
		slog.Warn("could not carry Readwise over to its plugin; it will be tried again next time", "error", err)
		delete(m.prepared, env.Store)
	}
	if err := m.migrateObsidian(ctx, env); err != nil {
		slog.Warn("could not carry Obsidian over to its plugin; it will be tried again next time", "error", err)
		delete(m.prepared, env.Store)
	}
	if err := m.migrateZotero(ctx, env); err != nil {
		slog.Warn("could not carry Zotero over to its plugin; it will be tried again next time", "error", err)
		delete(m.prepared, env.Store)
	}
	if err := m.migrateFolderSync(ctx, env); err != nil {
		slog.Warn("could not carry folder sync over to its plugin; sync goes on through the folder and it will be tried again next time", "error", err)
		delete(m.prepared, env.Store)
	}
}

// builtinSeen is the file that remembers which built-in plugins were offered on this device, so one that was
// removed stays removed until the person adds it back.
func (m *Manager) builtinSeenPath() string { return filepath.Join(m.dir, "builtin-seen.json") }

func (m *Manager) loadSeen() map[string]bool {
	var list []string
	_ = readJSON(m.builtinSeenPath(), &list)
	out := map[string]bool{}
	for _, id := range list {
		out[id] = true
	}
	return out
}

func (m *Manager) saveSeen(seen map[string]bool) {
	var list []string
	for id := range seen {
		list = append(list, id)
	}
	sort.Strings(list)
	b, _ := json.Marshal(list)
	_ = os.MkdirAll(m.dir, 0o755)
	_ = os.WriteFile(m.builtinSeenPath(), b, 0o644)
}

// ensureBuiltIns installs each built-in plugin the first time it is seen on this device. It stays off until the
// person turns it on (or a migration does, for a connection that was on).
func (m *Manager) ensureBuiltIns(ctx context.Context, env *command.Env) {
	if m.builtin == nil {
		return
	}
	seen := m.loadSeen()
	changed := false
	for _, b := range m.builtins() {
		if seen[b.ID] {
			continue
		}
		seen[b.ID], changed = true, true
		if _, err := m.load(b.ID); err == nil {
			continue // already installed (by Add back, or an earlier version)
		}
		if _, err := m.addBack(ctx, env, IDParams{ID: b.ID}); err != nil {
			slog.Warn("could not install a plugin that ships with Glossa", "plugin", b.ID, "error", err)
			delete(seen, b.ID)
		}
	}
	if changed {
		m.saveSeen(seen)
	}
}

// What the Go connection to Any kept, and where. Written down here because the Go code is gone: these are the names
// it used in library.db and the credential store.
const (
	oldAnyEnabled = "connect.any"         // {"enabled": bool}
	oldAnyAddress = "connect.any.address" // {"address": "http://127.0.0.1:31310", "manual": bool}
	oldAnyPairing = "connect.any.pairing" // {"paired": bool, "account": "...", "key": "..."}
	oldAnySpace   = "connect.any.space"   // {"space_id": "...", "name": "..."}
	oldAnyKeyName = "connect.any.key"     // the credential store (an older version saved a key here)
	migrationsKey = "plugin.device.migrations"
)

func settingJSON(ctx context.Context, s *store.Store, key string, out any) bool {
	var raw string
	if err := s.QueryRow(ctx, `SELECT value_json FROM settings WHERE key = ?`, key).Scan(&raw); err != nil {
		return false
	}
	return json.Unmarshal([]byte(raw), out) == nil
}

func saveSettingJSON(ctx context.Context, s *store.Store, key string, v any) error {
	raw, _ := json.Marshal(v)
	return s.Write(ctx, "plugin.migrate", func(tx *store.Tx) error {
		k := store.Row{"key": key}
		if _, err := tx.Get("settings", k); errors.Is(err, store.ErrNotFound) {
			return tx.Create("settings", store.Row{"key": key, "value_json": string(raw)})
		} else if err != nil {
			return err
		}
		return tx.Update("settings", k, store.Row{"value_json": string(raw)})
	})
}

// migrateAny carries what the Go connection to Any kept into the Any plugin, once:
//   - the address (typed, or where Any was found), the chosen space and the pairing, into the plugin's settings;
//   - the key, from its old credential-store name to the plugin's slot, and the old one removed;
//   - every any_links row into the plugin's device links, with both baselines, so the first sync sees no false change;
//   - the plugin turned on, when the connection was on.
//
// It never loses a link: any_links is left as it is (and is unused), a link the plugin already has is never
// overwritten, and the marker is written last, so a run that stopped half way is run again.
func (m *Manager) migrateAny(ctx context.Context, env *command.Env) error {
	var done map[string]bool
	if !settingJSON(ctx, env.Store, migrationsKey, &done) {
		done = map[string]bool{}
	}
	if done["any"] {
		return nil
	}
	e, err := m.load("any")
	if err != nil {
		return nil // removed on this device: nothing to carry into; tried again if it is added back
	}
	var conn struct {
		Enabled bool `json:"enabled"`
	}
	hadConn := settingJSON(ctx, env.Store, oldAnyEnabled, &conn)
	var addr struct {
		Address string `json:"address"`
		Manual  bool   `json:"manual"`
	}
	settingJSON(ctx, env.Store, oldAnyAddress, &addr)
	var pair struct {
		Paired  bool   `json:"paired"`
		Account string `json:"account"`
		Key     string `json:"key"`
	}
	settingJSON(ctx, env.Store, oldAnyPairing, &pair)
	var space struct {
		SpaceID string `json:"space_id"`
		Name    string `json:"name"`
	}
	settingJSON(ctx, env.Store, oldAnySpace, &space)

	// Settings: only what the plugin does not already have.
	st := StoreSettings{Store: env.Store}
	vals, err := st.Load(ctx, "any", "device")
	if err != nil {
		return err
	}
	put := func(k string, v any) {
		if _, has := vals[k]; has {
			return
		}
		raw, _ := json.Marshal(v)
		vals[k] = raw
	}
	asked := e.State.AskedPort
	if a, port, ok := carriedAddress(addr.Address, addr.Manual, e.Manifest.Permissions); ok {
		if addr.Manual || !declaredPort(e.Manifest.Permissions, port) {
			if _, has := vals["address"]; !has {
				raw, _ := json.Marshal(a)
				vals["address"], asked = raw, port
			}
		} else {
			put("found", a)
		}
	}
	if pair.Paired {
		put("paired", map[string]any{"paired": true, "account": pair.Account})
	}
	if space.SpaceID != "" {
		put("space", map[string]any{"id": space.SpaceID, "name": space.Name})
	}
	if err := st.Save(ctx, "any", "device", vals); err != nil {
		return err
	}
	if asked != e.State.AskedPort {
		e.State.AskedPort = asked
		if err := m.save(e); err != nil {
			return err
		}
	}

	// The key: from its old name in the credential store (or the old pairing record) to the plugin's slot.
	if m.secrets != nil {
		if have, _ := m.secrets.Get(SecretName("any")); have == "" {
			old, _ := m.secrets.Get(oldAnyKeyName)
			if old == "" {
				old = pair.Key
			}
			if old != "" {
				if err := m.secrets.Set(SecretName("any"), old); err != nil {
					return err
				}
			}
		}
		if err := m.secrets.Delete(oldAnyKeyName); err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return err
		}
	}

	if err := m.carryAnyLinks(ctx, env); err != nil {
		return err
	}
	if hadConn && conn.Enabled {
		if _, err := m.setEnabled(ctx, env, "any", true); err != nil {
			return err
		}
	}
	done["any"] = true
	return saveSettingJSON(ctx, env.Store, migrationsKey, done)
}

// carriedAddress cleans an address the Go connection kept ("http://127.0.0.1:31310") into host:port.
func carriedAddress(address string, manual bool, perms []string) (string, int, bool) {
	if strings.TrimSpace(address) == "" {
		return "", 0, false
	}
	clean, port, err := CleanLoopback(address)
	if err != nil {
		return "", 0, false
	}
	return clean, port, true
}

func declaredPort(perms []string, port int) bool {
	return slices.Contains(perms, "net:loopback:"+strconv.Itoa(port))
}

// carryAnyLinks copies each any_links row into plugin_links (device scope), unless the plugin has that link already.
// The fingerprints are the ones the Go connection kept, which the plugin computes the same way, so nothing looks
// changed on the first sync.
func (m *Manager) carryAnyLinks(ctx context.Context, env *command.Env) error {
	rows, err := env.Store.Query(ctx, `SELECT kind, item_id, space_id, object_id, glossa_hash, any_hash, any_modified, synced_at FROM any_links`)
	if err != nil {
		return err
	}
	type row struct {
		kind, item, space, object, g, a, mod string
		at                                   int64
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.kind, &r.item, &r.space, &r.object, &r.g, &r.a, &r.mod, &r.at); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	links := StoreLinks{Store: env.Store}
	for _, r := range list {
		have, err := links.Get(ctx, "device", "any", r.kind, r.item)
		if err != nil {
			return err
		}
		if have != nil {
			continue
		}
		extra, _ := json.Marshal(map[string]any{"s": r.space, "o": r.object, "g": r.g, "a": r.a, "m": r.mod, "t": "", "map": map[string]string{}, "at": r.at})
		fp := r.g + "." + r.a
		if len(fp) > 500 {
			fp = fp[:500]
		}
		if err := links.Set(ctx, "device", "any", Link{Kind: r.kind, ItemID: r.item, OutsideID: r.space + "/" + r.object, Fingerprint: fp, Extra: extra}); err != nil {
			return err
		}
	}
	return nil
}
