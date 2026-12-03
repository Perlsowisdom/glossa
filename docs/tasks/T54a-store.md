# T54a: The plugin and theme store

Brief for one agent (Sonnet), 3 December 2026. Step 7 of ADR 0017's order of work. ADR 0017's section "The store" is
the specification; read it closely. The user agreed on 3 December 2026 to create the public repository
`Perlsowisdom/glossa-plugins`. It exists now and is empty.

T54 and T63 (plugin management like Obsidian's) are built together, in three parts. **This part** builds the store's
core in Glossa and the contents of the store repository. **T63a** (a separate, later agent) builds the plugin manager
screens, including Browse. **T63b** (Haiku) writes the docs. Build no new screens here beyond what step 4 needs.

Read these first:
- `AGENTS.md` (including its Testing section);
- ADR 0017 with all addenda, ADR 0009 (network features are named and off until used), ADR 0003 (licences);
- `internal/plugin` (`manifest.go`, `install.go`, `manager.go`, `commands.go`, `net.go`), and how the existing
  network features fetch (`internal/update`, `internal/gutenberg`) so you reuse their client, limits and wording;
- `frontend/src/views/plugins.ts` (Install from file, the install screen, "Not reviewed").

Commit after each step.

## 1. The store repository's contents

Build it in a new local git repository at `C:\Users\perlj\Documents\Claude\Projects\Xegesis-wt\glossa-plugins` (run
`git init` there; add no remote; never push; the coordinator pushes after review). It holds:
- `index.json`, in a format you define in a JSON Schema beside it (`index.schema.json`): a `format` number, and for
  each entry the id, name, kind, version, author, licence (SPDX), a one-line description, the permissions, the download
  URL of a release asset, its SHA-256, and the minimum Glossa version;
- `themes/<id>/`: one small sample theme (permissive licence, design tokens only), and `scripts/pack.mjs`, which zips a
  plugin or theme folder reproducibly and prints its SHA-256;
- `scripts/check.mjs` and `.github/workflows/check.yml`: on every pull request, check the index against the schema;
  each entry's `plugin.json` matches its entry (id, kind, version, permissions); the licence is on an allowed list
  (OSI-approved; keep the list in one place: which licences to allow is still the user's decision); the permissions
  are ones Glossa knows; the download's SHA-256 matches. Standard GitHub-hosted runners only, no paid features, no
  secrets.
- `README.md` (how to submit: a pull request with the release asset and the index entry; a maintainer reviews every
  submission, and nothing is listed without that review) and `LICENSE` (MIT).
List the sample theme in `index.json` with a placeholder URL and the real SHA-256; the coordinator makes the release.

## 2. Fetching the index (Go)

- New commands, for example `store.index`: fetch `index.json` from
  `https://raw.githubusercontent.com/Perlsowisdom/glossa-plugins/main/index.json`, only when the person opens Browse.
  HTTPS only; allow only GitHub's hosts (github.com, raw.githubusercontent.com and the release-asset hosts GitHub
  redirects to); a size limit and a timeout; no cookies; send nothing about the person (no library data, no ids).
- Return the entries with what Glossa knows about each: installed or not, the installed version, an update is
  available, the update asks for more permissions, or it needs a newer Glossa (a dev build counts as newest).
- Skip and report entries that don't parse; never fail the whole list for one bad entry.

## 3. Installing and updating from the store

- `store.install` (and update): download the zip, check its size and SHA-256 against the index **before** opening it,
  then use the same check and install path as Install from file. A store install is marked reviewed (no
  "Not reviewed"); everything else is the same: the permission list, the person's approval, and it lands turned off.
- An update that asks for more permissions asks again, showing only what is new; an update keeps the plugin's settings,
  secret and links, and keeps it on or off as it was.
- A wrong hash, a different id or kind than the index says, or a version that doesn't match: refuse, say so plainly,
  install nothing.

## 4. A minimal way to try it

So T63a has something to build on and the e2e can run: one plain "Browse plugins and themes" button in Settings →
Plugins that lists the entries with Install or Update. T63a will replace it.

## Record

A dated "Addendum (Proposed)" to ADR 0017: the index format, the hosts, the limits, how "reviewed" is recorded, and
the licence list as an open decision.

## Tests

- **Go,** against an `httptest` server only: the index parses and bad entries are skipped; a hash mismatch installs
  nothing; an update with more permissions asks again; a too-new minimum version; a redirect to a host not allowed is
  refused. Run only the packages you touch.
- `node scripts/check.mjs` in the store repository against the sample index and a broken copy (a local run; it must
  not need the network when given a local file for the download).
- **e2e:** one check: Browse lists a fake index served locally, Install shows the install screen without
  "Not reviewed", and approving installs it turned off. Point the app at the fake index with a test-only setting or
  environment variable that a release build ignores. Run only that file.
- No unit tests for wording. A screenshot at 1536×816 of the Browse list.

## Rules

- **No real network in tests**, and don't fetch the real repository during the task. Never use the user's real
  library or keys.
- Never weaken the install screen, "Not reviewed" for files and drafts, the permission approval or the plugin limits.
- No signing key; never create, read or handle `GLOSSA_UPDATE_KEY`.
- Permissive licences only for anything you add to Glossa. GitHub Actions must stay free.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Run long commands with timeouts, and close every process
  you start, including `glossa-e2e.exe` and e2e node processes. One e2e process at a time. Never the full e2e suite.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist` (if an e2e build rewrites it, leave it uncommitted). Don't push. Never `git stash`.
  Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com` (in both repositories). End each commit
  message with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
- Finish with a short report: commits in both repositories, the index format, the hosts and limits, test results,
  what the coordinator must do to publish (release asset, push), and what T63a must know.
