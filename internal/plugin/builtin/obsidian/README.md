# Obsidian

The Obsidian plugin for Glossa. It ships with Glossa (turn it on under Settings → Plugins) and is built from the TypeScript in
`src/`. Edit the source, run `npm run build` in `plugins/`, and commit the result in `internal/plugin/builtin/obsidian/`; a test
fails when the two differ.

## What it does

- **Works on a folder on this computer.** Choose your vault folder in the card. Notes and sermons go into one folder of it (the
  default is “Glossa”; type another name, or a dot for the vault itself). Choosing another vault forgets which notes were linked to
  files; the files stay where they are. *Check the vault* says whether the folder can be used.
- **Sends notes and sermons as Markdown.** One file each, named after the title (names Windows, macOS and Linux all accept, and that
  Obsidian can link to; two notes with one title get “Title (2)”). The front matter has the title, `glossa_id`, `glossa_kind`,
  passages, tags, and created and updated dates. *Send to Obsidian* is in a note's or sermon's menu (it says *Update in Obsidian* once
  it has a file). *Export all notes and sermons* and *Choose what to export…* write many at once.
- **Brings files in as notes.** *Import* reads the chosen folder, *Import from another folder…* lets you pick a folder of the vault, and
  *Import the whole vault* reads all of it. The front matter's title, tags and passages are used when present, otherwise the file name
  is the title. `[[Wikilinks]]` become plain words and `![[embeds]]` stay as text. A file Glossa wrote maps back to the same note (found
  again by `glossa_id` if it was renamed or moved in Obsidian). Folders that start with a dot (`.obsidian`, `.git`, `.trash`) are not
  read. Other front matter in a file is kept as it was when Glossa rewrites the file.
- **Keeps both sides in step.** Each side is compared with what it was at the last sync. Only Glossa changed: the file is rewritten.
  Only the file changed: the note is updated. Both changed: nothing is changed, and the note goes to the list that needs you, where
  you choose *Use Obsidian's text*, *Keep Glossa's text* or *Keep both*. *Sync with Obsidian now* does this for every note that has a
  file and brings in new files from the folder; it uses the shared sync summary, the list that needs you and “Last synced”.
  *Export all notes and sermons* runs the same sync and also sends the notes that have no file yet. The sync when Glossa opens starts
  off (turn it on in the card).

## What it keeps

One link for each note or sermon that has a file (the file's path, what Glossa's side said and what the file said at the last sync),
kept on this computer: a vault path belongs to one computer. The folder in the vault, which vault the links belong to, and when notes
were last exported and imported are settings on this computer too.

## What it never does

It never uses the network, never writes outside the vault folder, never follows a link (a shortcut or junction) out of it, and never
deletes or renames a file. A file that was deleted in Obsidian is written again by the next export of its note.
