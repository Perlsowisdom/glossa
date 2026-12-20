package library

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/Perlsowisdom/glossa/internal/command"
)

type DuplicatesParams struct {
	FolderID string `json:"folder_id,omitempty" desc:"Only groups with a book that has a file in this library folder"`
	Limit    int    `json:"limit,omitempty" desc:"Most groups to return (default 50, at most 200)"`
	Offset   int    `json:"offset,omitempty" desc:"How many groups to skip, for paging"`
}

// DuplicateBook is one copy in a group, with what helps to choose which to keep.
type DuplicateBook struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Authors    []string `json:"authors"`
	Year       int      `json:"year,omitempty"`
	Formats    []string `json:"formats" desc:"File formats of the copy, such as epub or pdf"`
	Folders    []string `json:"folders" desc:"Names of the library folders holding its files"`
	SizeBytes  int64    `json:"size_bytes" desc:"Total size of its files"`
	AddedAt    int64    `json:"added_at" desc:"When it was added (Unix milliseconds)"`
	Highlights int      `json:"highlights"`
	Notes      int      `json:"notes"`
	Sessions   int      `json:"sessions" desc:"Reading sessions"`
	Collection int      `json:"collections" desc:"Collections it is in"`
}

type DuplicateGroup struct {
	Reason string          `json:"reason" enum:"same_file,same_book" desc:"same_file: exact copies of one file; same_book: same title and first author, but different files"`
	Books  []DuplicateBook `json:"books" desc:"The copies, the one most worth keeping first"`
}

type DuplicatesResult struct {
	Groups []DuplicateGroup `json:"groups"`
	Total  int              `json:"total" desc:"Groups found before paging"`
}

// NormaliseTitle reduces a title or a name to what decides whether two books are the same: lower case, no
// punctuation, no leading The/A/An, and no trailing note in brackets such as "(2nd ed.)" or "[EPUB]".
func NormaliseTitle(s string) string {
	t := strings.TrimSpace(s)
	for {
		c := trimBracketTail(t)
		if c == t {
			break
		}
		t = c
	}
	if flatten(t) == "" {
		t = s
	}
	w := strings.Fields(flatten(t))
	if len(w) > 1 && (w[0] == "the" || w[0] == "a" || w[0] == "an") {
		w = w[1:]
	}
	return strings.Join(w, " ")
}

func trimBracketTail(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range [][2]string{{"(", ")"}, {"[", "]"}} {
		if strings.HasSuffix(s, p[1]) {
			if i := strings.LastIndex(s, p[0]); i > 0 {
				return strings.TrimSpace(s[:i])
			}
		}
	}
	return s
}

func flatten(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\'' || r == '’' {
			return -1
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, s)
}

type dupCandidate struct{ id, title, author string }

// groupSameBook groups candidates with one normalised title and one normalised first author. Groups come back
// sorted by title, each with its members in input order; the order of input does not change which group a book is in.
func groupSameBook(cands []dupCandidate) [][]string {
	by := map[string][]string{}
	for _, c := range cands {
		t := NormaliseTitle(c.title)
		if t == "" {
			continue
		}
		k := t + "\x00" + strings.Join(strings.Fields(flatten(c.author)), " ")
		by[k] = append(by[k], c.id)
	}
	keys := make([]string, 0, len(by))
	for k, ids := range by {
		if len(ids) > 1 {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	out := make([][]string, len(keys))
	for i, k := range keys {
		out[i] = by[k]
	}
	return out
}

func duplicates(ctx context.Context, env *command.Env, p DuplicatesParams) (DuplicatesResult, error) {
	res := DuplicatesResult{Groups: []DuplicateGroup{}}
	if err := needStore(env); err != nil {
		return res, err
	}
	if p.Limit <= 0 {
		p.Limit = 50
	}
	p.Limit = min(p.Limit, 200)
	sameFile, used, err := sameFileGroups(ctx, env)
	if err != nil {
		return res, err
	}
	cands, err := candidates(ctx, env, used)
	if err != nil {
		return res, err
	}
	type group struct {
		reason string
		ids    []string
	}
	var all []group
	for _, ids := range sameFile {
		all = append(all, group{"same_file", ids})
	}
	for _, ids := range groupSameBook(cands) {
		all = append(all, group{"same_book", ids})
	}
	if p.FolderID != "" {
		inFolder, err := queryStrings(ctx, env.Store, `SELECT DISTINCT item_id FROM files WHERE folder_id = ? AND deleted_at IS NULL`, p.FolderID)
		if err != nil {
			return res, err
		}
		set := map[string]bool{}
		for _, id := range inFolder {
			set[id] = true
		}
		all = slices.DeleteFunc(all, func(g group) bool { return !slices.ContainsFunc(g.ids, func(id string) bool { return set[id] }) })
	}
	res.Total = len(all)
	if p.Offset >= len(all) {
		return res, nil
	}
	all = all[p.Offset:min(len(all), p.Offset+p.Limit)]
	var ids []string
	for _, g := range all {
		ids = append(ids, g.ids...)
	}
	details, err := duplicateDetails(ctx, env, ids)
	if err != nil {
		return res, err
	}
	for _, g := range all {
		books := make([]DuplicateBook, 0, len(g.ids))
		for _, id := range g.ids {
			books = append(books, details[id])
		}
		slices.SortStableFunc(books, func(a, b DuplicateBook) int {
			return cmp.Or(-cmp.Compare(a.Highlights+a.Notes+a.Sessions+a.Collection, b.Highlights+b.Notes+b.Sessions+b.Collection),
				cmp.Compare(a.AddedAt, b.AddedAt), cmp.Compare(a.ID, b.ID))
		})
		res.Groups = append(res.Groups, DuplicateGroup{Reason: g.reason, Books: books})
	}
	return res, nil
}

// sameFileGroups finds live books that have a file with the same SHA-256 as a file of another live book.
// A book lands in the first group it is met in.
func sameFileGroups(ctx context.Context, env *command.Env) ([][]string, map[string]bool, error) {
	rows, err := env.Store.Query(ctx, `SELECT f.sha256, f.item_id FROM files f JOIN items i ON i.id = f.item_id
		WHERE f.deleted_at IS NULL AND i.deleted_at IS NULL AND f.sha256 IN (
			SELECT f2.sha256 FROM files f2 JOIN items i2 ON i2.id = f2.item_id
			WHERE f2.deleted_at IS NULL AND i2.deleted_at IS NULL AND f2.sha256 <> ''
			GROUP BY f2.sha256 HAVING COUNT(DISTINCT f2.item_id) > 1)
		ORDER BY f.sha256, i.created_at, f.item_id`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	used := map[string]bool{}
	var out [][]string
	var cur []string
	last := ""
	flush := func() {
		if len(cur) > 1 {
			out = append(out, cur)
		}
		cur = nil
	}
	for rows.Next() {
		var sha, id string
		if err := rows.Scan(&sha, &id); err != nil {
			return nil, nil, err
		}
		if sha != last {
			flush()
			last = sha
		}
		if used[id] || slices.Contains(cur, id) {
			continue
		}
		cur = append(cur, id)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	flush()
	// A book met in an earlier group is dropped from later ones above only when seen in a flushed group.
	return markUsed(out, used), used, nil
}

// markUsed removes books already in an earlier group from later ones, drops groups left with one book and
// records the rest in used.
func markUsed(groups [][]string, used map[string]bool) [][]string {
	var out [][]string
	for _, g := range groups {
		g = slices.DeleteFunc(slices.Clone(g), func(id string) bool { return used[id] })
		if len(g) < 2 {
			continue
		}
		for _, id := range g {
			used[id] = true
		}
		out = append(out, g)
	}
	return out
}

// candidates lists live books not already in an exact-copy group, with their first author.
func candidates(ctx context.Context, env *command.Env, used map[string]bool) ([]dupCandidate, error) {
	rows, err := env.Store.Query(ctx, `SELECT i.id, i.title, COALESCE((SELECT pe.name FROM item_people ip JOIN people pe ON pe.id = ip.person_id
			WHERE ip.item_id = i.id AND ip.role = 'author' ORDER BY ip.position, pe.name LIMIT 1), '')
		FROM items i WHERE i.deleted_at IS NULL AND EXISTS (SELECT 1 FROM files f WHERE f.item_id = i.id AND f.deleted_at IS NULL)
		ORDER BY i.created_at, i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dupCandidate
	for rows.Next() {
		var c dupCandidate
		if err := rows.Scan(&c.id, &c.title, &c.author); err != nil {
			return nil, err
		}
		if !used[c.id] {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

func duplicateDetails(ctx context.Context, env *command.Env, ids []string) (map[string]DuplicateBook, error) {
	out := make(map[string]DuplicateBook, len(ids))
	for _, batch := range chunks(ids, batchSize) {
		marks, args := in(batch)
		rows, err := queryRows(ctx, env.Store, `SELECT id, title, year, created_at FROM items WHERE id IN (`+marks+`)`, args...)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			id := str(r["id"])
			out[id] = DuplicateBook{ID: id, Title: str(r["title"]), Year: int(num(r["year"])), AddedAt: num(r["created_at"]),
				Authors: []string{}, Formats: []string{}, Folders: []string{}}
		}
		authors, err := authorsOf(ctx, env.Store, batch)
		if err != nil {
			return nil, err
		}
		for id, a := range authors {
			b := out[id]
			b.Authors = a
			out[id] = b
		}
		files, err := queryRows(ctx, env.Store, `SELECT f.item_id, f.format, f.size_bytes, COALESCE(lf.label, '') AS folder
			FROM files f LEFT JOIN library_folders lf ON lf.id = f.folder_id
			WHERE f.deleted_at IS NULL AND f.item_id IN (`+marks+`) ORDER BY f.rel_path`, args...)
		if err != nil {
			return nil, err
		}
		for _, r := range files {
			b := out[str(r["item_id"])]
			b.SizeBytes += num(r["size_bytes"])
			if f := str(r["format"]); f != "" && !slices.Contains(b.Formats, f) {
				b.Formats = append(b.Formats, f)
			}
			if f := str(r["folder"]); f != "" && !slices.Contains(b.Folders, f) {
				b.Folders = append(b.Folders, f)
			}
			out[str(r["item_id"])] = b
		}
		counts := []struct {
			sql string
			set func(*DuplicateBook, int)
		}{
			{`SELECT a.item_id, COUNT(*) FROM highlights h JOIN anchors a ON a.id = h.anchor_id
				WHERE h.deleted_at IS NULL AND a.item_id IN (` + marks + `) GROUP BY a.item_id`, func(b *DuplicateBook, n int) { b.Highlights = n }},
			{`SELECT a.item_id, COUNT(*) FROM notes n JOIN anchors a ON a.id = n.anchor_id
				WHERE n.deleted_at IS NULL AND a.item_id IN (` + marks + `) GROUP BY a.item_id`, func(b *DuplicateBook, n int) { b.Notes = n }},
			{`SELECT item_id, COUNT(*) FROM reading_sessions WHERE item_id IN (` + marks + `) GROUP BY item_id`, func(b *DuplicateBook, n int) { b.Sessions = n }},
			{`SELECT ci.item_id, COUNT(*) FROM collection_items ci JOIN collections c ON c.id = ci.collection_id
				WHERE c.deleted_at IS NULL AND ci.item_id IN (` + marks + `) GROUP BY ci.item_id`, func(b *DuplicateBook, n int) { b.Collection = n }},
		}
		for _, c := range counts {
			rows, err := queryRows(ctx, env.Store, c.sql, args...)
			if err != nil {
				return nil, err
			}
			for _, r := range rows {
				var k string
				var n int64
				for _, v := range r {
					switch x := v.(type) {
					case string:
						k = x
					case int64:
						n = x
					}
				}
				b := out[k]
				c.set(&b, int(n))
				out[k] = b
			}
		}
	}
	return out, nil
}
