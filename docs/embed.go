// Package docs embeds the guides the in-app assistant reads when the person asks it to write a plugin or a
// theme, so the binary never reads the repository at run time.
package docs

import _ "embed"

// Plugins is plugins.md, the guide to writing a plugin.
//
//go:embed plugins.md
var Plugins string

// Themes is themes.md, the guide to writing a theme.
//
//go:embed themes.md
var Themes string

// GlossaTypes is glossa.d.ts, the types of everything a plugin can call.
//
//go:embed glossa.d.ts
var GlossaTypes string
