# 0025: Plugins can read a book's file

Status: Accepted 18 December 2026 (the user: "I think you can accept any outstanding ADRs"). (T94, follow-up from T85c: sending a book to Google Drive, BookFusion or a WebDAV server needs the book's file, and no plugin API gives it).
Builds on ADR 0017 (plugins, declared permissions), ADR 0023 (uploads by handle) and ADR 0009 (privacy).

**Read with the T95 addendum below:** a personal copy may now go, but only after Glossa asks and only if its licence allows keeping a copy and sets no export limit. Where the rules below say a personal copy never goes, the addendum wins.

## Context

`glossa.books.add` brings a file into the library and `glossa.text.book` gives text, within the licence gate. Nothing gives a plugin the book's own file, so no plugin can
send a book anywhere. The file is the whole work, so what the person may do with it is a licence question first: the gate for text allows a quotation, never the work.

## Decision

**A new permission, `books.file`.** The install screen says: "Read your books' files, to send them somewhere. Only books whose licence lets a copy leave this computer;
never a personal copy." It is separate from `books.add` and `text.read`, and a sync plugin may not ask for it. Updating a plugin to a version that asks for it asks again.

**The call.** `glossa.books.file(bookId)` returns `{ file, name, size, format }`. `file` is the same handle `net.download` gives (ADR 0023): Glossa holds the bytes, the plugin
holds a name for them, and `net.fetch` takes it as `bodyBytes` or a multipart part, to declared hosts only. The plugin cannot read the bytes, and the handle goes when the call ends.
The same limits apply as for any held file: 96 MB a file and 8 handles at once. A bigger book, or a ninth handle, is a plain error. The file is the one the library holds,
unchanged; Glossa does not convert it and does not add anything to it.

**The licence rule (the whole file leaves the computer).** The check is `assistant.Gate.File`, run through `assistant.BookFileGate` for each call, reading the book's licence fresh. It is
the rule for text (`Gate.Book`) made stricter, because a quotation limit cannot make a whole file acceptable. A book's file is handed out only if all of these hold:

1. It is not a personal copy. A personal copy is a licence of the type personal purchase or unknown, or "open, other" with sharing off (`Personal`). It is the default for a book whose
   details state no licence. `text.book` lets a personal copy's text go to a model on this computer; a file has no such exception, since a plugin sends it away.
2. The licence allows keeping a copy (`store_allowed`).
3. The licence allows giving copies to others (`share_allowed`).
4. The licence has no export limit. A limit says how much of the work may be copied out, and the whole file is all of it.

In practice: Public domain, Free to share (Creative Commons, open licences that allow sharing) and My own work go, unless the person changed their sharing or keeping settings
or set an export limit. A book the person added themselves goes only when they said, in its licence, that a copy may leave (own work, public domain or free to share); one with no
stated licence is a personal copy and stays on the computer.

**Which items count at all.** Only an item the library holds as a book file: kind `book`, source `import` (added or scanned in), no module, with a file that is on this computer
now. These are refused, whatever the licence row says, because the terms of what Glossa ships or installs (Bible and reference modules, the CCEL and STEPBible data, notes and
sermons) are not in a licence row Glossa can rely on for a copy of the file: they are Glossa's modules or the person's own writing, not a book file the person owns. If a book from such
a source is later added to the library as a file, it follows its licence like any other. A book whose file is offline or missing gives a plain error.

With no licence check wired in (nothing gives the manager one), there is no file. The error is worded for the person ("Not sent: ...") and never carries bytes.

## Consequences

- A plugin that sends books (Google Drive, BookFusion, WebDAV) can do it for books the person may copy out, and only those. The plugin still needs `net:<host>` for the place it sends to.
- The person decides, book by book, by setting the licence (My own work, Public domain, Free to share). A purchased book never leaves, even to the person's own cloud account.
- A person who wants their own purchased books in their own cloud has no way to do it through a plugin. Allowing it, with a per-book confirmation by the person, would be a later decision.
- The permission is plain to see on the install screen and in updates; nothing else about the licence gate, the install screen or plugin limits changes.

## Addendum: Personal copies with confirmation (T95)

Status: Accepted 18 December 2026 (the user: "I think you can accept any outstanding ADRs"). Decided by the user on 14 December 2026 ("Yes, with confirmation"). This replaces the rule above that a personal copy never goes,
and the last consequence above (no way to send a purchased book to the person's own cloud). Nothing else in this ADR changes.

**The rule.**

1. A book with a shareable licence (public domain, free to share, own work) goes as before, with no question.
2. A personal copy (a personal purchase, an unknown licence, "open, other" with sharing off) goes only if its licence allows keeping a copy (`store_allowed`) and sets no export limit,
   and only after the person confirms. A licence that forbids keeping a copy, or that limits how much may be copied out, is refused as before, with no question.
3. Only a book the person imported counts, as above. A Bible module, CCEL or STEPBible data, a note or a sermon is refused whatever the person answers.

**The confirmation.** Glossa's interface draws it. It is not a `ui.dialog`, so a plugin can neither draw nor word it: Glossa makes the question from the book's title, the plugin's name and
the hosts the plugin declared with `net:`, and says: "This is your personal copy. Send it only to your own account. Glossa can't check where it ends up." The buttons are **Send this
time**, **Always for this book with <plugin>** and **Don't send**. Don't send is the default, and what Escape and any unclear answer mean. Glossa cannot see where the plugin's service
puts the file, and the wording says so.

**Always.** It is kept per book and plugin, as a per-device setting in the library file (`plugin.device.books-file/<plugin>`, apart from the plugin's own settings, which the plugin
can write). It does not sync to other devices, because a yes given on one computer is not a yes for another. The plugin's settings card has "Forget books you allowed", and removing the
plugin forgets them.

**When it is asked.** Only while the person is using the plugin (a menu entry or button they pressed), as `ui.open` and `auth.signIn` require. A sync run at start-up, or a call the person
did not start, gets the error code `needs_confirmation` and no dialog, unless Always was given for that book. If the person says no, the code is `declined`. The licence is read again
after the answer, since it may have changed while the dialog was open; Always does not skip that check. Errors carry no title and nothing beyond what this ADR already gave.

**Install screen.** The `books.file` line now says a personal copy goes only after Glossa asks, and never if its licence forbids keeping a copy.
