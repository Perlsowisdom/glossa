package library

import (
	"testing"

	"github.com/Perlsowisdom/glossa/internal/folder"
)

// removedSetup scans the sample books, then removes the plain-text one.
func removedSetup(t *testing.T) (r func(id string, params, out any), scanAgain func() ScanResult, dir, bookID string) {
	t.Helper()
	reg, env := setup(t)
	folder.Register(reg)
	dir = t.TempDir()
	books(t, dir)
	f, _ := addAndScan(t, reg, env, dir)
	bookID = itemID(t, reg, env, "Pilgrim")
	r = func(id string, params, out any) { t.Helper(); must(t, reg, env, id, params, out) }
	scanAgain = func() ScanResult {
		var res ScanResult
		r("library.scan", obj{"folder_id": f.ID, "verify": true}, &res)
		return res
	}
	var rm RemoveItemsResult
	r("library.remove_items", obj{"item_ids": []string{bookID}}, &rm)
	if rm.Removed != 1 {
		t.Fatalf("remove: %+v", rm)
	}
	return
}

func total(r func(string, any, any)) int {
	var items ItemsResult
	r("library.items", obj{}, &items)
	return items.Total
}

func TestRemovedBookIsNotBroughtBackByScan(t *testing.T) {
	r, scanAgain, _, _ := removedSetup(t)
	if n := total(r); n != 5 {
		t.Fatalf("after remove: %d books", n)
	}
	res := scanAgain()
	if res.Restored != 0 || res.Added != 0 || res.Moved != 0 || total(r) != 5 {
		t.Fatalf("rescan: %+v, %d books", res, total(r))
	}
}

func TestRemovedBookIsInTheBinAndRestores(t *testing.T) {
	r, scanAgain, _, id := removedSetup(t)
	var bin []folder.BinEntry
	r("bin.list", obj{}, &bin)
	if len(bin) != 1 || bin[0].Kind != "book" || bin[0].ID != id || bin[0].Title == "" {
		t.Fatalf("bin: %+v", bin)
	}
	var back folder.Restored
	r("bin.restore", obj{"kind": "book", "id": id}, &back)
	if back.Books != 1 || total(r) != 6 {
		t.Fatalf("restore: %+v, %d books", back, total(r))
	}
	res := scanAgain()
	if res.Added != 0 || res.Removed != 0 || total(r) != 6 {
		t.Fatalf("rescan after restore: %+v, %d books", res, total(r))
	}
	var count folder.BinCount
	r("bin.count", obj{}, &count)
	if count.Count != 0 {
		t.Fatalf("bin after restore: %d", count.Count)
	}
}

func TestPurgedBookIsNotAddedAgain(t *testing.T) {
	r, scanAgain, _, id := removedSetup(t)
	var gone folder.Purged
	r("bin.purge", obj{"kind": "book", "id": id}, &gone)
	if gone.Books != 1 {
		t.Fatalf("purge: %+v", gone)
	}
	res := scanAgain()
	if res.Added != 0 || total(r) != 5 {
		t.Fatalf("rescan after purge: %+v, %d books", res, total(r))
	}
	var bin []folder.BinEntry
	r("bin.list", obj{}, &bin)
	if len(bin) != 0 {
		t.Fatalf("bin after purge: %+v", bin)
	}
}
