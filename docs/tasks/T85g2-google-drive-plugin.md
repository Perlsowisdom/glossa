# T85g2: A Google Drive plugin (sync transport, `drive.file` only)

Brief, 14 December 2026. Part 2 of the Google Drive work. **Starts only after T85g1 (the sign-in helper) is merged.**

The user chose Google Drive through the API with **only the `drive.file` scope**, and **each person brings their own Google
client**. Read first:
- `docs/sources/online-book-hosting.md`, section 2.
- `docs/tasks/T85g1-oauth-sign-in-helper.md` and ADR 0024 (the sign-in helper), ADR 0023 (uploads), ADR 0013 (folder sync).
- The folder-sync plugin (`internal/plugin/builtin/foldersync/` and `plugins/foldersync/`): a plugin of kind "sync" answers
  `list`, `read`, `create`, `replace`, `remove` and `removeAll` with `SyncBytes` handles.
- How built-in plugins are built and shipped (`plugins/build.mjs`, `internal/plugin/builtin/`).

## What to build

A built-in plugin, `googledrive`, of kind "sync", that keeps Glossa's **encrypted** sync files in a "Glossa Sync" folder it
creates in the person's Drive.

1. **Settings card:** fields for the person's client id and (optional) client secret, a "Sign in to Google" button (the
   T85g1 helper), "Sign out", and status lines (signed in or not; the folder name; the last error in plain words).
2. **The six transport calls**, using the Drive v3 REST API through `net.fetch` with `auth: true`:
   - names map to a folder tree under the Glossa Sync folder (find or create folders by name and parent; cache ids for one
     sync run, not between runs);
   - `read` uses `net.download` (`alt=media`) and returns the handle;
   - `create` uploads with a **multipart/related** body (metadata JSON part plus the handle's bytes), and throws code `exists`
     when the name is already there;
   - `replace` must leave no moment where neither name exists: upload or update the target, then delete the source; describe
     in the README what happens if Glossa stops halfway, and check that the folder-sync code copes with it;
   - `remove` and `removeAll` move to Drive's bin (`trashed: true`), never delete for good;
   - map Drive errors to the codes Glossa expects (`not_exist`, `exists`, `disk_full` for a storage-quota error) and back off on
     403 `rateLimitExceeded` and 429 (use `waitOnLimit`).
3. **Duplicates:** Drive allows two files with the same name in one folder. Decide what the plugin does when it finds two
   (for example: the newest wins, the others are binned), write it down, and test it.
4. **Permissions:** `net:www.googleapis.com` (and `oauth2.googleapis.com`, `accounts.google.com` as the helper needs),
   `auth:oauth` with **only** `https://www.googleapis.com/auth/drive.file`, `secret`, `settings`, and the sync permissions the
   folder-sync plugin uses. No other scope.
5. **Setup guide in the app:** a short guide (in the plugin's README and shown from the settings card) for making your own
   Google Cloud project: enable the Drive API, set the consent screen to **External** and **publish it** (a client left in
   "Testing" loses its refresh token after 7 days), add the `drive.file` scope, make a **Desktop app** OAuth client, and paste the
   id and secret. Say plainly that Google shows an "unverified app" screen for a personal client and why that is expected.
   Check every step against Google's current public pages and record the URLs and date in `docs/sources/` (read-only; make no
   account, sign in to nothing).
6. **Optional, if time allows:** none. "Add a book from Google Drive" (picked files) is a follow-up.

## Tests (no real network, never contact Google)

- A fake Drive API on an `httptest` TLS server, with folders, files, duplicates, the bin and quota errors, plus the fake OAuth
  provider from T85g1.
- Run the shared sync-transport checks the folder-sync plugin passes (find them; reuse, do not copy) against the fake Drive.
- Cover: create then read gives the same bytes; `exists` and `not_exist` codes; replace over an existing file; remove of a
  missing file is not an error; removeAll; duplicates; a 429 then success; a storage-quota error gives `disk_full`; signed out
  gives a plain error.

## Done when

The plugin syncs against the fake Drive, the targeted tests pass (Go tests for the plugin package, the plugin's own build and
type checks), the README and setup guide are written, sources are recorded, follow-ups are listed, and everything is committed
on the task branch.
