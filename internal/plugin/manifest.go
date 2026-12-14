// Package plugin is the plugin host (ADR 0017): it reads a plugin's plugin.json, checks a plugin folder,
// runs a plugin's JavaScript in a runtime that sees only a frozen glossa object, and holds the installed
// plugins and themes. Nothing in a plugin's runtime reaches files, the network, processes or the window
// except through a permission the plugin declared and the person approved.
package plugin

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Perlsowisdom/glossa/internal/cite"
	"github.com/Perlsowisdom/glossa/internal/command/core"
)

// APIVersion is the version of the glossa object that plugins are written against.
const APIVersion = 1

// Kind is what a plugin is.
type Kind string

const (
	KindConnection Kind = "connection"
	KindTool       Kind = "tool"
	KindTheme      Kind = "theme"
	// KindSync is a transport for device sync (ADR 0017): it keeps the encrypted sync files somewhere, and sees nothing else.
	KindSync Kind = "sync"
)

// BuiltInIDs are the ids of the plugins that ship with Glossa (ADR 0017). Only those plugins may use them.
var BuiltInIDs = []string{"any", "readwise", "obsidian", "zotero", "calibre", "bookfusion", "sync", "foldersync", "googledrive"}

// Menu is one entry a plugin adds to Glossa's menus.
type Menu struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Where []string `json:"where"`
	When  string   `json:"when,omitempty"` // "" (always) or "ready" (shown only when the plugin's ready() says yes)
	// LinkedLabel, when set, is the label for an item the plugin already has a link to (for example "Update in
	// Any" where Label is "Send to Any"). Glossa asks which label applies when a note's or sermon's menu opens.
	LinkedLabel string `json:"linkedLabel,omitempty"`
	// Action "sync" makes the entry run the plugin's sync (the same as Sync now) instead of its menu(), and show
	// the summary. Only for My work, and only for a plugin that can sync.
	Action string `json:"action,omitempty"`
}

// MenuPlaces are the places a menu entry can go.
var MenuPlaces = []string{"note", "sermon", "highlight", "book", "work"}

// Option is one choice of a select field.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Field is one line of a plugin's settings card.
type Field struct {
	ID      string   `json:"id"`
	Type    string   `json:"type"` // text, secret, select, checkbox, folder, loopback
	Label   string   `json:"label"`
	Help    string   `json:"help,omitempty"`
	Scope   string   `json:"scope,omitempty"` // device (the default) or library
	Options []Option `json:"options,omitempty"`
	Hidden  bool     `json:"hidden,omitempty"` // kept for the plugin, not drawn
}

// Button is a button on a plugin's settings card.
type Button struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// When is "" (always), "ready" (only while the plugin's ready() says yes) or "notReady" (only while it says no).
	When string `json:"when,omitempty"`
	// Action "syncAll" makes the button run the plugin's sync and ask it to look at everything again, not only what
	// changed (the sync's reason is "all"), and show the same summary as Sync now. Needs the sync permission.
	Action string `json:"action,omitempty"`
}

// CommandArg is one argument of a command a plugin adds.
type CommandArg struct {
	Type        string   `json:"type"` // string, number, integer or boolean
	Description string   `json:"description"`
	Required    bool     `json:"required,omitempty"`
	Enum        []string `json:"enum,omitempty"` // for a string: the values allowed
}

// Command is a command a plugin adds for other apps and AI tools to run. Glossa lists it as plugin.<pluginId>.<id>
// while the plugin is installed and on.
type Command struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	// Writes says the command changes the library, settings or files. A plugin with a permission that can change the library
	// is treated as writing whatever it says, because Glossa cannot see what its code does.
	Writes bool                  `json:"writes,omitempty"`
	Args   map[string]CommandArg `json:"args,omitempty"`
}

// Limits on the commands a plugin adds.
const (
	MaxCommands       = 20
	MaxCommandArgs    = 12
	MaxCommandDescLen = 300
)

// CommandWrites are the permissions that can change the library.
var CommandWrites = []string{PermItemsWrite, PermBooksAdd, PermLinks, PermReading, PermHighlightsEdit}

// SyncWords are the words and the default of a plugin that joins Sync now and the sync when Glossa opens, for one
// that does not "sync" in both directions (a plugin that only brings things in says "Import from X now").
type SyncWords struct {
	// Button is the card's button, such as "Import from Readwise now". The default is "Sync with <name> now".
	Button string `json:"button,omitempty"`
	// OpenLabel is the switch for the sync when Glossa opens. The default is "Sync with <name> when Glossa opens".
	OpenLabel string `json:"openLabel,omitempty"`
	// OnOpen says whether that switch starts on (the default) or off. The person can always change it.
	OnOpen *bool `json:"onOpen,omitempty"`
}

// Card is a plugin's settings card.
type Card struct {
	Fields  []Field  `json:"fields,omitempty"`
	Buttons []Button `json:"buttons,omitempty"`
}

// Manifest is plugin.json.
type Manifest struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Author      string   `json:"author"`
	Licence     string   `json:"licence"`
	MinGlossa   string   `json:"minGlossa"`
	APIVersion  int      `json:"apiVersion"`
	Kind        Kind     `json:"kind"`
	Permissions []string `json:"permissions"`
	Main        string   `json:"main,omitempty"`
	Theme       string   `json:"theme,omitempty"`
	Icon        string   `json:"icon,omitempty"`
	Description string   `json:"description,omitempty"`
	// Sends is one plain sentence saying exactly what the plugin sends and where. Settings → Privacy shows it.
	Sends    string     `json:"sends,omitempty"`
	Links    string     `json:"links,omitempty"` // "device" or "library", with the links permission
	Menus    []Menu     `json:"menus,omitempty"`
	Commands []Command  `json:"commands,omitempty"`
	Settings *Card      `json:"settings,omitempty"`
	Sync     *SyncWords `json:"sync,omitempty"`
	// OAuth declares the provider a plugin with the auth:oauth permission signs in to (ADR 0024).
	OAuth *OAuthDecl `json:"oauth,omitempty"`
}

var (
	idRe      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	semverRe  = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
	spdxRe    = regexp.MustCompile(`^[A-Za-z0-9.+-]+( (AND|OR|WITH) [A-Za-z0-9.+-]+)*$`)
	hostRe    = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$`)
	fieldIDRe = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
	// commandIDRe is a command's id and an argument's name: lowercase words and underscores.
	commandIDRe = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
)

// Limits on a plugin folder's files, in bytes.
const (
	MaxCodeBytes  = 1 << 20   // the main file
	MaxThemeBytes = 512 << 10 // a stylesheet
)

// Permission kinds, in the form plugin.json declares them.
const (
	PermItemsRead  = "items.read"
	PermItemsWrite = "items.write"
	PermLinks      = "links"
	PermFolder     = "folder"
	// PermFolderRead lets a plugin list and read files in one folder the person chose, and nothing more: it cannot write there.
	PermFolderRead = "folder:read"
	// PermBooksAdd lets a plugin hand Glossa a book file to add to the library, as if the person had added it. It cannot change or remove a book.
	PermBooksAdd = "books.add"
	// PermBooksFile lets a plugin get a handle to the original file of a library book, to send it somewhere (net.fetch bodyBytes or multipart).
	// It passes the whole-file licence check first: a personal copy, or a book whose licence does not allow a copy to leave the computer, is refused (ADR 0025).
	PermBooksFile = "books.file"
	// PermTextRead lets a plugin read Bible and book text in the person's library. What it gets passes through the same licence
	// gate as the text MCP and the local API give other programs: a book whose licence refuses text gives an error, never the text.
	PermTextRead = "text.read"
	// PermFolderSync lets a sync plugin make, replace and delete the encrypted sync files in one folder the person chose,
	// and nothing else. Only the sync kind may ask for it, and the sync kind may not ask for PermFolder.
	PermFolderSync = "folder:sync"
	PermSecret     = "secret"
	PermSettings   = "settings"
	PermSync       = "sync"
	PermCite       = "cite"
	// PermReading lets a plugin see where the person is in their books and how long they read, and move the place in a book
	// the way turning to it would. Reading time is kept on this device and leaves it only through a plugin that has this permission.
	PermReading = "reading"
	// PermHighlightsEdit lets a plugin change the colour and the note of the highlights in the person's books, and move one to the bin (where it
	// can be brought back from the highlight's history). It cannot make, move or erase one for good: new highlights go through items.placeAnnotations.
	PermHighlightsEdit = "highlights.edit"
	// PermLoopbackAsk lets the person type the address of a program on this computer in the plugin's card
	// (a "loopback" field). After that, and only for that one port, the plugin may talk to it.
	PermLoopbackAsk = "net:loopback:ask"
	// PermAuthOAuth lets a plugin sign the person in to the one provider its plugin.json declares ("oauth"), with the scopes it declares,
	// and use the sign-in with net.fetch (auth: true). Glossa keeps the tokens; the plugin never sees them (ADR 0024).
	PermAuthOAuth = "auth:oauth"
)

// Perm is a parsed permission.
type Perm struct {
	Kind string // one of the Perm constants, "net" or "net:loopback"
	Host string // for net
	Port int    // for net:loopback
}

// ParsePerm reads one permission string. It does not say whether the permission is available yet.
func ParsePerm(s string) (Perm, error) {
	switch s {
	case PermItemsRead, PermItemsWrite, PermLinks, PermFolder, PermFolderRead, PermBooksAdd, PermBooksFile, PermTextRead, PermFolderSync, PermSecret, PermSettings, PermSync, PermCite, PermReading, PermHighlightsEdit, PermLoopbackAsk, PermAuthOAuth:
		return Perm{Kind: s}, nil
	}
	if rest, ok := strings.CutPrefix(s, "net:loopback:"); ok {
		p, err := strconv.Atoi(rest)
		if err != nil || p < 1 || p > 65535 || strconv.Itoa(p) != rest {
			return Perm{}, fmt.Errorf("%q: the port must be a number from 1 to 65535", s)
		}
		return Perm{Kind: "net:loopback", Port: p}, nil
	}
	if rest, ok := strings.CutPrefix(s, "net:"); ok {
		if !hostRe.MatchString(rest) || net.ParseIP(rest) != nil {
			return Perm{}, fmt.Errorf("%q: net needs one exact host name such as api.example.com (no scheme, port, path or wildcard)", s)
		}
		return Perm{Kind: "net", Host: rest}, nil
	}
	return Perm{}, fmt.Errorf("%q is not a permission Glossa knows", s)
}

// Perms is what a plugin was granted, ready to ask.
type Perms struct {
	kinds map[string]bool
	Hosts map[string]bool
	Ports map[int]bool
}

// NewPerms parses the permission strings. Unknown ones are an error.
func NewPerms(list []string) (Perms, error) {
	p := Perms{kinds: map[string]bool{}, Hosts: map[string]bool{}, Ports: map[int]bool{}}
	for _, s := range list {
		q, err := ParsePerm(s)
		if err != nil {
			return p, err
		}
		switch q.Kind {
		case "net":
			p.Hosts[q.Host] = true
		case "net:loopback":
			p.Ports[q.Port] = true
		default:
			p.kinds[q.Kind] = true
		}
	}
	return p, nil
}

// Has tells whether a permission of that kind (items.read, links, ...) was declared.
func (p Perms) Has(kind string) bool { return p.kinds[kind] }

// ParseManifest reads plugin.json. It only decodes: Validate says what is wrong with it.
func ParseManifest(data []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("plugin.json is not valid: %v", err)
	}
	return m, nil
}

// CompareVersion compares two versions by their numbers (a pre-release is ignored). It returns -1, 0 or 1.
func CompareVersion(a, b string) int {
	pa, pb := versionNumbers(a), versionNumbers(b)
	for i := range pa {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func versionNumbers(v string) [3]int {
	v = strings.TrimPrefix(v, "v")
	v, _, _ = strings.Cut(v, "+")
	v, _, _ = strings.Cut(v, "-")
	var out [3]int
	for i, s := range strings.SplitN(v, ".", 3) {
		out[i], _ = strconv.Atoi(s)
	}
	return out
}

// runningTooOld says whether this Glossa is older than min. A development build (0.0.0-dev) is never too old.
func runningTooOld(min string) bool {
	v := core.Version
	if strings.Contains(v, "-dev") || v == "" {
		return false
	}
	return CompareVersion(v, min) < 0
}

// CheckOptions say what a check allows.
type CheckOptions struct {
	// BuiltIn lets the plugin use one of the built-in ids (only Glossa's own embedded plugins do).
	BuiltIn bool
}

// Validate lists in plain words what is wrong with a manifest. Files are not looked at.
func (m Manifest) Validate(o CheckOptions) []string {
	var out []string
	bad := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	switch {
	case m.ID == "":
		bad("plugin.json has no id.")
	case !idRe.MatchString(m.ID) || len(m.ID) > 40:
		bad("The id %q is not allowed: use lowercase letters, digits and single dashes, up to 40 characters.", m.ID)
	case !o.BuiltIn && isBuiltIn(m.ID):
		bad("The id %q belongs to a plugin that comes with Glossa. Choose another.", m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		bad("plugin.json has no name.")
	} else if msg := CheckWords("The name", m.Name, 40); msg != "" {
		bad("%s", msg)
	}
	if !semverRe.MatchString(m.Version) {
		bad("The version %q is not a version number like 1.0.0.", m.Version)
	}
	if strings.TrimSpace(m.Author) == "" {
		bad("plugin.json has no author.")
	}
	if m.Licence == "" || !spdxRe.MatchString(m.Licence) {
		bad("The licence %q is not an SPDX name such as MIT or Apache-2.0.", m.Licence)
	}
	if m.MinGlossa == "" || !semverRe.MatchString(m.MinGlossa) {
		bad("minGlossa %q is not a version number like 0.7.0.", m.MinGlossa)
	} else if runningTooOld(m.MinGlossa) {
		bad("This plugin needs Glossa %s or newer. This is Glossa %s.", m.MinGlossa, core.Version)
	}
	if m.APIVersion != APIVersion {
		bad("This plugin was written for plugin API %d. This Glossa uses API %d.", m.APIVersion, APIVersion)
	}
	if m.Description != "" {
		if msg := CheckWords("The description", m.Description, 300); msg != "" {
			bad("%s", msg)
		}
	}
	if m.Sends != "" {
		if msg := CheckWords("What it sends", m.Sends, 400); msg != "" {
			bad("%s", msg)
		}
	}
	switch m.Kind {
	case KindConnection, KindTool, KindSync:
		if m.Main == "" {
			bad("A %s plugin needs a main file (a .js file).", m.Kind)
		} else if !strings.HasSuffix(m.Main, ".js") {
			bad("main must be a .js file, not %q.", m.Main)
		}
		if m.Theme != "" {
			bad("Only a theme has a theme file.")
		}
	case KindTheme:
		if m.Theme == "" {
			bad("A theme needs a theme file (a .css file).")
		} else if !strings.HasSuffix(m.Theme, ".css") {
			bad("theme must be a .css file, not %q.", m.Theme)
		}
		if m.Main != "" {
			bad("A theme has no code, so it has no main file.")
		}
		if len(m.Permissions) > 0 {
			bad("A theme asks for no permissions.")
		}
	case "":
		bad("plugin.json has no kind (connection, tool, sync or theme).")
	default:
		bad("The kind %q is not one Glossa knows (connection, tool, sync or theme).", m.Kind)
	}
	for _, f := range []string{m.Main, m.Theme, m.Icon} {
		if f != "" && !safeFileName(f) {
			bad("The file name %q is not allowed: use a plain path inside the plugin folder.", f)
		}
	}
	out = append(out, m.validatePermissions()...)
	out = append(out, m.validateOAuth()...)
	out = append(out, m.validateInterface()...)
	return out
}

func isBuiltIn(id string) bool { return contains(BuiltInIDs, id) }

// safeFileName accepts a relative path with no "..", no drive and no leading slash.
func safeFileName(f string) bool {
	if f == "" || strings.ContainsAny(f, "\\:\x00") || strings.HasPrefix(f, "/") {
		return false
	}
	for _, p := range strings.Split(f, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}

func (m Manifest) validatePermissions() []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range m.Permissions {
		if seen[s] {
			out = append(out, fmt.Sprintf("The permission %q is listed twice.", s))
			continue
		}
		seen[s] = true
		p, err := ParsePerm(s)
		if err != nil {
			out = append(out, err.Error()+".")
			continue
		}
		if p.Kind == PermCite {
			switch {
			case cite.ReservedPrefix(m.ID):
				out = append(out, fmt.Sprintf("A plugin that offers sources to cite uses its id as the start of their keys, and %q is already used for Glossa's own sources. Choose another id.", m.ID))
			case !cite.CanOffer(m.ID):
				out = append(out, "Glossa can cite sources only from the plugins its writing format knows (Zotero), so a plugin cannot offer sources yet.")
			}
		}
		out = append(out, m.kindPermission(p, s)...)
	}
	if seen[PermLinks] {
		if m.Links != "device" && m.Links != "library" {
			out = append(out, "A plugin with the links permission says whether its links are kept on this device or in the library: \"links\": \"device\" or \"library\".")
		}
	} else if m.Links != "" {
		out = append(out, "plugin.json says how links are kept but does not ask for the links permission.")
	}
	return out
}

// syncRefused are the permissions a sync plugin may not have: it sees encrypted files and their names, never the
// person's items, and it does not take part in the item sync.
var syncRefused = []string{PermItemsRead, PermItemsWrite, PermLinks, PermSync, PermCite, PermFolder, PermFolderRead, PermBooksAdd, PermBooksFile, PermTextRead, PermReading, PermHighlightsEdit}

// kindPermission says what is wrong with one permission for this kind of plugin.
func (m Manifest) kindPermission(p Perm, s string) []string {
	switch {
	case m.Kind == KindSync && contains(syncRefused, p.Kind):
		return []string{fmt.Sprintf("A sync plugin only sees Glossa's encrypted sync files and their names, so it cannot ask for %q.", s)}
	case m.Kind != KindSync && p.Kind == PermFolderSync:
		return []string{"Only a sync plugin can ask for \"folder:sync\"."}
	}
	return nil
}

func (m Manifest) validateInterface() []string {
	var out []string
	bad := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	if m.Kind == KindTheme {
		if len(m.Menus) > 0 || m.Settings != nil || len(m.Commands) > 0 {
			bad("A theme has no menus, commands or settings card.")
		}
		return out
	}
	if m.Kind == KindSync {
		if len(m.Menus) > 0 || m.Sync != nil {
			bad("A sync plugin has no menu entries and no sync words: it is only a place to keep files.")
		}
		if m.Links != "" {
			bad("A sync plugin keeps no links.")
		}
		if len(m.Commands) > 0 {
			bad("A sync plugin adds no commands.")
		}
	}
	out = append(out, m.validateCommands()...)
	ids := map[string]bool{}
	for _, e := range m.Menus {
		switch {
		case !fieldIDRe.MatchString(e.ID):
			bad("A menu entry has a bad id %q.", e.ID)
		case ids[e.ID]:
			bad("Two menu entries share the id %q.", e.ID)
		}
		ids[e.ID] = true
		if msg := CheckWords("The menu entry "+strconv.Quote(e.Label), e.Label, 40); msg != "" {
			bad("%s", msg)
		}
		if len(e.Where) == 0 {
			bad("The menu entry %q does not say where it goes (%s).", e.Label, strings.Join(MenuPlaces, ", "))
		}
		for _, w := range e.Where {
			if !contains(MenuPlaces, w) {
				bad("The menu entry %q goes in %q, which is not a place (%s).", e.Label, w, strings.Join(MenuPlaces, ", "))
			}
		}
		if e.When != "" && e.When != "ready" {
			bad("The menu entry %q has the condition %q; only \"ready\" is known.", e.Label, e.When)
		}
		if e.Action != "" {
			perms, _ := NewPerms(m.Permissions)
			switch {
			case e.Action != "sync":
				bad("The menu entry %q has the action %q; only \"sync\" is known.", e.Label, e.Action)
			case !perms.Has(PermSync):
				bad("The menu entry %q syncs, so the plugin must ask for the sync permission.", e.Label)
			case len(e.Where) != 1 || e.Where[0] != "work":
				bad("The menu entry %q syncs, so it can only go in work (My work).", e.Label)
			}
		}
	}
	if m.Sync != nil {
		for _, w := range []struct{ what, text string }{{"The sync button", m.Sync.Button}, {"The sync switch", m.Sync.OpenLabel}} {
			if w.text != "" {
				if msg := CheckWords(w.what, w.text, 60); msg != "" {
					bad("%s", msg)
				}
			}
		}
		if p, _ := NewPerms(m.Permissions); !p.Has(PermSync) {
			bad("It sets the words of the sync, so the plugin must ask for the sync permission.")
		}
	}
	if m.Settings == nil {
		return out
	}
	perms, _ := NewPerms(m.Permissions)
	fids := map[string]bool{}
	for _, f := range m.Settings.Fields {
		if !fieldIDRe.MatchString(f.ID) {
			bad("A settings field has a bad id %q.", f.ID)
		}
		if fids[f.ID] {
			bad("Two settings fields share the id %q.", f.ID)
		}
		fids[f.ID] = true
		if msg := CheckWords("The field "+strconv.Quote(f.Label), f.Label, 60); msg != "" {
			bad("%s", msg)
		}
		if f.Help != "" {
			if msg := CheckWords("The help for "+strconv.Quote(f.Label), f.Help, 300); msg != "" {
				bad("%s", msg)
			}
		}
		if f.Scope != "" && f.Scope != "device" && f.Scope != "library" {
			bad("The field %q has the scope %q; use device or library.", f.Label, f.Scope)
		}
		needs := func(perm, why string) {
			if !perms.Has(perm) {
				bad("The field %q %s, so the plugin must ask for the %s permission.", f.Label, why, perm)
			}
		}
		switch f.Type {
		case "text", "checkbox":
			needs(PermSettings, "is kept as a setting")
		case "select":
			needs(PermSettings, "is kept as a setting")
			if len(f.Options) == 0 {
				bad("The choice %q has no options.", f.Label)
			}
			for _, o := range f.Options {
				if msg := CheckWords("The option "+strconv.Quote(o.Label), o.Label, 60); msg != "" {
					bad("%s", msg)
				}
			}
		case "secret":
			needs(PermSecret, "holds a key")
		case "folder":
			if !perms.Has(PermFolder) && !perms.Has(PermFolderRead) && !perms.Has(PermFolderSync) {
				needs(PermFolder, "picks a folder")
			}
		case "loopback":
			needs(PermLoopbackAsk, "takes the address of a program on this computer")
			if f.Scope == "library" {
				bad("The address %q is on this computer, so its scope is the device.", f.Label)
			}
		default:
			bad("The field %q has the type %q (use text, secret, select, checkbox, folder or loopback).", f.Label, f.Type)
		}
	}
	for _, b := range m.Settings.Buttons {
		if !fieldIDRe.MatchString(b.ID) {
			bad("A button has a bad id %q.", b.ID)
		}
		if msg := CheckWords("The button "+strconv.Quote(b.Label), b.Label, 40); msg != "" {
			bad("%s", msg)
		}
		if b.When != "" && b.When != "ready" && b.When != "notReady" {
			bad("The button %q has the condition %q; use ready or notReady.", b.Label, b.When)
		}
		if b.Action != "" && b.Action != "syncAll" {
			bad("The button %q has the action %q; only \"syncAll\" is known.", b.Label, b.Action)
		} else if b.Action != "" && !perms.Has(PermSync) {
			bad("The button %q syncs, so the plugin must ask for the sync permission.", b.Label)
		}
	}
	if (len(m.Menus) > 0 || len(m.Settings.Buttons) > 0) && m.Main == "" {
		bad("Menu entries and buttons need code to answer them.")
	}
	return out
}

// canWrite says whether the plugin's commands count as writing: it has a permission that can change the library.
func (m Manifest) canWrite() bool {
	for _, p := range m.Permissions {
		if contains(CommandWrites, p) {
			return true
		}
	}
	return false
}

// WritesFor says whether a command is marked as writing: it says so, or its plugin has a permission that can change
// the library (Glossa can't see what the code does, so it errs safe).
func (m Manifest) WritesFor(c Command) bool { return c.Writes || m.canWrite() }

func (m Manifest) validateCommands() []string {
	var out []string
	bad := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	if len(m.Commands) == 0 {
		return nil
	}
	if m.Main == "" {
		bad("Commands need code to answer them.")
	}
	if len(m.Commands) > MaxCommands {
		bad("A plugin adds at most %d commands, and this one has %d.", MaxCommands, len(m.Commands))
	}
	seen := map[string]bool{}
	for _, c := range m.Commands {
		switch {
		case !commandIDRe.MatchString(c.ID) || len(c.ID) > 40:
			bad("The command id %q is not allowed: use lowercase words joined by underscores, up to 40 characters.", c.ID)
		case seen[c.ID]:
			bad("Two commands share the id %q.", c.ID)
		}
		seen[c.ID] = true
		if d := strings.TrimSpace(c.Description); d == "" {
			bad("The command %q has no description.", c.ID)
		} else if n := utf8.RuneCountInString(d); n > MaxCommandDescLen {
			bad("The description of the command %q is too long: %d characters, and %d is the most.", c.ID, n, MaxCommandDescLen)
		} else if strings.ContainsAny(d, "<>") {
			bad("The description of the command %q has markup in it. Use plain words.", c.ID)
		}
		if c.Writes && !m.canWrite() {
			bad("The command %q says it writes, but the plugin has no permission that can change your library (%s).", c.ID, strings.Join(CommandWrites, ", "))
		}
		if len(c.Args) > MaxCommandArgs {
			bad("The command %q has %d arguments, and %d is the most.", c.ID, len(c.Args), MaxCommandArgs)
		}
		for name, a := range c.Args {
			if !commandIDRe.MatchString(name) || len(name) > 40 {
				bad("The argument %q of the command %q is not allowed: use lowercase words joined by underscores.", name, c.ID)
			}
			switch a.Type {
			case "string", "number", "integer", "boolean":
			default:
				bad("The argument %q of the command %q has the type %q (use string, number, integer or boolean).", name, c.ID, a.Type)
			}
			if len(a.Enum) > 0 && a.Type != "string" {
				bad("The argument %q of the command %q has choices, so its type is string.", name, c.ID)
			}
			if n := utf8.RuneCountInString(strings.TrimSpace(a.Description)); n == 0 || n > 200 {
				bad("The argument %q of the command %q needs a description of up to 200 characters.", name, c.ID)
			}
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Report is what Check found.
type Report struct {
	Manifest    Manifest `json:"manifest"`
	Problems    []string `json:"problems" desc:"What is wrong, in plain words; empty when the plugin is fine"`
	Permissions []string `json:"permissions" desc:"What the plugin asks for, in plain words"`
	// AddsCommands is the install screen's line about the commands the plugin adds for other apps, or empty.
	AddsCommands string   `json:"adds_commands,omitempty" desc:"Says which commands it adds for other apps to run, when it adds any"`
	Dropped      []string `json:"dropped,omitempty" desc:"For a theme: what was left out of its stylesheet"`
	Theme        string   `json:"theme_css,omitempty" desc:"For a theme: the stylesheet that will be used"`
}

// OK is true when nothing is wrong.
func (r Report) OK() bool { return len(r.Problems) == 0 }

// Check validates a plugin folder and says what is wrong in plain words. It reads the manifest and its
// files, and does a trial load of the code in a runtime that has no permissions; it installs nothing and
// changes nothing. The assistant's checking tool (T53) calls it too.
func Check(dir string) Report { return CheckWith(dir, CheckOptions{}) }

// CheckWith is Check with options.
func CheckWith(dir string, o CheckOptions) Report {
	var r Report
	data, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		r.Problems = []string{"There is no plugin.json in this folder."}
		return r
	}
	m, err := ParseManifest(data)
	if err != nil {
		r.Problems = []string{err.Error()}
		return r
	}
	r.Manifest = m
	r.Problems = m.Validate(o)
	r.Permissions = DescribeManifestPerms(m)
	r.AddsCommands = DescribeCommands(m)
	if m.Kind == KindTheme {
		return checkTheme(dir, m, r)
	}
	if m.Main == "" || !safeFileName(m.Main) {
		return r
	}
	code, err := readPluginFile(dir, m.Main, MaxCodeBytes)
	if err != nil {
		r.Problems = append(r.Problems, fmt.Sprintf("The main file %s %s.", m.Main, err))
		return r
	}
	if m.Icon != "" && safeFileName(m.Icon) {
		if _, err := readPluginFile(dir, m.Icon, 256<<10); err != nil {
			r.Problems = append(r.Problems, fmt.Sprintf("The icon %s %s.", m.Icon, err))
		}
	}
	if len(r.Problems) == 0 {
		if err := TrialLoad(m, string(code)); err != nil {
			r.Problems = append(r.Problems, "The code did not load: "+err.Error())
		}
	}
	return r
}

// readPluginFile reads a file inside a plugin folder, refusing links and files over max bytes.
func readPluginFile(dir, rel string, max int64) ([]byte, error) {
	full := filepath.Join(dir, filepath.FromSlash(rel))
	st, err := os.Lstat(full)
	if err != nil {
		return nil, fmt.Errorf("is missing")
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("is not an ordinary file")
	}
	if st.Size() > max {
		return nil, fmt.Errorf("is bigger than %d KB", max>>10)
	}
	return os.ReadFile(full)
}
