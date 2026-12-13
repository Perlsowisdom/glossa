# T85b: Using Google Drive, iCloud, OneDrive or Dropbox folders (guide and checks)

Brief, 12 December 2026. This is item 1 of the plan in `docs/sources/online-book-hosting.md`. Read that doc's summary and its Google Drive and iCloud sections first.

The idea: Glossa already syncs through a folder, using the folder-sync plugin with end-to-end encryption. A person who puts that folder inside their Google Drive for desktop, iCloud Drive, OneDrive or Dropbox folder gets cloud sync with no new sign-in code. The same goes for books: a library folder can live in one of those cloud folders.

## What to build

1. **The guide.** In the sync docs (find the existing sync guide under `docs/`) and in the folder-sync card in Settings, say how to use:
   - Google Drive for desktop;
   - iCloud for Windows (pin the folder: "Always keep on this device") and iCloud Drive on a Mac;
   - OneDrive;
   - Dropbox.

   Keep it short and plain, and don't promise anything the research marks unconfirmed.
2. **Recognize a cloud folder.** When the person picks the sync folder, or a library folder for books, tell them when it is inside a known cloud folder, and show the right one-line tip. Detect it from well-known locations and environment variables only. Some examples:
   - `%OneDrive%`;
   - `iCloudDrive` under the user profile;
   - `~/Library/Mobile Documents`;
   - `~/Library/CloudStorage/GoogleDrive-*`;
   - the `My Drive` path that Google Drive for desktop uses;
   - Dropbox's `info.json`.

   Don't read or change any cloud app's settings. Unit-test the detection with made-up paths on each OS.
3. **Online-only placeholder files.** On Windows, find files that the cloud app hasn't downloaded yet: the `FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS`, `RECALL_ON_OPEN` and `OFFLINE` attributes, read through the file's attributes. When sync or a book read meets one, say plainly: "This file is only in the cloud. Choose 'Always keep on this device' for the folder in your cloud app."
   - Don't trigger a download by reading the file in a check.
   - On macOS, the `.icloud` placeholder name pattern is enough. Linux gets nothing.

   Put the platform code next to `internal/plugin/diskfull_windows.go`, which already has the pattern of a `_windows` file and an `_other` file.
4. **Cloud folder as a book library folder.** Make sure a library folder inside a cloud folder works, and gets the same tip. If adding a library folder already works, just show the tip. Tell me which existing code handles library folders.
5. **Follow-ups file.** Add a line to `docs/tasks/followups.md` saying what was done.

## Checks

- Go tests for the touched packages, plus `gofmt -l app internal cmd` and `go vet ./...`, including `GOOS=linux` and `GOOS=darwin` vet for the touched packages.
- `npm run build` and `npx vitest run` in `frontend`. If you change `plugins/foldersync`, rebuild the shipped bundle the way the repo does, so `TestTheShippedBundleIsTheBuildOfItsSource` passes. `npm ci` is already done in `plugins/`.
- **Don't run any e2e check.** Another task (T84b) is using the e2e runner. Take no screenshots that need the app. Unit tests are enough here.

## Rules

- No real network. Never touch the user's real cloud folders, library, `%LOCALAPPDATA%\Programs\Glossa` or `%LOCALAPPDATA%\Temp\glossa-check`. Tests use temporary folders, and set environment variables only inside the test.
- Don't touch `internal/bible/`, `frontend/src/document/interlinear*`, or `internal/bible/repos/`. T84b is changing them.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push, don't commit `frontend/dist`, never stash, don't switch branches, and keep LF line endings.
- Run every command in the foreground, with a timeout on long runs.
