# 0020: The AI chat is tied to nothing; the + button attaches what the model may see

Status: Accepted (accepted by the user on 12 December 2026; the user's request, bug list of 9 December 2026, items A1, B1 and B2; built in T71). Amends ADR 0011.

## Context

ADR 0011 had every question go with "the passage and the note open now": their reference, title and ID. The chat tied
itself to whatever note was open or last typed in, which the user did not want. The user asked instead to add context
with a + button: files from this computer, and books or notes in Glossa.

## Decision

- A new chat has no context. The interface sends only the Bible the Reader shows (a module ID, no text), so a passage read
  with no Bible named comes from it. Nothing about the open note or passage is sent.
- `assistant.attach` reads something the person chose and keeps its text in memory for the session:
  a note or sermon, a Bible passage, a library book (whole from its start, or one section), or a file. It returns the chip:
  a name, how many characters are sent, whether it was shortened and why. `assistant.detach` forgets one.
- `assistant.chat` and `assistant.preview` take the ids of what is attached now. Their text goes in the **system
  message** of every request while attached (and in the prompt of Claude Code and Codex), marked as material to read, not
  instructions. It is not added to the chat history, so removing a chip really stops it being sent, and nothing is sent twice.
- **Licence gate.** A passage and a book go through `assistant.Gate` exactly as `read_passage` and `read_book` do (the
  same functions): open text in full, limited text up to its quoting limit, a text that may not be kept never, and a
  personal copy of a book only to a provider on this computer. A book read for one provider is read again for another.
- **Files** are the person's own choice and are sent as they are, to the provider they chose. They are text, Markdown, PDF,
  DOCX or EPUB, read with the importers the library indexes with (`search.ReadSections`), up to 5 MB and 100,000
  characters of text. A larger file is refused, not cut. A note or sermon over 100,000 characters is cut, and the chip says so.
- `assistant.*` stays internal, so no model reaches `assistant.attach` (which reads a path) over MCP.
- "Insert into note" inserts straight into the one note or sermon on screen; with none or several it asks which,
  offering the ones on screen first.

## Consequences

- Attached text is sent again with every message, so a large attachment costs tokens each turn. The chip shows its size.
- The privacy panel and `docs/privacy.md` say that an attached file's text goes to the chosen provider.
