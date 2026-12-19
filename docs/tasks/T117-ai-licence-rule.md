# T117: An AI rule in every licence

## Why
The user asked: "is there any way to ensure that our ai integration doesn't violate the current licensing restrictions that
someone puts in place?" The assistant gate (`internal/assistant/gate.go`) already refuses works whose licence forbids keeping a
copy, keeps a personal copy's text on a local model, and cuts text to the quoting limit. But some licences and publishers' terms
speak to AI directly: some forbid sending text to AI services, training, or text and data mining; some allow it in so many words
(STEPBible's terms: "send it to AI servers without requesting permission"). Glossa doesn't read those words, and the person can't
see or set an AI rule.

## What to build
Built on T116's licence kinds: read `C:\Users\perlj\Documents\Claude\Projects\Xegesis-wt\notes\swarm.md` and T116's ADR 0028 first.

1. **An AI field on `Licence`**, `ai_use`, one of:
   - `allowed`: may go to any model, within the quoting limit;
   - `local`: only to a model on this computer;
   - `none`: never sent to a model.
   Empty means "from the kind": Free to use and Open, with credit → allowed; Free to read → allowed within the quoting limit;
   Personal copy → local (as today).
2. **Reading the words.** `FromRights` and the Bible catalogue licence mapping (`internal/bible/licence.go`, `sword_licence.go`,
   `repos/licence.go`) look for AI terms. Words forbidding AI use, machine learning, AI training, or text and data mining
   (including "TDM" reservations) → `none`. Words explicitly allowing AI use → `allowed`. Anything else that mentions AI →
   `local` until the person confirms. Keep the matched words in the record, so the details can quote them.
3. **The gate.** Every path that sends text to a model goes through the AI rule:
   - assistant chat;
   - attachments;
   - the MCP server;
   - the local API's ask;
   - plugin text when the plugin has the assistant or network permission.
   Find each path with `grep` for `Gate{` and `ResultGate`. A refusal says which work and why, in the words the gate uses now.
4. **The person's control.** The licence details show the AI rule in one line ("AI: may be sent", "AI: only to a model on this
   computer", "AI: never sent") with the quoted words when there are any.
   - The person can always make the rule stricter.
   - They can make it looser only for their own work, or by confirming "I have permission from the rights holder". The
     confirmation is recorded with the date, like other changes by the user.
5. **What the model is told.** The assistant's instructions say that quoted text is under the works' licences and must not be
   reproduced beyond what was sent.
6. **Docs.** Add an addendum to `docs/adr/0011-ai-assistant.md`: **Accepted 18 December 2026**, quoting the user's question
   above. Also update `docs/privacy.md` if it lists what goes to a model.

## Rules
- Never loosen today's gate. Every case refused now stays refused; test the old cases.
- No real network in tests.
- Write the field name and values to the shared notes file.

## Checks
- Go tests for `internal/licence`, `internal/assistant`, `internal/mcp`, and whatever else you touch.
- vitest for the frontend files you touch; `npx tsc --noEmit`.
- `gofmt -l`, `go vet ./...`.
- No e2e.
