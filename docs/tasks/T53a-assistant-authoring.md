# T53a: The assistant writes plugins and themes

Brief for one agent (Sonnet), 3 December 2026. Step 6 of ADR 0017's order of work. ADR 0017's section "The assistant
can write plugins and themes" is the specification; read it closely, with ADR 0011 (the assistant: drafts, never
changes the person's data).

T53 is split in two. **This part** builds the authoring context, the check tool and the "Install draft" path. **T53b**
(a separate, later agent) writes the docs and the help text.

Read these first:
- `AGENTS.md` (including its Testing section);
- ADR 0011 with its addenda, ADR 0017 with all addenda;
- all of `internal/assistant` (`service.go`, `chat.go`, `tools.go`, `cli.go`, `mcpmode.go`, `provider.go`, `gate.go`);
- `frontend/src/views/chat.ts`, `assistantwords.ts` (how a ```` ```draft ```` block becomes a card);
- `internal/plugin` (`manifest.go`, `install.go` and `plugin.check_file`, `plugin.install`, `themes.go`,
  `runtime.go`), `docs/plugins.md`, `docs/themes.md`, `docs/glossa.d.ts`, `plugins/` (the built-in sources).

Commit after each step.

## 1. Authoring context, only when asked

- When the person asks for a plugin or a theme, load the authoring context: `docs/plugins.md`, `docs/themes.md`,
  `glossa.d.ts`, the permission list (from the manifest code, so it can't drift), the design tokens, and one or two
  built-in plugin sources as examples. Ordinary chats must not grow: decide how it is triggered (for example a tool the
  model calls, `plugin_authoring_guide`, that returns the context, or a plain switch in the chat), and say why in a
  dated "Addendum (Proposed)" to ADR 0017.
- Embed what's needed in the binary (`go:embed`); never read the repository at run time. Keep the context within a
  sensible size (measure it; trim examples first).
- Work for every provider the assistant has: API key, local model, and the Claude Code / Codex CLIs (where tools are
  limited; see `cli.go` and `mcpmode.go`).

## 2. The check tool

- One assistant tool, for example `check_plugin_draft`, that takes the draft's files (`plugin.json`, `main.js`,
  `theme.css`, a README) and returns plain findings: the manifest check, the permissions it asks for in plain words, a
  trial load in a runtime with **no permissions** (syntax errors, a missing handler, an unknown `glossa` call), and a
  theme's stylesheet against the allowed tokens (no `url()` to the network, no `@import`, no scripts).
- Reuse the existing checks (`plugin.check_file`, the theme check); don't write a second set.
- It installs nothing, writes nothing outside a temporary folder it cleans up, and uses no network.

## 3. Drafts and "Install draft"

- A plugin or theme the assistant writes is a draft, shown as a card in the chat like other drafts: its name, kind,
  the permissions in plain words, the files (folded), the check's findings, and **Install draft**, **Save as…** (a
  folder or `.zip`) and **Copy**.
- **Install draft** goes through the same path as Install from file: the install screen with "Not reviewed", the
  permission list and the person's approval. It lands turned off, like any installed plugin. The assistant never
  installs, enables or grants permissions itself, and no tool can.
- Decide the draft format (for example one fenced block per file inside a ```` ```plugin ```` block) so it streams well
  and parses safely; refuse paths with `..`, absolute paths or more than the install limits.

## Tests

- **Go:** the context loads only when asked and stays under its size; the check tool on good and bad drafts (bad
  manifest, a permission typo, a syntax error, a theme with `@import` or remote `url()`); no tool can install or enable;
  the draft parser refuses unsafe paths. Run only the packages you touch.
- **e2e:** one check in the existing assistant fake setup (restore from git history if T62 removed it): a fake model
  returns a small plugin draft; the card shows; Install draft opens the install screen with "Not reviewed"; approving
  installs it turned off. Run only that file.
- No unit tests for wording. A screenshot at 1536×816 of a draft card.

## Rules

- No real network: use the assistant's fake provider; never call a real model. Never use the user's real library or
  API keys.
- Never weaken the install screen, "Not reviewed", the permission approval or the plugin limits.
- Permissive licences only.
- Run `npm ci` in `frontend/` and `plugins/`; no junctions. Run long commands with timeouts, and close every process
  you start, including `glossa-e2e.exe` and e2e node processes. One e2e process at a time. Never the full e2e suite.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist` (if an e2e build rewrites it, leave it uncommitted). Don't push. Never `git stash`.
  Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Use `scripts\build.ps1` for any app build. Plain words in the interface.
- Finish with a short report: commits, how the context is triggered and its size, the draft format, test results, and
  what T53b must document.
