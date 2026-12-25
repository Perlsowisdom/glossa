# Highlights

A highlight marks words in a book or a Bible. Highlights stay on your computer, in your library. You can move them
to and from other reading apps with a file in the Readium Annotations format (see below).

## Marking words

Select words in a book or a Bible. A small toolbar appears above the selection, with:

- **Six colours:** yellow, green, blue, pink, purple and orange.
- **Three lines:** **U** (underline), **S** (strikethrough) and **O** (outline). A highlight without a line is solid
  colour behind the words.

Pick a colour to mark the words. Marking words that are already highlighted replaces the old highlight there.

The highlights of the book or Bible you are reading are listed in the right sidebar's **Highlights** tool. Documents
→ **Highlights** lists all of them, with a search. Choose one to go to it.

## Export highlights

Open the **Highlights** tool for a book or a Bible and press **Export highlights**. Glossa asks where to save the file
and writes one `.annotation` file with every highlight of that book or Bible: the place, colour, look, note and tags.
The file name starts with the title.

- The file uses the Readium Annotations format (github.com/readium/annotations), which other reading apps can read.
- Each highlight carries its words, so another app can find it again even in a different edition.
- If the book's licence does not allow its words in a file, the file holds the places only, and Glossa says so.

## Import highlights

Open the **Highlights** tool for the book or Bible you want the highlights in, and press **Import highlights**. Choose
a `.annotation` file. Glossa reads it and shows a summary:

- how many highlights would be added;
- how many are already there and stay as they are;
- how many could not be placed, and go to the **Couldn't place** list.

Answer once, and the highlights are added. Then:

- **Nothing you have is changed or removed.** Imported highlights are cut around the ones you already have.
- **Importing the same file twice adds nothing.** A highlight is recognised by its id, or else by its place and words.
- **A book match is confirmed once.** If the file is for a book Glossa only guesses at (by ISBN first, then title and
  author), Glossa asks you to confirm it, and remembers the choice.
- **Bible highlights** use the exact words only when you pick the Bible the file names. Any other Bible gets whole
  verses.

## Couldn't place

Some highlights cannot be put in the book with certainty. They are not dropped. They go to the **Couldn't place**
list under the **Highlights** tool, with their words and the reason in plain words. Common reasons:

- **The words are not in this book or chapter.** The edition is different, or the text has changed.
- **The words appear more than once, and the words around them do not say which.**
- **The page is not in this book, or it has no place on the page.** A PDF cannot be searched for words, so a PDF
  highlight needs its position on the page. Without it, the highlight waits in the list.
- **The chapter is not in the chosen Bible.** Choose the Bible the file names, or import into another Bible.

To deal with an entry, look at its words and find the passage yourself if you still want it. Press **Remove** to take
the entry off the list. Removing an entry does not change the book, the file or any other highlight.

## Notes and tags

Notes and tags are kept with their highlights. A note is written in Markdown. Notes and tags that came in with an
imported file are shown, but you cannot edit them in Glossa. A highlight that is split later does not carry its note
or tags to the pieces.

## Other apps

A `.annotation` file is open: you can give it to any app that reads the Readium Annotations format, and you can
receive one from such an app. Glossa writes only what the format defines, plus its own Bible reference, which other
apps ignore. Fields that Glossa does not know are kept, so a file can pass through Glossa without losing them.

**Calibre.** The Calibre plugin brings Calibre's highlights into an EPUB book in Glossa. Choose "Both ways" in its settings
to send Glossa's highlights to Calibre too. This needs Calibre's content server. **Sending highlights to Calibre has not
been tested against a real Calibre**, and neither has the rest of the highlight sync; they have only been checked
against a fake server. See `plugins/calibre/README.md`.

## Limits

- A PDF cannot be searched for words. A PDF highlight is placed only by its position on the page; one without a
  position goes to Couldn't place.
- Exact Bible words need the same Bible the file names. Other Bibles get whole verses.
- When a file's place does not match your edition, Glossa places the highlight by its words instead.
- Plugins can read a book's highlights and place highlights from a file, but they cannot delete a highlight (see
  `docs/plugins.md`).
