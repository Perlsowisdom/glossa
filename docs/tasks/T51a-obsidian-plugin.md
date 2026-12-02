# T51a: Obsidian as a plugin

Brief for one agent (Sonnet), 2 December 2026. Step 4 of ADR 0017's order of work. The plugin host (T48) and the Any
(T49) and Readwise (T50a) plugins are merged; follow the Readwise plugin's layout, build and migration, and don't
rewrite the host.

T51 is split in two. **This part** builds the plugin, ports the behaviour tests and moves people over. **T51b** (a
separate, later agent) removes the Go connection and its frontend files and updates the docs. Don't remove
`internal/connect/obsidian` or the Obsidian card here.

Read these first:
- `AGENTS.md` (including its Testing section);
- ADR 0017 with its addenda (T48, T49, T50a); ADR 0014's Obsidian parts;
- `docs/plugins.md`, `docs/glossa.d.ts`, `internal/plugin` (manager, commands, manifest, `builtin/`, `safefolder`
  use, `prepare_readwise.go`), `plugins/readwise/` and `plugins/build.mjs`, `internal/connect/connect.go` (`Syncer`);
- all of `internal/connect/obsidian` and its tests, `internal/store/migrations/0019_obsidian.sql` (or the file that
  creates `obsidian_links`), `frontend/src/obsidianaction.ts`, `obsidianwords.ts`, `views/obsidiancard.ts`.

Commit after each step.

## 1. What the host still needs

Obsidian works on a vault folder on this computer. The host's `folder` permission reads and writes text files in one
folder the person picks, with no delete, no rename and no `..`. Check what the Go connection does that this can't (for
example the vault plus a subfolder, listing folders to import from, reading file times, or moving a file when a
note's title changes) and add only what is missing, as a general feature any plugin could use, in `docs/plugins.md`
and `glossa.d.ts`. Keep the folder limits: never outside the chosen folder, and no delete. If the Go connection renames
files, either keep that as a narrow host feature (rename within the folder only) or leave the old name and say so.

Record what you added in a dated "Addendum (Proposed)" to ADR 0017.

## 2. The Obsidian plugin, matching today's behaviour

- TypeScript under `plugins/obsidian/`, bundled by `plugins/build.mjs` into `internal/plugin/builtin/obsidian/`, with
  the same bundle check.
- `plugin.json` asks for: `folder`, `settings`, `links` (**device** scope: a vault path is per computer), `items.read`,
  `items.write` and `sync`. Its `sends` sentence says nothing leaves this computer.
- It does everything the Go connection does today, with the same words:
  - choosing the vault and its subfolder (default "Glossa"); choosing another vault forgets the links;
  - export of notes and sermons as Markdown with the same front matter (title, glossa_id, glossa_kind, passages, tags,
    created, updated), one file each; the same file names;
  - import from the subfolder, another folder or the whole vault, using front matter when present;
  - the "Send to Obsidian" item menu (`obsidianaction.ts`) as a plugin menu;
  - the check of both sides, and the conflict list with Use Obsidian's text / Keep Glossa's / Keep both;
  - the status, without the network.
- Join the shared sync runner: "Sync with Obsidian now" in the plugin's card with the runner's summary, "Needs you"
  list and "Last synced".
- Port the Go tests in `obsidian_test.go` to run against the plugin with a temporary vault folder. Keep the cases that
  test behaviour; drop ones that only repeat another.

## 3. Moving people over

On the first start after the update, the built-in Obsidian plugin is installed. If the person had the Go connection
on, turn the plugin on, turn the old connection off, and carry over in one migration:
- the vault folder and subfolder, and the last export and import times;
- every `obsidian_links` row into `plugin_links` (device), keeping both hashes so the first sync sees no false changes.

It must be safe to run twice and must never lose a link. Leave `obsidian_links` in place, unused, for one release.
Settings → Connections no longer lists Obsidian once the plugin is installed.

## Tests

- **Go:** the host additions (including that the folder limits still hold); the plugin against a temporary vault (the
  ported cases); the migration (connection on and off, run twice, links and hashes carried); the bundle check. Run
  only the packages you touch.
- **e2e:** one check in a new `obsidian.e2e.mjs`: turn Obsidian on with a test vault, send a note, edit the file, sync,
  settle the conflict. Run only that file.
- No unit tests for wording. A screenshot at 1536×816 of the card with a summary and a conflict, with the conflict list
  in frame.

## Rules

- No real network. Never use the user's real Obsidian vault or real Glossa library: use temporary folders.
- Permissive licences only.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Run long commands with timeouts, and close every process
  you start, including `glossa-e2e.exe` and e2e node processes. One e2e process at a time. Never the full e2e suite.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
- Finish with a short report: commits, what the host gained, what moved, differences from the Go connection, and
  what T51b must know to remove it.
