# 0031: Templates are the person's own, and are shared as files

Status: Accepted (the user's decision, 24 December 2026).

## Context

The user's bug list asks for note and sermon templates. On 24 December 2026 they said:

> I want a system that anyone can add templates into, I don't want my templates set for everyone else.

> Eventually, reading plans, and templates should be incorporated into the plugin store.

> *community added reading plans and templates

## Decision

- Glossa ships no templates. Each person makes their own from any sermon or note, or from a blank one.
- A template is shared as a `.glossa-template` file: JSON with `format`, `version`, `kind`, `name` and `body`, without pictures.
  Importing one always adds a new template.
- Each template is one row of `settings` (`template.<id>`), so it is in the history, backups and sync with no schema change.

## Later

Community-added templates and reading plans in the plugin store (ADR 0017) are a separate step. It needs its own record,
including what licence a shared template or plan carries. The store can carry the file above.
