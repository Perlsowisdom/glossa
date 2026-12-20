package meaning

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/fuzzy"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

// The meaning graph links a search to what the library already connects (ADR 0030): a lexicon's English
// meanings lead to Strong's numbers and the verses tagged with them; the best verses lead on to their
// cross-references, the notes written on them and the books that cite them. It needs no model.

// How much of a verse's score passes along each link.
const (
	strongBase = 0.40 // a verse with the original word whose meaning matches
	crossLink  = 0.80
	noteLink   = 0.80
	bookLink   = 0.75
	seeds      = 5 // verses whose links are followed
)

var stopWords = map[string]bool{"the": true, "and": true, "his": true, "her": true, "him": true, "who": true,
	"that": true, "with": true, "for": true, "not": true, "are": true, "was": true, "but": true, "they": true,
	"them": true, "you": true, "your": true, "our": true, "has": true, "have": true, "had": true, "from": true,
	"this": true, "all": true, "she": true, "its": true, "what": true, "when": true, "where": true, "which": true}

// keyWords are the stems of the words of q worth matching against meanings.
func keyWords(q string) map[string]bool {
	out := map[string]bool{}
	for _, w := range fuzzy.Words(strings.ToLower(q)) {
		if len([]rune(w)) >= 3 && !stopWords[w] {
			out[fuzzy.Stem(w)] = true
		}
	}
	return out
}

type strongHit struct {
	number, gloss string
	weight        float64 // the share of the meaning's words that match
}

// strongs finds the Strong's numbers whose short meaning shares a word with q, closest meanings first.
func (s *Service) strongs(ctx context.Context, q string) ([]strongHit, error) {
	words := keyWords(q)
	if len(words) == 0 {
		return nil, nil
	}
	metas, err := s.Bibles.List()
	if err != nil {
		return nil, err
	}
	var out []strongHit
	for _, meta := range metas {
		if meta.Kind != bible.KindLexicon {
			continue
		}
		glosses, ok := s.glosses[meta.ID]
		if !ok {
			m, err := s.Bibles.Get(meta.ID)
			if err != nil {
				return nil, err
			}
			if glosses, err = m.Glosses(ctx); err != nil {
				return nil, err
			}
			if s.glosses == nil {
				s.glosses = map[string]map[string]string{}
			}
			s.glosses[meta.ID] = glosses
		}
		for number, gloss := range glosses {
			gw := fuzzy.Words(strings.ToLower(gloss))
			hit := 0
			for _, w := range gw {
				if words[fuzzy.Stem(w)] {
					hit++
				}
			}
			if hit > 0 {
				out = append(out, strongHit{number: number, gloss: gloss, weight: float64(hit) / float64(len(gw))})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].weight != out[j].weight {
			return out[i].weight > out[j].weight
		}
		return out[i].number < out[j].number
	})
	if len(out) > 3 {
		out = out[:3]
	}
	return out, nil
}

// taggedBible is the first Bible whose words carry Strong's numbers, English first.
func (s *Service) taggedBible() (*bible.Module, error) {
	metas, err := s.Bibles.List()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(metas, func(i, j int) bool {
		return strings.HasPrefix(metas[i].Language, "en") && !strings.HasPrefix(metas[j].Language, "en")
	})
	for _, m := range metas {
		if m.Tagged {
			return s.Bibles.Get(m.ID)
		}
	}
	return nil, nil
}

type collector struct {
	byKey map[string]*Result
}

// add keeps the best score for each result; a result reached two ways ranks a little higher.
func (c *collector) add(key string, r Result) {
	if old, ok := c.byKey[key]; ok {
		if r.Score > old.Score {
			r.Score += 0.05
			*old = r
		} else {
			old.Score += 0.05
		}
		return
	}
	c.byKey[key] = &r
}

func (c *collector) sorted() []Result {
	out := make([]Result, 0, len(c.byKey))
	for _, r := range c.byKey {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Ref+out[i].Note+out[i].Title < out[j].Ref+out[j].Note+out[j].Title
	})
	return out
}

func verseKey(id verse.ID) string { return "v" + id.OSIS() }

// graph adds the verses tagged with matching Strong's numbers, then follows the best verses' links.
func (s *Service) graph(ctx context.Context, env *command.Env, q string, c *collector) error {
	if s.Bibles != nil {
		hits, err := s.strongs(ctx, q)
		if err != nil {
			return err
		}
		m, err := s.taggedBible()
		if err != nil || m == nil {
			return err
		}
		for _, h := range hits {
			vs, err := m.SearchStrong(ctx, h.number, verse.Range{Start: 0, End: math.MaxInt32}, 40)
			if err != nil {
				return err
			}
			for _, v := range vs {
				c.add(verseKey(v.ID), Result{Kind: "verse", Module: m.ID, ID: v.ID, Ref: v.Ref, Text: v.Text,
					Score: strongBase + 0.2*h.weight, Why: "uses " + h.number + ", " + h.gloss})
			}
		}
	}
	var top []Result
	for _, r := range c.sorted() {
		if r.Kind == "verse" && len(top) < seeds {
			top = append(top, r)
		}
	}
	for i, seed := range top {
		if err := s.crossRefs(ctx, env, seed, c); err != nil {
			return err
		}
		if env != nil && env.Store != nil {
			if err := notesOn(ctx, env, seed, c); err != nil {
				return err
			}
		}
		if i < 3 {
			if err := s.books(ctx, env, seed, c); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) run(ctx context.Context, env *command.Env, id string, params any, out any) error {
	if s.reg == nil {
		return nil
	}
	if _, ok := s.reg.Describe(id); !ok {
		return nil
	}
	raw, _ := json.Marshal(params)
	res, err := s.reg.Run(ctx, env, id, raw)
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func (s *Service) crossRefs(ctx context.Context, env *command.Env, seed Result, c *collector) error {
	var res bible.ForPassageResult
	if err := s.run(ctx, env, "reference.for_passage", map[string]any{"ref": seed.Ref}, &res); err != nil {
		return err
	}
	n := 0
	for _, x := range res.CrossRefs {
		r, err := verse.Parse(x.ToRef)
		if err != nil || n == 5 {
			continue
		}
		n++
		end := r.End
		if end == r.Start {
			end = 0
		}
		c.add(verseKey(r.Start), Result{Kind: "verse", ID: r.Start, End: end, Ref: ref(r.Start, end),
			Score: crossLink * seed.Score, Why: "a cross-reference from " + seed.Ref})
	}
	return nil
}

func notesOn(ctx context.Context, env *command.Env, seed Result, c *collector) error {
	end := seed.End
	if end == 0 {
		end = seed.ID
	}
	rows, err := env.Store.Query(ctx, `SELECT n.id, COALESCE(n.title, ''), n.body_md FROM notes n
		JOIN anchors a ON a.id = n.anchor_id
		WHERE n.deleted_at IS NULL AND a.verse_start <= ? AND COALESCE(a.verse_end, a.verse_start) >= ? LIMIT 5`,
		int64(end), int64(seed.ID))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, title, body string
		if err := rows.Scan(&id, &title, &body); err != nil {
			return err
		}
		c.add("n"+id, Result{Kind: "note", Note: id, Text: noteLabel(title, body), Score: noteLink * seed.Score,
			Why: "a note on " + seed.Ref})
	}
	return rows.Err()
}

func (s *Service) books(ctx context.Context, env *command.Env, seed Result, c *collector) error {
	var res struct {
		Hits []struct {
			PassageID int64  `json:"passage_id"`
			ItemID    string `json:"item_id"`
			Title     string `json:"title"`
			Heading   string `json:"heading"`
			FileID    string `json:"file_id"`
			Locator   any    `json:"locator"`
		} `json:"hits"`
	}
	if env == nil || env.Store == nil {
		return nil
	}
	if err := s.run(ctx, env, "search.refs", map[string]any{"ref": seed.Ref, "limit": 3}, &res); err != nil {
		return nil // books are a bonus: no index yet is not a failure
	}
	for _, h := range res.Hits {
		c.add("b"+h.ItemID+h.Heading, Result{Kind: "book", Item: h.ItemID, Passage: h.PassageID, Title: h.Title,
			File: h.FileID, Locator: h.Locator, Text: h.Heading, Score: bookLink * seed.Score, Why: "cites " + seed.Ref})
	}
	return nil
}
