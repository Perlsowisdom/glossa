# Folder sync

The sync plugin that ships with Glossa. It is built from the TypeScript in `src/`: edit the source, run `npm run build` in
`plugins/`, and commit the result in `internal/plugin/builtin/foldersync/`; a test fails when the two differ.

## What it does

Glossa keeps its encrypted sync files in a `Glossa Sync` folder inside a folder you choose. Your own sync service (OneDrive, Dropbox,
Google Drive, iCloud, Syncthing) copies that folder between your devices; Glossa does the rest. The plugin only makes, replaces
and deletes those files by name. Everything that protects your library stays in Glossa: the encryption and your sync password, the
change records, the merge rules and the bin rules. The plugin never sees your notes, your password or a key, and Glossa refuses
to give it permissions that would let it.

## What it never does

It never uses the network, never writes outside the `Glossa Sync` folder, and never follows a link (a shortcut or junction) out of
the folder you chose. It cannot read or change anything else on the computer.

## Writing another sync plugin

A plugin of kind `sync` answers the same six calls (`list`, `read`, `create`, `replace`, `remove`, `removeAll`); see
`docs/plugins.md`. This one is the smallest example: it passes each call to `glossa.syncFolder`.

## In Glossa

Its folder is set on its own page under Settings → Plugins; Settings → Sync links there. If it is removed, sync keeps its password and
history and says so; Settings → Sync offers "Add Folder sync back and choose the folder", which puts it back and asks for the
folder again.
