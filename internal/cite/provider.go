package cite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/connect/csljson"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// A source can come from a plugin that asked for the cite permission (ADR 0017, T55a addendum). The plugin only
// answers questions: it lists and searches its sources, names its collections, and gives one source as CSL-JSON. The
// core keeps everything else: the engine, the styles, the kept copies in cite_items, the picker and the [@prefix:key]
// syntax. A source's prefix is the plugin's id. Every item a plugin returns goes through csljson.Sanitize before it is
// kept or drawn, and a plugin has no way to write to cite_items.

// CorePrefixes are the prefixes the core uses for its own sources. No plugin may use one as its id.
var CorePrefixes = []string{"lib", "bible", "manual"}

// ReservedPrefix says whether a plugin id would clash with a prefix of the core.
func ReservedPrefix(id string) bool {
	for _, p := range CorePrefixes {
		if p == id {
			return true
		}
	}
	return false
}

// CanOffer says whether a plugin with this id may offer sources: it is not one of the core's prefixes, and Glossa's writing format
// reads citations with its prefix (see SourcePrefixes).
func CanOffer(id string) bool {
	if ReservedPrefix(id) {
		return false
	}
	for _, p := range SourcePrefixes {
		if p == id {
			return true
		}
	}
	return false
}

// Provider is a plugin that offers sources. The plugin host supplies them (see SetProviders).
type Provider interface {
	// ID is the plugin's id, and the prefix of its sources.
	ID() string
	// Name is what the person sees ("Zotero").
	Name() string
	// Call asks the plugin one question (see the cite handler in docs/glossa.d.ts) and returns its answer as JSON. An
	// error's text is a sentence for the person; ErrNotFound (or an error that wraps it) says the source is not there.
	Call(ctx context.Context, env *command.Env, call any) (json.RawMessage, error)
}

// ErrNotFound is what a Provider returns when the source asked for is not there.
var ErrNotFound = errors.New("there is no such source")

// Providers lists the providers that are on now.
type Providers func(ctx context.Context, env *command.Env) []Provider

var (
	provMu sync.Mutex
	provs  = map[*command.Registry]Providers{}
)

// SetProviders says where a registry's citation code finds the plugins that offer sources. The plugin host calls it
// when it is registered, whichever order the packages register in.
func SetProviders(r *command.Registry, p Providers) {
	provMu.Lock()
	provs[r] = p
	provMu.Unlock()
	r.OnClose(func() {
		provMu.Lock()
		delete(provs, r)
		provMu.Unlock()
	})
}

func (r *Resolver) providers(ctx context.Context, env *command.Env) []Provider {
	provMu.Lock()
	p := provs[r.reg]
	provMu.Unlock()
	if p == nil {
		return nil
	}
	var out []Provider
	for _, x := range p(ctx, env) {
		if CanOffer(x.ID()) {
			out = append(out, x)
		}
	}
	return out
}

func (r *Resolver) provider(ctx context.Context, env *command.Env, prefix string) Provider {
	for _, p := range r.providers(ctx, env) {
		if p.ID() == prefix {
			return p
		}
	}
	return nil
}

// callTime is how long the picker waits for a plugin to answer.
const callTime = 25 * time.Second

// The questions a plugin is asked (the cite handler of glossa.d.ts).
type (
	itemsCall struct {
		Op         string `json:"op"`
		Query      string `json:"query,omitempty"`
		Collection string `json:"collection,omitempty"`
		Start      int    `json:"start,omitempty"`
		Limit      int    `json:"limit"`
	}
	itemCall struct {
		Op  string `json:"op"`
		Key string `json:"key"`
	}
	changedCall struct {
		Op    string   `json:"op"`
		Keys  []string `json:"keys"`
		Since int      `json:"since,omitempty"`
	}
	collectionsCall struct {
		Op string `json:"op"`
	}
)

// wireItem is an item as a plugin answers.
type wireItem struct {
	Key string          `json:"key"`
	CSL json.RawMessage `json:"csl"`
}

// Entry is one source of a plugin, after its CSL-JSON has been checked.
type Entry struct {
	Key  string
	Item csljson.Item
}

var sourceKeyRe = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9_.-]{0,62}[A-Za-z0-9_])?$`)

// check turns what a plugin said about one source into an Entry whose id is "<prefix>:<key>", or says why it cannot.
func check(prefix string, w wireItem) (Entry, error) {
	if !sourceKeyRe.MatchString(w.Key) {
		return Entry{}, fmt.Errorf("it sent a source with a key Glossa cannot use")
	}
	it, err := csljson.Sanitize(w.CSL)
	if err != nil {
		return Entry{}, err
	}
	it.ID = prefix + ":" + w.Key
	it.Title = strings.TrimSpace(it.Title)
	return Entry{Key: w.Key, Item: it}, nil
}

func decode(raw json.RawMessage, out any) error {
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("it answered in a way Glossa could not read")
	}
	return nil
}

func (r *Resolver) ask(ctx context.Context, env *command.Env, p Provider, call any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, callTime)
	defer cancel()
	return p.Call(ctx, env, call)
}

// ItemsPage is one page of a plugin's sources.
type ItemsPage struct {
	Entries   []Entry
	Total     int // -1 when the plugin did not say
	NextStart int // 0 on the last page
	Version   int
	Via       string
}

// maxPage is the most sources one answer may carry.
const maxPage = 100

// listItems asks a plugin for a page of its sources, or those that match words in the query.
func (r *Resolver) listItems(ctx context.Context, env *command.Env, p Provider, query, collection string, start, limit int) (ItemsPage, error) {
	raw, err := r.ask(ctx, env, p, itemsCall{Op: "items", Query: query, Collection: collection, Start: start, Limit: limit})
	if err != nil {
		return ItemsPage{}, err
	}
	var rep struct {
		Items     []wireItem `json:"items"`
		Total     *int       `json:"total"`
		NextStart int        `json:"nextStart"`
		Version   int        `json:"version"`
		Via       string     `json:"via"`
	}
	if err := decode(raw, &rep); err != nil {
		return ItemsPage{}, err
	}
	page := ItemsPage{Total: -1, NextStart: rep.NextStart, Version: rep.Version, Via: oneLine(rep.Via, 80)}
	if rep.Total != nil {
		page.Total = *rep.Total
	}
	for i, w := range rep.Items {
		if i >= maxPage {
			break
		}
		if e, err := check(p.ID(), w); err == nil {
			page.Entries = append(page.Entries, e) // an item that fails the check is left out; the rest are fine
		}
	}
	return page, nil
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// fetchItem asks a plugin for one source.
func (r *Resolver) fetchItem(ctx context.Context, env *command.Env, p Provider, key string) (Entry, int, error) {
	raw, err := r.ask(ctx, env, p, itemCall{Op: "item", Key: key})
	if err != nil {
		return Entry{}, 0, err
	}
	var rep struct {
		CSL     json.RawMessage `json:"csl"`
		Version int             `json:"version"`
	}
	if err := decode(raw, &rep); err != nil {
		return Entry{}, 0, err
	}
	e, err := check(p.ID(), wireItem{Key: key, CSL: rep.CSL})
	return e, rep.Version, err
}

// Kept copies -----------------------------------------------------------------------------------

type keptCopy struct {
	Key     string
	Item    csljson.Item
	Version int
}

// keptVersions lists the kept copies of one source of items (a plugin's prefix), with the library version each was
// taken at.
func keptVersions(ctx context.Context, env *command.Env, prefix string) ([]keptCopy, error) {
	if env == nil || env.Store == nil {
		return nil, nil
	}
	rows, err := env.Store.Query(ctx, `SELECT item_key, csl_json, library_version FROM cite_items WHERE connection = ? ORDER BY title COLLATE NOCASE, item_key`, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []keptCopy
	for rows.Next() {
		var k keptCopy
		var raw string
		var ver sql.NullInt64
		if err := rows.Scan(&k.Key, &raw, &ver); err != nil {
			return nil, err
		}
		k.Version = int(ver.Int64)
		if json.Unmarshal([]byte(raw), &k.Item) != nil {
			continue
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func hasKept(ctx context.Context, env *command.Env, id string) bool {
	if env == nil || env.Store == nil {
		return false
	}
	var n int
	return env.Store.QueryRow(ctx, `SELECT COUNT(*) FROM cite_items WHERE id = ?`, id).Scan(&n) == nil && n > 0
}

// keepCopy keeps a copy of a source in cite_items and reports whether the kept copy changed. Only the core writes here,
// and only an item that has been through csljson.Sanitize.
func keepCopy(ctx context.Context, env *command.Env, prefix string, e Entry, version int) (bool, error) {
	if env == nil || env.Store == nil {
		return false, command.Errorf("unavailable", "keeping a copy needs an open library")
	}
	raw, err := json.Marshal(e.Item)
	if err != nil {
		return false, err
	}
	id := prefix + ":" + e.Key
	changed := false
	err = env.Store.Write(ctx, "cite.keep", func(tx *store.Tx) error {
		k := store.Row{"id": id}
		row, err := tx.Get("cite_items", k)
		if errors.Is(err, store.ErrNotFound) {
			changed = true
			return tx.Create("cite_items", store.Row{"id": id, "connection": prefix, "item_key": e.Key,
				"csl_json": string(raw), "title": e.Item.Title, "library_version": version, "cached_at": time.Now().UnixMilli()})
		} else if err != nil {
			return err
		}
		changed = row["csl_json"] != string(raw)
		fields := store.Row{"library_version": version}
		if changed {
			fields["csl_json"], fields["title"], fields["cached_at"] = string(raw), e.Item.Title, time.Now().UnixMilli()
		}
		return tx.Update("cite_items", k, fields)
	})
	return changed, err
}

// Refresh ----------------------------------------------------------------------------------------

// RefreshResult says what a refresh did.
type RefreshResult struct {
	Kept      int    `json:"kept" desc:"Copies kept before"`
	Updated   int    `json:"updated" desc:"Copies replaced because the source changed where it comes from"`
	Unchanged int    `json:"unchanged" desc:"Copies that had not changed"`
	Missing   int    `json:"missing" desc:"Copies whose source is gone from where it came from; they are kept"`
	Via       string `json:"via,omitempty"`
}

const refreshBatch = 50

// Refresh updates the kept copies of every source that is on now, asking each plugin only whether its library
// changed since the copies were taken.
func (r *Resolver) Refresh(ctx context.Context, env *command.Env) (RefreshResult, error) {
	ps := r.providers(ctx, env)
	if len(ps) == 0 {
		return RefreshResult{}, command.Errorf("off", "Nothing that offers sources is turned on. Turn one on in Settings → Plugins first.")
	}
	var res RefreshResult
	for _, p := range ps {
		if err := r.refreshOne(ctx, env, p, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

func (r *Resolver) refreshOne(ctx context.Context, env *command.Env, p Provider, res *RefreshResult) error {
	items, err := keptVersions(ctx, env, p.ID())
	if err != nil {
		return err
	}
	res.Kept += len(items)
	for start := 0; start < len(items); start += refreshBatch {
		batch := items[start:min(start+refreshBatch, len(items))]
		keys, since := make([]string, len(batch)), batch[0].Version
		for i, c := range batch {
			keys[i] = c.Key
			since = min(since, c.Version)
		}
		raw, err := r.ask(ctx, env, p, changedCall{Op: "changed", Keys: keys, Since: since})
		if err != nil {
			return failure(p, err)
		}
		var rep struct {
			NotModified bool       `json:"notModified"`
			Version     int        `json:"version"`
			Items       []wireItem `json:"items"`
			Via         string     `json:"via"`
		}
		if err := decode(raw, &rep); err != nil {
			return failure(p, err)
		}
		res.Via = oneLine(rep.Via, 80)
		if rep.NotModified {
			res.Unchanged += len(batch)
			continue
		}
		have := map[string]bool{}
		for _, w := range rep.Items {
			e, err := check(p.ID(), w)
			if err != nil {
				continue
			}
			have[e.Key] = true
			changed, err := keepCopy(ctx, env, p.ID(), e, rep.Version)
			if err != nil {
				return err
			}
			if changed {
				res.Updated++
			} else {
				res.Unchanged++
			}
		}
		for _, c := range batch {
			if !have[c.Key] {
				res.Missing++
			}
		}
	}
	return nil
}

// failure words a plugin's failure as a command error.
func failure(p Provider, err error) error {
	var ce *command.Error
	switch {
	case errors.As(err, &ce):
		return err
	case errors.Is(err, ErrNotFound):
		return command.Errorf("not_found", "%s has no such source.", p.Name())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	}
	return command.Errorf("unavailable", "%s", err.Error())
}
