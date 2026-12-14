package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A fake OAuth provider on a TLS server on this computer (every https request of the plugin goes to it), and a fake
// "browser" that gets the address Glossa would open and makes the redirect request itself. Nothing leaves this computer.

type fakeProvider struct {
	mu          sync.Mutex
	tokenForms  []url.Values
	revokeForms []url.Values
	apiAuth     []string // the Authorization header of each request to /api
	apiHosts    []string
	refreshes   int
	accessN     int
	refreshFail string // a refresh answers 400 with this error
	revokeFail  bool
	rejectOld   bool // /api answers 401 to any access token but the newest
	newest      string
	challenge   string // from the authorization address
	verifierOK  bool
}

func (p *fakeProvider) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		switch r.URL.Path {
		case "/token":
			b, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(b))
			p.tokenForms = append(p.tokenForms, form)
			w.Header().Set("Content-Type", "application/json")
			if form.Get("grant_type") == "refresh_token" {
				p.refreshes++
				if p.refreshFail != "" {
					w.WriteHeader(400)
					fmt.Fprintf(w, `{"error":%q,"error_description":"Token has been expired or revoked."}`, p.refreshFail)
					return
				}
				p.accessN++
				p.newest = fmt.Sprintf("access-%d", p.accessN)
				fmt.Fprintf(w, `{"access_token":%q,"expires_in":3600,"token_type":"Bearer","scope":"https://www.googleapis.com/auth/drive.file"}`, p.newest)
				return
			}
			if form.Get("grant_type") != "authorization_code" || form.Get("code") != "the-code" {
				w.WriteHeader(400)
				fmt.Fprint(w, `{"error":"invalid_grant"}`)
				return
			}
			p.verifierOK = pkceChallenge(form.Get("code_verifier")) == p.challenge && p.challenge != ""
			p.accessN++
			p.newest = fmt.Sprintf("access-%d", p.accessN)
			fmt.Fprintf(w, `{"access_token":%q,"refresh_token":"refresh-secret-1","expires_in":3600,"token_type":"Bearer","scope":"https://www.googleapis.com/auth/drive.file"}`, p.newest)
		case "/revoke":
			b, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(b))
			p.revokeForms = append(p.revokeForms, form)
			if p.revokeFail {
				w.WriteHeader(500)
				return
			}
		case "/api":
			auth := r.Header.Get("Authorization")
			p.apiAuth = append(p.apiAuth, auth)
			if p.rejectOld && auth != "Bearer "+p.newest {
				w.WriteHeader(401)
				return
			}
			fmt.Fprint(w, `{"files":[]}`)
		default:
			w.WriteHeader(404)
		}
	})
}

// browser is the fake web browser.
type browser struct {
	mu     sync.Mutex
	opened []string
	redir  string // redirect_uri of the last sign-in page
	state  string
	// act decides what the person does on the page; the default is to allow it.
	act func(b *browser, authURL *url.URL)
}

func (b *browser) open(_ context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.opened = append(b.opened, raw)
	b.redir, b.state = u.Query().Get("redirect_uri"), u.Query().Get("state")
	act := b.act
	b.mu.Unlock()
	if act == nil {
		act = (*browser).allow
	}
	go act(b, u)
	return nil
}

func (b *browser) allow(u *url.URL) {
	b.redirect("code=the-code&state=" + url.QueryEscape(u.Query().Get("state")))
}

func (b *browser) redirect(query string) (int, string, error) {
	b.mu.Lock()
	redir := b.redir
	b.mu.Unlock()
	c := &http.Client{Timeout: 3 * time.Second}
	res, err := c.Get(redir + "?" + query)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body), nil
}

func (b *browser) lastURL() *url.URL {
	b.mu.Lock()
	defer b.mu.Unlock()
	u, _ := url.Parse(b.opened[len(b.opened)-1])
	return u
}

type authRig struct {
	*rig
	p      *fakeProvider
	b      *browser
	now    atomic.Int64
	seenWb *seen
}

const oauthPluginCode = `glossa.register({
  async signIn(a) { return await glossa.auth.signIn(a || {}); },
  async status() { return await glossa.auth.status(); },
  async signOut() { return await glossa.auth.signOut(); },
  async get(a) { const r = await glossa.net.fetch(a.url || "https://api.example.com/api", { auth: true, headers: a.headers }); return { status: r.status, body: r.body }; },
  async dl() { const r = await glossa.net.download("https://api.example.com/api", { auth: true }); return { status: r.status }; },
  async tryAll() {
    const out = {};
    try { await glossa.auth.signIn({ scopes: ["https://www.googleapis.com/auth/drive"] }); out.scope = "allowed"; } catch (e) { out.scope = e.message; }
    try { await glossa.settings.set("clientId", "mine"); out.set = "allowed"; } catch (e) { out.set = e.message; }
    return out;
  },
  async logAll(a) {
    try { glossa.log(JSON.stringify(await glossa.auth.signIn({ offline: true }))); glossa.log(JSON.stringify(await glossa.auth.status())); const r = await glossa.net.fetch("https://api.example.com/api", { auth: true }); console.log(JSON.stringify(r)); }
    catch (e) { console.error(String(e.message)); }
    return "ok";
  },
});`

func oauthManifest() Manifest {
	m := withPerms("auth:oauth", "net:oauth.example.com", "net:api.example.com", "net:other.example.com", "settings", "secret")
	m.Settings = &Card{Fields: []Field{{ID: "clientId", Type: "text", Label: "Client ID"}, {ID: "clientSecret", Type: "secret", Label: "Client secret"}}}
	m.OAuth = &OAuthDecl{Provider: "Fake Provider", AuthURL: "https://oauth.example.com/auth", TokenURL: "https://oauth.example.com/token", RevokeURL: "https://oauth.example.com/revoke",
		Scopes: []string{"https://www.googleapis.com/auth/drive.file"}, APIHosts: []string{"api.example.com"}, ClientIDField: "clientId", ClientSecretField: "clientSecret"}
	return m
}

func newAuthRig(t *testing.T) (*authRig, *Runtime) {
	t.Helper()
	g := &authRig{rig: newRig(t), p: &fakeProvider{}, b: &browser{}}
	cfg, sn := fakeWeb(t, g.p.handler())
	g.seenWb = sn
	g.now.Store(time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC).UnixMilli())
	cfg.Now = func() time.Time { return time.UnixMilli(g.now.Load()) }
	g.svc.Net = cfg
	g.svc.OpenBrowser = g.b.open
	g.svc.OAuth = OAuthConfig{Timeout: 5 * time.Second, Heartbeat: time.Second}
	g.svc.Redact = func() []string {
		v, _ := g.secrets.Get(SecretName("demo-tool"))
		return append([]string{v}, OAuthRedact(g.secrets, "demo-tool")...)
	}
	// the person has pasted their own client
	_ = g.svc.Settings.Save(context.Background(), "demo-tool", "device", map[string]json.RawMessage{"clientId": json.RawMessage(`"my-client-id"`)})
	_ = g.secrets.Set(SecretName("demo-tool"), "client-secret-xyz")
	// the fake token endpoint checks the PKCE challenge the browser saw
	g.b.act = func(b *browser, u *url.URL) {
		g.p.mu.Lock()
		g.p.challenge = u.Query().Get("code_challenge")
		g.p.mu.Unlock()
		b.allow(u)
	}
	return g, g.run(t, oauthManifest(), oauthPluginCode)
}

// callPerson runs a handler the way a menu entry does: the person started it. It returns the result, the notices, and the error.
func callPerson(t *testing.T, r *Runtime, name string, arg any) (string, []string, error) {
	t.Helper()
	inv, err := r.Start(name, arg, true)
	if err != nil {
		return "", nil, err
	}
	var notices []string
	for {
		ev, err := inv.Next(context.Background())
		if err != nil {
			return "", notices, err
		}
		switch ev.Kind {
		case "notice":
			notices = append(notices, ev.Text)
		case "done":
			return string(ev.Result), notices, ev.Err
		}
	}
}

func portClosed(t *testing.T, redirect string) bool {
	t.Helper()
	u, _ := url.Parse(redirect)
	c, err := net.DialTimeout("tcp", u.Host, time.Second)
	if err != nil {
		return true
	}
	c.Close()
	return false
}

func TestSignInStoresTheTokensAndTheyNeverReachThePlugin(t *testing.T) {
	g, r := newAuthRig(t)
	out, notices, err := callPerson(t, r, "signIn", map[string]any{"offline": true})
	if err != nil {
		t.Fatal(err)
	}
	var res struct {
		SignedIn  bool     `json:"signedIn"`
		Scopes    []string `json:"scopes"`
		ExpiresAt int64    `json:"expiresAt"`
	}
	if json.Unmarshal([]byte(out), &res) != nil || !res.SignedIn || len(res.Scopes) != 1 || res.ExpiresAt != g.now.Load()+3600*1000 {
		t.Fatal(out)
	}
	for _, secret := range []string{"access-1", "refresh-secret-1", "the-code", "my-client-id"} {
		if strings.Contains(out, secret) {
			t.Fatalf("the plugin was given %q: %s", secret, out)
		}
	}
	if len(notices) == 0 {
		t.Fatal("the person was told nothing while the browser was open")
	}
	// kept in the password store, not in the plugin's own key slot
	blob, _ := loadBlob(g.secrets, "demo-tool")
	if blob == nil || blob.Access != "access-1" || blob.Refresh != "refresh-secret-1" {
		t.Fatalf("%+v", blob)
	}
	if v, _ := g.secrets.Get(SecretName("demo-tool")); v != "client-secret-xyz" {
		t.Fatalf("the plugin's own slot changed: %q", v)
	}
	// the page the browser was sent to
	u := g.b.lastURL()
	q := u.Query()
	if u.Host != "oauth.example.com" || u.Path != "/auth" || q.Get("response_type") != "code" || q.Get("client_id") != "my-client-id" ||
		q.Get("code_challenge_method") != "S256" || q.Get("scope") != "https://www.googleapis.com/auth/drive.file" ||
		q.Get("access_type") != "offline" || q.Get("prompt") != "consent" || len(q.Get("state")) < 20 || len(q.Get("code_challenge")) != 43 {
		t.Fatal(u.String())
	}
	if !strings.HasPrefix(q.Get("redirect_uri"), "http://127.0.0.1:") {
		t.Fatal("the redirect is not on 127.0.0.1:", q.Get("redirect_uri"))
	}
	// the token endpoint got the verifier that matches the challenge, the client, and the secret the person pasted
	g.p.mu.Lock()
	form := g.p.tokenForms[0]
	ok := g.p.verifierOK
	g.p.mu.Unlock()
	if !ok || form.Get("client_id") != "my-client-id" || form.Get("client_secret") != "client-secret-xyz" || form.Get("redirect_uri") != q.Get("redirect_uri") || len(form.Get("code_verifier")) < 43 {
		t.Fatalf("PKCE or the form: ok=%v %v", ok, form)
	}
	// the listener is gone
	if !portClosed(t, q.Get("redirect_uri")) {
		t.Fatal("the listener is still open after the sign-in")
	}
	// status tells the same, and nothing secret
	out, _, err = callPerson(t, r, "status", nil)
	if err != nil || !strings.Contains(out, `"signedIn":true`) || strings.Contains(out, "access-1") || strings.Contains(out, "refresh") {
		t.Fatal(out, err)
	}
}

func TestWithoutOfflineThereIsNoRefreshRequestAndNoSecretMeansNoneIsSent(t *testing.T) {
	g, r := newAuthRig(t)
	_ = g.secrets.Delete(SecretName("demo-tool"))
	if _, _, err := callPerson(t, r, "signIn", nil); err != nil {
		t.Fatal(err)
	}
	q := g.b.lastURL().Query()
	if q.Get("access_type") != "" || q.Get("prompt") != "" {
		t.Fatal("offline was not asked for:", q)
	}
	g.p.mu.Lock()
	defer g.p.mu.Unlock()
	if _, has := g.p.tokenForms[0]["client_secret"]; has {
		t.Fatal("a secret was sent that the person never gave")
	}
}

func TestAWrongStateIsRefusedAndASecondRequestIsRefused(t *testing.T) {
	g, r := newAuthRig(t)
	var wrongStatus, wrongBody, secondStatus int
	var wrongText string
	var secondErr error
	done := make(chan struct{})
	g.b.act = func(b *browser, u *url.URL) {
		defer close(done)
		g.p.mu.Lock()
		g.p.challenge = u.Query().Get("code_challenge")
		g.p.mu.Unlock()
		wrongStatus, wrongText, _ = b.redirect("code=the-code&state=not-the-state")
		wrongBody = len(wrongText)
		// nothing may have been exchanged yet
		g.p.mu.Lock()
		n := len(g.p.tokenForms)
		g.p.mu.Unlock()
		if n != 0 {
			wrongStatus = -1
		}
		// the right one, then another right one
		b.allow(u)
		secondStatus, _, secondErr = b.redirect("code=the-code&state=" + url.QueryEscape(u.Query().Get("state")))
	}
	if _, _, err := callPerson(t, r, "signIn", nil); err != nil {
		t.Fatal(err)
	}
	<-done
	if wrongStatus != 400 || wrongBody == 0 || strings.Contains(wrongText, "<script") {
		t.Fatalf("the wrong state got %d %q", wrongStatus, wrongText)
	}
	if secondErr == nil && secondStatus == 200 {
		t.Fatal("a second request was accepted")
	}
	g.p.mu.Lock()
	defer g.p.mu.Unlock()
	if len(g.p.tokenForms) != 1 {
		t.Fatalf("the code was exchanged %d times", len(g.p.tokenForms))
	}
}

func TestOnlyTheRedirectPathAndOnlyOurOwnAddressAreServed(t *testing.T) {
	g, r := newAuthRig(t)
	var codes []int
	done := make(chan struct{})
	g.b.act = func(b *browser, u *url.URL) {
		defer close(done)
		g.p.mu.Lock()
		g.p.challenge = u.Query().Get("code_challenge")
		g.p.mu.Unlock()
		base := strings.TrimSuffix(b.redir, redirectPath)
		for _, path := range []string{"/", "/other", "/callback/x"} {
			res, err := http.Get(base + path + "?code=the-code&state=" + url.QueryEscape(u.Query().Get("state")))
			if err == nil {
				codes = append(codes, res.StatusCode)
				res.Body.Close()
			}
		}
		req, _ := http.NewRequest("GET", b.redir+"?code=the-code&state="+url.QueryEscape(u.Query().Get("state")), nil)
		req.Host = "evil.example.com" // a name pointed at this computer
		if res, err := http.DefaultClient.Do(req); err == nil {
			codes = append(codes, res.StatusCode)
			res.Body.Close()
		}
		post, _ := http.Post(b.redir+"?code=the-code&state="+url.QueryEscape(u.Query().Get("state")), "text/plain", strings.NewReader("x"))
		if post != nil {
			codes = append(codes, post.StatusCode)
			post.Body.Close()
		}
		b.allow(u)
	}
	if _, _, err := callPerson(t, r, "signIn", nil); err != nil {
		t.Fatal(err)
	}
	<-done
	for _, c := range codes {
		if c == 200 {
			t.Fatalf("a request that was not the redirect was answered 200: %v", codes)
		}
	}
	if len(codes) != 5 {
		t.Fatal(codes)
	}
}

func TestDecliningFailsAndClosesTheListener(t *testing.T) {
	g, r := newAuthRig(t)
	g.b.act = func(b *browser, u *url.URL) {
		b.redirect("error=access_denied&state=" + url.QueryEscape(u.Query().Get("state")))
	}
	_, _, err := callPerson(t, r, "signIn", nil)
	if err == nil || !strings.Contains(err.Error(), "chose not to allow") {
		t.Fatal(err)
	}
	if !portClosed(t, g.b.redir) {
		t.Fatal("the listener is still open")
	}
	if blob, _ := loadBlob(g.secrets, "demo-tool"); blob != nil {
		t.Fatal("something was stored")
	}
}

func TestTheListenerClosesAfterATimeoutAndSaysSo(t *testing.T) {
	g, r := newAuthRig(t)
	g.svc.OAuth = OAuthConfig{Timeout: 400 * time.Millisecond, Heartbeat: 60 * time.Millisecond}
	r.Close()
	r = g.run(t, oauthManifest(), oauthPluginCode)
	g.b.act = func(*browser, *url.URL) {} // the person never comes back
	_, notices, err := callPerson(t, r, "signIn", nil)
	if err == nil || !strings.Contains(err.Error(), "took too long") {
		t.Fatal(err)
	}
	if len(notices) < 3 {
		t.Fatalf("a long wait should keep showing something, got %v", notices)
	}
	if !portClosed(t, g.b.redir) {
		t.Fatal("the listener is still open after the timeout")
	}
}

func TestTheListenerClosesWhenTheSignInIsCancelled(t *testing.T) {
	g, r := newAuthRig(t)
	g.b.act = func(*browser, *url.URL) {}
	inv, err := r.Start("signIn", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	for { // until the page is open
		ev, err := inv.Next(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == "notice" {
			break
		}
	}
	g.b.mu.Lock()
	redir := g.b.redir
	g.b.mu.Unlock()
	if portClosed(t, redir) {
		t.Fatal("the listener was not open while waiting")
	}
	r.Close() // Glossa stops the plugin: the sign-in is cancelled
	deadline := time.Now().Add(3 * time.Second)
	for !portClosed(t, redir) {
		if time.Now().After(deadline) {
			t.Fatal("the listener is still open after the cancel")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSignInOnlyStartsWhilePersonUsesThePluginAndNeedsAClient(t *testing.T) {
	g, r := newAuthRig(t)
	if _, err := call(t, r, "signIn", nil); err == nil || !strings.Contains(err.Error(), "only start while the person is using the plugin") {
		t.Fatal(err)
	}
	if len(g.b.opened) != 0 {
		t.Fatal("a browser was opened for a plugin on its own")
	}
	_ = g.svc.Settings.Save(context.Background(), "demo-tool", "device", map[string]json.RawMessage{})
	if _, _, err := callPerson(t, r, "signIn", nil); err == nil || !strings.Contains(err.Error(), "client ID") {
		t.Fatal(err)
	}
	if len(g.b.opened) != 0 {
		t.Fatal("a browser was opened without a client")
	}
}

func TestThePluginCannotAskForAnUndeclaredScopeOrChangeTheClient(t *testing.T) {
	g, r := newAuthRig(t)
	out, _, err := callPerson(t, r, "tryAll", nil)
	if err != nil || !strings.Contains(out, "did not declare the scope") || !strings.Contains(out, "nly the person can type the sign-in's client ID") {
		t.Fatal(out, err)
	}
	if len(g.b.opened) != 0 {
		t.Fatal("a browser was opened")
	}
}

func TestAuthTrueAddsTheBearerHeaderOnlyAtTheNamedHosts(t *testing.T) {
	g, r := newAuthRig(t)
	if _, _, err := callPerson(t, r, "signIn", map[string]any{"offline": true}); err != nil {
		t.Fatal(err)
	}
	out, err := call(t, r, "get", map[string]any{"headers": map[string]string{"Authorization": "Bearer stolen", "X-Other": "1"}})
	if err != nil || !strings.Contains(out, `"status":200`) {
		t.Fatal(out, err)
	}
	if _, err := call(t, r, "dl", nil); err != nil {
		t.Fatal(err)
	}
	g.p.mu.Lock()
	got := append([]string{}, g.p.apiAuth...)
	g.p.mu.Unlock()
	if len(got) != 2 || got[0] != "Bearer access-1" || got[1] != "Bearer access-1" {
		t.Fatalf("the provider saw %v", got)
	}
	// a declared host that the sign-in does not name never gets the token; nor does a plain address
	for _, u := range []string{"https://other.example.com/api", "https://oauth.example.com/token", "http://api.example.com/api"} {
		if _, err := call(t, r, "get", map[string]any{"url": u}); err == nil || !strings.Contains(err.Error(), "igned-in requests go only to") {
			t.Fatalf("%s: %v", u, err)
		}
	}
	g.p.mu.Lock()
	defer g.p.mu.Unlock()
	if len(g.p.apiAuth) != 2 {
		t.Fatal("a signed-in request went somewhere it should not")
	}
}

func TestAnExpiredAccessTokenIsRefreshedOnceAndATokenIsReusedUntilThen(t *testing.T) {
	g, r := newAuthRig(t)
	if _, _, err := callPerson(t, r, "signIn", map[string]any{"offline": true}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := call(t, r, "get", map[string]any{}); err != nil {
			t.Fatal(err)
		}
	}
	g.p.mu.Lock()
	if g.p.refreshes != 0 {
		t.Fatal("a token that was still good was refreshed")
	}
	g.p.mu.Unlock()
	g.now.Add(3600*1000 - 30_000) // inside the minute before it runs out
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := call(t, r, "get", map[string]any{}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	g.p.mu.Lock()
	defer g.p.mu.Unlock()
	if g.p.refreshes != 1 {
		t.Fatalf("refreshed %d times", g.p.refreshes)
	}
	last := g.p.apiAuth[len(g.p.apiAuth)-1]
	if last != "Bearer access-2" {
		t.Fatal(last)
	}
	rf := g.p.tokenForms[len(g.p.tokenForms)-1]
	if rf.Get("grant_type") != "refresh_token" || rf.Get("refresh_token") != "refresh-secret-1" || rf.Get("client_id") != "my-client-id" || rf.Get("client_secret") != "client-secret-xyz" {
		t.Fatal(rf)
	}
	blob, _ := loadBlob(g.secrets, "demo-tool")
	if blob.Access != "access-2" || blob.Refresh != "refresh-secret-1" {
		t.Fatalf("%+v", blob)
	}
}

func TestA401RefreshesOnceAndAsksAgain(t *testing.T) {
	g, r := newAuthRig(t)
	if _, _, err := callPerson(t, r, "signIn", map[string]any{"offline": true}); err != nil {
		t.Fatal(err)
	}
	g.p.mu.Lock()
	g.p.rejectOld = true
	g.p.newest = "access-revoked-elsewhere" // the provider no longer takes access-1; a refresh gives access-2, which it does take
	g.p.mu.Unlock()
	out, err := call(t, r, "get", map[string]any{})
	if err != nil || !strings.Contains(out, `"status":200`) {
		t.Fatal(out, err)
	}
	g.p.mu.Lock()
	defer g.p.mu.Unlock()
	if g.p.refreshes != 1 || len(g.p.apiAuth) != 2 || g.p.apiAuth[0] != "Bearer access-1" || g.p.apiAuth[1] != "Bearer access-2" {
		t.Fatalf("refreshes %d, requests %v", g.p.refreshes, g.p.apiAuth)
	}
}

func TestInvalidGrantClearsTheSignInAndSaysToSignInAgain(t *testing.T) {
	g, r := newAuthRig(t)
	if _, _, err := callPerson(t, r, "signIn", map[string]any{"offline": true}); err != nil {
		t.Fatal(err)
	}
	g.p.mu.Lock()
	g.p.refreshFail = "invalid_grant"
	g.p.mu.Unlock()
	g.now.Add(2 * 3600 * 1000)
	_, err := call(t, r, "get", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "Sign in to Fake Provider again.") {
		t.Fatal(err)
	}
	if e, ok := err.(*Error); !ok || !e.Plain || e.Code != CodeAuthExpired {
		t.Fatalf("not a plain error with a code: %#v", err)
	}
	if blob, _ := loadBlob(g.secrets, "demo-tool"); blob != nil {
		t.Fatal("the stored sign-in was not cleared")
	}
	out, _ := call(t, r, "status", nil)
	if !strings.Contains(out, `"signedIn":false`) {
		t.Fatal(out)
	}
	// another failure (not invalid_grant) keeps the sign-in
	_, _, _ = callPerson(t, r, "signIn", map[string]any{"offline": true})
	g.p.mu.Lock()
	g.p.refreshFail = "temporarily_unavailable"
	g.p.mu.Unlock()
	g.now.Add(2 * 3600 * 1000)
	if _, err := call(t, r, "get", map[string]any{}); err == nil {
		t.Fatal("a failed refresh went through")
	}
	if blob, _ := loadBlob(g.secrets, "demo-tool"); blob == nil {
		t.Fatal("a passing failure cleared the sign-in")
	}
}

func TestSignedOutAsksForSignInAndSignOutRevokesAndClears(t *testing.T) {
	g, r := newAuthRig(t)
	if _, err := call(t, r, "get", map[string]any{}); err == nil || !strings.Contains(err.Error(), "Sign in to Fake Provider first") {
		t.Fatal(err)
	}
	if _, _, err := callPerson(t, r, "signIn", map[string]any{"offline": true}); err != nil {
		t.Fatal(err)
	}
	out, err := call(t, r, "signOut", nil)
	if err != nil || !strings.Contains(out, `"revoked":true`) {
		t.Fatal(out, err)
	}
	g.p.mu.Lock()
	if len(g.p.revokeForms) != 1 || g.p.revokeForms[0].Get("token") != "refresh-secret-1" {
		t.Fatalf("%v", g.p.revokeForms)
	}
	g.p.mu.Unlock()
	if blob, _ := loadBlob(g.secrets, "demo-tool"); blob != nil {
		t.Fatal("not cleared")
	}
	// the revoke endpoint failing does not keep the sign-in
	_, _, _ = callPerson(t, r, "signIn", map[string]any{"offline": true})
	g.p.mu.Lock()
	g.p.revokeFail = true
	g.p.mu.Unlock()
	out, err = call(t, r, "signOut", nil)
	if err != nil || !strings.Contains(out, `"revoked":false`) {
		t.Fatal(out, err)
	}
	if blob, _ := loadBlob(g.secrets, "demo-tool"); blob != nil {
		t.Fatal("not cleared after a failed revoke")
	}
}

func TestNoTokenOrSecretReachesTheLog(t *testing.T) {
	g, r := newAuthRig(t)
	if _, _, err := callPerson(t, r, "logAll", nil); err != nil {
		t.Fatal(err)
	}
	// a provider that echoes things back in an error still shows nothing
	g.p.mu.Lock()
	g.p.refreshFail = "invalid_grant"
	g.p.mu.Unlock()
	g.now.Add(2 * 3600 * 1000)
	_, _ = call(t, r, "get", map[string]any{})
	text := g.logs.text()
	for _, secret := range []string{"access-1", "refresh-secret-1", "the-code", "client-secret-xyz"} {
		if strings.Contains(text, secret) {
			t.Fatalf("the log holds %q:\n%s", secret, text)
		}
	}
	// and if one did get into a line, the blanking-out covers the sign-in's tokens
	_, _, _ = callPerson(t, r, "signIn", map[string]any{"offline": true})
	blob, _ := loadBlob(g.secrets, "demo-tool")
	g.logs.lines = nil
	g.svc.logf("error", "demo-tool", "failed with %s and %s and %s", blob.Access, blob.Refresh, "client-secret-xyz")
	text = g.logs.text()
	if strings.Contains(text, blob.Access) || strings.Contains(text, blob.Refresh) || strings.Contains(text, "client-secret-xyz") || !strings.Contains(text, "•••") {
		t.Fatal(text)
	}
}

// Install-time checks ----------------------------------------------------------------------------------------------------

func TestInstallRefusesAnUndeclaredHostOrScopeOrAnUnsafeAddress(t *testing.T) {
	ok := oauthManifest()
	if p := ok.Validate(CheckOptions{}); len(p) != 0 {
		t.Fatal(p)
	}
	try := func(name, want string, change func(m *Manifest)) {
		t.Helper()
		m := oauthManifest()
		change(&m)
		if p := m.Validate(CheckOptions{}); !has(p, want) {
			t.Errorf("%s: wanted %q in %v", name, want, p)
		}
	}
	try("token host not declared", "must also ask for net:token.example.org", func(m *Manifest) { m.OAuth.TokenURL = "https://token.example.org/token" })
	try("revoke host not declared", "must also ask for net:revoke.example.org", func(m *Manifest) { m.OAuth.RevokeURL = "https://revoke.example.org/revoke" })
	try("api host not declared", "must also be asked for as net:evil.example.org", func(m *Manifest) { m.OAuth.APIHosts = []string{"evil.example.org"} })
	try("no api hosts", "names no apiHosts", func(m *Manifest) { m.OAuth.APIHosts = nil })
	try("http token", "must start with https://", func(m *Manifest) { m.OAuth.TokenURL = "http://oauth.example.com/token" })
	try("http auth page", "must start with https://", func(m *Manifest) { m.OAuth.AuthURL = "http://oauth.example.com/auth" })
	try("auth ip", "needs a host name", func(m *Manifest) { m.OAuth.AuthURL = "https://127.0.0.1/auth" })
	try("auth port", "may not use another port", func(m *Manifest) { m.OAuth.AuthURL = "https://oauth.example.com:8443/auth" })
	try("user in url", "may not have a name or password", func(m *Manifest) { m.OAuth.AuthURL = "https://u:p@oauth.example.com/auth" })
	try("no scopes", "lists no scopes", func(m *Manifest) { m.OAuth.Scopes = nil })
	try("bad scope", "is not allowed", func(m *Manifest) { m.OAuth.Scopes = []string{"two words"} })
	try("same scope twice", "listed twice", func(m *Manifest) { m.OAuth.Scopes = []string{"a", "a"} })
	try("no client", "needs a client id", func(m *Manifest) { m.OAuth.ClientIDField, m.OAuth.ClientSecretField = "", "" })
	try("client field missing", "settings card has none", func(m *Manifest) { m.OAuth.ClientIDField = "nope" })
	try("client field wrong type", "so its type must be text", func(m *Manifest) { m.OAuth.ClientIDField = "clientSecret" })
	try("secret field wrong type", "so its type must be secret", func(m *Manifest) { m.OAuth.ClientSecretField = "clientId" })
	try("oauth without the permission", "does not ask for the auth:oauth permission", func(m *Manifest) {
		m.Permissions = []string{"net:oauth.example.com", "net:api.example.com", "settings", "secret"}
	})
	try("the permission without oauth", "declares its provider", func(m *Manifest) { m.OAuth = nil })
	// a shipped client id alone is enough
	m := oauthManifest()
	m.OAuth.ClientIDField, m.OAuth.ClientSecretField, m.OAuth.ClientID = "", "", "shipped.apps.example.com"
	if p := m.Validate(CheckOptions{}); len(p) != 0 {
		t.Fatal(p)
	}
}

func TestTheInstallScreenListsTheScopesInPlainWords(t *testing.T) {
	m := oauthManifest()
	m.OAuth.Scopes = []string{"https://www.googleapis.com/auth/drive.file", "https://example.org/odd.scope"}
	lines := DescribeManifestPerms(m)
	all := strings.Join(lines, "\n")
	for _, want := range []string{"Sign you in to one online account", "Once you sign in to Fake Provider: see and change only the files in your Google Drive that it creates or that you pick for it.",
		"ask for the permission https://example.org/odd.scope."} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	// an update that asks for one more scope shows only that one
	old := oauthManifest().OAuth
	more := MoreOAuth(old, m.OAuth)
	if len(more) != 1 || !strings.Contains(more[0], "odd.scope") {
		t.Fatal(more)
	}
	if got := MoreOAuth(old, old); len(got) != 0 {
		t.Fatal(got)
	}
	if got := MoreOAuth(nil, old); len(got) != 1 {
		t.Fatal(got)
	}
}

func TestAPluginWithoutThePermissionCannotSignInOrSendSignedIn(t *testing.T) {
	g := newRig(t)
	r := g.run(t, withPerms("net:example.com"), `glossa.register({ async go() {
	  const bad = [];
	  for (const f of [() => glossa.auth.signIn(), () => glossa.auth.status(), () => glossa.auth.signOut(), () => glossa.net.fetch("https://example.com/", { auth: true })]) {
	    try { await f(); bad.push("allowed"); } catch (e) { if (!/didn't ask/i.test(e.message)) bad.push(e.message); }
	  }
	  return bad;
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil || out != "[]" {
		t.Fatal(out, err)
	}
}
