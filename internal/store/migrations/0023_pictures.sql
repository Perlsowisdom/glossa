-- library.db, schema version 23.
-- Pictures in notes and sermons (ADR 0021, T72).
--
-- `pictures` is what is shared: one row for each picture, named by the SHA-256 of its stored bytes, so the
-- same picture in two notes is one row. It holds no bytes, only what a device needs to know before they
-- arrive (type, size, dimensions). It is an ordinary logged, synced table, so a note that names a picture
-- can be read on a device whose copy of the picture is still on its way. `deleted_at` marks a picture no
-- note or history uses any more; the row stays as a tombstone so the deletion reaches other devices, and
-- adding the same bytes again brings it back.
--
-- `picture_data` is this device's copy of the bytes. It is never logged and never part of a change record
-- (store/remote.go, localOnlyTable); the bytes travel as encrypted blobs, once for each picture (ADR 0013).
CREATE TABLE pictures (
    id         TEXT PRIMARY KEY,                -- SHA-256 of the stored bytes, lower-case hex
    mime       TEXT NOT NULL,                   -- image/png, image/jpeg, image/gif, image/webp or image/svg+xml
    size_bytes INTEGER NOT NULL,
    width      INTEGER NOT NULL DEFAULT 0,      -- pixels (SVG: its viewBox or size; 0 when it says none)
    height     INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    deleted_at INTEGER
);

CREATE TABLE picture_data (
    id   TEXT PRIMARY KEY,                      -- pictures.id
    data BLOB NOT NULL
);

PRAGMA user_version = 23;
