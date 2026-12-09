# T66b: Docs for the local API

Brief for one agent (Haiku), 9 December 2026. Start only after T66a is merged. Read T66a's brief
(`docs/tasks/T66a-local-api.md`), ADR 0019 and T66a's merge commit message first.

## What to do

1. **`docs/local-api.md`** (new): for people writing an app that talks to Glossa. How to turn it on (Settings →
   Advanced → Other apps), how to find the port (the port file), connecting (the request, the approval window, the
   token), the three levels, every `/v1/` path with one short example each (`curl` on one line), errors, limits, and
   what is never reachable and why. Check every path, field and message against the code; don't guess.
2. **`docs/privacy.md`**: one row or short section for the local API: off by default, this computer only, never the
   internet, each app approved, Remove in Settings.
3. **`docs/mcp.md`**: one line pointing to `docs/local-api.md` for apps that want to reach the running app.
4. **`docs/tasks/followups.md`**: add what T66a's report left for later.

## Rules

- Docs only. Don't change behaviour. If the docs can't be right without a code change, stop and say so.
- Never touch `%LOCALAPPDATA%\Temp\glossa-check`, `xegesis-check` or `%LOCALAPPDATA%\Programs\Glossa`.
- Don't commit `frontend/dist`. Don't push. Never `git stash`. Never switch branches.
- The git author email is `52300301+Perlsowisdom@users.noreply.github.com`. End each commit message with a blank
  line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. Commit after each step.
- No new tests, no e2e runs. Plain words.
