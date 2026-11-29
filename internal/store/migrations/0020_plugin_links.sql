-- library.db, schema version 20.
-- Links a plugin keeps between a Glossa item and the item outside Glossa it matches (ADR 0017): the outside id,
-- a fingerprint of both sides at the last sync, and anything else the plugin wants to remember as JSON.
-- Removing a link never removes an item.
--
-- The plugin declares in plugin.json whether its links are kept per device or in the library. scope is 'device'
-- or 'library': device links are per device, like any_links and obsidian_links, and are never sent to another
-- device (store/remote.go); library links sync like any other row.
CREATE TABLE plugin_links (
    scope       TEXT NOT NULL CHECK (scope IN ('device', 'library')),
    plugin_id   TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('note', 'sermon', 'highlight', 'book')),
    item_id     TEXT NOT NULL,                -- the Glossa item's id
    outside_id  TEXT NOT NULL,                -- the id the plugin knows it by outside Glossa
    fingerprint TEXT NOT NULL DEFAULT '',     -- the plugin's baseline fingerprint at the last sync; '' = unknown
    extra_json  TEXT NOT NULL DEFAULT '{}',   -- whatever else the plugin keeps
    updated_at  INTEGER NOT NULL,             -- Unix milliseconds
    PRIMARY KEY (scope, plugin_id, kind, item_id)
);
CREATE UNIQUE INDEX plugin_links_outside ON plugin_links(scope, plugin_id, outside_id);

PRAGMA user_version = 20;
