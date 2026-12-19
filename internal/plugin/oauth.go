package plugin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"

	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

// Plugin sign-in (ADR 0024): OAuth 2.0 for a program on the person's computer (RFC 8252), with PKCE (RFC 7636) and a
// redirect to a short-lived listener on 127.0.0.1. Glossa runs the whole flow. The plugin only says "sign in", and
// afterwards "send this request signed in" (net.fetch with auth: true). The tokens live in the password store and never
// reach the plugin, its settings, its links or the log.

// OAuthDecl is the "oauth" part of plugin.json: the one provider a plugin may sign in to, and what it may ask for.
type OAuthDecl struct {
	// Provider is the name shown to the person ("Google"). Default: the host of AuthURL.
	Provider string `json:"provider,omitempty"`
	// AuthURL, TokenURL and RevokeURL are the provider's endpoints. All https. TokenURL's and RevokeURL's hosts must also be
	// declared as net:<host>, because Glossa talks to them for the plugin. RevokeURL is optional.
	AuthURL   string `json:"authUrl"`
	TokenURL  string `json:"tokenUrl"`
	RevokeURL string `json:"revokeUrl,omitempty"`
	// Scopes are the only scopes the plugin may ask for. The install screen lists them.
	Scopes []string `json:"scopes"`
	// APIHosts are the only hosts that net.fetch's auth: true sends the sign-in to. Each must also be a declared net:<host>.
	APIHosts []string `json:"apiHosts"`
	// ClientID is a client id shipped with the plugin (for a shared client, later). ClientIDField names a settings field of
	// type "text" where the person pastes their own; the person's wins.
	ClientID      string `json:"clientId,omitempty"`
	ClientIDField string `json:"clientIdField,omitempty"`
	// ClientSecretField names the settings field of type "secret" that holds the client secret, when the provider issued one.
	ClientSecretField string `json:"clientSecretField,omitempty"`
}

// ProviderName is the provider's name in plain words.
func (d OAuthDecl) ProviderName() string {
	if d.Provider != "" {
		return d.Provider
	}
	if u, err := url.Parse(d.AuthURL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return "the provider"
}

const (
	maxOAuthScopes = 20
	// redirectPath is where the browser comes back to.
	redirectPath = "/callback"
)

var scopeRe = regexp.MustCompile(`^[\x21\x23-\x5b\x5d-\x7e]{1,200}$`) // printable ASCII without space, quote or backslash

func oauthURL(what, raw string, bad func(string, ...any)) *url.URL {
	u, err := url.Parse(raw)
	if err != nil || raw == "" {
		bad("The sign-in %s %q is not a web address.", what, raw)
		return nil
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case u.Scheme != "https":
		bad("The sign-in %s must start with https://.", what)
	case u.User != nil:
		bad("The sign-in %s may not have a name or password in it.", what)
	case u.Fragment != "":
		bad("The sign-in %s may not have a # part.", what)
	case !hostRe.MatchString(host) || net.ParseIP(host) != nil:
		bad("The sign-in %s needs a host name such as accounts.example.com.", what)
	case u.Port() != "" && u.Port() != "443":
		bad("The sign-in %s may not use another port.", what)
	default:
		return u
	}
	return nil
}

func (m Manifest) validateOAuth() []string {
	var out []string
	bad := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	perms, _ := NewPerms(m.Permissions)
	asks := perms.Has(PermAuthOAuth)
	d := m.OAuth
	switch {
	case d == nil && asks:
		bad("A plugin with the auth:oauth permission declares its provider in \"oauth\" (authUrl, tokenUrl, scopes, apiHosts).")
		return out
	case d != nil && !asks:
		bad("plugin.json has an \"oauth\" part but does not ask for the auth:oauth permission.")
		return out
	case d == nil:
		return nil
	}
	if m.Main == "" {
		bad("Signing in needs code to use it.")
	}
	if d.Provider != "" {
		if msg := CheckWords("The sign-in provider", d.Provider, 40); msg != "" {
			bad("%s", msg)
		}
	}
	oauthURL("page (authUrl)", d.AuthURL, bad)
	if u := oauthURL("token address (tokenUrl)", d.TokenURL, bad); u != nil && !perms.Hosts[strings.ToLower(u.Hostname())] {
		bad("Glossa talks to %s to finish signing in, so the plugin must also ask for net:%s.", u.Hostname(), strings.ToLower(u.Hostname()))
	}
	if d.RevokeURL != "" {
		if u := oauthURL("sign-out address (revokeUrl)", d.RevokeURL, bad); u != nil && !perms.Hosts[strings.ToLower(u.Hostname())] {
			bad("Glossa talks to %s to sign out, so the plugin must also ask for net:%s.", u.Hostname(), strings.ToLower(u.Hostname()))
		}
	}
	if len(d.Scopes) == 0 {
		bad("The sign-in lists no scopes. Say what the plugin may ask for.")
	}
	if len(d.Scopes) > maxOAuthScopes {
		bad("The sign-in lists %d scopes, and %d is the most.", len(d.Scopes), maxOAuthScopes)
	}
	seen := map[string]bool{}
	for _, s := range d.Scopes {
		switch {
		case !scopeRe.MatchString(s):
			bad("The scope %q is not allowed: it is one word of up to 200 characters, with no spaces or quotes.", s)
		case seen[s]:
			bad("The scope %q is listed twice.", s)
		}
		seen[s] = true
	}
	if len(d.APIHosts) == 0 {
		bad("The sign-in names no apiHosts: the hosts that may be sent requests signed in.")
	}
	for _, h := range d.APIHosts {
		switch {
		case !hostRe.MatchString(h) || net.ParseIP(h) != nil:
			bad("The apiHosts entry %q is not a host name such as api.example.com.", h)
		case !perms.Hosts[h]:
			bad("The apiHosts entry %q must also be asked for as net:%s.", h, h)
		}
	}
	if d.ClientID == "" && d.ClientIDField == "" {
		bad("The sign-in needs a client id: a clientIdField the person fills in, or a clientId shipped with the plugin.")
	}
	if len(d.ClientID) > 300 || strings.ContainsAny(d.ClientID, " \t\r\n\"\\") {
		bad("The shipped clientId is not a plain code of up to 300 characters.")
	}
	field := func(id, want, what string) {
		if id == "" {
			return
		}
		if m.Settings != nil {
			for _, f := range m.Settings.Fields {
				if f.ID == id {
					if f.Type != want {
						bad("The settings field %q is the %s, so its type must be %s.", id, what, want)
					}
					return
				}
			}
		}
		bad("The sign-in uses a settings field %q for the %s, and the settings card has none.", id, what)
	}
	field(d.ClientIDField, "text", "client id")
	field(d.ClientSecretField, "secret", "client secret")
	return out
}

// Words for the scopes people are likely to meet; any other scope is shown as it is.
var scopeWords = map[string]string{
	"https://www.googleapis.com/auth/drive.file":     "See and change only the files in your Google Drive that it creates or that you pick for it.",
	"https://www.googleapis.com/auth/drive.appdata":  "Keep its own hidden data in your Google Drive.",
	"https://www.googleapis.com/auth/drive.readonly": "See all the files in your Google Drive, without changing them.",
	"https://www.googleapis.com/auth/drive":          "See, change and delete all the files in your Google Drive.",
	"openid":                                         "Know who you are, so you stay signed in.",
	"email":                                          "See your email address.",
	"profile":                                        "See your name and picture.",
}

// DescribeOAuth is the install screen's lines about what a plugin may ask its provider for: one for the sign-in, one per scope
// (in plain words, or the scope as it is when Glossa has no wording for it).
func DescribeOAuth(d *OAuthDecl) []string {
	if d == nil {
		return nil
	}
	out := []string{}
	for _, s := range d.Scopes {
		if w, ok := scopeWords[s]; ok {
			out = append(out, "Once you sign in to "+d.ProviderName()+": "+strings.ToLower(w[:1])+w[1:])
		} else {
			out = append(out, "Once you sign in to "+d.ProviderName()+", ask for the permission "+s+".")
		}
	}
	return out
}

// DescribeManifestPerms is DescribePerms with the lines about what each sign-in may ask for added after its permission.
func DescribeManifestPerms(m Manifest) []string {
	out := make([]string, 0, len(m.Permissions)+1)
	for _, s := range m.Permissions {
		out = append(out, DescribePerm(s))
		if s == PermAuthOAuth {
			out = append(out, DescribeOAuth(m.OAuth)...)
		}
	}
	return out
}

// MoreOAuth says what an update's sign-in asks for beyond what the installed version had (old may be nil): a new provider
// asks for everything again, the same provider only for its new scopes.
func MoreOAuth(old, now *OAuthDecl) []string {
	if now == nil {
		return nil
	}
	if old == nil || old.AuthURL != now.AuthURL || old.TokenURL != now.TokenURL {
		return DescribeOAuth(now)
	}
	had := map[string]bool{}
	for _, s := range old.Scopes {
		had[s] = true
	}
	more := &OAuthDecl{Provider: now.Provider, AuthURL: now.AuthURL}
	for _, s := range now.Scopes {
		if !had[s] {
			more.Scopes = append(more.Scopes, s)
		}
	}
	return DescribeOAuth(more)
}

// the stored sign-in ----------------------------------------------------------------------------------------------------

// OAuthSecretName is the password-store name of a plugin's sign-in. It is not the plugin's own key slot (SecretName), which the
// plugin can read.
func OAuthSecretName(plugin string) string { return "plugin." + plugin + ".oauth" }

// tokenBlob is what the password store holds for a sign-in.
type tokenBlob struct {
	Access    string   `json:"a"`
	Refresh   string   `json:"r,omitempty"`
	ExpiresAt int64    `json:"e"` // Unix milliseconds
	Scopes    []string `json:"s,omitempty"`
	ClientID  string   `json:"c,omitempty"`
}

func loadBlob(st secrets.Store, plugin string) (*tokenBlob, error) {
	v, err := st.Get(OAuthSecretName(plugin))
	if errors.Is(err, secrets.ErrNotFound) || (err == nil && v == "") {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var b tokenBlob
	if json.Unmarshal([]byte(v), &b) != nil || b.Access == "" {
		return nil, nil
	}
	return &b, nil
}

// OAuthRedact gives the sign-in's tokens, so a log line holding one is blanked out like any key.
func OAuthRedact(st secrets.Store, plugin string) []string {
	if st == nil {
		return nil
	}
	b, err := loadBlob(st, plugin)
	if err != nil || b == nil {
		return nil
	}
	return []string{b.Access, b.Refresh}
}

// OAuthConfig tunes the sign-in. Zero values are the defaults.
type OAuthConfig struct {
	Timeout   time.Duration // how long Glossa waits for the person to finish in the browser (default 5 minutes)
	Heartbeat time.Duration // how often the waiting call shows a notice, so it is not stopped for being quiet (default 45 s)
}

// authError is a failure worded for the person. The plugin may show it as it is.
func authError(code, format string, a ...any) error {
	return &codedError{code: code, msg: fmt.Sprintf(format, a...), plain: true}
}

// Error codes a plugin can test with e.code.
const (
	CodeAuthExpired   = "auth_expired"   // the provider no longer accepts the sign-in; it was cleared
	CodeAuthNeeded    = "auth_needed"    // not signed in
	CodeAuthFailed    = "auth_failed"    // the sign-in did not work
	CodeAuthCancelled = "auth_cancelled" // stopped before the person finished
	CodeAuthTimeout   = "auth_timeout"   // the person did not finish in time
)

// the client ------------------------------------------------------------------------------------------------------------

// authClient does the sign-in work for one plugin's runtime.
type authClient struct {
	id      string
	decl    OAuthDecl
	store   secrets.Store
	net     *netClient
	open    func(ctx context.Context, url string) error
	cfg     OAuthConfig
	creds   func(ctx context.Context) (clientID, clientSecret string, err error)
	flowMu  sync.Mutex // one sign-in at a time
	tokenMu sync.Mutex // reading, refreshing and writing the stored sign-in
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type callback struct {
	code string
	err  string // the provider's error code, when it sent one
}

var errCodeRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,40}$`)

const donePage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Glossa</title></head><body><p>%s</p></body></html>`

// signIn runs the whole flow. notify shows the person a line while Glossa waits (nil is fine).
func (a *authClient) signIn(ctx context.Context, scopes []string, offline bool, notify func(string)) (map[string]any, error) {
	if !a.flowMu.TryLock() {
		return nil, authError(CodeAuthFailed, "A sign-in is already open. Finish it in your browser first.")
	}
	defer a.flowMu.Unlock()
	if a.open == nil {
		return nil, authError(CodeAuthFailed, "There is no web browser to sign in with here.")
	}
	clientID, clientSecret, err := a.creds(ctx)
	if err != nil {
		return nil, err
	}
	if clientID == "" {
		return nil, authError(CodeAuthFailed, "Paste your %s client ID in this plugin's settings first.", a.decl.ProviderName())
	}
	timeout := a.cfg.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	beat := a.cfg.Heartbeat
	if beat <= 0 {
		beat = 45 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	verifier, err1 := randomToken(48) // 64 characters (RFC 7636 allows 43 to 128)
	state, err2 := randomToken(24)
	if err1 != nil || err2 != nil {
		return nil, authError(CodeAuthFailed, "Glossa could not make a safe random number.")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0") // this computer only, never 0.0.0.0
	if err != nil {
		return nil, authError(CodeAuthFailed, "Glossa could not open a place on this computer to finish signing in.")
	}
	port := ln.Addr().(*net.TCPAddr).Port
	redirect := "http://127.0.0.1:" + strconv.Itoa(port) + redirectPath
	results := make(chan callback, 1)
	var mu sync.Mutex
	used, strays := false, 0
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// say writes the whole page, with its length, and flushes it, so the connection can be closed right after.
		say := func(status int, text string) {
			page := fmt.Sprintf(donePage, text)
			w.Header().Set("Content-Length", strconv.Itoa(len(page)))
			w.WriteHeader(status)
			io.WriteString(w, page)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
		if req.Host != "127.0.0.1:"+strconv.Itoa(port) { // a web page elsewhere cannot point a name at this listener
			say(http.StatusForbidden, "This address is not for you.")
			return
		}
		if req.Method != http.MethodGet || req.URL.Path != redirectPath {
			say(http.StatusNotFound, "There is nothing here.")
			return
		}
		q := req.URL.Query()
		mu.Lock()
		defer mu.Unlock()
		if used {
			say(http.StatusGone, "This sign-in was already used. You can close this tab.")
			return
		}
		if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
			strays++
			say(http.StatusBadRequest, "This is not the sign-in Glossa started. You can close this tab.")
			if strays >= 5 { // something keeps knocking: give up rather than wait for it
				used = true
				results <- callback{err: "state"}
			}
			return
		}
		used = true
		if e := q.Get("error"); e != "" {
			if !errCodeRe.MatchString(e) {
				e = "error"
			}
			say(http.StatusOK, "Sign-in did not finish. You can close this tab and go back to Glossa.")
			results <- callback{err: e}
			return
		}
		code := q.Get("code")
		if code == "" || len(code) > 4096 {
			say(http.StatusOK, "Sign-in did not finish. You can close this tab and go back to Glossa.")
			results <- callback{err: "no_code"}
			return
		}
		say(http.StatusOK, "You can close this tab and go back to Glossa.")
		results <- callback{code: code}
	})
	go srv.Serve(ln)
	// The listener is closed however the sign-in ends. The page was already written and flushed, so nothing waits for a browser that
	// keeps a connection open.
	defer srv.Close()

	authURL, err := a.authorizeURL(clientID, redirect, state, pkceChallenge(verifier), scopes, offline)
	if err != nil {
		return nil, err
	}
	if err := a.open(ctx, authURL); err != nil {
		return nil, authError(CodeAuthFailed, "Glossa could not open your web browser.")
	}
	if notify != nil {
		notify("Finish signing in in your web browser.")
	}
	tick := time.NewTicker(beat)
	defer tick.Stop()
	var cb callback
wait:
	for {
		select {
		case cb = <-results:
			break wait
		case <-tick.C:
			if notify != nil {
				notify("Still waiting for you to finish signing in, in your web browser.")
			}
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, authError(CodeAuthTimeout, "Signing in took too long, so Glossa stopped waiting. Try again.")
			}
			return nil, authError(CodeAuthCancelled, "Signing in was stopped.")
		}
	}
	if cb.err != "" {
		if cb.err == "access_denied" {
			return nil, authError(CodeAuthCancelled, "You chose not to allow it, so you are not signed in.")
		}
		return nil, authError(CodeAuthFailed, "Signing in to %s did not finish (%s).", a.decl.ProviderName(), cb.err)
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {cb.code}, "redirect_uri": {redirect}, "client_id": {clientID}, "code_verifier": {verifier}}
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	tr, err := a.tokenRequest(ctx, form)
	if err != nil {
		return nil, err
	}
	granted := tr.scopes()
	if len(granted) == 0 {
		granted = scopes
	}
	blob := &tokenBlob{Access: tr.AccessToken, Refresh: tr.RefreshToken, ExpiresAt: a.nowMs() + tr.expiresInMs(), Scopes: granted, ClientID: clientID}
	if err := a.save(blob); err != nil {
		return nil, authError(CodeAuthFailed, "Glossa could not keep the sign-in in your computer's password store.")
	}
	return blob.status(a.nowMs()), nil
}

func (a *authClient) nowMs() int64 { return a.net.cfg.Now().UnixMilli() }

// authorizeURL is the page the browser is opened at.
func (a *authClient) authorizeURL(clientID, redirect, state, challenge string, scopes []string, offline bool) (string, error) {
	u, err := url.Parse(a.decl.AuthURL)
	if err != nil {
		return "", authError(CodeAuthFailed, "The sign-in page address is not valid.")
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirect)
	q.Set("scope", strings.Join(scopes, " "))
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	if offline {
		q.Set("access_type", "offline")
		q.Set("prompt", "consent")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// tokenReply is a token endpoint's answer.
type tokenReply struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
}

func (t tokenReply) scopes() []string { return strings.Fields(t.Scope) }
func (t tokenReply) expiresInMs() int64 {
	if t.ExpiresIn <= 0 {
		return 3600 * 1000 // a provider that does not say: an hour, and a 401 refreshes sooner
	}
	return t.ExpiresIn * 1000
}

// errInvalidGrant is the provider saying the refresh token or code is no good any more.
var errInvalidGrant = errors.New("invalid_grant")

// tokenRequest posts a form to the token endpoint. The reply is read, never logged, and never given to the plugin.
func (a *authClient) tokenRequest(ctx context.Context, form url.Values) (tokenReply, error) {
	rep, err := a.net.fetch(ctx, a.decl.TokenURL, FetchInit{Method: "POST", Body: form.Encode(),
		Headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Accept": "application/json"}})
	if err != nil {
		return tokenReply{}, authError(CodeAuthFailed, "Glossa could not reach %s to finish signing in.", a.decl.ProviderName())
	}
	var tr tokenReply
	_ = json.Unmarshal([]byte(rep.Body), &tr)
	if !rep.OK || tr.Error != "" {
		code := tr.Error
		if !errCodeRe.MatchString(code) {
			code = "status " + strconv.Itoa(rep.Status)
		}
		if code == "invalid_grant" {
			return tokenReply{}, errInvalidGrant
		}
		return tokenReply{}, authError(CodeAuthFailed, "%s would not accept the sign-in (%s).", a.decl.ProviderName(), code)
	}
	if tr.AccessToken == "" || (tr.TokenType != "" && !strings.EqualFold(tr.TokenType, "bearer")) {
		return tokenReply{}, authError(CodeAuthFailed, "%s answered in a way Glossa does not understand.", a.decl.ProviderName())
	}
	return tr, nil
}

func (a *authClient) save(b *tokenBlob) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return a.store.Set(OAuthSecretName(a.id), string(raw))
}

func (b *tokenBlob) status(now int64) map[string]any {
	scopes := b.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	return map[string]any{"signedIn": b.Refresh != "" || b.ExpiresAt > now, "scopes": scopes, "expiresAt": b.ExpiresAt}
}

// status says whether the plugin is signed in. It never touches the network.
func (a *authClient) status() (map[string]any, error) {
	a.tokenMu.Lock()
	defer a.tokenMu.Unlock()
	b, err := loadBlob(a.store, a.id)
	if err != nil {
		return nil, authError(CodeAuthFailed, "Glossa could not read your computer's password store.")
	}
	if b == nil {
		return map[string]any{"signedIn": false, "scopes": []string{}, "expiresAt": 0}, nil
	}
	return b.status(a.nowMs()), nil
}

// expiredError clears the sign-in and words the failure.
func (a *authClient) expired() error {
	_ = a.store.Delete(OAuthSecretName(a.id))
	return authError(CodeAuthExpired, "Sign in to %s again.", a.decl.ProviderName())
}

// bearer gives the access token to send, refreshing it first when it has run out (or, when stale is the token a request just
// failed with, when it has not already been replaced since).
func (a *authClient) bearer(ctx context.Context, stale string) (string, error) {
	a.tokenMu.Lock()
	defer a.tokenMu.Unlock()
	b, err := loadBlob(a.store, a.id)
	if err != nil {
		return "", authError(CodeAuthFailed, "Glossa could not read your computer's password store.")
	}
	if b == nil {
		return "", authError(CodeAuthNeeded, "Sign in to %s first.", a.decl.ProviderName())
	}
	now := a.nowMs()
	if stale == "" && b.ExpiresAt-60_000 > now {
		return b.Access, nil
	}
	if stale != "" && b.Access != stale {
		return b.Access, nil // another call has already refreshed it
	}
	if b.Refresh == "" {
		return "", a.expired()
	}
	_, secret, err := a.creds(ctx)
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {b.Refresh}, "client_id": {b.ClientID}}
	if secret != "" {
		form.Set("client_secret", secret)
	}
	tr, err := a.tokenRequest(ctx, form)
	if errors.Is(err, errInvalidGrant) {
		return "", a.expired()
	}
	if err != nil {
		return "", err
	}
	b.Access, b.ExpiresAt = tr.AccessToken, now+tr.expiresInMs()
	if tr.RefreshToken != "" {
		b.Refresh = tr.RefreshToken
	}
	if s := tr.scopes(); len(s) > 0 {
		b.Scopes = s
	}
	if err := a.save(b); err != nil {
		return "", authError(CodeAuthFailed, "Glossa could not keep the sign-in in your computer's password store.")
	}
	return b.Access, nil
}

// signOut asks the provider to revoke the sign-in, when it said how (best effort), and clears it either way.
func (a *authClient) signOut(ctx context.Context) (map[string]any, error) {
	a.tokenMu.Lock()
	defer a.tokenMu.Unlock()
	b, _ := loadBlob(a.store, a.id)
	revoked := false
	if b != nil && a.decl.RevokeURL != "" {
		tok := b.Refresh
		if tok == "" {
			tok = b.Access
		}
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		rep, err := a.net.fetch(rctx, a.decl.RevokeURL, FetchInit{Method: "POST", Body: url.Values{"token": {tok}}.Encode(),
			Headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded"}})
		cancel()
		revoked = err == nil && rep.OK
	}
	if err := a.store.Delete(OAuthSecretName(a.id)); err != nil {
		return nil, authError(CodeAuthFailed, "Glossa could not clear the sign-in from your computer's password store.")
	}
	return map[string]any{"signedIn": false, "revoked": revoked}, nil
}

// fetch sends a request signed in. A 401 refreshes the access token and asks once more.
func (a *authClient) fetch(ctx context.Context, rawURL string, in FetchInit) (FetchReply, error) {
	tok, err := a.bearer(ctx, "")
	if err != nil {
		return FetchReply{}, err
	}
	rep, err := a.send(ctx, rawURL, in, tok)
	if err != nil || rep.Status != http.StatusUnauthorized {
		return rep, err
	}
	tok2, err := a.bearer(ctx, tok)
	if err != nil {
		return FetchReply{}, err
	}
	return a.send(ctx, rawURL, in, tok2)
}

func (a *authClient) send(ctx context.Context, rawURL string, in FetchInit, token string) (FetchReply, error) {
	h := make(map[string]string, len(in.Headers)+1)
	for k, v := range in.Headers {
		if strings.EqualFold(k, "authorization") {
			continue // the plugin never chooses the sign-in header
		}
		h[k] = v
	}
	h["Authorization"] = "Bearer " + token
	in.Headers = h
	return a.net.fetch(ctx, rawURL, in)
}

// the glossa.auth object ------------------------------------------------------------------------------------------------

// authClient is made on the plugin's goroutine the first time it is needed.
func (r *Runtime) authClient() *authClient {
	r.need(PermAuthOAuth)
	if r.m.OAuth == nil {
		r.throw("this plugin has no sign-in declared in plugin.json")
	}
	if r.authc == nil {
		if r.svc.Secret.Store == nil {
			r.throw("there is no password store available")
		}
		if r.netc == nil {
			r.netc = newNetClient(r.perms, r.svc.Version, r.svc.Net)
		}
		d := *r.m.OAuth
		var field *Field
		if r.m.Settings != nil && d.ClientIDField != "" {
			for i := range r.m.Settings.Fields {
				if r.m.Settings.Fields[i].ID == d.ClientIDField {
					field = &r.m.Settings.Fields[i]
				}
			}
		}
		settings, store, id := r.svc.Settings, r.svc.Secret.Store, r.m.ID
		r.authc = &authClient{id: id, decl: d, store: store, net: r.netc, open: r.svc.OpenBrowser, cfg: r.svc.OAuth,
			creds: func(ctx context.Context) (string, string, error) {
				clientID := d.ClientID
				if field != nil && settings != nil {
					vals, err := settings.Load(ctx, id, fieldInfo{Field: *field}.scope())
					if err != nil {
						return "", "", err
					}
					var typed string
					_ = json.Unmarshal(vals[field.ID], &typed)
					if t := strings.TrimSpace(typed); t != "" {
						clientID = t
					}
				}
				secret := ""
				if d.ClientSecretField != "" {
					if v, err := store.Get(SecretName(id)); err == nil {
						secret = strings.TrimSpace(v)
					}
				}
				return clientID, secret, nil
			}}
	}
	return r.authc
}

// installAuth adds glossa.auth.
func (r *Runtime) installAuth(g *goja.Object) {
	vm := r.vm
	auth := vm.NewObject()
	_ = auth.Set("signIn", func(call goja.FunctionCall) goja.Value {
		r.need(PermAuthOAuth)
		opts := r.argMap(call, 0)
		inv := r.person()
		if inv == nil {
			r.throw("signing in can only start while the person is using the plugin")
		}
		a := r.authClient()
		scopes := a.decl.Scopes
		if raw, ok := opts["scopes"]; ok {
			list, isList := raw.([]any)
			if !isList || len(list) == 0 {
				r.throw("scopes is a list of the scopes to ask for")
			}
			scopes = nil
			for _, e := range list {
				s, _ := e.(string)
				if !slices.Contains(a.decl.Scopes, s) {
					r.throw("this plugin did not declare the scope %q in plugin.json", s)
				}
				if !slices.Contains(scopes, s) {
					scopes = append(scopes, s)
				}
			}
		}
		offline, _ := opts["offline"].(bool)
		notify := func(text string) {
			select {
			case inv.events <- Event{Kind: "notice", Text: text}:
			default:
			}
		}
		return r.async(func(ctx context.Context) (any, error) { return a.signIn(ctx, scopes, offline, notify) })
	})
	_ = auth.Set("signOut", func(call goja.FunctionCall) goja.Value {
		a := r.authClient()
		return r.async(func(ctx context.Context) (any, error) { return a.signOut(ctx) })
	})
	_ = auth.Set("status", func(call goja.FunctionCall) goja.Value {
		a := r.authClient()
		return r.async(func(ctx context.Context) (any, error) { return a.status() })
	})
	_ = g.Set("auth", auth)
}

// signedFetch is net.fetch's and net.download's path when auth: true was asked. It runs on the plugin's goroutine, and returns
// the function that does the work.
func (r *Runtime) signedFetch(rawURL string) func(ctx context.Context, in FetchInit) (FetchReply, error) {
	a := r.authClient()
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" || u.Scheme != "https" || !slices.Contains(a.decl.APIHosts, strings.ToLower(u.Hostname())) {
		r.throw("signed-in requests go only to https addresses at the hosts the sign-in names (%s)", strings.Join(a.decl.APIHosts, ", "))
	}
	return func(ctx context.Context, in FetchInit) (FetchReply, error) { return a.fetch(ctx, rawURL, in) }
}
