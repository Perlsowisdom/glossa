# Themes

A theme is a plugin of kind `theme` (ADR 0017). It restyles Glossa by setting **design tokens**: the CSS custom
properties at the top of `frontend/src/style.css`. It has no code and asks for no permissions.

## What a theme folder holds

```
my-theme/
  plugin.json     { "id": "my-theme", "kind": "theme", "theme": "theme.css", ... }
  theme.css
  fonts/Inter.woff2     (optional, bundled fonts only)
```

Install it from Settings → Plugins → "Install from file". It shows as "Not reviewed", and then appears in
Settings → Appearance, where choosing it applies it at once. The choice is kept on this device.

Themes are also in Settings → Plugins, under Installed, each with a switch of its own. A theme is switched on when it
is installed. While the **Use plugins and themes** switch at the top of that page is off, no theme is applied and
Glossa shows its own colours; turning the switch back on applies the chosen theme again.

Themes from the store are listed on Find new plugins (filter: Themes). A store theme is not marked
"Not reviewed", because a person at Glossa reviewed its listing. See `plugins.md`, "Managing plugins and themes".

## What Glossa keeps from the stylesheet

Glossa reads the stylesheet when the theme is installed and **drops everything else**, then lists what it
dropped on the install screen. Kept:

- Rules whose selector is one of these, setting only the tokens below (and `color-scheme: light` or `dark`):
  - `:root`
  - `:root[data-theme="light"]` and `:root[data-theme="dark"]`
  - `:root:not([data-theme="light"])` (used with the dark media query)
  - `:root[data-contrast="more"]`, also with a light or dark selector
- `@media (prefers-color-scheme: dark)`, `@media (prefers-color-scheme: light)` and
  `@media (prefers-contrast: more)` around those rules.
- `@font-face` for font files inside the theme folder (`.woff2`, `.woff`, `.ttf`, `.otf`; up to 2 MB each and 6
  fonts). Glossa puts the font bytes in the stylesheet itself, so nothing is fetched.

Dropped: every other selector or property, `@import`, any `url()` that is not a bundled font file, `expression`,
scripts, and any value that is not a plain colour, size or font name. A theme sends nothing anywhere.

## The tokens

Glossa's own stylesheet is the reference: each token below is set in its first `:root` block, and the dark
theme sets the same names. A test checks that this list and `style.css` match.

| Token | What it colours |
| --- | --- |
| `--bg` | The page behind everything |
| `--panel` | Side panels and cards |
| `--fg` | Ordinary text |
| `--muted` | Secondary text and hints |
| `--line` | Borders and dividers |
| `--accent` | Links, selected items and the main colour |
| `--accent-fg` | Text on top of the accent |
| `--focus` | The outline that shows where the keyboard is |
| `--ok` | Success text and icons |
| `--ok-bg` | Success notices' background |
| `--warn` | Warning text |
| `--warn-bg` | Warning notices' background |
| `--bad` | Error text and delete buttons |
| `--bad-bg` | Error notices' background |
| `--mark` | Search matches |
| `--reading` | The font family for reading text (a font stack, not a colour) |
| `--rail-bg` | The strip of icons at the left |
| `--rail-hover` | An icon in that strip under the pointer |
| `--rail-on` | The icon of the page you are on |
| `--tip-bg` | Tooltip background |
| `--tip-fg` | Tooltip text |
| `--fill` | The filled part of a switch and other filled controls |
| `--fill-fg` | Text on a filled control |
| `--fill-soft` | A soft version of the fill (selected chips) |
| `--fill-soft-fg` | Text on the soft fill |
| `--track` | A switch that is off |
| `--knob` | The knob of a switch |
| `--well` | The groove of a segmented control |
| `--well-on` | The chosen segment in that groove |
| `--hover` | The shade over a row under the pointer |
| `--shadow-sm` | The small shadow under cards |
| `--chip-bg` | Tag and chip background |
| `--chip-line` | Tag and chip border |
| `--chip-line-hover` | Tag and chip border under the pointer |
| `--ghost-hover` | The shade of a plain button under the pointer |
| `--verse` | Verse numbers and Bible references |
| `--faint` | The faintest text (placeholders, saved times) |
| `--saved` | The "Saved" mark |
| `--quote-bg` | Block quotes and quoted passages |
| `--text` | Text inside the editor |
| `--pop-bg` | Menus and popovers |
| `--pop-line` | The border of menus and popovers |
| `--pop-shadow` | The shadow under menus and popovers |
| `--bar-bg` | The bar above a page |
| `--bar-line` | The line under that bar |
| `--hl-yellow` | Yellow highlight dot |
| `--hl-green` | Green highlight dot |
| `--hl-blue` | Blue highlight dot |
| `--hl-pink` | Pink highlight dot |
| `--hl-purple` | Purple highlight dot |
| `--hl-orange` | Orange highlight dot |
| `--hl-yellow-bg` | Yellow highlight fill |
| `--hl-green-bg` | Green highlight fill |
| `--hl-blue-bg` | Blue highlight fill |
| `--hl-pink-bg` | Pink highlight fill |
| `--hl-purple-bg` | Purple highlight fill |
| `--hl-orange-bg` | Orange highlight fill |

## Asking the assistant to write one

The in-app assistant (Settings → Your data → Assistant model) can write a theme. Ask in the chat, for example "make a theme in soft
greens with a larger reading font". The assistant reads Glossa's theme guide only when it needs it; the chat shows
that as a line you can open to see exactly what was sent (about 8 KB).

The result is a draft card with the name, the files (folded away until you open them), the check's findings, and
**Install draft**, **Save as…** (a folder or a `.zip`) and **Copy**. The check is the stylesheet check described above,
and it installs nothing. **Install draft** opens the usual install screen, marked **Not reviewed**, and nothing is
installed until you press Install. The theme is then switched on, as every installed theme is, and shows in Settings
→ Appearance. The assistant only writes drafts: it cannot install, turn on or grant anything.

## A small example

```css
:root {
  --bg: #f4f8fb;
  --panel: #e6eef5;
  --accent: #1d5c8a;
}
@media (prefers-color-scheme: dark) {
  :root:not([data-theme="light"]) { --bg: #0e1a24; --panel: #14232f; --accent: #6fb0e0; }
}
:root[data-theme="dark"] { --bg: #0e1a24; --panel: #14232f; --accent: #6fb0e0; }
```
