package library

import (
	"slices"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/store"
)

func TestNormaliseTitle(t *testing.T) {
	same := [][2]string{
		{"The Pilgrim's Progress", "pilgrims progress"},
		{"Institutes: Vol. 1 (2nd ed.)", "INSTITUTES VOL 1 [EPUB]"},
		{"An Introduction to Romans", "Introduction to Romans!"},
	}
	for _, c := range same {
		if a, b := NormaliseTitle(c[0]), NormaliseTitle(c[1]); a != b || a == "" {
			t.Errorf("%q -> %q, %q -> %q", c[0], a, c[1], b)
		}
	}
	apart := [][2]string{
		{"Romans", "Romans 2"},
		{"The", "A"},
		{"Commentary on Romans", "Commentary on Galatians"},
	}
	for _, c := range apart {
		if NormaliseTitle(c[0]) == NormaliseTitle(c[1]) {
			t.Errorf("%q and %q should differ", c[0], c[1])
		}
	}
	if NormaliseTitle("(Untitled)") == "" {
		t.Error("a title only in brackets became empty")
	}
}

func TestDuplicatesGroupsCopiesAndSameBooks(t *testing.T) {
	r, env := setup(t)
	ids := seed(t, env, []seedBook{
		{title: "Pilgrim's Progress", author: "John Bunyan"}, // 0, 1: exact copies
		{title: "Pilgrim's Progress", author: "John Bunyan"},
		{title: "Institutes", author: "John Calvin"},               // 2: EPUB
		{title: "The Institutes (2nd ed.)", author: "John Calvin"}, // 3: PDF
		{title: "Meditations", author: "Marcus Aurelius"},          // 4, 5: same title, other authors
		{title: "Meditations", author: "Someone Else"},
		{title: "Unique", author: "Nobody"},
	})
	err := env.Store.Write(t.Context(), "test.seed", func(tx *store.Tx) error {
		if err := tx.Create("library_folders", store.Row{"id": "f1", "label": "Main", "volume_id": "v", "path_on_volume": "x"}); err != nil {
			return err
		}
		add := func(item, path, format, sha string) error {
			return tx.Create("files", store.Row{"id": store.NewID(), "item_id": item, "folder_id": "f1", "rel_path": path,
				"format": format, "size_bytes": 10, "sha256": sha})
		}
		for _, f := range []struct {
			i                 int
			path, format, sha string
		}{
			{0, "a.epub", "epub", "same"}, {1, "copy/a.epub", "epub", "same"},
			{2, "i.epub", "epub", "s2"}, {3, "i.pdf", "pdf", "s3"},
			{4, "m1.epub", "epub", "s4"}, {5, "m2.epub", "epub", "s5"}, {6, "u.epub", "epub", "s6"},
		} {
			if err := add(ids[f.i], f.path, f.format, f.sha); err != nil {
				return err
			}
		}
		// the later copy has a highlight, so it is the keeper
		if err := tx.Create("anchors", store.Row{"id": "an1", "item_id": ids[1]}); err != nil {
			return err
		}
		return tx.Create("highlights", store.Row{"id": "h1", "anchor_id": "an1", "created_at": now()})
	})
	if err != nil {
		t.Fatal(err)
	}
	var res DuplicatesResult
	must(t, r, env, "library.duplicates", obj{}, &res)
	if res.Total != 2 || len(res.Groups) != 2 {
		t.Fatalf("groups: %+v", res)
	}
	var file, book DuplicateGroup
	for _, g := range res.Groups {
		if g.Reason == "same_file" {
			file = g
		} else {
			book = g
		}
	}
	if len(file.Books) != 2 || file.Books[0].ID != ids[1] || file.Books[0].Highlights != 1 {
		t.Errorf("same_file group: %+v", file)
	}
	got := []string{}
	for _, b := range book.Books {
		got = append(got, b.ID)
	}
	slices.Sort(got)
	want := []string{ids[2], ids[3]}
	slices.Sort(want)
	if book.Reason != "same_book" || !slices.Equal(got, want) {
		t.Errorf("same_book group: %+v", book)
	}
	if f := book.Books; len(f) == 2 && (len(f[0].Formats) != 1 || len(f[0].Folders) != 1 || f[0].SizeBytes != 10) {
		t.Errorf("details: %+v", f[0])
	}
	var none DuplicatesResult
	must(t, r, env, "library.duplicates", obj{"folder_id": "other"}, &none)
	if none.Total != 0 || len(none.Groups) != 0 {
		t.Errorf("other folder: %+v", none)
	}
	must(t, r, env, "library.remove_items", obj{"item_ids": []string{ids[0]}}, nil)
	must(t, r, env, "library.duplicates", obj{}, &res)
	if res.Total != 1 {
		t.Errorf("after removing a copy: %+v", res)
	}
}
