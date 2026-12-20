// Package library manages library folders, imports the books in them and answers catalogue queries.
// Folders may live on external drives; each carries a marker file so it is found again after its
// drive letter or mount path changes (ADR 0006).
package library

import (
	"context"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// batchSize is how many files or items one write transaction handles.
const batchSize = 500

// Register adds the library commands to r.
func Register(r *command.Registry) {
	r.Add(
		command.Define("library.add", "Add book files and folders in one step. Folders are scanned and watched; "+
			"files are copied into the library folder (Documents/Glossa Library) and scanned. "+
			"Each book gets the licence its own details name, or Personal copy.", true, add),
		command.Define("library.add_files", "Copy book files into the library folder (Documents/Glossa Library) and scan them.", true, addFiles),
		command.Define("library.rescan", "Scan every connected library folder for new, changed and removed books.", true, rescan),
		command.Define("library.add_folder", "Add a folder of books to the library. The folder may be on an external drive.", true, addFolder),
		command.Define("library.folders", "List library folders, where each is and whether it is online.", false, listFolders),
		command.Define("library.rename_folder", "Change the name a library folder is shown under.", true, renameFolder),
		command.Define("library.remove_folder", "Remove a folder and its books from the library. Files on disk are left alone.", true, removeFolder),
		command.Define("library.remove_items", "Remove books from the library. Files on disk are left alone, and a rescan does not bring the books back. They wait in the bin (bin.restore brings them back).", true, removeItems),
		command.Define("library.duplicates", "Find books that look like copies of each other: exact copies of one file, or books with the same title and first author. Each group lists its copies with what helps choose which to keep.", false, duplicates),
		command.Define("library.relocate_folder", "Record that a library folder now lives at a new path.", true, relocateFolder),
		command.Define("library.locate", "Look for every library folder on mounted drives and record where each was found.", true, locate),
		command.Define("library.search_roots", "Show the extra paths searched for library folders that have moved.", false, searchRoots),
		command.Define("library.set_search_roots", "Set the extra paths searched for library folders that have moved.", true, setSearchRoots),
		command.Define("library.scan", "Find new, changed and removed book files in a folder and update the catalogue.", true, scan),
		command.Define("library.set_licence", "Set the licence of one or many items. A licence set here is never replaced by a scan.", true, setLicence),
		command.Define("facet.vocabulary", "List the types a book can have and the traditions on your list.", false, vocabulary),
		command.Define("facet.traditions", "Show or edit your list of traditions: add a name or remove one.", true, editTraditions),
		command.Define("facet.suggest", "Set the type of books automatically from their title, subjects, series and folder, and their tradition from your rules. "+
			"Types and traditions you chose yourself are never changed.", true, suggestFacets),
		command.Define("facet.set", "Set the type, the tradition or both for one or many books. What you set is never replaced by a scan.", true, setFacets),
		command.Define("facet.rules", "List, add, remove or apply tradition rules: books by an author, publisher or series, or in a folder, belong to a tradition.", true, editRules),
		command.Define("collection.list", "List the built-in groupings (type, tradition, year, author) and your own collections as one tree, with book counts.", false, collectionList),
		command.Define("collection.items", "List the books in a collection or built-in grouping, paged, in the same form as library.items.", false, collectionItems),
		command.Define("collection.create", "Make a collection: hand-picked (optionally from some books) or by rule.", true, collectionCreate),
		command.Define("collection.update", "Rename a collection, move it, reorder it or change its rule.", true, collectionUpdate),
		command.Define("collection.delete", "Delete a collection and any collections inside it. It can be restored from its history.", true, collectionDelete),
		command.Define("collection.add", "Add books to a hand-picked collection.", true, collectionAdd),
		command.Define("collection.remove", "Remove books from a hand-picked collection.", true, collectionRemove),
		command.Define("collection.preview", "Show how many books a rule matches, with some examples, before saving it.", false, collectionPreview),
		command.Define("library.items", "List catalogue items, filtered and paged.", false, listItems),
		command.Define("library.item", "Show one item with its files, people, facets and licence.", false, getItem),
		command.Define("library.update_item", "Edit an item's catalogue details, authors and facets.", true, updateItem),
	)
}

func now() int64 { return time.Now().UnixMilli() }

func needStore(env *command.Env) error {
	if env.Store == nil {
		return command.Errorf("unavailable", "no library is open")
	}
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(n int) any {
	if n == 0 {
		return nil
	}
	return int64(n)
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) int64 {
	n, _ := v.(int64)
	return n
}

// in returns "?, ?, ?" for n values and the values as query arguments.
func in[T any](vals []T) (string, []any) {
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = v
	}
	return strings.TrimSuffix(strings.Repeat("?, ", len(vals)), ", "), args
}

func chunks[T any](s []T, n int) [][]T {
	var out [][]T
	for len(s) > n {
		out = append(out, s[:n])
		s = s[n:]
	}
	if len(s) > 0 {
		out = append(out, s)
	}
	return out
}

func likeArg(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

// queryStrings runs a query returning one text column.
func queryStrings(ctx context.Context, s *store.Store, q string, args ...any) ([]string, error) {
	rows, err := s.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
