-- library.db, schema version 25.
-- The rolling cap on how much of a work goes to online AI models (T118, ADR 0029).
--
-- ai_sends: one row for each stretch of a work's text that was sent to an online model: the work (work_kind
-- 'book' with the library item's id, or 'module' with the Bible or reference work's id), the characters
-- sent and when (Unix milliseconds). Rows older than a year are deleted when the library opens. The table is per
-- device and local only: never logged in the change history, never synced (store/remote.go, localOnlyTable).
-- work_sizes: the size of a work's text in characters, worked out once and kept.
CREATE TABLE ai_sends (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    work_kind TEXT NOT NULL,
    work_id   TEXT NOT NULL,
    chars     INTEGER NOT NULL,
    sent_at   INTEGER NOT NULL
);
CREATE INDEX ai_sends_work ON ai_sends(work_kind, work_id, sent_at);
CREATE TABLE work_sizes (
    work_kind TEXT NOT NULL,
    work_id   TEXT NOT NULL,
    chars     INTEGER NOT NULL,
    PRIMARY KEY (work_kind, work_id)
) WITHOUT ROWID;

-- The cap the person set on a book's licence (see licence.Licence.AICap); NULL means the default.
ALTER TABLE licences ADD COLUMN ai_cap_percent REAL;
ALTER TABLE licences ADD COLUMN ai_cap_days INTEGER;
ALTER TABLE licences ADD COLUMN ai_cap_confirmed TEXT;

PRAGMA user_version = 25;
