package plugin

import (
	"embed"
	"io/fs"
)

// The plugins that ship with Glossa live in the builtin folder, one folder each. They are installed from
// here, with no download, and can be removed and added back. Any is the first (T49, built from plugins/any by
// plugins/build.mjs); the other connections move into it one by one (T50 onward).
//
//go:embed all:builtin
var builtinFiles embed.FS

// BuiltIn is the folder of plugins that ship with Glossa.
func BuiltIn() fs.FS {
	sub, err := fs.Sub(builtinFiles, "builtin")
	if err != nil {
		return nil
	}
	return sub
}
