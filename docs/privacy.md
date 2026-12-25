# What Glossa sends over the network

ADR 0009: Glossa sends no telemetry. Only the features below use the network, each off until you turn
it on, with one exception: checking for updates (direct download only) is on unless you turn it off
(ADR 0016). This page says exactly what each one sends. Other features add their sections when they are built.

## Bible catalogues (T25)

Off until you turn them on: the "Turn on Bible catalogues" button in Bibles → Get Bibles, or
`bible.sources {"enable": true}`. `bible.sources {"enable": false}` turns them off again; the cached
lists stay on disk and can still be browsed offline.

Every request is an HTTPS `GET` (or `HEAD` for a size) with the header `User-Agent: Glossa` and no
cookies, account, identifier, search terms or information about your library. The servers see your IP
address and which files you request, as with any download.

| When | Requests |
| --- | --- |
| You refresh the catalogues (`bible.sources` with `refresh`) | `https://crosswire.org/ftpmirror/pub/sword/masterRepoList.conf`; `mods.d.tar.gz` from each HTTPS repository it lists (for example `https://crosswire.org/ftpmirror/pub/sword/raw/mods.d.tar.gz`); `https://ebible.org/Scriptures/translations.csv` |
| You click Install, before anything is downloaded (`bible.get` with `preview`) | eBible.org only: `HEAD https://ebible.org/Scriptures/<id>_usfm.zip` for the size, and, when the catalogue does not name the licence, `https://ebible.org/<id>/copr.htm` |
| You confirm the install (`bible.get`) | SWORD: the module's data files (`ot.bzs`, `ot.bzv`, `ot.bzz`, `nt.…`, or `ot`, `ot.vss`, `nt`, `nt.vss`), or a dictionary's `<name>.idx`, `.dat`, `.zdx`, `.zdt` from its repository folder; eBible.org: `https://ebible.org/Scriptures/<id>_usfm.zip` |

The Free Use Bible API (bible.helloao.org, run by AO Lab) is a third catalogue, on and off with the others. It needs
no account or key. Requests are the same kind (HTTPS `GET`, or `HEAD` for a size, with `User-Agent: Glossa`, no cookies
and nothing about you or your library), one at a time, and Glossa tries a failed one again up to three more times,
waiting longer each time:

| When | Requests |
| --- | --- |
| You refresh the catalogues | `https://bible.helloao.org/api/available_translations.json`, the list of translations with their licences |
| You click Install, before anything is downloaded | `HEAD https://bible.helloao.org/api/<id>/complete.json` for the size |
| You confirm the install | `https://bible.helloao.org/api/<id>/complete.json`, the whole translation as one JSON file |

Only translations whose licence Glossa can match to Public Domain or Creative Commons are listed.

Listing, searching the catalogues and checking for updates (`bible.available`, `bible.updates`) read the
cache only and never use the network.

The open datasets in Get Bibles (T27) send nothing until you install one, and then only `GET` requests
for its files: STEPBible's from `https://raw.githubusercontent.com/STEPBible/STEPBible-Data/master/…`
(GitHub), the SBL Greek New Testament's 27 book files from
`https://raw.githubusercontent.com/Faithlife/SBLGNT/master/data/sblgnt/text/` (GitHub), OpenBible.info's
`https://a.openbible.info/data/cross-references.zip`, and the Open Scriptures Hebrew lexicon's two files from
`https://raw.githubusercontent.com/openscriptures/HebrewLexicon/<fixed commit>/` (GitHub), and the Church Fathers commentary,
`https://github.com/narski00/bible-commentaries/releases/download/files/Fathers.zip` (GitHub). Their entries appear
only while the catalogues are on.

## People, places and timeline

**Off until you press Download** on Library → Timeline (or run `atlas.get`). It fetches three files, about 3 MB, from
`https://raw.githubusercontent.com/robertrouse/theographic-bible-metadata/<fixed commit>/CSV/` (GitHub):
`People.csv`, `Places.csv` and `Events.csv`, with the header `User-Agent: Glossa` and nothing about you or your library.
Each is kept only if its size and SHA-256 match the ones built into Glossa. Browsing the timeline afterwards uses no network.
The data is Theographic Bible Metadata, CC BY-SA 4.0.

## Recorded audio

**Off until you press "Turn on recordings"** in the player (Reader → More → Listen to a recording; `audio.settings`).
Playing a chapter then streams `https://audio.bible.helloao.org/api/BSB/<book>/<chapter>/audio/<reader>.mp3`, run by AO Lab,
with whatever headers the app's web view sends. The server sees your IP address and which chapter you play. Nothing
about your library is sent. When a chapter ends, the next one is requested. Recordings are not saved.

## Free books from CCEL (ccel.org)

Off until you turn it on: the switch "Christian Classics Ethereal Library (ccel.org)" in Settings → Free books, or
`ccel.settings {"enable": true}`. Turning it off stops every request; the cached list stays on disk.

Every request is an HTTPS `GET` (or `HEAD`) with the header `User-Agent: Glossa` and no cookies, account,
identifier, search terms or information about your library. ccel.org sees your IP address and which pages and
files you request. Glossa waits at least ten seconds between requests, as ccel.org's robots.txt asks. Terms and
formats are in `docs/sources/ccel.md`.

| When | Requests |
| --- | --- |
| You turn it on, and later when the list is more than a week old and you open From Logos or press refresh (`ccel.refresh`) | `https://ccel.org/index/title`: one page listing every book (titles and authors) |
| You press Get free copy, before anything is downloaded (`ccel.get` with `preview`) | The first 32 KB of the book's file `https://ccel.org/ccel/<a>/<author>/<book>.xml` for its rights note, and `HEAD https://ccel.org/ccel/<a>/<author>/<book>/cache/<book>.epub` for the size |
| You confirm (`ccel.get`) | The rights note again, then `https://ccel.org/ccel/<a>/<author>/<book>/cache/<book>.epub` |

Only books whose rights note says "Public Domain" are downloaded. They are added to your library as public
domain with a credit to CCEL. Matching From Logos books to CCEL books reads the cached list only and sends
nothing, and nothing about your Logos library leaves your computer.

## Free books from Project Gutenberg (gutenberg.org)

Off until you turn it on: the switch "Project Gutenberg (gutenberg.org)" in Settings → Free books (or the chip
"Project Gutenberg" on the From Logos screen, which asks first), or `gutenberg.settings {"enable": true}`.
Turning it off stops every request; the cached catalogue stays on disk.

Every request is an HTTPS `GET` (or `HEAD`) with the header `User-Agent: Glossa` and no cookies, account,
identifier, search terms or information about your library. gutenberg.org sees your IP address and which files
you request. Glossa makes one request at a time with at least five seconds between them. Terms and formats are
in `docs/sources/gutenberg.md`.

| When | Requests |
| --- | --- |
| You turn it on, and later when the catalogue is more than a week old and you open From Logos or press refresh (`gutenberg.refresh`) | `https://www.gutenberg.org/cache/epub/feeds/pg_catalog.csv.gz`: Gutenberg's own catalogue file (titles, authors, languages) |
| You press Get free copy, before anything is downloaded (`gutenberg.get` with `preview`) | `HEAD https://www.gutenberg.org/cache/epub/<n>/pg<n>-images-3.epub` for the size |
| You confirm, or confirm Get all free copies (`gutenberg.get`) | `https://www.gutenberg.org/cache/epub/<n>/pg<n>-images-3.epub`, one book at a time |

Books are added to your library as "Public domain (US)" with a credit to Project Gutenberg, unchanged, with
Gutenberg's own licence text left in. Matching your Logos books to the catalogue (titles, authors, languages)
happens on this computer against the cached file and sends nothing; nothing about your Logos library leaves
your computer.

## Internet Archive link (From Logos)

A book with no free copy found has a "Search Internet Archive" link. It opens
`https://archive.org/search?query=<title and first author>` in your browser, as a link you click. Glossa itself
sends nothing to archive.org: it makes no request and uses no archive.org interface. Your browser sends the
search to archive.org, as for any link. (Internet Archive's copyright status for a scanned book is not
reliable, so Glossa leaves what you do there to you.)

## Bible modules and the From Logos list

Matching Logos books to Bible modules (CrossWire, eBible) uses the Get Bibles catalogues already on disk; it
adds no request and no switch. Installing one is the existing "Install" in Get Bibles, with the same requests
listed above under Bible catalogues.

## Updates (T23, direct download only)

**On unless you turn it off** (ADR 0016, which changes ADR 0009's "off until you turn it on" for this one
feature). Glossa checks once a day while it is open; there is no question at first start. Turn it off any time in
Settings → Updates (the switch "Check for updates automatically", or `update.settings.set {"enabled": false}`):
then no request is made at all. Someone who answered "No thanks" to the old first-run question stays off; someone
who never answered is on. The Microsoft Store build has no updater at all; the Store installs its updates.

Every request is an HTTPS `GET` with the header `User-Agent: Glossa`, and nothing else: no cookies,
account, identifier, version of this app, or information about your library or this computer. GitHub sees your IP
address and which file you ask for, as with any download.

Settings → Updates has a **channel**: Stable (finished releases only) or Preview (the newest release, test versions
included). Until you choose, a test version of Glossa is on Preview and any other is on Stable. Which version you
are on is not sent; the channel only decides which address is asked.

| When | Requests |
| --- | --- |
| Once a day while Glossa is open and updates are on, or when you press Check for updates (`update.auto`, `update.check`). Stable channel | `https://github.com/Perlsowisdom/glossa/releases/latest/download/latest.json`: version, installer address, SHA-256 and signature of the newest finished release |
| The same, Preview channel | `https://api.github.com/repos/Perlsowisdom/glossa/releases?per_page=10` (GitHub's public list of releases; no key or account), then the `latest.json` of the newest release in it that is not a draft, from `https://github.com/Perlsowisdom/glossa/releases/download/…` (an address anywhere else is refused) |
| You press Install and restart (`update.install`) | The same manifest again, then the installer it names, from the same release (GitHub forwards the download to its own file servers) |

A check that fails (no internet, GitHub down) is tried again within the hour and says nothing outside Settings →
Updates, which shows the last error. If GitHub says it is being asked too often (HTTP 403 or 429, `Retry-After`,
`X-RateLimit-Reset`), Glossa waits at least until the next daily check. The settings (on or off, channel, last
check) stay on this computer and are not synced.

When a newer version is found you see a small notice (Install and restart, or Later) and a marker on the rail.
Nothing is downloaded to install until you press Install and restart. A version that is not newer than the one you
have is never offered, so switching channel never installs an older version.

Before anything runs, the installer's SHA-256 must match `latest.json` and its Ed25519 signature must
verify against the public key built into the app (`internal/update/pubkey.txt`). The setup is not
code-signed, so this signature is what keeps updates safe: a file that fails either check is deleted and
never run. The setup then installs over the old version and starts it again; your library is not touched.

On macOS and Linux the app cannot replace itself, so nothing is downloaded by Glossa: pressing Download only opens the new version's download (the disk image on macOS; on Linux the `.deb` when Glossa was installed from the package; otherwise the release page) in your web browser, and your browser fetches it. The check requests above are the only ones Glossa makes.

## Search by meaning (ADR 0030)

**Off until you turn it on.** Search by meaning finds verses and notes that say much the same thing in other words.
It runs on this computer; your searches, notes and library never leave it. The only request is for the model itself,
made once when you choose Quick or Better in Settings → Search (`meaning.set_level`). With search by meaning off,
search still follows the links in your library (word meanings, cross-references, notes), which needs no request.

| When | Requests |
| --- | --- |
| You choose Quick (`meaning.set_level {"level": "quick"}`) | `https://github.com/Perlsowisdom/glossa/releases/download/models-1/potion-base-8M.glsm` (about 8 MB; GitHub forwards the download to its own file servers) |
| You choose Better (`meaning.set_level {"level": "better"}`) | The Quick file if it is not there yet, then `https://github.com/Perlsowisdom/glossa/releases/download/models-1/all-MiniLM-L6-v2.glsm` (about 23 MB) |

Each file is kept only if its size and SHA-256 match the ones built into Glossa. The files, and the fingerprints of
your Bibles and notes made with them, are stored in the `meaning` folder of Glossa's data folder and are never
synced. Choosing a lower level deletes what it does not use; nothing is asked again until you choose a higher one.

## AI assistant (T36a)

Off until you choose a provider in Settings → Your data → Assistant model (`assistant.config.set`). Choosing one
sends nothing. Your key is kept in the system keychain and sent only to the provider's address, in an
`Authorization: Bearer` header (for Claude also `x-api-key`, with `anthropic-version`). ADR 0011 has the
details.

| Provider | Address (you can change it under More options) |
| --- | --- |
| Claude | `https://api.anthropic.com/v1` (Anthropic's OpenAI-compatible endpoint) |
| OpenAI | `https://api.openai.com/v1` |
| Gemini | `https://generativelanguage.googleapis.com/v1beta/openai` |
| OpenRouter | `https://openrouter.ai/api/v1` |
| Local model | `http://localhost:11434/v1` (Ollama; LM Studio uses `http://localhost:1234/v1`): stays on this computer |
| Custom | the address you give; on this computer only when it is `localhost`, `127.x.x.x` or `::1` |

| When | Requests |
| --- | --- |
| The Model page lists models, after a key is saved (`assistant.models`) | `GET <address>/models` |
| You press Test connection (`assistant.test`) | `GET <address>/models`; when the server has no model list, one `POST <address>/chat/completions` with the message "Reply with the word OK." and nothing of yours |
| You send a question (`assistant.chat`) | `POST <address>/chat/completions`, streamed, once per step of the reply. It holds the model name, Glossa's instructions to the model, the conversation so far (your questions only: a chat is tied to no note or passage), what you have attached to the chat (see below), the list of tools (the read-only ones, and the two that help write a plugin or theme), and each tool's result |

### What you attach to a chat (T71)

A chat starts with nothing attached, and Glossa no longer sends the note or passage you happen to have open. What the model
sees besides your question is what you add with the **+** button, shown as a chip above the box with its name and a ×.
Removing a chip stops it being sent; **New chat** removes them all. Each chip's tooltip says how much will be sent.

| You attach | What is sent, with every message until you remove it |
| --- | --- |
| A note or sermon | Its title and full text, up to 100,000 characters (longer is cut, and the chip says so) |
| A Bible passage | The verses, through the licence gate: open texts in full, limited texts only up to their quoting limit |
| A book, or one section of it | Its text from the start (or that section), up to 100,000 characters, through the licence gate: limited books only up to their quoting limit, and **a personal copy never to an online provider** |
| **A file from this computer** | **The text of the file, as it is, to the provider you chose.** Text, Markdown, PDF, DOCX and EPUB files, up to 5 MB and 100,000 characters of text; a larger file is refused, not cut. A file is your own choice, so no licence rule applies to it: do not attach one you may not send to that provider |

The text is read on this computer when you attach it and kept in memory until you quit. It leaves the computer only inside
a request to the provider you chose (or, for Claude Code and Codex, to their provider), and the privacy panel before your
first message lists what is attached.

### Claude Code and Codex (T36b)

Choosing **Claude Code** or **Codex** uses the command-line tool already on this computer (`claude`,
`codex`). **These tools do their own sign-in and their own network calls**: Glossa holds no key for
them, does not see which service or model they use, and cannot limit where they send what they are
given. Your question, the chat so far and what the tools read from your library go to their provider
under its terms, so Glossa treats them as online: personal copies of books are never given to them, and
quoting limits apply.

| When | What happens |
| --- | --- |
| The Model page opens, or you ask `assistant.cli.detect` | Looks for `claude` and `codex` on PATH and runs each with `--version`. No network from Glossa |
| You choose Claude or ChatGPT under Your subscriptions, or press Refresh, Sign in or Sign out (`assistant.cli.status`, `.sign_in`, `.sign_out`) | Runs `claude auth ...` or `codex login ...` on this computer. The tool signs in and opens your browser itself; Glossa makes no network call of its own and never reads or keeps the tool's sign-in. The account name is shown on the page only |
| You press Test connection | Nothing is run or sent; it reports the version found |
| You send a question | Runs the tool with no window, in an empty temporary folder, with the question, Glossa's instructions and the chat so far on its standard input, and a config naming Glossa's own `mcp-assistant` mode. That mode offers only the assistant's tools (the read-only ones, and the two that help write a plugin or theme), each result passing the licence gate; the tool's own file, shell and web tools are switched off. Pressing Stop ends the tool and everything it started |

The privacy panel shows the exact command and what is sent to it before your first message to each tool.

Tool results are the text the assistant read for you: Bible passages, search snippets and book sections,
your notes, sermons and highlights, and reports. Text from works with a licence goes through the same
rules as quoting into a note: open texts in full, limited texts only up to their quoting limit, and
personal copies of books **never to an online provider**, only to a model on this computer. A licence can also carry an
AI rule of its own, read from its words or set by you: text marked "only to a model on this computer" stays off online providers,
and text marked "never sent" goes to no model at all (the same rule holds for the MCP server, the local API and plugins). Each tool
call shows in the chat as a line you can open to see exactly what was sent.
Online providers also get only a share of each such work: by default 5% of it in any 30 days (ADR 0029). Glossa counts what it sent in
your library on this computer; the counts are never sent anywhere. A model on this computer is not counted.

Writing a plugin or theme: when you ask for one, the assistant reads Glossa's guide to writing it (about 39 KB for a
plugin, 8 KB for a theme). The guide is a tool result, so it goes to the provider you chose with your question, as
any tool result does. It holds no part of your library, and no library content is added for this. The draft check
runs on this computer, in a temporary folder that is removed afterwards, and uses no network. Glossa installs nothing
for the assistant: a draft is installed only when you press Install on the install screen.

Before your first message to a provider (and again if its address changes), the chat shows what is sent
and where, and sends nothing until you press Send. What the provider does with it is governed by its own
terms. Chats are kept in memory only, until you quit, unless you press "Save as note".

## Plugin: Zotero (T40a, a plugin since T55a)

The Zotero plugin ships with Glossa (ADR 0017): turn it on in Settings → Plugins (it is off until you do). Its card
says what it asks for in plain words. Once on, it offers the sources in your Zotero library to the citation picker
(Insert → Citation, or `/cite`). It only **reads** from Zotero, and it cannot change anything in Glossa.

Two places can answer, tried in this order:

1. **The Zotero app on this computer.** Requests go to `http://localhost:23119/api/users/0/...` and never leave
   this computer. Zotero answers only after you tick "Allow other applications on this computer to
   communicate with Zotero" in its Settings → Advanced.
2. **zotero.org**, only if you saved a Zotero key (in the plugin's card) and the app could not be reached. Requests are
   HTTPS `GET`s to `https://api.zotero.org` with the headers `Zotero-API-Key: <your key>`, `Zotero-API-Version: 3` and
   `User-Agent: Glossa`, and no cookies. Zotero sees your IP address, your key (so which account), and what you ask for:
   the page of your library or collection you open, your search words, and the keys of items you cite or check.

| When | Requests |
| --- | --- |
| You turn it on, open its card while it is on, or press Test connection | The app: `GET .../items/top?format=csljson&limit=1`. If that fails and a key is saved: `GET https://api.zotero.org/keys/<your key>` (to learn which library the key belongs to), then `GET /users/<id>/items/top?format=csljson&limit=1` |
| You search the picker or browse a collection | `GET .../items/top`, `.../collections/<key>/items/top` or `.../items`, with `format`, `limit`, `start`, `sort`, `q` (your search words); and `GET .../collections` for the list of collections |
| You cite an item, or one is opened for a citation | `GET .../items/<key>?format=csljson` |
| You refresh the sources you cited (`cite.refresh`) | `GET .../items?itemKey=<keys>&format=csljson` with `If-Modified-Since-Version`; Zotero answers "not modified" when nothing changed |

When Zotero asks Glossa to slow down (`Backoff`, `Retry-After`), Glossa waits before asking again. Your key is kept
in the system keychain under the plugin's own name, never in `library.db`, a file or a log, and is never shown again.
Nothing from your Glossa library (notes, documents, books) is sent to Zotero. The copies of sources you cited (their
title, authors and other details, as Zotero describes them) are kept in `library.db` so documents still show their
citations without Zotero, and they sync with your other devices like the rest of your library (ADR 0013).
Group libraries are not browsed yet.

If you had the Zotero connection on before the plugin arrived, the first start turns the plugin on with the same key
and leaves the copies where they are. Nothing is sent by that move.

## Plugin: Calibre (T56a, ADR 0017)

The Calibre plugin ships with Glossa: turn it on in Settings → Plugins (it is off until you do). Its card says what it
asks for in plain words.

**Only Calibre on this computer.** With Calibre's content server, Glossa talks to `127.0.0.1` on port 8080, or to the
address you type in the plugin's card (only that one port). Nothing goes to any other computer or to the internet, and
Glossa refuses an address that is not on this computer. The library folder way reads files in the folder you choose and
makes no network request at all.

| When | Requests (content server) |
| --- | --- |
| You press Check Calibre, or its card is open while the plugin is on | `GET /opds`, asking for OPDS 2 JSON |
| You search "Add books from Calibre…" | `GET /opds`, then the search link the catalogue gives, with the words you typed |
| You add a book | The download link the catalogue gives for its EPUB or PDF (`GET /get/<FORMAT>/<id>/<library>`) |
| You sync highlights, or Glossa opens with that sync on | For each book linked to Calibre: `GET /book-get-annotations/<library>/<id>-EPUB` |
| You sync with "Both ways" | The same read, then `POST /book-update-annotations/<library>/<id>-EPUB` with that book's highlights: the words, the place, the notes and the colour |

The highlight addresses are not in Calibre's manual, and sending highlights to Calibre ("Both ways") is **not tested
against a real Calibre yet**. A server that does not answer them shares no highlights, and Glossa says so.

A user name and password you save for the server are kept in your system keychain, never in `library.db`, a file or a
log. They are sent only to that server (Basic or Digest sign-in).

**What never happens.** Glossa never writes to a Calibre library folder (Calibre owns `metadata.db`). It never changes or
deletes a book in Calibre. The only thing it writes there is highlights, and only with "Both ways". Links between Calibre's
books and highlights and your Glossa books stay on this device.

## Plugin: Readwise (T50, a plugin since T50)

Readwise is a plugin that ships with Glossa (ADR 0017): turn it on in Settings → Plugins (it is off until you do). Its card
says what it asks for in plain words: your Readwise token, read your highlights, make and update notes, and join the sync.

**It runs only when you ask.** It contacts Readwise when you press *Check the token*, *Preview* or *Import from Readwise now*
(or *Import everything again*). It does not run when Glossa opens unless you turn on the switch in its card. Turning the plugin
off stops every request; the notes already made stay.

Glossa only ever **reads** from Readwise, and only talks to `https://readwise.io`. Every request is an HTTPS `GET` with the header
`Authorization: Token <your token>` and the `User-Agent: Glossa/<version>` header, and no cookies. Readwise sees your IP address,
your token (so which account) and what you ask for. Nothing from your library is sent: your books, notes,
documents and the titles of your books stay on this computer. The matching of Readwise sources to your library books happens on this
computer.

| When | Requests |
| --- | --- |
| You press Check the token | `GET https://readwise.io/api/v2/auth/` |
| You press Preview or Import from Readwise now | `GET https://readwise.io/api/v2/export/?includeDeleted=true`, plus `updatedAfter=<time of your last import>` after the first import, plus `pageCursor=<cursor Readwise gave>` for each further page |

The time of the last import is kept on this device only. When Readwise answers "too many requests", Glossa waits for the number
of seconds in its `Retry-After` header before asking again, a few times at most. The token is kept in your operating system's
password store (under the plugin's own name), never in `library.db`, a file or a log, and is never shown again. Removing the
plugin deletes it.

The highlights, notes and links Readwise sent are kept in `library.db` as notes, and sync with your other devices like the rest
of your library (ADR 0013). The link from each Readwise source and highlight to its note syncs too, so a second device updates
the same notes instead of making copies.

## Plugin: Obsidian (T51)

Built in, and off until you turn it on: Settings → Plugins → Obsidian. It was the Obsidian connection (T40d) until T51
moved it into a plugin (ADR 0017); the Go connection is gone.

**Nothing is sent over the network.** The plugin works on files on this computer and has no network access. It reads and
writes only Markdown (`.md`) files in the Obsidian vault folder you choose, and your notes and sermons never go anywhere
else. What Obsidian or a sync service does with the vault afterwards (Obsidian Sync, iCloud, Dropbox) is theirs.

| When | What Glossa does on this computer |
| --- | --- |
| You choose the vault | Checks the folder can be used. Choosing another vault forgets which notes were linked to files; the files stay where they are |
| You send a note or sermon ("Send to Obsidian"), or export all of them | Writes one `.md` file per note or sermon into one subfolder of the vault (default `Glossa`, changeable), with the title, `glossa_id`, `glossa_kind`, passages, tags and dates as front matter, and the text as Markdown. A file that is already up to date is not touched; one that changed in Obsidian is not overwritten |
| You import ("Import", "Import from another folder…", "Import the whole vault") | Reads the `.md` files in the chosen folder and makes or updates notes. Folders starting with a dot (such as `.obsidian`) are not read. It never changes a file when importing |
| You sync ("Sync with Obsidian now", or when Glossa opens, if you turn that on) | Compares each linked note and file with what they held at the last sync. Changes go to the side that changed. A note changed on both sides waits in the list that needs you, and nothing is overwritten until you choose |

**Where it writes.** Only inside the vault folder you chose: a path with `..`, an absolute path, a drive or stream name
(`:`), or a folder that is a symbolic link or Windows junction is refused, so nothing can be written or read outside the
vault through a link. A file is written to a temporary file in the same folder and renamed. **It never deletes a file**
and never overwrites a file Glossa did not make (a name already in use gets " (2)"). Files over 5 MB and files that are
not UTF-8 text are skipped, with the reason shown.

**What is kept on this computer**, never synced to your other devices: the vault folder, the subfolder and the times and
counts of the last export and import (the plugin's settings), and for each note or sermon with a file, the link to that
file (a path relative to the vault) and a fingerprint of what each side held at the last sync. The fingerprints are what
tell Glossa which side changed. Those links were kept in the table `obsidian_links` (migration `0019`); on the first start
after the plugin arrived they were copied into the plugin's own links, and the old table is left unused for one release.

## Citation styles (T40b)

Off until you turn it on: the switch "Download more styles" in Settings → Citations, or `cite.styles.enable`.
The citation styles that ship with Glossa (SBL, Chicago, APA) need no internet. When the switch is on:

- **Searching** asks GitHub for the list of style names in the Citation Style Language project's public
  repository (`api.github.com/repos/citation-style-language/styles/git/trees/...`, two plain requests, kept in
  memory for an hour). **The words you search for are matched on this computer and are never sent.**
- **Downloading** one style fetches its file from `raw.githubusercontent.com/citation-style-language/styles/`
  (and, for a journal's style that follows another, the style it follows). Nothing else is sent: no account, no
  information about you, your library or your documents. As with any web request, GitHub sees this computer's
  internet address and a user agent of "Glossa".
- Downloaded styles go to the `styles` folder of your data folder, unchanged, with a `.licence.txt` beside each
  naming its licence (CC BY-SA 3.0 for the project's styles) and where it came from. Turning the switch off stops
  all requests; the styles stay and keep working.

Citing itself (library books, Bibles, Zotero items kept in your library, manual entries) never uses the network;
Zotero is covered by its own section above and its own switch in Settings → Plugins.

## Connections: Any (T40c, a plugin since T49)

Any is a plugin that ships with Glossa (ADR 0017): turn it on in Settings → Plugins (it is off until you do), or add it
back there if you removed it. Its card says what it asks for in plain words: read and change your notes and sermons (never
delete), remember which items match which pages, keep its settings and one key in the password store, join the sync, and
talk to a program on this computer at two usual ports, or at one address you type.

**Everything stays on this computer.** Glossa only talks to the Any app running on this computer. With no
address typed it tries `http://127.0.0.1:31310` (where the Any app listens for other programs) and then
`http://127.0.0.1:31009` (the port Anytype's own API uses), a second at most each, and remembers the one that
answered. If your Any app uses another address, type it in the plugin's card; Glossa then tries only that one and allows
only that one port. It refuses any address that is not on this computer. The Any app describes its own interface at `/v1/openapi.json`; Glossa was written from that description (docs/sources/any-api.md) and never reads Any's own files. Nothing is sent over the internet by Glossa, and nothing goes to anyone but Any. Any then syncs
its own data as it always does; that is Any's business.

| When | Sent to the Any app on this computer |
| --- | --- |
| Glossa looks for Any: when its card is open, you press Check Any, pair, send, import or sync | `GET /v1/spaces` to each address in turn until one answers with a list of spaces, to learn where Any is and whether it refuses Glossa; then `GET /v1/health`, to learn which account is open (only its id is kept) |
| The card is open: the names of the spaces are shown | `GET /v1/spaces`, `GET /v1/health`. **Before you pair, nothing else is asked of Any** |
| You press "Pair with Any" | Nothing more: Glossa remembers, on this device, that you paired and which Any account was open. "Unpair" (or turning Any off) forgets it |
| You send a note or sermon, or open the choices for it | `GET /v1/spaces/<space>/types` to list the space's supertags (once a session for the page type); `GET /v1/spaces/<space>/types/<type>/properties` for the one you choose, to show its properties |
| You send a note or sermon | First time: `POST /v1/spaces/<space>/objects` with the type, the title and, for the supertag you chose, **the values of the properties you matched** (a passage, the tags, a date, a word count, and so on, only in properties that already exist, with options that already exist), then `PUT` of the Markdown text to the page's `editor_blocks/markdown`. After: `GET` the text's version, then `PUT` the new text with that version, so a change made in Any in between is not overwritten; `POST …/properties/<page>/set/<type>` with the properties you matched; `POST …/properties/<page>/set/any` with the new title, if it changed; `POST …/properties/<page>/type/<type>` only when you change the page's supertag. Then `GET` the page back. Glossa never makes a supertag, a property or an option in Any, and it shows any value Any refuses |
| You bring a page in | `POST /v1/spaces/<space>/objects/query` or `POST …/search` to list pages, `GET /v1/spaces/<space>/objects/<id>` and `GET` of its `editor_blocks/markdown` |
| You press "Sync with Any now", or Glossa opens (unless you turned that off) | For each linked item: `GET /v1/spaces/<space>/objects/<id>`, to see whether the page changed since the last sync; its text is read only if it did. Then what the sync decides: the text, title and matched properties sent to the page, or the page's text and the properties that can come back read into the note or sermon (tags of a note; passages, preached date, theme and kind of a sermon). Nothing is ever deleted, in Any or in Glossa. If Any is not open when Glossa starts, the sync is skipped quietly |

**What is read back.** Only what you matched: the text and title of a page you linked, and the properties of the supertag
you matched. A page that changed in both places is not touched; it goes to a list for you to decide.

**A sync runs when Glossa opens** unless you turn off "Sync with Any when Glossa opens" in the plugin's card (a per-device
switch, on by default). It runs in the background, never delays the start, never asks a question, and only for items you
already linked and only while Glossa is paired with Any.

Glossa never calls Any's sign-in (`POST /auth`), shut-down, delete, sharing, access, invite or account addresses, never
changes the definition of a supertag, property, part or dataset, and never reads or changes anything but the pages you
send or pick and the ones you linked. Tests check this, against a fake Any, and read the plugin's source for it.

**Pairing.** Any's local interface does not yet check which program is calling it, so Glossa asks you once. Until you
press "Pair with Any", the plugin's menu entries are not offered and it refuses ("Pair Glossa with Any first"); this is
enforced in the plugin on every call, and the plugin cannot be paired by anything but its own button. The card says plainly that
other programs on this computer can reach Any too. If Any later shows a different account than the one you paired
with, Glossa treats itself as not paired and says so. The pairing is kept in `library.db` on this device only (in the
plugin's device settings); it is not a secret and is not synced. No key is used today: nothing is sent in a header. The
plugin has one slot in the password store for a credential Any might one day hand out; if it holds one, it is sent to Any only,
as a bearer key, and never logged. The address you typed and the one Glossa found are kept the same way. The links between
your notes and Any's pages are kept in `library.db` on this device only (the plugin's device links) and are not synced to
your other devices; unpairing, turning Any off, or removing the plugin (when you choose to keep its links) keeps them, so
pairing again or adding it back finds the same pages.

## Sync through a folder (T20, T52)

Glossa itself sends nothing over the network for sync, and has no server or account. When you set it up
(`sync.setup`, Settings → Sync), Glossa reads and writes encrypted files through the sync plugin that keeps them:
Folder sync by default (Settings → Plugins). It writes a `Glossa Sync` folder inside a folder you choose.
A sync plugin sees only the names of those files and their encrypted contents: it never gets your notes, your
password or a key, and Glossa refuses a file that does not check out. Another sync plugin, if you install one,
sees the same and nothing more. Glossa's own encryption, merge and bin rules stay in Glossa. If that folder is one your own sync service (OneDrive, Dropbox, Google Drive, iCloud,
Syncthing) copies between your devices, that service moves the files, under its own terms. Glossa never
contacts it.

| What is in the folder | Who can read it |
| --- | --- |
| `key.json`: the encryption settings and a random salt (never your password) | Anyone with the folder; it holds nothing about your data |
| Per-device change files and snapshots: your notes, highlights, lists, plans, folders, tags, sermons and settings | Only people who know your sync password. They are encrypted on your computer (XChaCha20-Poly1305, key from your password with Argon2id) before they are written |
| `blobs/`: your books and installed Bibles, commentaries and dictionaries (so each device has them), and the pictures in your notes, in pieces | Only people who know your sync password. Each piece is compressed and encrypted on your computer before it is written. Each file keeps its licence, and a book whose licence does not allow a stored copy is not sent |

Your sync service can see that the files exist, their names, sizes and times (for books, only the hash, the number of pieces and their sizes, not the titles), and which of your devices wrote
them (device IDs and file numbers are not encrypted). It cannot read them, and Glossa refuses any file that has
been altered. A lost password cannot be recovered: the synced copy cannot be read, though the data on each
device is fine. The password is kept in memory while Glossa runs, and saved in your computer's credential store
only if you choose "remember". It is never written to `library.db`, a file or a log. Deleting a note for good
also removes its text from the folder's files when Glossa next tidies them. See ADR 0013.

## Problem reports (T32)

**Nothing is sent by Glossa.** There is no crash-reporting service, no analytics and no automatic upload (ADR 0009).
A report is text the app builds for you to read; it goes nowhere unless you open it as a GitHub issue yourself and
press Submit there, and GitHub issues are public.

**What is logged on this computer.** Unless you turn it off, Glossa keeps a small problem log in its data folder
(`logs`, 1 MB, with one older file kept): its own messages (start-up, a command's name and the kind of error it
failed with, never what you typed or the command's parameters), any error Glossa caught in its Go code (with a stack),
errors the window caught (at most ten a minute), and, after a crash that ended the program, the crash's output. A
marker file in the data folder tells the next start that the last run did not end normally. Everything written to
the log has paths, e-mail addresses, URL query strings, keys and long hex or base64 runs removed first. Settings →
About has the switch "Keep a problem log on this computer" (turning it off stops the log and deletes it) and
"Open the log folder". The log is never synced.

**What a report contains.** The text you see in Help → Report a problem (or after "Glossa ran into a problem. Review a
report?"): the Glossa version and channel, the operating system and architecture, the WebView2 version, the error and
its stack if there is a recent one, the last 200 log lines, and what you typed under "What were you doing?". The rules
that strip private content run again when the report is built, in one place (`internal/problems/strip.go`):

| Removed | Replaced by |
| --- | --- |
| Your home folder, Glossa's data folder, the library file (also `\?\` paths and `/`-style Windows paths) | `<home>`, `<data>`, `<library>` (everything under them goes too, so file names such as book titles never appear) |
| Any other absolute path (Windows, UNC, macOS, Linux, `file://`, `~/`) | `<path>` |
| E-mail addresses | `<email>` |
| URL query strings and fragments, and a user name or password in a URL | `?<removed>` |
| `key=`, `token=`, `password=`, `secret=` values, `Bearer` tokens, hex or base64 runs of 32 or more characters (and UUIDs) | `<secret>` |

Glossa also never writes note or document text, book titles, verse lists or search terms to the log. Quoted text in
an error message is shortened to `"…"`. You can still edit or delete anything in the text before it goes out.

**Where it goes.** Three ways out, all started by you: **Open as GitHub issue (public)** opens a pre-filled "new
issue" page on `https://github.com/Perlsowisdom/glossa/issues/new` in your browser (through the system, like any
link; the address holds the text, cut to about 7,000 characters if it is longer, oldest log lines first); **Copy**; and
**Save to file…** (a `.txt` file you choose). The text sent, copied or saved is exactly what the box shows. Glossa makes
no network request for any of this: your browser does, when you open the page, and GitHub sees what any web page
visit shows it.

## Plugins and themes (T48, ADR 0017)

Plugins add connections and tools to Glossa; themes restyle it. A plugin is code in a small JavaScript engine inside
Glossa, with no files, network, processes or window of its own. **What it can reach is exactly what its
`plugin.json` asks for and you approved on the install screen**, and each permission is checked in Glossa's own code:

- **Your items.** Only with the items permissions. A plugin can read notes, sermons and highlights, and create or
  change notes and sermons. It can never delete anything, and nothing in the bin is read or changed.
- **The network.** Only HTTPS to the exact hosts it names, and plain HTTP to a program on this computer on the port
  it names. A redirect may not leave those hosts, and a name that leads to this computer or a private network is
  refused. Glossa sends `User-Agent: Glossa/<version>` and limits how fast and how much. Nothing else about you is
  added to a request.
- **Files.** Only one folder you choose in the plugin's settings card. Paths with `..`, absolute paths and links or
  junctions are refused, and Glossa never deletes or renames a file there.
- **Keys.** One slot in your operating system's password store, named for the plugin. It is never written to a
  database, a settings file, a log or a command's result, and the settings card never shows it back. Removing the
  plugin deletes it.
- **Links and settings.** A plugin's links to outside items (table `plugin_links`) and settings are kept in your
  library, per device or per library as the plugin declares. Per-device ones are never sent to another device.

Plugins are stored on this device under Glossa's data folder, never in the library. A plugin from a file is marked
"Not reviewed". A plugin that turns out to run too long is stopped and shown as "Stopped: took too long". The switch
"Use plugins and themes" at the top of Settings → Plugins stops all plugin code; while it is off, no plugin sends anything.

**The store (T54a, T63a).** Off until you open "Find new plugins" (the button on Settings → Plugins, which is its own
page); nothing is fetched before that, and Glossa never checks the store in the background. The "Update available"
badge uses the list that Find new plugins fetched last in this session; nothing is fetched to show it. Pressing Update fetches as
the table below says.

| When | What is fetched |
|---|---|
| You open Find new plugins (`store.index`) | `https://raw.githubusercontent.com/Perlsowisdom/glossa-plugins/main/index.json`: the reviewed list, up to 2 MB |
| You press Install or Update, before the install screen (`store.check`), and again when you approve (`store.install`) | The list again, and the plugin's `.zip` (up to 20 MB) from the address the list gives: a GitHub release file |

Only HTTPS, and only GitHub's own hosts (github.com, raw.githubusercontent.com and the hosts GitHub sends a release file
on to, such as objects.githubusercontent.com and release-assets.githubusercontent.com); a redirect to any other host is
refused. Each request is a plain GET with `User-Agent: Glossa`, no cookies and nothing about you or your library; GitHub
sees your IP address and which files you asked for. The download is checked against the size and SHA-256 in the
reviewed list before it is opened, and a file that does not match installs nothing. A plugin from the store is not
marked "Not reviewed", but it asks for permissions and is installed turned off like any other. Installing from a folder or
`.zip` you choose is as before. There is no setting to turn the store off, because nothing uses it until you open it.

A theme can set only Glossa's colours, sizes and font names. Everything else in its stylesheet, including every
`url()` that is not a font file bundled in the theme and every `@import`, is removed when you install it, and the
install screen lists what was removed, so a theme sends nothing anywhere.

## Highlight files (T57a, ADR 0018)

**Nothing is sent.** Export highlights and Import highlights read and write a `.annotation` file that you choose in the
system's own save or open dialog. Glossa makes no network request for either, and the "Couldn't place" list stays on
this computer. The file holds your highlights' words, places, notes and tags, so keep it as private as the book it
comes from. A book whose licence does not allow its words in a file is exported as places only.

A plugin with the items permissions can read a book's highlights and place highlights from a file, through the same
rules. What it then sends is limited by its network permission, as in the section above.

## Reading time (T68a, ADR 0009 note)

**Reading time is kept on this device, and it leaves it only through a plugin you allowed.** While a book is open, its window has focus and you have done something in the last
few minutes, Glossa adds the seconds to a record of the book, when the stretch started and when it ended. It records nothing about what you read. The record is in your library
file (table `reading_sessions`) but is never written to the change history, never synced to your other devices (a backup copy of the library file keeps it, as it keeps everything in that file). Glossa sends nothing
about it. Only a plugin that asked for the "reading" permission ("See and set where you are in your books, and how long you read."), was shown to you on its install screen
and was approved can read it, and what that plugin sends is limited by the hosts it was allowed to talk to. Other apps, AI tools and the assistant cannot read it.

## Spell checking (T58)

Settings → Writing → "Check spelling" is on by default and kept on this device only. Glossa sends nothing for it and
ships no dictionary: the checking is done by your operating system's own spell checker, in your system's language,
through the web view that draws Glossa's window. Your words and your personal dictionary stay with the system.
For this, the window's own right-click menu (with suggestions and "Add to dictionary") is on in notes, sermons,
titles and the chat box, and hidden everywhere else.

## Plugin: BookFusion (T68b, ADR 0017)

The BookFusion plugin ships with Glossa and is off until you turn it on in Settings → Plugins. It talks only to `www.bookfusion.com`, and only after you sign in on
BookFusion's own page with a code (Glossa never sees your password; the token it gets is kept in your system keychain). What it sends, and when:

| You do this | Glossa sends BookFusion |
| --- | --- |
| Sign in | Glossa's client name, then the code BookFusion gave |
| Add a book from BookFusion, or search to match one | Your search words; the id of the book you chose |
| Sync now, Glossa opens, or you read or close a linked book (at most once a minute per book) | For linked books only: highlights (the words, their place, colour, note; a deletion) and your place in the book |
| The switch "Send reading time to BookFusion" is on | Which linked books you read, with start, end and seconds, from when you turned it on |

The reading-time switch is off until you turn it on. Reading time is kept on this device and leaves it only through this switch. Books that are not linked are never looked at.
A highlight you delete in Glossa is deleted in BookFusion, and one deleted in BookFusion goes to Glossa's bin, where it can be brought back.

## Other apps on this computer (T66a, ADR 0019)

Off until you turn it on: Settings → Advanced → Other apps, the switch "Let other apps on this computer use Glossa", or
`localapi.settings {"enable": true}`. Nothing listens while it is off. While it is on, Glossa listens only while it is
open, on this computer only (`127.0.0.1` and `::1`). It never uses the internet, and nothing about you or your library
is sent anywhere by this feature.

Each app asks first. A window shows the app's name and what it wants, and you allow or deny it. Allowed apps are listed
in Settings → Advanced → Other apps, with what each may do, and Remove stops an app's access at once. Glossa keeps only
a hash of each app's token. How apps use the API is in `docs/local-api.md`.

## Pictures in notes and sermons (T72, ADR 0021)

Pictures you put in a note or sermon stay in your library, on your computer. They travel only through your encrypted sync
(the `blobs/` folder above, in pieces, encrypted before they are written) and into the exports and backups you make. They
are never sent to an AI provider: the assistant, the MCP server, the local API and plugins are told only
`[picture: your caption]`. An SVG is cleaned of scripts and links to other places before it is kept, and the location data
(Exif) of a JPEG or PNG is removed. A picture can be up to 10 MB.

## Read aloud (T74)

Speech is made on this computer by its own voices: nothing is sent anywhere or downloaded, and online voices are never used, so the licence gate does not apply.

## Web browser

**Nothing until you open a site or search** in it (the "Web browser" button; ADR 0033). The start page is built into Glossa.
From then on it is an ordinary browser: sites see what any browser would send them, such as your IP address, and keep their own
cookies in the `browser` folder of Glossa's data folder. Words typed in the address bar that are not an address go to
DuckDuckGo. On Windows the pages are shown by Microsoft's WebView2, whose SmartScreen protection checks addresses with
Microsoft. Nothing from your library, notes or searches in Glossa is sent. On macOS and Linux the button opens your usual browser.
