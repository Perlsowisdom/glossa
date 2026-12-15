# T99: The library in its own window

Brief, 14 December 2026. Medium; design first. From the user's bug list (14 December): "Library should pop-out into a new window."

Glossa uses Wails v2 (`go.mod`: v2.17.0), which has one window per process. So a second window means a second Glossa process.

## Step 1: check, then decide (write it down before building)

- Can two Glossa processes open the same library safely? Look at how `internal/store` opens SQLite (WAL, busy timeout, locks),
  whether the CLI already works beside the running app on the same library, and what happens to in-memory caches, the local API
  port, MCP, sync, the update check and the plugin host when a second process starts.
- Plan the smallest safe design: for example `Glossa.exe --window library` starts a process that shows only the library view,
  starts none of the background services (sync, local API, MCP, plugins, updates), and opens items in the main window through the
  existing local API or a small pipe, and both windows refresh when the library changes.
- Write the plan as ADR 0026 (Proposed). If it can't be made safe without large changes, stop after the ADR and report; do not
  build a half-safe version.

## Step 2: build (only if step 1 says it is safe)

- A "Open library in its own window" button on the Library page and a command; the window remembers its size and place.
- Opening a book from it opens it in the main window and brings that window forward.
- Closing the main window closes the library window too.

## Tests and rules

- Go tests for the second-process mode (no window: test the start-up choices and the open-in-main message); tsc and touched
  vitest files. Real two-window testing is by hand: list the steps in the report.
- Never touch the user's real library or app folders; tests use temporary libraries. Keep LF line endings. Don't edit
  `docs/tasks/followups.md`.

Done when ADR 0026 is written and either the feature works as above with targeted tests passing, or the report explains why it
should wait. Committed on the branch.
