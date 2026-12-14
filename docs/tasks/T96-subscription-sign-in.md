# T96: "Your subscriptions" on the Model page (Claude Code and Codex sign-in)

Brief, 14 December 2026. Medium. The user asked on 14 December 2026 to match the Any app's "Your subscriptions" row, where a
person picks "Claude", sees "Your Claude subscription (Pro or Max). No key needed.", "Signed in as …" and "Sign out", and picks a
model. The user approved this design: **"Yes, build it."**

## The rule that shapes it

Anthropic does not allow third-party apps to offer claude.ai login unless approved. So **Glossa never runs a claude.ai sign-in of
its own and never reads, copies or stores Claude Code's or Codex's tokens or credential files.** It only runs the person's own,
installed command-line tool, which signs in for itself:

- Claude Code (`claude`, already found by `assistant.cli.detect`): `claude auth status --json`, `claude auth login --claudeai`
  (opens the browser; Claude Code's own sign-in), `claude auth logout`. Check the exact JSON fields of `status` on this computer's
  version and handle unknown fields; never log the output whole (it holds the email; the email may be shown on the page only).
- Codex (`codex`): find its documented equivalents (`codex login`, `codex login status`, `codex logout`) from Codex's public docs.
  Codex is not installed on this computer, so write it against the docs and a fake, and say so in the report.

Read first: `internal/assistant/cli.go`, `cli_path.go`, `proc_windows.go`, `service.go` (`assistant.cli.detect`, providers),
`frontend/src/views/settings.ts` and `frontend/src/assistantwords.ts` (the Model page and its words), ADR 0011 (T36b part).

## What to build

1. **Commands** (in `internal/assistant`, defined like the others):
   - `assistant.cli.status {id}` → `{installed, signedIn, account?, plan?, method?}` from the tool's status command (no network of
     Glossa's own). `plan` only if the tool says it (for example a subscription type); never guess.
   - `assistant.cli.signIn {id}` → starts the tool's login **without a console window** (on Windows `CREATE_NO_WINDOW`; elsewhere no
     terminal), waits up to 5 minutes, can be cancelled, and returns the new status. The tool opens the browser itself. If the tool
     asks for input on standard input that Glossa cannot answer, stop and return a plain error telling the person to run the command
     in a terminal, with the exact command.
   - `assistant.cli.signOut {id}` → the tool's logout, then the new status.
   - All three refuse an `id` other than `claude-code` and `codex`, and run only the tool found by detection (the same path rules).
2. **The Model page**: a "Your subscriptions" row with **Claude** and **ChatGPT** chips (Claude Code and Codex underneath). Choosing
   one shows, in plain words:
   - "Your Claude subscription (Pro or Max), through Claude Code. No key needed." / the ChatGPT equivalent through Codex;
   - "Signed in as <account>" with **Sign out**, or **Sign in** (with "Opens your browser" under it) when signed out;
   - "Claude Code isn't installed" with the install link when not found (the existing link);
   - a **Refresh** link that re-runs status.
   Choosing a chip selects that provider for the assistant as the existing Claude Code / Codex choice does; keep the existing model
   choice behaviour. Keep the privacy note that these tools send what they read to their provider.
3. **Words** in `assistantwords.ts`; follow the page's existing style.
4. **Docs:** ADR 0011 addendum "Subscription sign-in through the tools (T96)", **Proposed**, stating the rule above.

## Tests

- Go: a fake `claude` and fake `codex` (small test programs or scripts, as the existing CLI tests do) for status signed in / out,
  login success, login that waits for stdin (→ plain error, no hang), logout, cancel, a timeout (injectable), an unknown id, and
  that the account email never reaches the problem log.
- Frontend: tsc and the vitest files you touch (vitest has no DOM; test word and state builders). If an e2e check for the Model
  page exists, extend it with the fake tool; otherwise list it as a follow-up.
- Never run the real `claude auth login` or `logout` in tests or by hand: that would change the user's own Claude Code sign-in.
  Running `claude auth status` by hand to learn the JSON shape is allowed; do not copy its output into files or the report.

## Rules

- Do not edit `docs/tasks/followups.md`; list follow-ups in the report. Keep LF line endings.
- Do not touch `internal/plugin/bookfile*.go`, `internal/assistant/gate.go`, the plugin page or the book-file docs (T95 is changing them).

## Done when

Targeted tests pass (`gofmt`, `go vet`, `go test ./internal/assistant/... ./app/...` and packages you touch, tsc, the vitest files
you touch), the ADR addendum is written, and the work is committed on the task branch.
