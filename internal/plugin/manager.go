package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/picture"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// installState is install.json, kept next to a plugin's files on this device. It is not part of the plugin.
type installState struct {
	Enabled     bool     `json:"enabled"`
	NotReviewed bool     `json:"not_reviewed"`
	BuiltIn     bool     `json:"built_in"`
	Granted     []string `json:"granted"`
	InstalledAt int64    `json:"installed_at"`
	// AskedPort is the one port on this computer the person allowed by typing an address (see "loopback"
	// fields). It counts as a net:loopback permission for as long as the plugin asked for net:loopback:ask.
	AskedPort int `json:"asked_port,omitempty"`
}

// Manager holds the installed plugins of this device (under the app's data folder, never in the library) and
// the runtimes of the ones that are on.
type Manager struct {
	dir     string
	secrets secrets.Store
	reg     *command.Registry
	builtin fs.FS // the plugins that ship with Glossa: one folder each, with plugin.json
	// Emit tells the interface something changed (event "plugin:changed" with the plugin's id). Optional.
	Emit func(event string, data any)
	// Net and Limits tune the plugins' runtimes; zero values are the defaults.
	Net    NetConfig
	Limits Limits
	// BooksInto is the folder books a plugin adds are copied into; empty is the library folder in Documents (tests name one).
	BooksInto string
	// TextGate makes the licence gate for the text glossa.text gives a plugin (the one MCP and the local API use). Without it a plugin gets no text.
	TextGate func(reg *command.Registry, env *command.Env) ResultGate
	// FileGate makes the licence check for a book's whole file (books.file). Without it a plugin gets no file.
	FileGate func(reg *command.Registry, env *command.Env) FileGate
	// Open shows a place in the window for glossa.ui.open (the local API's open). Without it ui.open has nowhere to show it.
	Open func(ctx context.Context, target map[string]any) error
	// OpenBrowser opens an address in the web browser for a plugin's sign-in (the app sets it). Without it a plugin cannot sign in.
	OpenBrowser func(ctx context.Context, url string) error
	// Store says where the store's list comes from; the zero value is the real store.
	Store StoreConfig

	prepMu   sync.Mutex
	prepared map[*store.Store]bool // the libraries Prepare has run for in this session

	mu      sync.Mutex
	rts     map[string]*loaded
	ready   map[string]bool
	calls   map[string]*pendingCall
	callSeq int

	// readingChanged: the calls are spaced out (debouncer), run on their own goroutines, and end with the manager.
	reading *debouncer
	rctx    context.Context
	rcancel context.CancelFunc
	rwg     sync.WaitGroup
}

// syncCallLimit is how long one call to a sync plugin may go on without finishing: a big file moves to a slow USB drive or a
// cloud folder that is itself syncing.
const syncCallLimit = 10 * time.Minute

type loaded struct {
	rt    *Runtime
	store *store.Store
}

// NewManager makes a manager that keeps plugins in dir. builtin may be nil.
func NewManager(dir string, s secrets.Store, reg *command.Registry, builtin fs.FS) *Manager {
	rctx, rcancel := context.WithCancel(context.Background())
	return &Manager{dir: dir, secrets: s, reg: reg, builtin: builtin, Limits: DefaultLimits,
		rts: map[string]*loaded{}, ready: map[string]bool{}, calls: map[string]*pendingCall{}, prepared: map[*store.Store]bool{},
		reading: newDebouncer(ReadingWindow), rctx: rctx, rcancel: rcancel}
}

// Close stops every running plugin.
func (m *Manager) Close() {
	m.rcancel()
	m.reading.close()
	m.mu.Lock()
	rts := m.rts
	m.rts = map[string]*loaded{}
	m.mu.Unlock()
	for _, l := range rts {
		l.rt.Close()
	}
	m.rwg.Wait()
}

// entry is an installed plugin.
type entry struct {
	Manifest Manifest
	State    installState
	Dir      string
}

func (m *Manager) pluginDir(id string) string { return filepath.Join(m.dir, id) }

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (m *Manager) load(id string) (entry, error) {
	if !idRe.MatchString(id) {
		return entry{}, command.Errorf("not_found", "there is no plugin %q", id)
	}
	dir := m.pluginDir(id)
	var e entry
	e.Dir = dir
	data, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return e, command.Errorf("not_found", "there is no plugin %q", id)
	}
	if e.Manifest, err = ParseManifest(data); err != nil {
		return e, err
	}
	_ = readJSON(filepath.Join(dir, "install.json"), &e.State)
	return e, nil
}

func (m *Manager) save(e entry) error {
	b, _ := json.MarshalIndent(e.State, "", "  ")
	return os.WriteFile(filepath.Join(e.Dir, "install.json"), b, 0o644)
}

// installed lists the installed plugins, ordered by name.
func (m *Manager) installed() []entry {
	var out []entry
	items, _ := os.ReadDir(m.dir)
	for _, it := range items {
		if !it.IsDir() || strings.HasPrefix(it.Name(), ".") {
			continue
		}
		if e, err := m.load(it.Name()); err == nil {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Manifest.Name) < strings.ToLower(out[j].Manifest.Name)
	})
	return out
}

// grantedNow is what the plugin may do now: what the person approved, and the one port they typed.
func (e entry) grantedNow() []string {
	out := append([]string(nil), e.State.Granted...)
	if e.State.AskedPort > 0 && slices.Contains(out, PermLoopbackAsk) {
		out = append(out, fmt.Sprintf("net:loopback:%d", e.State.AskedPort))
	}
	return out
}

// Info is a plugin as the interface shows it.
type Info struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Version     string        `json:"version"`
	Author      string        `json:"author"`
	Licence     string        `json:"licence"`
	Kind        Kind          `json:"kind" enum:"connection,tool,sync,theme"`
	Description string        `json:"description,omitempty"`
	Sends       string        `json:"sends,omitempty" desc:"One plain sentence: exactly what it sends and where"`
	Enabled     bool          `json:"enabled"`
	NotReviewed bool          `json:"not_reviewed" desc:"Installed from a file, not from the reviewed store"`
	BuiltIn     bool          `json:"built_in" desc:"Came with Glossa"`
	Permissions []string      `json:"permissions" desc:"What it can do, in plain words"`
	Status      string        `json:"status,omitempty" enum:"stopped" desc:"stopped when Glossa stopped it"`
	StatusText  string        `json:"status_text,omitempty"`
	Menus       []Menu        `json:"menus,omitempty"`
	Card        *Card         `json:"card,omitempty"`
	CanSync     bool          `json:"can_sync" desc:"It joins Sync now and the sync when Glossa opens"`
	SyncWords   *SyncWords    `json:"sync_words,omitempty" desc:"The words of its sync button and switch, when they are not the usual ones"`
	Links       int           `json:"links" desc:"How many links to outside items it keeps"`
	Commands    []CommandInfo `json:"commands,omitempty" desc:"Commands it adds for other apps and AI tools; they are there only while it is on"`
}

func (m *Manager) info(ctx context.Context, env *command.Env, e entry) Info {
	i := Info{ID: e.Manifest.ID, Name: e.Manifest.Name, Version: e.Manifest.Version, Author: e.Manifest.Author, Licence: e.Manifest.Licence,
		Kind: e.Manifest.Kind, Description: e.Manifest.Description, Sends: e.Manifest.Sends, Enabled: e.State.Enabled, NotReviewed: e.State.NotReviewed, BuiltIn: e.State.BuiltIn,
		Permissions: DescribeManifestPerms(e.Manifest), Menus: e.Manifest.Menus, Commands: commandInfos(e.Manifest), Card: e.Manifest.Settings, SyncWords: e.Manifest.Sync,
		CanSync: slices.Contains(e.Manifest.Permissions, PermSync) && e.State.Enabled && !m.AllOff()}
	if env != nil && env.Store != nil {
		i.Links, _ = StoreLinks{Store: env.Store}.CountLinks(ctx, e.Manifest.ID)
	}
	m.mu.Lock()
	if l := m.rts[e.Manifest.ID]; l != nil {
		if why := l.rt.Stopped(); why != "" && why != "closed" {
			i.Status, i.StatusText = "stopped", "Stopped: "+why
		}
	}
	m.mu.Unlock()
	return i
}

// log sends a plugin's log line to Glossa's own log (the problem log keeps it on this computer).
func logLine(level, plugin, msg string) {
	switch level {
	case "error":
		slog.Error(msg, "plugin", plugin)
	case "warn":
		slog.Warn(msg, "plugin", plugin)
	default:
		slog.Info(msg, "plugin", plugin)
	}
}

type managerFolder struct {
	m *Manager
	s StoreSettings
}

// Path is the folder the person picked in the plugin's settings card.
func (f managerFolder) Path(ctx context.Context, id string) (string, error) {
	e, err := f.m.load(id)
	if err != nil || e.Manifest.Settings == nil {
		return "", err
	}
	vals, err := f.s.Load(ctx, id, "device")
	if err != nil {
		return "", err
	}
	for _, fld := range e.Manifest.Settings.Fields {
		if fld.Type == "folder" {
			var p string
			_ = json.Unmarshal(vals[fld.ID], &p)
			return p, nil
		}
	}
	return "", nil
}

type registryItems struct {
	reg *command.Registry
	env *command.Env
}

func (r registryItems) Run(ctx context.Context, id string, params any) (json.RawMessage, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	res, err := r.reg.Run(ctx, r.env, id, raw)
	if err != nil {
		var ce *command.Error
		if errors.As(err, &ce) {
			return nil, errors.New(ce.Message)
		}
		return nil, err
	}
	return json.Marshal(picture.Redact(res))
}

func (m *Manager) services(e entry, env *command.Env) *Services {
	id := e.Manifest.ID
	svc := &Services{Version: core.Version, Log: logLine, Net: m.Net,
		Changed: func(string) { m.invalidate(id) },
		Notice:  func(p, text string) { slog.Info("plugin notice: "+text, "plugin", p) },
		Redact: func() []string {
			v, _ := m.secrets.Get(SecretName(id))
			return append([]string{v}, OAuthRedact(m.secrets, id)...) // the key, and the sign-in's tokens
		},
	}
	svc.Open = m.Open
	svc.OpenBrowser = m.OpenBrowser
	svc.Secret = Secret{Store: m.secrets}
	if env != nil && env.Store != nil {
		st := StoreSettings{Store: env.Store}
		svc.Settings, svc.Folder = st, managerFolder{m, st}
		svc.Links = StoreLinks{Store: env.Store}
		svc.FileAllow = StoreFileAllow{Store: env.Store}
		if m.reg != nil {
			svc.Items = registryItems{m.reg, env}
			into := m.BooksInto
			if into == "" {
				into = os.Getenv(BooksIntoEnv)
			}
			svc.Books = registryBooks{reg: m.reg, env: env, into: into}
			if m.TextGate != nil {
				svc.Text = NewRegistryText(m.reg, env, m.TextGate(m.reg, env))
			}
			if m.FileGate != nil {
				svc.BookFiles = NewRegistryBookFiles(m.reg, env, m.FileGate(m.reg, env))
			}
		}
	}
	return svc
}

// runtime returns the running runtime of an enabled plugin, starting it if needed. A stopped plugin stays
// stopped until the person turns it off and on.
func (m *Manager) runtime(env *command.Env, id string) (*Runtime, error) {
	e, err := m.load(id)
	if err != nil {
		return nil, err
	}
	if e.Manifest.Kind == KindTheme {
		return nil, command.Errorf("bad_params", "%s is a theme and has no code", e.Manifest.Name)
	}
	if m.AllOff() {
		return nil, command.Errorf("off", "All plugins are turned off. Turn them back on in Settings → Plugins first.")
	}
	if !e.State.Enabled {
		return nil, command.Errorf("off", "%s is turned off. Turn it on in Settings → Plugins first.", e.Manifest.Name)
	}
	var st *store.Store
	if env != nil {
		st = env.Store
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if l := m.rts[id]; l != nil && l.store == st {
		if why := l.rt.Stopped(); why != "" {
			return nil, l.rt.stoppedError()
		}
		return l.rt, nil
	} else if l != nil {
		l.rt.Close()
		delete(m.rts, id)
	}
	code, err := readPluginFile(e.Dir, e.Manifest.Main, MaxCodeBytes)
	if err != nil {
		return nil, command.Errorf("failed", "%s: its code %s", e.Manifest.Name, err)
	}
	m2 := e.Manifest
	m2.Permissions = e.grantedNow() // only what the person approved
	lim := m.Limits
	if m2.Kind == KindSync && lim.Call < syncCallLimit {
		lim.Call = syncCallLimit // a 64 MB piece of a book to a slow drive or a cloud folder takes a while
	}
	rt, err := NewRuntime(m2, string(code), m.services(e, env), lim)
	if err != nil {
		return nil, command.Errorf("failed", "%s could not start: %v", e.Manifest.Name, err)
	}
	m.rts[id] = &loaded{rt: rt, store: st}
	return rt, nil
}

// allOffFile remembers, next to the plugins, that the person turned every plugin off at once. Each plugin's own
// switch is left alone, so turning them back on puts everything as it was.
func (m *Manager) allOffFile() string { return filepath.Join(m.dir, "all-off") }

// AllOff says whether every plugin and theme is turned off at once. While it is, no plugin code runs and no theme
// is applied.
func (m *Manager) AllOff() bool {
	_, err := os.Stat(m.allOffFile())
	return err == nil
}

func (m *Manager) setAllOff(off bool) error {
	if !off {
		if err := os.Remove(m.allOffFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(m.allOffFile(), []byte("1"), 0o644)
}

// stop closes a plugin's runtime.
func (m *Manager) stop(id string) {
	m.mu.Lock()
	l := m.rts[id]
	delete(m.rts, id)
	delete(m.ready, id)
	m.mu.Unlock()
	if l != nil {
		l.rt.Close()
	}
}

// invalidate forgets what ready() said, and tells the interface to ask again.
func (m *Manager) invalidate(id string) {
	m.mu.Lock()
	if id == "" {
		m.ready = map[string]bool{}
	} else {
		delete(m.ready, id)
	}
	emit := m.Emit
	m.mu.Unlock()
	if emit != nil {
		emit("plugin:changed", id)
	}
}

func (m *Manager) now() int64 { return time.Now().UnixMilli() }

// pluginError turns a plugin's failure into a command error with a plain message.
func pluginError(err error) error {
	var pe *Error
	if errors.As(err, &pe) {
		code := "plugin_error"
		if pe.Stopped {
			code = "plugin_stopped"
		}
		return command.Errorf(code, "%s", pe.Error())
	}
	return err
}

func (m *Manager) mustLoad(id string) (entry, error) {
	e, err := m.load(id)
	if err != nil {
		return e, err
	}
	return e, nil
}

var errNotFound = fmt.Errorf("not found")
