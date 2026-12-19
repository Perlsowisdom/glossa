package plugin

// The store (ADR 0017, "The store", and its T54a addendum). The index is a file in a public GitHub repository that
// lists reviewed plugins and themes. Glossa fetches it only when the person opens Browse, from GitHub's hosts only,
// and sends nothing about the person: one GET with the User-Agent "Glossa", no cookies and no other header of its own.
// A download is checked against the size and SHA-256 the index lists before anything opens it, and then goes through
// the same check and install path as Install from file.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/appdir"
	"github.com/Perlsowisdom/glossa/internal/command"
)

const (
	// StoreIndexURL is the one address Glossa reads the list from.
	StoreIndexURL = "https://raw.githubusercontent.com/Perlsowisdom/glossa-plugins/main/index.json"
	// StoreIndexEnv is for tests of the whole app. It points the list at a fake on this computer. Only an http address
	// on this computer is accepted, so a release build can never be sent to another machine this way.
	StoreIndexEnv = "GLOSSA_STORE_INDEX_URL"

	// StoreFormat is the index format this Glossa reads.
	StoreFormat = 1

	MaxStoreIndexBytes = 2 << 20  // the list
	MaxStoreZipBytes   = 20 << 20 // one plugin's download, the same as the most an installed plugin may hold
	maxStoreEntries    = 2000
	storeIndexTimeout  = 30 * time.Second
	storeZipTimeout    = 5 * time.Minute
	maxStoreRedirects  = 5
)

// StoreHosts are the only hosts the store talks to: GitHub, and the hosts GitHub sends a release download on to.
var StoreHosts = []string{
	"raw.githubusercontent.com",
	"github.com",
	"objects.githubusercontent.com",
	"release-assets.githubusercontent.com",
	"github-releases.githubusercontent.com",
}

// StoreConfig says where the store reads from. The zero value is the real store.
type StoreConfig struct {
	IndexURL string
	// Hosts are the allowed hosts (with the port when it is not the standard one). Empty means StoreHosts.
	Hosts []string
	// AllowHTTP lets an http address on this computer through (tests only).
	AllowHTTP bool
	// HTTP replaces the client (tests only). Its redirect rule is still applied.
	HTTP *http.Client
}

// StoreConfigFromEnv is the real store, or the fake on this computer that StoreIndexEnv names.
func StoreConfigFromEnv() StoreConfig {
	c := StoreConfig{IndexURL: StoreIndexURL}
	v := appdir.Getenv(StoreIndexEnv)
	u, err := url.Parse(v)
	if v == "" || err != nil || u.Scheme != "http" || !isLoopbackHost(u.Hostname()) {
		return c
	}
	c.IndexURL, c.AllowHTTP = v, true
	c.Hosts = append(append([]string(nil), StoreHosts...), u.Host)
	return c
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (c StoreConfig) indexURL() string {
	if c.IndexURL == "" {
		return StoreIndexURL
	}
	return c.IndexURL
}

func (c StoreConfig) allowedHost(u *url.URL) bool {
	hosts := c.Hosts
	if len(hosts) == 0 {
		hosts = StoreHosts
	}
	host := strings.ToLower(u.Host)
	for _, h := range hosts {
		if strings.ToLower(h) == host {
			return true
		}
	}
	return false
}

// allowed says whether Glossa may fetch from u: https (http only on this computer in a test) and an allowed host.
func (c StoreConfig) allowed(u *url.URL) error {
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && c.AllowHTTP && isLoopbackHost(u.Hostname()):
	default:
		return errors.New("the store only uses secure (https) addresses")
	}
	if u.User != nil || !c.allowedHost(u) {
		return fmt.Errorf("the store does not use %s, so Glossa did not go there", u.Hostname())
	}
	return nil
}

func (c StoreConfig) client(timeout time.Duration) *http.Client {
	base := c.HTTP
	if base == nil {
		base = &http.Client{}
	}
	cl := *base // a copy: the timeout and the rule for redirects are this call's own
	cl.Timeout = timeout
	cl.Jar = nil // no cookies, ever
	cl.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > maxStoreRedirects {
			return errors.New("the download was sent on too many times")
		}
		return c.allowed(req.URL)
	}
	return &cl
}

// get fetches address and returns its body, which stops after limit bytes (one more is read, so a caller can tell).
func (c StoreConfig) get(ctx context.Context, address string, limit int64, timeout time.Duration) (io.ReadCloser, context.CancelFunc, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, nil, errors.New("the store's address is not valid")
	}
	if err := c.allowed(u); err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "Glossa")
	resp, err := c.client(timeout).Do(req)
	if err != nil {
		cancel()
		var ue *url.Error
		if errors.As(err, &ue) && ue.Err != nil && strings.HasPrefix(ue.Err.Error(), "the ") {
			return nil, nil, ue.Err // our own redirect rule, in plain words
		}
		return nil, nil, errors.New("Glossa could not reach the store. Check your internet connection and try again.")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		cancel()
		return nil, nil, fmt.Errorf("the store answered with an error (%d). Try again later.", resp.StatusCode)
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(resp.Body, limit+1), resp.Body}, cancel, nil
}

// An entry of the index ------------------------------------------------------------------------------------

// StoreEntry is one plugin or theme the index lists.
type StoreEntry struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Kind        Kind     `json:"kind" enum:"connection,tool,sync,theme"`
	Version     string   `json:"version"`
	Author      string   `json:"author"`
	Licence     string   `json:"licence"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
	URL         string   `json:"url"`
	SHA256      string   `json:"sha256"`
	Size        int64    `json:"size"`
	MinGlossa   string   `json:"minGlossa"`
}

var sha256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

// validate says in plain words what is wrong with an entry, or "" when it can be listed.
func (e StoreEntry) validate(c StoreConfig) string {
	switch {
	case e.ID == "" || !idRe.MatchString(e.ID) || len(e.ID) > 40:
		return "its id is not allowed"
	case isBuiltIn(e.ID):
		return "its id belongs to a plugin that comes with Glossa"
	case strings.TrimSpace(e.Name) == "" || len(e.Name) > 40:
		return "it has no usable name"
	case e.Kind != KindConnection && e.Kind != KindTool && e.Kind != KindSync && e.Kind != KindTheme:
		return fmt.Sprintf("its kind %q is not one Glossa knows", e.Kind)
	case !semverRe.MatchString(e.Version):
		return fmt.Sprintf("its version %q is not a version number", e.Version)
	case !semverRe.MatchString(e.MinGlossa):
		return fmt.Sprintf("its minimum Glossa version %q is not a version number", e.MinGlossa)
	case strings.TrimSpace(e.Author) == "":
		return "it has no author"
	case e.Licence == "" || !spdxRe.MatchString(e.Licence):
		return "its licence is not an SPDX name"
	case !sha256Re.MatchString(e.SHA256):
		return "its SHA-256 is not valid"
	case e.Size < 1 || e.Size > MaxStoreZipBytes:
		return "its size is not valid"
	case e.Kind == KindTheme && len(e.Permissions) > 0:
		return "a theme asks for nothing, but this one lists permissions"
	}
	if u, err := url.Parse(e.URL); err != nil || c.allowed(u) != nil {
		return "its download address is not one the store uses"
	}
	if _, err := NewPerms(e.Permissions); err != nil {
		return err.Error()
	}
	return ""
}

// StoreSkipped is an entry that was left out, and why, so one bad entry never hides the rest.
type StoreSkipped struct {
	ID     string `json:"id,omitempty"`
	Reason string `json:"reason"`
}

// parseStoreIndex reads index.json. A format it does not know fails the whole list (it cannot be read at all); an
// entry that does not parse is skipped and reported.
func parseStoreIndex(data []byte, c StoreConfig) ([]StoreEntry, []StoreSkipped, error) {
	var top struct {
		Format  int               `json:"format"`
		Plugins []json.RawMessage `json:"plugins"`
	}
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, nil, errors.New("the store's list is not in a form Glossa can read")
	}
	if top.Format != StoreFormat {
		return nil, nil, errors.New("the store's list is in a newer form than this Glossa can read. Update Glossa to browse it")
	}
	var out []StoreEntry
	skipped := []StoreSkipped{}
	seen := map[string]bool{}
	for i, raw := range top.Plugins {
		if i >= maxStoreEntries {
			skipped = append(skipped, StoreSkipped{Reason: "the list is longer than Glossa reads"})
			break
		}
		var e StoreEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			skipped = append(skipped, StoreSkipped{Reason: "an entry could not be read"})
			continue
		}
		if why := e.validate(c); why != "" {
			skipped = append(skipped, StoreSkipped{ID: e.ID, Reason: why})
			continue
		}
		if seen[e.ID] {
			skipped = append(skipped, StoreSkipped{ID: e.ID, Reason: "it is listed twice"})
			continue
		}
		seen[e.ID] = true
		if e.Permissions == nil {
			e.Permissions = []string{}
		}
		out = append(out, e)
	}
	return out, skipped, nil
}

func (m *Manager) fetchStoreIndex(ctx context.Context) ([]StoreEntry, []StoreSkipped, error) {
	body, cancel, err := m.Store.get(ctx, m.Store.indexURL(), MaxStoreIndexBytes, storeIndexTimeout)
	if err != nil {
		return nil, nil, command.Errorf("store_unavailable", "%v", err)
	}
	defer cancel()
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, nil, command.Errorf("store_unavailable", "Glossa could not read the store's list. Try again.")
	}
	if len(data) > MaxStoreIndexBytes {
		return nil, nil, command.Errorf("store_unavailable", "the store's list is bigger than Glossa reads, so it was not used")
	}
	entries, skipped, err := parseStoreIndex(data, m.Store)
	if err != nil {
		return nil, nil, command.Errorf("store_unavailable", "%v", err)
	}
	return entries, skipped, nil
}

// store.index ----------------------------------------------------------------------------------------------

// StoreItem is an entry with what this Glossa knows about it.
type StoreItem struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Kind             Kind     `json:"kind" enum:"connection,tool,sync,theme"`
	Version          string   `json:"version"`
	Author           string   `json:"author"`
	Licence          string   `json:"licence"`
	Description      string   `json:"description"`
	Permissions      []string `json:"permissions" desc:"What it asks for, in plain words"`
	MinGlossa        string   `json:"min_glossa"`
	Size             int64    `json:"size"`
	SHA256           string   `json:"sha256" desc:"The file's SHA-256 as the reviewed list gives it; pass it to store.install"`
	Installed        bool     `json:"installed"`
	InstalledVersion string   `json:"installed_version,omitempty"`
	Update           bool     `json:"update" desc:"A newer version than the installed one is listed"`
	MorePermissions  []string `json:"more_permissions,omitempty" desc:"For an update: what it asks for that the installed version did not, in plain words"`
	NeedsNewerGlossa bool     `json:"needs_newer_glossa" desc:"It needs a newer Glossa than this one, so it cannot be installed here"`
}

// StoreIndexOut is store.index's result.
type StoreIndexOut struct {
	Items   []StoreItem    `json:"items"`
	Skipped []StoreSkipped `json:"skipped" desc:"Entries left out because they could not be read, with why"`
}

func (m *Manager) storeIndex(ctx context.Context, _ *command.Env, _ struct{}) (StoreIndexOut, error) {
	entries, skipped, err := m.fetchStoreIndex(ctx)
	if err != nil {
		return StoreIndexOut{}, err
	}
	have := map[string]entry{}
	for _, e := range m.installed() {
		have[e.Manifest.ID] = e
	}
	out := StoreIndexOut{Items: []StoreItem{}, Skipped: skipped}
	for _, e := range entries {
		out.Items = append(out.Items, storeItem(e, have[e.ID], have[e.ID].Manifest.ID != ""))
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		return strings.ToLower(out.Items[i].Name) < strings.ToLower(out.Items[j].Name)
	})
	return out, nil
}

func storeItem(e StoreEntry, cur entry, installed bool) StoreItem {
	it := StoreItem{ID: e.ID, Name: e.Name, Kind: e.Kind, Version: e.Version, Author: e.Author, Licence: e.Licence,
		Description: e.Description, Permissions: DescribePerms(e.Permissions), MinGlossa: e.MinGlossa, Size: e.Size, SHA256: e.SHA256,
		NeedsNewerGlossa: runningTooOld(e.MinGlossa)}
	if !installed {
		return it
	}
	it.Installed, it.InstalledVersion = true, cur.Manifest.Version
	it.Update = CompareVersion(e.Version, cur.Manifest.Version) > 0
	if it.Update {
		it.MorePermissions = newPermissions(cur.State.Granted, e.Permissions)
	}
	return it
}

// newPermissions is what want asks for that granted does not hold, in plain words.
func newPermissions(granted, want []string) []string {
	var out []string
	for _, p := range want {
		if !slices.Contains(granted, p) {
			out = append(out, DescribePerm(p))
		}
	}
	return out
}

// store.check and store.install ----------------------------------------------------------------------------

// StoreParams names a store entry.
type StoreParams struct {
	ID string `json:"id" required:"true" desc:"The id from store.index"`
}

// StoreCheckOut is what store.check found: the install screen's content for a listed plugin. It is reviewed.
type StoreCheckOut struct {
	CheckOut
	SHA256 string `json:"sha256" desc:"The SHA-256 of the file that was checked; store.install needs it back"`
}

// StoreInstallParams is what store.install takes.
type StoreInstallParams struct {
	ID       string `json:"id" required:"true" desc:"The id from store.index"`
	SHA256   string `json:"sha256" required:"true" desc:"The SHA-256 store.check returned, so the person approves exactly this file"`
	Approved bool   `json:"approved" desc:"True once the person has seen the permissions and agreed. Without it nothing is installed"`
}

func (m *Manager) entryFor(ctx context.Context, id string) (StoreEntry, error) {
	entries, _, err := m.fetchStoreIndex(ctx)
	if err != nil {
		return StoreEntry{}, err
	}
	for _, e := range entries {
		if e.ID == id {
			return e, nil
		}
	}
	return StoreEntry{}, command.Errorf("not_found", "the store does not list %q", id)
}

// downloadStaged downloads the entry's zip, checks its size and SHA-256 against the index, and only then unpacks it
// into a new staging folder, which the caller removes. A zip that does not match is never opened.
func (m *Manager) downloadStaged(ctx context.Context, e StoreEntry) (string, error) {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(m.dir, ".staging-")
	if err != nil {
		return "", err
	}
	zipPath := filepath.Join(tmp, "download.zip")
	if err := m.fetchZip(ctx, e, zipPath); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	dir := filepath.Join(tmp, "plugin")
	if err := os.Mkdir(dir, 0o755); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	if err := UnzipSafely(zipPath, dir); err != nil {
		os.RemoveAll(tmp)
		return "", command.Errorf("bad_params", "the download is not a plugin Glossa can open: %v", err)
	}
	os.Remove(zipPath)
	return dir, nil
}

func (m *Manager) fetchZip(ctx context.Context, e StoreEntry, to string) error {
	body, cancel, err := m.Store.get(ctx, e.URL, e.Size, storeZipTimeout)
	if err != nil {
		return command.Errorf("store_unavailable", "%v", err)
	}
	defer cancel()
	defer body.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), body)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return command.Errorf("store_unavailable", "the download did not finish. Try again.")
	}
	if n != e.Size {
		return command.Errorf("store_mismatch", "the download is not the size the store lists for %s, so nothing was installed", e.Name)
	}
	if hex.EncodeToString(h.Sum(nil)) != e.SHA256 {
		return command.Errorf("store_mismatch", "the download of %s is not the file the store reviewed (its fingerprint is different), so nothing was installed", e.Name)
	}
	return nil
}

// matches says whether the unpacked plugin is what the index promised: the same id, kind, version and permissions.
func (e StoreEntry) matches(m Manifest) error {
	switch {
	case m.ID != e.ID:
		return fmt.Errorf("the download is a different plugin from the one listed (%s, not %s)", m.ID, e.ID)
	case m.Kind != e.Kind:
		return fmt.Errorf("the download is a different kind from the one listed (%s, not %s)", m.Kind, e.Kind)
	case m.Version != e.Version:
		return fmt.Errorf("the download is version %s, not the version %s that is listed", m.Version, e.Version)
	case !sameSet(m.Permissions, e.Permissions):
		return errors.New("the download asks for different permissions from the ones listed")
	}
	return nil
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x := append([]string(nil), a...)
	y := append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// prepareStore finds the entry, downloads and verifies it, and checks it as Install from file does.
// The staging folder is returned for the caller to remove (its parent is the folder to delete).
func (m *Manager) prepareStore(ctx context.Context, id string) (StoreEntry, string, CheckOut, error) {
	e, err := m.entryFor(ctx, id)
	if err != nil {
		return e, "", CheckOut{}, err
	}
	if runningTooOld(e.MinGlossa) {
		return e, "", CheckOut{}, command.Errorf("too_new", "%s needs Glossa %s or newer. Update Glossa first.", e.Name, e.MinGlossa)
	}
	if cur, err := m.load(id); err == nil && CompareVersion(e.Version, cur.Manifest.Version) <= 0 {
		return e, "", CheckOut{}, command.Errorf("bad_params", "you already have version %s of %s, which is the newest the store lists", cur.Manifest.Version, e.Name)
	}
	dir, err := m.downloadStaged(ctx, e)
	if err != nil {
		return e, "", CheckOut{}, err
	}
	res := m.checkStaged(dir, false)
	res.NotReviewed = false // listed in the reviewed store
	if err := e.matches(res.Manifest); err != nil && res.OK() {
		os.RemoveAll(filepath.Dir(dir))
		return e, "", CheckOut{}, command.Errorf("store_mismatch", "%v, so nothing was installed", err)
	}
	return e, dir, res, nil
}

func (m *Manager) storeCheck(ctx context.Context, _ *command.Env, p StoreParams) (StoreCheckOut, error) {
	e, dir, res, err := m.prepareStore(ctx, p.ID)
	if err != nil {
		return StoreCheckOut{}, err
	}
	os.RemoveAll(filepath.Dir(dir))
	return StoreCheckOut{CheckOut: res, SHA256: e.SHA256}, nil
}

func (m *Manager) storeInstall(ctx context.Context, env *command.Env, p StoreInstallParams) (Info, error) {
	if !p.Approved {
		return Info{}, command.Errorf("bad_params", "the person has to see what the plugin asks for and agree first")
	}
	e, dir, res, err := m.prepareStore(ctx, p.ID)
	if err != nil {
		return Info{}, err
	}
	defer os.RemoveAll(filepath.Dir(dir))
	if e.SHA256 != p.SHA256 {
		return Info{}, command.Errorf("store_changed", "the store's listing for %s changed after you looked at it. Open it again to see what it is now.", e.Name)
	}
	if !res.OK() {
		return Info{}, command.Errorf("bad_params", "it cannot be installed: %s", strings.Join(res.Problems, " "))
	}
	return m.finish(ctx, env, dir, fromStore)
}
