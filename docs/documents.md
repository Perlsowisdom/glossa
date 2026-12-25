# Sermons, lessons and Bible studies

Source: Phase 1 survey, row "Sermon or lesson builder with verses and outlines" (T17). Code:
`internal/document`, interface `frontend/src/views/sermons.ts`.

A document has a kind (`sermon`, `lesson` or `study`), a title, a main passage, an outline and its text
in Markdown. It is stored in the `documents` table from migration 0001. Migration 0010 adds `preached_on` (an
ISO date, YYYY-MM-DD, optional), `theme` (a few words, optional) and `folder_id` (the folder it is filed in;
see [folders.md](folders.md)).
`outline_json` is `{"passage": "Romans 8:28-39", "points": [{"h": "…", "ref": "Rom 8:28", "level": 1}]}`.
Rows that hold only an array of points (`[{"h": "One"}]`) are still read.

## Commands

| Command | What it does |
| --- | --- |
| `document.create` | Start a document; every field is optional (the title defaults to "Untitled sermon" and so on), including `preached_on`, `theme` and `folder_id` |
| `document.get` | One document with its outline, text and word count |
| `document.list` | Newest first; filter by `kind`, `query` (words in title, passage, outline, text or theme), `ref` (main passage or any point overlapping it) or `folder_id` (`none` for documents in no folder) |
| `document.update` | Change any of kind, title, passage, points (the whole outline), body, `preached_on` or `theme` (`""` clears either) |
| `document.move` | File it in a folder (`folder_id`), or take it out of its folder (`folder_id` empty); its last-changed time stays |
| `document.delete`, `document.restore`, `document.deleted` | Soft delete, as for notes |
| `document.quote` | Add a Bible passage to the end of the text as a block quote with a link, the Bible's short name and its credit line |

| `template.list` | The templates a new sermon or note can start from, with their text (`kind`: `sermon` or `note`) |
| `template.save` | Make a template (`kind`, `name`, `body`), or change the one with this `id`; pictures are left out |
| `template.delete`, `template.restore` | Delete a template, or bring it back |
| `template.export`, `template.import` | Write a template to a `.glossa-template` file to share, or add one someone shared |

Templates come from the user's own request (bug list item 10). Each is one row of `settings` (`template.<id>`), so it has history
and syncs like other settings, with no table of its own. Glossa ships none (ADR 0031). A shared file is JSON with `format`
(`glossa-template`), `version` (1), `kind`, `name` and `body`. A template's text is given to `document.create` or `note.create` as `body`.

Every write goes through `store.Write` and is in the change history. Documents are exported with
`export.data` (group `document`, with `preached_on`, `theme` and a `folder` relation) and printed or saved with `export.preview` and `export.make` using the
source `{"kind": "document", "id": "…"}`: the outline as a numbered list, then the text.

## Quoting and licences

`document.quote` follows the Bible's licence:

- a Bible whose licence does not allow keeping a copy (`store_allowed` false) is never copied; the
  reason is returned instead;
- a Bible with an export limit may be quoted up to its page limit × 2,000 characters at a time (the page
  equivalent `book.copy` uses), or one page when the limit is a percentage only, because a Bible's total
  length is not measured here (an estimate, to revisit);
- every quotation carries the Bible's credit line when its licence asks for one.

## Interface

Documents → Sermons lists documents in a table of Title, Passage, Date preached and Theme, sorted by any
column, with search, a kind switch and New; deleted ones go to the bin ([folders.md](folders.md)). Double-click
or Enter opens one in the Study grid, where its tab also edits the date preached and theme. "Edit outline and
text" opens the builder: its title, kind, main passage, date preached and theme, the outline (Enter adds a point, Tab makes a sub-point,
each point can hold verses and quote them), a Quote verses box, and the text editor. Changes save on
their own after a short pause, or with Ctrl+S. "Add the outline to the text" puts each point in the
text as a heading to write under. The address `#sermons/<id>` opens one document; `#sermons/<id>?new` opens one just made, its title empty and ready to type.

## Sermons from Logos

Settings → Your data → Import from Logos also brings in Sermon Builder documents (T22b). Each becomes a
sermon: title, the passages the sermon is tagged with (or, failing that, the verses it quotes; up to 20),
date preached, and as theme the series (or else the topic tags). The outline is the headings, and the text
is the body: paragraphs, lists, quotes, illustrations and questions, clippings as quotes with their source,
and the notes written inside the sermon under "Notes". A sermon in a series goes in a folder named for the
series; others go in "Sermons from Logos". Verse quotes are made with `document.quote` from the Bible
Logos showed them in, when that Bible is installed in Glossa and its licence allows it, with its credit
line; otherwise they stay plain quotes with their reference, and the report says which and why. Templates
and empty documents are listed as not imported.
