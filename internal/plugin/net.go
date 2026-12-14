package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// glossa.net.fetch. HTTPS goes only to the exact hosts the plugin declared (net:<host>). Plain HTTP goes only
// to 127.0.0.1 or localhost on a declared port (net:loopback:<port>), for programs on this computer. A
// redirect may not leave those hosts. Glossa sets the User-Agent and holds each plugin to one rate limit, and
// replies and waits have limits.

// FetchInit is the second argument of glossa.net.fetch.
type FetchInit struct {
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	// BodyBytes: the whole body is the bytes behind this handle (net.download, folder.readBytes, the sync transport).
	BodyBytes *Bytes `json:"bodyBytes"`
	// Multipart: Glossa makes a multipart body from text parts and handle parts, and writes the boundary and Content-Type.
	Multipart *MultipartBody `json:"multipart"`
	// WaitOnLimit: when the service answers 429 (slow down), 503 with a Retry-After, or 403 with a JSON error reason of
	// rateLimitExceeded or userRateLimitExceeded (Google's way) or a status of RESOURCE_EXHAUSTED, with a wait of up to 90 seconds
	// (60 seconds when there is no Retry-After), Glossa waits and asks again, up to 3 times and 100 seconds in all, then hands over the last reply as it is. A Backoff header
	// (seconds) on an earlier reply is waited out before the next request to that host the same way; a Backoff too long to wait
	// out is answered with a 429 and a Retry-After, without asking. A plugin has no timers.
	WaitOnLimit bool `json:"waitOnLimit"`
	// Auth sends the request signed in: Glossa adds the Authorization header from the plugin's sign-in (glossa.auth), refreshing the access token
	// first when it has run out, or once after a 401. The plugin never sees the token. Only to the hosts the sign-in names (apiHosts).
	Auth bool `json:"auth"`

	bodyRaw   []byte   // BodyBytes resolved by the caller (apis.go) to the bytes Glossa holds
	parts     []mpPart // Multipart resolved the same way
	wantBytes bool     // glossa.net.download: the reply is a file, kept as bytes (FetchReply.raw) and never as text
}

// MultipartBody is a multipart request body that Glossa makes from text and held bytes.
type MultipartBody struct {
	Type     string          `json:"type"`     // "related" (default) or "form-data"
	Boundary string          `json:"boundary"` // optional; made up when empty
	Parts    []MultipartPart `json:"parts"`
}

// MultipartPart is one part: headers, and either text or the bytes behind a handle.
type MultipartPart struct {
	Headers map[string]string `json:"headers"`
	Text    *string           `json:"text"`
	Bytes   *Bytes            `json:"bytes"`
}

// mpPart is a part with its bytes resolved.
type mpPart struct {
	headers map[string]string
	data    []byte
}

// maxUpload is the most one request may send from handles: the same as the most a download may hold.
const maxUpload = maxHeldFile

// Limits on waiting for a service that said to slow down.
const (
	maxRetries   = 3
	maxRetryWait = 90 * time.Second
	maxWaitTotal = 100 * time.Second
	defaultWait  = 60 * time.Second // when a 429 names no time: the limit is usually per minute
)

// FetchReply is what glossa.net.fetch resolves to.
type FetchReply struct {
	Status  int               `json:"status"`
	OK      bool              `json:"ok"`
	Headers map[string]string `json:"headers"` // names in lower case
	Body    string            `json:"body"`

	raw []byte // a download's bytes
}

type netClient struct {
	mapped  map[string]string // declared host -> an address on this computer (tests)
	ports   map[int]bool      // the ports of mapped
	perms   Perms
	version string
	cfg     NetConfig
	client  *http.Client
	lim     *limiter

	bmu     sync.Mutex
	backoff map[string]time.Time // host -> not before, from a Backoff header
}

func newNetClient(p Perms, version string, cfg NetConfig) *netClient {
	if cfg.Rate <= 0 {
		cfg.Rate = 5
	}
	if cfg.Burst <= 0 {
		cfg.Burst = 5
	}
	if cfg.MaxResponse <= 0 {
		cfg.MaxResponse = 8 << 20
	}
	if cfg.MaxRequest <= 0 {
		cfg.MaxRequest = 5 << 20
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	c := &netClient{perms: p, version: version, cfg: cfg, lim: newLimiter(cfg.Rate, cfg.Burst), mapped: map[string]string{}, ports: map[int]bool{}, backoff: map[string]time.Time{}}
	for host, addr := range cfg.HostMap {
		if clean, port, err := CleanLoopback(addr); err == nil { // only an address on this computer is ever used
			c.mapped[strings.ToLower(host)], c.ports[port] = clean, true
		}
	}
	if cfg.Sleep == nil {
		c.cfg.Sleep = sleepCtx
	}
	if cfg.Now == nil {
		c.cfg.Now = time.Now
	}
	var rt http.RoundTripper = cfg.Transport
	if rt == nil {
		rt = &http.Transport{
			Proxy:               nil, // a plugin never goes through a proxy the person did not choose for Glossa
			DialContext:         (&net.Dialer{Timeout: 10 * time.Second, Control: c.checkDial}).DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
			MaxIdleConns:        4,
			IdleConnTimeout:     30 * time.Second,
			DisableCompression:  false,
		}
	}
	c.client = &http.Client{
		Transport: rt,
		Timeout:   cfg.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("it was sent around too many times")
			}
			return c.allowed(req.URL)
		},
	}
	return c
}

// idleClose lets the connections the client holds go.
func (c *netClient) idleClose() {
	if t, ok := c.client.Transport.(interface{ CloseIdleConnections() }); ok {
		t.CloseIdleConnections()
	}
}

// allowed says whether a URL is one the plugin declared.
func (c *netClient) allowed(u *url.URL) error {
	host := strings.ToLower(u.Hostname())
	if u.User != nil {
		return errors.New("an address with a name and password in it is not allowed")
	}
	switch u.Scheme {
	case "https":
		if port := u.Port(); port != "" && port != "443" {
			return fmt.Errorf("this plugin didn't ask to talk to %s on port %s", host, port)
		}
		if !c.perms.Hosts[host] {
			return fmt.Errorf("this plugin didn't ask to talk to %s", host)
		}
		return nil
	case "http":
		if host != "127.0.0.1" && host != "localhost" {
			return fmt.Errorf("this plugin may only use plain http to a program on this computer, not %s", host)
		}
		port := 80
		if p := u.Port(); p != "" {
			n, err := strconv.Atoi(p)
			if err != nil {
				return errors.New("that port is not a number")
			}
			port = n
		}
		if !c.perms.Ports[port] {
			return fmt.Errorf("this plugin didn't ask to talk to a program on port %d", port)
		}
		return nil
	}
	return fmt.Errorf("this plugin can only use https (or http to this computer), not %q", u.Scheme)
}

// checkDial runs when a connection is about to be made, after the name was looked up: a host name may not
// lead to an address on this computer or a private network unless the plugin declared that loopback port.
func (c *netClient) checkDial(network, address string, _ syscall.RawConn) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return nil
	}
	if ip.IsLoopback() {
		if n, _ := strconv.Atoi(port); c.perms.Ports[n] || c.ports[n] {
			return nil
		}
		return errors.New("that address is on this computer, and the plugin didn't ask for it")
	}
	if ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast() {
		return errors.New("that address is on a private network, and plugins may not use those")
	}
	return nil
}

var methods = map[string]bool{"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true}

// fetch makes one request.
func (c *netClient) fetch(ctx context.Context, rawURL string, in FetchInit) (FetchReply, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return FetchReply{}, errors.New("that is not a web address")
	}
	if err := c.allowed(u); err != nil {
		return FetchReply{}, err
	}
	method := strings.ToUpper(in.Method)
	if method == "" {
		method = "GET"
	}
	if !methods[method] {
		return FetchReply{}, fmt.Errorf("%q is not a request method Glossa allows", in.Method)
	}
	if int64(len(in.Body)) > c.cfg.MaxRequest {
		return FetchReply{}, errors.New("what was to be sent is too big")
	}
	if err := checkUpload(method, in); err != nil {
		return FetchReply{}, err
	}
	if in.BodyBytes != nil && in.bodyRaw == nil || in.Multipart != nil && in.parts == nil {
		return FetchReply{}, errors.New("the bytes to send were not looked up")
	}
	if target, ok := c.mapped[strings.ToLower(u.Hostname())]; ok && u.Scheme == "https" {
		u.Scheme, u.Host = "http", target // a test points a declared host at a program on this computer
	} else if u.Scheme == "http" {
		// ... and a declared port on this computer ("localhost:23119") at another one, so a test never reaches the real program
		if target, ok := c.mapped[strings.ToLower(u.Hostname())+":"+u.Port()]; ok {
			u.Host = target
		}
	}
	waited := time.Duration(0)
	for attempt := 0; ; attempt++ {
		if left := c.backoffLeft(u.Host); in.WaitOnLimit && left > 0 {
			if left > maxRetryWait || waited+left > maxWaitTotal {
				return FetchReply{Status: 429, Headers: map[string]string{"retry-after": strconv.Itoa(int(left.Seconds()) + 1)}}, nil
			}
			waited += left
			if err := c.cfg.Sleep(ctx, left); err != nil {
				return FetchReply{}, netError(err, u.Hostname())
			}
		}
		rep, err := c.once(ctx, method, u, in)
		if err != nil {
			return FetchReply{}, err
		}
		c.noteBackoff(u.Host, rep)
		if !slowDown(rep) || !in.WaitOnLimit || attempt >= maxRetries {
			return rep, nil
		}
		wait := defaultWait
		if n, err := strconv.Atoi(strings.TrimSpace(rep.Headers["retry-after"])); err == nil && n >= 0 {
			wait = time.Duration(n) * time.Second
		}
		if wait > maxRetryWait || waited+wait > maxWaitTotal {
			return rep, nil
		}
		if wait == 0 {
			wait = time.Millisecond
		}
		waited += wait
		if err := c.cfg.Sleep(ctx, wait); err != nil {
			return FetchReply{}, netError(err, u.Hostname())
		}
	}
}

// slowDown says whether a reply asks the caller to wait: 429, 503 with a Retry-After, or a 403 whose JSON body says the rate limit
// was reached (Google Drive answers that way). Any other 403 (no permission, a full Drive) is not a request to wait.
func slowDown(rep FetchReply) bool {
	_, has := rep.Headers["retry-after"]
	return rep.Status == 429 || (rep.Status == 503 && has) || (rep.Status == 403 && rateLimit403(rep))
}

// maxLimitBody is how much of a 403 reply is read to see whether it is a rate limit.
const maxLimitBody = 64 << 10

// rateLimit403 reads Google's error shape, {"error":{"errors":[{"reason":"rateLimitExceeded"}],"status":"..."}}, in the first 64 KB of the
// reply. The reply itself is not changed.
func rateLimit403(rep FetchReply) bool {
	body := []byte(rep.Body)
	if rep.raw != nil {
		body = rep.raw
	}
	if len(body) > maxLimitBody {
		return false // a rate-limit answer is small; a big body is something else
	}
	var e struct {
		Error struct {
			Status string `json:"status"`
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) != nil {
		return false
	}
	if e.Error.Status == "RESOURCE_EXHAUSTED" {
		return true
	}
	for _, x := range e.Error.Errors {
		if x.Reason == "rateLimitExceeded" || x.Reason == "userRateLimitExceeded" {
			return true
		}
	}
	return false
}

// noteBackoff remembers a Backoff header (seconds) as "no request to that host before then".
func (c *netClient) noteBackoff(host string, rep FetchReply) {
	n, err := strconv.Atoi(strings.TrimSpace(rep.Headers["backoff"]))
	if err != nil || n <= 0 {
		return
	}
	c.bmu.Lock()
	c.backoff[host] = c.cfg.Now().Add(time.Duration(n) * time.Second)
	c.bmu.Unlock()
}

func (c *netClient) backoffLeft(host string) time.Duration {
	c.bmu.Lock()
	defer c.bmu.Unlock()
	return c.backoff[host].Sub(c.cfg.Now())
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// once makes one request and reads its reply.
func (c *netClient) once(ctx context.Context, method string, u *url.URL, in FetchInit) (FetchReply, error) {
	var body io.Reader
	if in.Body != "" {
		body = strings.NewReader(in.Body)
	}
	newBody, size, ctype, err := uploadBody(in)
	if err != nil {
		return FetchReply{}, err
	}
	if newBody != nil {
		body = newBody()
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return FetchReply{}, errors.New("that is not a web address")
	}
	if newBody != nil {
		req.ContentLength = size
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(newBody()), nil }
	}
	for k, v := range in.Headers {
		switch strings.ToLower(k) {
		case "host", "user-agent", "content-length", "connection", "transfer-encoding":
			continue
		}
		if strings.ContainsAny(k, "\r\n") || strings.ContainsAny(v, "\r\n") {
			return FetchReply{}, errors.New("a header has a line break in it")
		}
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", "Glossa/"+c.version)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype) // Glossa writes the boundary, so it also writes this
	}
	if err := c.lim.wait(ctx); err != nil {
		return FetchReply{}, err
	}
	res, err := c.client.Do(req)
	if err != nil {
		return FetchReply{}, netError(err, u.Hostname())
	}
	defer res.Body.Close()
	limit := c.cfg.MaxResponse
	if in.wantBytes {
		limit = maxHeldFile
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return FetchReply{}, netError(err, u.Hostname())
	}
	if int64(len(raw)) > limit {
		return FetchReply{}, fmt.Errorf("the reply from %s was bigger than %d MB", u.Hostname(), limit>>20)
	}
	if in.wantBytes {
		rep := FetchReply{Status: res.StatusCode, OK: res.StatusCode >= 200 && res.StatusCode < 300, Headers: map[string]string{}, raw: raw}
		for k, v := range res.Header {
			rep.Headers[strings.ToLower(k)] = strings.Join(v, ", ")
		}
		return rep, nil
	}
	text := string(raw)
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "�")
	}
	rep := FetchReply{Status: res.StatusCode, OK: res.StatusCode >= 200 && res.StatusCode < 300, Headers: map[string]string{}, Body: text}
	for k, v := range res.Header {
		rep.Headers[strings.ToLower(k)] = strings.Join(v, ", ")
	}
	return rep, nil
}

// netError says what went wrong without the address (it may carry a key in its query) or the headers.
func netError(err error, host string) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded), strings.Contains(err.Error(), "Client.Timeout"):
		return fmt.Errorf("%s took too long to answer", host)
	case errors.Is(err, context.Canceled):
		return errors.New("the request was stopped")
	}
	msg := err.Error()
	if strings.Contains(msg, "didn't ask") || strings.Contains(msg, "plugins may not") || strings.Contains(msg, "too many times") {
		return errors.New(msg)
	}
	return fmt.Errorf("could not reach %s", host)
}

// limiter is a small token bucket: rate requests a second, with room for burst at once.
type limiter struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

func newLimiter(rate float64, burst int) *limiter {
	return &limiter{rate: rate, burst: float64(burst), tokens: float64(burst), last: time.Now()}
}

func (l *limiter) wait(ctx context.Context) error {
	for {
		l.mu.Lock()
		now := time.Now()
		l.tokens += now.Sub(l.last).Seconds() * l.rate
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
		l.last = now
		if l.tokens >= 1 {
			l.tokens--
			l.mu.Unlock()
			return nil
		}
		need := time.Duration((1 - l.tokens) / l.rate * float64(time.Second))
		l.mu.Unlock()
		select {
		case <-time.After(need):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
