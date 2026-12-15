# T102: End-to-end checks for T95 (personal-copy confirmation) and T96 (Your subscriptions)

Brief, 14 December 2026. Small to medium. Follow-ups from T95 and T96 in `docs/tasks/followups.md`.

## What to build

1. **T95**: a fake plugin with the `books.file` permission and a personal-copy book in the e2e fixtures. The check: the plugin asks
   for the file; Glossa's own dialog appears with the book's title, the plugin's name and hosts, and the personal-copy warning;
   Escape means "Don't send" (the plugin gets `declined`); "Send this time" sends; "Always for this book" then sends without asking;
   "Forget books you allowed" on the plugin card asks again next time.
2. **T96**: teach the e2e fake CLI (`frontend/e2e/fake-cli/`) `auth status --json`, `auth login` and `auth logout` without reading
   stdin first (it currently reads stdin before anything, which would block these). The check: the Model page's "Your subscriptions"
   row shows Claude signed out → Sign in → "Signed in as" the fake's account → Sign out; and "isn't installed" with the install link
   when the fake is missing.

## Rules

- Fakes only: never run the real `claude` or `codex`, never contact the network, never touch the user's real library or apps.
- Run only the e2e files you add or change, plus tsc. Keep LF line endings. Don't edit `docs/tasks/followups.md`.
- Don't change app behaviour; if a check finds a bug, fix it only if it is small and say so in the report, otherwise report it.

Done when both checks pass reliably (run each at least 5 times) and the work is committed on the branch.
