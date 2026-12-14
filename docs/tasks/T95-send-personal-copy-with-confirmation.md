# T95: Send a personal copy of a book, after the person confirms

Brief, 14 December 2026. Medium. Follows T94 (`glossa.books.file`, ADR 0025).

T94 refuses every personal copy, including every book with no stated licence, so a person's own purchased books cannot be sent even to
their own Google Drive. The user decided on 14 December 2026: **"Yes, with confirmation."** A plugin may get the file of a personal
copy only after the person confirms, in a dialog **Glossa draws**, that this book may go to this plugin's service.

Read first: `docs/adr/0025-plugin-book-file.md`, `internal/plugin/bookfile.go` and its tests, `internal/assistant/gate.go`
(`Gate.File`), how `glossa.ui.open` and `glossa.auth.signIn` require the person to be using the plugin, and how the app draws its own
dialogs for plugins (find how install and permission prompts are shown, and the `ui.dialog` path; the confirmation must not be a
dialog the plugin can draw or fake).

## The rule

1. **Shareable licences** (public domain, free to share, own work): unchanged, no confirmation.
2. **Personal copies** (a personal purchase, an unknown licence, open-other with sharing off), but only when the licence **allows
   keeping a copy** (`Store`) and has no rule that forbids the file leaving: Glossa asks the person. Licences that forbid keeping a
   copy, or that limit export, stay refused with no question.
3. **Not books the person imported** (Bible modules, CCEL, STEPBible data, anything that is not an imported book file): still refused.

## The confirmation

- Shown by Glossa (the frontend, through the same path as other host-drawn prompts), never by the plugin. It names the **book title**,
  the **plugin's name**, and the **hosts** the plugin may send to (its declared `net:` hosts), and says plainly: "This is your
  personal copy. Send it only to your own account. Glossa can't check where it ends up."
- Buttons: **Send this time**, **Always for this book with <plugin>**, **Don't send** (the default, and what Escape does).
- "Always" is remembered per book and plugin (store it where plugin data for links or settings is kept; it must not sync to other
  devices unless the existing data for that plugin does; say which you chose). The plugin's settings card gets a way to clear it
  ("Forget books you allowed"), and uninstalling the plugin forgets it.
- Only while the person is using the plugin (a menu entry or button they pressed), as `ui.open` and `auth.signIn` require. A sync
  run at start-up or one without the person gets a plain error code `needs_confirmation` with no dialog, unless "Always" was given.
- The licence is read again after the answer (it may have changed while the dialog was open).
- A plugin cannot tell from the error whether the person said no or was never asked except by the code (`declined` or
  `needs_confirmation`); no title or other detail is added to errors beyond what T94 gives.

## Docs

- ADR 0025: add an addendum "Personal copies with confirmation (T95)", status Proposed, with the rule above.
- `docs/plugins.md` and `docs/glossa.d.ts` (`books.file` notes, error codes).
- The install-screen wording for `books.file` changes to mention that personal copies are sent only after asking.

## Tests (no real network)

- Go: a personal copy with no answer source → `needs_confirmation`; "Send this time" → handle, asked again next call; "Always" →
  no question next time, also from a sync run; "Don't send" → `declined`, no handle; a licence without `Store` → refused with no
  question; a shipped module → refused; the remembered choice is cleared by "Forget" and by uninstall; the licence is re-read after
  the answer. Make the confirmation source injectable for tests.
- Frontend: the dialog's wording and buttons (vitest has no DOM, so test the text builder; add one e2e check in the plugin e2e
  files if there is a fitting fake plugin, otherwise list it as a follow-up).

## Done when

Targeted tests pass (`gofmt`, `go vet`, `go test` for the packages you touch, `./internal/assistant/...`, tsc and the vitest files you
touch, and the one e2e file you change, if any). Committed on the task branch.
