package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/Perlsowisdom/glossa/internal/cite"
	"github.com/Perlsowisdom/glossa/internal/command"
)

// A plugin with the cite permission offers sources to the citation engine (T55a). It registers one handler, cite(call), and
// answers the questions in docs/glossa.d.ts: a page of its sources (or those that match a search), its collections, one source
// as CSL-JSON, and whether sources changed. It is only ever asked; it cannot keep, change or render anything. The core checks
// every item it sends (csljson.Sanitize) before it keeps or draws it.

// maxCiteReply is the most one answer may carry, in bytes.
const maxCiteReply = 8 << 20

// CiteProviders lists the plugins that offer sources and are on now. It makes sure the first start after an update has run
// first, so a person who was using Zotero as a connection finds it on as a plugin.
func (m *Manager) CiteProviders(ctx context.Context, env *command.Env) []cite.Provider {
	if env == nil || env.Store == nil {
		return nil
	}
	m.Prepare(ctx, env)
	if m.AllOff() {
		return nil
	}
	var out []cite.Provider
	for _, e := range m.installed() {
		if !e.State.Enabled || e.Manifest.Kind == KindTheme || e.Manifest.Kind == KindSync {
			continue
		}
		if !slices.Contains(e.grantedNow(), PermCite) || !slices.Contains(e.Manifest.Permissions, PermCite) || !cite.CanOffer(e.Manifest.ID) {
			continue
		}
		out = append(out, citeSource{m: m, id: e.Manifest.ID, name: e.Manifest.Name})
	}
	return out
}

type citeSource struct {
	m        *Manager
	id, name string
}

func (s citeSource) ID() string   { return s.id }
func (s citeSource) Name() string { return s.name }

// Call asks the plugin one question.
func (s citeSource) Call(ctx context.Context, env *command.Env, call any) (json.RawMessage, error) {
	rt, err := s.m.runtime(env, s.id)
	if err != nil {
		return nil, err
	}
	if !rt.Has("cite") {
		return nil, errors.New(s.name + " does not answer questions about sources.")
	}
	raw, err := rt.Call(ctx, "cite", call)
	if err != nil {
		var pe *Error
		if errors.As(err, &pe) && pe.Code == "not_found" {
			return nil, cite.ErrNotFound
		}
		return nil, err
	}
	if len(raw) > maxCiteReply {
		return nil, errors.New(s.name + " sent more than Glossa can take in one go.")
	}
	return raw, nil
}
