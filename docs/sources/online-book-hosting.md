# Online book hosting and Google or Apple sign-in (research for T85a)

Read on 12 December 2026, public pages only. No account was made, no one was contacted, nothing was signed in to. Facts are
marked **confirmed** when read on the named page, and **unconfirmed** when they come from a search snippet, a forum post, a page
whose text did not load fully, or general knowledge. Nothing here was copied from GPL or AGPL code: the BookFusion plugins were
read only for which calls the service has, and what is recorded is facts about the service.

## Short answer

- **Google Drive and iCloud Drive already work today** as a place for Glossa's encrypted sync folder, through the desktop
  programs Google and Apple ship (a local folder), using the existing folder-sync plugin. No sign-in code, no app
  verification, no cost. This is the cheapest way to say "yes" to the user's request, and it needs only a guide and a few
  checks (T85b).
- **Signing in to Glossa with Google or Apple is not needed for any of this**, and for Apple it is not even possible without a
  web server and $99 a year. Google's login only makes sense where Glossa itself talks to Google Drive's API (a later,
  optional task).
- **BookFusion**: Glossa can already download books and sync highlights and positions both ways (T68). Uploading books is
  possible only through BookFusion's Calibre API, which uses a per-person API key and is not published for other apps. The
  proper route is to ask BookFusion, whose planned developer portal (announced for 2026) would cover it.
- **Self-hosted** is the best fit for "book hosting": OPDS (Calibre content server, Calibre-Web, Kavita, Komga) to fetch
  books, and WebDAV (Nextcloud) or an S3 bucket for encrypted sync. All need two small host additions first (T85c).
- **Glossa should not run its own book-hosting service.** See "Should Glossa run its own hosting?".

## 1. BookFusion

### What exists

BookFusion has **two separate API surfaces**, and neither has official public docs.

| | User API (what Glossa's plugin uses) | Calibre API (what the Calibre plugin uses) |
| --- | --- | --- |
| Base | `https://www.bookfusion.com/api/user/...` | `https://www.bookfusion.com/calibre-api/v1` (default value in the plugin's settings code) |
| Sign-in | OAuth device code, `client_id` required | API key, sent as HTTP Basic auth username with an empty password. The person copies the key from Integrations, Calibre in their account (confirmed on docs.bookfusion.com) |
| Does | List, download, highlights, reading position, reading time | Upload books, update metadata and covers, read the file size limit |
| Source | `docs/sources/bookfusion-api.md` (KOReader plugin, AGPL-3.0, facts only) | Calibre plugin, GPL-3.0 (<https://github.com/BookFusion/calibre-plugin>; LICENSE file read: GPL version 3, 29 June 2007). Facts only |

### Calibre API: the upload calls (facts about the service)

Read from the plugin's source files `api.py`, `check_worker.py`, `upload_worker.py`, `upload_manager.py`, `book_format.py` and
`config.py` on 12 December 2026 (confirmed, but extracted by a summariser, so exact spellings should be re-checked before use).

- `GET /limits` returns JSON with `filesize`, the largest file allowed for this account, in bytes.
- Looking a book up: `GET /uploads/{id}` by BookFusion id; `GET /uploads?isbn=...` (a list); `GET /uploads/{digest}` by file
  digest. A 404 means "not there yet". The reply includes the record `id` and a `calibre_metadata_digest`; if that digest
  matches the book's metadata and the client is not forcing a re-upload, the client skips the book.
- Uploading is three steps:
  1. `POST /uploads/init` with form fields `filename` and `digest`. The reply holds a target `url` and a set of `params`.
  2. A multipart `POST` of the file to that `url`, with every returned param and a `file` part. (The target looks like a
     direct-to-storage upload; the host was not recorded. Unconfirmed.)
  3. `POST /uploads/finalize` with `key` (from the params), `digest` and the metadata fields. The reply holds the book `id`.
- Updating: `PUT /uploads/{id}` with metadata, and the file too when a re-upload is forced.
- Metadata field names: `calibre_metadata_digest`, `title`, `summary`, `language`, `isbn`, `issued_on`,
  `series[][title]`, `series[][index]`, `author_list[]`, `tag_list[]`, `bookshelves[]`, `cover`.
- The file digest is SHA-256 over the file's size and contents (the exact byte layout was not captured; unconfirmed).
- Errors: 422 on init, upload or update carries a JSON `error` text; an authentication failure means a bad API key; network
  failures are retried three times by the plugin.
- Formats the plugin may send (28): AZW, AZW3, AZW4, CBZ, CBR, CBC, CHM, DJVU, DOCX, EPUB, FB2, FBZ, HTML, HTMLZ, LIT, LRF, MOBI,
  ODT, PDF, PRC, PDB, PML, RB, RTF, SNB, TCR, TXT, TXTZ. Whether BookFusion accepts all of them is not stated.
- BookFusion's own docs call the Calibre sync **one-way, Calibre to BookFusion**, with two-way and automatic shelf
  assignment listed as future plans (<https://docs.bookfusion.com/docs/Calibre/calibre-plugin>, confirmed). The Calibre
  overview page also lists "Two-way progress sync" (reading position, through BookFusion's apps, not back into Calibre)
  (<https://docs.bookfusion.com/docs/Calibre/>, confirmed).

### Other BookFusion facts

- **Official API docs since 9 December 2026: none found.** docs.bookfusion.com has Calibre, KOReader, reading, smart shelves and
  TTS sections, and no API reference (confirmed by reading its pages and a site-limited search; a page's navigation menu did
  not load for the fetcher, so a hidden section cannot be ruled out). BookFusion's 2 January 2026 blog post says a
  **developer portal and developer APIs** are planned for 2026, so third parties can register apps and request permissions, with no
  date (<https://www.blog.bookfusion.com/bookfusion-web-2025-wrap-up-faster-pdfs-better-highlights-and-a-big-2026-roadmap/>,
  confirmed). That portal is where Glossa's own client id should come from.
- BookFusion's Obsidian plugin (GPL-3.0 per the organisation's repository list; a third surface using `/obsidian-api/sync`
  with an `X-Token` header and `API-Version: 1`) was seen only in a search snippet: unconfirmed, and not needed.
- **Plans and limits** (<https://www.bookfusion.com/pricing>, confirmed, early-adopter prices): Free $0, 10 books, 50 MB a file,
  3 devices; Casual $1.99 a month or $18.99 a year, 5 GB, 100 MB a file; Advanced $4.99 or $47.99, 20 GB, 1 GB a file;
  Power $9.99 or $95.99, 100 GB, 4 GB a file. The free plan lists Calibre sync and KOReader access. The page mentions no API.
- **Linking a device** (KOReader): a short one-time code is shown in the app and typed at
  `https://www.bookfusion.com/device` after signing in to BookFusion on the web; the code expires within seconds; free
  accounts allow 3 devices (<https://docs.bookfusion.com/docs/KOReader/koreader-link-device>, confirmed via search result text).
- **Google or Apple sign-in at BookFusion**: no official page found saying BookFusion has either. A forum thread says
  school accounts can use a "Sign in with Google" option, and one App Store review says Apple sign-in does not work; both
  unconfirmed. Whatever the account uses, the device-code flow signs the person in on BookFusion's own page, so if BookFusion
  offers Google there, it works there; Glossa never sees it and needs no code for it.
- KOReader sync as BookFusion describes it: position and highlights both ways; bookmarks do not sync; opening one book on two
  devices can make the position jump (<https://docs.bookfusion.com/docs/KOReader/koreader-sync>, confirmed).

### What Glossa would need

1. **Upload books (Glossa to BookFusion).**
   - Via the Calibre API: an API key field (kept in the keychain, permission `secret`), the five calls above, and a host
     feature the plugin runtime lacks: **sending a file handle as a multipart body** (`glossa.net.download` returns a handle, but
     `glossa.net.fetch` carries text bodies of 5 MB at most and ADR 0017 says handles cannot be uploaded yet). The upload target
     host (unconfirmed, probably cloud storage) would also need to be declared as `net:<host>`.
   - **Risk:** that API is made for Calibre, and its terms of use do not mention other clients. Using it without BookFusion's
     agreement is the same kind of thing as posing as KOReader, which `bookfusion-api.md` rules out. Ask first.
   - Via a developer portal, once it exists: expect OAuth with Glossa's own client id and upload scopes. Unknown.
2. **Reading position and highlights both ways:** already built (T68a, T68b). Remaining items are in `docs/tasks/followups.md`:
   Glossa's client id from BookFusion, the download host, and several assumed field shapes.
3. **Matching books**: today by title, picked by the person. The Calibre upload call records the BookFusion id, so an upload
   would link the book at once.

## 2. Google Drive

### Scopes (<https://developers.google.com/workspace/drive/api/guides/api-specific-auth>, confirmed)

| Scope | Class | Lets Glossa see |
| --- | --- | --- |
| `drive.file` | Non-sensitive | Files Glossa created, and files the person picks for Glossa (Picker or an app file picker) |
| `drive.appdata` | Non-sensitive | A hidden folder only Glossa can see; the person cannot see or open it in Drive |
| `drive.readonly`, `drive`, `drive.metadata` | Restricted | The whole Drive; allowed only for backup and sync, productivity and education, or reporting and security apps |

- **Narrowest that works: `drive.file`.** Glossa makes a "Glossa" folder and puts encrypted sync files (and, as a book store,
  plain book files) in it; the person sees them in Drive and can share or open them. `drive.appdata` suits the encrypted sync
  folder only (hidden, so safe from tidying, but the person cannot inspect or back it up through Drive).
- **Limit of `drive.file` as a book source:** books the person already has in Drive are invisible to Glossa unless they pick them
  (Picker is a web widget; showing it from a desktop app needs a local web page and a developer key; unconfirmed in detail).
  rclone's docs add that access is tied to the client id, so changing the client id loses sight of earlier files
  (<https://rclone.org/drive/>, confirmed).
- Browsing the whole Drive for books needs `drive.readonly` (restricted). See "Verification".

### OAuth for a desktop app (<https://developers.google.com/identity/protocols/oauth2/native-app>, confirmed)

- Use a **loopback redirect** (`http://127.0.0.1:<random port>`) with **PKCE (S256)**. Out-of-band copy and paste and custom URI
  schemes no longer work. Loopback remains recommended for desktop (it is deprecated only for Android, iOS and Chrome apps).
- **The client secret is not secret** for desktop apps ("public clients"); Google marks it optional in token calls, and PKCE
  protects the exchange. Shipping client id (and the secret, if one is issued) in source is allowed in principle.
- Refresh tokens: kept until revoked; unused for six months they die; 100 per account per client id; in **Testing** status
  they last **7 days** (<https://developers.google.com/identity/protocols/oauth2#expiration>, confirmed). So a client left in Testing is
  useless for real people; it must be published.

### Verification and cost

- Publishing an External app with only non-sensitive scopes: full app verification is **not mandatory**, but brand verification
  is needed to show a name and logo (<https://support.google.com/cloud/answer/13463073>, confirmed). Brand verification needs a
  verified domain (Search Console, top private domain), a public home page about the app, and a privacy policy on the same
  domain that says how Google data is used; automated review takes minutes, manual 2 to 3 business days; no fee mentioned
  (<https://developers.google.com/identity/protocols/oauth2/production-readiness/brand-verification>, confirmed).
  A `github.io` address probably cannot be verified as a domain the project owns (unconfirmed). **Decision for the user:
  does Glossa have, or will it buy, a domain?**
- Without verification, the consent screen shows an "unverified app" warning, and sensitive or restricted scopes cap an
  unverified app at 100 new users (<https://support.google.com/cloud/answer/7454865>, confirmed). Personal use "with fewer than 100
  users" is how rclone describes bring-your-own clients.
- **Restricted scopes** (`drive`, `drive.readonly`) need restricted-scope verification (weeks), and a **security assessment (CASA)
  every 12 months** when the app can reach data "through a third-party server". Google does not publish the cost; the
  assessors' prices in blog posts conflict ($540 to $4,500 per app for the lower tiers; unconfirmed). Glossa keeps data
  on the person's computer, which may avoid the assessment, but Google's page does not say that outright and needs
  confirming with Google before relying on it
  (<https://developers.google.com/identity/protocols/oauth2/production-readiness/restricted-scope-verification>, confirmed text).
- Exemptions on that page: personal use by you and a few people you know; development and testing not offered to all Google
  Account users.

### Quotas (<https://developers.google.com/workspace/drive/api/guides/limits>, confirmed)

1,000,000 units a minute per project and 325,000 per user per project; reads cost 5 units, list 100, edit 50, download 200; 750 GB
uploaded per user per day; files up to 5 TB; free on the Standard tier. A scaled tier starts charging on 1 April 2027 above
millions of requests a day, far beyond a note app. Per-user cost for Glossa: none, beyond the person's own Drive storage
(15 GB shared free, from general knowledge; unconfirmed).

### How other open-source desktop apps ship a Google client id

- **rclone** (MIT) shipped a shared client id; its docs now say it will stop working during 2026 and tell people to make their
  own; Google's per-client rate limit is shared by all users of the shared id (<https://rclone.org/drive/>, confirmed).
- **Obsidian community sync plugins** and **a Joplin plugin** found in searches make each person create their own Google Cloud
  project and paste a client id and secret (search snippets, unconfirmed). Cyberduck documents a custom client id as an
  option (snippet, unconfirmed).
- Pattern: nobody in the search results shipped a small verified shared client; the sustainable options are
  **bring your own client** (no cost, awkward for most people) or **one verified client the project owns** (needs a domain,
  a privacy policy page, and keeping up with Google's rules).

## 3. Apple

- **iCloud Drive from Windows or Linux with an API: no supported way.** CloudKit Web Services needs a CloudKit container that
  belongs to a developer account, an API token for it, and a per-person web sign-in with their Apple ID; the token for a
  private database lasts 30 minutes, or 2 weeks with "keep me signed in", and is single-use
  (<https://developer.apple.com/documentation/cloudkit/obtaining-an-api-token-for-an-icloud-container> and the CloudKit Web
  Services reference, search-result text, unconfirmed in full). That reaches **app data in a container**, not the person's iCloud
  Drive folder, and the person's data would sit in Glossa's container, counted against their iCloud storage. Forum reports of
  sign-in problems with Advanced Data Protection are unconfirmed.
- **iCloud for Windows** puts iCloud Drive in File Explorer as a local folder, with "Always keep on this device" to keep files
  downloaded (<https://support.apple.com/guide/icloud-windows/keep-files-downloaded-icw8531ad6b7/icloud>, confirmed from
  search text). So **folder sync works on Windows** if the Glossa Sync folder is pinned; the guide must say so, and Glossa should
  warn about online-only placeholder files. (macOS has iCloud Drive built in; Linux has no Apple client.)
- **Sign in with Apple identifies a person; it does not give access to iCloud Drive.** It would only matter if Glossa ran an
  account service. Needs: a paid Apple Developer Program membership, **$99 a year**
  (<https://developer.apple.com/programs/>, confirmed), an App ID with the capability, a **Services ID**, and registered website
  domains or return URLs (individual enrolment up to 10) (<https://developer.apple.com/help/account/capabilities/configure-sign-in-with-apple-for-the-web/>,
  confirmed). The `client_secret` is a short-lived JWT signed (ES256) with a private key from the developer account, so the
  secret cannot ship in an open-source desktop app (from general knowledge and a partial page; unconfirmed in detail).
- **A desktop app without a web server cannot use it:** return URLs must be HTTPS on a registered domain, and forum threads
  report that `localhost` and plain HTTP are refused (<https://developer.apple.com/forums/thread/696055>, snippet,
  unconfirmed). It would need a Glossa-run HTTPS callback that signs the JWT and hands the result back, which is a Glossa-run
  service (see section 5).
- Apple's free developer account lacks the capability list and notarisation (<https://developer.apple.com/support/compare-memberships/>,
  confirmed in part), so a paid membership would also be needed to notarise a macOS build; this is a separate decision.

## 4. Self-hosted options

For each: how sign-in works, what two-way sync is possible, and licences if Glossa used a library.

| Option | Sign-in | Files | Position | Highlights | Licence of the server / a Go client |
| --- | --- | --- | --- | --- | --- |
| WebDAV (Nextcloud, ownCloud, many NAS) | Basic auth with an **app password**. Nextcloud **Login Flow v2**: the app POSTs, the person approves in a browser, and the app polls and receives `server`, `loginName`, `appPassword` (token valid 20 minutes, no client id in the docs) | Full read and write, ETags, quota (`quota-available-bytes`) | Only as files Glossa writes | Only as files Glossa writes | Nextcloud AGPL-3.0 (talking over HTTP does not copy it; unconfirmed here, general knowledge). Go client `studio-b12/gowebdav`: BSD-3-Clause (confirmed). The plugin runtime has no Go libraries; a plugin would speak WebDAV with `net.fetch` itself |
| OPDS catalogue (Calibre content server, Calibre-Web, Kavita, Komga) | Per server: Basic/Digest in Calibre (`--auth-mode`), Basic in Calibre-Web, API key in Komga (`X-API-Key`), auth key in Kavita (unconfirmed) | **Read only**: browse, search, download (OPDS 1.2 Atom, OPDS 2.0 JSON) | None in OPDS. Calibre's server offers a `/kosync` endpoint for KOReader's progress sync (confirmed) | None | Specs open at specs.opds.io (not read); Calibre GPL-3.0 (general knowledge, unconfirmed), Calibre-Web GPL-3.0 (confirmed), Kavita GPL-3.0 (confirmed), Komga MIT (confirmed) |
| Komga's REST API | Basic auth or API key | Browse, download; upload through the web UI (not checked) | Komga lists KOReader sync and a REST API; the API pages did not load, so Readium-progression endpoints are unconfirmed | not checked | MIT |
| Kavita's API | Own login or OIDC (any OIDC provider, set by the admin; Google not mentioned) | OpenAPI file exists in the repository | not checked | not checked | GPL-3.0; OIDC confirmed at wiki.kavitareader.com |
| Calibre-Web | Local login, LDAP, Google or GitHub OAuth (confirmed); proxy auth | OPDS download; a Kobo sync | Kobo sync only (to Kobo devices) | No public API listed | GPL-3.0 (confirmed) |
| Calibre content server | Users in Calibre; Basic or Digest | OPDS, download; no general API documented | Browser viewer to desktop viewer, and `/kosync` | Highlights and bookmarks between the browser viewer and the desktop viewer | GPL-3.0 |
| S3-compatible bucket (MinIO, Garage, Backblaze B2, Cloudflare R2) | Access key and secret (SigV4); presigned URLs allow keyless transfers | Full read and write | As files | As files | Go client `minio-go`: Apache-2.0 (confirmed). R2 and B2 prices below |
| KOReader sync server ("kosync") | Username and an MD5-hashed password in headers | None | Furthest progress per document, identified by an MD5 string | None | AGPL-3.0 (confirmed): speak the protocol only |

Sources: calibre manual (<https://manual.calibre-ebook.com/server.html>), Nextcloud developer manual (Login Flow v2 and WebDAV pages),
and the repositories named, all read 12 December 2026.

Findings:

- **Books out of a self-hosted server: OPDS** is the common thread, and it is download-only. It covers Calibre content server,
  Calibre-Web, Kavita (topics only; the README did not describe it, unconfirmed) and Komga ("OPDS v1 and v2", confirmed).
- **Two-way for files and Glossa's own data: WebDAV or S3**, as a transport for the encrypted sync folder. Highlights and
  positions travel inside Glossa's own sync, not through any of these servers' formats.
- **Position sync with other readers** (KOReader, Calibre, Komga) is a separate, optional feature through the kosync protocol:
  position only, by file hash, no highlights.
- **Google through OIDC** works only if the server supports OIDC or Google OAuth (Calibre-Web: Google OAuth; Kavita: any OIDC;
  Nextcloud: via an add-on, unconfirmed). For a desktop client that is the server's web login; for WebDAV the person makes an app
  password, and for Nextcloud Login Flow v2 does this without typing a password in Glossa.
- **A plugin cannot reach a self-hosted server today.** `net:<host>` allows only hosts fixed in `plugin.json`, and a person's own
  server is unknown in advance. ADR 0017 added `net:loopback:ask` for local ports only. A "type your server address" permission
  is needed (T85c). Binary upload from a handle is also needed for WebDAV and S3 transports (ADR 0017 says so).

## 5. Sign in with Google or Apple

- **Google Drive:** the Google login is the sign-in; Glossa never sees the password (loopback and PKCE).
- **BookFusion:** its device-code flow opens BookFusion's own page. If BookFusion offers Google or Apple there, the person can use
  it; Glossa cannot add or remove it. No official statement found (unconfirmed).
- **Self-hosted:** Google login works through the server (Calibre-Web, Kavita and others); for WebDAV, an app password.
- **Apple:** not possible for a desktop app without a Glossa-run web service, and it signs a person in without giving access to
  any files.

### Should Glossa run its own book-hosting service? No.

What it would take:

- **A server and its upkeep.** An account service (Google and Apple sign-in need a web callback, and Apple needs a signing
  key kept secret, so an open-source desktop app cannot do either alone), a database, backups, patching and an on-call person.
- **Storage.** Object storage is cheap: Cloudflare R2 Standard is $0.0185 per GB-month with 10 GB free and no egress fee, from
  a price rise noted on the page (<https://developers.cloudflare.com/r2/pricing/>, confirmed); Backblaze B2 starts at $6.95 per TB-month,
  free egress up to three times stored data (<https://www.backblaze.com/cloud-storage/pricing>, confirmed). 1,000 users at 5 GB
  each would be about $92 a month on R2 at the new price (5,000 GB less the free 10), and storage is the smallest part of the work.
- **Copyright.** A service that stores books people upload attracts infringement claims. To use the DMCA safe harbour (17 U.S.C.
  512) the operator must publish a designated agent on the site and in the Copyright Office's directory (confirmed on
  <https://www.copyright.gov/dmca-directory/>; its fee and renewal period were not on the page: about $6 every three years is
  from memory, unconfirmed), act on takedown notices promptly, and keep a repeat-infringer policy. That is a legal and
  staffing duty for the person or entity operating it, and it makes the project a target. Operating from another country
  brings other law (not researched).
- **Privacy.** A hosted service holding a person's library knows what they read. ADR 0009 promises Glossa makes no
  network requests for sync and keeps no accounts.
- **Fit with ADR 0013.** Local-first, end-to-end encrypted sync already exists and needs no accounts or server. A hosted
  service for plain books would break the model ("the sync service never reads your notes"). A hosted **encrypted blob store**
  would fit ADR 0013's design (it is just a transport), but it adds all the costs above for little gain over the person's own
  Drive, iCloud, Nextcloud or S3 bucket.
- **Free-only rule.** The project's constraint is free standard runners and a public repository; a hosted service would
  break that.

Recommendation: **no first-party hosting.** If the user ever wants hosting for people without a cloud account, offer it as a
**bring-your-own S3 bucket** (with presets for R2 and B2 in the guide), not a Glossa-run service.

## 6. Fit with Glossa

| Option | Book source (download) | Two-way book sync (upload and keep in step) | Transport for encrypted library sync |
| --- | --- | --- | --- |
| BookFusion | Yes, built (T68) | Highlights and positions yes, built. Books up: needs API key or portal and a file-upload host feature | No (a book store; the terms and plans do not suit sync files) |
| Google Drive through Drive for desktop (local folder) | Yes: add the folder as a library folder | Yes, through the folder | **Yes, today**, through folder sync |
| Google Drive API plugin | Only picked files with `drive.file` | Own folder only | Possible; adds a client id to maintain, and a Linux and mobile path |
| iCloud Drive (iCloud for Windows, macOS) | Yes, folder | Yes, folder | **Yes, today**, if pinned on Windows |
| Apple APIs | No | No | No |
| WebDAV, Nextcloud | Yes (list and fetch) | Yes (put) | **Yes**, after T85c |
| OPDS servers | **Yes**, the main fit | No (read only) | No |
| S3 bucket | Possible | Possible | **Yes**, after T85c plus request signing |
| kosync servers | No | Position only, not highlights | No |

Fit rule: **OPDS and BookFusion are sources; WebDAV, S3 and the local cloud folders are transports; Google Drive API is a
transport only if the folder route is not enough.** Each is a plugin (ADR 0017), so none changes the core, and each keeps its
credential in the keychain under `secret`.

## Comparison table

Cost to the user and to the project are per person per year unless stated.

| Option | Sign-in | Two-way | Cost to the user | Cost to the project | Privacy | Effort | Risks |
| --- | --- | --- | --- | --- | --- | --- | --- |
| BookFusion (exists) | Device code on BookFusion's page | Highlights and position yes; books down only | Free plan: 10 books; paid $19 to $96 a year | None, if BookFusion agrees | BookFusion sees books, highlights, positions | Done; upload is medium | No public docs; needs their client id; terms for upload unknown |
| Google Drive via desktop folder | The Google Drive desktop app | Yes, as a folder | Drive storage (free 15 GB, unconfirmed) | None | Google holds encrypted files only | Small (guide and checks) | Windows and macOS only (Linux has no official client; unconfirmed) |
| Google Drive API plugin | Google login, loopback and PKCE | Own folder with `drive.file` | Same | Domain and policy page for brand verification; none for the scope | Same | Medium to large | Client id upkeep; 7-day tokens in Testing; unverified warning; restricted scopes costly |
| iCloud Drive via folder | Apple ID in iCloud for Windows or macOS | Yes, folder | Apple storage (5 GB free, unconfirmed) | None | Apple holds encrypted files only | Small | Windows placeholder files; no Linux |
| Sign in with Apple, CloudKit | Apple ID | Not for files | $99 a year to the project | $99 and a service | Apple | Large | Needs web service; not for Linux; app container only |
| WebDAV, Nextcloud | App password or Login Flow v2 | Yes | The person's own server | None | Their server | Medium (T85c, T85d) | Many WebDAV quirks |
| OPDS servers | Server's own (Basic, API key) | Down only | Own server | None | Their server | Medium (T85c, T85e) | Auth differs per server |
| S3 bucket | Key and secret | Yes | R2 about 1.9 cents a GB-month after 10 GB free | None | The bucket provider | Medium to large (signing) | Setup is hard for non-technical people |
| Glossa-run hosting | Google and Apple, through Glossa's service | Yes | Likely a charge | Server, storage, DMCA agent, legal, support | Glossa would know what people read | Very large | Copyright, privacy, money; breaks ADR 0009 and 0013 spirit |

## Recommended plan

Order by cost against benefit. Each task needs the user's go-ahead as marked.

1. **T85b: Cloud-folder guide and checks (small).** Say in docs and in the folder-sync card how to use Google Drive for
   desktop, iCloud for Windows (pin the folder), OneDrive and Dropbox; detect online-only placeholder files and say "keep this folder on this device"; add the cloud folder as a library
   folder for books. Files: `docs/sync.md` (or the sync guide), `plugins/foldersync/src`, `internal/plugin/foldersync.go`,
   `internal/plugin/diskfull_windows.go` area for the placeholder check, a test. No ADR.
2. **T85c: Two host additions (medium).** (a) a permission that lets the person type a server address
   (`net:ask`, HTTPS only, public hosts checked like loopback ones, one host per plugin, saved as a setting the plugin cannot
   change); (b) **file handles in and out of `glossa.net`** (upload a handle as a body, download a handle in pieces) so a
   transport can move 4 MB sync chunks and book files. Files: `internal/plugin/net.go`, `manifest.go`, `apis.go`, `loopback.go`
   (pattern), `docs/plugins.md`, `docs/glossa.d.ts`, `internal/plugin/lint.go`. **ADR 0023** (addendum to 0017): what `net:ask`
   allows and refuses (no loopback, no private ranges unless the person says so, never a host from a book or note). Also update
   the Privacy list (ADR 0017 notes a networked sync plugin must be listed).
3. **T85d: OPDS book source plugin (medium).** Add books from Calibre content server, Calibre-Web, Kavita, Komga: browse,
   search, pick, download, link; Basic auth or API key in the keychain. Files: new `plugins/opds/`, built into
   `internal/plugin/builtin/opds/`, tests with a fake OPDS server like the BookFusion rig. Depends on T85c (a).
4. **T85e: WebDAV sync transport plugin (medium to large).** Kind `sync`, with Nextcloud Login Flow v2 as the sign-in and app
   password otherwise. Files: new `plugins/webdav/`, `internal/plugin/foldersync.go` for transport wiring, Settings, Sync. Depends on
   T85c (a and b). Add a WebDAV book-folder source in the same plugin, or reuse T85d's list UI.
5. **T85f: BookFusion upload (medium). Blocked on the user.** Decision: write to BookFusion asking for Glossa's client id,
   the developer portal and permission for uploads; if they offer only the Calibre API key, decide whether to use it. Then add
   "Send a book to BookFusion" in the plugin (menu on a book) with `glossa.net` upload from T85c (b) and `GET /limits` check,
   linking the new id. Files: `plugins/bookfusion/src`, `internal/plugin/builtin/bookfusion`, `docs/sources/bookfusion-api.md`
   (update), tests with the fake.
6. **T85g: Google Drive API sync plugin (large, optional).** Only if the folder route proves not enough (Linux, mobile).
   Start with bring-your-own client id (`drive.file`), and decide later on a verified client. Needs T85c (b) and a loopback
   sign-in helper in the host (open the browser, listen on a random port, PKCE). ADR 0024. Not before the user chooses.
7. **T85h: S3 transport (large, later).** Needs SigV4 signing in the host or a small helper, since plugin JavaScript has no
   crypto library listed here (unchecked). Presets for R2 and B2.
8. **Not planned:** Apple APIs; Glossa-run hosting; kosync position sync (a possible follow-on after T85d).

Suggested order: T85b, T85c, T85d, T85e, then T85f when BookFusion answers, with T85g, T85h only on request.

## Decisions for the user

1. **Accept "no Glossa-run hosting"**, and instead offer bring-your-own cloud, WebDAV and S3? (Recommended: yes.)
2. **Pay Apple $99 a year?** Not needed for anything recommended. Say yes only if a Glossa-run account service or a notarised
   macOS build is wanted.
3. **Register a Google OAuth client under the user's name?** Not needed for T85b to T85f. Only T85g needs it, and then a domain
   and a privacy policy page (brand verification). Choose: bring-your-own client, or one verified client.
4. **Write to BookFusion** (the user's contact): ask for a Glossa client id, the planned developer portal's upload access and whether
   using the Calibre API key for uploads is acceptable. Nothing was sent to them here.
5. **Approve the two host additions of T85c** (typed server address, file handles over the network) and ADR 0023.
6. **Order and scope**: which of OPDS and WebDAV first (recommended: OPDS, since it gives books, then WebDAV).
7. **Domain and privacy page**: does the project have a domain it can verify with Google, or will it buy one?

## Source list

Read in full (confirmed): docs.bookfusion.com Calibre pages and KOReader pages; bookfusion.com pricing; BookFusion blog
2 January 2026; github.com/BookFusion (repository list, calibre-plugin LICENSE and source files); Google Drive scopes,
about-auth, limits, native-app OAuth, OAuth expiration, brand and restricted-scope verification, support pages 13463073
and 7454865; rclone Drive docs; Apple developer programs page and Sign in with Apple web configuration page;
Nextcloud Login Flow v2 and WebDAV pages; calibre manual server page; GitHub pages for Calibre-Web, Kavita, Komga,
koreader-sync-server, gowebdav, minio-go; Kavita OIDC wiki page; Cloudflare R2 and Backblaze B2 pricing; copyright.gov
DMCA directory page.

Seen only in search snippets or incompletely loaded (unconfirmed): Apple CloudKit pages, Sign in with Apple token
page, localhost and HTTPS forum threads, iCloud for Windows pinning page, CASA prices, other apps' client-id practice,
BookFusion Google or Apple sign-in, BookFusion Obsidian plugin API, Komga and Kavita API details.
