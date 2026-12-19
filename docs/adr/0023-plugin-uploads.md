# 0023: A plugin can upload a file it holds a handle to, to the hosts it declared

Status: Accepted 18 December 2026 (the user: "I think you can accept any outstanding ADRs"). (T85c; the user chose a Google Drive plugin with the `drive.file` permission on 13 December 2026, plan step 6 of
`docs/sources/online-book-hosting.md`). Builds on ADR 0017 (plugins, declared permissions) and ADR 0009 (privacy). Not accepted until the user accepts it.

## Context

A sync transport and a "send a book" action must upload whole files: 4 MB sync chunks and book files of tens of MB. `glossa.net.fetch`
sent only a text `body`, and a file cannot pass through a JavaScript string. `glossa.net.download` already hands the plugin a handle
(`{ handle, size }`) to bytes Glossa holds; nothing sent a handle out.

## Decision

**What a plugin can upload.** Only bytes it already holds a handle to, in one of two forms of `glossa.net.fetch`:

- `bodyBytes: handle`: the whole body is the handle's bytes; the plugin sets `Content-Type`.
- `multipart: { type?, boundary?, parts }`: Glossa writes a `multipart/related` (default), `form-data` or `mixed` body from text parts and
  handle parts, picks the boundary (a plugin may name one, which Glossa checks, and refuses if a part contains it) and writes `Content-Type`.

`body`, `bodyBytes` and `multipart` are mutually exclusive, and a file is not sent with GET or HEAD. The bytes are never turned into a
string and are not copied: the request reads Glossa's held copy in pieces as it sends.

**From which handles.** Any handle the plugin holds in the current call: `net.download`, `folder.readBytes`, `syncFolder.read` and the
sync transport's chunks. A handle from an earlier call, or one the plugin made up, is refused. No API reads a book's file for a plugin, and this
ADR adds none.

**To which hosts.** The same rules as every `fetch`: HTTPS to hosts declared as `net:<host>` and approved at install, plain http only to
a declared loopback port, redirects may not leave those hosts, private networks refused. Nothing is uploaded without a declared host the
person approved. Nothing changes on the install screen: `net:<host>` already says the plugin may talk to that host.

**Limits.** The data in one request is at most 96 MB (the most a download may hold; handles are at most 8 and 256 MB at once). A multipart
body has at most 16 parts. The 30 second limit for one request and the rate limit apply as for a download; a slower upload is stopped and
the plugin may try again in smaller pieces. `apiVersion` stays 1: these are additions.

## Consequences

- A Google Drive plugin can send metadata and a file in one multipart request. Resumable uploads (several requests for one large file) are
  not part of this decision; whether Drive's multipart upload limit allows a book is unchecked and has to be read in Google's documentation.
- A plugin can send a file it was given to a host it declared. That is the same trust as the plugin reading that file's host over the network
  today, and the person approves the host at install.
