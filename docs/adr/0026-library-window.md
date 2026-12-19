# 0026: The library in its own window

Status: Accepted 18 December 2026 (the user: "I think you can accept any outstanding ADRs"). (T99, from the user's bug list of 14 December: "Library should pop-out into a new window").
Builds on ADR 0008 (memory budget) and ADR 0019 (local API). Not accepted until the user accepts it.

## Context

Glossa uses Wails v2 (`go.mod`: v2.17.0), which has one window per process. A second window therefore means a second Glossa process on the same library. Step 1 of the brief was
to find out whether that is safe. It is, if the second process is kept small.

## What was checked

- **SQLite.** `store.Open` uses WAL, `busy_timeout(5000)` and foreign keys. WAL allows many readers and one writer across processes, and a writer waits up to five seconds for the lock.
  The CLI (`glossa run`, `glossa serve`), the MCP server and `Glossa.exe mcp-assistant` already open the same library beside the running app, so this is an existing, exercised case.
  Migrations run at open and do nothing when the schema is current; the library window starts after the main window, which has already migrated.
  The search index (`internal/search`) is its own SQLite file, also WAL with a busy timeout. Only the indexer writes to it, and the library window does not index.
- **Services that must have one owner.** The main process starts these, and a second copy would be wrong or harmful:
  - the **problem log** (`problems.Service`): `running.marker` and `crash.txt`. A second process would see the first one's marker as a crash of the last run, truncate `crash.txt`, and on a normal quit remove the marker, hiding a later crash of the main window;
  - **folder sync** (at start, every few minutes and at quit) and the **scheduled backup**: two writers of the same sync folder;
  - the **library rescan and indexing** (every ten minutes, and after adding books), and the one-off `facet.suggest`;
  - the **update check** and installer;
  - the **local API** (port 47613 and the next nine, a port file, and the approval records) and the **plugin host**.
  `all.Registry` (what the CLI uses) creates the plugin manager but starts nothing until a plugin command is run, and never starts the local API. The library window uses it.
- **In-memory caches.** The Bible module cache and open search indexes belong to each process's registry and are closed with `reg.Close()`. Nothing else is shared in memory.
  The interface keeps its lists in the page, so each window refreshes itself; what it lacks is a way to hear that the other window changed the library. That is the one real gap, handled below.
- **Ports.** The library window opens none. The local API stays on the main process, whose port number is not changed.
- **WebView.** Both processes use the same executable name and so the same WebView2 data folder (`%AppData%\Glossa.exe`). WebView2 supports several processes on one data folder with the same settings.
  The interface's saved settings are in the page's local storage, shared by both windows; the library window reads them (theme, density) and writes only the reading mode when a book is opened for Study.

## Decision

**Start `Glossa --window library`** (also `--window=library`). `windowlink.ParseMode` reads it; `windowlink.ServicesFor(mode)` is the whole start-up choice and is empty for the library window:
no problem log, backup, sync, rescan, indexing, update check, local API or plugins. It opens the store, builds `all.Registry`, shows the interface in library mode, and nothing else.
It needs the main window: if no main window is running it prints a line and ends.

**Library mode of the interface.** The page asks the app `Mode()`. In `library` mode it shows only the Library page (no rail, sidebar, Get Bibles or From Logos tabs, sync, updates or local API), keeps the theme, and
accepts dropped files like the main window. Opening a book (Read, Open in Study, a search hit) goes through the existing `openInGrid` hook, which here calls `OpenInMain` instead of opening a tab.

**Talking to the main window: small files, no port, no pipe.** In `<data folder>/window/`:

| File | Written by | Meaning |
|---|---|---|
| `main.alive` | main window, every two seconds | a running main window; removed at quit |
| `open-<time>-<pid>.json` | library window | open this book tab in the main window |
| `library.changed` | either window, after a command that changed the library | "pid time"; the other window refreshes when it sees a new stamp from another pid |
| `library-window.json` | library window, when it closes | its size and place |

Files are written to a temporary name and renamed, so the other process never reads half a file. The main window polls every half second, takes each open request, deletes it, and emits `window:open`; the interface
opens the tab (Study or Read as asked) and the window comes forward (`bringToFront`; Windows may only flash it). A request is dropped if it is older than a minute, larger than 64 KB, not JSON, or not a book tab.
Nothing in the files is a command or a path: a stray or planted file can at worst open a book tab in the grid. The data folder is the person's own and already holds their keys and library.

**Both windows refresh.** After a command that changes the library (`library.*`, `collection.*`, `facet.*`, `bin.*`, as `windowlink.ChangesLibrary`) and after a background change in the main window (sync, rescan),
the process writes the `library.changed` stamp. The other process emits `library:changed`, which the Library page already handles. In the main window that also starts indexing, so books added in the library window become searchable.
(SQLite's `PRAGMA data_version` was considered and rejected: it changes on the process's own other connections too, so the main window would refresh on every note it saves.)

**Lifetime.** The library window checks `main.alive` every half second and quits when it is stale (over ten seconds) or gone, so closing the main window closes it. The main window removes the file at shutdown, so this is immediate in
the normal case; after a crash it takes up to ten seconds. Closing the library window does nothing to the main window.

**Size and place.** The library window saves its size and corner when it closes (`OnBeforeClose`) and uses the size at the next start. Wails gives the corner relative to the window's monitor, so the corner is used only if it
is still on a screen (`Bounds.PlaceOK`); otherwise the system places the window. A minimised size is never saved.

**The button.** "Open library in its own window" on the Library page calls `OpenLibraryWindow`, which starts the same executable with `--window library`. A second click opens a second window, which is harmless.
(There is no separate command in the registry: the registry belongs to the commands every front end shares, and starting a window is the desktop app's own business, like `PickFile`.)

## What this does not do

- Two library windows, or the library window when no main window runs, are not supported beyond the above.
- Drag and drop of a book between the windows, and a library window that opens notes or sermons, are not part of this.
- Edits made at the same moment in both windows follow SQLite's rule: one writer waits for the other, and the later write wins field by field as it does for the CLI today.

## Consequences

- A second process uses memory of its own (a WebView2 and the Go heap, within the same soft limit, ADR 0008). It is optional and started by choice.
- The folder `window/` in the data folder is new. It holds only small files, none with secrets.
- A change to a service's start-up must say which process starts it: `windowlink.Services` is where that is written down, and `TestLibraryWindowStartsNoServices` fails if the library window gains one.
- Hand testing is needed for the real two-window behaviour (see T99's report).
