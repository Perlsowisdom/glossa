package plugin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

// What the Go connection to Readwise kept, and where. Written down here so the plugin can read it, whatever happens to the Go code
// (T50b removes it): these are the names it used in library.db and the credential store.
const (
	oldReadwiseEnabled = "connect.readwise"      // {"enabled": bool}, per device
	oldReadwiseLast    = "connect.readwise.sync" // {"at", "sources", "highlights", "notes_new", "notes_updated"}, per device
	oldReadwiseKeyName = "connect.readwise.key"  // the credential store
)

const carryChunk = 500

// migrateReadwise carries what the Go connection to Readwise kept into the Readwise plugin, once per device:
//   - the token, from its old credential-store name to the plugin's slot, and the old one removed;
//   - the time of the last import, so the next import asks only for what changed;
//   - every readwise_sources row and its readwise_highlights rows into the plugin's links (kept with the library, as they were), with
//     the state, the hash of the note as Glossa last wrote it, the details of the source and each highlight's text, so the first import
//     sees no false change and a note the person kept or deleted stays so;
//   - the plugin turned on, and the old connection turned off, when the connection was on (two importers would make two notes).
//
// It never loses a link: a link the plugin already has (from this device or another that did this first) is never overwritten and never
// displaced, readwise_sources and readwise_highlights are left in place, unused, for one release, and the marker is written last, so a run
// that stopped half way is run again. It is safe on two devices that both have the synced tables.
func (m *Manager) migrateReadwise(ctx context.Context, env *command.Env) error {
	var done map[string]bool
	if !settingJSON(ctx, env.Store, migrationsKey, &done) {
		done = map[string]bool{}
	}
	if done["readwise"] {
		return nil
	}
	if _, err := m.load("readwise"); err != nil {
		return nil // removed on this device: nothing to carry into; tried again if it is added back
	}
	var conn struct {
		Enabled bool `json:"enabled"`
	}
	hadConn := settingJSON(ctx, env.Store, oldReadwiseEnabled, &conn)

	// The last import: only when the plugin has none of its own.
	st := StoreSettings{Store: env.Store}
	vals, err := st.Load(ctx, "readwise", "device")
	if err != nil {
		return err
	}
	var last json.RawMessage
	if _, has := vals["last"]; !has {
		var raw string
		if env.Store.QueryRow(ctx, `SELECT value_json FROM settings WHERE key = ?`, oldReadwiseLast).Scan(&raw) == nil {
			var l struct {
				At string `json:"at"`
			}
			if json.Unmarshal([]byte(raw), &l) == nil && l.At != "" {
				last = json.RawMessage(raw)
			}
		}
	}
	if last != nil {
		vals["last"] = last
		if err := st.Save(ctx, "readwise", "device", vals); err != nil {
			return err
		}
	}

	// The token.
	if m.secrets != nil {
		if have, _ := m.secrets.Get(SecretName("readwise")); have == "" {
			if old, _ := m.secrets.Get(oldReadwiseKeyName); old != "" {
				if err := m.secrets.Set(SecretName("readwise"), old); err != nil {
					return err
				}
			}
		}
		if err := m.secrets.Delete(oldReadwiseKeyName); err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return err
		}
	}

	if err := m.carryReadwiseLinks(ctx, env); err != nil {
		return err
	}
	if hadConn && conn.Enabled {
		if _, err := m.setEnabled(ctx, env, "readwise", true); err != nil {
			return err
		}
		if err := saveSettingJSON(ctx, env.Store, oldReadwiseEnabled, map[string]bool{"enabled": false}); err != nil {
			return err
		}
	}
	done["readwise"] = true
	return saveSettingJSON(ctx, env.Store, migrationsKey, done)
}

// carryReadwiseLinks copies each readwise_sources and readwise_highlights row into the plugin's links (kept with the library),
// unless the plugin has that link already or the outside item or the Glossa item is taken by another link.
func (m *Manager) carryReadwiseLinks(ctx context.Context, env *command.Env) error {
	links := StoreLinks{Store: env.Store}
	outside, item := map[string]bool{}, map[string]bool{}
	held, err := env.Store.Query(ctx, `SELECT kind, item_id, outside_id FROM plugin_links WHERE scope = 'library' AND plugin_id = 'readwise'`)
	if err != nil {
		return err
	}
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
	var batch []Link
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := links.Batch(ctx, "library", "readwise", batch, nil)
		batch = batch[:0]
		return err
	}
	add := func(l Link) error {
		if outside[l.OutsideID] || item[l.Kind+"/"+l.ItemID] {
			if !outside[l.OutsideID] || !item[l.Kind+"/"+l.ItemID] {
				slog.Warn("a Readwise link was not carried over: another link holds its note or its source", "kind", l.Kind)
			}
			return nil
		}
		outside[l.OutsideID], item[l.Kind+"/"+l.ItemID] = true, true
		batch = append(batch, l)
		if len(batch) >= carryChunk {
			return flush()
		}
		return nil
	}

	type src struct{ id, note, item, state, hash, meta string }
	var srcs []src
	rows, err := env.Store.Query(ctx, `SELECT source_id, note_id, item_id, state, body_hash, meta_json FROM readwise_sources ORDER BY source_id`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var s src
		var it sql.NullString
		if err := rows.Scan(&s.id, &s.note, &it, &s.state, &s.hash, &s.meta); err != nil {
			rows.Close()
			return err
		}
		s.item = it.String
		srcs = append(srcs, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, s := range srcs {
		extra := map[string]any{"st": s.state}
		if json.Valid([]byte(s.meta)) {
			extra["m"] = json.RawMessage(s.meta)
		}
		if s.item != "" {
			extra["b"] = s.item
		}
		raw, _ := json.Marshal(extra)
		if err := add(Link{Kind: "note", ItemID: s.note, OutsideID: "source:" + s.id, Fingerprint: s.hash, Extra: raw}); err != nil {
			return err
		}
	}

	hrows, err := env.Store.Query(ctx, `SELECT highlight_id, source_id, block, loc, at, updated_at FROM readwise_highlights ORDER BY source_id, highlight_id`)
	if err != nil {
		return err
	}
	type hl struct {
		id, source, block, at, updated string
		loc                            int64
	}
	var hls []hl
	for hrows.Next() {
		var h hl
		if err := hrows.Scan(&h.id, &h.source, &h.block, &h.loc, &h.at, &h.updated); err != nil {
			hrows.Close()
			return err
		}
		hls = append(hls, h)
	}
	if err := hrows.Err(); err != nil {
		hrows.Close()
		return err
	}
	hrows.Close()
	for _, h := range hls {
		raw, _ := json.Marshal(map[string]any{"b": h.block, "l": h.loc, "a": h.at, "u": h.updated})
		if err := add(Link{Kind: "highlight", ItemID: h.source + "/" + h.id, OutsideID: "highlight:" + h.id, Extra: raw}); err != nil {
			return err
		}
	}
	return flush()
}
