package plugin

import "github.com/dop251/goja"

// The capabilities a plugin can be given are added in step 2 (apis.go); until then the glossa object has none.
type (
	Items     interface{}
	Links     interface{}
	Settings  interface{}
	Secret    interface{}
	Folder    interface{}
	NetConfig struct{}
)

func (r *Runtime) installServices(g *goja.Object) {}

func checkTheme(dir string, m Manifest, r Report) Report { return r }
