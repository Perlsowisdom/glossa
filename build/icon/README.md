# Icon sources

The pen nib with a cross, approved by the user (task T122). The SVGs are copies of the files in the user's
`glossa-logos/nib/` folder; only the line endings differ.

| File here | Original | Use |
| --- | --- | --- |
| `glossa-icon.svg` | `nib-icon.svg` | the app icon, above 24 px |
| `glossa-icon-small.svg` | `nib-icon-small.svg` | 16, 20 and 24 px |
| `glossa-mark.svg` | `nib-mark.svg` | the nib alone: navy #14213D, or gold #F1D023 on dark backgrounds |

`png/` and `glossa-icon.ico` are generated from the SVGs, so don't edit them: run `cd tools && go run ./genassets ..`.
