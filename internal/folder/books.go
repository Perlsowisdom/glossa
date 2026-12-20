package folder

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// A book the person removed (library.remove_items) sits in the bin as a deleted item that has rows in
// ignored_files: those rows say where its files are, and keep the scan from adding them again.

type removedFile struct{ folder, rel string }

// removedBook reads a book in the bin: the places of its files.
func removedBook(ctx context.Context, env *command.Env, id string) ([]removedFile, error) {
	var at sql.NullInt64
	err := env.Store.QueryRow(ctx, `SELECT deleted_at FROM items WHERE id = ?`, id).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, command.Errorf("not_found", "no book %s", id)
	} else if err != nil {
		return nil, err
	}
	rows, err := env.Store.Query(ctx, `SELECT folder_id, rel_path FROM ignored_files WHERE item_id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []removedFile
	for rows.Next() {
		var f removedFile
		if err := rows.Scan(&f.folder, &f.rel); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !at.Valid || len(out) == 0 {
		return nil, command.Errorf("bad_params", "book %s is not in the bin", id)
	}
	return out, nil
}

func restoreBook(ctx context.Context, env *command.Env, id string) (Restored, error) {
	places, err := removedBook(ctx, env, id)
	if err != nil {
		return Restored{}, err
	}
	fileIDs, err := ids(ctx, env, `SELECT f.id FROM files f JOIN ignored_files g ON g.folder_id = f.folder_id AND g.rel_path = f.rel_path
		WHERE f.item_id = ? AND g.item_id = ?`, id, id)
	if err != nil {
		return Restored{}, err
	}
	err = env.Store.Write(ctx, "bin.restore", func(tx *store.Tx) error {
		if err := tx.Update("items", store.ByID(id), store.Row{"deleted_at": nil}); err != nil {
			return err
		}
		for _, fid := range fileIDs {
			if err := tx.Update("files", store.ByID(fid), store.Row{"deleted_at": nil}); err != nil {
				return err
			}
		}
		for _, p := range places {
			if err := tx.Purge("ignored_files", store.Row{"folder_id": p.folder, "rel_path": p.rel}); err != nil {
				return err
			}
		}
		return nil
	})
	return Restored{Books: 1}, err
}

// purgeBook deletes a removed book for good, with what only it owns. The ignored_files rows stay, so the scan
// still leaves its files alone. A book that notes, highlights or reading plans point to is not purged, because
// that would leave them pointing at nothing.
func purgeBook(ctx context.Context, env *command.Env, id string) (Purged, error) {
	if _, err := removedBook(ctx, env, id); err != nil {
		return Purged{}, err
	}
	var used int
	err := env.Store.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM anchors WHERE item_id = ?) +
		(SELECT COUNT(*) FROM plan_days WHERE item_id = ?)`, id, id).Scan(&used)
	if err != nil {
		return Purged{}, err
	}
	if used > 0 {
		return Purged{}, command.Errorf("bad_params", "notes, highlights or reading plans still point to this book; delete those first, or keep the book in the bin")
	}
	// Each owned table, with the columns that make a row's key.
	owned := []struct {
		table string
		key   []string
	}{
		{"files", []string{"id"}}, {"item_people", []string{"item_id", "person_id", "role"}}, {"licences", []string{"id"}},
		{"item_facets", []string{"item_id", "facet", "value"}}, {"collection_items", []string{"collection_id", "item_id"}},
		{"copy_log", []string{"id"}}, {"shared_files", []string{"id"}}, {"unplaced_highlights", []string{"id"}},
		{"annotation_matches", []string{"match_key"}},
	}
	keys := map[string][]store.Row{}
	for _, o := range owned {
		cols := ""
		for i, c := range o.key {
			if i > 0 {
				cols += ", "
			}
			cols += c
		}
		rows, err := env.Store.Query(ctx, `SELECT `+cols+` FROM `+o.table+` WHERE item_id = ?`, id)
		if err != nil {
			return Purged{}, err
		}
		for rows.Next() {
			vals := make([]any, len(o.key))
			ptrs := make([]any, len(o.key))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return Purged{}, err
			}
			k := store.Row{}
			for i, c := range o.key {
				k[c] = vals[i]
			}
			keys[o.table] = append(keys[o.table], k)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return Purged{}, err
		}
	}
	err = env.Store.Write(ctx, "bin.purge", func(tx *store.Tx) error {
		for _, o := range owned {
			for _, k := range keys[o.table] {
				if err := tx.Purge(o.table, k); err != nil {
					return err
				}
			}
		}
		return tx.Purge("items", store.ByID(id))
	})
	return Purged{Books: 1}, err
}
