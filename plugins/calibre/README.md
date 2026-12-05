# Calibre

Browse your Calibre library from Glossa, add books from it to your Glossa library, and bring highlights from Calibre's viewer into Glossa. You can also send Glossa's highlights back to Calibre, if you choose it.

**Highlights are not tested with a real Calibre yet.** Bringing them in and "Both ways" have only been checked against a fake Calibre server. Read "Highlights" below before you rely on them.

## Two ways to reach Calibre

- **Calibre's content server** (the usual way). In Calibre choose Connect/share, then Start the content server. Glossa looks at `127.0.0.1:8080`; if yours uses another port, type the address in the plugin's settings. If the server asks for a user name and password, save them as `name:password`; they are kept in your system keychain.
- **The library folder** (books only). Choose the folder that holds your Calibre books. Glossa only reads there and never writes anything; highlights need the content server.

Glossa talks only to Calibre on this computer. It never connects to another computer.

## What it does

- **Add books from Calibre…** (in My work's New menu) searches the library and lets you choose, for each book, its EPUB or its PDF. A book with no EPUB or PDF is listed with a plain note and can't be added. Glossa adds the book the way it adds any book, so its format check and its duplicate rule apply; a book you already have is linked, not added twice.
- **Check Calibre** (in the plugin's settings) says whether Glossa can reach the content server, or the folder you chose.
- **Sync highlights with Calibre now** (content server only) places Calibre's highlights on the linked book in Glossa. Only books added as EPUB take part; a PDF book is not synced.

## Highlights

Choose one option under "Highlights" in the plugin's settings:

- **Bring Calibre's highlights into Glossa** (the default).
- **Both ways**: also send Glossa's highlights to Calibre. This is off unless you choose it.
- **Don't sync highlights**.

**Not tested with a real Calibre.** Both directions use the content server's viewer addresses (`/book-get-annotations` and `/book-update-annotations`). Calibre's manual does not describe them, so they may differ on your Calibre. A server that does not answer them simply shares no highlights, and Glossa says so. "Both ways" sends highlights to Calibre, and that part has not been tried against a real Calibre at all. Check a few books in Calibre before you use it.

When a highlight changed on both sides, it goes to the conflict list. A highlight removed on one side is left alone on the other, and nothing is ever deleted.

## What Calibre doesn't allow

- Glossa never changes or deletes a book in Calibre. The only thing it may write there is highlights, and only with "Both ways".
- Highlights need the content server. The library folder gives books only.
- Only EPUB books take part in highlight sync.
- Calibre keeps only a highlight's colour. Underline, strikethrough and outline stay in Glossa.
- Calibre's content server must be running while you add books or sync.

## Calibre's own pages this uses

The content server's OPDS catalogue (`/opds`, as OPDS 2 JSON), the search link the catalogue offers, the download links it gives for each book, and the sign-in the manual describes (Basic or Digest). The highlight addresses are listed above.

## Permissions

Reads and adds books (`books.add`), reads your notes and highlights and adds highlights (`items.read`, `items.write`), remembers which book is which (`links`), keeps its settings and the optional sign-in (`settings`, `secret`), syncs (`sync`), reads one folder you choose (`folder:read`), and talks to this computer only on port 8080 or the one you type (`net:loopback`).

Licence: MIT OR Apache-2.0. Calibre is GPL software; this plugin only uses its documented web pages and file layout and contains none of its code.
