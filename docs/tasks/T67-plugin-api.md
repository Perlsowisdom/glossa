# T67: Plugin API additions (build)

Brief, 9 December 2026. The user chose three additions to the plugin API (version 1 stays 1: these only add):
**T67a** reading Bible and book text, and opening things in Glossa's window; **T67b** plugins adding commands that
other apps and AI tools can find and run. They touch the same files (`internal/plugin/manifest.go`,
`docs/glossa.d.ts`, `docs/plugins.md`), so they run one after the other: T67b starts from main after T67a is merged.

Read these first: `AGENTS.md` (including Testing); `docs/plugins.md`; `docs/glossa.d.ts`; `internal/plugin/`
(`manifest.go` permissions, `api.go`/`apis.go` the glossa object, `runtime.go` limits, `install.go` and the install
screen's wording in `words.go`); `internal/assistant/mcptext.go` (T65c's licence gate, `TextGate`); 
`internal/command/command.go` and `internal/command/all/policy.go` (the writes, secret, internal and text marks);
`internal/localapi/` (T66a) and `internal/mcp/gateway.go`.

Never weaken: the install screen, "Not reviewed", permission approval (a new permission must be shown on the install
screen in plain words, and an update that adds it must be flagged as asking for more), plugin limits, the licence
gate, sync encryption, the merge and bin rules. No new dependencies. No real network in tests.

## T67a: Reading text, opening places

1. **New permission `text.read`** ("Read Bible and book text in your library, within each book's licence"):
   - `glossa.text.passage(ref, { bible? })` → the passage text from the person's Bibles (default Bible if none given).
   - `glossa.text.book(bookId, { section?, query? })` → a section or excerpt of a library book.
   - Both go through **the same licence gate as MCP and the local API** (`assistant.TextGate` / `textGates`): reuse it,
     don't copy it. If `internal/plugin` can't import `internal/assistant` without a cycle, inject the gate as a
     function when the manager is built (as other services are). Books whose licence refuses text give a plain error,
     never the text. Results respect the runtime's result size limit.
   - Add it to the permission list, the install screen words, the store's "asks for more" check, `glossa.d.ts`,
     the d.ts parity test, and `docs/plugins.md`.
2. **`glossa.ui.open(target)`**, no permission, where target is
   `{ kind: "passage", ref, bible? } | { kind: "book", bookId, place? } | { kind: "note" | "sermon", id } | { kind: "search", query }`.
   - Only allowed while the person is using the plugin (a menu entry, a button, or a dialog the person answered), the
     same rule as `ui.dialog`. Otherwise it throws a plain error. A plugin can't pull the window around on its own.
   - Reuse the open event T66a added for `/v1/open` (the same validation of refs and ids): don't build a second route.
3. Tests: permission refused without `text.read`; licence-refused book gives no text; the gate's limits apply;
   `ui.open` refused outside a person-started call and works inside one; the install screen shows the new permission;
   the update check flags it. Update the plugin e2e only if it already covers the install screen (one check, run only
   that file). Keep `docs/plugins.md` + `glossa.d.ts` under the assistant guide cap
   (`go test ./internal/assistant/ -run TestTheGuideLoadsOnlyWhenAskedAndStaysSmall`).

## T67b: Plugins add commands

1. **Declaring them** in `plugin.json`: `"commands": [{ "id": "summarize_note", "description": "...", "writes": false,
   "args": { "note_id": { "type": "string", "description": "..." } } }]` (a small schema like the commands' own).
   Ids are lowercase words and underscores; at most 20 commands; descriptions up to 300 characters. `lint.go` checks it.
2. **Running them**: a new optional handler `command(id, args, context)` in `PluginHandlers`. Glossa registers each as
   `plugin.<pluginId>.<id>` only while the plugin is installed **and on**, and removes it when turned off or removed
   (check how the registry can add and remove at run time; add that if needed, with a test).
   - They show in `find_command`/`run_command` (MCP) and the local API like any command. The plugin runs under its
     own permissions and limits, as for a menu entry.
   - A command is marked as writing if it declares `writes: true` **or** its plugin has any permission that can
     change the library (`items.write`, `books.add`, `links`): Glossa can't check what the code does, so it errs
     safe, and the local API then needs a write token. Lint rejects `writes: true` from a plugin with no such
     permission.
   - Never marked secret or internal-callable through them: a plugin command can't run other commands.
   - If the plugin has `text.read`, its commands are marked Text so the licence gate applies to what they return.
   - `ui.dialog` and `ui.open` are refused inside a command (no person is using the plugin), with a plain error.
3. Show the commands in the plugin's card and on the install screen ("Adds commands other apps can run: …"), and in
   Settings → Advanced → Commands under the plugin's name.
4. Tests: registration follows the switch; a command runs and returns `{text, data}`; permissions and limits hold;
   a write command needs a write token in the local API; text-marked results are gated; lint rejects bad ids.
   Docs in `docs/plugins.md` and `glossa.d.ts` (stay under the cap) and a line in `docs/mcp.md` and
   `docs/local-api.md` that plugin commands appear there.

## Rules for both

Commit after each step with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`,
messages ending with a blank line and `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Don't push; don't
commit `frontend/dist`; never stash or switch branches; don't touch the main checkout, `%LOCALAPPDATA%\Temp\glossa-check`,
`xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`. Run every command in the foreground. Before finishing: `gofmt -l`,
`go vet ./...`, `go test ./...`, and `npm run build` + vitest in `frontend` if the frontend changed. Screenshots of any
changed screen, light and dark, as `t67a-*.png` / `t67b-*.png` in `frontend/e2e/shots/`.
