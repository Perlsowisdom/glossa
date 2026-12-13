# 0021: Pictures in notes and sermons are kept once in the library and synced as encrypted blobs

Status: Accepted (accepted by the user on 12 December 2026; the user's request, bug list of 9 December 2026, item E8; built in T72). Builds on ADR 0004, 0005, 0010, 0013 and 0015.

## Context

Notes and sermons could hold text, tables, ink and verses, but not a picture (for example a diagram). The user decided
that pictures are kept in the library and synced, encrypted, with a size limit for each picture.

## Decision

**Storing.**
- A picture is stored once, named by the SHA-256 of its stored bytes. A note refers to it by that id, so the same picture in
  two notes is one picture.
- **A table, not files in the library folder.** `pictures` (id, type, size, width, height, created, deleted) holds the
  description and is an ordinary logged, synced table; `picture_data` holds this device's bytes and is local only (never
  logged, never in a change record). The library stays one SQLite file, so backup, the scratch library of tests and a copy of
  the library need no second folder to keep in step, a write is one transaction, and "do I have the bytes?" is one query. Files
  would need their own crash and rename handling and a place the user can break by tidying.
- Accepted: PNG, JPEG, GIF, WebP and SVG, recognised by their bytes, not their name. The limit is **10 MB** for each picture,
  checked on the file as given and again on what is stored; a larger one is refused with the limit named. A picture of more
  than about 64 million pixels is refused too (a small file can decode to a huge bitmap). Image sizes are read with the Go
  standard library; there is no new dependency.
- Location data goes: the Exif and XMP of a JPEG and the text and Exif chunks of a PNG are removed before the hash is taken.
- **SVG is cleaned, and only the clean copy is kept** (so it is the one that is hashed, synced and exported). The file is read
  as XML and written again from an allow-list of drawing elements and presentation attributes. Dropped: `script`, `style`,
  `foreignObject`, animation elements, `feImage`, every element from another namespace, every `on*` attribute, every attribute
  not on the list, comments, processing instructions and DOCTYPE. `<a>` keeps its children and loses the link. A link
  (`href`) is kept only as `#id` inside the file or as an embedded PNG, JPEG, GIF or WebP data URI; `url(...)` is kept only as
  `url(#id)`; any `javascript:`, `data:`, `http(s):` or `file:` elsewhere drops the attribute. It is shown through an `<img>`, so
  even a missed script could not run.
- **Adding a picture is a logged command** (`picture.add`, ADR 0004), as are `picture.cleanup` and the restore after a sync.
  These commands are internal (`policy.go`): only Glossa's own interface runs them.

**In the text.** A picture is one Markdown line, `![caption](picture:<id>?w=<width>)`. The width (pixels, from dragging the
corner) is optional. Other Markdown readers show the caption as a broken image, which is honest.

**Syncing.**
- The `pictures` rows travel in the change files like any table. The bytes travel as blobs through the same code that moves
  books (ADR 0013), named by the SHA-256 of the picture, each piece compressed and encrypted with the folder's key.
  A picture is **sent once**, however many notes use it: before sending, the folder is asked whether the blob is there.
- **Size.** The folder transport's file limit is a book piece, 4 MiB. A picture is **split into pieces of at most 4 MiB** by the blob code (a 10 MB
  picture is three pieces and one manifest), so no file in the folder is larger than a book's piece, and a picture that
  fails part-way resumes by pieces. Every piece and the whole are checked against their SHA-256 on arrival; a picture that does
  not match is refused.
- A device that has a note naming a picture whose bytes have not arrived shows **"Picture on its way"** in its place, looks
  again every few seconds and when a sync finishes, and fills in when the bytes arrive. Exports and the assistant treat it as
  the caption in brackets.
- Merge and bin rules are unchanged. If another device deleted a picture that a note here still uses, the note wins and the picture
  is restored.

**Deleting (ADR 0010, 0015).**
- Taking a picture out of a note changes only the note. A picture is removed when "Delete for good" or emptying the bin
  leaves **nothing** using it: no note or sermon, no note in the bin, and no earlier version in the history of a note that still
  exists (restoring an earlier version must not lose its picture). A note deleted for good has had its history erased (ADR
  0010), so it holds nothing.
- A picture another note still uses is never deleted. A removed picture leaves a tombstone row so the deletion reaches other
  devices; the blob in the folder is collected after the same grace period books have.

**Export, backup, history.**
- Markdown writes the pictures in a folder beside the file and links them by relative paths. HTML embeds them as data. Word
  and PDF include PNG, JPEG and GIF; an SVG or WebP, which they cannot draw without a decoder Glossa does not carry, is left as its
  caption in brackets there (HTML and Markdown show it). Print and the preview use the HTML. Backups include the pictures.
- A note's history lists that a picture was added or removed, and shows `[picture: caption]` in the before and after.

**Assistant, MCP, local API, plugins.** Pictures are **never sent to AI providers.** Every picture line becomes
`[picture: caption]` (or `[picture]`) in what these programs receive, at the single place each one reads results
(`picture.Redact` on assistant tool results, MCP `run_command`, which the local API shares, and `glossa.text` for plugins), and
the picture commands are not offered to them. The interface itself gets the real text.

## Consequences

- The library file grows with its pictures (10 MB at most each, once each); the folder holds them as encrypted pieces.
- The history of a note that once held a picture keeps that picture until the note is deleted for good.
- Word and PDF show an SVG or WebP as its caption until a later task adds a decoder.
- A later task can let the assistant see a picture only by the user's explicit choice, local providers first.
