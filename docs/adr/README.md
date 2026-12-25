# Architecture decision records

Each decision is final until a later record replaces it.

| No. | Decision | Status |
| --- | --- | --- |
| [0001](0001-go-and-wails.md) | Go core with a Wails desktop interface | Accepted |
| [0002](0002-sqlite.md) | SQLite through `modernc.org/sqlite` | Accepted |
| [0003](0003-permissive-licence.md) | MIT OR Apache-2.0, permissive dependencies only | Accepted |
| [0004](0004-change-history.md) | Every write is a logged command; history gives versions | Accepted |
| [0005](0005-pluggable-sync.md) | Sync is a pluggable add-on, not the storage layer | Accepted |
| [0006](0006-per-folder-indexes.md) | One search index per library folder, merged at query time | Accepted |
| [0007](0007-clean-room.md) | Clean-room design from public sources | Accepted |
| [0008](0008-mobile.md) | Mobile apps reuse the Go core and the web interface | Accepted |
| [0009](0009-privacy.md) | Privacy: no telemetry except consented bug and crash reports | Accepted |
| [0010](0010-delete-for-good.md) | Deleting for good erases values from the history | Accepted |
| [0011](0011-ai-assistant.md) | AI assistant: providers, read-only tools, licence gate, what is sent | Accepted |
| [0012](0012-ccel-source.md) | CCEL as an opt-in source of free public-domain books | Accepted |
| [0013](0013-folder-sync.md) | Folder sync: encrypted per-device change files in a folder you already sync | Accepted |
| [0014](0014-connections.md) | Connections: opt-in links to other programs (Zotero first), with a privacy switch and keychain keys | Accepted |
| [0015](0015-deletion-batches.md) | Deletion batches: a stored id says what was deleted with a folder or collection | Accepted |
| [0016](0016-updates-on-by-default.md) | Updates are on by default (direct download), with a switch, a Stable/Preview channel and a plain list of what is sent | Accepted |
| [0017](0017-plugins-and-themes.md) | Connections and device sync become plugins (JavaScript in the core, declared permissions and interface); Any first; the assistant can draft plugins and themes; a reviewed store | Accepted |
| [0018](0018-readium-annotations.md) | Highlights are exchanged in the Readium Annotations format (W3C-based, BSD-3): quote plus exact selectors, a Glossa verse selector, the six colours and four styles | Accepted |
| [0019](0019-local-api.md) | A local API on the running app for other apps on this computer: off until turned on, 127.0.0.1 only, each app approved once with open/read/write levels, licence gate, no secrets | Accepted |
| [0020](0020-assistant-attachments.md) | The AI chat is tied to nothing; the + button attaches notes, passages, books and files, through the licence gate | Accepted |
| [0021](0021-pictures-in-notes.md) | Pictures in notes and sermons are kept once in the library (by SHA-256), cleaned, limited to 10 MB, synced as encrypted blobs and never sent to AI providers | Accepted |
| [0022](0022-interlinear-display.md) | Interlinear display: a mode of a tagged Bible tab (word stacks in original order, Hebrew right to left) built on TAHOT and TAGNT, with new `<w>` attributes and a module version to tell old installs | Accepted |
| [0023](0023-plugin-uploads.md) | A plugin can upload a file it holds a handle to (bodyBytes or multipart), to declared hosts only, up to 96 MB a request | Accepted |
| [0024](0024-plugin-sign-in.md) | Plugin sign-in with OAuth: Glossa runs the loopback and PKCE flow, keeps the tokens, and signs a plugin's requests to named hosts; the plugin never sees a token | Accepted |
| [0025](0025-plugin-book-file.md) | Plugins can read a book's file: a `books.file` permission, a handle for `net.fetch` only, and a whole-file licence rule (keeping and sharing allowed, no export limit; a personal copy only after asking) | Accepted |
| [0026](0026-library-window.md) | The library in its own window: a second light Glossa process (`--window library`) on the same library, with no background services, opening books in the main window through small files in the data folder | Accepted |
| [0027](0027-licence-agpl.md) | Licence: AGPL-3.0-only with a plugin exception, Apache-2.0 for plugins, their examples and the plugin type file, and a required CLA; earlier releases stay MIT OR Apache-2.0 | Accepted |
| [0028](0028-licence-kinds.md) | Licences show as four plain kinds (Free to use, Open with credit, Free to read, Personal copy), each with one sentence and small tags; one `Kind()` decides, the API sends it, and choosing a kind applies the matching type's defaults so nothing becomes looser | Accepted |
| [0029](0029-ai-usage-cap.md) | A rolling cap (5% of a work in 30 days by default) on how much of a Free to read or Personal copy work, or one with a print or export limit, goes to online AI models; the counts stay in library.db; the person may lower it, and raise it only with permission | Accepted |
| [0030](0030-meaning-search.md) | Meaning search on this computer: a graph over lexicon glosses, Strong's tags, cross-references and the person's notes and citing books, always on; and optional models in levels (Quick: Model2Vec potion-base-8M, about 8 MB; Better: plus all-MiniLM-L6-v2, about 23 MB more), downloaded as 8-bit copies from Glossa's own releases when chosen, run in Go, fingerprints kept in a local cache | Accepted |
| [0031](0031-templates.md) | Templates are the person's own: Glossa ships none, and they are shared as `.glossa-template` files | Accepted |
| [0032](0032-storage-view.md) | Storage view: each device publishes which shared files it holds; `storage.free` removes only copies sync downloaded, after reading the synced copy back | Proposed |
| [0033](0033-web-browser.md) | A web browser in its own window (Windows first); no web page can reach Glossa's commands | Proposed |
