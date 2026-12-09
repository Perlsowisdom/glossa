// Package localapi is the local API of the running app (ADR 0019): other apps on this computer can open
// places in Glossa, read the library and change it, each app approved once by the person. It is off until the
// person turns it on, listens on this computer only and never uses the internet.
package localapi

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Perlsowisdom/glossa/internal/assistant"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/mcp"
)

// DefaultPort is tried first; if it is taken, the next few are.
const (
	DefaultPort = 47613
	portTries   = 10
)

// Limits (ADR 0019 item 6).
const (
	maxRequest      = 1 << 20
	maxResult       = 4 << 20
	maxPending      = 3
	failuresToPause = 10
)

// Events the interface listens to.
const (
	EventAsk     = "localapi:ask"      // an app asks to connect: {id, name, levels, wants}
	EventAskDone = "localapi:ask-done" // that question is answered or gone: {id}
	EventOpen    = "localapi:open"     // show a place: {address} or {search}
	EventChanged = "localapi:changed"  // the list of apps changed
)

// Service is the local API. Create it with New, give it the running app's parts with Attach, and turn it on
// and off with SetEnabled. The zero values of the timing fields are the real ones.
type Service struct {
	Dir string // Glossa's settings folder (holds localapi.json and the port file)
	// Port is the first port to try (DefaultPort); 0 lets the system choose (tests).
	Port int
	// ApproveTimeout is how long a connection request waits for the person (default 2 minutes), CallTimeout
	// how long one call may run (default 60 seconds) and Pause how long new connection requests wait after
	// many wrong tokens (default 1 minute).
	ApproveTimeout, CallTimeout, Pause time.Duration

	mu       sync.Mutex
	st       state
	reg      *command.Registry
	env      *command.Env
	emit     func(string, any)
	front    func()
	tools    *mcp.Server
	listen   []net.Listener
	srv      *http.Server
	port     int
	pending  map[string]*ask
	fails    int
	pausedAt time.Time
	wg       sync.WaitGroup
}

// New loads the saved state from dir. Nothing listens yet.
func New(dir string) *Service {
	return &Service{Dir: dir, Port: DefaultPort, st: loadState(dir), pending: map[string]*ask{}}
}

// Attach gives the service what it serves: the commands, the open library, a way to tell the interface
// (emit) and to bring the window to the front (front, may be nil). Without it, nothing can be turned on.
func (s *Service) Attach(reg *command.Registry, env *command.Env, version string, emit func(string, any), front func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reg, s.env, s.emit, s.front = reg, env, emit, front
	s.tools = &mcp.Server{Reg: reg, Env: env, Name: "glossa", Version: version,
		Core: assistant.CoreTools(reg, env), Gate: assistant.TextGate(reg, env)}
}

// Resume starts listening if the person left the switch on, and removes a port file an earlier crash left.
func (s *Service) Resume() error {
	s.mu.Lock()
	on := s.st.Enabled
	s.mu.Unlock()
	if !on {
		os.Remove(filepath.Join(s.Dir, portFile))
		return nil
	}
	return s.start()
}

// Status is what Settings shows.
type Status struct {
	Enabled bool   `json:"enabled" desc:"The switch is on"`
	Running bool   `json:"running" desc:"The API is listening now"`
	Address string `json:"address,omitempty" desc:"Where it listens, while it does"`
	Port    int    `json:"port,omitempty" desc:"The port in use"`
}

// Status says whether the switch is on and where the API listens.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{Enabled: s.st.Enabled, Running: s.srv != nil}
	if st.Running {
		st.Port, st.Address = s.port, "http://127.0.0.1:"+strconv.Itoa(s.port)
	}
	return st
}

// SetEnabled turns the API on or off. Off stops listening at once; the connected apps and their tokens stay.
func (s *Service) SetEnabled(on bool) error {
	s.mu.Lock()
	if on && s.tools == nil {
		s.mu.Unlock()
		return command.Errorf("unavailable", "other apps can only connect to the running desktop app")
	}
	s.st.Enabled = on
	err := saveState(s.Dir, s.st)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if on {
		return s.start()
	}
	s.Stop()
	return nil
}

func (s *Service) start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.srv != nil {
		return nil
	}
	ls, port, err := listenLoopback(s.Port)
	if err != nil {
		return command.Errorf("unavailable", "could not listen on this computer: %v", err)
	}
	srv := &http.Server{
		Handler:           s.handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	s.listen, s.srv, s.port = ls, srv, port
	info, _ := json.Marshal(map[string]any{"port": port, "addresses": []string{"127.0.0.1", "::1"}, "api": "v1", "pid": os.Getpid()})
	if err := writeFile(filepath.Join(s.Dir, portFile), info); err != nil {
		for _, l := range ls {
			l.Close()
		}
		s.listen, s.srv = nil, nil
		return err
	}
	for _, l := range ls {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			srv.Serve(l)
		}()
	}
	return nil
}

// Stop stops listening, ends every call and every waiting question, and removes the port file.
func (s *Service) Stop() {
	s.mu.Lock()
	srv := s.srv
	s.srv, s.listen = nil, nil
	for id, a := range s.pending {
		a.answer(false)
		delete(s.pending, id)
	}
	s.mu.Unlock()
	if srv != nil {
		srv.Close()
		s.wg.Wait()
	}
	os.Remove(filepath.Join(s.Dir, portFile))
}

// listenLoopback listens on 127.0.0.1 and, if the computer has it, ::1, on one port: the first free of
// want..want+9, or one the system picks when want is 0.
func listenLoopback(want int) ([]net.Listener, int, error) {
	var last error
	for i := 0; i < portTries; i++ {
		p := want + i
		if want == 0 {
			p = 0
		}
		l4, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		if err != nil {
			last = err
			if want == 0 {
				break
			}
			continue
		}
		port := l4.Addr().(*net.TCPAddr).Port
		ls := []net.Listener{l4}
		if l6, err := net.Listen("tcp6", net.JoinHostPort("::1", strconv.Itoa(port))); err == nil {
			ls = append(ls, l6)
		}
		return ls, port, nil
	}
	return nil, 0, last
}

// Apps lists the connected apps, oldest first.
func (s *Service) Apps() []AppInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AppInfo, len(s.st.Apps))
	for i, a := range s.st.Apps {
		out[i] = a.info()
	}
	return out
}

// Remove forgets an app: its token stops working at once.
func (s *Service) Remove(id string) error {
	s.mu.Lock()
	i := slices.IndexFunc(s.st.Apps, func(a App) bool { return a.ID == id })
	if i < 0 {
		s.mu.Unlock()
		return command.Errorf("not_found", "no connected app %q", id)
	}
	s.st.Apps = slices.Delete(s.st.Apps, i, i+1)
	err := saveState(s.Dir, s.st)
	emit := s.emit
	s.mu.Unlock()
	if emit != nil {
		emit(EventChanged, nil)
	}
	return err
}

// appFor finds the app a token belongs to.
func (s *Service) appFor(token string) (App, bool) {
	h := hashToken(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.st.Apps {
		if a.Hash == h {
			return a, true
		}
	}
	return App{}, false
}

func (s *Service) approveTimeout() time.Duration { return orDefault(s.ApproveTimeout, 2*time.Minute) }
func (s *Service) callTimeout() time.Duration    { return orDefault(s.CallTimeout, 60*time.Second) }
func (s *Service) pauseFor() time.Duration       { return orDefault(s.Pause, time.Minute) }

func orDefault(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}
