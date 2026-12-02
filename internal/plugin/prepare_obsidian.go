package plugin

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/safefolder"
)

// What the Go connection to Obsidian kept, and where. Written down here so the plugin can read it, whatever happens to the Go code
// (T51b removes it): these are the names it used in library.db. All of it is per device, because a vault path belongs to one computer.
const (
	oldObsidianEnabled = "connect.obsidian"        // {"enabled": bool}
	oldObsidianConfig  = "connect.obsidian.config" // {"vault": "C:\\Vault", "subfolder": "Glossa"} ("" is the default, "." the vault itself)
	oldObsidianSync    = "connect.obsidian.sync"   // {"export": {at, written, unchanged}, "import": {at, created, updated, unchanged}}
)

// migrateObsidian carries what the Go connection to Obsidian kept into the Obsidian plugin, once per device:
//   - the vault folder and the folder in it, and when notes were last exported and imported;
//   - every obsidian_links row into the plugin's links (kept on this device, as they were), with the path, the fingerprint of the note as
//     Glossa last wrote it and the one of the file, so the first sync sees no false change;
//   - the plugin turned on, and the old connection turned off, when the connection was on (two writers would make two files).
//
// It never loses a link: a link the plugin already has is never overwritten and never displaced, obsidian_links is left in place, unused,
// for one release, and the marker is written last, so a run that stopped half way is run again.
func (m *Manager) migrateObsidian(ctx context.Context, env *command.Env) error {
	var done map[string]bool
	if !settingJSON(ctx, env.Store, migrationsKey, &done) {
		done = map[string]bool{}
	}
	if done["obsidian"] {
		return nil
	}
	if _, err := m.load("obsidian"); err != nil {
		return nil // removed on this device: nothing to carry into; tried again if it is added back
	}
	var conn struct {
		Enabled bool `json:"enabled"`
	}
	hadConn := settingJSON(ctx, env.Store, oldObsidianEnabled, &conn)
	var cfg struct {
		Vault     string `json:"vault"`
		Subfolder string `json:"subfolder"`
	}
	settingJSON(ctx, env.Store, oldObsidianConfig, &cfg)
	var last struct {
		Export json.RawMessage `json:"export"`
		Import json.RawMessage `json:"import"`
	}
	settingJSON(ctx, env.Store, oldObsidianSync, &last)

	// Settings: only what the plugin does not already have.
	st := StoreSettings{Store: env.Store}
	vals, err := st.Load(ctx, "obsidian", "device")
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
	if cfg.Vault != "" {
		// The vault, and the id of the folder the links belong to: the plugin forgets its links when the vault it finds is another one.
		if _, has := vals["vault"]; !has {
			put("vault", cfg.Vault)
			put("vaultId", safefolder.ID(cfg.Vault))
		}
		if cfg.Subfolder != "" {
			put("subfolder", cfg.Subfolder)
		}
	}
	for key, raw := range map[string]json.RawMessage{"lastExport": last.Export, "lastImport": last.Import} {
		var l struct {
			At string `json:"at"`
		}
		if len(raw) > 0 && json.Unmarshal(raw, &l) == nil && l.At != "" {
			if _, has := vals[key]; !has {
				vals[key] = raw
			}
		}
	}
	if err := st.Save(ctx, "obsidian", "device", vals); err != nil {
		return err
	}

	if err := m.carryObsidianLinks(ctx, env); err != nil {
		return err
	}
	if hadConn && conn.Enabled {
		if _, err := m.setEnabled(ctx, env, "obsidian", true); err != nil {
			return err
		}
		if err := saveSettingJSON(ctx, env.Store, oldObsidianEnabled, map[string]bool{"enabled": false}); err != nil {
			return err
		}
	}
	done["obsidian"] = true
	return saveSettingJSON(ctx, env.Store, migrationsKey, done)
}

// carryObsidianLinks copies each obsidian_links row into plugin_links (device scope), unless the plugin has that link already or its path or
// its note is held by another link. The plugin keeps the fingerprint of Glossa's side in the link's fingerprint and the file's in its extra ("f").
func (m *Manager) carryObsidianLinks(ctx context.Context, env *command.Env) error {
	held, err := env.Store.Query(ctx, `SELECT kind, item_id, outside_id FROM plugin_links WHERE scope = 'device' AND plugin_id = 'obsidian'`)
	if err != nil {
		return err
	}
	outside, item := map[string]bool{}, map[string]bool{}
	for held.Next() {
		var kind, id, out string
		if err := held.Scan(&kind, &id, &out); err != nil {
			held.Close()
			return err
		}
		outside[out], item[kind+"/"+id] = true, true
	}
	if err := held.Err(); err != nil {
		held.Close()
		return err
	}
	held.Close()

	rows, err := env.Store.Query(ctx, `SELECT kind, item_id, path, glossa_hash, file_hash FROM obsidian_links ORDER BY path`)
	if err != nil {
		return err
	}
	var old []Link
	for rows.Next() {
		var kind, id, path, g, f string
		if err := rows.Scan(&kind, &id, &path, &g, &f); err != nil {
			rows.Close()
			return err
		}
		extra, _ := json.Marshal(map[string]string{"f": f})
		old = append(old, Link{Kind: kind, ItemID: id, OutsideID: path, Fingerprint: g, Extra: extra})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	links := StoreLinks{Store: env.Store}
	var batch []Link
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := links.Batch(ctx, "device", "obsidian", batch, nil)
		batch = batch[:0]
		return err
	}
	for _, l := range old {
		if outside[l.OutsideID] || item[l.Kind+"/"+l.ItemID] {
			if !outside[l.OutsideID] || !item[l.Kind+"/"+l.ItemID] {
				slog.Warn("an Obsidian link was not carried over: another link holds its note or its file", "kind", l.Kind)
			}
			continue
		}
		outside[l.OutsideID], item[l.Kind+"/"+l.ItemID] = true, true
		batch = append(batch, l)
		if len(batch) >= carryChunk {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}
