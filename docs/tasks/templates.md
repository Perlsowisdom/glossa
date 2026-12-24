# Note and sermon templates (brief, not started)

## What the user asked for (24 December 2026)

> I want a system that anyone can add templates into, I don't want my templates set for everyone else.

> Eventually, reading plans, and templates should be incorporated into the plugin store.

> *community added reading plans and templates

## First step: each person's own templates

Proposed by the product manager session. The user has not rejected or confirmed the details.

- **Save as template** on any sermon or note.
- **New from template** when starting one. A blank page stays the default.
- A list where templates can be renamed, edited and deleted.
- Export a template as a file, and import one that someone shared.
- Glossa ships with no templates.

Done means:

- Each action above is a command, so the CLI and MCP can use it too (`AGENTS.md`, Architecture).
- Templates are kept in backups and sync like other things the person writes.
- A new document made from a template is independent: editing one never changes the other.
- Tried by typing in the real app.

No note or sermon templates were on `main` on 24 December, but the "Glossa: sermons and notes" thread had
started them on a branch that is not on GitHub. Finish that work rather than starting again. The `plan.templates` command is for
reading plans, and the Logos importer skips Logos sermon templates.

## Later: community-added templates and reading plans in the plugin store

The community adds templates and reading plans to the store, and anyone can install them. Not part of the first step, but
the export file format should be one the store could carry. The store's rules are in ADR 0017, which needs
an addendum or a new ADR for this, including what licence a shared template or plan carries. Reading
plans must not be copied from published ones (`docs/plans.md`).

## For the coordinator

A new table or item kind changes the `internal/store` schema, so it needs your review. Record the user's
decision as an Accepted ADR.
