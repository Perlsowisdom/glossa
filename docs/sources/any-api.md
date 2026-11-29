# The Any app's own API

Source of the Any plugin (`plugins/any`, built in to Glossa; it replaced `internal/connect/any`). Written from the OpenAPI 3.1 description the Any app publishes about itself
("Any API 1.0", at `GET /v1/openapi.json`), which the user supplied as a file. The file itself is not kept in this
repository (its licence is not known); this is a short summary, in our own words, of the parts Glossa uses. Glossa
never contacts the real Any app in tests or while developing: tests use fakes on loopback ports shaped from this.

## Basics

- Base path `/v1`. The description names port 2046; the user's app listens on **31310**, and Glossa also tries 31009
  and any address typed in Settings (loopback only).
- No security scheme is declared: the local API checks no one yet. Errors come back as `{"error": {"code",
  "message", "details"}}`.
- Object ids in a path may be full or shortened; Glossa always uses the full id Any returned.

## What Glossa calls

| Call | Used for |
| --- | --- |
| `GET /spaces` | `{"spaces": [{id, name, type, spaceType, status, ...}]}`. No paging; deleted spaces are left out unless asked. Also the probe that finds Any: Glossa accepts an answer only if it has a `spaces` array. |
| `GET /health` | `{status, version, account, ...}`. Glossa keeps only `account`, to notice a different account since pairing. |
| `GET /spaces/{space}/types` | `{"types": [{id, name, description, xKey, builtIn}]}`. The page type is the one whose `xKey` is `page`, else the one named Page; remembered per space for the session. |
| `POST /spaces/{space}/objects/query` | Body `{filter, sort, limit, offset, includeTotal, projection}`; answer `{records, total, hasNext}`. Glossa filters by `any.type` and sorts newest change first (`-modifiedAt`); if the app refuses the sort it asks again without and sorts itself. |
| `POST /spaces/{space}/search` | Body `{query (required), limit (max 100), mode, filter}`; answer `{hits: [{objectId, data, ...}]}`. A page can come back more than once (one hit per chunk); Glossa lists it once, then reads its row. |
| `GET /spaces/{space}/objects/{id}` | `{objectId, record}`; 404 `object.not_found`, 410 `object.deleted`. |
| `GET /spaces/{space}/objects/{id}/editor/editor_blocks/markdown` | `{content, version}`: the page text. |
| `PUT` the same address | Body `{content, ifVersion}`, diff-based; 409 `markdown.conflict` when the version is stale (Glossa says "That page changed in Any since Glossa read it. Try again."). |
| `POST /spaces/{space}/objects` | Body `{type, initialProperties, collections}`; answer `{objectId}`. The name goes in `initialProperties` under owner `any`: `{"any": {"name": ...}}`; a top-level name is rejected. A type's values go in the same object, under the type's id, keyed by property id (below). |
| `GET /spaces/{space}/types/{typeId}/properties` | `{"properties": [PropertyDef]}`: what a type declares. Read-only for Glossa. |
| `POST /spaces/{space}/properties/{objectId}/type/{typeId}` | Sets the type of an existing page; its text stays. Answer is a `ModifyResult`. |
| `POST /spaces/{space}/properties/{objectId}/set/{owner}` | Body `{patch: {propId: value, ...}}`; sets values of a type (the owner) on a page; the description says writes route themselves by the property's declared scope. Answer is a `ModifyResult`. |

## Records

A record is keyed by owner, then property: the built-in values are under `any` (`any.name`, `any.type`,
`any.collections`). Glossa reads both the nested form and the dotted key.

Checked against the real Any app on 28 November 2026 (field names only, with the user's permission):
- Plain documents have `any.type` = `"page"`. That id is not in the `GET …/types` list, which holds `any`,
  `spaceIndex`, `type`, `collection` and the space's own types, so Glossa falls back to `"page"`.
- A page in the bin carries a top-level `bin` value (`{movedAt, movedBy}`). Deleted objects are purged (a get
  answers 410). Glossa treats both as not there, and still accepts `bin` among `any.collections`.
- Times are written as `{"$date": "…"}`. The last change is the top-level `modifiedAt`.
- The query takes the sort `-modifiedAt`, and `GET /v1/health` has `account`.

## Types, properties and their values (T49)

A page has one type. A type (the app's word is *type*; Glossa says *supertag*) declares properties, and a page of that type
has a value for each property it fills. Checked against the description only (Glossa never contacts the real app to check):

- **Types.** `GET /spaces/{space}/types` answers `{types: [{id, name, description, xKey, builtIn, hidden, layout, meta}]}`.
  Hidden types are left out unless `includeHidden` is asked for. The list holds the app's own types (`any`, `spaceIndex`,
  `type`, `collection`, and what the real app adds) and the space's own. Glossa offers "Plain page" (the type whose `xKey` is
  `page`, else the one named Page, else the id `page`) first, then the space's own types that are not built in and not one of the
  four system types.
- **Properties of a type.** `GET /spaces/{space}/types/{typeId}/properties` answers `{properties: [PropertyDef]}`. A
  `PropertyDef` has `id` (the content-addressed id that values are keyed by), `name`, `kind`, `scope` (synced, derived, account
  or local), `xKey`, `xFormat`, `required`, `description` and `meta`, and for a list `items` (the definition of one item) or
  for an object `properties`.
- **Kinds.** `kind` is a string. The description names `string`, `number`, `boolean` and `datetime` for scalar fields, and
  shows `items` and `properties` for lists and objects. `xFormat` is the descriptor beyond the kind: a semantic slug, icon, ordering
  key, the **option set**, relation targets and per-format config; the shape of an option is not given. How Glossa reads them:
  - `string` with no options is **text**; `string` with `xFormat.options` is a **single choice**.
  - `datetime` is a **date**; `number` is a **number**.
  - a list whose items are `string` is **tags** (with `options` on the list or on its items: a **multi-choice**; without: free text).
  - `boolean`, objects, lists of anything but text, and anything with `xFormat.relation` or `links` (a link to other pages) are
    **left out**: Glossa can't fill them safely, and never offers them.
  - An option is read as a string, or as an object with `name` (or `label`, `value`) and an `id` (or `value`); Glossa sends the
    `id` when there is one, else the name, and matches Glossa's tags to options by name, ignoring case.
- **Value shapes** (what Glossa sends): text and a single choice as a string; a number as a JSON number; a date as
  `{"$date": "<ISO 8601>"}`, the shape the app writes times in when it reads them back (checked on 28 November 2026, field names
  only); tags as a list of strings. These are what the description and the real rows show; the description does not state the
  write shape of a date, so if Any refuses one the refusal is shown (below).
- **Where values go.** On a new page, `initialProperties` is `{"any": {"name": …}, "<typeId>": {"<propId>": value, …}}`. On
  an existing page, `set/<typeId>` with `{patch: {"<propId>": value}}`. A page's record has them under the same owner and id.
- **Never created.** Glossa never makes a type, a property or an option. It only fills properties that exist, with options that
  exist, and never calls an address under `/types` or `/collections` that writes (add, patch or delete a definition), nor any part,
  dataset or index address. A test fails if any request is made to one.
- **Rejections.** A write answers a `ModifyResult`: `{changeId, recordIds, rejections: [{opIndex, reason, recordId,
  recordIndex}], versionId}`. A `200` can still carry `rejections`, so every write is read for them, and each is shown in plain words
  ("Any didn’t accept Passages: …"); the page's text is still sent.
- **The title.** The page's name is `any.name`. By the description, `set/{owner}` takes a "type or collection ID (the owner)", `any`
  is a type in the list, and `name` is a property under `any` (it is how a new page is named). Glossa therefore sends a rename as
  `set/any` with `{patch: {name}}`, which writes a value on the page and not a definition. The description does not confirm that
  the real app accepts it, so a refusal (a rejection, or an error) is shown ("Any didn’t accept the new title") and does not stop the
  text from being sent.

## Not used, on purpose

- **Creating schema.** Glossa never makes a type, property or option to hold the passages or anything else. It fills the
  properties a type already has, when the person maps them (see above); with nothing mapped it sends only the title and the text.
- **`POST /auth`, `DELETE /auth`, `/shutdown`, access control, invites, deletes, and every other account or space
  management address.** Glossa never calls them; a test fails if the plugin or its fake sees such a request, and another reads the plugin's source for them.
