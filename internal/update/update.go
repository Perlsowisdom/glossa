//go:build !store

package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/update/updatesig"
)

// DefaultEndpoint is the one address the updater asks: the latest published release's manifest.
// Draft and pre-release releases are never "latest", so they are not offered.
const DefaultEndpoint = "https://github.com/Perlsowisdom/glossa/releases/latest/download/latest.json"

const (
	maxManifest  = 1 << 20
	maxInstaller = 500 << 20
)

//go:embed pubkey.txt
var pubkeyText string

// PlaceholderKey reports whether the embedded public key is still the placeholder: no update can
// verify against it, so updating does nothing until it is replaced (docs/releasing.md).
func PlaceholderKey() bool { return strings.Contains(pubkeyText, "PLACEHOLDER") }

// Manifest is latest.json, published with each release.
type Manifest struct {
	Version   string `json:"version" desc:"The release, e.g. 1.2.3"`
	URL       string `json:"url" desc:"Where the installer is"`
	SHA256    string `json:"sha256" desc:"The installer's SHA-256, hex"`
	Signature string `json:"signature" desc:"Ed25519 signature (base64) over the version and SHA-256"`
	Notes     string `json:"notes,omitempty" desc:"What changed"`
	Mac       *Asset `json:"mac,omitempty" desc:"The macOS disk image (offered for download; macOS builds cannot replace themselves)"`
	Linux     *Asset `json:"linux,omitempty" desc:"The Linux .deb package (offered for download; Linux builds cannot replace themselves)"`
}

// ParseManifest reads and checks the shape of latest.json. allowHTTP is for tests.
func ParseManifest(data []byte, allowHTTP bool) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("the update manifest is not valid: %w", err)
	}
	if !parseVersion(m.Version).ok {
		return Manifest{}, fmt.Errorf("the update manifest has no usable version (%q)", m.Version)
	}
	u, err := url.Parse(m.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(allowHTTP && u.Scheme == "http")) {
		return Manifest{}, fmt.Errorf("the update manifest has no usable https address (%q)", m.URL)
	}
	if m.Signature == "" {
		return Manifest{}, errors.New("the update manifest is not signed")
	}
	if raw, err := hex.DecodeString(m.SHA256); err != nil || len(raw) != sha256.Size {
		return Manifest{}, fmt.Errorf("the update manifest has no usable SHA-256 (%q)", m.SHA256)
	}
	m.SHA256 = strings.ToLower(m.SHA256)
	m.Mac = cleanAsset(m.Mac, allowHTTP)
	m.Linux = cleanAsset(m.Linux, allowHTTP)
	return m, nil
}

// Config says where updates come from and how they are checked. Tests replace the parts that would
// touch the network or start programs.
type Config struct {
	Endpoint string
	// ReleasesURL lists the newest releases, pre-releases included: the Preview channel reads it.
	ReleasesURL string
	PubKey      ed25519.PublicKey
	Current     string
	HTTP        *http.Client
	AllowHTTP   bool // tests only: serve from http://127.0.0.1
	TempDir     string
	Launch      func(installer string) error
	// Manual is true where the app cannot replace itself (macOS, unsigned; Linux): a newer version is offered
	// as a download that opens in the browser instead of being installed.
	Manual bool
	// Packaged is true on Linux when this copy was installed from the .deb (it lives under /usr).
	Packaged bool
	// OS replaces runtime.GOOS in tests.
	OS string
	// Placeholder is true while the embedded key is the placeholder: nothing can verify, so an install
	// only offers the release page (set by DefaultConfig).
	Placeholder bool
	// DownloadPrefix is where a manifest-given download address must be (tests change it).
	DownloadPrefix string
	Now            func() time.Time
}

// DefaultConfig is the real updater: the public endpoint, the embedded key, this build's version.
func DefaultConfig() Config {
	key, _ := updatesig.ParsePublicKey(pubkeyText)
	c := Config{Endpoint: DefaultEndpoint, ReleasesURL: DefaultReleasesURL, PubKey: key, Current: core.Version, Launch: launchInstaller, Manual: runtime.GOOS == "darwin" || runtime.GOOS == "linux", Packaged: installedFromPackage(), Placeholder: PlaceholderKey()}
	return c.withTestServer()
}

func (c Config) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 10 * time.Minute}
}

func (c Config) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c Config) get(ctx context.Context, address string, limit int64) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Glossa")
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, c.statusError(req.URL.Host, resp)
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(resp.Body, limit+1), resp.Body}, nil
}

// Check fetches latest.json (the Stable channel). It sends one HTTP GET and nothing else.
func (c Config) Check(ctx context.Context) (Manifest, error) { return c.fetchManifest(ctx, c.Endpoint) }

func (c Config) fetchManifest(ctx context.Context, address string) (Manifest, error) {
	body, err := c.get(ctx, address, maxManifest)
	if err != nil {
		return Manifest{}, err
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		return Manifest{}, err
	}
	if len(data) > maxManifest {
		return Manifest{}, errors.New("the update manifest is too large")
	}
	return ParseManifest(data, c.AllowHTTP)
}

// Download fetches the installer of m into a new temporary folder and returns its path. The file is
// kept only if its SHA-256 equals the manifest's and the signature verifies against the app's key;
// otherwise it is deleted and an error says which check failed.
func (c Config) Download(ctx context.Context, m Manifest) (string, error) {
	if len(c.PubKey) != ed25519.PublicKeySize {
		return "", errors.New("this build has no update key")
	}
	if err := updatesig.Verify(c.PubKey, m.Version, m.SHA256, m.Signature); err != nil {
		return "", fmt.Errorf("%w, so it may not come from Glossa and nothing was downloaded", err) // before downloading anything large
	}
	body, err := c.get(ctx, m.URL, maxInstaller)
	if err != nil {
		return "", err
	}
	defer body.Close()
	dir, err := os.MkdirTemp(c.TempDir, "glossa-update-")
	if err != nil {
		return "", err
	}
	name := "."
	if u, err := url.Parse(m.URL); err == nil {
		name = path.Base(u.Path) // not the whole URL, so a ?query never ends up in the file name
	}
	if name == "." || name == "/" || filepath.Base(name) != name {
		name = "glossa-setup.exe"
	}
	file := filepath.Join(dir, name)
	fail := func(err error) (string, error) {
		os.RemoveAll(dir)
		return "", err
	}
	f, err := os.Create(file)
	if err != nil {
		return fail(err)
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fail(err)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if st, err := os.Stat(file); err != nil || st.Size() > maxInstaller {
		return fail(errors.New("the installer is too large"))
	}
	if sum != m.SHA256 {
		return fail(errors.New("the download does not match its SHA-256; it was discarded"))
	}
	// The signature was checked for this hash above; the file's hash equals it.
	return file, nil
}
