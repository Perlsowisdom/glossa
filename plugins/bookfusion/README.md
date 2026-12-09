# BookFusion

Add books from your BookFusion library to Glossa, and keep the highlights, notes and place in each book in step between Glossa and BookFusion. Sending your reading time is off unless you turn it on.

**Not tested against the real BookFusion.** It was built from BookFusion's written API notes and checked only against a fake. **BookFusion must issue Glossa its own client id** (`glossa`). Until it does, signing in may fail, and the card then says "BookFusion hasn't enabled Glossa yet".

## Signing in

Press "Sign in to BookFusion" in the plugin's settings. Glossa shows BookFusion's address and a code. Type the code there, approve Glossa, then press Check. Glossa never sees your BookFusion password; the access token it gets is kept in your system keychain. "Sign out" deletes it. (Glossa can't wait on a timer, so each press of Check asks BookFusion once, and never sooner than BookFusion's interval.)

## What it does

- **Add a book from BookFusion…** (My work, New menu) searches your library by title or author, a page at a time. You choose the EPUB or PDF of each book; Glossa downloads it and adds it like any book, and remembers which BookFusion book it is. A book already linked is not added twice.
- **Find in BookFusion…** (a book's menu) searches by title. You pick the match, or "None of these". Nothing is ever matched on its own, and only linked books sync.
- **Highlights both ways** for linked books: new highlights, colour and note changes, and deletes. The place is sent as the chapter and the offsets in UTF-16 code units, with the words around the quote (a PDF's page and corners). BookFusion's colour goes to the nearest of Glossa's six by hue, and Glossa's six go as one fixed colour each. If both sides changed a note, the newer change wins; Glossa's older note stays in the note's history, and BookFusion's older note is kept on the link. A highlight deleted in BookFusion goes to Glossa's bin (it can be brought back), unless you changed it in Glossa since, and then it is sent again. A highlight you delete in Glossa is deleted in BookFusion, unless BookFusion changed it since. If nearly all of a book's highlights vanish from BookFusion at once, Glossa doesn't believe it and bins nothing.
- **Reading position** both ways: the newer position wins. Glossa moves an open book only if you haven't moved since.
- **Reading time**: the switch "Send reading time to BookFusion" is off. When on, Glossa sends start, end and seconds of your reading of linked books, from the moment you turned it on.
- **When it syncs**: "Sync with BookFusion now", when Glossa opens, and when a linked book's position or reading time changes (reading or closing it). Never more than once a minute per book for the last two; a failed try (no connection) is retried quietly at the next one.

## What it assumes about BookFusion

BookFusion's notes don't say everything. These are guesses, listed so they can be checked: the error name for a refused client; the shape of a reading-time record (`book_id`, `started_at`, `ended_at`, `duration`); whether a highlight has `updated_at`; that PDF corners are fractions of the page; that downloads come from `www.bookfusion.com` itself.

## Permissions

`net:www.bookfusion.com`, `secret`, `settings`, `links`, `items.write`, `highlights.edit`, `books.add`, `reading`, `sync`.

Licence: MIT OR Apache-2.0. Nothing here is copied from BookFusion's own (AGPL) KOReader plugin.
