# Writing a Glossa plugin

This is the guide for people who write plugins (ADR 0017). A plugin adds a connection to another program or
service, or a small tool, to Glossa. A plugin that only restyles Glossa is a theme: see `themes.md`.

The types of everything a plugin can call are in `glossa.d.ts`, next to this file. Plugin API version: **1**.

## Where to start

New to plugins? Follow [the tutorial](plugin-tutorial.md). [The handbook](plugin-handbook.md) covers handlers, errors
and troubleshooting, and [`examples/plugins`](examples/plugins) holds complete plugins that Glossa's tests run. This
page is the reference for `plugin.json`, permissions and limits.

## What a plugin is

A folder, or a `.zip` of it:

```
my-plugin/
  plugin.json     what the plugin is and what it asks for
  main.js         the code (any .js file name; "main" in plugin.json says which)
  icon.png        optional
  README.md       optional
```

Install it from Settings → Plugins → "Install from file". Glossa shows what it asks for in plain words and marks
it **Not reviewed**, because only the store lists reviewed plugins. It starts turned off. Nothing in a plugin
runs until you turn it on.

## Managing plugins and themes

Settings → Plugins is where you manage them. From top to bottom:

- **Use plugins and themes.** One switch that turns every plugin and theme off at once, for example when one
  misbehaves. While it is off, no plugin code runs: no plugin menus, buttons or status lines, no themes, and no sync
  through a sync plugin, so Folder sync stops too. Each plugin keeps its own switch, so turning this back on puts
  everything as it was. It stays off after a restart. (The command is `plugin.all_off`, with `off` set to `true` or
  `false`.)
- **Installed.** One row per plugin and theme on this device: its name, kind, version, a short description and a
  switch. A search box filters the list as you type. Badges: **Not reviewed**, **Included** (it came with Glossa) and
  **Update available** (see Find new plugins). The plugins that came with Glossa are under **Included with Glossa**. One you
  removed is listed there with **Add back**, which puts it back without a download.
- **Each plugin's own page.** A plugin with settings has its own page in the Settings list, under a **Plugins**
  heading below Glossa's own pages. It holds the plugin's fields, key, buttons and status lines, what it can do in
  plain words, **Update** when a newer version is known, its switch and **Remove**. A plugin that is off still has its
  page, with a line saying so. A plugin with no settings has no page; its row in Installed has **Remove**.
- **Install from file**, as described above.

**Find new plugins** (a button on the Plugins page) is its own page. It shows the store's list of reviewed plugins and themes.

- Opening Find new plugins is the only time Glossa fetches the store's list. One line on the page says so. Nothing about you is
  sent.
- Search the list, filter it by kind (Connections, Tools, Sync or Themes), and press **Details** on a row to see its
  version, author, licence, what it asks for and the Glossa version it needs.
- **Install** puts the plugin in your list after the same permission screen as any install. It starts turned off. A
  theme is switched on, as every theme is.
- **Update** appears, on a row or on a plugin's own page, only when Find new plugins has shown a newer version in this session.
  Glossa does not check in the background. An update keeps the plugin's settings, key and links, and keeps it on or off
  as it was. If the new version asks for more permissions, the screen asks again and shows only the new ones.
- A plugin that needs a newer Glossa shows "It needs Glossa X or newer" in place of Install.

**Not reviewed** means that nobody at Glossa has checked this copy. Files, folders and the assistant's drafts carry it.
A plugin installed from the store does not: a person reviewed its listing before it was listed, and Glossa checks that
the file you install is the file that was reviewed. The badge describes this install, not the plugin. A plugin installed
from the store and later updated from a file is not reviewed; one installed from a file and later updated from the store
is.

**Submitting a plugin or theme to the store.** Submit it by pull request to the store repository,
<https://github.com/Perlsowisdom/glossa-plugins>. Its README says how: a release `.zip`, an entry in the index file with
the file's SHA-256, and the pull request. A check runs on every pull request, and a maintainer reviews every submission.
Nothing is listed without that review. The store accepts the licences in its `allowed-licences.json`.

## Plugins that ship with Glossa

Some plugins come inside Glossa: Any, Readwise, Obsidian, Zotero, Calibre, BookFusion and Folder sync. Each is installed, turned off, the first
time a library is used on a device, with no download. The person turns it on in Settings → Plugins. Remove deletes its
code, settings and key and, if the person agrees, keeps its links; a removed one stays removed and is offered under
"Included with Glossa", where Add back puts it back. Their source is TypeScript in `plugins/<id>/src` in the repository,
bundled to the one file Glossa embeds by `npm run build` in `plugins/` (esbuild); a test fails when the two differ.

**BookFusion** (T68b, `plugins/bookfusion/`) adds books from the person's BookFusion library, links books by title (the person always picks), and keeps highlights,
the reading position and, only if switched on, reading time in step. It declares `net:www.bookfusion.com`, `secret`, `settings`, `links`, `items.write`, `highlights.edit`, `books.add`,
`reading` and `sync`. It signs in with BookFusion's device code (the password never reaches Glossa), uses the client id `glossa` (BookFusion must issue it), and syncs on Sync now, when
Glossa opens and when a book's position or reading time changes, at most once a minute per book. A highlight deleted in BookFusion goes to Glossa's bin. See its README.

## plugin.json

```json
{
  "id": "readwise-lite",
  "name": "Readwise Lite",
  "version": "1.0.0",
  "author": "Your name",
  "licence": "MIT",
  "minGlossa": "0.7.0",
  "apiVersion": 1,
  "kind": "connection",
  "main": "main.js",
  "description": "Bring your Readwise highlights in as notes.",
  "permissions": ["items.write", "links", "settings", "secret", "net:readwise.io"],
  "links": "library",
  "menus": [{ "id": "import", "label": "Import from Readwise…", "where": ["work"], "when": "ready" }],
  "settings": {
    "fields": [{ "id": "token", "type": "secret", "label": "Readwise token" }],
    "buttons": [{ "id": "test", "label": "Check the token" }]
  }
}
```

| Field | Rule |
| --- | --- |
| `id` | Lowercase letters, digits and single dashes, up to 40 characters. Not the id of a plugin that comes with Glossa (`any`, `readwise`, `obsidian`, `zotero`, `calibre`, `bookfusion`, `sync`, `foldersync`). |
| `name`, `author`, `description` | Plain words. No code or markup. |
| `version` | A version number such as `1.2.0`. |
| `licence` | An SPDX name such as `MIT` or `Apache-2.0`. The plugins that come with Glossa are Apache-2.0, and a plugin that uses only the plugin interface may use any licence (see `LICENSE-EXCEPTION.md`). |
| `minGlossa` | The oldest Glossa it works with. A newer requirement than the running Glossa is refused. |
| `apiVersion` | `1`. |
| `kind` | `connection` (links to something outside Glossa), `tool` (anything else), `sync` (a place to keep Glossa's encrypted sync files: see "A sync plugin" below), or `theme`. |
| `main` / `theme` | The `.js` file of code, or for a theme the `.css` file. |
| `permissions` | What the plugin asks for (below). Anything not listed is refused. |
| `links` | `"device"` or `"library"`, when the plugin asks for `links`. Device links stay on this computer; library links travel with the library. |
| `menus`, `settings` | The declared interface (below). |
| `commands` | Commands other apps can run (see "Commands other apps can run"). |
| `oauth` | The provider a plugin with `auth:oauth` signs in to: `authUrl`, `tokenUrl`, `revokeUrl` (optional), `scopes`, `apiHosts`, and the client (`clientIdField` and `clientSecretField` name settings fields; `clientId` ships one). See "Signing in to an online account". |
| `sync` | Optional words and a default for a plugin that joins Sync now: `{ "button": "Import from Readwise now", "openLabel": "Import from Readwise when Glossa opens", "onOpen": false }`. A connection that only brings things in says so here; `onOpen: false` starts the sync when Glossa opens turned off (the person can turn it on). |

## Permissions

Each is enforced inside Glossa. A call the plugin did not declare throws an error starting "This plugin didn't ask for".

| Permission | What it allows |
| --- | --- |
| `items.read` | Read notes, sermons (every kind of document) and highlights with the notes in the same place, and the titles and authors of the library's books (`items.books`; never a book's contents). |
| `items.write` | Everything in `items.read`, and create and change notes and sermons. **Never delete.** An item in the bin is neither read nor changed. |
| `highlights.edit` | Change a highlight's colour and note, and move one to the bin. Never erase one for good. |
| `links` | Remember which Glossa item matches which outside item. Removing a link never removes an item. |
| `net:<host>` | HTTPS to that exact host: no scheme, port or wildcard in the permission. |
| `net:loopback:<port>` | Plain HTTP to `127.0.0.1` or `localhost` on that port, for programs on this computer. |
| `net:loopback:ask` | The person types the address of one program on this computer in the plugin's card (a `loopback` field). After that, and only for that one port, the plugin may talk to it. Never another port, never another computer. |
| `folder` | Read and write text files in one folder the person picks in the plugin's settings card. No delete, no rename, no links, no `..`. |
| `folder:read` | Like `folder`, for reading only, and files of any kind. |
| `books.add` | `glossa.books.add`: add a book; never change or remove one. |
| `books.file` | `glossa.books.file`: get a handle to a book's original file, to send it with `net.fetch`. Only a book the library holds as a file, and only if its licence lets a copy leave the computer (see the notes under the API list). |
| `text.read` | `glossa.text.passage` and `glossa.text.book`: read a Bible passage or part of a book, only what the book's licence lets other programs read. |
| `folder:sync` | **Only a `sync` plugin.** Make, replace and delete Glossa's encrypted sync files in one folder the person picks: `glossa.syncFolder`. No `..`, no links followed, never outside that folder. A sync plugin may not ask for `folder`. |
| `reading` | `glossa.reading`: where the person is in a book, moving it, and reading sessions; the `readingChanged` handler. Kept on this device. See "Reading position and time". |
| `auth:oauth` | `glossa.auth` (sign in, sign out, status) to the one provider `oauth` declares, with only the scopes it lists, and `auth: true` on `net.fetch` and `net.download`. Glossa keeps the tokens; the plugin never sees them. See "Signing in to an online account". |
| `secret` | One slot in the computer's password store. |
| `settings` | The plugin's own settings, as declared. |
| `sync` | Join "Sync now" and the sync when Glossa opens. |
| `cite` | Offer sources to the citation engine: the plugin answers a `cite` handler (a page of sources or a search, collections, one source as CSL-JSON, "did it change"). Glossa keeps the copies, draws the citations and checks every item; the plugin cannot write anything. Its id starts its sources' keys (`zotero:ABCD2345`), so Glossa's own ids (`lib`, `bible`, `manual`) are refused; for now only `zotero` can offer sources. |

Updating a plugin to a version that asks for more asks the person again.


## What the install screen says for each permission

The words the install screen shows for each permission above, and the same words in the update check that says an update asks for more.

- `items.read`: Read your notes, sermons, documents and book highlights, and the titles and authors of your books.
- `items.write`: Read and change your notes and sermons. It can't delete anything.
- `links`: Remember which of your items match which items outside Glossa.
- `net:<host>`: Talk to `<host>`.
- `net:loopback:<port>`: Talk to a program on this computer (port N).
- `net:loopback:ask`: Talk to one program on this computer, at an address you type in its settings.
- `folder`: Read and write files in one folder you choose.
- `folder:read`: Read the files in one folder you choose. It can't change, delete or rename them.
- `books.add`: Add books to your library from files it gets for you, the same way you add one yourself. It can't change or remove a book.
- `books.file`: Read your books' files, to send them somewhere. A book whose licence lets it be shared goes as it is. A personal copy goes only after Glossa asks you, each time or once for good, and never if its licence forbids keeping a copy.
- `text.read`: Read Bible and book text in your library, within each book's licence.
- `folder:sync`: Keep Glossa's encrypted sync files in one folder you choose: make, replace and delete them there. It sees only their names and scrambled contents, and nothing outside that folder.
- `highlights.edit`: Change the colour and the note of your highlights, and move a highlight to the bin, where you can bring it back. It can't erase one for good.
- `auth:oauth`: Sign you in to one online account, in your web browser, and act there only as the permissions below allow. It never sees your password or the sign-in keys, which stay in your computer's password store. Each scope it asks for follows as a line of its own (for Google Drive's `drive.file`: "Once you sign in to Google: see and change only the files in your Google Drive that it creates or that you pick for it."); a scope Glossa has no words for is shown as it is.
- `secret`: Keep one key or password in your computer's password store.
- `settings`: Keep its own settings.
- `sync`: Join "Sync now" and the sync when Glossa opens.
- `cite`: Offer sources for you to cite in your writing. It tells Glossa about them and can't change anything else.
- `reading`: See and set where you are in your books, and how long you read.

## The JavaScript level

The code runs in [goja](https://github.com/dop251/goja), a JavaScript engine written in Go, inside Glossa, the same on every system.

- **Language: ES2020 and most of ES2022**, including `async`/`await`, classes with private fields, optional
  chaining, spread, `Promise.all`/`allSettled`, `String.prototype.replaceAll` and `Array.prototype.at`. Write
  TypeScript if you like and bundle it to **ES2020** (for example `esbuild --target=es2020 --format=iife`).
- **Not there:** `require`, `import` and modules (bundle everything into one file), timers (`setTimeout`),
  `fetch`, `URL`, `TextEncoder`, `structuredClone`, `Intl`, any DOM or window, files, processes. Use `glossa` for
  everything that reaches outside.
- **Output:** `console.log` and `glossa.log` write to Glossa's problem log on this computer. A key the plugin holds
  is blanked out of what is logged.
- The whole `glossa` object is frozen.

Every call that waits (items, links, net, folder, secret, settings) returns a promise that settles on the plugin's
own thread, so `await` works as you expect.

### Limits

A plugin that goes over a limit is stopped and shown as **Stopped: took too long** (or "used too many waiting
calls"), and stays stopped until the person turns it off and on. It never crashes Glossa.

| Limit | Value |
| --- | --- |
| One stretch of JavaScript without waiting | 5 seconds |
| A call with no result, notice or question | 2 minutes |
| A question waiting for the person | 10 minutes |
| Calls waiting at once | 16 |
| Code size | 1 MB |
| A reply from `net.fetch` | 8 MB, and 30 seconds |
| `net.fetch` rate | 5 requests a second, in bursts of 5 |
| Files in the plugin folder | 200 files, 20 MB; one file up to 5 MB |

An error thrown in the plugin becomes a plain notice that names the plugin ("Readwise Lite ran into a problem: …").
The stack goes to the log, never to the window. An error with `plain = true` is shown as its message alone, for the
failures the plugin has worded for the person ("Glossa couldn’t find the Any app on this computer…").

## The glossa object

See `glossa.d.ts` for the exact types. In short:

```js
glossa.register({ ready, menu, button, status, sync, resolve, command }); // once, while loading
glossa.items.list("note", { limit: 50 });   glossa.items.get("note", id);   glossa.items.books({ limit, offset, query });
glossa.items.create("note", { title, body, tags, passage });   glossa.items.update("note", id, { body });   glossa.items.passages(["Jn 3:16"]);
glossa.items.annotations({ bookId });   glossa.items.placeAnnotations(set, { bookId });
glossa.links.get(kind, id);  glossa.links.set(kind, id, { outsideId, fingerprint, extra });  glossa.links.list(kind, { prefix });  glossa.links.batch({ set: [...], remove: [...] });  glossa.links.remove(kind, id);
glossa.net.fetch(url, { method, headers, body, bodyBytes, multipart, waitOnLimit })   // resolves to { status, ok, headers, body }; body, bodyBytes (a handle) and multipart are exclusive
glossa.folder.info();  glossa.folder.list(path);  glossa.folder.read(path);  glossa.folder.readBytes(path);  glossa.folder.write(path, text);
glossa.net.download(url);  glossa.books.add({ file, name: "Title.epub", title, authors });   // file is a handle from download or readBytes
glossa.books.file(bookId);   // books.file: { file, name, size, format }; file is a handle for net.fetch bodyBytes or multipart
glossa.syncFolder.list(dir);  glossa.syncFolder.read(name);  glossa.syncFolder.create(name, bytes);  glossa.syncFolder.replace(from, to);  glossa.syncFolder.remove(name);  glossa.syncFolder.removeAll(dir);   // a sync plugin only
glossa.secret.get();  glossa.secret.set(value);  glossa.secret.clear();
glossa.settings.get(key);  glossa.settings.set(key, value);  glossa.settings.all();
glossa.sync.hash(...parts);  glossa.sync.decide(glossaNow, glossaThen, theirsNow, theirsThen, same);  glossa.sync.excerpt(a, b);
glossa.text.passage("John 3:16", { bible });  glossa.text.book(bookId, { section });  glossa.text.book(bookId, { query });   // text.read
glossa.ui.notice(text);  glossa.ui.dialog(form);  glossa.ui.stateChanged();
glossa.ui.open({ kind: "passage", ref });  // or book (bookId, place), note and sermon (id), search (query): only while the person is using the plugin
```

- `sync.decide` is the one rule every connection uses to decide which side wins: compare each side with its
  fingerprint from the last sync. `"ask"` means both changed, and the item goes to the conflict list.
- `items.books` lists the library's books (`id`, `title`, `subtitle`, `authors`) so a plugin can match an outside item to one, and `items.create("note", { bookId })`
  makes a note on a book as a whole. `links.batch` writes up to 2000 link changes in one step (all or none); `links.list(kind, { prefix })` reads links by item id prefix.
- `items.list(kind, { limit, offset })` reads past one page (newest first). `items.update` with a note's `passage` moves the note to that passage (`""` frees it), and a
  sermon takes `passages`. `items.passages(texts)` says how Glossa writes each passage a text names (`"Jn 3:16"` is `"John 3:16"`, `""` if unreadable). None of this can delete.
- `net.download` and `folder.readBytes` give a handle to a file Glossa holds (up to 96 MB, until the call ends); `books.add` takes it. A book the library already had is left as it is.
- `books.file` (ADR 0025) gives `glossa.books.file(bookId)`: `{ file, name, size, format }`, where `file` is a handle like `net.download` gives (up to 96 MB, 8 handles at once,
  gone when the call ends) that `net.fetch` takes as `bodyBytes` or a multipart part; the plugin never reads the bytes. **Which books.** Only a book the person's library holds as a file
  (added or scanned in). It goes without a question only if its licence is not a personal copy (its kind is Free to use, Open, with credit or Free to read, ADR 0028), allows keeping a copy and giving copies to others, and has no export limit. A **personal
  copy** (the default for a book with no licence, and "unknown") whose licence allows keeping a copy and sets no export limit goes only after the person confirms (T95, below); a licence that forbids keeping a copy or limits export is refused with no question. A Bible or reference module, a note, a sermon, a book whose file is not on this computer, and a book over 96 MB are refused
  with a plain error and no handle. Licences are read fresh on each call. The check is `assistant.BookFileGate` (`Gate.File`), a stricter form of the one `text.read` uses. A sync plugin may not ask for it.
- **Personal copies with confirmation (T95, ADR 0025 addendum).** For a personal copy, Glossa asks the person in a dialog it draws itself, never one the plugin can make or word. It names
  the book, the plugin and the hosts the plugin declared with `net:`, and says: "This is your personal copy. Send it only to your own account. Glossa can't check where it ends up."
  The buttons are **Send this time**, **Always for this book with <plugin>** and **Don't send** (the default, and what Escape does). The question is asked only while the person is using the
  plugin (a menu entry or button they pressed). Otherwise, such as in a sync run or a command, `books.file` throws with `e.code === "needs_confirmation"` and nothing is shown, unless the
  person has already said Always for that book. If the person says no, it throws with `e.code === "declined"`. Neither error names the book. "Always" is kept per book and plugin on this
  computer only (it does not sync) and the licence is read again after each answer. Settings → Plugins → the plugin's card has "Forget books you allowed", and removing the plugin forgets them.
- `text.read` text has passed Glossa's licence check, the one MCP and the local API use: a book whose licence refuses text throws a plain error, and a limited one
  comes back shortened with a `notice`. `text.book` reads a `section` (from 1) or the best matches for a `query`; up to 60,000 characters a call.
- `ui.open(target)` is checked as the local API's open is, and works only while the person is using the plugin (as `ui.dialog` does); otherwise it throws. Never inside a command.

## A sync plugin

A plugin of kind `sync` is where Glossa keeps the encrypted files of device sync (ADR 0005, ADR 0017), so a plugin can sync through
something other than a folder. Glossa does everything that protects the library: the encryption and the password, the change records,
the merge rules and the bin rules. The plugin sees **names below the sync root and encrypted bytes**, nothing else: it cannot ask for
`items.read`, `items.write`, `links`, `sync`, `cite` or `folder` (the check says so), and it is given no items. One sync plugin is in
use on a device at a time. Settings → Sync shows which one keeps the files and lets the person choose another when more than
one is installed (`sync.use_plugin`). Switching keeps the sync password and history. If the plugin in use is removed, the
next sync says so, and Settings → Sync offers to add it back and choose its folder again.

It registers six handlers, with the meanings and errors of `Transport` in `internal/sync/transport`. A name is a slash-separated
path below the sync root; the plugin chooses where the root is (the built-in Folder sync puts it in a `Glossa Sync` folder inside the
folder the person picked).

| Handler | Does | Throws |
| --- | --- | --- |
| `list({ dir })` | The entries `{ name, dir, size }` directly in a folder. A folder that is not there is empty. | `folder_missing` when the whole location is gone |
| `read({ name })` | The file, as the `SyncBytes` that `glossa.syncFolder.read` returns. | `not_exist` |
| `create({ name, data })` | Make a new file all at once, so nobody sees half of it. | `exists` when one is there |
| `replace({ from, to })` | Rename a file over the one at the new name in one step. | `not_exist` when `from` is missing |
| `remove({ name })` | Delete a file. A file that is not there is not an error. | |
| `removeAll({ dir })` | Delete a folder and everything in it. | |

An error carries its meaning in a `code` property: `not_exist`, `exists`, `folder_missing` (a USB drive unplugged, a cloud folder not
synced yet, nothing chosen) or `disk_full`. `glossa.syncFolder` throws errors that already have them, so a folder plugin can let them
through; Glossa shows any other failure as a problem in the plugin.

**Large files.** Sync carries books and modules in pieces of 4 MB (at most 64 MB), too much to push through a JavaScript string. The
contents of a file are therefore held by Glossa and the plugin gets a **handle** (`{ handle, size }`): `read` returns the one
`glossa.syncFolder.read` gave, and `create` receives one to hand to `glossa.syncFolder.create`. A handle cannot be opened by the
plugin, lasts for one call, and Glossa holds at most 8 of them and 256 MB for a plugin. A plugin sends a handle's bytes over the network with
`glossa.net.fetch(url, { method: "PUT", headers, bodyBytes: handle })`, or inside a multipart body Glossa writes
(`multipart: { parts: [{ headers, text }, { headers, bytes: handle }] }`; it sets the boundary and `Content-Type`). Same hosts as any fetch, up to 96 MB
in one request, and `body`, `bodyBytes` and `multipart` cannot be mixed. See ADR 0023.

`plugins/foldersync/src/main.ts` is the whole of the built-in one and the smallest example.

## Signing in to an online account

A plugin that keeps things in an online account (Google Drive, say) asks for `auth:oauth`, declares the provider in plugin.json (`oauth`, see ADR 0024), and
never holds a token. Every URL is https; the token and revoke hosts and the `apiHosts` must also be declared `net:<host>`; `scopes` are the only scopes it may
ask for, and the install screen lists them. The client id comes from a `text` settings field the person fills in (`clientIdField`; the plugin cannot change it) or
from a `clientId` in plugin.json, and the client secret, if the provider issued one, from a `secret` field (`clientSecretField`).

```js
// from a button or menu entry (it only works while the person is using the plugin)
const s = await glossa.auth.signIn({ offline: true });      // { signedIn: true, scopes: [...], expiresAt }
const f = await glossa.net.fetch("https://www.googleapis.com/drive/v3/files", { auth: true });
await glossa.auth.status();                                  // { signedIn, scopes, expiresAt }, no network
await glossa.auth.signOut();                                 // revokes at the provider when revokeUrl is declared, and clears it
```

What Glossa does: it opens a listener on 127.0.0.1 on a random port (only for this sign-in; closed after success, failure, cancel or 5 minutes), makes a PKCE
(S256) challenge and a state, opens the browser at the provider's page, accepts one request with the right state, shows a plain "You can close this tab" page, exchanges the
code, and keeps the tokens in the password store. `auth: true` adds the bearer header (only to `apiHosts`, over https), refreshes an expired token first, and refreshes
once more after a 401. If the provider refuses the refresh (`invalid_grant`) the sign-in is cleared and the call throws a plain error with `code` `auth_expired`
("Sign in to Google again."); other codes are `auth_needed`, `auth_cancelled`, `auth_timeout` and `auth_failed`. Tokens and the client secret are blanked out of the
problem log. One sign-in per plugin; limits (one request at a time per call, the rate limit, 30 seconds a request) are those of `net.fetch`. While the browser is open the call
shows a notice every 45 seconds so the plugin is not stopped for being quiet.

## The declared interface

A plugin declares its interface; Glossa draws it with its own controls. A plugin never supplies HTML or scripts for
the window, so it follows the theme and works with touch.

- **Menu entries** (`menus`): `where` is any of `note`, `sermon`, `highlight`, `book`, `work` (the New menu in My
  work). `when: "ready"` shows the entry only while the plugin's `ready()` answers `true`; Glossa remembers the
  answer until the plugin calls `glossa.ui.stateChanged()` or something it depends on changes. The entry runs your
  `menu({ id, where, itemId })` handler. `"linkedLabel"` is the label for a note or sermon the plugin already has a
  link to: `"Send to Any"` with `"linkedLabel": "Update in Any"` shows "Update in Any" once the item is linked.
  Glossa asks `plugin.menu` for the item's labels when its menu opens. `"action": "sync"` (for `work` only, and the plugin needs `sync`) makes
  the entry run the plugin's sync, the same as "Sync now", and show its summary, so Documents can offer "Sync with Any now".
- **Settings card** (`settings`): fields of type `text`, `secret`, `select`, `checkbox`, `folder` or `loopback` (with a `scope`
  of `device` or `library`; add `"hidden": true` for a value kept for the plugin and not drawn), buttons, and the
  status lines your `status()` returns (`[{ text, tone }]`). A button can say `"when": "ready"` or
  `"when": "notReady"` to show only while `ready()` answers yes, or no. A `secret` field goes straight to the password store
  and is never shown back. A `folder` field is what the `folder` permission opens. A `loopback` field (needs `net:loopback:ask`, always
  per device) takes the address of a program on this computer, such as `127.0.0.1:31310` or `localhost:31310`; Glossa
  refuses anything not on this computer, saves `host:port` as a setting the plugin can read (only the person can
  change it), and allows that one port. Clearing it closes the port again. A plugin that finds a program at a few
  usual addresses declares each as `net:loopback:<port>` and offers the field for any other.
- **Dialogs**: `glossa.ui.dialog({ title, intro, fields, ok, cancel })` with fields `select`, `text`, `checkbox`,
  `date` and `mapping` (rows of "outside field → Glossa field"). A row can carry its own `options`, so each outside
  field is offered only the Glossa fields that fit it, and the field's `emptyLabel` words "match it to nothing". It resolves to the answers by field id, or `null`
  if the person closed it. Only while the person is using the plugin.
- **Notices**: `glossa.ui.notice(text)`. Short, shown one at a time, never blocking.

All words go through the same checks as Glossa's own: not empty, not too long, in plain words (no markup, no code
names such as `snake_case` or `thing.call()`).

### Syncing

With the `sync` permission, register a `sync({ reason })` handler (`"now"` or `"start"`). It returns
`{ checked, updatedThere, updatedHere, conflicts }`. Glossa adds "Sync now", runs the handler once when Glossa opens
(unless the person turned off "Sync with <name> when Glossa opens"), never blocks start, never shows a dialog, and
runs one sync per plugin at a time. It shows one summary such as "Synced 12 with Readwise Lite: 3 updated there, 2
updated here, 1 needs you". Conflicts go to one list where the person keeps Glossa's, keeps theirs, or keeps both;
your `resolve({ kind, itemId, choice })` handler carries that out. A `disabled()` handler, if you register one, runs
when the person turns the plugin off (the switch is never held up by it). The card also shows "Last synced: …" (kept on this
device) and the switch for the sync when Glossa opens.

A button in the card can say `"action": "syncAll"` (needs `sync`): it runs the same sync with the reason `"all"` (look at everything
again, not only what changed) and shows the same summary. A conflict can carry `choices`, the words of its three choices, when
"Keep Glossa's / Keep <name>'s / Keep both" does not fit.

A few more things a sync result can say:
- `changed`: the Glossa items the sync changed. A note that is open reloads, or, when the person has unsaved edits in
  it, is not overwritten and counts as changed in Glossa.
- `skipped`: a sentence, when nothing could be synced and that is not a failure (the other program is not open when
  Glossa starts). No summary is shown; the card keeps the sentence. For `"now"`, throw an error instead.
- A conflict with `removed: true` is an item whose outside side is gone. The list offers "Send again" (your
  `resolve` gets `"glossa"`) and "Unlink" (`"theirs"`). Never delete the Glossa item.

A manifest can also carry `"sends"`, one plain sentence saying exactly what the plugin sends and where. Settings →
Privacy shows it.

## Reference notes

Detail on single calls that `glossa.d.ts` also says in its comments, and how the install check works.

- `net.fetch` sets `User-Agent: Glossa/<version>`. With `waitOnLimit: true`, a 429, a 503 with a `Retry-After`, or a 403 whose JSON error reason is `rateLimitExceeded` or `userRateLimitExceeded` (Google's way; any other 403 is returned at once), with a wait of up to 90 seconds (60 if none is named), makes Glossa wait and ask again
  (3 times, 100 seconds at most) before handing over the last reply, because a plugin has no timers. HTTPS goes only to the declared hosts, a redirect may not
  leave them, and a host name that points at this computer or a private network is refused.
- `items.annotations({ bookId })` (or `{ bible }`) gives a book's or a Bible's highlights as a Readium Annotations set (`items.read`); `items.placeAnnotations(set, { bookId })`
  (`items.write`) hands Glossa a set, one annotation or a list to place by the rules of "Import highlights". The plugin never writes highlight rows
  and cannot delete: what cannot be placed goes to the book's Couldn't place list, a file imported twice adds nothing, and highlights already there are
  never changed. `apiVersion` stays 1: these are additions.
- `folder.info()` says whether the person has picked a folder, its path and name, whether it can be used (`problem` is a sentence when it is gone or cannot be written
  to), and an `id` that stays the same for the same folder: keep it to notice when the person picks another one. The plugin still cannot delete or rename anything.
- Highlights are handed over in a plain shape (`text`, `passage`, `style`, `bookId`, `notes`). That shape is made
  in one place so it can follow ADR 0018 later.

`Check` (the same code the install screen runs, and the one the in-app assistant's draft check uses) reads the folder,
says in plain words what is wrong, and does a trial load of the code in a runtime that has no permissions at all.

## Reading position and time

A plugin with the `reading` permission ("See and set where you are in your books, and how long you read.") can use `glossa.reading`, and may register
`readingChanged(bookId)`. Reading time is kept on this device and leaves it only through a plugin the person approved with this permission; Glossa itself sends none of it
anywhere. Chapters and pages count from 0, as other reading apps count them; times are milliseconds since 1970.

```js
glossa.reading.position(bookId);                  // { bookId, format: "epub" | "pdf" | "other", spine?, cfi?, page?, updatedAt } or null if never opened
glossa.reading.setPosition(bookId, { spine, cfi }); // EPUB; or { page } for a PDF. Resolves to the new position
glossa.reading.sessions({ since, limit });        // [{ id, bookId, start, end, seconds }], oldest first, those that ended at or after `since`
glossa.register({ readingChanged(bookId) { /* a position or a session changed: sync it */ } });
```

- **Position.** For an EPUB it is the chapter's `spine` and a `cfi`, the top of the view as an EPUB CFI (`epubcfi(/6/4[ch2]!/4/10/1:0)`); for a PDF, the `page`.
  `setPosition` is the reader's own move (`book.set_position`), logged like any change. The `cfi` finds the paragraph; one that does not fit the chapter moves to the chapter.
  If the book is open, the reader follows only when the person has not moved since the plugin asked; otherwise the place is kept for the next time the book opens.
- **Sessions.** Glossa counts time while a book is open, its window has focus and the person did something (moved the mouse, scrolled, pressed a key) in the last 3
  minutes. The window sends a beat every 15 seconds; beats at most 45 seconds apart are one session, and a longer silence starts a new one. A session keeps its `id` while it grows,
  and the last one may still be growing. A beat on its own counts for nothing and is not listed.
- **`readingChanged(bookId)`** is called when the saved position or a session of that book changed, for plugins that are on and have the permission. It is called at most
  once a minute for a book: the first change at once, and what happens inside that minute is delivered together when it ends. A plugin is not called for a move it made itself.
  A plugin that is off, stopped or has no such handler is not called and nothing is lost: read `position` and `sessions` the next time.
- **Highlight places.** `items.annotations` gives each EPUB highlight a `glossa:ChapterSelector` (`spine` and `startOffset`/`endOffset`) and each PDF highlight a
  `glossa:PageSelector` (`page` and `boxes`), next to the quote with about 32 characters either side, the CFI and the boxes; `items.placeAnnotations` accepts them.
  The offsets count UTF-16 code units into the chapter's text: every text node under `<body>` in document order, nothing added between them (text in script, style and head is not counted).
  Where the offsets or the CFI disagree with the quoted words, the words decide. See the types in `glossa.d.ts`.
- **Changing and binning highlights (`highlights.edit`).** `items.placeAnnotations` only adds. A plugin that keeps highlights in step with another app also needs to change them, so
  `items.changeHighlight(id, { style, note })` sets the colour (yellow, green, blue, pink, purple or orange) and the note kept with the highlight (what `items.annotations` gives as
  its `body.value`), and `items.binHighlight(id)` moves it to the bin as the person deleting it does; the highlight's history brings it back. `id` is the highlight's id from
  `items.list("highlight")`; its `annotationId` is the id the same highlight has in the `items.annotations` set. The plugin cannot erase a highlight for good, and nothing
  already in the bin is changed. The permission is shown on the install screen, flagged when an update adds it, and refused to sync plugins and themes.

## Commands other apps can run

A plugin can add commands that other programs (AI tools over MCP, scripts through the local API, the CLI) find and run. Declare each in
`plugin.json` and answer them in one `command(id, args, context)` handler.

```json
"commands": [{ "id": "summarize_note", "description": "Summarize one note in a few lines.",
  "args": { "note_id": { "type": "string", "description": "The note's id", "required": true } } }]
```

```js
glossa.register({ async command(id, args, context) {
  if (id === "summarize_note") {
    const note = await glossa.items.get("note", args.note_id);
    return { text: note.body.slice(0, 200), data: { title: note.title } };
  }
} });
```

- `id`: lowercase words and underscores (up to 40 characters); at most 20 commands. `description`: up to 300 characters, what the other program reads.
  `args`: each has a `type` (`string`, `number`, `integer` or `boolean`) and a `description`, and may be `required` or (a string) have an `enum`. Glossa checks them before your code runs.
- It is listed as `plugin.<pluginId>.<id>` only while the plugin is installed and on. It runs under the plugin's own permissions and limits.
- Return `{ text, data }` (`text` for a person or model, `data` for a program) or a string (the text), up to 1 MB.
- **Writes.** A command counts as writing if it says `"writes": true` or its plugin has `items.write`, `books.add` or `links` (Glossa can't see what the code does, so it errs safe);
  the local API then needs a write token. `writes: true` without one of those is refused.
- **Text.** With `text.read` its commands count as returning text: the licence gate cuts what other programs get to the size of one text read.
- A command is never secret and can't run other commands. `context.via` is `"command"`. Nobody is using the plugin during a command, so `ui.dialog` and `ui.open` throw there, even when a menu entry runs at the same time.

## A short example connection

```js
// main.js: send a note to a made-up service when its entry is chosen.
glossa.register({
  async ready() { return !!(await glossa.secret.get()); },

  async menu(call) {
    const note = await glossa.items.get("note", call.itemId);
    const key = await glossa.secret.get();
    const res = await glossa.net.fetch("https://notes.example.com/api/pages", {
      method: "POST",
      headers: { Authorization: "Bearer " + key, "Content-Type": "application/json" },
      body: JSON.stringify({ title: note.title, text: note.body }),
    });
    if (!res.ok) throw new Error("The service said no (" + res.status + ")");
    await glossa.links.set("note", note.id, { outsideId: JSON.parse(res.body).id, fingerprint: note.updatedAt + "" });
    glossa.ui.notice("Sent “" + (note.title || "your note") + "”");
  },

  async status() {
    return [{ text: (await glossa.secret.get()) ? "A token is saved." : "No token yet.", tone: "warn" }];
  },
});
```

with `permissions` of `["items.read", "links", "secret", "net:notes.example.com"]`, `"links": "device"`, a `menus`
entry for `note`, and a `secret` field in `settings`.

## Asking the assistant to write one

The in-app assistant (Settings → Your data → Assistant model) can write a plugin or a theme for you. Ask in the chat, in your own
words: for example "write a plugin that counts the words in my sermons" or "make a theme with a dark blue
background". Only ask when you want one; ordinary questions do not load any of this.

- **The assistant reads Glossa's guide only when it needs it.** The guide is a tool result, so the chat shows a line
  for it that you can open to see exactly what was sent. It is about 48 KB for a plugin and 9 KB for a theme.
- **The result is a draft.** The chat shows a card with the name, what the plugin asks for in plain words, the files
  (folded away until you open them), the check's findings, and three buttons: **Install draft**, **Save as…** (a
  folder or a `.zip`) and **Copy**. A draft is one block of text with every file in it, each file starting with a
  line `=== path ===`. It is refused if a file name is unsafe or it goes over the install limits (200 files, 5 MB a
  file, 20 MB in all).
- **The check** is the install check above, plus two things a trial load cannot show: a handler the manifest asks
  for (a `menu`, `button` or `sync` entry) that the code never registers, and a call to a part of `glossa` that does
  not exist. A theme's stylesheet is checked as in `themes.md`. The check installs nothing and uses no network.
- **Install draft** opens the usual install screen, marked **Not reviewed**, with the list of permissions. Nothing is
  installed until you press Install. The screen says the assistant wrote it. A plugin starts turned off; a theme is
  switched on, as every installed theme is.
- **Save as…** writes the files out, so you can read and change them, and install them later from the folder or the
  `.zip` with Install from file.

The assistant only writes drafts. It cannot install, turn on or grant anything, and no tool in the chat can.

## Testing a plugin

- Install it from the folder and look at the install screen: that is what a person will see.
- Never point a test at a real account. Run a small fake service on a free local port, declare
  `net:loopback:<port>`, and use `http://127.0.0.1:<port>`.
- Glossa's own tests do the same: fake services on free loopback ports, never the real network. To test a plugin that talks to a
  real host (`net:readwise.io`) without changing its code, start Glossa with `GLOSSA_PLUGIN_HOSTS=readwise.io=127.0.0.1:<port>`: the
  declared host is then reached at that address on this computer. Only an address on this computer is accepted, and only for a host
  the plugin declared. The same variable can send a declared port on this computer to another one (`localhost:23119=127.0.0.1:<port>`,
  for a plugin that talks to a program at its usual port), so a test never reaches the real program.

## What Glossa promises

See `privacy.md`, "Plugins and themes". In one line: a plugin reaches only what it declared and the person approved.
The store's list is fetched from GitHub only when the person opens Find new plugins, and nothing about the person is sent.
