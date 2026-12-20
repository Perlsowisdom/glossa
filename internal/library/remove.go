package library

import (
	"context"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

type RemoveItemsParams struct {
	ItemIDs []string `json:"item_ids" required:"true" desc:"The books to remove from the library"`
}

type RemoveItemsResult struct {
	Removed int      `json:"removed" desc:"Books removed; ones not in the library are skipped"`
	IDs     []string `json:"ids" desc:"The books that were removed, for bin.restore"`
}

// removeItems takes books out of the library. Nothing on disk is touched. The books wait in the bin (bin.restore
// brings them back), and ignored_files tells the scan to leave their files alone.
func removeItems(ctx context.Context, env *command.Env, p RemoveItemsParams) (RemoveItemsResult, error) {
	if err := needStore(env); err != nil {
		return RemoveItemsResult{}, err
	}
	if len(p.ItemIDs) == 0 {
		return RemoveItemsResult{}, command.Errorf("bad_params", "name at least one book")
	}
	var res RemoveItemsResult
	for _, batch := range chunks(p.ItemIDs, batchSize) {
		marks, args := in(batch)
		live, err := queryStrings(ctx, env.Store, `SELECT id FROM items WHERE deleted_at IS NULL AND id IN (`+marks+`)`, args...)
		if err != nil {
			return res, err
		}
		if len(live) == 0 {
			continue
		}
		marks, args = in(live)
		rows, err := env.Store.Query(ctx, `SELECT id, item_id, folder_id, rel_path FROM files
			WHERE deleted_at IS NULL AND item_id IN (`+marks+`)`, args...)
		if err != nil {
			return res, err
		}
		type file struct{ id, item, folder, rel string }
		var files []file
		for rows.Next() {
			var f file
			if err := rows.Scan(&f.id, &f.item, &f.folder, &f.rel); err != nil {
				rows.Close()
				return res, err
			}
			files = append(files, f)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return res, err
		}
		err = env.Store.Write(ctx, "library.remove_items", func(tx *store.Tx) error {
			t := now()
			for _, f := range files {
				if err := tx.Delete("files", store.ByID(f.id)); err != nil {
					return err
				}
				key := store.Row{"folder_id": f.folder, "rel_path": f.rel}
				if _, err := tx.Get("ignored_files", key); err == nil {
					if err := tx.Purge("ignored_files", key); err != nil {
						return err
					}
				}
				err := tx.Create("ignored_files", store.Row{"folder_id": f.folder, "rel_path": f.rel, "item_id": f.item, "removed_at": t})
				if err != nil {
					return err
				}
			}
			for _, id := range live {
				if err := tx.Delete("items", store.ByID(id)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return res, err
		}
		res.Removed += len(live)
		res.IDs = append(res.IDs, live...)
	}
	return res, nil
}

// ignoredIn lists the files of a folder the person removed, by path inside the folder.
func ignoredIn(ctx context.Context, s *store.Store, folderID string) (map[string]bool, error) {
	paths, err := queryStrings(ctx, s, `SELECT rel_path FROM ignored_files WHERE folder_id = ?`, folderID)
	out := make(map[string]bool, len(paths))
	for _, p := range paths {
		out[p] = true
	}
	return out, err
}
