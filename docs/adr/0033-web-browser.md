# 0033: A web browser in its own window

Status: Proposed, 25 December 2026. Asked for by the user: "a web browser seems like it'd be good to add".
Builds on ADR 0009 (privacy) and ADR 0026 (a second window is a second process).

## Context

People look things up on the web while they study. The page has to be a real browser: many study sites are interactive and
many refuse to be shown inside another page. It also must not be able to reach Glossa's commands, which read and change the
person's library. An `<iframe>` in the interface fails on both counts: sites block it, and in Wails 2.17 on Linux a message
sent from a frame is judged by the main page's address, so a frame could call Glossa's commands.

## Decision

- **Windows:** "Web browser" on the rail starts `Glossa --window browser`, a plain Windows window with two WebView2 views: a
  toolbar (Glossa's own page) above, the web page below. It is not a Wails window, so nothing is bound to it. The page's view
  has web messages turned off and is denied camera, microphone, location and the other permissions. It opens neither the
  library nor any background service, keeps cookies and cache in `<data folder>/browser`, and ends with the main window.
- **macOS and Linux, for now:** the button opens the computer's usual browser. A window there needs its own native code.
- Only `http` and `https` addresses can be typed (`internal/webaddr`); other words are searched with DuckDuckGo.
- Nothing is requested until the person opens a site or searches: the start page is built in.
- Like the library window (ADR 0026), opening it is the desktop app's own business, not a registry command.

## Not in this version

Tabs, bookmarks, history, sending a page or a selection to a note, and opening links from notes here. A site that opens a new
window gets WebView2's own plain window.
