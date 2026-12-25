package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/appdir"
	"github.com/Perlsowisdom/glossa/internal/cite"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

// Register adds the plugin.* commands and returns the manager. dir is where plugins are kept on this device
// (under the app's data folder); builtin holds the plugins that ship with Glossa (may be nil).
func Register(r *command.Registry, dir string, s secrets.Store, builtin fs.FS) *Manager {
	m := NewManager(dir, s, r, builtin)
	m.Net.HostMap = ParseHostMap(appdir.Getenv(HostMapEnv))
	m.Store = StoreConfigFromEnv()
	cite.SetProviders(r, m.CiteProviders)
	r.OnClose(m.Close)
	m.watchReading(r)
	defer m.syncAllCommands() // the commands of the plugins that are on
	r.Add(
		command.Define("plugin.list", "List the installed plugins and themes with their switches, what each can do in plain words, and the ones that come with Glossa and can be added back.", false, m.list),
		command.Define("plugin.check_file", "Check a plugin folder or .zip the person chose, and say what it is, what it asks for, what is wrong with it, and whether it is an update. Installs nothing.", false, m.checkFile),
		command.Define("plugin.install", "Install a plugin or theme from a folder or .zip after the person has seen what it asks for. It is installed turned off. Needs approved: true.", false, m.install),
		command.Define("store.index", "List the plugins and themes in the reviewed store, with whether each is installed, has an update, asks for more permissions in an update, or needs a newer Glossa. Fetches the store's list from GitHub; sends nothing about you.", false, m.storeIndex),
		command.Define("store.check", "Download one plugin or theme from the store, check its size and fingerprint against the reviewed list, and say what it is and what it asks for. Installs nothing.", false, m.storeCheck),
		command.Define("store.install", "Install or update a plugin or theme from the store after the person has seen what it asks for. It is installed turned off (an update keeps its switch, settings, key and links). Needs approved: true and the sha256 from store.check.", false, m.storeInstall),
		command.Define("plugin.add_back", "Put back a plugin that comes with Glossa and was removed. Nothing is downloaded.", false, m.addBack),
		command.Define("plugin.all_off", "Turn every plugin and theme off at once, or back on as each was. Each plugin's own switch is kept. While they are off no plugin runs.", false, m.allOff),
		command.Define("plugin.enable", "Turn an installed plugin or theme on.", false, m.enable),
		command.Define("plugin.disable", "Turn an installed plugin or theme off. Its settings, key and links are kept.", false, m.disable),
		command.Define("plugin.remove", "Remove a plugin: its code, settings and key. Its links are kept unless keep_links is false. Notes it made stay as ordinary notes.", true, m.remove),
		command.Define("plugin.card", "Show a plugin's settings card: its fields with their values (a key is only said to be saved), its buttons and its status lines.", false, m.card),
		command.Define("plugin.forget_files", "Forget the personal copies the person said Always to for a plugin (books.file), so it asks again.", true, m.forgetFiles),
		command.Define("plugin.set_setting", "Change one field of a plugin's settings card.", false, m.setSetting),
		command.Define("plugin.set_secret", "Save a plugin's key in the system keychain. It is never shown again.", false, m.setSecret),
		command.Define("plugin.clear_secret", "Remove a plugin's key from the system keychain.", false, m.clearSecret),
		command.Define("plugin.menu", "List the menu entries plugins add in one place (note, sermon, highlight, book or work) that can be used now.", false, m.menu),
		command.Define("plugin.invoke", "Run a plugin's menu entry or button. It returns what the plugin said (notices), or a question it wants the person to answer (answer it with plugin.reply).", false, m.invoke),
		command.Define("plugin.reply", "Answer a question a plugin asked, or close it without answering.", false, m.reply),
		command.Define("plugin.themes", "List the installed themes that are on, with their stylesheets cleaned to design tokens only.", false, m.themes),
	)
	return m
}

func (m *Manager) active(ctx context.Context, env *command.Env, id string) (entry, error) {
	e, err := m.load(id)
	if err != nil {
		return e, err
	}
	return e, nil
}

// list ---------------------------------------------------------------------------------------------------

// Included is a plugin that comes with Glossa and is not installed.
type Included struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
}

// ListOut is plugin.list's result.
type ListOut struct {
	Installed []Info     `json:"installed"`
	Included  []Included `json:"included" desc:"Came with Glossa and removed; Add back reinstalls with no download"`
	AllOff    bool       `json:"all_off" desc:"Every plugin and theme is turned off at once; their own switches are kept"`
}

func (m *Manager) list(ctx context.Context, env *command.Env, _ struct{}) (ListOut, error) {
	m.Prepare(ctx, env)
	out := ListOut{Installed: []Info{}, Included: []Included{}, AllOff: m.AllOff()}
	have := map[string]bool{}
	for _, e := range m.installed() {
		have[e.Manifest.ID] = true
		out.Installed = append(out.Installed, m.info(ctx, env, e))
	}
	for _, b := range m.builtins() {
		if !have[b.ID] {
			out.Included = append(out.Included, Included{ID: b.ID, Name: b.Name, Version: b.Version, Description: b.Description})
		}
	}
	return out, nil
}

// builtins lists the plugins in the embedded folder.
func (m *Manager) builtins() []Manifest {
	var out []Manifest
	if m.builtin == nil {
		return out
	}
	items, _ := fs.ReadDir(m.builtin, ".")
	for _, it := range items {
		if !it.IsDir() {
			continue
		}
		b, err := fs.ReadFile(m.builtin, it.Name()+"/plugin.json")
		if err != nil {
			continue
		}
		if mf, err := ParseManifest(b); err == nil {
			out = append(out, mf)
		}
	}
	return out
}

// check and install -------------------------------------------------------------------------------------------

// PathParams names a plugin folder or zip.
type PathParams struct {
	Path string `json:"path" required:"true" desc:"A plugin folder or a .zip file on this computer"`
}

// CheckOut is what plugin.check_file found.
type CheckOut struct {
	Report
	NotReviewed bool     `json:"not_reviewed" desc:"Always true for a file: only the store lists reviewed plugins"`
	Installed   bool     `json:"installed" desc:"A plugin with this id is installed already"`
	FromVersion string   `json:"from_version,omitempty" desc:"The installed version, when this is an update"`
	MorePerms   []string `json:"more_permissions,omitempty" desc:"What an update asks for that the installed version did not, in plain words"`
}

func (m *Manager) checkStaged(dir string, builtIn bool) CheckOut {
	rep := CheckWith(dir, CheckOptions{BuiltIn: builtIn})
	if rep.Problems == nil {
		rep.Problems = []string{}
	}
	if rep.Permissions == nil {
		rep.Permissions = []string{}
	}
	out := CheckOut{Report: rep, NotReviewed: !builtIn}
	if rep.Manifest.ID == "" || !idRe.MatchString(rep.Manifest.ID) {
		return out
	}
	if cur, err := m.load(rep.Manifest.ID); err == nil {
		out.Installed, out.FromVersion = true, cur.Manifest.Version
		old := map[string]bool{}
		for _, p := range cur.State.Granted {
			old[p] = true
		}
		for _, p := range rep.Manifest.Permissions {
			if !old[p] {
				out.MorePerms = append(out.MorePerms, DescribePerm(p))
			}
		}
		out.MorePerms = append(out.MorePerms, MoreOAuth(cur.Manifest.OAuth, rep.Manifest.OAuth)...)
	}
	return out
}

func (m *Manager) checkFile(_ context.Context, _ *command.Env, p PathParams) (CheckOut, error) {
	dir, err := m.stage(p.Path)
	if err != nil {
		return CheckOut{}, command.Errorf("bad_params", "%v", err)
	}
	defer os.RemoveAll(dir)
	return m.checkStaged(dir, false), nil
}

// InstallParams is what plugin.install takes.
type InstallParams struct {
	Path     string `json:"path" required:"true" desc:"A plugin folder or a .zip file"`
	Approved bool   `json:"approved" desc:"True once the person has seen the permissions and agreed. Without it nothing is installed"`
}

func (m *Manager) install(ctx context.Context, env *command.Env, p InstallParams) (Info, error) {
	if !p.Approved {
		return Info{}, command.Errorf("bad_params", "the person has to see what the plugin asks for and agree first")
	}
	dir, err := m.stage(p.Path)
	if err != nil {
		return Info{}, command.Errorf("bad_params", "%v", err)
	}
	defer os.RemoveAll(dir)
	return m.finish(ctx, env, dir, fromFile)
}

// origin is where an install came from. Only a file is "Not reviewed": the store lists reviewed plugins, and
// the ones that ship with Glossa are Glossa's own.
type origin int

const (
	fromFile origin = iota
	fromBuiltIn
	fromStore
)

func (m *Manager) finishInstall(ctx context.Context, env *command.Env, dir string, builtIn bool) (Info, error) {
	if builtIn {
		return m.finish(ctx, env, dir, fromBuiltIn)
	}
	return m.finish(ctx, env, dir, fromFile)
}

func (m *Manager) finish(ctx context.Context, env *command.Env, dir string, from origin) (Info, error) {
	builtIn := from == fromBuiltIn
	res := m.checkStaged(dir, builtIn)
	if !res.OK() {
		return Info{}, command.Errorf("bad_params", "it cannot be installed: %s", strings.Join(res.Problems, " "))
	}
	id := res.Manifest.ID
	state := installState{NotReviewed: from == fromFile, BuiltIn: builtIn, Granted: res.Manifest.Permissions, InstalledAt: m.now()}
	if res.Manifest.Kind == KindTheme {
		state.Enabled = true // a theme runs no code, and is only offered in Settings → Appearance
	}
	if cur, err := m.load(id); err == nil {
		state.Enabled = cur.State.Enabled // an update keeps its switch
		state.BuiltIn = cur.State.BuiltIn || builtIn
		state.AskedPort = cur.State.AskedPort
		m.stop(id)
		if err := removeDir(m.pluginDir(id)); err != nil {
			return Info{}, err
		}
	}
	if err := os.Rename(dir, m.pluginDir(id)); err != nil {
		return Info{}, err
	}
	e, err := m.load(id)
	if err != nil {
		return Info{}, err
	}
	e.State = state
	if err := m.save(e); err != nil {
		return Info{}, err
	}
	m.syncCommands(id)
	m.invalidate(id)
	return m.info(ctx, env, e), nil
}

// IDParams names a plugin.
type IDParams struct {
	ID string `json:"id" required:"true" desc:"The plugin's id, from plugin.list"`
}

func (m *Manager) addBack(ctx context.Context, env *command.Env, p IDParams) (Info, error) {
	if m.builtin == nil {
		return Info{}, command.Errorf("not_found", "no plugin comes with Glossa under that name")
	}
	if _, err := fs.Stat(m.builtin, p.ID+"/plugin.json"); err != nil || !idRe.MatchString(p.ID) {
		return Info{}, command.Errorf("not_found", "no plugin comes with Glossa under that name")
	}
	if os.MkdirAll(m.dir, 0o755) != nil {
		return Info{}, command.Errorf("failed", "could not make the plugins folder")
	}
	dir, err := os.MkdirTemp(m.dir, ".staging-")
	if err != nil {
		return Info{}, err
	}
	defer os.RemoveAll(dir)
	if err := copyFS(m.builtin, p.ID, dir); err != nil {
		return Info{}, err
	}
	return m.finishInstall(ctx, env, dir, true)
}

// switches -------------------------------------------------------------------------------------------------

func (m *Manager) setEnabled(ctx context.Context, env *command.Env, id string, on bool) (Info, error) {
	e, err := m.load(id)
	if err != nil {
		return Info{}, err
	}
	if !on && e.State.Enabled && e.Manifest.Kind != KindTheme {
		m.callDisabled(ctx, env, id) // a plugin that asked to hear of it tidies up first
	}
	m.stop(id) // turning off and on also restarts a plugin that was stopped
	e.State.Enabled = on
	if err := m.save(e); err != nil {
		return Info{}, err
	}
	m.syncCommands(id) // a plugin's commands follow its switch
	if on && e.Manifest.Kind != KindTheme && !m.AllOff() {
		if _, err := m.runtime(env, id); err != nil {
			e.State.Enabled = false
			_ = m.save(e)
			m.syncCommands(id)
			return Info{}, err
		}
	}
	m.invalidate(id)
	return m.info(ctx, env, e), nil
}

// AllOffParams is what plugin.all_off takes.
type AllOffParams struct {
	Off bool `json:"off" desc:"True turns every plugin and theme off; false turns them back on as they were"`
}

// AllOffOut says where the master switch is now.
type AllOffOut struct {
	AllOff bool `json:"all_off"`
}

func (m *Manager) allOff(ctx context.Context, env *command.Env, p AllOffParams) (AllOffOut, error) {
	if err := m.setAllOff(p.Off); err != nil {
		return AllOffOut{}, command.Errorf("failed", "could not save the switch: %v", err)
	}
	defer m.syncAllCommands() // while every plugin is off, none of their commands is there
	if p.Off {
		for _, e := range m.installed() {
			m.stop(e.Manifest.ID) // closed without running any code of theirs
		}
	} else {
		m.Prepare(ctx, env)
		for _, e := range m.installed() {
			if e.State.Enabled && e.Manifest.Kind != KindTheme {
				_, _ = m.runtime(env, e.Manifest.ID) // a plugin that cannot start shows why on its page
			}
		}
	}
	m.invalidate("")
	return AllOffOut{AllOff: p.Off}, nil
}

// callDisabled lets a plugin that registered a disabled() handler run it when the person turns it off. It never
// fails the switch: a plugin that does not answer, or has stopped, is turned off all the same.
func (m *Manager) callDisabled(ctx context.Context, env *command.Env, id string) {
	rt, err := m.runtime(env, id)
	if err != nil || !rt.Has("disabled") {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := rt.Call(cctx, "disabled", nil); err != nil {
		logLine("warn", id, "its disabled() did not finish: "+err.Error())
	}
}

func (m *Manager) enable(ctx context.Context, env *command.Env, p IDParams) (Info, error) {
	m.Prepare(ctx, env)
	return m.setEnabled(ctx, env, p.ID, true)
}

func (m *Manager) disable(ctx context.Context, env *command.Env, p IDParams) (Info, error) {
	return m.setEnabled(ctx, env, p.ID, false)
}

// RemoveParams is what plugin.remove takes.
type RemoveParams struct {
	ID        string `json:"id" required:"true" desc:"The plugin's id"`
	KeepLinks *bool  `json:"keep_links,omitempty" desc:"Keep its links, so adding it back finds the same items (default true). False removes them"`
}

// RemoveOut says what was removed.
type RemoveOut struct {
	ID           string `json:"id"`
	LinksKept    int    `json:"links_kept"`
	LinksRemoved int    `json:"links_removed"`
}

func (m *Manager) remove(ctx context.Context, env *command.Env, p RemoveParams) (RemoveOut, error) {
	e, err := m.load(p.ID)
	if err != nil {
		return RemoveOut{}, err
	}
	keep := p.KeepLinks == nil || *p.KeepLinks
	m.stop(p.ID)
	out := RemoveOut{ID: p.ID}
	if env != nil && env.Store != nil {
		l := StoreLinks{Store: env.Store}
		n, _ := l.CountLinks(ctx, p.ID)
		if keep {
			out.LinksKept = n
		} else if err := l.RemoveAll(ctx, p.ID); err != nil {
			return out, err
		} else {
			out.LinksRemoved = n
		}
		if err := (StoreFileAllow{Store: env.Store}).Forget(ctx, p.ID); err != nil { // the books the person allowed it to send go with it
			return out, err
		}
		if err := (StoreSettings{Store: env.Store}).DeleteSettings(ctx, p.ID); err != nil {
			return out, err
		}
	}
	_ = m.secrets.Delete(OAuthSecretName(p.ID)) // a sign-in does not outlive its plugin (it is not revoked at the provider: the person can do that in their account)
	if err := m.secrets.Delete(SecretName(p.ID)); err != nil {
		return out, command.Errorf("failed", "could not update the system keychain: %v", err)
	}
	if err := removeDir(e.Dir); err != nil {
		return out, err
	}
	m.syncCommands(p.ID)
	m.invalidate(p.ID)
	return out, nil
}

// card ---------------------------------------------------------------------------------------------------

// CardField is a field of the settings card with its value.
type CardField struct {
	Field
	Value any  `json:"value,omitempty" desc:"The current value; not set for a key"`
	Set   bool `json:"set" desc:"For a key: whether one is saved. For other fields: whether they have a value"`
}

// CardOut is plugin.card's result.
type CardOut struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Fields       []CardField  `json:"fields"`
	Buttons      []Button     `json:"buttons"`
	Status       []StatusLine `json:"status" desc:"Lines the plugin shows under the fields"`
	Problem      string       `json:"problem,omitempty" desc:"Why the status could not be read, in a sentence"`
	AllowedBooks int          `json:"allowed_books,omitempty" desc:"How many personal copies the person said Always to for this plugin (books.file)"`
}

// StatusLine is one line of a card's status.
type StatusLine struct {
	Text string `json:"text"`
	Tone string `json:"tone,omitempty" enum:"ok,warn,problem"`
}

func (m *Manager) card(ctx context.Context, env *command.Env, p IDParams) (CardOut, error) {
	m.Prepare(ctx, env)
	e, err := m.load(p.ID)
	if err != nil {
		return CardOut{}, err
	}
	out := CardOut{ID: p.ID, Name: e.Manifest.Name, Fields: []CardField{}, Buttons: []Button{}, Status: []StatusLine{}}
	if env != nil && env.Store != nil {
		out.AllowedBooks = (StoreFileAllow{Store: env.Store}).Count(ctx, p.ID)
	}
	if e.Manifest.Settings != nil {
		device, library := map[string]json.RawMessage{}, map[string]json.RawMessage{}
		if env != nil && env.Store != nil {
			st := StoreSettings{Store: env.Store}
			device, _ = st.Load(ctx, p.ID, "device")
			library, _ = st.Load(ctx, p.ID, "library")
		}
		for _, f := range e.Manifest.Settings.Fields {
			if f.Hidden {
				continue
			}
			cf := CardField{Field: f}
			switch {
			case f.Type == "secret":
				v, err := m.secrets.Get(SecretName(p.ID))
				cf.Set = err == nil && v != ""
			default:
				vals := device
				if f.Scope == "library" {
					vals = library
				}
				if raw, ok := vals[f.ID]; ok {
					cf.Set = true
					_ = json.Unmarshal(raw, &cf.Value)
				}
			}
			out.Fields = append(out.Fields, cf)
		}
		out.Buttons = m.visibleButtons(ctx, env, e)
	}
	if e.State.Enabled && e.Manifest.Kind != KindTheme && !m.AllOff() {
		rt, err := m.runtime(env, p.ID)
		if err == nil && rt.Has("status") {
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			raw, err := rt.Call(cctx, "status", nil)
			if err != nil {
				out.Problem = pluginError(err).Error()
				var ce *command.Error
				if errors.As(pluginError(err), &ce) {
					out.Problem = ce.Message
				}
			} else {
				var lines []StatusLine
				if json.Unmarshal(raw, &lines) == nil {
					for _, l := range lines {
						if CheckWords("A status line", l.Text, 200) == "" {
							out.Status = append(out.Status, l)
						}
					}
				}
			}
		} else if err != nil {
			var ce *command.Error
			if errors.As(err, &ce) {
				out.Problem = ce.Message
			} else {
				out.Problem = err.Error()
			}
		}
	}
	return out, nil
}

func (m *Manager) field(id, key string) (entry, Field, error) {
	e, err := m.load(id)
	if err != nil {
		return e, Field{}, err
	}
	if e.Manifest.Settings != nil {
		for _, f := range e.Manifest.Settings.Fields {
			if f.ID == key {
				return e, f, nil
			}
		}
	}
	return e, Field{}, command.Errorf("not_found", "%s has no setting %q", e.Manifest.Name, key)
}

// SetSettingParams is what plugin.set_setting takes.
type SetSettingParams struct {
	ID    string          `json:"id" required:"true" desc:"The plugin's id"`
	Key   string          `json:"key" required:"true" desc:"The field's id from plugin.card"`
	Value json.RawMessage `json:"value" desc:"Text, true or false, or for a folder field the folder's path"`
}

func (m *Manager) setSetting(ctx context.Context, env *command.Env, p SetSettingParams) (CardOut, error) {
	m.Prepare(ctx, env)
	if env == nil || env.Store == nil {
		return CardOut{}, command.Errorf("unavailable", "settings need an open library")
	}
	_, f, err := m.field(p.ID, p.Key)
	if err != nil {
		return CardOut{}, err
	}
	var v any
	if err := json.Unmarshal(p.Value, &v); err != nil {
		return CardOut{}, command.Errorf("bad_params", "the value is not valid")
	}
	switch f.Type {
	case "secret":
		return CardOut{}, command.Errorf("bad_params", "a key is saved with plugin.set_secret")
	case "loopback":
		return m.setLoopback(ctx, env, p, f, v)
	case "folder":
		path, _ := v.(string)
		if st, err := os.Stat(path); path != "" && (err != nil || !st.IsDir()) {
			return CardOut{}, command.Errorf("bad_params", "that is not a folder on this computer")
		}
		if path != "" {
			abs, err := filepath.Abs(path)
			if err != nil {
				return CardOut{}, err
			}
			v = abs
		}
	default:
		if err := (fieldInfo{Field: f}).check(v); err != nil {
			return CardOut{}, command.Errorf("bad_params", "%v", err)
		}
	}
	scope := fieldInfo{Field: f}.scope()
	if f.Type == "folder" {
		scope = "device" // a folder is on this computer
	}
	st := StoreSettings{Store: env.Store}
	vals, err := st.Load(ctx, p.ID, scope)
	if err != nil {
		return CardOut{}, err
	}
	raw, _ := json.Marshal(v)
	vals[p.Key] = raw
	if err := st.Save(ctx, p.ID, scope, vals); err != nil {
		return CardOut{}, err
	}
	m.invalidate(p.ID)
	return m.card(ctx, env, IDParams{ID: p.ID})
}

// setLoopback saves the address of a program on this computer, and allows that one port. An empty address
// clears it and closes the port again.
func (m *Manager) setLoopback(ctx context.Context, env *command.Env, p SetSettingParams, f Field, v any) (CardOut, error) {
	e, err := m.load(p.ID)
	if err != nil {
		return CardOut{}, err
	}
	if !slices.Contains(e.State.Granted, PermLoopbackAsk) {
		return CardOut{}, command.Errorf("bad_params", "%s did not ask to talk to a program at an address you type", e.Manifest.Name)
	}
	typed, _ := v.(string)
	st := StoreSettings{Store: env.Store}
	vals, err := st.Load(ctx, p.ID, "device")
	if err != nil {
		return CardOut{}, err
	}
	port := 0
	if strings.TrimSpace(typed) == "" {
		delete(vals, p.Key)
	} else {
		clean, n, err := CleanLoopback(typed)
		if err != nil {
			return CardOut{}, command.Errorf("bad_params", "%v", err)
		}
		raw, _ := json.Marshal(clean)
		vals[p.Key], port = raw, n
	}
	if err := st.Save(ctx, p.ID, "device", vals); err != nil {
		return CardOut{}, err
	}
	m.stop(p.ID) // the new port is part of what the plugin may do, so it starts again with it
	e.State.AskedPort = port
	if err := m.save(e); err != nil {
		return CardOut{}, err
	}
	m.invalidate(p.ID)
	return m.card(ctx, env, IDParams{ID: p.ID})
}

// SecretParams carries a plugin's key.
type SecretParams struct {
	ID    string `json:"id" required:"true" desc:"The plugin's id"`
	Value string `json:"value" required:"true" desc:"The key; it goes to the system keychain and is never shown again"`
}

func (m *Manager) setSecret(ctx context.Context, env *command.Env, p SecretParams) (CardOut, error) {
	e, err := m.load(p.ID)
	if err != nil {
		return CardOut{}, err
	}
	if !slices.Contains(e.Manifest.Permissions, PermSecret) {
		return CardOut{}, command.Errorf("bad_params", "%s does not use a key", e.Manifest.Name)
	}
	v := strings.TrimSpace(p.Value)
	if v == "" || len(v) > 4096 {
		return CardOut{}, command.Errorf("bad_params", "the key is empty or too long")
	}
	if err := m.secrets.Set(SecretName(p.ID), v); err != nil {
		return CardOut{}, command.Errorf("failed", "could not save to the system keychain: %v", err)
	}
	m.invalidate(p.ID)
	return m.card(ctx, env, IDParams{ID: p.ID})
}

func (m *Manager) clearSecret(ctx context.Context, env *command.Env, p IDParams) (CardOut, error) {
	if _, err := m.load(p.ID); err != nil {
		return CardOut{}, err
	}
	if err := m.secrets.Delete(SecretName(p.ID)); err != nil {
		return CardOut{}, command.Errorf("failed", "could not update the system keychain: %v", err)
	}
	m.invalidate(p.ID)
	return m.card(ctx, env, IDParams{ID: p.ID})
}

// menus ----------------------------------------------------------------------------------------------------

// MenuParams asks for the entries of one place.
type MenuParams struct {
	Where  string `json:"where" required:"true" enum:"note,sermon,highlight,book,work" desc:"The menu: note, sermon, highlight, book or work (Documents)"`
	ItemID string `json:"item_id,omitempty" desc:"The note or sermon the menu was opened on, so an entry can say what applies to it (for example Update in Any)"`
}

// MenuEntry is one entry that can be used now.
type MenuEntry struct {
	Plugin     string `json:"plugin"`
	PluginName string `json:"plugin_name"`
	ID         string `json:"id"`
	Label      string `json:"label"`
	Action     string `json:"action,omitempty" enum:"sync" desc:"sync: the entry runs the plugin's sync and shows its summary"`
}

// MenuOut is plugin.menu's result.
type MenuOut struct {
	Entries []MenuEntry `json:"entries"`
}

func (m *Manager) menu(ctx context.Context, env *command.Env, p MenuParams) (MenuOut, error) {
	m.Prepare(ctx, env)
	out := MenuOut{Entries: []MenuEntry{}}
	if m.AllOff() {
		return out, nil
	}
	for _, e := range m.installed() {
		if !e.State.Enabled || e.Manifest.Kind == KindTheme {
			continue
		}
		var mine []Menu
		for _, mu := range e.Manifest.Menus {
			if slices.Contains(mu.Where, p.Where) {
				mine = append(mine, mu)
			}
		}
		if len(mine) == 0 {
			continue
		}
		usable := m.isReady(ctx, env, e, mine)
		for _, mu := range mine {
			if mu.When == "ready" && !usable {
				continue
			}
			label := mu.Label
			if mu.LinkedLabel != "" && p.ItemID != "" && hasLink(ctx, env, e.Manifest.ID, p.Where, p.ItemID) {
				label = mu.LinkedLabel
			}
			out.Entries = append(out.Entries, MenuEntry{Plugin: e.Manifest.ID, PluginName: e.Manifest.Name, ID: mu.ID, Label: label, Action: mu.Action})
		}
	}
	return out, nil
}

// hasLink says whether the plugin has a link on this device to the item (a note or a sermon).
func hasLink(ctx context.Context, env *command.Env, plugin, kind, item string) bool {
	l, err := StoreLinks{Store: env.Store}.Get(ctx, "device", plugin, kind, item)
	return err == nil && l != nil
}

// visibleButtons are the card's buttons that apply now: one with a condition shows only while ready() says so
// (or, for notReady, says no).
func (m *Manager) visibleButtons(ctx context.Context, env *command.Env, e entry) []Button {
	all := e.Manifest.Settings.Buttons
	conditional := false
	for _, b := range all {
		conditional = conditional || b.When != ""
	}
	if !conditional || !e.State.Enabled || e.Manifest.Kind == KindTheme || m.AllOff() {
		return append([]Button{}, all...)
	}
	ready := m.isReady(ctx, env, e, []Menu{{When: "ready"}})
	out := []Button{}
	for _, b := range all {
		if b.When == "" || (b.When == "ready") == ready {
			out = append(out, b)
		}
	}
	return out
}

// isReady says what the plugin's ready() answered, asking only when it has not been asked since its state
// changed. A plugin that cannot answer is not ready.
func (m *Manager) isReady(ctx context.Context, env *command.Env, e entry, mine []Menu) bool {
	needs := false
	for _, mu := range mine {
		needs = needs || mu.When == "ready"
	}
	if !needs {
		return true
	}
	id := e.Manifest.ID
	m.mu.Lock()
	v, ok := m.ready[id]
	m.mu.Unlock()
	if ok {
		return v
	}
	rt, err := m.runtime(env, id)
	if err != nil {
		return false
	}
	ans := false
	if rt.Has("ready") {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		raw, err := rt.Call(cctx, "ready", nil)
		cancel()
		ans = err == nil && string(raw) == "true"
	}
	m.mu.Lock()
	m.ready[id] = ans
	m.mu.Unlock()
	return ans
}

// calls ----------------------------------------------------------------------------------------------------

type pendingCall struct {
	inv    *Invocation
	rt     *Runtime
	plugin string
}

// InvokeParams is what plugin.invoke takes.
type InvokeParams struct {
	ID      string         `json:"id" required:"true" desc:"The plugin"`
	Handler string         `json:"handler" required:"true" enum:"menu,button,resolve" desc:"What to run: menu, button or resolve"`
	Arg     map[string]any `json:"arg,omitempty" desc:"For menu: {id, where, itemId}. For button: {id}"`
}

// CallOut is what a call has done so far.
type CallOut struct {
	Call    string          `json:"call,omitempty" desc:"Set while a question waits; answer it with plugin.reply"`
	Dialog  *DialogRequest  `json:"dialog,omitempty"`
	Confirm *ConfirmRequest `json:"confirm,omitempty" desc:"Set while Glossa asks whether a personal copy of a book may be sent; answer it with plugin.reply (confirm and choice)"`
	Notices []string        `json:"notices" desc:"Short notices the plugin made, in order"`
	Done    bool            `json:"done"`
	Result  json.RawMessage `json:"result,omitempty"`
}

func (m *Manager) invoke(ctx context.Context, env *command.Env, p InvokeParams) (CallOut, error) {
	m.Prepare(ctx, env)
	rt, err := m.runtime(env, p.ID)
	if err != nil {
		return CallOut{}, err
	}
	if p.Handler == "button" || p.Handler == "menu" {
		e, _ := m.load(p.ID)
		if err := checkDeclared(e.Manifest, p.Handler, p.Arg); err != nil {
			return CallOut{}, err
		}
	}
	inv, err := rt.Start(p.Handler, p.Arg, true)
	if err != nil {
		return CallOut{}, pluginError(err)
	}
	m.mu.Lock()
	m.callSeq++
	id := fmt.Sprintf("call-%d", m.callSeq)
	m.calls[id] = &pendingCall{inv: inv, rt: rt, plugin: p.ID}
	m.mu.Unlock()
	return m.pump(ctx, id)
}

// checkDeclared refuses a menu entry or button the plugin did not declare.
func checkDeclared(mf Manifest, handler string, arg map[string]any) error {
	id, _ := arg["id"].(string)
	if handler == "menu" {
		for _, mu := range mf.Menus {
			if mu.ID == id {
				return nil
			}
		}
		return command.Errorf("not_found", "%s has no menu entry %q", mf.Name, id)
	}
	if mf.Settings != nil {
		for _, b := range mf.Settings.Buttons {
			if b.ID == id {
				return nil
			}
		}
	}
	return command.Errorf("not_found", "%s has no button %q", mf.Name, id)
}

// pump collects a call's events until it asks a question or ends.
func (m *Manager) pump(ctx context.Context, id string) (CallOut, error) {
	m.mu.Lock()
	pc := m.calls[id]
	m.mu.Unlock()
	out := CallOut{Notices: []string{}}
	if pc == nil {
		return out, command.Errorf("not_found", "that question is no longer waiting")
	}
	finish := func() {
		m.mu.Lock()
		delete(m.calls, id)
		m.mu.Unlock()
		m.invalidate(pc.plugin)
	}
	for {
		ev, err := pc.inv.Next(ctx)
		if err != nil {
			finish()
			return out, pluginError(err)
		}
		switch ev.Kind {
		case "notice":
			out.Notices = append(out.Notices, ev.Text)
		case "confirm":
			out.Call, out.Confirm = id, ev.Confirm
			return out, nil
		case "dialog":
			out.Call, out.Dialog = id, ev.Dialog
			return out, nil
		case "done":
			finish()
			if ev.Err != nil {
				return out, pluginError(ev.Err)
			}
			out.Done, out.Result = true, ev.Result
			return out, nil
		}
	}
}

// ReplyParams is what plugin.reply takes.
type ReplyParams struct {
	Call    string          `json:"call" required:"true" desc:"The id of the plugin call that asked the question"`
	Dialog  int             `json:"dialog,omitempty" desc:"The question's number (for a plugin's form)"`
	Confirm int             `json:"confirm,omitempty" desc:"The number of the question Glossa asked about a personal copy"`
	Choice  string          `json:"choice,omitempty" enum:"once,always,no" desc:"The answer to that question; leave out for no"`
	Values  json.RawMessage `json:"values,omitempty" desc:"The answers by field id; leave out to close the question without answering"`
}

func (m *Manager) reply(ctx context.Context, env *command.Env, p ReplyParams) (CallOut, error) {
	m.mu.Lock()
	pc := m.calls[p.Call]
	m.mu.Unlock()
	if pc == nil {
		return CallOut{}, command.Errorf("not_found", "that question is no longer waiting")
	}
	var values json.RawMessage
	if len(p.Values) > 0 && string(p.Values) != "null" {
		values = p.Values
	}
	if p.Confirm > 0 {
		pc.rt.ReplyConfirm(p.Confirm, p.Choice)
	} else {
		pc.rt.ReplyDialog(p.Dialog, values)
	}
	return m.pump(ctx, p.Call)
}

// forgetFiles is plugin.forget_files: "Forget books you allowed" on a plugin's card.
func (m *Manager) forgetFiles(ctx context.Context, env *command.Env, p IDParams) (CardOut, error) {
	if _, err := m.load(p.ID); err != nil {
		return CardOut{}, err
	}
	if env == nil || env.Store == nil {
		return CardOut{}, command.Errorf("failed", "there is no library to forget them in")
	}
	if err := (StoreFileAllow{Store: env.Store}).Forget(ctx, p.ID); err != nil {
		return CardOut{}, err
	}
	return m.card(ctx, env, p)
}
