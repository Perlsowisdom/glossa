# T65a: Polish the CLI and MCP surface

Brief for one agent (Sonnet), 7 December 2026. The user: "I'd like a new agent to polish the api for other apps to
connect to glossa." Agreed with the user on 7 December: tidy the CLI and MCP commands, rename freely (it's an alpha;
no aliases), and change the MCP server from one tool per command (263 tools) to **core tools plus a gateway**: the
most common tasks are one call each, and everything else is reached through `find_command` and `run_command`. **T65b**
(a later Haiku agent) writes the docs. A local API on the running app (T66) and the plugin API (T67) are separate tasks.

Read these first: `AGENTS.md` (including its Testing section); `docs/mcp.md`; `internal/command/command.go` and
`schema.go`; `internal/mcp/server.go`; `internal/assistant/mcpmode.go` (the 12 read-only, licence-gated assistant
tools); `cmd/glossa/main.go`; the review in the coordinator's notes, summarised here:

- 263 commands, all MCP tools, including UI-only and internal ones (`app.*`, `assistant.*`, `problems.*`,
  `plugin.invoke`, the unused `connect.*`).
- Commands that take secrets (`apibible.set_key`, `sync.unlock`, `plugin.set_secret`, `*.set_credentials`, any other
  that takes a key, token or password) are reachable over MCP, so the secret passes through the client's model.
- Mixed naming: `cite.styles_search` against `sync.conflicts.dismiss` and `plugin.settings.get`; `itemId` next to
  `item_id`; `licence` and `license`.
- 118 of 649 parameters have no description. `writes` is false on some commands that change state (for example
  `apibible.clear_key`).

Commit after each step.

## What to do

1. **Naming rule, then a rename table.** Rule: ids are `area.verb` or `area.thing.verb`, every segment lower
   snake_case; dots only between area, thing and verb (so `cite.styles_search` becomes `cite.styles.search` if
   `cite.styles.*` is a group). Parameters are snake_case. One spelling: `licence` (Glossa's word); keep a different
   spelling only where it is an outside format's own field (SPDX, DBL), and say so in its description. Write the table
   of every rename (old id or parameter, new one) into `docs/tasks/T65a-renames.md` and commit it **before** renaming.
   Rename only what breaks the rule; don't reorganise areas.
2. **Do the renames** everywhere: Go, the frontend's calls, plugins and `docs/glossa.d.ts` if they name a command id,
   tests and e2e. No aliases. Grep for each old id afterwards; none may remain (except in the renames table).
3. **Command metadata.** Add to `command.Command` what the surfaces need, set for every command:
   - `writes` correct for every command that changes anything (library, settings, keychain, files).
   - a `secret` mark for commands that take a key, token or password. **Over MCP they are never offered and
     `run_command` refuses them** with a plain message ("Type this in Glossa's Settings; it isn't sent through other
     apps."). The CLI keeps them.
   - an `internal` mark for commands only the interface or Glossa itself uses (`app.*`, `assistant.*`, `problems.*`,
     `plugin.invoke`, `connect.*`, and others you find). `find_command` doesn't list them; `run_command` refuses
     them over MCP. The CLI keeps them but `glossa help` lists them only with `--all`.
   - a description on every parameter (`desc` tag), one plain line each.
   A Go test checks the rules for every registered command (id format, every parameter described, secret commands
   never reachable over MCP). That one test is the only new unit test for this step.
4. **MCP: core tools plus a gateway** (`glossa mcp`):
   - **Core tools, one call each**, for the most common tasks. Start from the assistant's 12
     (`search_library`, `read_passage`, `list_bibles`, `read_book`, `list_notes`, `read_note`, `list_sermons`,
     `read_sermon`, `list_highlights`, `passage_report`, `word_report`, `look_up_word`) and add the few writes people
     do most: `write_note` (create, or update by id) and `add_highlight`, if the commands exist to back them. Short
     descriptions; small schemas. Reuse the assistant's code, don't copy it.
   - **`find_command`**: a word search over ids, summaries and parameter names of every command that isn't `internal`
     or `secret`; returns at most about 15 matches, each with id, summary, `writes`, and its parameter schema, so one
     call is usually enough before `run_command`. With no words, it lists the areas and their command counts.
   - **`run_command`**: `{id, params}`; runs any command `find_command` can list; refuses the rest. Errors as today
     (`code: message`).
   - Commands added later (including any a plugin registers in future) appear in `find_command` without new tools.
   - **Licence gate:** the core tools that return book or Bible text go through the same licence gate as
     `mcp-assistant` (an MCP client is an AI model). Don't change what `run_command` returns for other commands; in
     your report, list which commands reachable through `run_command` return book text without the gate, so the
     coordinator can raise it with the user.
   - Keep the protocol versions, annotations (`readOnlyHint`, `destructiveHint`) and error codes as today.
   - `glossa mcp-assistant` stays as it is (its 12 tools), apart from any renames.
5. **CLI** (`cmd/glossa`): `help` lists areas and commands without `internal` ones (all with `--all`); `describe <id>`
   unchanged; errors for an unknown id suggest the nearest ids.

## Tests

- Go: `go vet ./...` and `go test ./...` (some tests skip on this PC; CI runs them). Update the MCP server tests for
  the new tool list: one test each for a core tool, `find_command`, `run_command` running a command, and
  `run_command` refusing a secret and an internal command.
- Frontend: `npm run build` and vitest in `frontend`. e2e: only the files your renames touch, one at a time; never
  the full suite.
- If anything under `plugins/` changes, run `npm run build` inside `plugins/` and commit the rebuilt bundle.
- The assistant guide (`docs/plugins.md` plus `docs/glossa.d.ts`) must stay under 48 KB:
  `go test ./internal/assistant/ -run TestTheGuideLoadsOnlyWhenAskedAndStaysSmall`.

## Rules

- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`. No real network
  in tests. Never touch the user's real library, keys or apps.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank line,
  then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Never weaken the licence gate, plugin permissions, the install screen, "Not reviewed", sync encryption or the
  merge and bin rules. Keys go in the credential store, never in logs.
- Docs other than the renames table are T65b's; leave `docs/mcp.md` for it, except fixing ids it names.
- If part of this can't be done as written, do the rest and say what and why in the report.
