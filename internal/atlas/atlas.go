// Package atlas holds the Bible's people, places and events: the Theographic Bible Metadata
// (CC BY-SA 4.0), downloaded when the person asks for it and kept in dataDir/atlas/atlas.db.
package atlas

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	_ "modernc.org/sqlite"

	"github.com/Perlsowisdom/glossa/internal/verse"
)

// source is where the data is fetched from: a fixed commit, so the files match their checksums.
const source = "https://raw.githubusercontent.com/robertrouse/theographic-bible-metadata/4886c5adb73e2237463cc35d3e97cb4a8614fabd/CSV/"

// Attribution is the credit the licence asks for. It goes out with every result.
const Attribution = "Theographic Bible Metadata (viz.bible), CC BY-SA 4.0. Dates follow Floyd Nolen Jones's chronology, " +
	"and those in Acts follow Todd Atwood. Place coordinates from OpenBible.info, CC BY 4.0. Descriptions from Easton's Bible Dictionary (public domain)."

const licenceURL = "https://creativecommons.org/licenses/by-sa/4.0/"

// file is one file of the data, kept only when its size and SHA-256 match.
type file struct {
	Name   string
	Size   int64
	SHA256 string
}

var files = []file{
	{"People.csv", 1504163, "8ef05a757f26c990a27dd75db843d0048561b832e7090166ea6906c98b84c1d4"},
	{"Places.csv", 984141, "3fd1c84f8a68540206865f162e18b5099bbf6e11173c6ac5f6899ce0c193b294"},
	{"Events.csv", 269975, "12d8f07ae6d15b562298c52910d78f3b675bdea30228ca6ffb6685641b7709f9"},
}

const schema = `
CREATE TABLE event (id INTEGER PRIMARY KEY, title TEXT NOT NULL, fold TEXT NOT NULL, year INTEGER NOT NULL,
    date TEXT NOT NULL, sort REAL NOT NULL, duration TEXT NOT NULL, part_of TEXT NOT NULL);
CREATE TABLE thing (slug TEXT PRIMARY KEY, kind TEXT NOT NULL, name TEXT NOT NULL, fold TEXT NOT NULL,
    also TEXT NOT NULL, descr TEXT NOT NULL, type TEXT NOT NULL, born INTEGER, died INTEGER,
    lat REAL, lon REAL, precision TEXT NOT NULL, verses INTEGER NOT NULL);
CREATE TABLE verse (verse INTEGER NOT NULL, kind TEXT NOT NULL, ref TEXT NOT NULL);
CREATE INDEX verse_verse ON verse(verse);
CREATE INDEX verse_ref ON verse(kind, ref);
CREATE TABLE event_thing (event INTEGER NOT NULL, thing TEXT NOT NULL);
CREATE INDEX event_thing_event ON event_thing(event);
CREATE INDEX event_thing_thing ON event_thing(thing);
CREATE TABLE family (person TEXT NOT NULL, relation TEXT NOT NULL, other TEXT NOT NULL);
CREATE INDEX family_person ON family(person);
`

// Service reads and installs the data.
type Service struct {
	Dir   string // atlas/ in the data folder
	Base  string
	Files []file
	HTTP  *http.Client
	mu    sync.Mutex // one install or removal at a time
}

func (s *Service) path() string { return filepath.Join(s.Dir, "atlas.db") }

var errNotInstalled = errors.New("the people, places and timeline data is not installed yet")

// open returns the database. Callers close it, so the file can be removed or replaced at any time.
func (s *Service) open() (*sql.DB, error) {
	if _, err := os.Stat(s.path()); err != nil {
		return nil, errNotInstalled
	}
	return sql.Open("sqlite", "file:"+filepath.ToSlash(s.path())+"?mode=ro")
}

// install downloads the files and builds the database, replacing any earlier one only on success.
func (s *Service) install(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(s.Dir, "get-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	tables := map[string][]map[string]string{}
	for _, f := range s.Files {
		path := filepath.Join(tmp, f.Name)
		if err := s.download(ctx, f, path); err != nil {
			return err
		}
		if tables[f.Name], err = readCSV(path); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	db := filepath.Join(tmp, "atlas.db")
	if err := build(ctx, db, tables["People.csv"], tables["Places.csv"], tables["Events.csv"]); err != nil {
		return err
	}
	return os.Rename(db, s.path())
}

func (s *Service) download(ctx context.Context, f file, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Base+f.Name, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Glossa")
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", f.Name, resp.Status)
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(resp.Body, f.Size+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n != f.Size || hex.EncodeToString(h.Sum(nil)) != f.SHA256 {
		return fmt.Errorf("download %s: not the expected file; nothing was kept", f.Name)
	}
	return nil
}

// readCSV reads a table with a header row (the files start with a byte order mark).
func readCSV(path string) ([]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, errors.New("the table is empty")
	}
	rows[0][0] = strings.TrimPrefix(rows[0][0], "\ufeff")
	out := make([]map[string]string, 0, len(rows)-1)
	for _, row := range rows[1:] {
		m := make(map[string]string, len(row))
		for i, v := range row {
			m[rows[0][i]] = strings.TrimSpace(v)
		}
		out = append(out, m)
	}
	return out, nil
}

func list(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var mdLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

var startYear = regexp.MustCompile(`^-?\d+`)

func number(s string) any {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return nil
}

func coordinate(s string) any {
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return n
	}
	return nil
}

func build(ctx context.Context, path string, people, places, events []map[string]string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return err
	}
	exec := func(q string, args ...any) {
		if err == nil {
			_, err = tx.ExecContext(ctx, q, args...)
		}
	}
	verses := func(kind, ref, refs string) {
		for _, o := range list(refs) {
			if r, perr := verse.Parse(o); perr == nil {
				exec(`INSERT INTO verse VALUES (?,?,?)`, r.Start, kind, ref)
			}
		}
	}
	thing := func(kind string, m map[string]string, slug, typ, also string, born, died, lat, lon any) {
		exec(`INSERT OR IGNORE INTO thing VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`, slug, kind, m["displayTitle"], strings.ToLower(m["displayTitle"]),
			also, mdLink.ReplaceAllString(m["dictText"], "$1"), typ, born, died, lat, lon, m["precision"], len(list(m["verses"])))
		verses(kind, slug, m["verses"])
	}
	for _, p := range people {
		slug := p["personLookup"]
		thing("person", p, slug, p["gender"], p["alsoCalled"], number(p["birthYear"]), number(p["deathYear"]), nil, nil)
		for _, rel := range []string{"father", "mother", "partners", "children", "siblings"} {
			for _, other := range list(p[rel]) {
				exec(`INSERT INTO family VALUES (?,?,?)`, slug, rel, other)
			}
		}
	}
	for _, p := range places {
		thing("place", p, p["placeLookup"], p["featureType"], p["aliases"], nil, nil, coordinate(p["latitude"]), coordinate(p["longitude"]))
	}
	for _, e := range events {
		id, year := e["eventID"], startYear.FindString(e["startDate"])
		if year == "" {
			continue
		}
		y, _ := strconv.Atoi(year)
		sort, serr := strconv.ParseFloat(e["sortKey"], 64)
		if serr != nil {
			sort = float64(y)
		}
		exec(`INSERT INTO event VALUES (?,?,?,?,?,?,?,?)`, number(id), e["title"], strings.ToLower(e["title"]), y, e["startDate"], sort, e["duration"], e["partOf"])
		verses("event", id, e["verses"])
		for _, t := range append(list(e["participants"]), list(e["locations"])...) {
			exec(`INSERT INTO event_thing VALUES (?,?)`, number(id), t)
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// YearLabel writes an astronomical year (0 is 1 BC) as the person reads it.
func YearLabel(y int) string {
	if y <= 0 {
		return fmt.Sprintf("%d BC", 1-y)
	}
	return fmt.Sprintf("AD %d", y)
}
