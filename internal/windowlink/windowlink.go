// Package windowlink joins the two Glossa processes of ADR 0026: the main window and the library window.
// Wails v2 shows one window per process, so the library window is a second, light process (Glossa --window library).
// The two share the library database (SQLite in WAL mode, built for that) and talk through small files in a folder
// of the data directory: a heartbeat of the main process, open requests from the library window, a stamp of
// library changes, and the library window's size and place. Nothing here opens a port or a pipe.
package windowlink

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Mode is what a Glossa process is for.
type Mode string

const (
	Main    Mode = ""        // the usual window, with every background service
	Library Mode = "library" // only the library view
	Browser Mode = "browser" // the web browser (ADR 0033): no library, no commands
)

// ParseMode reads --window <mode> or --window=<mode> from the command line (os.Args[1:]). Anything else is Main.
func ParseMode(args []string) Mode {
	for i, a := range args {
		v := ""
		switch {
		case a == "--window" || a == "-window":
			if i+1 < len(args) {
				v = args[i+1]
			}
		case strings.HasPrefix(a, "--window="):
			v = strings.TrimPrefix(a, "--window=")
		case strings.HasPrefix(a, "-window="):
			v = strings.TrimPrefix(a, "-window=")
		default:
			continue
		}
		if m := Mode(v); m == Library || m == Browser {
			return m
		}
		return Main
	}
	return Main
}

// Services says which background services a process starts.
type Services struct {
	Problems bool // the problem log and its crash marker (one writer: the main process)
	Backup   bool // the scheduled backup
	Sync     bool // folder sync, at start, every few minutes and at quit
	Rescan   bool // the library rescan and the search indexing
	Updates  bool // the update check
	API      bool // the local API for other apps, and plugins
	Heart    bool // the main process's heartbeat, open-request listener and change watcher
}

// ServicesFor is the whole start-up choice. The library and browser windows start none of them.
func ServicesFor(m Mode) Services {
	if m == Library || m == Browser {
		return Services{}
	}
	return Services{Problems: true, Backup: true, Sync: true, Rescan: true, Updates: true, API: true, Heart: true}
}

// Link is the shared folder and the clock.
type Link struct {
	Dir string
	PID int
	Now func() time.Time
}

// New returns a Link in dataDir/window.
func New(dataDir string) *Link {
	return &Link{Dir: filepath.Join(dataDir, "window"), PID: os.Getpid(), Now: time.Now}
}

const (
	aliveName   = "main.alive"
	changedName = "library.changed"
	geomName    = "library-window.json"
	openPrefix  = "open-"
	// MaxRequest is the most an open request may hold; MaxAge is how long one stays good; AliveFor is how
	// long a heartbeat counts as a running main window.
	MaxRequest = 64 << 10
	MaxAge     = time.Minute
	AliveFor   = 10 * time.Second
	maxPending = 20
)

func (l *Link) ensure() error { return os.MkdirAll(l.Dir, 0o755) }

// write puts data in name atomically (a file the other process reads is never half written).
func (l *Link) write(name string, data []byte) error {
	if err := l.ensure(); err != nil {
		return err
	}
	tmp := filepath.Join(l.Dir, fmt.Sprintf(".%s.%d.tmp", name, l.PID))
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(l.Dir, name)); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Beat records that the main process is running. Call it every second or two.
func (l *Link) Beat() error {
	return l.write(aliveName, []byte(strconv.FormatInt(l.Now().UnixMilli(), 10)))
}

// StopBeat removes the heartbeat when the main window closes, so the library window ends at once.
func (l *Link) StopBeat() { os.Remove(filepath.Join(l.Dir, aliveName)) }

// MainAlive reports whether a main process has beaten within AliveFor.
func (l *Link) MainAlive() bool {
	b, err := os.ReadFile(filepath.Join(l.Dir, aliveName))
	if err != nil {
		return false
	}
	ms, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return false
	}
	age := l.Now().Sub(time.UnixMilli(ms))
	return age < AliveFor && age > -AliveFor
}

// Request is one thing the library window asks of the main window.
type Request struct {
	Kind string          `json:"kind"` // "open": open a tab (Spec is the interface's tab description)
	Spec json.RawMessage `json:"spec"`
	At   int64           `json:"at"` // unix milliseconds
}

// PostOpen asks the main window to open a tab. spec must be a JSON object.
func (l *Link) PostOpen(spec string) error {
	var obj map[string]any
	if err := json.Unmarshal([]byte(spec), &obj); err != nil || obj == nil {
		return errors.New("not a tab to open")
	}
	b, err := json.Marshal(Request{Kind: "open", Spec: json.RawMessage(spec), At: l.Now().UnixMilli()})
	if err != nil {
		return err
	}
	if len(b) > MaxRequest {
		return errors.New("request too large")
	}
	return l.write(fmt.Sprintf("%s%d-%d.json", openPrefix, l.Now().UnixNano(), l.PID), b)
}

// TakeOpens reads and removes the waiting open requests, oldest first. Files that are too big, older than MaxAge,
// not JSON or not an open request are removed without effect; at most maxPending are returned.
func (l *Link) TakeOpens() []json.RawMessage {
	ents, err := os.ReadDir(l.Dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasPrefix(e.Name(), openPrefix) && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var out []json.RawMessage
	for _, n := range names {
		p := filepath.Join(l.Dir, n)
		if fi, err := os.Stat(p); err != nil || fi.Size() > MaxRequest {
			os.Remove(p)
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			continue // maybe still being renamed into place; try next time
		}
		os.Remove(p)
		var r Request
		if json.Unmarshal(b, &r) != nil || r.Kind != "open" || len(r.Spec) == 0 {
			continue
		}
		if age := l.Now().Sub(time.UnixMilli(r.At)); age > MaxAge || age < -MaxAge {
			continue
		}
		if len(out) < maxPending {
			out = append(out, r.Spec)
		}
	}
	return out
}

// Changed stamps that this process changed the library (books, folders, collections, licences).
func (l *Link) Changed() error {
	return l.write(changedName, []byte(fmt.Sprintf("%d %d", l.PID, l.Now().UnixNano())))
}

// ChangedByOther returns the current stamp and whether it is new since last and was made by another process.
// Start with last = "" and keep what it returns.
func (l *Link) ChangedByOther(last string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(l.Dir, changedName))
	if err != nil {
		return last, false
	}
	stamp := strings.TrimSpace(string(b))
	if stamp == last {
		return last, false
	}
	pid, _, _ := strings.Cut(stamp, " ")
	return stamp, pid != strconv.Itoa(l.PID)
}

// ChangesLibrary reports whether a command, run in a window, may have changed what the Library shows.
func ChangesLibrary(id string, writes bool) bool {
	if !writes {
		return false
	}
	for _, p := range []string{"library.", "collection.", "facet.", "bin."} {
		if strings.HasPrefix(id, p) {
			return true
		}
	}
	return false
}

// Bounds is where the library window was last: size and top-left corner.
type Bounds struct {
	X, Y, W, H int
}

// Valid is true for a size that can be shown.
func (b Bounds) Valid() bool { return b.W >= 420 && b.H >= 360 && b.W <= 10000 && b.H <= 10000 }

// LoadBounds reads the saved bounds. ok is false when there are none or they are unusable.
func (l *Link) LoadBounds() (Bounds, bool) {
	b, err := os.ReadFile(filepath.Join(l.Dir, geomName))
	if err != nil {
		return Bounds{}, false
	}
	var v Bounds
	if json.Unmarshal(b, &v) != nil || !v.Valid() {
		return Bounds{}, false
	}
	return v, true
}

// SaveBounds remembers the bounds; an unusable size (a minimised window) is not saved.
func (l *Link) SaveBounds(v Bounds) error {
	if !v.Valid() {
		return nil
	}
	b, _ := json.Marshal(v)
	return l.write(geomName, b)
}

// PlaceOK reports whether the saved corner is still on a screen of the given sizes (width, height), with a
// margin that keeps the title bar reachable. Wails gives the corner relative to the window's monitor, so a
// corner outside every screen (a monitor that was unplugged) is not used and the window opens where the system puts it.
func (b Bounds) PlaceOK(screens [][2]int) bool {
	const margin = 100
	for _, s := range screens {
		if b.X >= 0 && b.Y >= 0 && b.X+margin <= s[0] && b.Y+margin <= s[1] {
			return true
		}
	}
	return false
}
