# T85a: Online book hosting and Google or Apple sign-in (research and plan)

Brief, 12 December 2026. Research only: no app code.

The user asked:

> look at offering online book hosting. I'd like Bookfusion, Google Drive, Apple, or self-hosted. I'd like to use google/apple login credentials to authenticate. Calibre has a sync plugin for bookfusion that you can look at which should allow for two-way book syncing.

Glossa already has a BookFusion plugin (T68). It is built in at `internal/plugin/builtin/bookfusion/`, and the facts it relies on are in `docs/sources/bookfusion-api.md`. Read both, and read `docs/tasks/followups.md` (BookFusion plugin section) for what it does not do yet. Also read:

- ADR 0013, 0015 and the sync ADRs in `docs/adr/` for how sync and encryption work today;
- the plugin permissions ADR;
- the folder-sync plugin.

## Questions to answer, with sources

1. **BookFusion two-way book sync.**
   - What would Glossa need to upload books to BookFusion, not only download them?
   - What about two-way sync of reading position and highlights?
   - Look at Calibre's BookFusion plugin **only to learn which BookFusion API calls exist**: endpoints, fields, upload steps and limits. Calibre plugins are GPL, and BookFusion's KOReader plugin is AGPL. **Copy no code, structure or wording**, and record only facts about the service, as `bookfusion-api.md` does. Never use another app's client id. Record where each fact came from, and the plugin's licence.
   - Note whether BookFusion has published official API docs since 9 December 2026.
2. **Google Drive.**
   - Storing the person's books in their own Drive:
     - the narrowest scope that works (`drive.file` compared with `drive.appdata`, and what each lets Glossa see);
     - OAuth for a desktop app: loopback redirect with PKCE, and where the client secret lives;
     - Google's app verification and security assessment rules for each scope, and their cost;
     - quotas.
   - How do other open-source desktop apps ship a Google client id?
3. **Apple.**
   - Is there any supported way for a Windows or Linux desktop app to read and write iCloud Drive? (CloudKit Web Services, iCloud for Windows' local folder.)
   - What does Sign in with Apple need: a paid Apple Developer Program membership (cost), a services id, a web redirect?
   - Can a desktop app without a web server use it? Be concrete about what is and is not possible.
4. **Self-hosted.** Compare these, for a person who runs their own server:
   - WebDAV, for example Nextcloud;
   - OPDS catalogues (Calibre content server, Calibre-Web, Kavita, Komga);
   - Calibre-Web's and Kavita's own APIs;
   - an S3-compatible bucket.

   For each: how sign-in works, whether two-way sync of files, positions and highlights is possible, and licences, if Glossa would talk to them through an existing library.
5. **"Sign in with Google or Apple".** This means using the person's Google or Apple login to authenticate.
   - With Google Drive the Google login is the authentication itself.
   - For BookFusion: does it offer Google or Apple sign-in in its device-code flow?
   - For a self-hosted server: OIDC through Google is possible if the server supports it.
   - Should Glossa run **its own** book-hosting service with Google or Apple sign-in? Set out what that would take:
     - a server and its running cost;
     - storage;
     - copyright and DMCA handling for books people upload;
     - privacy;
     - how it fits Glossa's local-first, end-to-end encrypted sync (ADR 0013).

     Recommend for or against, with reasons.
6. **Fit with Glossa.** Glossa already has these pieces:
   - plugins with permissions and secrets in the system keychain;
   - built-in plugins;
   - the sync transport plugins (folder sync);
   - books in the library.

   Say whether each option fits best as:
   - a book source (import and download);
   - a two-way book sync;
   - a sync transport for Glossa's own encrypted library sync, for example Google Drive as a place for the encrypted sync folder.

## What to deliver

- `docs/sources/online-book-hosting.md` with the findings, URLs and costs, plus a comparison table: option, sign-in, two-way, cost to the user, cost to the project, privacy, effort, risks.
- A recommended plan: which options to build first, as numbered tasks (T85b and onward), with the files likely touched and any ADR needed. Mark any choice the user must make, for example paying Apple $99 a year, or registering a Google OAuth client under their name.
- No app code changes. Commit only the new doc, plus follow-up lines if needed.

## Rules

- Read public pages and docs only. Don't sign in anywhere, create no accounts or keys, and don't contact BookFusion, Google or Apple.
- Copy no GPL or AGPL code.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push, never stash, don't switch branches, and keep LF line endings.
