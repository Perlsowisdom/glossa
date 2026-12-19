package localapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// The three levels a person grants an app.
const (
	LevelOpen  = "open"
	LevelRead  = "read"
	LevelWrite = "write"
)

var levelOrder = []string{LevelOpen, LevelRead, LevelWrite}

// What each level means, in the words of the approval window and the Settings list.
var levelWords = map[string]string{
	LevelOpen:  "open passages and books in Glossa",
	LevelRead:  "read your library",
	LevelWrite: "add and change notes, highlights and lists",
}

const (
	stateFile = "localapi.json"      // the switch and the connected apps; never synced
	portFile  = "localapi-port.json" // where the API listens; there only while it listens
	maxName   = 60
)

// App is one connected app. Only a hash of its token is kept.
type App struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Levels      []string `json:"levels"`
	Hash        string   `json:"hash"`
	ConnectedAt int64    `json:"connected_at"`
}

// AppInfo is what Settings shows of an app: never its token or hash.
type AppInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Levels      []string `json:"levels"`
	ConnectedAt int64    `json:"connected_at"`
}

func (a App) info() AppInfo {
	return AppInfo{ID: a.ID, Name: a.Name, Levels: slices.Clone(a.Levels), ConnectedAt: a.ConnectedAt}
}

func (a App) has(level string) bool { return slices.Contains(a.Levels, level) }

type state struct {
	Enabled bool  `json:"enabled"`
	Apps    []App `json:"apps"`
}

func loadState(dir string) state {
	var st state
	b, err := os.ReadFile(filepath.Join(dir, stateFile))
	if err == nil {
		if json.Unmarshal(b, &st) != nil {
			st = state{}
		}
	}
	return st
}

// saveState writes the file through a temporary one, readable by this user only.
func saveState(dir string, st state) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, stateFile), b)
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// newToken makes a token and its hash.
func newToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	token = "glsa_" + base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// cleanName checks the name an app gives itself: plain text of a reasonable length.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("the app needs a name")
	}
	if len([]rune(name)) > maxName {
		return "", fmt.Errorf("the name is longer than %d characters", maxName)
	}
	for _, r := range name {
		// Format and separator characters (zero-width, right-to-left override) can make a name look
		// like one already approved.
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) || r == '<' || r == '>' {
			return "", errors.New("the name has characters that are not allowed")
		}
	}
	return name, nil
}

// cleanLevels checks the levels asked for and puts them in order, without repeats.
func cleanLevels(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, errors.New("levels must list what the app wants: open, read, write")
	}
	for _, l := range in {
		if !slices.Contains(levelOrder, l) {
			return nil, fmt.Errorf("unknown level %q: use open, read or write", l)
		}
	}
	var out []string
	for _, l := range levelOrder {
		if slices.Contains(in, l) {
			out = append(out, l)
		}
	}
	return out, nil
}

// Wants is the sentence the approval window shows for levels, e.g. "open passages and books in Glossa / read
// your library".
func Wants(levels []string) string {
	var parts []string
	for _, l := range levelOrder {
		if slices.Contains(levels, l) {
			parts = append(parts, levelWords[l])
		}
	}
	return strings.Join(parts, " / ")
}
