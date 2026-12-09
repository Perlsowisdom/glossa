# 0019: A local API on the running app, for other apps on this computer

Status: Accepted (approved by the user, 9 December 2026, who confirmed it stays off by default). Built in T66. Builds on ADR 0009
(privacy), 0011 (the licence gate), 0017 (plugins) and T65 (the tidied command surface).

## Context

The user wants other apps to be able to connect to Glossa (7 December 2026). Today they can only use the `glossa`
command line or its MCP server. Both open the library file themselves; neither can reach the running app, so no other
app can, for example, open John 3:16 in Glossa's window, or add a note that shows at once in the open app. Any, the
notes app Glossa already works with, offers this kind of local API, and the user chose to have one too, with this
ADR agreed first.

The risks are the usual ones for a program that listens: another program, or a web page in a browser, talking to it
without the person knowing; text from licensed books leaving Glossa; and secrets passing through it.

## Decision

1. **Off until turned on.** A switch, "Let other apps on this computer use Glossa", in Settings (Advanced), off by
   default. When it is off nothing listens. It listens only while the app is open.
2. **This computer only.** HTTP on `127.0.0.1` (and `::1`), never on other addresses, on a fixed default port with a
   fallback; the port in use is written to a small file in Glossa's settings folder so apps can find it. No
   `Access-Control-Allow-Origin`, and the `Host` header must be `127.0.0.1`, `[::1]` or `localhost` with the port, so a
   web page can't reach it (this blocks DNS rebinding). Nothing is ever sent over the internet by this API.
3. **Each app is approved once, by the person.** An app asks to connect with its name and what it wants. Glossa
   shows a window: "<App> wants to: open passages and books in Glossa / read your library / add and change notes,
   highlights and lists. Allow?" On Allow, the app gets a token (only a hash is stored); on Deny, nothing. Settings
   lists the connected apps with what each may do, and Remove for each. A token works only for what was allowed.
4. **What it offers, in three levels the person grants:**
   - **Open**: show a passage, a book at a place, a note, a sermon or a search in the running app (`/v1/open`).
   - **Read**: the same core tools as the MCP server (T65), through the same licence gate as the AI assistant
     (quoting limits; personal copies withheld), and `find_command`/`run_command` for read-only commands.
   - **Write**: commands that change the library, recorded in the change history with the app's name, so they can
     be undone like any other change.
   Commands marked secret (keys, passwords, tokens) or internal (T65) are never reachable through this API, whatever
   was granted.
5. **One surface.** The API is the command registry seen through T65's rules (`find_command`, `run_command`, the core
   tools), plus `open`. A new command is reachable without API changes, and the CLI, MCP and this API describe
   commands the same way.
6. **Limits.** Requests and results have size limits; calls time out; many failed tokens in a row pause new
   connection requests for a while.
7. **Versioned.** Paths start with `/v1/`. A breaking change gets `/v2/`, with `/v1/` kept for at least one release.

## Consequences

- Other apps can open places in Glossa and work with the open library, and changes show at once.
- The MCP server can later offer an "open in Glossa" tool that uses this API when the app is running and the
  person has approved it.
- Privacy: nothing leaves the computer; the switch, the per-app approval and the Settings list make it visible.
  `docs/privacy.md` gets a row.
- Book text through this API is limited by the licence gate, even for apps that aren't AI models. If the person
  wants full text in another app, that is a later decision.
- A `glossa://` link scheme is not part of this decision.
- Tests use a fake app against the real listener on a random port; no real network.
