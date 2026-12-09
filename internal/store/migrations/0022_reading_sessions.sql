-- library.db, schema version 22.
-- Reading sessions (T68a, ADR 0009 note): when a book was open and read on this device, and for how long. One row is
-- one stretch of reading: started_at and ended_at are Unix milliseconds, seconds is the time that counted (a book open
-- with the window in front, and the person doing something in the last few minutes).
--
-- The table is per device and local only: its rows are never logged in the change history, never sent to another
-- device by sync and never part of a shared file (store/remote.go, localOnlyTable). Reading time leaves this device only
-- through a plugin the person approved with the "reading" permission.
CREATE TABLE reading_sessions (
    id         TEXT PRIMARY KEY,
    item_id    TEXT NOT NULL,                 -- the library book; no foreign key, so a removed book never blocks
    started_at INTEGER NOT NULL,
    ended_at   INTEGER NOT NULL,
    seconds    INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX reading_sessions_item ON reading_sessions(item_id, ended_at);
CREATE INDEX reading_sessions_ended ON reading_sessions(ended_at);

PRAGMA user_version = 22;
