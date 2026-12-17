# T114: Relicense Glossa under AGPL-3.0, with Apache-2.0 plugin parts and a required CLA

## Why

The user wants Glossa to stay open source, but doesn't want closed products to absorb its code. Their words: "I want plugins to be under Apache, but otherwise AGPL sounds great with the contributor agreement required."

Every commit so far was made under the user's own GitHub identity (Perlsowisdom / Jesse Perl, same noreply address). So no other contributor has to agree.

## What changes

### 1. The app is AGPL-3.0-only (this repo)

- Remove `LICENSE-MIT` and `LICENSE-APACHE`. Add `LICENSE` with the full, unmodified AGPL-3.0 text.
  - Use the copy in Go's module cache or node_modules if one is there.
  - Otherwise use the text from gnu.org: `https://www.gnu.org/licenses/agpl-3.0.txt`. This one download is allowed.
- Add `LICENSE-EXCEPTION.md`: an additional permission under AGPL section 7. It says:
  - a plugin that talks to Glossa only through the documented plugin API (`docs/plugins.md`, `docs/glossa.d.ts` and the plugin runtime they describe) is not a work based on Glossa, and its author may license it however they like;
  - the exception covers only that interface, and doesn't permit copying Glossa's own code into a plugin.
- Keep it short and plain, in the style of the GCC Runtime Library Exception or Classpath exception wording. Don't claim it's legal advice.
- Copyright line: `Copyright (C) 2026 Jesse Perl`.

### 2. Apache-2.0 parts

These stay Apache-2.0, so plugin authors can copy them freely:

- `plugins/` (all built-in plugins and their build script). Add a `plugins/LICENSE` with the Apache-2.0 text. Set `"license": "Apache-2.0"` in `plugins/package.json`, and set the licence field in each `plugin.json` that has one.
- `docs/glossa.d.ts`. Add an SPDX header: `// SPDX-License-Identifier: Apache-2.0`.
- Any plugin template or SDK files you find (search for templates and examples). Give each an SPDX header or a folder LICENSE.

Add a top-level `NOTICE`: Glossa is AGPL-3.0-only, with the plugin exception; then the list of Apache-2.0 paths, and where third-party notices are.

### 3. Contributor agreement (CLA), required

- Add `CLA.md`, an Individual Contributor License Agreement adapted from the Apache ICLA.
  - The contributor keeps their copyright.
  - They give the project owner (Jesse Perl) a perpetual, worldwide, royalty-free, irrevocable licence to use, change and relicense their contributions under any licence, open or not, plus the Apache-style patent grant.
  - They state the work is their own.
  - Keep it readable.
- Add `.github/workflows/cla.yml` using CLA Assistant Lite (`contributor-assistant/github-action`, pin a released version tag).
  - Trigger on `pull_request_target` (opened, synchronize, closed) and on `issue_comment` (created).
  - Never check out or run the pull request's code in this workflow.
  - Permissions: only `contents: write`, `pull-requests: write`, `actions: write`, `statuses: write`.
  - Store signatures in this same repo, in `signatures/cla.json` on a separate branch (for example `cla-signatures`), so no personal access token is needed.
  - Use only `GITHUB_TOKEN`, no other secrets.
  - Allowlist `Perlsowisdom`, `dependabot[bot]` and `github-actions[bot]`.
  - Use a standard runner (`ubuntu-latest`), with nothing that costs money.
- Rewrite the licence section of `CONTRIBUTING.md`:
  - the AGPL licence and the plugin exception;
  - which parts are Apache-2.0;
  - that the CLA is required and how to sign it (by commenting on the pull request).
- Keep the existing dependency rule: dependencies must stay permissive, with no GPL, LGPL or AGPL dependencies.

### 4. Everywhere the licence is shown

Find every place with `grep -rni "MIT\|Apache\|licen"` outside node_modules and fix each one:

- `README.md`: the licence section and any badge. Say AGPL-3.0-only with the plugin exception, and name the Apache-2.0 parts. Add a sentence: "Versions 0.4.0-alpha to 0.12.0-alpha were released under MIT OR Apache-2.0 and stay available under those terms. The new licence applies from the next release."
- About screen in the frontend: find where it shows the licence.
- Windows installer `build/windows/installer/glossa.nsi`:
  - set `LegalCopyright`;
  - install `LICENSE` (and `LICENSE-EXCEPTION.md`) instead of LICENSE-MIT/-APACHE;
  - update the uninstall deletes;
  - if there's a licence page, use `LICENSE`.
- `.github/workflows/release.yml` line ~158 lists 'LICENSE-MIT' and 'LICENSE-APACHE'. Change it to the new files, and check every other place in release.yml that copies or packages licence files: msix, dmg, deb, tar.gz.
- `build/linux/copyright` (Debian machine-readable format: `License: AGPL-3.0-only`, plus a stanza for `plugins/*` under Apache-2.0).
- `build/msix/AppxManifest.xml.template`, `build/darwin/Info.plist.template` (`NSHumanReadableCopyright`), `.desktop` if relevant.
- `frontend/package.json` `license` → `AGPL-3.0-only`. Use `npm install --package-lock-only` only if the lockfile records it; otherwise leave the lockfile alone.
- `docs/store/listing.md` line 42, and any other docs that state the licence. Old ADRs are history, so leave them.
- Third-party notices: if a notices file exists, keep it current. If not, add `THIRD-PARTY-NOTICES.md`, generated from `go.mod` (look up each module's LICENSE in the Go module cache with `go env GOMODCACHE`) and from frontend production dependencies (`node_modules/*/package.json`). Ship it where LICENSE ships.

### 5. Dependency check

List every bundled dependency (Go modules that end up in the binary, and frontend production dependencies bundled into `frontend/dist`) with its licence. Confirm each one is compatible with AGPL-3.0: MIT, BSD, ISC, Apache-2.0, MPL-2.0, zlib, Unlicense, 0BSD, CC0 and BlueOak are fine. Report any that aren't, or are unclear, in your final message. Don't remove anything.

### 6. ADR

Add `docs/adr/0027-licence-agpl.md`, **Status: Accepted (17 December 2026)**, quoting the user's decision ("I want plugins to be under Apache, but otherwise AGPL sounds great with the contributor agreement required.") and recording:

- the decision and the reasons (keep it open, stop closed products absorbing it);
- the plugin exception;
- the Apache-2.0 parts;
- the CLA and why it's needed (so the owner can relicense later or offer other terms);
- that earlier releases stay under MIT/Apache;
- the consequences: AGPL section 13 network clause; Mac App Store not used; plugin authors free.

Add it to `docs/adr/README.md`.

## Not in this task

- The `glossa-plugins` store repo. The coordinator handles it separately.
- Releasing.
- Changing what dependencies are allowed.

## Checks

- `gofmt -l`, `go vet ./...`, and `go build ./...`.
- `npx tsc --noEmit` in frontend.
- vitest only for any test file you touch (a test that checks licence text, if there is one).
- No e2e.
- Run `node scripts`-level checks only if you changed the plugin build.
- `actionlint` isn't installed. Check the YAML parses: `node -e "require('yaml')"` if it's available, or check it by eye.

## Rules

- Work only in this worktree, on branch t114.
- Commit with the trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`.
- Don't push, and don't commit `frontend/dist`.
- No other network use beyond the one AGPL/Apache text download, if needed (the Apache-2.0 text is already in `LICENSE-APACHE`; move it to `plugins/LICENSE`).
