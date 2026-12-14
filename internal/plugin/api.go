package plugin

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"
)

// Services is what a plugin's glossa object reaches. Anything left nil is unavailable to the plugin.
type Services struct {
	// Version is the running Glossa's version (glossa.version, and the User-Agent).
	Version string
	// Log gets what the plugin logs and what goes wrong in it. Secrets never reach it (see logf).
	Log func(level, plugin, msg string)
	// Notice gets a notice the plugin made outside any call the person started.
	Notice func(plugin, text string)
	// Changed is called when the plugin says its state changed (glossa.ui.stateChanged), so menu entries that
	// depend on ready() are asked again.
	Changed func(plugin string)
	// Secrets that must never appear in a log line (the plugin's key, say).
	Redact func() []string

	// Open shows a place in Glossa's window (glossa.ui.open). The plugin host calls it only while the person is using the plugin.
	Open func(ctx context.Context, target map[string]any) error
	// OpenBrowser opens an address in the person's web browser (the sign-in page). Without it a plugin cannot sign in.
	OpenBrowser func(ctx context.Context, url string) error
	// OAuth tunes the sign-in (tests make the waits short).
	OAuth OAuthConfig

	Items     Items
	Books     Books
	Text      Text
	BookFiles BookFiles
	// FileAllow remembers the personal copies the person said "Always" to (books.file). Without it every personal copy is asked about.
	FileAllow FileAllow
	// ConfirmFile answers the confirmation about a personal copy instead of the person (tests only). It returns a Choice.
	ConfirmFile func(ctx context.Context, req ConfirmRequest) string
	Links       Links
	Settings    Settings
	Secret      Secret
	Folder      Folder
	Net         NetConfig
}

// logf logs one line with any secret taken out of it.
func (s *Services) logf(level, plugin, format string, a ...any) {
	if s == nil || s.Log == nil {
		return
	}
	msg := fmt.Sprintf(format, a...)
	if s.Redact != nil {
		for _, secret := range s.Redact() {
			if len(secret) >= 4 {
				msg = strings.ReplaceAll(msg, secret, "•••")
			}
		}
	}
	s.Log(level, plugin, msg)
}

// installGlossa builds the frozen glossa object and the few globals a plugin gets. It runs on the plugin's
// goroutine. The glossa object holds one function for every capability; the ones a plugin did not declare
// throw "This plugin didn't ask for ...", and api_test checks that glossa.d.ts lists exactly these.
func (r *Runtime) installGlossa() {
	vm := r.vm
	g := vm.NewObject()
	_ = g.Set("version", r.svc.Version)
	_ = g.Set("apiVersion", APIVersion)
	_ = g.Set("pluginId", r.m.ID)
	_ = g.Set("register", func(call goja.FunctionCall) goja.Value {
		o := call.Argument(0).ToObject(vm)
		if r.handlers != nil {
			panic(vm.NewTypeError("glossa.register can only be called once"))
		}
		r.handlers = o
		r.mu.Lock()
		for _, k := range o.Keys() {
			if _, ok := goja.AssertFunction(o.Get(k)); ok {
				r.names[k] = true
			}
		}
		r.mu.Unlock()
		return goja.Undefined()
	})
	_ = g.Set("log", func(call goja.FunctionCall) goja.Value {
		r.svc.logf("info", r.m.ID, "%s", joinArgs(call))
		return goja.Undefined()
	})

	ui := vm.NewObject()
	_ = ui.Set("notice", r.uiNotice)
	_ = ui.Set("dialog", r.uiDialog)
	_ = ui.Set("open", r.uiOpen)
	_ = ui.Set("stateChanged", func(goja.FunctionCall) goja.Value {
		if r.svc.Changed != nil {
			r.svc.Changed(r.m.ID)
		}
		return goja.Undefined()
	})
	_ = g.Set("ui", ui)

	r.installServices(g)
	r.installAuth(g)

	console := vm.NewObject()
	for _, level := range []string{"log", "info", "warn", "error", "debug"} {
		lv := level
		_ = console.Set(lv, func(call goja.FunctionCall) goja.Value {
			r.svc.logf(lv, r.m.ID, "%s", joinArgs(call))
			return goja.Undefined()
		})
	}
	_ = vm.GlobalObject().Set("console", console)
	_ = vm.GlobalObject().Set("glossa", g)
	freeze(vm, g)
	freeze(vm, console)
}

func joinArgs(call goja.FunctionCall) string {
	parts := make([]string, len(call.Arguments))
	for i, a := range call.Arguments {
		parts[i] = a.String()
	}
	return oneLine(strings.Join(parts, " "), 2000)
}

// freeze makes an object, and the objects it holds, read-only.
func freeze(vm *goja.Runtime, o *goja.Object) {
	for _, k := range o.Keys() {
		if c, ok := o.Get(k).(*goja.Object); ok {
			if _, isFn := goja.AssertFunction(c); !isFn {
				freeze(vm, c)
			}
		}
	}
	f, _ := goja.AssertFunction(vm.Get("Object").ToObject(vm).Get("freeze"))
	_, _ = f(goja.Undefined(), o)
}

// TrialLoad loads a plugin's code in a runtime with no permissions, to see that it starts. Its calls to
// glossa can only throw, so it touches nothing.
func TrialLoad(m Manifest, code string) error {
	m.Permissions = nil
	lim := DefaultLimits
	lim.Step = time.Second
	r, err := NewRuntime(m, code, &Services{Version: "trial"}, lim)
	if err != nil {
		return err
	}
	r.Close()
	return nil
}
