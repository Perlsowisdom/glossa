# Calibre

Browse your Calibre library from Glossa, add books from it to your Glossa library, and keep the highlights you make in Calibre's viewer and in Glossa in step.

## Two ways to reach Calibre

- **Calibre's content server** (the usual way). In Calibre choose Connect/share, then Start the content server. Glossa looks at `127.0.0.1:8080`; if yours uses another port, type the address in the plugin's settings. If the server asks for a user name and password, save them as `name:password`; they are kept in your system keychain.
- **The library folder** (books only). Choose the folder that holds your Calibre books. Glossa only reads there and never writes anything; highlights need the content server.

## What it does

- **Add books from Calibre...** searches the library and lets you choose, for each book, its EPUB or its PDF. A book with no EPUB or PDF is listed with a plain note and can't be added. Glossa adds the book the way it adds any book, so its format check and its duplicate rule apply; a book you already have is linked, not added twice.
- **Sync highlights with Calibre now** (content server only). Calibre's highlights are placed on the linked book in Glossa. If you choose "Both ways" in the settings, Glossa's highlights are sent to Calibre too. A highlight changed on both sides goes to the conflict list. A highlight removed on one side is left alone on the other, and nothing is ever deleted.

## Calibre's own pages this uses

The content server's OPDS catalogue (`/opds`, as OPDS 2 JSON), the search link the catalogue offers, the download links it gives for each book, and the sign-in the manual describes (Basic or Digest). Highlights use the viewer's own addresses, which Calibre's manual does not describe; a server that does not answer them simply shares no highlights, and Glossa says so.

## Permissions

Reads and adds books (`books.add`), reads your notes and highlights and adds highlights (`items.read`, `items.write`), remembers which book is which (`links`), keeps its settings and the optional sign-in (`settings`, `secret`), syncs (`sync`), reads one folder you choose (`folder:read`), and talks to this computer only on port 8080 or the one you type (`net:loopback`).

Licence: MIT OR Apache-2.0. Calibre is GPL software; this plugin only uses its documented web pages and file layout and contains none of its code.
