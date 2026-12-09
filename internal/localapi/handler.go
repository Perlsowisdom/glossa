package localapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/mcp"
	"github.com/Perlsowisdom/glossa/internal/store"
)

type apiError struct {
	Status  int
	Code    string
	Message string
}

func (e *apiError) Error() string { return e.Code + ": " + e.Message }

func (s *Service) handler() http.Handler {
	return http.HandlerFunc(s.serve)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		status, b = 500, []byte(`{"error":{"code":"failed","message":"could not write the answer"}}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	w.Write(b)
}

func writeErr(w http.ResponseWriter, e *apiError) {
	writeJSON(w, e.Status, map[string]any{"error": map[string]any{"code": e.Code, "message": e.Message}})
}

// hostOK accepts only the loopback names with the port in use, so a page on the web cannot reach the API
// through a name that points at this computer (DNS rebinding).
func hostOK(host string, port int) bool {
	h, p, err := net.SplitHostPort(host)
	if err != nil || p != strconv.Itoa(port) {
		return false
	}
	return h == "127.0.0.1" || h == "::1" || strings.EqualFold(h, "localhost")
}

func (s *Service) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	port := s.port
	s.mu.Unlock()
	if !hostOK(r.Host, port) {
		writeErr(w, &apiError{http.StatusForbidden, "bad_host", "Use 127.0.0.1, [::1] or localhost with the port Glossa listens on."})
		return
	}
	// No CORS headers are ever sent and no preflight is answered: a web page cannot use this API.
	if r.Method == http.MethodOptions {
		writeErr(w, &apiError{http.StatusMethodNotAllowed, "method_not_allowed", "Not allowed."})
		return
	}
	if r.Method == http.MethodPost {
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
			writeErr(w, &apiError{http.StatusUnsupportedMediaType, "bad_content_type", "Send JSON with Content-Type: application/json."})
			return
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequest)
	path := r.URL.Path
	switch {
	case path == "/v1/connect":
		s.need(w, r, http.MethodPost, s.hConnect)
	case path == "/v1/me":
		s.authed(w, r, http.MethodGet, "", s.hMe)
	case path == "/v1/tools":
		s.authed(w, r, http.MethodGet, "", s.hTools)
	case strings.HasPrefix(path, "/v1/tools/"):
		s.authed(w, r, http.MethodPost, "", s.hTool)
	case path == "/v1/open":
		s.authed(w, r, http.MethodPost, LevelOpen, s.hOpen)
	default:
		writeErr(w, &apiError{http.StatusNotFound, "not_found", "No such path. Paths start with /v1/."})
	}
}

func (s *Service) need(w http.ResponseWriter, r *http.Request, method string, h func(http.ResponseWriter, *http.Request)) {
	if r.Method != method {
		w.Header().Set("Allow", method)
		writeErr(w, &apiError{http.StatusMethodNotAllowed, "method_not_allowed", "Use " + method + " here."})
		return
	}
	h(w, r)
}

// authed checks the token and, when level is set, that the app was allowed it.
func (s *Service) authed(w http.ResponseWriter, r *http.Request, method, level string, h func(http.ResponseWriter, *http.Request, App)) {
	s.need(w, r, method, func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || tok == "" {
			writeErr(w, &apiError{http.StatusUnauthorized, "no_token", "Send the token as Authorization: Bearer <token>."})
			return
		}
		app, ok := s.appFor(tok)
		if !ok {
			s.failed()
			writeErr(w, &apiError{http.StatusUnauthorized, "bad_token", "That token is not valid. It may have been removed in Settings."})
			return
		}
		s.worked()
		if level != "" && !app.has(level) {
			writeErr(w, forbidden(level))
			return
		}
		h(w, r, app)
	})
}

func forbidden(level string) *apiError {
	return &apiError{http.StatusForbidden, "not_allowed", "This app was not allowed to " + levelWords[level] + "."}
}

// failed counts a wrong token; after many in a row, new connection requests pause for a while.
func (s *Service) failed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fails++
	if s.fails >= failuresToPause {
		s.fails, s.pausedAt = 0, time.Now()
	}
}

func (s *Service) worked() {
	s.mu.Lock()
	s.fails = 0
	s.mu.Unlock()
}

func (s *Service) paused() (time.Duration, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pausedAt.IsZero() {
		return 0, false
	}
	left := s.pauseFor() - time.Since(s.pausedAt)
	if left <= 0 {
		s.pausedAt = time.Time{}
		return 0, false
	}
	return left, true
}

func readJSON(r *http.Request, v any) *apiError {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return &apiError{http.StatusRequestEntityTooLarge, "too_large", "The request is larger than " + strconv.Itoa(maxRequest>>10) + " KiB."}
		}
		return &apiError{http.StatusBadRequest, "bad_request", "Could not read the request."}
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, v); err != nil {
		return &apiError{http.StatusBadRequest, "bad_request", "The body is not valid JSON of the right shape."}
	}
	return nil
}

func (s *Service) hConnect(w http.ResponseWriter, r *http.Request) {
	if left, ok := s.paused(); ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(left/time.Second)+1))
		writeErr(w, &apiError{http.StatusTooManyRequests, "paused", "Too many wrong tokens. New connection requests are paused for a while."})
		return
	}
	var req struct {
		Name   string   `json:"name"`
		Levels []string `json:"levels"`
	}
	if e := readJSON(r, &req); e != nil {
		writeErr(w, e)
		return
	}
	name, err := cleanName(req.Name)
	if err != nil {
		writeErr(w, &apiError{http.StatusBadRequest, "bad_params", err.Error()})
		return
	}
	levels, err := cleanLevels(req.Levels)
	if err != nil {
		writeErr(w, &apiError{http.StatusBadRequest, "bad_params", err.Error()})
		return
	}
	token, app, e := s.connect(r.Context(), name, levels)
	if e != nil {
		writeErr(w, e)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "name": app.Name, "levels": app.Levels})
}

func (s *Service) hMe(w http.ResponseWriter, _ *http.Request, app App) {
	writeJSON(w, http.StatusOK, map[string]any{"name": app.Name, "levels": app.Levels, "connected_at": app.ConnectedAt, "api": "v1"})
}

// canTool decides whether app may call a tool, from its levels.
func (s *Service) canTool(app App, name string, args json.RawMessage) *apiError {
	var info *mcp.ToolInfo
	for _, t := range s.tools.Tools() {
		if t.Name == name {
			info = &t
			break
		}
	}
	if info == nil {
		return &apiError{http.StatusNotFound, "not_found", "No tool " + name + ". GET /v1/tools lists them."}
	}
	switch {
	case name == "find_command":
		if !app.has(LevelRead) && !app.has(LevelWrite) {
			return forbidden(LevelRead)
		}
	case name == "run_command":
		var a struct {
			ID string `json:"id"`
		}
		json.Unmarshal(args, &a)
		need := LevelRead
		if d, ok := s.reg.Describe(a.ID); ok && d.Writes {
			need = LevelWrite
		}
		if !app.has(need) {
			return forbidden(need)
		}
	case info.Writes:
		if !app.has(LevelWrite) {
			return forbidden(LevelWrite)
		}
	default:
		if !app.has(LevelRead) {
			return forbidden(LevelRead)
		}
	}
	return nil
}

func (s *Service) hTools(w http.ResponseWriter, _ *http.Request, app App) {
	if !app.has(LevelRead) && !app.has(LevelWrite) {
		writeErr(w, forbidden(LevelRead))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tools": s.tools.Tools()})
}

var toolPath = regexp.MustCompile(`^/v1/tools/([a-z_]+)$`)

func (s *Service) hTool(w http.ResponseWriter, r *http.Request, app App) {
	m := toolPath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		writeErr(w, &apiError{http.StatusNotFound, "not_found", "No such path."})
		return
	}
	args := json.RawMessage("{}")
	var body json.RawMessage
	if e := readJSON(r, &body); e != nil {
		writeErr(w, e)
		return
	}
	if len(body) > 0 && string(body) != "null" {
		args = body
	}
	if e := s.canTool(app, m[1], args); e != nil {
		writeErr(w, e)
		return
	}
	// The call runs for this app: what it writes is recorded in the change history under its name.
	ctx, cancel := context.WithTimeout(store.WithSource(r.Context(), app.Name), s.callTimeout())
	defer cancel()
	type out struct {
		res mcp.Result
		err error
	}
	done := make(chan out, 1)
	go func() {
		res, err := s.tools.Call(ctx, m[1], args)
		done <- out{res, err}
	}()
	select {
	case <-ctx.Done():
		writeErr(w, &apiError{http.StatusGatewayTimeout, "timeout", "The call took too long and was stopped."})
	case o := <-done:
		s.writeTool(w, o.res, o.err)
	}
}

// writeTool turns a tool's result into an answer: errors the tool reports get a fitting status.
func (s *Service) writeTool(w http.ResponseWriter, res mcp.Result, err error) {
	var ce *mcp.CallError
	if errors.As(err, &ce) {
		writeErr(w, &apiError{http.StatusBadRequest, "bad_params", ce.Message})
		return
	}
	if err != nil {
		writeErr(w, &apiError{http.StatusInternalServerError, "failed", err.Error()})
		return
	}
	if res.IsError {
		writeErr(w, toolFailure(res.Text))
		return
	}
	if len(res.Text) > maxResult {
		writeErr(w, &apiError{http.StatusRequestEntityTooLarge, "result_too_large", "The result is larger than " + strconv.Itoa(maxResult>>20) + " MiB. Ask for less."})
		return
	}
	ans := map[string]any{"text": res.Text}
	if len(res.Data) > 0 {
		ans["data"] = res.Data
	}
	writeJSON(w, http.StatusOK, ans)
}

// toolFailure maps the text of a failed tool ("not_found: ...", "unavailable: ...") to a status and code.
func toolFailure(text string) *apiError {
	code, msg, ok := strings.Cut(text, ": ")
	if !ok || strings.ContainsAny(code, " .") {
		code, msg = "failed", strings.TrimPrefix(text, "Error: ")
	}
	status := map[string]int{"bad_params": 400, "not_found": 404, "unknown_command": 404, "unavailable": 403, "failed": 422}[code]
	if status == 0 {
		code, status, msg = "failed", 422, text
	}
	return &apiError{status, code, msg}
}

var idRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,80}$`)

// openAddress turns an open request into the address or search the interface shows.
func (s *Service) openAddress(ctx context.Context, req map[string]any) (map[string]any, *apiError) {
	str := func(k string) string { v, _ := req[k].(string); return strings.TrimSpace(v) }
	bad := func(m string) (map[string]any, *apiError) {
		return nil, &apiError{http.StatusBadRequest, "bad_params", m}
	}
	switch str("kind") {
	case "passage":
		ref := str("ref")
		if ref == "" || len(ref) > 200 {
			return bad("a passage needs ref, such as \"John 3:16\"")
		}
		raw, _ := json.Marshal(map[string]string{"ref": ref})
		if _, err := s.reg.Run(ctx, s.env, "verse.parse", raw); err != nil {
			return bad("that is not a passage Glossa knows: " + ref)
		}
		return map[string]any{"address": "#passage/" + url.PathEscape(ref)}, nil
	case "book":
		item := str("item")
		if !idRE.MatchString(item) {
			return bad("a book needs item, its id in the library")
		}
		q := url.Values{}
		if f := str("file"); f != "" {
			if !idRE.MatchString(f) {
				return bad("file is not a file id")
			}
			q.Set("file", f)
		}
		for _, k := range []string{"spine", "page", "para", "offset"} {
			if v, ok := req[k]; ok {
				n, isNum := v.(float64)
				if !isNum || n < 1 || n > 1e7 || n != float64(int(n)) {
					return bad(k + " must be a whole number from 1")
				}
				q.Set(k, strconv.Itoa(int(n)))
			}
		}
		addr := "#book/" + url.PathEscape(item)
		if len(q) > 0 {
			addr += "?" + q.Encode()
		}
		return map[string]any{"address": addr}, nil
	case "note":
		if id := str("id"); idRE.MatchString(id) {
			return map[string]any{"address": "#notes/note/" + url.PathEscape(id)}, nil
		}
		return bad("a note needs id")
	case "sermon":
		if id := str("id"); idRE.MatchString(id) {
			return map[string]any{"address": "#sermons/" + url.PathEscape(id)}, nil
		}
		return bad("a sermon needs id")
	case "search":
		if q := str("query"); q != "" && len(q) <= 300 {
			return map[string]any{"search": q}, nil
		}
		return bad("a search needs query")
	}
	return bad("kind is one of passage, book, note, sermon, search")
}

func (s *Service) hOpen(w http.ResponseWriter, r *http.Request, app App) {
	var req map[string]any
	if e := readJSON(r, &req); e != nil {
		writeErr(w, e)
		return
	}
	ev, e := s.openAddress(r.Context(), req)
	if e != nil {
		writeErr(w, e)
		return
	}
	s.mu.Lock()
	emit, front := s.emit, s.front
	s.mu.Unlock()
	if emit != nil {
		emit(EventOpen, ev)
	}
	if front != nil {
		front()
	}
	writeJSON(w, http.StatusOK, map[string]any{"opened": true})
}

// OpenPlace shows a place in the window, the way POST /v1/open does and with the same checks of references and ids, for something the
// person started inside Glossa (a plugin's menu entry or button). It does not bring the window forward: the person is already in it.
func (s *Service) OpenPlace(ctx context.Context, req map[string]any) error {
	ev, e := s.openAddress(ctx, req)
	if e != nil {
		return errors.New(e.Message)
	}
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	if emit == nil {
		return errors.New("there is no window to show it in")
	}
	emit(EventOpen, ev)
	return nil
}
