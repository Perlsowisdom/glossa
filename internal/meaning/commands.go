package meaning

import (
	"context"
	"crypto/sha256"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

// Service holds the model and the fingerprints made with it. Fingerprints live in memory only.
// shortcut: they are remade after each start (about a second for a Bible), store them under meaning/ if that grows.
type Service struct {
	Dir     string // meaning/ in the data folder
	Base    string // where models are downloaded from
	Models  []Model
	HTTP    *http.Client
	Bibles  *bible.Library
	mu      sync.Mutex
	model   *Static
	verses  map[string][]print // by module id
	notes   map[string]notePrint
	loading sync.Mutex // one download at a time
}

type print struct {
	id, end verse.ID
	text    string
	vec     []int8
}

type notePrint struct {
	hash  [32]byte
	title string
	vec   []int8
}

// Register adds the meaning-search commands; models go in dataDir/meaning.
func Register(r *command.Registry, dataDir string, bibles *bible.Library) {
	s := &Service{Dir: filepath.Join(dataDir, "meaning"), Base: ReleaseURL, Models: Models,
		HTTP: &http.Client{Timeout: 10 * time.Minute}, Bibles: bibles}
	s.Register(r)
}

func (s *Service) Register(r *command.Registry) {
	r.Add(
		command.Define("meaning.level", "Show how search finds passages and notes by meaning: off, or quick (a small model, about 8 MB, downloaded when you choose it).", false,
			func(_ context.Context, _ *command.Env, _ struct{}) (LevelInfo, error) { return s.info(), nil }),
		command.Define("meaning.set_level", "Choose off or quick for search by meaning. Quick downloads its model from Glossa's GitHub releases once and checks it; off deletes it. Nothing else is sent.", false,
			func(ctx context.Context, _ *command.Env, p SetLevelParams) (LevelInfo, error) {
				return s.setLevel(ctx, p.Level)
			}),
		command.Define("search.meaning", "Find Bible verses and notes that mean much the same as the words given, even with none of the same words. Needs search by meaning turned on.", false,
			s.search),
	)
}

type LevelInfo struct {
	Level     string   `json:"level" desc:"off or quick"`
	Available []string `json:"available" desc:"The levels that can be chosen"`
	Bytes     int64    `json:"bytes" desc:"Download size of the next level up, 0 at the top"`
}

type SetLevelParams struct {
	Level string `json:"level" desc:"off or quick"`
}

func (s *Service) info() LevelInfo {
	out := LevelInfo{Level: levelOf(s.Dir, s.Models), Available: []string{Off}}
	for _, m := range s.Models {
		out.Available = append(out.Available, m.Level)
	}
	for i, m := range s.Models {
		if m.Level == out.Level && i+1 < len(s.Models) {
			out.Bytes = s.Models[i+1].Size
		} else if out.Level == Off && i == 0 {
			out.Bytes = m.Size
		}
	}
	return out
}

func (s *Service) setLevel(ctx context.Context, level string) (LevelInfo, error) {
	want := -1
	for i, m := range s.Models {
		if m.Level == level {
			want = i
		}
	}
	if level != Off && want < 0 {
		return LevelInfo{}, command.Errorf("invalid", "the level is off or quick")
	}
	s.loading.Lock()
	defer s.loading.Unlock()
	for i, m := range s.Models {
		path := filepath.Join(s.Dir, m.File)
		if i > want {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return LevelInfo{}, err
			}
		} else if _, err := os.Stat(path); err != nil {
			if err := download(ctx, s.HTTP, s.Base, s.Dir, m); err != nil {
				return LevelInfo{}, command.Errorf("download_failed", "%v", err)
			}
		}
	}
	s.mu.Lock()
	s.model, s.verses, s.notes = nil, nil, nil
	s.mu.Unlock()
	return s.info(), nil
}

type SearchParams struct {
	Q      string `json:"q" desc:"What to look for, in your own words"`
	Module string `json:"module,omitempty" desc:"The Bible to search; default: the first English Bible"`
	Limit  int    `json:"limit,omitempty" desc:"Most results (default 20)"`
}

type Result struct {
	Kind   string   `json:"kind" desc:"verse or note"`
	Module string   `json:"module,omitempty"`
	ID     verse.ID `json:"id,omitempty"`
	Ref    string   `json:"ref,omitempty"`
	Note   string   `json:"note_id,omitempty"`
	Text   string   `json:"text" desc:"The verse, or the note's title"`
	Score  float64  `json:"score" desc:"How near in meaning, 0 to 1"`
}

func (s *Service) search(ctx context.Context, env *command.Env, p SearchParams) ([]Result, error) {
	if strings.TrimSpace(p.Q) == "" {
		return []Result{}, nil
	}
	if p.Limit <= 0 {
		p.Limit = 20
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(); err != nil {
		return nil, err
	}
	q := quantize(s.model.Embed(p.Q))
	if q == nil {
		return []Result{}, nil
	}
	var out []Result
	if s.Bibles != nil {
		mod, prints, err := s.versePrints(ctx, p.Module)
		if err != nil {
			return nil, err
		}
		for _, v := range prints {
			out = append(out, Result{Kind: "verse", Module: mod, ID: v.id, Ref: ref(v.id, v.end), Text: v.text, Score: dot(q, v.vec)})
		}
	}
	if env != nil && env.Store != nil {
		notes, err := s.notePrints(ctx, env)
		if err != nil {
			return nil, err
		}
		for id, n := range notes {
			out = append(out, Result{Kind: "note", Note: id, Text: n.title, Score: dot(q, n.vec)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > p.Limit {
		out = out[:p.Limit]
	}
	return out, nil
}

func (s *Service) load() error {
	if s.model != nil {
		return nil
	}
	if levelOf(s.Dir, s.Models) == Off {
		return command.Errorf("unavailable", "search by meaning is off: turn it on in Settings, Search")
	}
	f, err := os.Open(filepath.Join(s.Dir, s.Models[0].File))
	if err != nil {
		return err
	}
	defer f.Close()
	s.model, err = ReadStatic(f)
	return err
}

// versePrints fingerprints one Bible; verse IDs let its results stand for every translation.
func (s *Service) versePrints(ctx context.Context, id string) (string, []print, error) {
	if id == "" {
		metas, err := s.Bibles.List()
		if err != nil {
			return "", nil, err
		}
		for _, m := range metas {
			if _, original := bible.OriginalTestament(m); m.Kind == bible.KindBible && !original && strings.HasPrefix(m.Language, "en") {
				id = m.ID
				break
			}
		}
		if id == "" {
			return "", nil, nil
		}
	}
	if p, ok := s.verses[id]; ok {
		return id, p, nil
	}
	m, err := s.Bibles.Get(id)
	if err != nil {
		return "", nil, err
	}
	vs, err := m.Read(ctx, verse.Range{Start: 0, End: math.MaxInt32})
	if err != nil {
		return "", nil, err
	}
	prints := make([]print, 0, len(vs))
	for _, v := range vs {
		if vec := quantize(s.model.Embed(v.Text)); vec != nil {
			prints = append(prints, print{id: v.ID, end: v.End, text: v.Text, vec: vec})
		}
	}
	if s.verses == nil {
		s.verses = map[string][]print{}
	}
	s.verses[id] = prints
	return id, prints, nil
}

// notePrints fingerprints the notes not yet seen or changed since.
func (s *Service) notePrints(ctx context.Context, env *command.Env) (map[string]notePrint, error) {
	rows, err := env.Store.Query(ctx, `SELECT id, COALESCE(title, ''), body_md FROM notes WHERE deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	next := map[string]notePrint{}
	for rows.Next() {
		var id, title, body string
		if err := rows.Scan(&id, &title, &body); err != nil {
			return nil, err
		}
		h := sha256.Sum256([]byte(title + "\n" + body))
		if old, ok := s.notes[id]; ok && old.hash == h {
			next[id] = old
		} else if vec := quantize(s.model.Embed(title + "\n" + body)); vec != nil {
			next[id] = notePrint{hash: h, title: title, vec: vec}
		}
	}
	s.notes = next
	return next, rows.Err()
}

func ref(id, end verse.ID) string {
	if end == 0 || end == id {
		return id.String()
	}
	return verse.Range{Start: id, End: end}.String()
}

// quantize keeps a unit vector in 8 bits: 127 stands for 1.
func quantize(v []float32) []int8 {
	if v == nil {
		return nil
	}
	out := make([]int8, len(v))
	for i, x := range v {
		out[i] = int8(math.Round(float64(x) * 127))
	}
	return out
}

func dot(a, b []int8) float64 {
	var sum int32
	for i := range a {
		sum += int32(a[i]) * int32(b[i])
	}
	return float64(sum) / (127 * 127)
}
