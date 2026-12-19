package plugin

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/connect"
)

// A plugin with the sync permission that registers a sync handler joins "Sync now" and the sync when Glossa
// opens. This adapts it to connect.Syncer; the runner (connect/syncrun.go) does the rest.

type pluginSyncer struct {
	m  *Manager
	id string
}

// SyncSources lists the enabled plugins that can sync, for the runner.
func (m *Manager) SyncSources() []connect.SyncSource {
	var out []connect.SyncSource
	if m.AllOff() {
		return out
	}
	for _, e := range m.installed() {
		if e.State.Enabled && e.Manifest.Kind != KindTheme && e.Manifest.Kind != KindSync && slices.Contains(e.State.Granted, PermSync) {
			off := e.Manifest.Sync != nil && e.Manifest.Sync.OnOpen != nil && !*e.Manifest.Sync.OnOpen
			out = append(out, connect.SyncSource{ID: e.Manifest.ID, Name: e.Manifest.Name, Syncer: pluginSyncer{m, e.Manifest.ID}, OnOpenOff: off})
		}
	}
	return out
}

func (p pluginSyncer) Usable(ctx context.Context, env *command.Env) bool {
	rt, err := p.m.runtime(env, p.id)
	if err != nil || !rt.Has("sync") {
		return false
	}
	if !rt.Has("ready") {
		return true
	}
	e, err := p.m.load(p.id)
	if err != nil {
		return false
	}
	return p.m.askReady(ctx, rt, e.Manifest.ID)
}

// askReady returns the cached answer of ready(), asking when there is none.
func (m *Manager) askReady(ctx context.Context, rt *Runtime, id string) bool {
	m.mu.Lock()
	v, ok := m.ready[id]
	m.mu.Unlock()
	if ok {
		return v
	}
	ans := false
	if rt.Has("ready") {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		raw, err := rt.Call(cctx, "ready", nil)
		cancel()
		ans = err == nil && string(raw) == "true"
	}
	m.mu.Lock()
	m.ready[id] = ans
	m.mu.Unlock()
	return ans
}

func (p pluginSyncer) Sync(ctx context.Context, env *command.Env, reason connect.SyncReason) (connect.SyncOutcome, error) {
	rt, err := p.m.runtime(env, p.id)
	if err != nil {
		return connect.SyncOutcome{}, err
	}
	raw, err := rt.Call(ctx, "sync", map[string]any{"reason": string(reason)})
	if err != nil {
		return connect.SyncOutcome{}, pluginError(err)
	}
	var r struct {
		Checked      int    `json:"checked"`
		UpdatedThere int    `json:"updatedThere"`
		UpdatedHere  int    `json:"updatedHere"`
		Skipped      string `json:"skipped"`
		Changed      []struct {
			Kind   string `json:"kind"`
			ItemID string `json:"itemId"`
		} `json:"changed"`
		Conflicts []struct {
			Kind          string `json:"kind"`
			ItemID        string `json:"itemId"`
			Title         string `json:"title"`
			GlossaExcerpt string `json:"glossaExcerpt"`
			TheirsExcerpt string `json:"theirsExcerpt"`
			Removed       bool   `json:"removed"`
			Choices       map[string]struct {
				Label string `json:"label"`
				Hint  string `json:"hint"`
			} `json:"choices"`
		} `json:"conflicts"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return connect.SyncOutcome{}, command.Errorf("failed", "the plugin's answer to a sync was not what Glossa expects")
	}
	out := connect.SyncOutcome{Checked: r.Checked, UpdatedThere: r.UpdatedThere, UpdatedHere: r.UpdatedHere}
	for i, c := range r.Changed {
		if i < 500 {
			out.Changed = append(out.Changed, connect.ItemRef{Kind: c.Kind, ItemID: c.ItemID})
		}
	}
	if r.Skipped != "" {
		if CheckWords("The reason for skipping", r.Skipped, 200) != "" {
			r.Skipped = "Nothing was synced."
		}
		out.Skipped = oneLine(r.Skipped, 200)
	}
	for _, c := range r.Conflicts {
		if CheckWords("A conflict's title", c.Title, 200) != "" {
			c.Title = "(untitled)"
		}
		var words map[string]connect.ChoiceWords
		for k, w := range c.Choices {
			if (k == "glossa" || k == "theirs" || k == "both") && CheckWords("A choice", w.Label, 40) == "" && (w.Hint == "" || CheckWords("A choice's hint", w.Hint, 200) == "") {
				if words == nil {
					words = map[string]connect.ChoiceWords{}
				}
				words[k] = connect.ChoiceWords{Label: w.Label, Hint: w.Hint}
			}
		}
		out.Conflicts = append(out.Conflicts, connect.Conflict{Kind: c.Kind, ItemID: c.ItemID, Title: c.Title,
			GlossaExcerpt: oneLine(c.GlossaExcerpt, 300), TheirsExcerpt: oneLine(c.TheirsExcerpt, 300), Removed: c.Removed, Choices: words})
	}
	p.m.invalidate(p.id)
	return out, nil
}

func (p pluginSyncer) Resolve(ctx context.Context, env *command.Env, c connect.Conflict, choice string) error {
	rt, err := p.m.runtime(env, p.id)
	if err != nil {
		return err
	}
	if !rt.Has("resolve") {
		return command.Errorf("failed", "this plugin cannot settle conflicts itself")
	}
	_, err = rt.Call(ctx, "resolve", map[string]any{"kind": c.Kind, "itemId": c.ItemID, "choice": choice})
	return pluginError(err)
}
