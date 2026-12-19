package repos

import (
	"bytes"
	"context"
	"sort"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/command"
)

// Register adds the catalogue commands, caching catalogues in dir and installing into lib.
func Register(r *command.Registry, dir string, lib *bible.Library, opts ...Option) *Service {
	s := New(dir, lib, opts...)
	r.Add(
		command.Define("bible.sources", "List the Bible catalogues (CrossWire SWORD repositories and eBible.org), "+
			"turn them on or off, and refresh them. They are off until turned on; refreshing downloads the catalogues.", false, s.sources),
		command.Define("bible.available", "List Bibles the catalogues offer, from the cached catalogues (works offline). "+
			"Marks installed, locked and unsupported items.", false, s.available),
		command.Define("bible.get", "Download and install a Bible from a catalogue. With preview, report its size and "+
			"licence without downloading the text.", false, s.getCmd),
		command.Define("bible.progress", "Show downloads and installs in progress, for progress bars.", false, s.progressCmd),
		command.Define("bible.updates", "List installed Bibles whose catalogue offers a newer version (from the cache).", false, s.updates),
	)
	return s
}

type SourcesParams struct {
	Enable  *bool    `json:"enable,omitempty" desc:"Turn the Bible catalogues on (true) or off (false)"`
	Refresh bool     `json:"refresh,omitempty" desc:"Download the repository list and the catalogues again"`
	Source  string   `json:"source,omitempty" desc:"Refresh only this source"`
	Order   []string `json:"order,omitempty" desc:"Source IDs, most preferred first. Where the same Bible is offered by more than one source, bible.available shows the most preferred one. Unknown IDs are refused; sources left out follow in the default order"`
}

type SourcesResult struct {
	Enabled bool     `json:"enabled" desc:"Whether the catalogues may use the network"`
	Sources []Source `json:"sources" desc:"The sources, most preferred first"`
	Order   []string `json:"order" desc:"The source IDs in that order"`
}

func (s *Service) sources(ctx context.Context, _ *command.Env, p SourcesParams) (SourcesResult, error) {
	if p.Enable != nil {
		if err := s.setEnabled(*p.Enable); err != nil {
			return SourcesResult{}, err
		}
	}
	if p.Order != nil {
		if err := s.setOrder(p.Order); err != nil {
			return SourcesResult{}, err
		}
	}
	if p.Refresh {
		if err := s.online(); err != nil {
			return SourcesResult{}, err
		}
		if err := s.refresh(ctx, p.Source); err != nil {
			return SourcesResult{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return SourcesResult{}, err
	}
	return SourcesResult{Enabled: st.Enabled, Sources: sortSources(st.Sources, st.Order),
		Order: append([]string{}, st.Order...)}, nil
}

// setOrder saves the user's source order. An ID that names no source is refused; sources left out
// follow in the default order.
func (s *Service) setOrder(order []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return err
	}
	for _, id := range order {
		if !hasSource(st.Sources, id) {
			return command.Errorf("bad_params", "no catalogue %q; the sources are listed by bible.sources", id)
		}
	}
	st.Order = order
	return s.save(st)
}

func (s *Service) setEnabled(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return err
	}
	st.Enabled = on
	return s.save(st)
}

// refresh downloads the master repository list (when refreshing everything) and the catalogues.
// A source that fails keeps its previous cache and records the error.
func (s *Service) refresh(ctx context.Context, only string) error {
	s.mu.Lock()
	st, err := s.load()
	if err != nil {
		s.mu.Unlock()
		return err
	}
	list := append([]Source{}, st.Sources...)
	s.mu.Unlock()

	if only == "" {
		if data, err := s.get(ctx, s.masterURL, maxCatalogue); err == nil {
			list = mergeSources(list, parseMasterList(bytes.NewReader(data)))
		} else if ctx.Err() != nil {
			return ctx.Err()
		}
	} else if !hasSource(list, only) {
		return command.Errorf("not_found", "no catalogue %q", only)
	}
	for i := range list {
		if only != "" && list[i].ID != only {
			continue
		}
		if list[i].Kind == KindData {
			list[i].Items, list[i].Error, list[i].Refreshed = len(s.dataItems(list[i])), "", s.now().UnixMilli()
			continue
		}
		data, err := s.get(ctx, s.catalogueURL(list[i]), maxCatalogue)
		if err == nil {
			list[i].Items, err = s.writeCache(list[i], data)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			list[i].Error = err.Error()
			continue
		}
		list[i].Error, list[i].Refreshed = "", s.now().UnixMilli()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	st, err = s.load()
	if err != nil {
		return err
	}
	st.Sources = list
	return s.save(st)
}

func hasSource(list []Source, id string) bool {
	for _, s := range list {
		if s.ID == id {
			return true
		}
	}
	return false
}

// mergeSources keeps known sources (and their refresh results) and adds new SWORD repositories
// from the master list. A repository that shares the URL of a known source is not added twice.
func mergeSources(known, master []Source) []Source {
	out := append([]Source{}, known...)
	for _, m := range master {
		dup := false
		for _, k := range known {
			if k.ID == m.ID || strings.TrimRight(k.URL, "/") == strings.TrimRight(m.URL, "/") {
				dup = true
			}
		}
		if !dup {
			out = append(out, m)
		}
	}
	return out
}

type AvailableParams struct {
	Language          string `json:"language,omitempty" desc:"BCP 47 language, e.g. en or de; matches regional variants too"`
	Kind              string `json:"kind,omitempty" enum:"bible,commentary,dictionary,book" desc:"Kind of text (default bible)"`
	Text              string `json:"text,omitempty" desc:"Words to find in the name, abbreviation, ID or description"`
	Licence           string `json:"licence,omitempty" enum:"public_domain,creative_commons,open_other,personal_purchase,own_work,unknown" desc:"Only items with this licence type"`
	LicenceKind       string `json:"licence_kind,omitempty" enum:"free,open,read,personal" desc:"Only items of this licence kind"`
	Source            string `json:"source,omitempty" desc:"Only items from this source"`
	Supported         bool   `json:"supported,omitempty" desc:"Only items Glossa can install"`
	IncludeDuplicates bool   `json:"include_duplicates,omitempty" desc:"List a Bible that more than one source offers once for each source, marking the copies from less preferred sources with duplicate_of. By default only the most preferred source's copy is listed (the order is set with bible.sources order)"`
	Limit             int    `json:"limit,omitempty" desc:"Most items to return (default 200)"`
	Offset            int    `json:"offset,omitempty" desc:"How many Bibles to skip, for paging"`
}

type Language struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type AvailableResult struct {
	Items     []Item     `json:"items"`
	Total     int        `json:"total" desc:"Matching items before limit and offset"`
	Hidden    int        `json:"duplicates_hidden" desc:"Matching items left out because a more preferred source offers the same Bible (with include_duplicates, how many are marked)"`
	Languages []Language `json:"languages" desc:"Languages of the items of this kind, for a language picker"`
	Enabled   bool       `json:"enabled" desc:"Whether the catalogues may use the network"`
	Cached    bool       `json:"cached" desc:"False when no catalogue has been downloaded yet"`
}

func (s *Service) available(_ context.Context, _ *command.Env, p AvailableParams) (AvailableResult, error) {
	all, on, cached, err := s.allItems()
	if err != nil {
		return AvailableResult{}, err
	}
	if p.Kind == "" {
		p.Kind = "bible"
	}
	if p.Limit <= 0 {
		p.Limit = 200
	}
	order, err := s.sourceOrder()
	if err != nil {
		return AvailableResult{}, err
	}
	out := AvailableResult{Items: []Item{}, Languages: []Language{}, Enabled: on, Cached: cached}
	text := strings.ToLower(strings.TrimSpace(p.Text))
	// Only items of the right kind that can be installed (when asked) compete as duplicates.
	var cands []Item
	for _, it := range all {
		if it.Kind == p.Kind && (p.Source == "" || it.Source == p.Source) && (!p.Supported || it.Supported) {
			cands = append(cands, it)
		}
	}
	// Naming one source asks for everything it has, so nothing is hidden then.
	hide := func(items []Item) map[int]ItemRef {
		if p.Source != "" {
			return nil
		}
		return markDuplicates(items, order)
	}
	langs := map[string]*Language{}
	dups := hide(cands)
	for i, it := range cands {
		if _, d := dups[i]; d && !p.IncludeDuplicates {
			continue
		}
		base := baseLang(it.Language)
		if l := langs[base]; l != nil {
			l.Count++
		} else {
			langs[base] = &Language{Code: base, Name: baseName(it), Count: 1}
		}
	}
	var matched []Item
	for _, it := range cands {
		if p.Language != "" && baseLang(p.Language) != baseLang(it.Language) {
			continue
		}
		if p.LicenceKind != "" && string(it.Licence.Kind()) != p.LicenceKind {
			continue
		}
		if p.Licence != "" && string(it.Licence.Type) != p.Licence {
			continue
		}
		if text != "" && !strings.Contains(strings.ToLower(it.Name+" "+it.Abbreviation+" "+it.ID+" "+it.About), text) {
			continue
		}
		it.LicenceKind = it.Licence.WorkInfo()
		matched = append(matched, it)
	}
	dups = hide(matched)
	for i, it := range matched {
		if ref, d := dups[i]; d {
			out.Hidden++
			if !p.IncludeDuplicates {
				continue
			}
			it.DuplicateOf = &ref
		}
		out.Total++
		if out.Total > p.Offset && len(out.Items) < p.Limit {
			out.Items = append(out.Items, it)
		}
	}
	for _, l := range langs {
		out.Languages = append(out.Languages, *l)
	}
	sort.Slice(out.Languages, func(i, j int) bool { return out.Languages[i].Name < out.Languages[j].Name })
	return out, nil
}

func baseLang(tag string) string {
	b, _, _ := strings.Cut(strings.ToLower(tag), "-")
	return b
}

func baseName(it Item) string {
	if b, _, _ := strings.Cut(it.LanguageName, " ("); b != "" {
		return b
	}
	return it.LanguageName
}

// sourceOrder returns the source IDs, most preferred first.
func (s *Service) sourceOrder() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return nil, err
	}
	return append([]string{}, st.Order...), nil
}

// allItems returns every cached item, marked against the installed modules.
func (s *Service) allItems() ([]Item, bool, bool, error) {
	s.mu.Lock()
	st, err := s.load()
	var srcs []Source
	on := false
	if err == nil {
		srcs, on = append([]Source{}, st.Sources...), st.Enabled
	}
	s.mu.Unlock()
	if err != nil {
		return nil, false, false, err
	}
	installed, err := s.lib.List()
	if err != nil {
		return nil, false, false, err
	}
	bySource := map[string]bible.Meta{}
	for _, m := range installed {
		if m.Source != "" {
			bySource[m.Source] = m
		}
	}
	var all []Item
	cached := false
	for _, src := range srcs {
		if src.Kind == KindData && !on {
			continue // listed once the catalogues are on
		}
		items, err := s.items(src)
		if err != nil {
			continue // an unreadable cache is refreshed by bible.sources
		}
		cached = cached || (items != nil && src.Kind != KindData)
		for _, it := range items {
			if m, ok := bySource[it.Origin]; ok {
				it.Installed, it.Module, it.Update = true, m.ID, newer(it.Version, m.Version)
			}
			all = append(all, it)
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].LanguageName != all[j].LanguageName {
			return all[i].LanguageName < all[j].LanguageName
		}
		return strings.ToLower(all[i].Name) < strings.ToLower(all[j].Name)
	})
	return all, on, cached, nil
}

func (s *Service) find(source, id string) (Item, error) {
	all, _, _, err := s.allItems()
	if err != nil {
		return Item{}, err
	}
	for _, it := range all {
		if it.Source == source && it.ID == id {
			return it, nil
		}
	}
	return Item{}, command.Errorf("not_found", "catalogue %q has no item %q; refresh it with bible.sources", source, id)
}

type Update struct {
	Module           string `json:"module"`
	Name             string `json:"name"`
	InstalledVersion string `json:"installed_version"`
	Version          string `json:"version" desc:"The version the catalogue offers"`
	Source           string `json:"source"`
	Item             string `json:"item" desc:"Pass source and item to bible.get with replace to update"`
}

func (s *Service) updates(context.Context, *command.Env, struct{}) ([]Update, error) {
	all, _, _, err := s.allItems()
	if err != nil {
		return nil, err
	}
	installed, err := s.lib.List()
	if err != nil {
		return nil, err
	}
	version := map[string]string{}
	for _, m := range installed {
		version[m.ID] = m.Version
	}
	out := []Update{}
	for _, it := range all {
		if it.Update {
			out = append(out, Update{Module: it.Module, Name: it.Name, InstalledVersion: version[it.Module],
				Version: it.Version, Source: it.Source, Item: it.ID})
		}
	}
	return out, nil
}
