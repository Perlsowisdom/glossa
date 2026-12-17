# 0027: AGPL-3.0-only, with Apache-2.0 plugin parts and a required CLA

Status: Accepted, 17 December 2026 (T114). Replaces ADR 0003 for Glossa's own licence; ADR 0003's rule that dependencies must be permissive stays.

## Decision

The user's decision, in their words: "I want plugins to be under Apache, but otherwise AGPL sounds great with the contributor agreement required."

- Glossa is licensed **AGPL-3.0-only**, copyright (C) 2026 Jesse Perl.
- A short **plugin exception** (`LICENSE-EXCEPTION.md`, an additional permission under AGPL section 7) says a plugin that talks to Glossa only through the documented plugin interface (`docs/plugins.md`, `docs/glossa.d.ts` and the plugin runtime they describe) is not a work based on Glossa. Its author may license it as they like. The exception covers that interface only and does not allow copying Glossa's own code into a plugin.
- These parts stay **Apache-2.0**, so plugin authors can copy them freely: `plugins/` (the built-in plugins and their build script), their built output in `internal/plugin/builtin/`, `docs/glossa.d.ts`, and the example plugins in `internal/assistant/authoring/`. `NOTICE` lists them.
- A **Contributor License Agreement** (`CLA.md`, adapted from the Apache ICLA) is required. A GitHub Action (CLA Assistant Lite, `.github/workflows/cla.yml`) asks each contributor to sign by commenting on their pull request, and keeps the signatures in `signatures/cla.json` on the `cla-signatures` branch, using only `GITHUB_TOKEN`.

## Reasons

- Keep Glossa open source, and stop closed products from absorbing its code: the AGPL requires anyone who distributes a modified Glossa, or runs one as a network service, to share their source under the same licence.
- Plugins are where other people's work meets Glossa. Letting them use any licence, and giving them Apache-2.0 examples to copy, keeps that door open.
- The CLA lets the owner relicense later or offer other terms (for example to a person who needs a different licence) without chasing every contributor. Contributors keep their copyright. It is needed now, before outside contributions arrive: every commit so far was made under the owner's own identity, so no other contributor has to agree to the change.

## Earlier releases

Versions 0.4.0-alpha to 0.12.0-alpha were released under MIT OR Apache-2.0 and stay available under those terms. The new licence applies from the next release.

## Consequences

- AGPL section 13 (the network clause) applies to anyone who runs a modified Glossa for others over a network, including Glossa's local API if it were exposed as a service. Using Glossa on one's own computer is unaffected.
- The Mac App Store is not used: its terms do not fit the AGPL. Glossa goes out by the installers, the disk image, the Linux packages and the Microsoft Store as before; the Microsoft Store listing says AGPL-3.0-only with the plugin exception.
- Plugin authors are free: they can license their plugins as they like, and can copy the Apache-2.0 parts.
- Dependencies must still be permissive. All current bundled dependencies are MIT, BSD, ISC, Apache-2.0 or MPL-2.0, which are compatible with the AGPL (listed in `THIRD-PARTY-NOTICES.md`).
- Installers and packages ship `LICENSE`, `LICENSE-EXCEPTION.md`, `NOTICE`, `THIRD-PARTY-NOTICES.md` and the Apache-2.0 text.
- A pull request cannot be merged until its author has signed the CLA (the owner and the two bots are allowlisted).
