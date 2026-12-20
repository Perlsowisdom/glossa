package meaning

import (
	"context"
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

// Service holds the model and the fingerprints made with it (prints.go).
type Service struct {
	Dir     string // meaning/ in the data folder
	Base    string // where models are downloaded from
	Models  []Model
	HTTP    *http.Client
	Bibles  *bible.Library
	reg     *command.Registry
	mu      sync.Mutex
	model   *Static
	verses  map[string][]print           // by module id
	notes   map[string]notePrint         // by note id
	glosses map[string]map[string]string // by lexicon id: Strong's number to meaning
	loading sync.Mutex                   // one download at a time
}

// Register adds the meaning-search commands; models go in dataDir/meaning.
func Register(r *command.Registry, dataDir string, bibles *bible.Library) {
	s := &Service{Dir: filepath.Join(dataDir, "meaning"), Base: ReleaseURL, Models: Models,
		HTTP: &http.Client{Timeout: 10 * time.Minute}, Bibles: bibles}
	s.Register(r)
}

func (s *Service) Register(r *command.Registry) {
	s.reg = r
	r.Add(
		command.Define("meaning.level", "Show how search finds passages and notes by meaning: off, or quick (a small model, about 8 MB, downloaded when you choose it).", false,
			func(_ context.Context, _ *command.Env, _ struct{}) (LevelInfo, error) { return s.info(), nil }),
		command.Define("meaning.set_level", "Choose off or quick for search by meaning. Quick downloads its model from Glossa's GitHub releases once and checks it; off deletes it. Nothing else is sent.", false,
			func(ctx context.Context, _ *command.Env, p SetLevelParams) (LevelInfo, error) {
				return s.setLevel(ctx, p.Level)
			}),
		command.Define("search.meaning", "Find Bible verses, notes and book passages related in meaning to the words given: through the original words their meanings match, cross-references, notes and citing books, and with search by meaning turned on, verses and notes that say much the same in other words.", false,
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
			if err := os.RemoveAll(filepath.Join(s.Dir, strings.TrimSuffix(m.File, ".glsm"))); err != nil {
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
	Kind    string   `json:"kind" desc:"verse, note or book"`
	Module  string   `json:"module,omitempty" desc:"verse: the Bible its text is from"`
	ID      verse.ID `json:"id,omitempty"`
	End     verse.ID `json:"end,omitempty"`
	Ref     string   `json:"ref,omitempty"`
	Note    string   `json:"note_id,omitempty"`
	Item    string   `json:"item_id,omitempty" desc:"book: the library item"`
	Passage int64    `json:"passage_id,omitempty" desc:"book: the passage, as search.query gives it"`
	Title   string   `json:"title,omitempty" desc:"book: its title"`
	File    string   `json:"file_id,omitempty" desc:"book: the file the passage is in"`
	Locator any      `json:"locator,omitempty" desc:"book: where the passage starts in the file"`
	Text    string   `json:"text" desc:"The verse, the note's title or the book passage's heading"`
	Score   float64  `json:"score" desc:"How near in meaning, about 0 to 1"`
	Why     string   `json:"why" desc:"How it is linked, in plain words"`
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
	base, err := s.baseBible(p.Module)
	if err != nil {
		return nil, err
	}
	c := &collector{byKey: map[string]*Result{}}
	if err := s.similar(ctx, env, p.Q, base, c); err != nil {
		return nil, err
	}
	if err := s.graph(ctx, env, p.Q, c); err != nil {
		return nil, err
	}
	out := c.sorted()
	if len(out) > p.Limit {
		out = out[:p.Limit]
	}
	return out, s.verseTexts(ctx, base, out)
}

// similar adds the verses and notes nearest q by the model's fingerprints, when a model is chosen.
func (s *Service) similar(ctx context.Context, env *command.Env, q, base string, c *collector) error {
	if levelOf(s.Dir, s.Models) == Off {
		return nil
	}
	if err := s.load(); err != nil {
		return err
	}
	qv := quantize(s.model.Embed(q))
	if qv == nil {
		return nil
	}
	if base != "" {
		prints, err := s.versePrints(ctx, base)
		if err != nil {
			return err
		}
		best := make([]Result, 0, len(prints))
		for _, v := range prints {
			end := v.end
			if end == v.id {
				end = 0
			}
			best = append(best, Result{Kind: "verse", Module: base, ID: v.id, End: end, Ref: ref(v.id, end), Score: dot(qv, v.vec), Why: "says much the same"})
		}
		sort.Slice(best, func(i, j int) bool { return best[i].Score > best[j].Score })
		for _, r := range best[:min(50, len(best))] {
			c.add(verseKey(r.ID), r)
		}
	}
	if env != nil && env.Store != nil {
		notes, err := s.notePrints(ctx, env)
		if err != nil {
			return err
		}
		for id, n := range notes {
			c.add("n"+id, Result{Kind: "note", Note: id, Text: n.title, Score: dot(qv, n.vec), Why: "says much the same"})
		}
	}
	return nil
}

// verseTexts fills in each verse's text from the base Bible, so all verses read in one translation.
func (s *Service) verseTexts(ctx context.Context, base string, out []Result) error {
	if base == "" {
		return nil
	}
	m, err := s.Bibles.Get(base)
	if err != nil {
		return err
	}
	for i, r := range out {
		if r.Kind != "verse" {
			continue
		}
		end := r.End
		if end == 0 {
			end = r.ID
		}
		vs, err := m.Read(ctx, verse.Range{Start: r.ID, End: end})
		if err != nil {
			return err
		}
		if len(vs) == 0 {
			continue
		}
		var text []string
		for _, v := range vs {
			text = append(text, v.Text)
		}
		out[i].Module, out[i].Text = base, strings.Join(text, " ")
	}
	return nil
}

func (s *Service) load() error {
	if s.model != nil {
		return nil
	}
	f, err := os.Open(filepath.Join(s.Dir, s.Models[0].File))
	if err != nil {
		return err
	}
	defer f.Close()
	s.model, err = ReadStatic(f)
	return err
}

func ref(id, end verse.ID) string {
	if end == 0 || end == id {
		return id.String()
	}
	return verse.Range{Start: id, End: end}.String()
}
