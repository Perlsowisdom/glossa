# 0029: A rolling cap on how much of a work goes to online AI models

Status: Accepted, 18 December 2026 (T118). The user's words: "Short quotes are allowed, you just need to include rules that prevents an ai
from scraping a bunch of 'short' quotes together. Setting a usage and time limit for a given source is probably good, like only x% of a
book can be accessed every 30 or 45 days."

## Context

The gate limits each result to the quoting limit, but nothing stopped many requests adding up to most of a work.

## Decision

- The cap applies to a work whose kind is Free to read or Personal copy, or whose licence has a print or export limit. Free to use and
  Open, with credit have none. A model on this computer is never capped or counted.
- Default: 5% of the work in any 30 days, never looser than the licence's own export percentage. Pages count as `reader.CharsPerPage`
  characters. A work whose size is not known is capped at 20 pages in 30 days.
- What counts is the characters of the work's text actually sent, after the gate cuts it, from every route: the assistant (chat, tools,
  attachments), the MCP server, the local API and plugins. The counts live in `library.db` (tables `ai_sends`, `work_sizes`), because the
  MCP server runs in its own process. Rows older than 400 days are deleted when the library opens. The tables stay on this device.
- When the cap is reached the gate refuses with a plain message that says when it frees up; when only part fits, that part is sent and the
  text says so.
- The licence details show the use ("AI: 2% of 5% used in the last 30 days", command `assistant.ai_usage`). The person may lower the cap at
  any time. Raising it (more percent or fewer days) follows the rule T117 set for the AI rule: their own work, or "I have permission from the
  rights holder", recorded with the date (`ai_cap_percent`, `ai_cap_days`, `ai_cap_confirmed`).

## Consequences

The cap only ever shortens or refuses text the other gate rules let through; no case refused before is allowed now.
