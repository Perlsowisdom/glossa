package library

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/licence"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// suggest is the licence an item gets when the user has not chosen one: the one its own rights
// statement names, or a personal copy.
func suggest(rights string) licence.Licence { return licence.Detect(rights) }

type SetLicenceParams struct {
	ItemIDs      []string       `json:"item_ids,omitempty" desc:"Items to set; or use pending"`
	Pending      bool           `json:"pending,omitempty" desc:"Apply to every item with no licence decided yet"`
	FolderID     string         `json:"folder_id,omitempty" desc:"With pending, only items in this library folder"`
	UseSuggested bool           `json:"use_suggested,omitempty" desc:"Give each item the licence suggested by its own metadata instead of type"`
	Type         string         `json:"type,omitempty" enum:"public_domain,creative_commons,open_other,personal_purchase,own_work,unknown" desc:"The kind of licence, such as public_domain"`
	SPDX         string         `json:"spdx,omitempty" desc:"SPDX or Creative Commons ID, e.g. CC-BY-SA-4.0"`
	RightsHolder string         `json:"rights_holder,omitempty" desc:"Who holds the rights"`
	URL          string         `json:"url,omitempty" desc:"Where the licence terms are"`
	Attribution  string         `json:"attribution,omitempty" desc:"The credit line to show"`
	PrintLimit   *licence.Limit `json:"print_limit,omitempty" desc:"Most of the item one print may include; omit for the type's default"`
	ExportLimit  *licence.Limit `json:"export_limit,omitempty" desc:"How much may be exported"`
	NoLimits     bool           `json:"no_limits,omitempty" desc:"Remove print and export limits"`
	Commercial   *bool          `json:"commercial_allowed,omitempty" desc:"True if commercial use is allowed"`
	Share        *bool          `json:"share_allowed,omitempty" desc:"True if it may be shared"`
	Store        *bool          `json:"store_allowed,omitempty" desc:"True if a copy may be kept"`
	AIUse        string         `json:"ai_use,omitempty" enum:"allowed,local,none" desc:"May the text go to an AI model: allowed, local (only a model on this computer) or none. Alone, it changes only this rule"`
	AICapPercent float64        `json:"ai_cap_percent,omitempty" desc:"The most of the work, in percent, that may go to online AI models in ai_cap_days (default 5). Alone, it changes only the cap"`
	AICapDays    int            `json:"ai_cap_days,omitempty" desc:"The days the cap is counted over (default 30)"`
	AIPermission bool           `json:"ai_permission,omitempty" desc:"With ai_use that sends more than the licence's rule now does, or a looser cap: the person confirms they have permission from the rights holder. Recorded with the date. Not needed for their own work"`
}

type SetLicenceResult struct {
	Updated int `json:"updated" desc:"Items whose licence was recorded"`
}

func setLicence(ctx context.Context, env *command.Env, p SetLicenceParams) (SetLicenceResult, error) {
	if (len(p.ItemIDs) > 0) == p.Pending {
		return SetLicenceResult{}, command.Errorf("bad_params", "give either item_ids or pending")
	}
	aiOnly := p.Type == "" && !p.UseSuggested && (p.AIUse != "" || p.AICapPercent != 0 || p.AICapDays != 0)
	if (p.Type != "") == p.UseSuggested && !aiOnly {
		return SetLicenceResult{}, command.Errorf("bad_params", "give either type or use_suggested (or only ai_use or an AI cap)")
	}
	if p.AIUse != "" && !licence.AIUse(p.AIUse).Valid() {
		return SetLicenceResult{}, command.Errorf("bad_params", "ai_use must be allowed, local or none")
	}
	var base licence.Licence
	if p.Type != "" {
		var err error
		if base, err = licence.Defaults(licence.Type(p.Type), p.SPDX); err != nil {
			return SetLicenceResult{}, command.Errorf("bad_params", "%v", err)
		}
	}
	ids, err := licenceTargets(ctx, env.Store, p)
	if err != nil {
		return SetLicenceResult{}, err
	}
	var res SetLicenceResult
	for _, batch := range chunks(ids, batchSize) {
		existing, err := licenceIDs(ctx, env.Store, batch)
		if err != nil {
			return res, err
		}
		held, err := licencesOf(ctx, env.Store, batch)
		if err != nil {
			return res, err
		}
		rights := map[string]string{}
		if p.UseSuggested {
			if rights, err = rightsOf(ctx, env.Store, batch); err != nil {
				return res, err
			}
		}
		err = env.Store.Write(ctx, "library.set_licence", func(tx *store.Tx) error {
			for _, id := range batch {
				l := base
				cur, have := held[id]
				switch {
				case p.UseSuggested:
					l = suggest(rights[id])
				case aiOnly:
					l = cur
					if !have {
						l = licence.Default()
					}
				default: // another type keeps what the item's record says about AI
					l.AIUse, l.AIWords, l.AIConfirmed = cur.AIUse, cur.AIWords, cur.AIConfirmed
					l.AICapPercent, l.AICapDays, l.AICapConfirmed = cur.AICapPercent, cur.AICapDays, cur.AICapConfirmed
				}
				if !aiOnly { // a change of the AI rule alone does not confirm the rest of the licence
					l = p.apply(l)
				}
				if p.AIUse != "" {
					var err error
					if l, err = l.WithAI(licence.AIUse(p.AIUse), p.AIPermission, time.Now().Format("2006-01-02")); err != nil {
						return command.Errorf("bad_params", "%v", err)
					}
				}
				if p.AICapPercent != 0 || p.AICapDays != 0 {
					var err error
					if l, err = l.WithAICap(p.AICapPercent, p.AICapDays, p.AIPermission, time.Now().Format("2006-01-02")); err != nil {
						return command.Errorf("bad_params", "%v", err)
					}
				}
				if err := putLicence(tx, id, existing[id], l); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return res, err
		}
		res.Updated += len(batch)
	}
	return res, nil
}

func (p SetLicenceParams) apply(l licence.Licence) licence.Licence {
	set := func(dst *string, v string) {
		if v != "" {
			*dst = v
		}
	}
	set(&l.RightsHolder, p.RightsHolder)
	set(&l.URL, p.URL)
	set(&l.Attribution, p.Attribution)
	if p.UseSuggested {
		set(&l.SPDX, p.SPDX)
	}
	if p.NoLimits {
		l.Print, l.Export = nil, nil
	}
	if p.PrintLimit != nil {
		l.Print = p.PrintLimit
	}
	if p.ExportLimit != nil {
		l.Export = p.ExportLimit
	}
	for dst, v := range map[*bool]*bool{&l.Commercial: p.Commercial, &l.Share: p.Share, &l.Store: p.Store} {
		if v != nil {
			*dst = *v
		}
	}
	l.Confirmed, l.Origin = true, licence.ByUser
	return l
}

func licenceTargets(ctx context.Context, s *store.Store, p SetLicenceParams) ([]string, error) {
	if p.Pending {
		q := `SELECT i.id FROM items i WHERE i.deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM licences l WHERE l.item_id = i.id)`
		args := []any{}
		if p.FolderID != "" {
			q += ` AND EXISTS (SELECT 1 FROM files f WHERE f.item_id = i.id AND f.folder_id = ? AND f.deleted_at IS NULL)`
			args = append(args, p.FolderID)
		}
		return queryStrings(ctx, s, q+` ORDER BY i.id`, args...)
	}
	want := map[string]bool{}
	for _, id := range p.ItemIDs {
		want[id] = true
	}
	var ids []string
	for _, batch := range chunks(p.ItemIDs, batchSize) {
		marks, args := in(batch)
		found, err := queryStrings(ctx, s, `SELECT id FROM items WHERE deleted_at IS NULL AND id IN (`+marks+`)`, args...)
		if err != nil {
			return nil, err
		}
		for _, id := range found {
			if want[id] {
				ids = append(ids, id)
				delete(want, id)
			}
		}
	}
	for id := range want {
		return nil, command.Errorf("not_found", "no item %s", id)
	}
	return ids, nil
}

// licenceIDs maps item IDs to the IDs of their existing licence rows.
func licenceIDs(ctx context.Context, s *store.Store, items []string) (map[string]string, error) {
	return pairs(ctx, s, `SELECT item_id, id FROM licences WHERE item_id IN (%s)`, items)
}

// licencesOf reads the licences recorded for items, by item ID.
func licencesOf(ctx context.Context, s *store.Store, items []string) (map[string]licence.Licence, error) {
	out := map[string]licence.Licence{}
	if len(items) == 0 {
		return out, nil
	}
	marks, args := in(items)
	rows, err := queryRows(ctx, s, `SELECT * FROM licences WHERE item_id IN (`+marks+`)`, args...)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[str(r["item_id"])] = licenceFromRow(r)
	}
	return out, nil
}

func rightsOf(ctx context.Context, s *store.Store, items []string) (map[string]string, error) {
	return pairs(ctx, s, `SELECT item_id, value FROM item_facets WHERE facet = 'rights' AND item_id IN (%s)`, items)
}

// pairs runs a two-column query whose %s is replaced by placeholders for ids.
func pairs(ctx context.Context, s *store.Store, q string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	marks, args := in(ids)
	rows, err := s.Query(ctx, strings.Replace(q, "%s", marks, 1), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func limitJSON(l *licence.Limit) any {
	if l == nil {
		return nil
	}
	b, _ := json.Marshal(l)
	return string(b)
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func putLicence(tx *store.Tx, itemID, licenceID string, l licence.Licence) error {
	row := store.Row{"type": string(l.Type), "spdx_or_cc": nullable(l.SPDX), "rights_holder": nullable(l.RightsHolder),
		"licence_url": nullable(l.URL), "attribution_text": nullable(l.Attribution),
		"print_limit": limitJSON(l.Print), "export_limit": limitJSON(l.Export),
		"commercial_allowed": boolInt(l.Commercial), "share_allowed": boolInt(l.Share),
		"store_allowed": boolInt(l.Store), "confirmed_by_user": boolInt(l.Confirmed), "origin": origin(l),
		"ai_use": nullable(string(l.AIUse)), "ai_words": nullable(l.AIWords), "ai_confirmed": nullable(l.AIConfirmed),
		"ai_cap_percent": nullFloat(l.AICapPercent), "ai_cap_days": nullInt(l.AICapDays), "ai_cap_confirmed": nullable(l.AICapConfirmed),
		"updated_at": now()}
	if licenceID != "" {
		return tx.Update("licences", store.ByID(licenceID), row)
	}
	row["id"], row["item_id"] = store.NewID(), itemID
	return tx.Create("licences", row)
}

func licenceFromRow(r store.Row) licence.Licence {
	l := licence.Licence{Type: licence.Type(str(r["type"])), SPDX: str(r["spdx_or_cc"]),
		RightsHolder: str(r["rights_holder"]), URL: str(r["licence_url"]), Attribution: str(r["attribution_text"]),
		Commercial: num(r["commercial_allowed"]) == 1, Share: num(r["share_allowed"]) == 1,
		Store: num(r["store_allowed"]) == 1, Confirmed: num(r["confirmed_by_user"]) == 1, Origin: str(r["origin"]),
		AIUse: licence.AIUse(str(r["ai_use"])), AIWords: str(r["ai_words"]), AIConfirmed: str(r["ai_confirmed"]),
		AICapPercent: floatOf(r["ai_cap_percent"]), AICapDays: int(num(r["ai_cap_days"])), AICapConfirmed: str(r["ai_cap_confirmed"])}
	for dst, col := range map[**licence.Limit]string{&l.Print: "print_limit", &l.Export: "export_limit"} {
		if s := str(r[col]); s != "" {
			var lim licence.Limit
			if json.Unmarshal([]byte(s), &lim) == nil {
				*dst = &lim
			}
		}
	}
	return l
}

func origin(l licence.Licence) string {
	if l.Origin == "" {
		return licence.ByUser
	}
	return l.Origin
}

// fillDefaults gives every item in a folder that has no licence row the licence its own details
// name, or a personal copy. Licences already recorded, above all the user's, are left alone.
func fillDefaults(ctx context.Context, s *store.Store, cmd, folderID string) (int, error) {
	ids, err := licenceTargets(ctx, s, SetLicenceParams{Pending: true, FolderID: folderID})
	if err != nil {
		return 0, err
	}
	for _, batch := range chunks(ids, batchSize) {
		rights, err := rightsOf(ctx, s, batch)
		if err != nil {
			return 0, err
		}
		err = s.Write(ctx, cmd, func(tx *store.Tx) error {
			for _, id := range batch {
				if err := putLicence(tx, id, "", suggest(rights[id])); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

func nullFloat(f float64) any {
	if f == 0 {
		return nil
	}
	return f
}

func floatOf(v any) float64 {
	f, _ := v.(float64)
	return f
}
