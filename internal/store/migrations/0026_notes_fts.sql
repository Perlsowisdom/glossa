-- library.db, schema version 26.
-- Full-text search of notes, so that note search forgives other word forms and misspellings like Bible and
-- book search (package fuzzy).
--
-- notes_fts: each note's title and text, kept in step with notes by the triggers below, deleted notes
-- included (note.search leaves those out). notes_vocab lists the words notes_fts holds. Both are worked out
-- from notes, so they are local only: never logged in the change history, never synced (store/remote.go,
-- localOnlyTable). A note's row is found by note_id rather than rowid, which VACUUM may renumber.
CREATE VIRTUAL TABLE notes_fts USING fts5(note_id UNINDEXED, title, body,
    tokenize='unicode61 remove_diacritics 2');
CREATE VIRTUAL TABLE notes_vocab USING fts5vocab(notes_fts, row);
INSERT INTO notes_fts (note_id, title, body) SELECT id, COALESCE(title, ''), body_md FROM notes;

CREATE TRIGGER notes_fts_insert AFTER INSERT ON notes BEGIN
    INSERT INTO notes_fts (note_id, title, body) VALUES (new.id, COALESCE(new.title, ''), new.body_md);
END;
CREATE TRIGGER notes_fts_update AFTER UPDATE OF id, title, body_md ON notes BEGIN
    DELETE FROM notes_fts WHERE note_id = old.id;
    INSERT INTO notes_fts (note_id, title, body) VALUES (new.id, COALESCE(new.title, ''), new.body_md);
END;
CREATE TRIGGER notes_fts_delete AFTER DELETE ON notes BEGIN
    DELETE FROM notes_fts WHERE note_id = old.id;
END;
