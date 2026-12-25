<img src="docs/store/logo-300.png" alt="Glossa logo: a pen nib with a cross" width="96" height="96">

# Glossa

A free, open-source Bible study app for Windows, macOS and Linux: fast, offline-first, and drivable by both people and AI agents. Glossa was called Xegesis until version 0.4.

Glossa keeps your library, notes and sermons on your own computer in open formats. It has no accounts and no telemetry; the few features that use the internet are off until you turn them on (see [what Glossa sends](docs/privacy.md)).

Status: under active development. Windows, macOS and Linux (x86-64) are released together.

## Installing (Windows)

- **Microsoft Store**: search for Glossa once it is listed there. The Store installs updates.
- **Direct download**: take `Glossa-<version>-windows-x64-setup.exe` from the [Releases page](https://github.com/Perlsowisdom/glossa/releases). It installs for your user only (no administrator prompt). The setup is not code-signed, so Windows SmartScreen may ask you to confirm: choose More info, then Run anyway. Compare the file with `SHA256SUMS` on the release page if you like. This build can check for updates once a day, but only if you turn that on; each update is verified with the project's own signature before it runs.

Uninstall it from Windows Settings, Apps. Your library (`%APPDATA%\Glossa`) is kept unless you tick "Also remove my library".

## Installing (macOS)

Take `Glossa-<version>-macos-universal.dmg` from the [Releases page](https://github.com/Perlsowisdom/glossa/releases). It runs natively on Apple Silicon and Intel Macs with macOS 11 or later. Open the disk image and drag Glossa onto Applications.

Glossa is not signed by an Apple Developer account yet, so macOS asks before the first open. Do this once:

1. In Applications, right-click (or Control-click) Glossa, choose **Open**, then **Open** again.
2. If there is no Open button, try to open Glossa once, then go to **System Settings, Privacy & Security**, scroll down to "Glossa was blocked" and choose **Open Anyway**.
3. As a last resort, in Terminal: `xattr -dr com.apple.quarantine /Applications/Glossa.app`

You can compare the file with `SHA256SUMS` on the release page. Your library is in `~/Library/Application Support/Glossa`; Claude Code and Codex are found in the usual places (`~/.local/bin`, Homebrew, nvm). An unsigned app cannot replace itself, so updates on macOS are a download: if you turn on update checks, Glossa tells you when a new version is out and opens its download page; drag the new Glossa onto Applications again, and your library is kept. Uninstall by moving Glossa to the Bin (and, if you want, deleting that folder).

## Installing (Linux)

Glossa is built for 64-bit Intel/AMD (x86-64) Linux. Take one of these from the [Releases page](https://github.com/Perlsowisdom/glossa/releases):

- **Debian, Ubuntu and relatives** (Linux Mint, Pop!_OS and so on): `Glossa-<version>-linux-amd64.deb`. Open a terminal where you saved it and run `sudo apt install ./Glossa-<version>-linux-amd64.deb`. This also installs the libraries Glossa needs (GTK 3 and WebKitGTK 4.1) and adds Glossa to your application menu. It needs Ubuntu 22.04 or later, or Debian 12 or later.
- **Any other distribution**: `Glossa-<version>-linux-amd64.tar.gz`. Unpack it (`tar xzf Glossa-<version>-linux-amd64.tar.gz`) and run `./glossa` from the new folder. `README-linux.txt` inside says how to add it to your menu. You need GTK 3 and WebKitGTK 4.1 from your distribution (Fedora: `gtk3` and `webkit2gtk4.1`; Arch: `gtk3` and `webkit2gtk-4.1`; openSUSE: `libgtk-3-0` and `libwebkit2gtk-4_1-0`) and a glibc as new as Ubuntu 22.04's.

You can compare the file with `SHA256SUMS` on the release page. There is no AppImage or Flatpak yet. Your library is in `$XDG_CONFIG_HOME/Glossa`, which is `~/.config/Glossa` unless you have set that variable; Claude Code and Codex are found in the usual places (`~/.local/bin`, `/usr/local/bin`, npm's global folder, nvm). Glossa cannot replace itself on Linux, so updates are a download: if you turn on update checks, Glossa tells you when a new version is out and opens its download page; install the new `.deb` the same way (or unpack the new archive over the old program), and your library is kept. Uninstall with `sudo apt remove glossa` (or delete the unpacked folder); that keeps your library, and you can delete `~/.config/Glossa` as well if you want it gone.

## Coming from Xegesis

Glossa is the new name of Xegesis. Nothing of yours is lost when you install it:

- **Your library folder** `%APPDATA%\Xegesis` is renamed to `%APPDATA%\Glossa` the first time Glossa starts. It is one rename, never a copy; if it cannot be renamed (Xegesis is still running, say) Glossa keeps using the old folder and writes why to its log. A `Glossa` folder that already exists is never overwritten.
- **Books you added** stay in `Documents\Xegesis Library`; Glossa keeps using that folder if it is the only one there. Library folders marked by Xegesis, and exports and backups made by it, are still recognised.
- **Saved keys** (AI assistant, Bible sources) are read from the old keychain entry the first time they are needed and saved under the new one. Window and view settings are carried over too.
- **Environment variables** `XEGESIS_*` still work as a fallback for the matching `GLOSSA_*` name (for example `GLOSSA_LIBRARY`, `GLOSSA_KEYRING_SERVICE`, `GLOSSA_UPDATE_KEY`). The new name wins when both are set.
- **The setup** offers to remove an installed Xegesis (silently when it runs as an update). The command-line tool is now `glossa` (it was `xegesis`).

## Building

Needs Go (see `go.mod`). On Linux, also `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`; `scripts/package-linux.sh` builds the `.deb` and `.tar.gz`. On macOS, `scripts/package-macos.sh`
builds the universal app and disk image (to build just the binary, set
`CGO_LDFLAGS="-framework UniformTypeIdentifiers"`).

```sh
go test ./...
go build ./cmd/glossa                                       # CLI
npm ci --prefix frontend && npm run build --prefix frontend # the interface, which the desktop app embeds
go build -tags desktop,production -o glossa-desktop ./app   # desktop app (add ,webkit2_41 on Linux)
```

Release builds (setup, Store package, macOS disk image and Linux packages) are made by `scripts/package-nsis.ps1`, `scripts/package-msix.ps1`, `scripts/package-macos.sh` and `scripts/package-linux.sh`; `docs/releasing.md` has the whole process. `go run ./cmd/glossa version` prints the version a build was stamped with.

## Using the CLI

Everything Glossa does is a command. The CLI, the desktop app and the JSON channel all run the same ones.

```sh
glossa commands                                    # list commands with their parameters
glossa run verse.parse '{"ref":"Rom 8:28-30"}'
glossa run note.create '{"body":"All things work together","ref":"Rom 8:28"}'
glossa run history.list '{"object_type":"notes","object_id":"<id>"}'
glossa serve                                       # one JSON request per line on stdin
```

The library lives in your user config folder (`Glossa/library.db`); set `GLOSSA_LIBRARY` or `-library` to use another.

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) and [AGENTS.md](AGENTS.md) first. Glossa is designed clean-room from public sources: contributions must not use or copy any commercial Bible software.

## Licence

Glossa is licensed under the GNU Affero General Public License, version 3 only (AGPL-3.0-only): see [LICENSE](LICENSE). Plugins that talk to Glossa only through the documented plugin interface are not covered by the AGPL and may use any licence: see [LICENSE-EXCEPTION.md](LICENSE-EXCEPTION.md).

Writing a plugin? Start with [the tutorial](docs/plugin-tutorial.md).

These parts are licensed under Apache-2.0, so plugin authors can copy them freely: the built-in plugins in `plugins/` ([plugins/LICENSE](plugins/LICENSE)), `docs/glossa.d.ts`, and the example plugins. [NOTICE](NOTICE) lists them, and [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) lists the software built into Glossa and its licences.

Versions 0.4.0-alpha to 0.12.0-alpha were released under MIT OR Apache-2.0 and stay available under those terms. The new licence applies from the next release.

Contributions need a signed contributor agreement: see [CLA.md](CLA.md) and [CONTRIBUTING.md](CONTRIBUTING.md).
