package plugin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// Items runs the library commands a plugin's items permissions allow. The plugin host only ever asks for the
// commands listed in items.go; there is no delete among them.
type Items interface {
	Run(ctx context.Context, id string, params any) (json.RawMessage, error)
}

// Books adds a book to the library for a plugin (books.add). It can only add: there is nothing here that changes or removes a book.
type Books interface {
	Add(ctx context.Context, b NewBook) (AddedBook, error)
}

// Link is what a plugin remembers about one item.
type Link struct {
	Kind        string          `json:"kind"`
	ItemID      string          `json:"itemId"`
	OutsideID   string          `json:"outsideId"`
	Fingerprint string          `json:"fingerprint"`
	Extra       json.RawMessage `json:"extra"`
	UpdatedAt   int64           `json:"updatedAt"`
}

// Links keeps a plugin's links. scope is "device" or "library".
type Links interface {
	Get(ctx context.Context, scope, plugin, kind, itemID string) (*Link, error)
	List(ctx context.Context, scope, plugin, kind string) ([]Link, error)
	// ListPrefix lists the links of one kind whose item id starts with prefix.
	ListPrefix(ctx context.Context, scope, plugin, kind, prefix string) ([]Link, error)
	// Batch makes, changes and removes several links in one step: all of them, or none.
	Batch(ctx context.Context, scope, plugin string, set []Link, remove []LinkKey) error
	Set(ctx context.Context, scope, plugin string, l Link) error
	Remove(ctx context.Context, scope, plugin, kind, itemID string) error
}

// LinkKey names one link.
type LinkKey struct {
	Kind   string `json:"kind"`
	ItemID string `json:"itemId"`
}

// Settings keeps a plugin's settings as one JSON object per plugin and scope.
type Settings interface {
	Load(ctx context.Context, plugin, scope string) (map[string]json.RawMessage, error)
	Save(ctx context.Context, plugin, scope string, values map[string]json.RawMessage) error
}

// Secret is the one credential-store slot of a plugin.
type Secret struct {
	Store secrets.Store
}

// SecretName is the credential-store name of a plugin's slot.
func SecretName(plugin string) string { return "plugin." + plugin + ".secret" }

// Folder says which folder the person picked for a plugin ("" for none).
type Folder interface {
	Path(ctx context.Context, plugin string) (string, error)
}

// NetConfig tunes the network a plugin may use. Zero values are the defaults.
type NetConfig struct {
	Transport   http.RoundTripper // for tests: replaces the real network
	Rate        float64           // requests a second (default 5)
	Burst       int               // requests that may go at once (default 5)
	MaxResponse int64             // bytes (default 8 MB)
	MaxRequest  int64             // bytes (default 5 MB)
	Timeout     time.Duration     // for one request (default 30 s)
	// HostMap sends a declared host to a program on this computer, for tests: "readwise.io" -> "127.0.0.1:41234".
	// Only an address on this computer is ever used (see ParseHostMap).
	HostMap map[string]string
	// Sleep replaces the wait used for a service's Retry-After and Backoff, and Now the clock they are measured on (tests).
	Sleep func(context.Context, time.Duration) error
	Now   func() time.Time
}

// StoreLinks keeps links in library.db (the plugin_links table).
type StoreLinks struct{ Store *store.Store }

const linkSelect = `SELECT kind, item_id, outside_id, fingerprint, extra_json, updated_at FROM plugin_links`

func scanLink(sc interface{ Scan(...any) error }) (Link, error) {
	var l Link
	var extra string
	if err := sc.Scan(&l.Kind, &l.ItemID, &l.OutsideID, &l.Fingerprint, &extra, &l.UpdatedAt); err != nil {
		return l, err
	}
	l.Extra = json.RawMessage(extra)
	return l, nil
}

func (s StoreLinks) Get(ctx context.Context, scope, plugin, kind, itemID string) (*Link, error) {
	l, err := scanLink(s.Store.QueryRow(ctx, linkSelect+` WHERE scope = ? AND plugin_id = ? AND kind = ? AND item_id = ?`, scope, plugin, kind, itemID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s StoreLinks) List(ctx context.Context, scope, plugin, kind string) ([]Link, error) {
	return s.ListPrefix(ctx, scope, plugin, kind, "")
}

func (s StoreLinks) ListPrefix(ctx context.Context, scope, plugin, kind, prefix string) ([]Link, error) {
	q := linkSelect + ` WHERE scope = ? AND plugin_id = ?`
	args := []any{scope, plugin}
	if kind != "" {
		q += ` AND kind = ?`
		args = append(args, kind)
	}
	if prefix != "" {
		q += ` AND substr(item_id, 1, ?) = ?`
		args = append(args, len([]rune(prefix)), prefix)
	}
	rows, err := s.Store.Query(ctx, q+` ORDER BY kind, item_id LIMIT 20000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Link{}
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s StoreLinks) keys(ctx context.Context, q string, args ...any) ([]store.Row, error) {
	rows, err := s.Store.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []store.Row
	for rows.Next() {
		var scope, plugin, kind, id string
		if err := rows.Scan(&scope, &plugin, &kind, &id); err != nil {
			return nil, err
		}
		out = append(out, store.Row{"scope": scope, "plugin_id": plugin, "kind": kind, "item_id": id})
	}
	return out, rows.Err()
}

// Set makes or changes a link. Another item holding the same outside id loses its link, so an outside item
// has one match.
func (s StoreLinks) Set(ctx context.Context, scope, plugin string, l Link) error {
	return s.Batch(ctx, scope, plugin, []Link{l}, nil)
}

// Batch makes, changes and removes links in one write: all of them, or none. As with Set, another item holding
// an outside id that is set here loses its link.
func (s StoreLinks) Batch(ctx context.Context, scope, plugin string, set []Link, remove []LinkKey) error {
	var others []store.Row
	for _, l := range set {
		o, err := s.keys(ctx, `SELECT scope, plugin_id, kind, item_id FROM plugin_links WHERE scope = ? AND plugin_id = ? AND outside_id = ? AND NOT (kind = ? AND item_id = ?)`,
			scope, plugin, l.OutsideID, l.Kind, l.ItemID)
		if err != nil {
			return err
		}
		others = append(others, o...)
	}
	return s.Store.Write(ctx, "plugin.link", func(tx *store.Tx) error {
		gone := map[[2]string]bool{}
		for _, k := range others {
			id := [2]string{str(k["kind"]), str(k["item_id"])}
			if gone[id] {
				continue
			}
			gone[id] = true
			if err := tx.Delete("plugin_links", k); err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
		}
		for _, r := range remove {
			key := store.Row{"scope": scope, "plugin_id": plugin, "kind": r.Kind, "item_id": r.ItemID}
			if _, err := tx.Get("plugin_links", key); errors.Is(err, store.ErrNotFound) {
				continue
			} else if err != nil {
				return err
			}
			if err := tx.Delete("plugin_links", key); err != nil {
				return err
			}
		}
		for _, l := range set {
			if err := putLink(tx, scope, plugin, l); err != nil {
				return err
			}
		}
		return nil
	})
}

func putLink(tx *store.Tx, scope, plugin string, l Link) error {
	extra := string(l.Extra)
	if extra == "" || extra == "null" {
		extra = "{}"
	}
	key := store.Row{"scope": scope, "plugin_id": plugin, "kind": l.Kind, "item_id": l.ItemID}
	fields := store.Row{"outside_id": l.OutsideID, "fingerprint": l.Fingerprint, "extra_json": extra, "updated_at": time.Now().UnixMilli()}
	if _, err := tx.Get("plugin_links", key); errors.Is(err, store.ErrNotFound) {
		row := store.Row{"scope": scope, "plugin_id": plugin, "kind": l.Kind, "item_id": l.ItemID}
		for k, v := range fields {
			row[k] = v
		}
		return tx.Create("plugin_links", row)
	} else if err != nil {
		return err
	}
	return tx.Update("plugin_links", key, fields)
}

// Remove removes one link. It never touches an item.
func (s StoreLinks) Remove(ctx context.Context, scope, plugin, kind, itemID string) error {
	return s.Store.Write(ctx, "plugin.unlink", func(tx *store.Tx) error {
		key := store.Row{"scope": scope, "plugin_id": plugin, "kind": kind, "item_id": itemID}
		if _, err := tx.Get("plugin_links", key); errors.Is(err, store.ErrNotFound) {
			return nil
		}
		return tx.Delete("plugin_links", key)
	})
}

// RemoveAll removes every link of a plugin (Settings → Plugins → Remove, when the person chooses to drop them).
func (s StoreLinks) RemoveAll(ctx context.Context, plugin string) error {
	keys, err := s.keys(ctx, `SELECT scope, plugin_id, kind, item_id FROM plugin_links WHERE plugin_id = ?`, plugin)
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	return s.Store.Write(ctx, "plugin.unlink_all", func(tx *store.Tx) error {
		for _, k := range keys {
			if err := tx.Delete("plugin_links", k); err != nil {
				return err
			}
		}
		return nil
	})
}

// CountLinks says how many links a plugin has.
func (s StoreLinks) CountLinks(ctx context.Context, plugin string) (int, error) {
	var n int
	err := s.Store.QueryRow(ctx, `SELECT COUNT(*) FROM plugin_links WHERE plugin_id = ?`, plugin).Scan(&n)
	return n, err
}

// StoreSettings keeps plugin settings in library.db: per library as "plugin.settings.<id>", per device as
// "plugin.device.<id>" (a per-device setting never syncs; see store/remote.go).
type StoreSettings struct{ Store *store.Store }

func settingKey(plugin, scope string) string {
	if scope == "library" {
		return "plugin.settings." + plugin
	}
	return "plugin.device." + plugin
}

func (s StoreSettings) Load(ctx context.Context, plugin, scope string) (map[string]json.RawMessage, error) {
	var raw string
	err := s.Store.QueryRow(ctx, `SELECT value_json FROM settings WHERE key = ?`, settingKey(plugin, scope)).Scan(&raw)
	out := map[string]json.RawMessage{}
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return map[string]json.RawMessage{}, nil // damaged: start again
	}
	return out, nil
}

func (s StoreSettings) Save(ctx context.Context, plugin, scope string, values map[string]json.RawMessage) error {
	raw, err := json.Marshal(values)
	if err != nil {
		return err
	}
	key := settingKey(plugin, scope)
	return s.Store.Write(ctx, "plugin.settings", func(tx *store.Tx) error {
		k := store.Row{"key": key}
		if _, err := tx.Get("settings", k); errors.Is(err, store.ErrNotFound) {
			return tx.Create("settings", store.Row{"key": key, "value_json": string(raw)})
		} else if err != nil {
			return err
		}
		return tx.Update("settings", k, store.Row{"value_json": string(raw)})
	})
}

// DeleteSettings removes a plugin's settings rows (Remove).
func (s StoreSettings) DeleteSettings(ctx context.Context, plugin string) error {
	return s.Store.Write(ctx, "plugin.settings", func(tx *store.Tx) error {
		for _, scope := range []string{"device", "library"} {
			k := store.Row{"key": settingKey(plugin, scope)}
			if _, err := tx.Get("settings", k); err == nil {
				if err := tx.Delete("settings", k); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
