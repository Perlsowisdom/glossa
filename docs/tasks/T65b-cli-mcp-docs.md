# T65b: Docs for the CLI and MCP polish

Brief for one agent (Haiku), 7 December 2026. Start only after T65a and T65c are merged (T65c: the licence gate for book text through run_command; describe it in docs/mcp.md). Read T65a's brief
(`docs/tasks/T65a-cli-mcp-polish.md`), its renames table (`docs/tasks/T65a-renames.md`) and its merge commit message
first.

Read these first: `AGENTS.md`; `docs/mcp.md`; `cmd/glossa/main.go`; `internal/mcp/server.go` as merged.

## What to do

1. **`docs/mcp.md`**: rewrite the Tools section for the new shape: the core tools (one line each: what it does), then
   `find_command` and `run_command` with one short example each, then what is never offered over MCP (commands that
   take a key or password, and internal ones) and why in one sentence. Keep "Add it to a client", "Assistant mode" and
   "Try it by hand" (update the example to a core tool or `run_command`).
2. **Every doc that names a renamed command or parameter**: grep `docs/`, `README.md`, `plugins/*/README.md` for each
   old id in the renames table and change it. If any `plugins/*/README.md` changes, run `npm run build` inside
   `plugins/`, commit the bundle, and run `go test ./internal/plugin/ -run TestTheShippedBundleIsTheBuildOfItsSource`.
3. **`docs/plugins.md`**: only if it names a renamed id. The guide (`docs/plugins.md` plus `docs/glossa.d.ts`) must
   stay under 48 KB: `go test ./internal/assistant/ -run TestTheGuideLoadsOnlyWhenAskedAndStaysSmall`.
4. **`docs/tasks/followups.md`**: add what T65a's report left for later.

## Rules

- Docs only. Don't change behaviour. If the docs can't be right without a code change, stop and say so.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- No new tests, no e2e runs. Plain words.
