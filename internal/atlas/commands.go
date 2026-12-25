package atlas

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

// Register adds the atlas commands; the data goes in dataDir/atlas.
func Register(r *command.Registry, dataDir string) {
	s := &Service{Dir: filepath.Join(dataDir, "atlas"), Base: source, Files: files, HTTP: &http.Client{Timeout: 5 * time.Minute}}
	s.Register(r)
}

func (s *Service) Register(r *command.Registry) {
	r.Add(
		command.Define("atlas.status", "Show whether the Bible's people, places and timeline data is installed, its size and its licence.", false,
			func(ctx context.Context, _ *command.Env, _ struct{}) (Status, error) { return s.status(ctx) }),
		command.Define("atlas.get", "Download and install the people, places and timeline data (Theographic Bible Metadata, about 3 MB, CC BY-SA 4.0) from GitHub. Nothing about you or your library is sent.", false,
			func(ctx context.Context, _ *command.Env, _ struct{}) (Status, error) {
				if err := s.install(ctx); err != nil {
					return Status{}, command.Errorf("download_failed", "%v", err)
				}
				return s.status(ctx)
			}),
		command.Define("atlas.remove", "Remove the people, places and timeline data.", false,
			func(ctx context.Context, _ *command.Env, _ struct{}) (Status, error) {
				s.mu.Lock()
				defer s.mu.Unlock()
				if err := os.Remove(s.path()); err != nil && !os.IsNotExist(err) {
					return Status{}, err
				}
				return s.status(ctx)
			}),
		command.Define("atlas.events", "List Bible events in time order with their dates: all of them, or those of a passage, of one person or place, or whose title has some words.", false, s.events),
		command.Define("atlas.find", "Find people and places of the Bible by name, or list those named in a passage.", false, s.find),
		command.Define("atlas.show", "Show one person or place: description, dates or coordinates, family, events and verses.", false, s.show),
	)
}

type Status struct {
	Installed   bool   `json:"installed"`
	People      int    `json:"people"`
	Places      int    `json:"places"`
	Events      int    `json:"events"`
	Bytes       int64  `json:"download_bytes"`
	Attribution string `json:"attribution"`
	Licence     string `json:"licence_url"`
}

func (s *Service) status(ctx context.Context) (Status, error) {
	out := Status{Attribution: Attribution, Licence: licenceURL}
	for _, f := range s.Files {
		out.Bytes += f.Size
	}
	db, err := s.open()
	if errors.Is(err, errNotInstalled) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	defer db.Close()
	out.Installed = true
	err = db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM thing WHERE kind='person'),
		(SELECT count(*) FROM thing WHERE kind='place'), (SELECT count(*) FROM event)`).Scan(&out.People, &out.Places, &out.Events)
	return out, err
}

// database opens the data for a query, with a plain error when it is not there.
func (s *Service) database() (*sql.DB, error) {
	db, err := s.open()
	if errors.Is(err, errNotInstalled) {
		return nil, command.Errorf("not_installed", "%v; atlas.get downloads it", err)
	}
	return db, err
}

// passage reads a reference into the first and last verse it covers.
func passage(ref string) (verse.Range, error) {
	r, err := verse.Parse(ref)
	if err != nil {
		return r, command.Errorf("bad_params", "%v", err)
	}
	return r, nil
}

// like makes a LIKE pattern that finds words anywhere, taking % and _ literally.
func like(s string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.ToLower(strings.TrimSpace(s))) + "%"
}

type EventsParams struct {
	Ref    string `json:"ref,omitempty" desc:"Only events told in this passage, e.g. \"Exod 14\""`
	Of     string `json:"of,omitempty" desc:"Only events of this person or place: an id from atlas.find"`
	Q      string `json:"q,omitempty" desc:"Only events whose title has these words"`
	Limit  int    `json:"limit,omitempty" desc:"Most events (default 100)"`
	Offset int    `json:"offset,omitempty" desc:"How many events to skip"`
}

type Thing struct {
	ID     string `json:"id"`
	Kind   string `json:"kind" desc:"person or place"`
	Name   string `json:"name"`
	About  string `json:"about,omitempty" desc:"The start of its description"`
	Verses int    `json:"verses" desc:"How many verses name it"`
}

type Event struct {
	ID       int     `json:"id"`
	Title    string  `json:"title"`
	Year     int     `json:"year" desc:"Astronomical year: 0 is 1 BC"`
	Date     string  `json:"date" desc:"The year as read, such as 1491 BC"`
	Duration string  `json:"duration,omitempty"`
	PartOf   string  `json:"part_of,omitempty"`
	Ref      string  `json:"ref,omitempty" desc:"The first verse that tells it"`
	People   []Thing `json:"people"`
	Places   []Thing `json:"places"`
}

type Events struct {
	Events      []Event `json:"events"`
	Total       int     `json:"total"`
	Attribution string  `json:"attribution"`
}

func (s *Service) events(ctx context.Context, _ *command.Env, p EventsParams) (Events, error) {
	db, err := s.database()
	if err != nil {
		return Events{}, err
	}
	defer db.Close()
	return queryEvents(ctx, db, p)
}

func queryEvents(ctx context.Context, db *sql.DB, p EventsParams) (Events, error) {
	out := Events{Events: []Event{}, Attribution: Attribution}
	where, args := []string{"1"}, []any{}
	if strings.TrimSpace(p.Ref) != "" {
		r, err := passage(p.Ref)
		if err != nil {
			return out, err
		}
		where = append(where, `id IN (SELECT CAST(ref AS INTEGER) FROM verse WHERE kind='event' AND verse BETWEEN ? AND ?)`)
		args = append(args, r.Start, r.End)
	}
	if p.Of != "" {
		where = append(where, `id IN (SELECT event FROM event_thing WHERE thing = ?)`)
		args = append(args, p.Of)
	}
	if strings.TrimSpace(p.Q) != "" {
		where = append(where, `fold LIKE ? ESCAPE '\'`)
		args = append(args, like(p.Q))
	}
	cond := strings.Join(where, " AND ")
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM event WHERE `+cond, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	limit := p.Limit
	if limit <= 0 || limit > 600 {
		limit = 100
	}
	rows, err := db.QueryContext(ctx, `SELECT id, title, year, duration, part_of FROM event WHERE `+cond+` ORDER BY sort, id LIMIT ? OFFSET ?`,
		append(args, limit, max(p.Offset, 0))...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		e := Event{People: []Thing{}, Places: []Thing{}}
		if err := rows.Scan(&e.ID, &e.Title, &e.Year, &e.Duration, &e.PartOf); err != nil {
			return out, err
		}
		e.Date = YearLabel(e.Year)
		out.Events = append(out.Events, e)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	rows.Close()
	for i := range out.Events {
		e := &out.Events[i]
		var first sql.NullInt64
		// The book with most of its verses, so one stray reference in the data is not the one shown.
		if err := db.QueryRowContext(ctx, `SELECT min(verse) FROM verse WHERE kind='event' AND ref = ?
			GROUP BY verse/1000000 ORDER BY count(*) DESC, 1 LIMIT 1`, strconv.Itoa(e.ID)).Scan(&first); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return out, err
		}
		if first.Valid {
			e.Ref = verse.ID(first.Int64).String()
		}
		things, err := queryThings(ctx, db, `slug IN (SELECT thing FROM event_thing WHERE event = ?)`, e.ID)
		if err != nil {
			return out, err
		}
		for _, t := range things {
			t.About = "" // the list stays short; atlas.show has it
			if t.Kind == "person" {
				e.People = append(e.People, t)
			} else {
				e.Places = append(e.Places, t)
			}
		}
	}
	return out, nil
}

func queryThings(ctx context.Context, db *sql.DB, cond string, args ...any) ([]Thing, error) {
	rows, err := db.QueryContext(ctx, `SELECT slug, kind, name, descr, verses FROM thing WHERE `+cond+` ORDER BY verses DESC, name, slug`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Thing{}
	for rows.Next() {
		var t Thing
		if err := rows.Scan(&t.ID, &t.Kind, &t.Name, &t.About, &t.Verses); err != nil {
			return nil, err
		}
		if r := []rune(t.About); len(r) > 160 {
			t.About = strings.TrimSpace(string(r[:160])) + "…"
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type FindParams struct {
	Q     string `json:"q,omitempty" desc:"A name or part of one"`
	Ref   string `json:"ref,omitempty" desc:"Only those named in this passage"`
	Kind  string `json:"kind,omitempty" enum:"person,place" desc:"Only people or only places"`
	Limit int    `json:"limit,omitempty" desc:"Most results (default 50)"`
}

type Found struct {
	Things      []Thing `json:"things"`
	Attribution string  `json:"attribution"`
}

func (s *Service) find(ctx context.Context, _ *command.Env, p FindParams) (Found, error) {
	out := Found{Things: []Thing{}, Attribution: Attribution}
	if strings.TrimSpace(p.Q) == "" && strings.TrimSpace(p.Ref) == "" {
		return out, command.Errorf("bad_params", "give a name (q) or a passage (ref)")
	}
	db, err := s.database()
	if err != nil {
		return out, err
	}
	defer db.Close()
	where, args := []string{"1"}, []any{}
	if strings.TrimSpace(p.Q) != "" {
		where = append(where, `(fold LIKE ? ESCAPE '\' OR lower(also) LIKE ? ESCAPE '\')`)
		args = append(args, like(p.Q), like(p.Q))
	}
	if strings.TrimSpace(p.Ref) != "" {
		r, err := passage(p.Ref)
		if err != nil {
			return out, err
		}
		where = append(where, `slug IN (SELECT ref FROM verse WHERE kind IN ('person','place') AND verse BETWEEN ? AND ?)`)
		args = append(args, r.Start, r.End)
	}
	if p.Kind != "" {
		where = append(where, "kind = ?")
		args = append(args, p.Kind)
	}
	things, err := queryThings(ctx, db, strings.Join(where, " AND "), args...)
	if err != nil {
		return out, err
	}
	limit := p.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	out.Things = things[:min(limit, len(things))]
	return out, nil
}

type ShowParams struct {
	ID string `json:"id" required:"true" desc:"A person's or place's id, from atlas.find or atlas.events"`
}

type Relative struct {
	Relation string `json:"relation" desc:"father, mother, partners, children or siblings"`
	ID       string `json:"id"`
	Name     string `json:"name"`
}

type Detail struct {
	Thing
	Description string     `json:"description,omitempty"`
	Also        string     `json:"also_called,omitempty"`
	Type        string     `json:"type,omitempty" desc:"A person's gender, or the kind of place"`
	Born        string     `json:"born,omitempty"`
	Died        string     `json:"died,omitempty"`
	Latitude    *float64   `json:"latitude,omitempty"`
	Longitude   *float64   `json:"longitude,omitempty"`
	Precision   string     `json:"precision,omitempty" desc:"How sure the coordinates are"`
	Family      []Relative `json:"family"`
	Refs        []string   `json:"refs" desc:"Verses that name it, as OSIS references"`
	Events      []Event    `json:"events"`
	Attribution string     `json:"attribution"`
}

func (s *Service) show(ctx context.Context, _ *command.Env, p ShowParams) (Detail, error) {
	out := Detail{Family: []Relative{}, Refs: []string{}, Events: []Event{}, Attribution: Attribution}
	db, err := s.database()
	if err != nil {
		return out, err
	}
	defer db.Close()
	var born, died sql.NullInt64
	err = db.QueryRowContext(ctx, `SELECT slug, kind, name, verses, descr, also, type, born, died, lat, lon, precision FROM thing WHERE slug = ?`, p.ID).
		Scan(&out.ID, &out.Kind, &out.Name, &out.Verses, &out.Description, &out.Also, &out.Type, &born, &died, &out.Latitude, &out.Longitude, &out.Precision)
	if errors.Is(err, sql.ErrNoRows) {
		return out, command.Errorf("not_found", "no person or place %q", p.ID)
	}
	if err != nil {
		return out, err
	}
	if born.Valid {
		out.Born = YearLabel(int(born.Int64))
	}
	if died.Valid {
		out.Died = YearLabel(int(died.Int64))
	}
	rows, err := db.QueryContext(ctx, `SELECT f.relation, t.slug, t.name FROM family f JOIN thing t ON t.slug = f.other WHERE f.person = ? ORDER BY f.rowid`, p.ID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var rel Relative
		if err := rows.Scan(&rel.Relation, &rel.ID, &rel.Name); err != nil {
			rows.Close()
			return out, err
		}
		out.Family = append(out.Family, rel)
	}
	if err := rows.Close(); err != nil {
		return out, err
	}
	rows, err = db.QueryContext(ctx, `SELECT verse FROM verse WHERE kind = ? AND ref = ? ORDER BY verse`, out.Kind, p.ID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var id verse.ID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return out, err
		}
		out.Refs = append(out.Refs, id.OSIS())
	}
	if err := rows.Close(); err != nil {
		return out, err
	}
	ev, err := queryEvents(ctx, db, EventsParams{Of: p.ID, Limit: 600})
	if err != nil {
		return out, err
	}
	out.Events = ev.Events
	return out, nil
}
