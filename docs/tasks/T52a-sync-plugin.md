# T52a: Device sync as a plugin

Brief for one agent (Sonnet), 2 December 2026. Step 5 of ADR 0017's order of work. The user (28 November 2026): sync
should be a plugin "so if other folks want to develop a separate sync system they can". ADR 0017's section "Device
sync is a plugin too" is the specification; read it closely.

T52 is split in two. **This part** adds the `sync` plugin kind, makes folder sync the built-in sync plugin, proves it
with the existing sync tests, and moves people over. **T52b** (a separate, later agent) removes what the core no longer
needs and updates Settings → Sync and the docs. Don't remove `FolderTransport` here.

**This is the most dangerous change in the plugin work: a mistake loses people's notes.** Keep every rule that
protects the library in Go, and prove the plugin transport with the same tests the folder transport passes today.

Read these first:
- `AGENTS.md` (including its Testing section);
- ADR 0017 (the device-sync section and all addenda), ADR 0004, 0005, 0010 and 0013;
- all of `internal/sync` (especially `transport.go`, `engine.go`, `files.go`, `blob.go`, `commands.go`) and its
  tests; `internal/store/remote.go`;
- `internal/plugin` (manager, commands, manifest, `builtin/`, `safefolder` use, `prepare_obsidian.go`),
  `plugins/obsidian/` and `plugins/build.mjs`; `docs/plugins.md`, `docs/glossa.d.ts`.

Commit after each step.

## 1. The `sync` plugin kind (host)

- A manifest `kind: "sync"` plugin implements the `Transport` interface in `transport.go`: `List`, `Read`, `Create`,
  `Replace`, `Remove`, `RemoveAll`, with the same meanings and errors (`ErrNotExist`, `ErrExists`,
  `ErrFolderMissing`). Write a Go adapter that turns a sync plugin into a `sync.Transport`.
- A sync plugin sees only names below the sync root and encrypted bytes. It never gets `items`, links, the password,
  keys or plain text. Refuse `items.*` for this kind.
- **Writing for a sync plugin.** The `folder` permission today has no delete and no rename. A sync transport needs
  atomic create, replace (rename over), remove and remove-all, inside its chosen folder only. Add this as a narrow,
  separate permission (for example `folder:sync`) that keeps the safefolder rules (no `..`, no links, nothing outside
  the folder) and is shown plainly on the install screen.
- **Large files.** Sync carries book files (`blob.go`), which can be 100 MB or more. Don't push those through
  JavaScript strings. Choose a host-side path (for example, a sync plugin's folder transport writes and reads bytes via
  host handles, or the host copies blob files itself within the folder the plugin chose) and say why in the addendum.
  Measure a 50 MB file both ways and keep memory bounded.
- **One sync plugin is active at a time.** Switching keeps the library's sync password and history.
- Record what you added in a dated "Addendum (Proposed)" to ADR 0017.

## 2. Folder sync as the built-in sync plugin

- TypeScript under `plugins/foldersync/` (or a clearer name), bundled into `internal/plugin/builtin/`, with the same
  bundle check. It asks only for the folder permission from step 1 and `settings`.
- Same behaviour as `FolderTransport`: the "Glossa Sync" folder inside the chosen folder; atomic writes; the same
  errors when the folder is gone (for example a USB drive unplugged or a cloud folder not yet synced).
- **Proof:** run the existing `internal/sync` tests (engine, files, failure, random, snapshot, sync) against the plugin
  transport as well as the folder transport, by making the test transport a parameter. Every test that passes with
  `FolderTransport` must pass with the plugin. Add a test that two libraries, one on each transport over the same
  folder, sync with each other.

## 3. Moving people over

On the first start after the update, the built-in folder-sync plugin is installed. If sync was set up, turn the plugin
on with the same folder, so sync goes on with no action and no re-upload: same folder, same password, same device
id, same history. Safe to run twice and on every device. If the folder is missing at that moment, keep the setting and
show the usual "folder missing" state; never reset sync.

## Tests

- **Go:** the adapter and the new permission (limits hold); the whole sync suite on both transports; the 50 MB file;
  the migration (sync set up and not, run twice, folder missing). Run `go test ./internal/sync/... ./internal/plugin/...`
  and other packages you touch, not everything.
- **e2e:** one check in a new `sync.e2e.mjs`: two copies of the app on one test folder through the plugin; a note made
  on one appears on the other. Run only that file. (T62 deleted the old two-app sync file; restore its helpers from git
  history if useful.)
- No unit tests for wording.

## Rules

- No real network. Never use the user's real Glossa library, sync folder or password: use temporary folders.
- Never weaken encryption, the merge rules or the bin rules. If something seems to need that, stop and say so.
- Permissive licences only.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Run long commands with timeouts, and close every process
  you start, including `glossa-e2e.exe` and e2e node processes. One e2e process at a time. Never the full e2e suite.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist` (if an e2e build rewrites it, leave it uncommitted). Don't push. Never `git stash`.
  Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
- Finish with a short report: commits, what the host gained, how large files travel, test results on both transports,
  differences from today, and what T52b must know.
