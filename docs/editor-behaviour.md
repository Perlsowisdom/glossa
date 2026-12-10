# Editor behaviour checklist (approved by the user, 4 November 2026)

The notes and sermon editors must pass each check below **by typing in the real app**. Each check is
"do this → see that". Behaviours marked *(Any)* were seen in the Any desktop app on 4 November 2026.
The others come from the user's requests.

## Markdown as you type

| Do this | See this |
| --- | --- |
| Type `# ` at the start of a line | It becomes a large heading (H1) *(Any)* |
| Type `## ` | It becomes a medium heading (H2) *(Any)* |
| Type `### ` | It becomes a small heading (H3) *(Any)* |
| Type `**word**` | **word** turns bold and the stars disappear *(Any)* |
| Type `*word*` or `_word_` | *word* turns italic *(Any)* |
| Type `__word__` | <u>word</u> is underlined (not bold). It is saved in the Markdown as `<u>word</u>` |
| Type `` `code` `` | It shows as inline code *(Any)* |
| Type `- ` or `* ` | A bulleted list starts *(Any)* |
| Type `1. ` | A numbered list starts *(Any)* |
| Type `> ` | A quote block starts *(Any)* |
| Type `[] ` | A checkbox item starts *(Any)* |
| Type `---` and press Enter | A divider line appears *(Any)* |
| Press Backspace at the start of a heading or list item | It turns back into plain text |
| Paste Markdown text | It arrives formatted, not as raw symbols (`__word__` underlines here too) |

## Toolbar and / menu (T34g)

- Every Markdown format is also a toolbar button, in groups: Bold, Italic, Underline, Code |
  Heading size | Bulleted, Numbered and Checkbox list | Quote, Divider, Link, Table, Insert. When the
  row does not fit a narrow pane, the rest goes into a "⋯ More" menu at its end, never off-screen.
- The `/` menu lists every format and insert alphabetically: Bulleted list, Checkbox list, Code,
  Divider, Heading large/medium/small, Highlight, Link, Link to a note or sermon, Numbered list,
  Quote, Table, Verse reference, Verse text. Typing filters it; `/verse`, `/quote`, `/highlight`
  and `/link` still find their items (with `/quote` and `/link`, the verse text and the note link
  are second, after Quote and Link).

## Tables (T34g)

- The Table button opens a 10 × 10 grid: point at a square to choose rows by columns ("3 × 2"), click
  to insert. `/table` inserts 3 × 3, `/table3x2` 3 rows by 2 columns (`x` or `×`; over 10 is capped).
- Inside a cell every inline format, Markdown shortcut and verse chip works. Tab moves to the next cell
  (after a typed reference, Tab first makes the chip); Tab in the last cell adds a row; Shift+Tab goes back.
- Drag a column border to resize it. Right-click a cell (or press the Table button inside a table) to
  add a row above or below, a column left or right, delete a row, a column or the table, or turn the
  header row on and off.
- Saved as a GitHub-style Markdown table. A comment line above keeps the column widths and a missing
  header row: `<!-- table widths=120,200 header=no -->`. Tables export to HTML, Word and PDF.

## Headings and structure

- The toolbar's heading button opens a choice of **Large, Medium and Small**, with Ctrl+Alt+1/2/3.
  The user asked for a way to choose the heading size.
- Headings can be **folded**: an arrow beside each heading hides its section *(Any)*.
- A slim **outline strip** (the table of contents) beside the text shows a mark for each heading.
  Hovering shows the names, and clicking jumps to one *(Any)*. It appears only with two or more headings,
  sits at the vertical middle of the editor in view (it stays there while scrolling), keeps a gap of 28 px
  from the text column, and reacts only when the pointer is over its marks. In a window too narrow to leave
  room beside the text, it is not shown (T69).
- A **list item can take a heading format** (the heading button or Ctrl+Alt+1/2/3 with the caret in a
  list item; Normal text takes it off). It keeps its number or bullet, shows in the table of contents,
  and is saved as a heading after the marker: `1. ## Title`. Enter makes the next item the same; Markdown,
  HTML, Word and PDF exports show it as a heading (T69).
- **Bold in a heading:** a heading is bold by its style, so the Bold button shows as on there and pressing
  it (or Ctrl+B) leaves the heading alone. Across a heading and plain text it changes only the plain text.
  Headings keep no bold marks of their own (T69).
- **Tab:** from the title, Tab puts the caret at the start of the text. The toolbar is one Tab stop (the
  arrow keys move along it), so Tab from it reaches the text and Shift+Tab goes back. In a list, Tab moves an
  item in a level and Shift+Tab out (Shift+Tab on an item not in a level goes back to the toolbar) (T69).
- Nothing hides behind the sticky toolbar: a heading you jump to stops just below it, and the
  strip and every popover open above it, also in a short window.
- The strip is the only outline view, in notes and sermons alike. Sermons have no separate outline
  column (removed in T34g).

## Inserting Bible text, references and highlights

The user said there was no way to insert a verse or a highlight into a note.

**A single, clear Insert control, with a book-and-quote icon (not a sparkle, which reads as "AI").**
It holds:
- **Verse reference:** a linked chip such as "Romans 8:28" that opens the passage when clicked.
- **Verse text:** the quoted verses in a quote block, with the Bible's credit line, following the
  licence rules.
- **Highlight:** pick from your highlights (searchable, with colours shown). It inserts the
  highlighted words as a quote with their place and a link back.
- **Note link:** a link to another note or sermon.

These also work:
- from the `/` menu (`/verse`, `/quote`, `/highlight`, `/link`);
- by typing a reference such as `Rom 8:28` and pressing Tab, which turns it into a chip;
- by dragging a highlight, a verse or a Related card from a study pane or the sidebar into the note.

The sermon editor has **one** way to insert verses, not two: the duplicate "Quote verses" button
goes.

## Highlights inside verses

- Selecting **part of a verse** highlights exactly the selected words, never the whole verse.
- A highlight can **span several verses** and start or end mid-verse.
- Highlights are stored as exact text ranges (verse ID plus character offsets, with the Bible's
  module), so they survive font and width changes.
- **Existing verse-level highlights are kept** as whole-verse highlights.

## Definition of done

- Every check above passes by **typing in the real Wails app**, not only in a browser preview.
- Each check is recorded with a screenshot or a short note.
