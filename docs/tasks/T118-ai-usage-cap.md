# T118: A rolling cap on how much of a work goes to online AI models

## Why
The user decided (18 December 2026): "Short quotes are allowed, you just need to include rules that prevents an ai from scraping a
bunch of 'short' quotes together. Setting a usage and time limit for a given source is probably good, like only x% of a book can be
accessed every 30 or 45 days." Today the gate (`internal/assistant/gate.go`, with T117's AI rule in `internal/licence/ai.go`) limits
each result to the quoting limit, but nothing stops many requests adding up to most of a work.

## The rule
- **Which works:** any work whose kind (T116, `licence.Kind()`) is Free to read or Personal copy, or whose licence has a print or
  export limit. Free to use and Open, with credit have no cap.
- **Which models:** online models only. A model on this computer (`Gate.Local`) is never capped and never counted.
- **Default cap:** 5% of the work in any 30 days. Never looser than the licence's own limit: when the export limit is a percentage
  below 5%, that percentage is the cap. Pages count as `reader.CharsPerPage` characters, as `QuoteLimit` does.
- **Counting:** characters of the work's text actually sent, after the gate cuts it.
  - The window rolls: what was sent more than 30 days ago stops counting.
  - Every route counts towards the same total: the assistant (chat, tools, attachments), the MCP server (core tools,
    `run_command`), the local API's ask, and plugin text. The MCP server runs in its own process, so the counts live in
    `library.db`, not in memory.
- **Size of a work:**
  - a Bible or reference work: its total text in characters, worked out once and kept;
  - a library book: the reader's own total.
  - If the size isn't known, use a cap of 20 pages in 30 days.
- **When the cap is reached:** the gate refuses with a plain message, for example: "Not sent: this month's share of *Title* for
  online AI models (5%) is used up. It frees up from 3 January, or use a model on this computer." When only part fits, send the
  part that fits and say so, as the quoting limit does now.
- **The person's control:**
  - The licence details show the use: "AI: 2% of 5% used in the last 30 days".
  - The person may lower the cap at any time.
  - Raising it follows T117's rule: their own work, or "I have permission from the rights holder", recorded with the date.

## Build
- A new migration in `internal/store/migrations` (the next number after the highest there now) for a table of sends: the work (kind
  and id), the characters and the time. Writes go through `internal/store` as AGENTS.md requires. Add old rows' clean-up when the
  library opens: delete rows older than the longest window.
- The cap check is in the gate, so every route that already passes through `Gate.Work`, `Gate.Book` and `Gate.File` gets it. Find
  the routes with `grep -rn "Gate{" internal`.
  - The gate needs the work's id and a store. Pass them in as small interfaces, so the gate tests can use a fake store and clock.
  - The MCP and local API routes build `Gate{Local:false}` in several places: give each the store.
- Fields on the licence for the cap the person set (`ai_cap_percent`, `ai_cap_days`), following how T117 stored `ai_use`. Show them
  in the same "Save AI rule" editor.
- Write `docs/adr/0029-ai-usage-cap.md`, **Accepted 18 December 2026**, quoting the user's words above. Add it to the ADR README,
  and add a line to `docs/privacy.md` saying the counts stay on this computer.

## Rules
- Never loosen the gate: every case refused today stays refused. Keep `TestKindsLoosenNothing` and `TestAIRuleLoosensNothing`
  passing.
- No real network in tests. Use a fake clock for the window.
- Code that starts goroutines needs a leak test (AGENTS.md). Close every row set.

## Checks
- Go tests for `internal/licence`, `internal/assistant`, `internal/store`, `internal/mcp`, `internal/localapi` and anything else you
  touch.
- vitest for the frontend files you touch; `npx tsc --noEmit`; `gofmt -l`; `go vet ./...`.
- No e2e.
