-- library.db, schema version 27.
-- Books the person removed from the library (library.remove_items). The scan must not bring them back while
-- their file is still in a library folder, even after the book is deleted for good from the bin, so the file's
-- place is kept here: the folder and the path inside it. No book text is kept.
--
-- item_id says which book it was, so the bin can list removed books; it is not a foreign key, because the
-- book may be purged while this row stays. Like files, this table describes one device's disk: it is logged
-- but never synced (store/remote.go, perDeviceTable).
CREATE TABLE ignored_files (
    folder_id  TEXT NOT NULL REFERENCES library_folders(id),
    rel_path   TEXT NOT NULL,
    item_id    TEXT NOT NULL,
    removed_at INTEGER NOT NULL,
    PRIMARY KEY (folder_id, rel_path)
);
CREATE INDEX ignored_files_item ON ignored_files(item_id);
