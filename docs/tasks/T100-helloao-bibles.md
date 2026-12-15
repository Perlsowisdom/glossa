# T100: Bibles from the Free Use Bible API (bible.helloao.org)

Brief, 14 December 2026. Medium. From the user's bug list (14 December), "possible bible sources": https://bible.helloao.org/docs/

Facts checked on 14 December 2026 (from its docs): run by AO Lab (a nonprofit); the API code is MIT; no key, no sign-up, no
published usage limit; 1,518 translations as JSON with headings, poetry, line breaks and footnotes; each translation keeps its own
licence (124 public domain, 481 "viable" such as CC BY and CC BY-SA, 913 "restricted" such as CC BY-ND and CC BY-NC-ND). Bulk
downloads exist (api.zip 1.5 GB, bible.db 11 GB SQLite), but this task uses the per-translation JSON.

## What to build

1. A third catalogue in Get Bibles, beside CrossWire and eBible.org (`internal/bible/repos/catalogue.go`, `get.go`, `licence.go`,
   `service.go`): "Free Use Bible API". It lists translations from the API's translation list (name, language, licence), and
   installs one by downloading its books' JSON into Glossa's own Bible format, with footnotes and headings where Glossa supports them.
2. Licences: map each translation's licence onto Glossa's licence model the same way eBible.org's are mapped (read
   `licence.go`). Public domain and CC BY / CC BY-SA: installable with their terms recorded and attribution shown where the app
   shows a Bible's licence. ND and NC licences: follow exactly what the code already does for those licences from other sources;
   if a licence can't be mapped, do not offer the translation. Never weaken the licence gate.
3. Be a polite client: one download at a time, a clear User-Agent naming Glossa (no personal details), retry with back-off, and the
   source's own name and link shown on the Bible's info page.
4. `docs/privacy.md`: add what this source receives (which files are fetched; no account).

## Tests and rules

- No real network in tests: use a local test server with a small fake translation list and two short fake books (one public
  domain, one CC BY-ND). Test listing, install, footnotes, licence mapping and a failed download midway (nothing half-installed).
- `gofmt`, `go vet`, `go test ./internal/bible/...` and other packages you touch; tsc and touched vitest files if the frontend
  changes.
- Permissive licences only for any code you add; copy no code from other Bible apps. Keep LF line endings. Don't edit
  `docs/tasks/followups.md`.

Done when a translation can be found and installed from this source with its licence handled as above, targeted tests pass and
the work is committed on the branch.
