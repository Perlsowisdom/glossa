# Google Drive sync

A sync plugin that keeps Glossa's **encrypted** sync files in a `Glossa Sync` folder in your own Google Drive, through the Drive web
API. It is built from the TypeScript in `src/`: edit the source, run `npm run build` in `plugins/`, and commit the result in
`internal/plugin/builtin/googledrive/`; a test fails when the two differ.

You do not need this to sync through Google Drive: the Google Drive desktop app (or any cloud folder) works with the Folder sync
plugin and no sign-in (see `docs/sync.md`). Use this one where there is no desktop app (Linux, later a phone) or you would rather not install it.

## What Google can and cannot see

Glossa asks for one permission only, `drive.file`: it lets Glossa see **only the files and folders it made itself**. It cannot read,
list or change anything else in your Drive. The files are encrypted by Glossa with your sync password before they leave this computer;
Google holds scrambled files. Glossa never sees your Google password and the plugin never sees a sign-in token: Glossa runs the
sign-in in your web browser and signs each request itself.

Because of `drive.file`, a file you put in the folder yourself, or one made by a different Google client, is invisible to Glossa. **Use the
same client ID on every device.**

## Setting up your own Google client

Each person makes their own client (Glossa has no shared one). Press "Setup guide" on the plugin's card for the same steps, one at a time:

1. Open console.cloud.google.com, sign in, and make a new project (any name).
2. Menu, APIs & Services, Library, Google Workspace, **Google Drive API**, **Enable**.
3. Menu, **Google Auth platform**, Get started: an app name, your email, audience **External**, a contact email, agree, Create.
4. **Data Access**, Add or Remove Scopes: tick only `.../auth/drive.file`. Save.
5. **Audience**, **Publish app**, so it is "In production". A client left in "Testing" loses its sign-in after 7 days.
6. **Clients**, Create client, application type **Desktop app**, Create. Copy the client ID and the client secret into the plugin's card.
7. Press "Sign in to Google" and allow.

**The "unverified app" page.** Google may show "Google hasn't verified this app". That is expected for a personal client: the app is yours,
you made it and trust it, and it was never submitted to Google's review (which needs a website and a privacy page that a personal client
does not have). Choose Advanced, then continue. Glossa only ever asks for `drive.file`.

The steps were checked against Google's public pages on 14 December 2026; see `docs/sources/google-drive-setup.md`.

## How names map to Drive

Glossa's names are paths below the sync root, such as `ab12/0001.chg`. In Drive the root is a folder named `Glossa Sync` in My Drive, each
part of a path but the last is a folder (found by name and parent, made when a file is created below it), and the last part is the file's
name. Folder ids are remembered for one sync run (dropped after two quiet minutes, and when Drive says one is gone), never between runs.

* `list` lists the children of a folder (a folder that is not there is empty).
* `read` finds the file and downloads it (`alt=media`).
* `create` uploads with a `multipart/related` request (a JSON part, then the bytes); a file over about 5 MB (Drive's limit for multipart)
  goes through a resumable upload sent in one request. Throws `exists` when the name is there.
* `remove` and `removeAll` move to the **Drive bin** (`trashed: true`). Nothing is ever deleted for good; Drive empties its bin after 30 days.
* Drive errors become the codes Glossa expects: `not_exist`, `exists`, `disk_full` (storage quota). On 429 and 5xx Glossa waits and asks
  again (`waitOnLimit`); a 403 `rateLimitExceeded` is asked again three times at once, because a plugin has no timers, and then said
  plainly ("Google asked Glossa to slow down").

## Two files with one name

Drive allows them. The rule:

* **Files: the newest wins** (latest modified time, then created time, then id). Listings show one entry per name, and `read` reads the
  newest. A write to the name (`replace`, `remove`) moves the other copies to the bin.
* **`create` never makes a duplicate.** If, after uploading, it finds another file with that name that was made earlier, it moves its own
  file to the bin and says `exists`, as if it had lost the race before starting.
* **Folders: the oldest wins**, so every device settles on the same one. A folder made at the same moment as another is binned straight away.

## Replacing without a gap

`replace(from, to)` does not copy bytes. It gives the **new name to the file that holds the new bytes** (a rename, plus a move if the folder
differs) and only then moves the old file at that name to the bin. So at every moment at least one file has the name: first two (the renamed
one is the newest, so it wins), then one.

If Glossa stops halfway: before the rename, nothing has changed and the source file is left under its temporary name (the sync engine removes
stray temporary files the next time it runs); after the rename and before the bin, two files share the name, the new one wins, and the old
one is moved to the bin the next time that name is written, or by hand. The only caller today is the sync engine's replacement of a device's
"joined" marker, and it copes with both.

## What it asks for

`auth:oauth` with the single scope `https://www.googleapis.com/auth/drive.file`, `net:www.googleapis.com` and `net:oauth2.googleapis.com`,
`settings` and `secret` (for your client ID and secret). It does not need `net:accounts.google.com`: your browser goes there, not Glossa. It
does not ask for `folder:sync`, which is for a folder on this computer.

## Limits

One request may take 30 seconds, so a very large file over a slow connection can fail; Glossa's usual sync pieces (4 MB) are well inside that.
"Add a book from Google Drive" (picked files) is not part of this plugin.
