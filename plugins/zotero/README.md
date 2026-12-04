# Zotero

The Zotero plugin for Glossa. It ships with Glossa (turn it on under Settings → Plugins) and is built from the TypeScript in
`src/`. Edit the source, run `npm run build` in `plugins/`, and commit the result in `internal/plugin/builtin/zotero/`; a test
fails when the two differ.

## What it does

It offers the sources in your Zotero library to Glossa's citation picker (Insert → Citation, or `/cite`). It has the `cite`
permission: Glossa asks it questions and it answers; it keeps nothing, draws nothing and cannot change anything in Glossa.

- **The Zotero app first.** Zotero 7 lets other programs on this computer read your library once you tick "Allow other applications
  on this computer to communicate with Zotero" in its Settings → Advanced. Glossa asks the app at `localhost:23119` (the plugin asks
  for that one port on this computer, and nothing else on it).
- **zotero.org when the app is not there.** If you add a Zotero key (make one at zotero.org/settings/keys with read access to your
  library), Glossa asks zotero.org instead when the app is not running or does not allow other programs. The key goes to the system
  keychain and is never shown again. It is sent only to zotero.org (`api.zotero.org`), with what you search for.
- **Your own library.** The app's library, or the library of the user the key belongs to. Group libraries are not browsed yet.
- **Plain failures.** "Zotero is not running", "Zotero is open but is not letting other programs in", "zotero.org did not accept this
  key" and "zotero.org asked Glossa to slow down", each with what to do. Glossa waits out zotero.org's `Backoff` and `Retry-After`.
- **Test connection** checks the link and says which of the two it used. The card shows the same each time it opens.

## What Glossa keeps

When you cite a source, Glossa keeps a copy of it in your library (the core's `cite_items`, not this plugin), so a document still
shows its citation when Zotero is off or not reachable. Citations are written `[@zotero:ABCD2345]`; the key is Zotero's item key.

## What it never does

It never changes or deletes anything in Zotero: its only requests are GET requests for items, one item, collections and (for the key)
`/keys/<key>`. It sends nothing from your library, books or notes.

Written from Zotero's public documentation (https://www.zotero.org/support/dev/web_api/v3/basics and
https://www.zotero.org/support/dev/zotero_7_for_developers). No other code was used.
