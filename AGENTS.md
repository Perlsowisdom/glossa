# Working on Glossa

Instructions for every contributor, human or AI agent. Read this before changing anything.

## What Glossa is

A free, open-source Bible study app for Windows, macOS and Linux. It is fast, works fully offline, keeps
user data in open formats, and can be driven by people, scripts and AI agents through the same commands.

## Design philosophy

"Simple things should be simple, complex things should be possible." (Alan Kay)

- The common path takes no decisions the app can make itself: sensible defaults, no blocking questions.
- Details, options and exact control are one step away (a "change" link, "More options"), never in the way.
- Plain words in the interface: no command names, no internal type names, no jargon a reader would not use.

## Clean-room rules

Glossa is designed from public sources and open data only, because copying Logos would expose the project to
legal claims.

- Do not use, run, study, screenshot or copy the Logos Bible Software app, its files, file formats,
  databases, network traffic or content. Do not decompile any commercial Bible software.
- Design from: the Phase 1 functional survey, open-source projects (AndBible, BibleTime, Xiphos,
  Ezra Bible App, STEPBible, the CrossWire SWORD Project, Calibre, KOReader), published specifications
  such as CrossWire's SWORD module documentation, and open datasets. Take ideas and workflows from
  these projects, never their code: most are GPL, and translating GPL code into Go is still copying it.
- Describe features in generic terms. Do not reuse another product's screen names, layouts or wording.
- When you add a feature, note its source (Phase 1 row, specification or open project) in the pull request, so
  anyone can check where the idea came from.
- The only code that may read Logos data is the separate own-data importer (task T22,
  `internal/logosimport`). It reads the user's own data files (notes, highlights, clippings, lists,
  plans, sermons) and the library catalogue's metadata only (title, author, resource ID, type and
  licence or rights fields), always from a read-only copy. It never opens a Logos resource content
  file and never decrypts or bypasses anything. Nothing else in Glossa reads Logos data.

## Licence rules

- Glossa is licensed AGPL-3.0-only, with a plugin exception (`LICENSE-EXCEPTION.md`). `plugins/`, `docs/glossa.d.ts` and the example plugins are Apache-2.0 (see `NOTICE`).
- Contributors must sign the CLA (`CLA.md`), so the project can keep offering the plugin exception; the CLA check
  on a pull request does it.
- Dependencies must use a permissive licence: MIT, Apache-2.0, BSD-2/3-Clause, ISC, zlib or similar, because
  copyleft code would bind Glossa and its plugins to that licence.
- No GPL, LGPL, AGPL, SSPL or "source available" code, including as a linked library. This rules out
  MuPDF, libsword and anytype-heart. Ask the coordinator if unsure.
- Bundled data (Bibles, lexicons) must be public domain or openly licensed, with its licence recorded, because
  Glossa is given away and every copy carries that data.

## Architecture

- **Go core** in `internal/`: every feature is a registered command (`internal/command`).
- **Interfaces call commands**: the desktop app (`app/`, Wails), the CLI and MCP server (`cmd/glossa`).
  No feature may be reachable only from the interface, because scripts and AI agents use the same commands.
- **Storage**: SQLite through `modernc.org/sqlite`. `library.db` holds user data and the change history;
  `index/<folder>.db` holds one library folder's search index; `modules/<id>.db` holds one Bible or dataset.
- **Every write is a command and is logged** in the `changes` table. Never write to `library.db` outside
  `internal/store`, because undo, history and sync all read that log.
- **Verse IDs** are integers `BBCCCVVV` (`internal/verse`). Never store references as free text, because text
  cannot be converted between Bible numbering systems or searched reliably.
- **Secrets** (API keys) go in the operating system keychain, never in a database or config file, because
  databases and config files get copied, synced and backed up.
- **Privacy** (ADR 0009): no telemetry or analytics, because people's study and notes are their own. Only the features listed in ADR 0009 may use the
  network, each off until the user enables it. Crash reports are sent only after the user reviews them.
  One exception, proposed in ADR 0016: the direct download's update check is on unless the user turns it off.
- Decisions are recorded in `docs/adr/`. Changing one needs a new ADR, so the reason for each change stays on record.

## Testing

- No unit tests that only check interface wording (labels, sentences, plurals, titles), because they break on every
  rewording and catch no bugs.
- Unit tests (vitest) are for logic: parsing, ranges, layout maths, state changes, and bugs that were fixed. Keep one
  test per distinct behaviour or fixed bug; merge repeats.
- At most one e2e check per feature, because e2e checks are slow and fragile. Add or extend one only when it covers a path no other check covers. The scope and
  the list of what is kept are in `docs/e2e-scope.md`.
- Go tests are the place for rules the interface only displays, because the rules live in Go.

## Working rules for agents

- Work only in the directories your brief assigns, because other agents work on other parts at the same time.
  Changes to shared contracts (`internal/command`, `internal/store` schema, `internal/verse`) go through the
  coordinator, because every agent depends on them.
- Every change has tests, so the next change cannot break it unnoticed. Run `go vet ./...` and `go test ./...`
  before reporting done.
- Code that starts goroutines has a leak test (`go.uber.org/goleak`), and every database row set,
  file and connection is closed, because Glossa also runs on phones (ADR 0008), where leaks and memory use matter.
- Format with `gofmt`, so diffs show only real changes. Keep functions small and comments sparse and useful.
- Commit on your own branch; never push to `main` or rewrite history, because other work is built on what is there.
  Destructive git commands are blocked in `.claude/settings.json`; don't work around them.
- End commit messages with the attribution line you are given.
