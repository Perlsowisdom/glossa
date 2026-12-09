# 0009: Privacy

## Decision

- **No telemetry.** Glossa never sends usage statistics, analytics or identifiers.
- **One exception: bug and crash reports to the developer,** and only with the user's consent:
  - Crashes and errors are written to a local log first.
  - On the next start, or from Help → Report a problem, the user sees exactly what the report contains,
    can edit or remove parts of it, and chooses whether to send it. Nothing is sent automatically.
  - Reports contain the app version, operating system, error, stack trace and recent log lines. They
    never contain note or document text, book titles, file paths, verse lists, search terms, keys or
    account details; the report builder strips these, and the preview shows what remains.
  - Where reports go (an endpoint run by the developer, or a self-hosted, permissively licensed
    collector) is decided when the feature is built (T32).
- **Every network call is listed.** Only named features may use the network: API.Bible, the Digital
  Bible Library, the Bible catalogues (T25), sync (M3) and crash reports. Each is off until the user
  turns it on, and `docs/privacy.md` says exactly what each one sends.
- **Sync must not let servers read user data.** Any sync option chosen in M3 encrypts content end to
  end (for example any, or Syncthing with untrusted devices).
- **On-device data** is protected by the operating system's disk encryption; the app recommends
  turning it on.

## Consequences

- No analytics libraries or SDKs, including inside dependencies; dependency reviews check for them.
- Integrations show what they send before first use.

## Addendum, 26 November 2026: where reports go (Accepted by the user, 26 November 2026)

This settles the open question above (T32).

- **A report goes to a GitHub issue that the person submits.** "Open as GitHub issue (public)" opens a
  pre-filled new-issue page on `github.com/Perlsowisdom/glossa` in the person's browser. Glossa makes no
  network call for it and holds no endpoint, key or collector; the person reads the page and presses Submit.
  Copy and Save to file are the other ways out.
- **Issues are public,** so the dialog says so, and the stripping rules (paths, text, titles, keys, e-mail
  addresses, URL query strings, long secrets) live in one tested place.
- **No crash-reporting SDK.** The local log, the crash marker and the report builder are Glossa's own code.
- **Consequence:** "crash reports" are no longer a network feature in the list above: nothing is sent unless the
  person opens the issue page themselves.

## Addendum, 9 December 2026: reading time (Proposed, T68a)

Glossa now keeps a record of when a book was read, on this device, so that a plugin the person allows can report it (for example to a reading service).

- **What is kept.** For each stretch of reading: the book, when it started and ended, and the seconds that counted. Nothing about what was read, no text, no places. It counts only
  while a book is open, its window has focus and the person did something in the last few minutes.
- **Where.** In `library.db`, table `reading_sessions` (migration 0022), which is per device: its rows are never written to the change history, never sent by folder sync, and
  never part of a shared file. Another device of the same person keeps its own.
- **Who can read it.** Only the person (in a plugin's own card) and a plugin that asked for the `reading` permission, was shown it on the install screen in plain words, and was
  approved. Other apps, MCP tools and the assistant cannot run the commands that read it.
- **What leaves.** Glossa itself sends nothing. A plugin with `reading` may send it to the host it declared with `net:<host>`, and the install screen shows both. This is the
  same rule as for every plugin: no plugin gets the network without the person's yes, and the person can turn the plugin off, which stops it.
- **No new feature uses the network.** This changes nothing in the list of named features above.
