# BookFusion's API, as its KOReader plugin uses it

Read on 9 December 2026 from BookFusion's KOReader plugin, v1.2.3
(<https://github.com/BookFusion/koreader-plugin-releases/releases/tag/v1.2.3>), at BookFusion's own suggestion: they said this
is the API that will be in their official docs. The plugin's code is AGPL-3.0, so Glossa's plugin copies none of it. These are
only facts about the service: addresses, fields and behaviour. Check them against BookFusion's docs when those are published.

## Requests

- Base address `https://www.bookfusion.com`. Every request sends `Accept: application/json; api_version=10`; bodies are JSON.
- Signed-in requests send `Authorization: Bearer <access_token>`.
- Any 2xx is success (200 and 201 today). Errors carry a JSON body where there is one.
- Lists are paged through response headers: `current-page`, `current-per-page`, `total-count`.

## Signing in (OAuth device code)

1. `POST /api/user/auth/device` with `{ client_id }` (no token) returns `device_code`, `user_code`, `verification_uri`,
   `interval` (seconds, default 5) and `expires_in` (default 600). The person opens the address and types the code.
2. Poll `POST /api/user/auth/token` with `{ grant_type: "urn:ietf:params:oauth:grant-type:device_code", client_id, device_code }`
   every `interval` seconds. `authorization_pending` means keep waiting; success returns `access_token`.

The KOReader plugin uses `client_id: "koreader"`. **Glossa needs its own client id from BookFusion**; it must not pose as KOReader.

## Books

- `POST /api/user/books/search` with `{ query?, sort?, page?, per_page? }` returns books: `id`, `title`, `authors`, `format`,
  `formats`, `language`, `published_at`, `cover`, `summary`, `series`, `download_size`, `reading_position`.
- `POST /api/user/books/{id}/download` with `{ content_type? }` returns `{ url }`, a download address for the file.
- `POST /api/user/bookshelves/search` with `{}` lists shelves; `POST /api/user/series/search` lists series (paged).

## Highlights

- `POST /api/user/highlights/search` with `{ book_id }` returns the book's highlights, each with an `id`.
- `POST /api/user/highlights` creates one and returns its `id`. `PATCH /api/user/highlights/{id}` changes `color` and `note`.
  `DELETE /api/user/highlights/{id}`: 204, and 404 means it is already gone.
- A highlight's fields:
  - `book_id`, `quote_text`, `chapter_title`, `added_at` (UTC), `note`, `color` (a hex such as `#FFFF33`; clients use
    their own palettes, so match to the nearest colour).
  - **EPUB:** `chapter_index` is the 0-based spine item. `start_offset` and `end_offset` are **UTF-16 code units** into
    that chapter's text: every text node under `<body>` joined in document order, nothing added between them.
    `quote_prefix` and `quote_suffix` are context around the quote. The KOReader plugin widens the context 16 units at a
    time, up to four times, until the quote is unique in the chapter. When the offsets don't fit, it finds the
    highlight by prefix, quote and suffix.
  - **PDF and other page-based books:** `chapter_index` is the 0-based page; `start_x`, `start_y`, `end_x`, `end_y`
    give the corners.
- BookFusion says it follows EPUB CFI (<https://w3c.github.io/epub-specs/epub33/epubcfi/>) for EPUBs. Reading positions
  carry a `cfi` (and `chapter_index`); highlights use the chapter offsets above.

## Reading position and time

- `GET /api/user/books/{id}/reading_position` (404 = none yet) and `POST` the same path. The fields are `chapter_index`,
  `cfi` for EPUB, and `updated_at`.
- `POST /api/user/reading/track` with `{ records }` reports reading time.

## Finding the same book

The KOReader plugin knows a book's BookFusion `id` because it downloaded the file itself. It keeps a map from file path
(and MD5) to `id`. Matching a book that came from elsewhere means searching by title.
