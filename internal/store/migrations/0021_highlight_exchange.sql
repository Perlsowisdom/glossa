-- library.db, schema version 21.
-- Highlights are exchanged in the Readium Annotations format (ADR 0018, T57a).
--
-- Orange, strikethrough and outline need no change to highlights: style is free text, and the new ones are written
-- "orange", "orange-strikethrough", "orange-outline" (any colour with -underline, -strikethrough or -outline). Every
-- existing highlight stays exactly as it is.

-- What a highlight carries that Glossa has no column for: the id it had in the file it came from (so importing the
-- same file twice adds nothing twice), its note and tags, and every field and selector Glossa does not know, kept
-- as JSON so a file can pass through Glossa without losing anything.
CREATE TABLE highlight_extras (
    highlight_id  TEXT PRIMARY KEY REFERENCES highlights(id),
    annotation_id TEXT NOT NULL DEFAULT '',
    note_md       TEXT NOT NULL DEFAULT '',
    tags_json     TEXT NOT NULL DEFAULT '[]',
    extra_json    TEXT NOT NULL DEFAULT '{}',
    updated_at    INTEGER NOT NULL
);
CREATE INDEX highlight_extras_annotation ON highlight_extras(annotation_id) WHERE annotation_id <> '';

-- Highlights from a file that could not be placed in the book: the whole annotation, to read its words and to keep
-- what it carried. item_id is the book; it is NULL for a Bible, whose module is named in source.
CREATE TABLE unplaced_highlights (
    id              TEXT PRIMARY KEY,
    item_id         TEXT REFERENCES items(id),
    source          TEXT NOT NULL DEFAULT '',
    text            TEXT NOT NULL DEFAULT '',
    annotation_json TEXT NOT NULL,
    reason          TEXT NOT NULL DEFAULT '',
    created_at      INTEGER NOT NULL
);
CREATE INDEX unplaced_highlights_item ON unplaced_highlights(item_id);

-- Which library book a file's "about" record was confirmed to be, so the person is asked once. The key is an
-- identifier ("isbn:9780...") or the book's title and author as the file gives them.
CREATE TABLE annotation_matches (
    match_key    TEXT PRIMARY KEY,
    item_id      TEXT NOT NULL REFERENCES items(id),
    confirmed_at INTEGER NOT NULL
);

PRAGMA user_version = 21;
