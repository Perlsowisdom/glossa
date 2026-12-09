# T66a: A local API on the running app (build)

Brief for one agent (Sonnet), 9 December 2026. Builds **ADR 0019** (`docs/adr/0019-local-api.md`), accepted by the user
on 9 December: other apps on this computer can open places in the running Glossa, read the open library and change it,
each app approved once by the person. **Off by default** (the user confirmed this). **T66b** (a later Haiku agent)
writes the docs.

Read these first: `AGENTS.md` (including its Testing section); `docs/adr/0019-local-api.md` (the decision: follow it
exactly); `docs/adr/0009-privacy.md`; `app/main.go` (how the app runs commands and emits events);
`internal/mcp/gateway.go` and `server.go` and `internal/assistant/mcpcore.go`, `mcptext.go` (T65's core tools,
`find_command`, `run_command`, the secret, internal and text marks and the licence gate: reuse them);
`internal/command/all/policy.go`; `frontend/src/views/settings.ts` (the Advanced group).

Commit after each step. Run tests in the foreground; don't start background commands and wait for them.

## What to do

1. **The listener** (a new package, for example `internal/localapi`, started and stopped by `app/`):
   - Listens only while the switch is on and the app is open, on `127.0.0.1` and `::1` only, on a fixed default
     port with a fallback. The port in use goes in a small JSON file in Glossa's settings folder (removed when it
     stops), so apps can find it.
   - Refuses any request whose `Host` is not `127.0.0.1`, `[::1]` or `localhost` with the port. Sends no CORS headers
     and answers no preflight, so a web page can't use it.
   - Size limits on requests and results, a timeout per call, and after many wrong tokens in a row it pauses new
     connection requests for a while.
   - Paths start with `/v1/`.
2. **Connecting an app** (`POST /v1/connect` with the app's name and the levels it wants: `open`, `read`, `write`):
   Glossa shows a window in the running app: "<App> wants to: open passages and books in Glossa / read your library /
   add and change notes, highlights and lists. Allow?" with Allow and Deny. The request waits for the answer (with a
   timeout). On Allow it returns a token; only a hash of the token is stored, with the app's name, its levels and
   when it connected. On Deny, a plain refusal. Calls send the token as `Authorization: Bearer <token>`.
3. **What a token can do**, only within its levels:
   - **open**: `POST /v1/open` with a passage, a book (and a place in it), a note, a sermon or a search. The running
     app shows it (an event to the frontend that uses the existing routes) and comes to the front if it can.
   - **read**: the T65 core tools that only read, and `find_command`/`run_command` limited to commands that don't
     write. Book and Bible text goes through the same licence gate as MCP (T65c): reuse it, don't copy it.
   - **write**: `run_command` for commands that write, plus `write_note` and `add_highlight`. Record which app made
     each change in the change history if the history can hold that; if it can't without a schema change, say so in
     the report and put the app's name where it is shown instead (for example a note's change entry), without a
     migration.
   - **Never**, whatever was granted: commands marked secret or internal, and text commands refused over MCP.
   - Errors are JSON `{"error": {"code", "message"}}` with fitting HTTP status codes.
4. **Settings → Advanced → "Other apps"** (a new page in the Advanced group, id `apps`): the switch "Let other apps on
   this computer use Glossa" (off by default), the address in use when on, and the list of connected apps with what
   each may do, when it connected, and Remove. Turning the switch off stops the listener at once; tokens stay until
   removed. The row style is the same as the other Settings pages.
5. **Privacy overview** (Settings → Privacy): one row for this feature, like the others ("Other apps on this
   computer", On/Off, "Change" opens the new page). It never uses the internet; say so in the row.

## Tests

- Go: tests with a fake client against the real listener on a random port (no real network beyond loopback): off
  means nothing listens; a wrong `Host` is refused; connect then Allow gives a token that works, Deny gives none;
  each level is enforced (a read token can't write; nobody reaches a secret or internal command); book text is gated;
  the token is stored only as a hash. `go vet ./...` and `go test ./...`.
- Frontend: `npm run build` and vitest. At most one e2e check (turn the switch on, a fake app connects, the window
  appears, Allow, the app is listed, Remove); run only that file.
- Screenshots of the new Settings page and the approval window at 1536 x 816, light and dark, into
  `frontend/e2e/shots/t66a-*.png`.

## Rules

- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`. Never touch the
  user's real library, keys or apps. No real network in tests (loopback only).
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank line,
  then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Standard library only for HTTP (`net/http`); no new dependencies. Permissive licences only.
- Never weaken the licence gate, plugin permissions, the install screen, sync encryption or the merge and bin rules.
  Tokens never go in logs.
- If part of the ADR can't be done as written, do the rest and say what and why in the report.
