package core

import (
	"fmt"
	"testing"
)

func TestNoteRelatedFollowsLinksBothWaysAndTags(t *testing.T) {
	r, env := setup(t)
	mk := func(params string) Note {
		var n Note
		if err := run(t, r, env, "note.create", params, &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	grace := mk(`{"title":"Grace","body":"Saved by grace","tags":["salvation"]}`)
	faith := mk(fmt.Sprintf(`{"title":"Faith","body":"See [Grace](#notes/note/%s) first.","tags":["salvation"]}`, grace.ID))
	works := mk(fmt.Sprintf(`{"title":"Works","body":"Follows [Faith](#notes/note/%s), then [Grace](#notes/note/%s).","tags":["fruit"]}`, faith.ID, grace.ID))
	mk(`{"title":"Unrelated","body":"Nothing here","tags":["other"]}`)
	same := mk(`{"title":"Also salvation","body":"x","tags":["salvation"]}`)

	ids := func(ns []Note) string {
		s := ""
		for _, n := range ns {
			s += n.Title + ";"
		}
		return s
	}
	var got NoteRelated
	if err := run(t, r, env, "note.related", fmt.Sprintf(`{"id":%q}`, faith.ID), &got); err != nil {
		t.Fatal(err)
	}
	if ids(got.LinksTo) != "Grace;" || ids(got.LinkedFrom) != "Works;" || ids(got.SameTags) != "Also salvation;" {
		t.Fatalf("faith: to %s from %s same %s", ids(got.LinksTo), ids(got.LinkedFrom), ids(got.SameTags))
	}
	// Grace is linked from two notes; Faith shares its tag but is already shown as a link, so it is not listed twice.
	if err := run(t, r, env, "note.related", fmt.Sprintf(`{"id":%q}`, grace.ID), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.LinkedFrom) != 2 || ids(got.SameTags) != "Also salvation;" {
		t.Fatalf("grace: from %s same %s", ids(got.LinkedFrom), ids(got.SameTags))
	}

	// A change to the library is seen on the next ask (the remembered backlinks are for one state of it).
	mk(fmt.Sprintf(`{"title":"Newer","body":"Back to [Works](#notes/note/%s)"}`, works.ID))
	if err := run(t, r, env, "note.related", fmt.Sprintf(`{"id":%q}`, works.ID), &got); err != nil {
		t.Fatal(err)
	}
	if ids(got.LinkedFrom) != "Newer;" {
		t.Fatalf("works: from %s", ids(got.LinkedFrom))
	}
	var del struct{}
	if err := run(t, r, env, "note.delete", fmt.Sprintf(`{"id":%q}`, same.ID), &del); err != nil {
		t.Fatal(err)
	}
	if err := run(t, r, env, "note.related", fmt.Sprintf(`{"id":%q}`, faith.ID), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.SameTags) != 0 {
		t.Fatalf("a deleted note is still related: %s", ids(got.SameTags))
	}
	if err := run(t, r, env, "note.related", `{"id":"nope"}`, &got); code(err) != "not_found" {
		t.Fatalf("unknown id: %v", err)
	}
}
