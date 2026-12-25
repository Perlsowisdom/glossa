package sync

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

func storageBook(t *testing.T, d *libDev) (Storage, StorageBook) {
	t.Helper()
	var s Storage
	d.must("storage.overview", nil, &s)
	for _, b := range s.Books {
		if b.Kind == "book" {
			return s, b
		}
	}
	t.Fatalf("%s: no book in %+v", d.name, s)
	return s, StorageBook{}
}

func TestStorageShowsPlacesAndFreesOnlyCheckedDownloads(t *testing.T) {
	setupKDF = fastKDF
	defer func() { setupKDF = DefaultKDF }()
	folder := folderOf(t)
	a, b := newLibDev(t, "Laptop"), newLibDev(t, "Desktop")
	for _, l := range []*libDev{a, b} {
		Register(l.reg, secrets.NewMemory(), Locations{BooksDir: l.synced, ModulesDir: l.modules, ReleaseModule: l.bib.Release})
	}
	id, sha := a.addBook("Kept Twice", 90_000)

	// Without sync there is one place, and nothing to free.
	s, book := storageBook(t, a)
	if len(s.Places) != 1 || len(book.Places) != 1 || !book.Here || book.CanFree || book.CanKeep {
		t.Fatalf("before sync: %+v %+v", s.Places, book)
	}

	for _, l := range []*libDev{a, b} {
		l.must("sync.setup", SetupParams{Folder: folder, Password: password, DeviceName: l.name}, nil)
		l.must("sync.now", nil, nil)
	}
	a.must("sync.now", nil, nil) // to hear what the desktop holds
	s, book = storageBook(t, a)
	if !slices.Contains(book.Places, syncPlaceID) || !slices.Contains(book.Places, b.st.Device()) || len(book.Places) != 3 {
		t.Fatalf("A sees %+v in %+v", book, s.Places)
	}
	if book.CanFree {
		t.Fatal("A added the file itself, so it must not be removable")
	}
	if err := a.run("storage.free", FreeParams{ItemID: id}, nil); code(err) != "not_allowed" {
		t.Fatalf("freeing an added file: %v", err)
	}

	_, book = storageBook(t, b)
	if !book.CanFree {
		t.Fatalf("B downloaded it, so it can be freed: %+v", book)
	}
	path := b.localFile(id)

	// An edited copy is kept.
	orig, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(slices.Clone(orig), 'x'), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := b.run("storage.free", FreeParams{ItemID: id}, nil); code(err) != "changed" {
		t.Fatalf("freeing an edited copy: %v", err)
	}
	if err := os.WriteFile(path, orig, 0o644); err != nil {
		t.Fatal(err)
	}

	var freed Freed
	b.must("storage.free", FreeParams{ItemID: id}, &freed)
	if _, err := os.Stat(path); freed.Files != 1 || !os.IsNotExist(err) {
		t.Fatalf("freed %+v, stat %v", freed, err)
	}
	// Syncing must not bring it straight back, and the other device learns it has gone.
	var res Result
	b.must("sync.now", nil, &res)
	if res.Blobs.Downloaded+res.Blobs.Linked != 0 {
		t.Fatalf("it came back: %+v", res.Blobs)
	}
	_, book = storageBook(t, b)
	if book.Here || !book.CanKeep || book.CanFree {
		t.Fatalf("after freeing: %+v", book)
	}
	a.must("sync.now", nil, nil)
	if _, book = storageBook(t, a); slices.Contains(book.Places, b.st.Device()) {
		t.Fatalf("A still thinks the desktop has it: %+v", book)
	}

	// Asking for it again brings it back, and it can be freed again.
	b.must("sync.fetch", FetchParams{ItemID: id}, nil)
	if !b.opens(id, sha) {
		t.Fatal("not back")
	}

	// A damaged synced copy stops the removal.
	for name := range blobFiles(t, folder) {
		if !strings.HasSuffix(name, ".c") {
			continue
		}
		p := filepath.Join(folder, RootName, "blobs", name)
		if err := os.WriteFile(p, []byte("damaged"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.run("storage.free", FreeParams{ItemID: id}, nil); code(err) != "no_copy" {
		t.Fatalf("freeing with a damaged synced copy: %v", err)
	}
	if !b.opens(id, sha) {
		t.Fatal("the only good copy was removed")
	}
}
