# T122: The pen-nib logo

User request (21 Dec, relayed): replace Glossa's logo with the fountain-pen nib and cross. The name stays Glossa.

## Sources

The user's approved files, in `C:\Users\perlj\Documents\Claude\Projects\Logos\glossa-logos\nib\`. Copy them into
`build/icon/`; never edit them:

- `nib-icon.svg`: the app icon (navy tile #14213D, gold nib #F1D023), used above 24 px.
- `nib-icon-small.svg`: the simpler icon for 16, 20 and 24 px.
- `nib-mark.svg`: the nib alone, transparent, navy #14213D; gold #F1D023 on dark backgrounds.

## What to change

The pipeline today: `build/icon/` holds the approved `glossa-icon.svg`, `glossa-icon-small.svg`, `glossa-icon.ico` and
`png/glossa-icon-<size>.png`, and `tools/genassets` (run `cd tools && go run ./genassets ..`) writes from them:
`build/windows/icon.ico`, `build/appicon.png`, `build/darwin/icon.icns`, the MSIX tiles in `build/msix/Assets`, and
`docs/store/logo-*.png`. `scripts/package-linux.sh` reads `build/icon/png/glossa-icon-<size>.png` directly.

1. Replace the sources: put the three nib SVGs in `build/icon/` as `glossa-icon.svg`, `glossa-icon-small.svg` and
   `glossa-mark.svg` (so no script needs new paths), and record in a short `build/icon/README.md` where they came from.
2. Make the PNGs and the .ico from the SVGs, reproducibly: add an SVG step to `tools/genassets` (or a sibling tool in
   `tools/`) that renders the SVGs with a permissive Go rasterizer (for example `github.com/srwiley/oksvg` +
   `rasterx`, BSD-3-Clause; the tools module is separate, so the app gains no dependency). It writes every
   `build/icon/png/glossa-icon-<size>.png` that exists now (16 to 2160), using the small SVG for 16, 20 and 24, keeps
   the rounded corners transparent, and builds `build/icon/glossa-icon.ico` with 16, 20, 24, 32, 48, 64, 128 and 256
   (PNG-compressed entries are fine). Then genassets writes everything else as today. Update genassets' comments
   (they say the sources are never edited and the ico is copied as is) and its wide-tile background colour from #0A1E38
   to the new navy #14213D.
3. Run it and commit the regenerated files.
4. Inside the app: the favicon in `frontend/src/index.html` is still an old "G" mark; replace it with the small nib
   icon as an inline SVG data URL. If the About page (`frontend/src/views/settings.ts`, aboutPage) or the start
   screen shows no logo, add the nib mark to About, beside the name: navy in the light theme, gold in the dark theme
   (CSS `currentColor` with a theme variable; check how themes set colours in `style.css`).
5. README: if it shows no logo, add the mark at the top (`docs/` image path, sized about 96 px).
6. Remove old logo files nothing uses any more (check with `git grep` before deleting).
7. THIRD-PARTY-NOTICES: only if it lists the tools module's dependencies.

## Rules

- Work only in this worktree; commit on branch `t122`; never push; never commit `frontend/dist`.
- `gofmt` and `go vet` for the tools module (`cd tools && go vet ./...`); a test only if the tool gains real logic
  beyond calling the rasterizer.
- Do not run `wails build`; the coordinator builds and checks the Windows exe after the merge.
- Report: commits, how the PNGs and ico are made, which files changed and which were removed, follow-ups. Say if any
  size looks wrong when you open the PNGs (look at 16, 24, 32 and 256 with the Read tool).
