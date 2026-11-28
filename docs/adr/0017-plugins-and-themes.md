# 0017: Connections become plugins, with a plugin and theme store

Status: Proposed (28 November 2026). Changes how ADR 0014's connections are built; 0014's rules on what each
connection sends, reads and stores stay as they are.

## Context

The user asked on 28 November 2026 for connections to "act more like plugins where they are things you can add or
remove from the program, but are not baked into the code". In the user's words:
- Readwise, Obsidian and Any should ship with Glossa, but people can delete them or add them back.
- There should be a separate repository for Glossa plugins, so others can write them.
- That "store" should also hold themes, for people who want to restyle Glossa.

Today each connection is Go code in `internal/connect/<name>` plus TypeScript in `frontend/src`, wired into menus
by hand. Glossa runs on Windows, macOS and Linux (Wails), with Android and iOS planned through `gomobile`
(ADR 0008). Plugins must work on all of them, keep ADR 0009's privacy promises, and be safe when written by
strangers.

## Decision

### What a plugin is

- **A folder or `.zip`** holding:
  - `plugin.json`: `id`, `name`, `version`, `author`, `licence`, `minGlossa`, `kind` (`connection`, `tool` or
    `theme`), `permissions`, and `main` (for code) or `theme` (for CSS);
  - the code or the stylesheet;
  - an optional icon and `README.md`.
- **Plugin code is JavaScript run inside the Go core** by goja (MIT, pure Go). Each plugin gets its own runtime,
  with no file system, network, processes or DOM. It sees only a `glossa` object.
  - This runs the same way on desktop and on mobile, where the core is built with gomobile.
  - It runs without the window, so a sync when Glossa opens works.
  - Authors can write TypeScript and bundle it.
  - The first task checks goja's support for promises and `async`/`await`, and states the supported JavaScript
    level for authors.
- **Rejected alternatives:**
  - Web Workers in the web view: tied to the interface, and different on each mobile shell.
  - WebAssembly through wazero: safe, but harder for most authors.
  - Separate processes: not possible on phones.
  - Go plugins: Linux and macOS only, and unsafe.

### What a plugin can do: permissions

Each permission is declared in `plugin.json`, shown in plain words when the plugin is installed, and enforced in
Go. Anything not declared is refused.

| Permission | What it allows |
|---|---|
| `items.read`, `items.write` | Read notes, sermons, documents, book highlights and their notes; create and update notes and sermons. Never delete; the bin rules of ADR 0010 stay with Glossa. |
| `links` | A per-plugin table of links (Glossa item ↔ outside id, baseline fingerprints, extra JSON). This replaces `any_links`, `obsidian_links` and the Readwise tables. It is per device or synced, as the plugin declares. |
| `net:<host>` | HTTPS requests to the named hosts only, with Glossa's rate limiting and `User-Agent: Glossa`. `net:loopback:<port>` covers local apps such as Any. No other host, ever. |
| `folder` | One folder the person picks. Every path goes through Obsidian's existing checks: no `..`, no absolute paths, no links or junctions. Glossa never deletes or renames files there. |
| `secret` | One credential-store slot for the plugin. It never appears in logs or settings. |
| `settings` | The plugin's own settings, per device or per library. |
| `sync` | Joins "Sync now" and the sync when Glossa opens, using the shared change rule (`syncutil`) and the shared conflict list. |

**The interface is declared, not drawn.** A plugin cannot add HTML or scripts to the window. It declares:
- menu entries for notes, sermons, highlights, books and My work, with a condition such as "shown only when
  ready";
- a settings card built from fields, buttons and status lines;
- dialogs built from a small form schema: select, text, checkbox, date, and a field-mapping list (enough for
  T46's supertag and property mapping);
- notices.

Glossa draws them with its own controls. Plugins can't inject HTML, they follow the theme, they work with touch on
phones, and their words go through the same plain-words review.

### Themes

- A theme is a plugin of kind `theme`. Its stylesheet may set only Glossa's design tokens (the CSS custom
  properties in `frontend/src/style.css`, listed in a new `docs/themes.md`), plus fonts bundled in the theme.
  Glossa removes everything else on load.
- Remote `url()`, `@import` and scripts are refused, so a theme sends nothing anywhere.
- Light, dark and high-contrast versions can live in one theme.
- Settings → Appearance lists the installed themes.

### Shipped plugins, removing and adding back

- Readwise, Obsidian and Any ship inside the app as built-in plugins. They are installed on first start and
  turned off, as they are today.
- **Remove** deletes the plugin's code, settings and secret. The person chooses whether to keep its links
  (kept by default, so adding it back finds the same pages). Notes it made stay as ordinary notes.
- **Add back** is under Settings → Plugins → "Included with Glossa", with no download.
- Zotero stays in the core for now, because citations depend on it. Moving it to a plugin is a later task.

### The store

- A public repository, `Perlsowisdom/glossa-plugins`. It holds an `index.json` listing each plugin and theme:
  - id, name, kind, version, author and licence;
  - the permissions;
  - the download URL of a release asset and its SHA-256;
  - the minimum Glossa version.
- **Submissions** come by pull request. A free GitHub Actions check validates `plugin.json`, the licence, the hash
  and the permissions. The maintainer reviews and merges, and nothing is listed without that review.
- **In Glossa,** Settings → Plugins → "Browse plugins and themes" fetches `index.json` only when opened. That makes
  it a named network feature under ADR 0009, off until used, and it sends nothing about the person.
  - Installing downloads the zip, checks its SHA-256 against the index, shows the permissions, and asks once.
  - Updates are checked against the same index when the store is opened. A new version that asks for more
    permissions asks again.
- **Install from file** (for authors) shows "Not reviewed" and the same permission list.
- **Licences.** The built-in plugins and Glossa's own code stay permissive (ADR 0003). The store lists only
  plugins under an OSI-approved licence, and permissive is preferred; this is an open decision for the user.
- **No signing key in v1.** Each download is pinned by the SHA-256 in the reviewed index, which is fetched over
  HTTPS from GitHub. The app's update key is never used for plugins. Signing the index is a later step.

### Order of work

1. **T47: plugin host.**
   - goja runtime, `plugin.json`, the permissions and the `glossa` API;
   - the declared interface: menus with "shown only when ready" (which also delivers T46 part 1), cards, forms
     and notices;
   - the shared sync runner and conflict list;
   - Settings → Plugins (installed, included, install from file);
   - theme loading and `docs/themes.md`;
   - an author guide, `docs/plugins.md`.
2. **T48: Readwise as a plugin**, the smallest connection, to prove the API. The Go code is removed once the
   plugin passes the same tests, with existing links moved to the plugin's links table.
3. **T49: Obsidian as a plugin.**
4. **T50: Any as a plugin**, with T46 included: the supertag and property mapping, two-way sync, Sync now, and the
   sync when Glossa opens.
5. **T51: the store.** The `glossa-plugins` repository with its index, its check workflow and a sample theme, plus
   the store screen in Glossa. Creating the repository needs the user's go-ahead.

T46 is folded into T47 (part 1) and T50 (parts 2 and 3). Building it in Go first would mean writing it twice.

## Consequences

- Connections are rewritten in JavaScript against a stable API. That is a large one-time cost, but afterwards
  anyone can add one without changing Glossa.
- The `glossa` API becomes a promise to authors: it is versioned (`apiVersion` in `plugin.json`), and breaking
  changes need a new version.
- A safe API limits what plugins can do: no custom drawing, no arbitrary file access, no hosts that aren't
  declared. This is deliberate.
- Some of Glossa's code is now JavaScript in the core. Tests run plugins against fakes as before, with no real
  network.
- The store needs a maintainer to review pull requests.
