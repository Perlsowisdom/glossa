# The local API: other apps talking to Glossa

Other apps on this computer can ask the running Glossa to do a few things. They can open a passage, a book,
a note, a sermon or a search. With more permission they can read the library, or add and change notes,
highlights and lists. This page is for people who write such an app.

The local API (ADR 0019) is different from the MCP server (`docs/mcp.md`). The MCP server opens the library
file itself, and only when a client starts it. The local API talks to the Glossa window that is already open.
Use it when you want changes to show at once in the window the person is using.

## What the person must do

1. Turn it on. Go to Settings, then Advanced, then Other apps. Turn on "Let other apps on this computer use
   Glossa". It is off by default.
2. Allow each app. The first time an app connects, Glossa shows a window. The window names the app and lists what
   it wants. The person clicks Allow or Deny.
3. Remove an app any time. Settings, then Advanced, then Other apps, lists the allowed apps. Remove stops that
   app's token at once.

While the switch is off, nothing listens. Glossa listens only while it is open and the switch is on.

## Finding the port

Glossa listens on `127.0.0.1` and on `::1` (IPv6). It uses port **47613**. If that port is taken, it uses the next
free one, up to 47622.

The port in use is written to a small file in Glossa's settings folder, `localapi-port.json`. On Windows that is
`%APPDATA%\Glossa\localapi-port.json`. The file looks like this:

```json
{"port":47613,"addresses":["127.0.0.1","::1"],"api":"v1","pid":12345}
```

The file is there only while Glossa is listening. Read it each time you connect, because the port can change.
Settings also shows the address while the switch is on.

Every path below is `http://127.0.0.1:<port>/v1/...`. The examples use port 47613 and a shell variable `TOKEN`.

## Connecting

Send a `POST` to `/v1/connect` with the app's name and the levels it wants. Send it with `Content-Type:
application/json`.

```bash
curl -X POST http://127.0.0.1:47613/v1/connect -H "Content-Type: application/json" -d '{"name":"Sermon Prep","levels":["open","read"]}'
```

The name is plain text of up to 60 characters. It may not contain control characters, `<` or `>`. Levels are
`open`, `read` and `write`. You must send at least one. Glossa keeps them in that order.

The request waits while the person decides. It waits up to 2 minutes. There can be up to three waiting
questions at once.

If the person clicks Allow, the answer is:

```json
{"token":"glsa_…","name":"Sermon Prep","levels":["open","read"]}
```

Keep the token. Send it in every later call as `Authorization: Bearer <token>`:

```bash
curl http://127.0.0.1:47613/v1/me -H "Authorization: Bearer $TOKEN"
```

Some things to know about tokens:

- Glossa keeps only a hash of the token. It cannot show you the token again. If you lose it, connect again.
- The token keeps working after Glossa restarts, until the person removes the app.
- If an app connects again with the same name, the new token replaces the old one. The old token stops working.
- The token works only for the levels the person allowed. Asking for more later means connecting again, and the
  person must allow it.

If the person does not allow it, you get an error (see Errors below). Nothing is saved.

## The three levels

| Level | What it lets the app do |
| --- | --- |
| `open` | Show a passage, a book at a place, a note, a sermon or a search in the open Glossa (`POST /v1/open`). |
| `read` | Read the library with the core tools and `find_command`, and run commands that only read (`/v1/tools/...`). Book and Bible text follows the licence limits (see below). |
| `write` | Everything in `read`, plus tools and commands that change the library: notes, highlights and lists. |

`GET /v1/me` works with any level. `GET /v1/tools` needs `read` or `write`. An app with only `open` gets a 403
from it.

## Paths

### GET /v1/me

Says who the token belongs to. Any level works.

```bash
curl http://127.0.0.1:47613/v1/me -H "Authorization: Bearer $TOKEN"
```

The answer has `name`, `levels`, `connected_at` (milliseconds since 1970) and `api` (always `"v1"`).

### GET /v1/tools

Lists the tools this app may call. It needs `read` or `write`. Each tool has `name`, `description`,
`input_schema` and `writes`. The list includes the write tools even for a `read` app. Calling one of those gives
a 403.

```bash
curl http://127.0.0.1:47613/v1/tools -H "Authorization: Bearer $TOKEN"
```

### POST /v1/tools/{name}

Calls one tool. The body is the tool's arguments as a JSON object. Send `{}` or nothing if it takes none.
The name is lowercase letters and underscores only, such as `find_command`. Command ids such as `bible.modules`
are not tool names. Reach them with `run_command`.

Find a command. This needs `read` or `write`:

```bash
curl -X POST http://127.0.0.1:47613/v1/tools/find_command -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"query":"reading plan"}'
```

Run a command. The level depends on the command: `read` for one that only reads, `write` for one that changes
something:

```bash
curl -X POST http://127.0.0.1:47613/v1/tools/run_command -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"id":"bible.modules","params":{}}'
```

Write a note. This needs `write`:

```bash
curl -X POST http://127.0.0.1:47613/v1/tools/write_note -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"title":"Idea","body":"Grace first.","ref":"John 3:16"}'
```

The answer is `{"text": "...", "data": {...}}`. `data` is there only when the tool's result is a JSON object.
`text` is the readable answer. Use `data` when your app needs the fields.

### POST /v1/open

Shows a place in the open Glossa and brings its window to the front. This needs `open`. Pick one `kind`:

| `kind` | Other fields | Example |
| --- | --- | --- |
| `passage` | `ref`: a passage Glossa knows, up to 200 characters | `{"kind":"passage","ref":"John 3:16"}` |
| `book` | `item`: the book's id in the library. Optional `file`, and whole numbers from 1 for `spine`, `page`, `para`, `offset` | `{"kind":"book","item":"BOOK_ID","page":12}` |
| `note` | `id`: the note's id | `{"kind":"note","id":"NOTE_ID"}` |
| `sermon` | `id`: the sermon's id | `{"kind":"sermon","id":"SERMON_ID"}` |
| `search` | `query`: up to 300 characters | `{"kind":"search","query":"grace"}` |

```bash
curl -X POST http://127.0.0.1:47613/v1/open -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"kind":"passage","ref":"John 3:16"}'
```

The answer is `{"opened":true}`. The answer does not say whether the place exists in the library. A passage
that Glossa does not know gets a 400.

Ids are letters, digits, `_`, `.` and `-`, up to 80 characters. Get the ids of notes, sermons and books from the
library with a `read` tool call. `find_command` lists the commands that do this.

## Changes an app makes

A change made through the API is recorded in the change history under the app's name. In the history, the
command reads, for example, `note.create via Sermon Prep`. The person can undo it like any other change.

## Book and Bible text

Book and Bible text follows the same licence limits as the AI assistant and the MCP server:

- Text that is open to everyone is given freely.
- Text under a licence with a quoting limit is given only up to that limit.
- A personal copy of a book is withheld.

Some commands return book or Bible text in a form the licence check cannot limit. Those are never reachable
through the API. Use the core tools instead, such as `read_passage`, `read_book` and `search_library`.

## Commands that plugins add

A plugin can add commands, named `plugin.<plugin>.<name>`. They appear in `find_command` and run with `run_command` while the plugin is
installed and on. One that writes, or whose plugin can change the library, needs a token with the write level, and a plugin that reads book
text has its results passed through the licence check. See `docs/plugins.md`.

## What is never reachable

Whatever level was allowed, the API never runs these:

- **Commands that take a key, token or password.** Through another app, the secret would pass through that
  app. Type those in Glossa's Settings.
- **Commands only Glossa's own window uses.** These are the person's decisions, made on Glossa's screens. They
  include installing or turning on plugins, and changing a book's or a Bible's licence.
- **The six commands whose text cannot be limited by its licence.** `docs/mcp.md` lists them.

Asking for one gives a 403 with code `unavailable`. `find_command` does not list them.

## Errors

Every error has this shape:

```json
{"error":{"code":"not_allowed","message":"This app was not allowed to read your library."}}
```

| HTTP status | `code` | When |
| --- | --- | --- |
| 400 | `bad_params` | A field is missing or wrong, or a tool was given bad arguments. |
| 400 | `bad_request` | The body could not be read, or is not JSON of the right shape. |
| 401 | `no_token` | No `Authorization: Bearer` header. |
| 401 | `bad_token` | The token is not valid. It may have been removed in Settings. |
| 403 | `not_allowed` | The token's levels do not allow this call. |
| 403 | `denied` | The person clicked Deny on the connect request. |
| 403 | `unavailable` | The command is never reachable through the API (see above). |
| 403 | `bad_host` | The `Host` header is not `127.0.0.1`, `[::1]` or `localhost` with the port. |
| 404 | `not_found` | No such path, or no such tool. |
| 404 | `unknown_command` | No such command. |
| 405 | `method_not_allowed` | The path does not take that method. |
| 408 | `timed_out` | Nobody answered the connect request in 2 minutes. |
| 413 | `too_large` | The request body is over 1 MiB. |
| 413 | `result_too_large` | The text of a result is over 4 MiB. Ask for less. |
| 415 | `bad_content_type` | A `POST` did not send `Content-Type: application/json`. |
| 422 | `failed` | A command failed. The message says why. |
| 429 | `busy` | Three connect requests are already waiting. Try again in a moment. |
| 429 | `paused` | Too many wrong tokens. New connect requests wait. Look at `Retry-After`. |
| 499 | `cancelled` | The app closed the connection while it waited for the person. |
| 500 | `failed` | Something went wrong inside Glossa. |
| 504 | `timeout` | A call took more than 60 seconds and was stopped. |

Every `POST` must send `Content-Type: application/json`, even with no body.

## Limits

- A request body may be up to 1 MiB.
- The text of a result may be up to 4 MiB.
- A call may run up to 60 seconds. After that it stops, and you get a 504.
- After 10 wrong tokens in a row, new connect requests wait for a minute. Calls with a wrong token still get a 401.
  A good token resets the count.
- Glossa listens only on `127.0.0.1` and `::1`. It answers only when the `Host` header is `127.0.0.1`, `[::1]` or
  `localhost` with the port. It sends no CORS headers and answers no preflight, so a web page cannot use it.

## Versions

Every path starts with `/v1/`. A change that breaks an app gets `/v2/`. `/v1/` stays for at least one release
after that.

## Privacy

Nothing leaves the computer. The API listens on this computer only. See `docs/privacy.md`.
