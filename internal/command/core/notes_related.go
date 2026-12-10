package core

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"sync"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// note.related: the notes connected to one note or sermon (T71, the right sidebar's notes panel). A note's links are
// Markdown links in its text (#notes/note/ID, #sermons/ID); there is no link table. So the notes it links to are found
// from its own text and fetched by id, and the notes that link to it with one text search, which is remembered until the
// next change to the library (the changes table's newest clock), so showing the same note's panel again reads no note text.
// Notes sharing a tag come from the tag index.

type NoteRelatedParams struct {
	ID    string `json:"id" required:"true" desc:"A note's or a sermon's id"`
	Limit int    `json:"limit,omitempty" desc:"Most notes in each group (default 30)"`
}

type NoteRelated struct {
	LinksTo    []Note `json:"links_to" desc:"Notes its text links to"`
	LinkedFrom []Note `json:"linked_from" desc:"Notes whose text links to it"`
	SameTags   []Note `json:"same_tags" desc:"Other notes sharing a tag with it (a sermon has none)"`
}

var noteLinkRE = regexp.MustCompile(`#notes/note/([0-9A-Za-z]{10,40})`)

// backlinks remembers, for the newest change seen, which notes link to which.
var backlinks = struct {
	mu   sync.Mutex
	gen  string
	from map[string][]string
}{}

func noteRelated(ctx context.Context, env *command.Env, p NoteRelatedParams) (NoteRelated, error) {
	if err := needStore(env); err != nil {
		return NoteRelated{}, err
	}
	if p.Limit <= 0 {
		p.Limit = 30
	}
	out := NoteRelated{LinksTo: []Note{}, LinkedFrom: []Note{}, SameTags: []Note{}}
	var body string
	needle := "#notes/note/" + p.ID
	isNote := true
	err := env.Store.QueryRow(ctx, `SELECT body_md FROM notes WHERE id = ? AND deleted_at IS NULL`, p.ID).Scan(&body)
	if err == sql.ErrNoRows {
		isNote, needle = false, "#sermons/"+p.ID
		err = env.Store.QueryRow(ctx, `SELECT body_md FROM documents WHERE id = ? AND deleted_at IS NULL`, p.ID).Scan(&body)
		if err == sql.ErrNoRows {
			return out, command.Errorf("not_found", "no note or sermon %s", p.ID)
		}
	}
	if err != nil {
		return out, err
	}

	var to []string
	seen := map[string]bool{p.ID: true}
	for _, m := range noteLinkRE.FindAllStringSubmatch(body, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			to = append(to, m[1])
		}
	}
	if out.LinksTo, err = notesByID(ctx, env, to, p.Limit); err != nil {
		return out, err
	}
	from, err := linkedFrom(ctx, env, p.ID, needle)
	if err != nil {
		return out, err
	}
	if out.LinkedFrom, err = notesByID(ctx, env, from, p.Limit); err != nil {
		return out, err
	}
	if !isNote {
		return out, nil
	}
	rows, err := env.Store.Query(ctx, `SELECT DISTINCT o.note_id FROM note_tags t JOIN note_tags o ON o.tag = t.tag WHERE t.note_id = ? AND o.note_id <> ?`, p.ID, p.ID)
	if err != nil {
		return out, err
	}
	var same []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return out, err
		}
		if !seen[id] && !contains(from, id) {
			same = append(same, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return out, err
	}
	rows.Close()
	out.SameTags, err = notesByID(ctx, env, same, p.Limit)
	return out, err
}

func contains(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// linkedFrom lists the notes whose text holds needle, from the memory when nothing has changed since it was made.
func linkedFrom(ctx context.Context, env *command.Env, id, needle string) ([]string, error) {
	var gen sql.NullString
	if err := env.Store.QueryRow(ctx, `SELECT MAX(hlc) FROM changes`).Scan(&gen); err != nil {
		return nil, err
	}
	backlinks.mu.Lock()
	if backlinks.gen != gen.String || backlinks.from == nil {
		backlinks.gen, backlinks.from = gen.String, map[string][]string{}
	}
	if ids, ok := backlinks.from[id]; ok {
		backlinks.mu.Unlock()
		return ids, nil
	}
	backlinks.mu.Unlock()
	rows, err := env.Store.Query(ctx, `SELECT id FROM notes WHERE deleted_at IS NULL AND id <> ? AND body_md LIKE ? ESCAPE '\' ORDER BY updated_at DESC`, id, "%"+likeEscape(needle)+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var x string
		if err := rows.Scan(&x); err != nil {
			return nil, err
		}
		ids = append(ids, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	backlinks.mu.Lock()
	if backlinks.gen == gen.String {
		backlinks.from[id] = ids
	}
	backlinks.mu.Unlock()
	return ids, nil
}

// notesByID reads the live notes with these ids, newest first.
func notesByID(ctx context.Context, env *command.Env, ids []string, limit int) ([]Note, error) {
	if len(ids) == 0 {
		return []Note{}, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids)+1)
	for _, id := range ids {
		args = append(args, id)
	}
	return queryNotes(ctx, env, noteSelect+` WHERE n.deleted_at IS NULL AND n.id IN (`+marks+`) ORDER BY n.updated_at DESC, n.id LIMIT ?`, append(args, limit)...)
}
