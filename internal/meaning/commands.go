package meaning

import (
	"context"
	"crypto/sha256"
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
	bert    *BERT                        // Better: re-checks the best results
	checked map[[32]byte][]float32       // Better's fingerprints of texts already re-checked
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
		command.Define("meaning.level", "Show how search finds passages and notes by meaning: off, quick (a small model, about 8 MB, downloaded when you choose it) or better (quick plus a sharper model, about 23 MB more).", false,
			func(_ context.Context, _ *command.Env, _ struct{}) (LevelInfo, error) { return s.info(), nil }),
		command.Define("meaning.set_level", "Choose off, quick or better for search by meaning. Quick and better download their models from Glossa's GitHub releases once and check them; a lower level deletes what it does not use. Nothing else is sent.", false,
			func(ctx context.Context, _ *command.Env, p SetLevelParams) (LevelInfo, error) {
				return s.setLevel(ctx, p.Level)
			}),
		command.Define("search.meaning", "Find Bible verses, notes and book passages related in meaning to the words given: through the original words their meanings match, cross-references, notes and citing books, and with search by meaning turned on, verses and notes that say much the same in other words.", false,
			s.search),
	)
}

type LevelInfo struct {
	Level     string   `json:"level" desc:"off, quick or better"`
	Available []string `json:"available" desc:"The levels that can be chosen"`
	Bytes     int64    `json:"bytes" desc:"Download size of the next level up, 0 at the top"`
}

type SetLevelParams struct {
	Level string `json:"level" desc:"off, quick or better"`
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
		return LevelInfo{}, command.Errorf("invalid", "the level is off, quick or better")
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
	s.model, s.bert, s.checked, s.verses, s.notes = nil, nil, nil, nil, nil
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
	if err := s.recheck(ctx, env, p.Q, base, out); err != nil {
		return nil, err
	}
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
	if s.model == nil {
		f, err := os.Open(filepath.Join(s.Dir, s.Models[0].File))
		if err != nil {
			return err
		}
		defer f.Close()
		if s.model, err = ReadStatic(f); err != nil {
			return err
		}
	}
	if s.bert == nil && len(s.Models) > 1 && levelOf(s.Dir, s.Models) == s.Models[1].Level {
		f, err := os.Open(filepath.Join(s.Dir, s.Models[1].File))
		if err != nil {
			return err
		}
		defer f.Close()
		if s.bert, err = ReadBERT(f); err != nil {
			return err
		}
	}
	return nil
}

// recheckTop is how many of the best verses and notes Better re-checks: about 40 ms each the first time.
const recheckTop = 24

// recheck scores the best verses and notes again with Better's sharper model, and sorts again.
func (s *Service) recheck(ctx context.Context, env *command.Env, q, base string, out []Result) error {
	if s.bert == nil {
		return nil
	}
	n := min(recheckTop, len(out))
	if err := s.verseTexts(ctx, base, out[:n]); err != nil {
		return err
	}
	qv := s.bert.Embed(q)
	for i := range out[:n] {
		text := out[i].Text
		if out[i].Kind == "note" && env != nil && env.Store != nil {
			var body string
			if err := env.Store.QueryRow(ctx, `SELECT body_md FROM notes WHERE id = ?`, out[i].Note).Scan(&body); err == nil {
				text += "\n" + body
			}
		}
		if out[i].Kind == "book" || strings.TrimSpace(text) == "" {
			continue
		}
		key := sha256.Sum256([]byte(text))
		v, ok := s.checked[key]
		if !ok {
			if len(s.checked) > 5000 || s.checked == nil {
				s.checked = map[[32]byte][]float32{} // shortcut: forget all at once; an LRU if searches repeat a lot
			}
			v = s.bert.Embed(text)
			s.checked[key] = v
		}
		out[i].Score = 0.3*out[i].Score + 0.7*float64(Similarity(qv, v))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return nil
}

func ref(id, end verse.ID) string {
	if end == 0 || end == id {
		return id.String()
	}
	return verse.Range{Start: id, End: end}.String()
}
