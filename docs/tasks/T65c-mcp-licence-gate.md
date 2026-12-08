# T65c: The licence gate for book text reached through run_command

Brief for one agent (Sonnet), 8 December 2026. T65a (merged) changed `glossa mcp` to 14 core tools plus
`find_command` and `run_command`. The core tools that read books and Bibles go through the same licence gate as the AI
assistant (`Gate{Local:false}`: quoting limits, personal copies withheld; ADR 0011). But commands reached through
`run_command` return book and Bible text without it. The user chose on 8 December: **apply the licence limits to them
too.** Nothing is hidden; long or restricted text is cut or withheld as it is for the assistant.

Read these first: `AGENTS.md` (including its Testing section); `docs/adr/0011-ai-assistant.md` (the licence gate);
`internal/assistant/` (the gate and `mcpcore.go`); `internal/mcp/gateway.go` and `server.go`;
`internal/command/all/policy.go`.

Commit after each step.

## What to do

1. **Mark the commands that return text from books or Bibles** (a new mark beside `secret` and `internal`, for
   example `Text`, set in `policy.go` with the others, so a later command is easy to add). T65a's report listed these:
   - library books: `book.section`, `book.excerpt`, `book.file` (PDF bytes), `book.verse_text`, `book.copy`,
     `search.query` and `search.refs` (snippets), `highlight.list`, `highlight.export`, `document.quote`;
   - Bibles and reference works: `bible.read`, `bible.parallel`, `bible.search`, `apibible.passage`,
     `apibible.search`, `lexicon.lookup`, `word.study`, `reference.for_passage`, `report.passage`, `report.word`,
     `report.topic`.
   Check the list against the registry: add any other command that returns book or Bible text, and leave out any that
   doesn't. `ccel.get` and `gutenberg.get` are public domain; `export.make`, `export.data` and `backup.create` write
   files under the export rules: say what you decide for these and why.
2. **Over MCP, `run_command` passes a marked command's text through the gate**, the same way the core tools do
   (reuse the gate; don't copy it). A command whose result can't be gated sensibly (for example `book.file`'s PDF
   bytes, or `book.copy`) is refused over MCP with a plain message instead, and marked so `find_command` doesn't list
   it. The CLI and the app's own interface are unchanged.
3. **The policy test** checks that every marked command is gated or refused over MCP. One MCP test runs a gated
   command through `run_command` against a book with a restrictive licence and gets the limited text; one shows a
   refused command.

## Tests

- `go vet ./...` and `go test ./...`. No frontend change expected; if there is one, `npm run build` and vitest in
  `frontend`. No e2e.

## Rules

- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`. No real network
  in tests. Never touch the user's real library, keys or apps.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank line,
  then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Never weaken the licence gate. Leave `docs/mcp.md` to T65b.
- If part of this can't be done as written, do the rest and say what and why in the report.
