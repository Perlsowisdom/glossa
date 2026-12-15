package repos

import (
	"reflect"
	"testing"
)

func it(source, id, name, abbr, lang string) Item {
	return Item{Source: source, SourceName: source, ID: id, Name: name, Abbreviation: abbr, Language: lang, Kind: "bible"}
}

func TestNormAbbr(t *testing.T) {
	for _, c := range []struct{ in, lang, want string }{
		{"engKJV", "en", "kjv"},
		{"ENG-KJV", "en", "kjv"},
		{"eng_kjv", "en", "kjv"},
		{"KJV", "en", "kjv"},
		{"kjv", "en-US", "kjv"},
		{"ESV", "es", "esv"},      // not the Spanish code
		{"ENG", "en", "eng"},      // nothing left to keep
		{"engwebp", "en", "webp"}, // a different translation from WEB
		{"spaRV1909", "es", "rv1909"},
		{"grcSBLGNT", "grc", "sblgnt"},
		{"N.T. Wright", "en", "ntwright"},
	} {
		if got := normAbbr(c.in, c.lang); got != c.want {
			t.Errorf("normAbbr(%q, %q) = %q, want %q", c.in, c.lang, got, c.want)
		}
	}
}

func TestMarkDuplicates(t *testing.T) {
	order := []string{"helloao", "crosswire", "stepbible", "ebible"}
	items := []Item{
		it("ebible", "eng-asv", "American Standard Version (1901)", "ENG-ASV", "en"),                                     // 0 -> crosswire
		it("crosswire", "ASV", "American Standard Version", "ASV", "en"),                                                 // 1 -> helloao
		it("helloao", "eng_asv", "American Standard Version", "asv", "en-US"),                                            // 2 wins
		it("ebible", "engwebp", "World English Bible", "WEBP", "en"),                                                     // 3 different abbreviation
		it("crosswire", "WEB", "World English Bible", "WEB", "en"),                                                       // 4 no match
		it("crosswire", "KJV", "King James Version", "KJV", "en"),                                                        // 5 wins (only ebible has engKJV below)
		it("ebible", "engkjv", "King James Version", "engKJV", "eng"),                                                    // 6 -> crosswire
		it("crosswire", "RV1909", "Reina-Valera 1909", "RV1909", "es"),                                                   // 7
		it("ebible", "spaRV1909", "Reina Valera 1909", "spaRV1909", "spa"),                                               // 8 -> crosswire
		it("crosswire", "Tiny", "Tiny", "ASV", "de"),                                                                     // 9 same abbreviation, other language
		{Source: "stepbible", ID: "TAGNT", Name: "Greek NT", Abbreviation: "TAGNT", Language: "grc", Kind: "bible"},      // 10
		{Source: "crosswire", ID: "TAGNT", Name: "Greek NT", Abbreviation: "TAGNT", Language: "grc", Kind: "dictionary"}, // 11 other kind
		it("crosswire", "A", "Same Name", "", "fr"),                                                                      // 12 no abbreviation: by name
		it("ebible", "b", "same  name", "", "fr"),                                                                        // 13 -> crosswire
		it("crosswire", "KJV2", "King James Version 2", "KJV", "en"),                                                     // 14 same source as 5: both kept
	}
	items[7].Language, items[8].Language = "es", "es"
	got := markDuplicates(items, order)
	want := map[int]ItemRef{
		0:  {Source: "helloao", SourceName: "helloao", ID: "eng_asv"},
		1:  {Source: "helloao", SourceName: "helloao", ID: "eng_asv"},
		6:  {Source: "crosswire", SourceName: "crosswire", ID: "KJV"},
		8:  {Source: "crosswire", SourceName: "crosswire", ID: "RV1909"},
		13: {Source: "crosswire", SourceName: "crosswire", ID: "A"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("duplicates:\n got %+v\nwant %+v", got, want)
	}
	// The order decides the winner.
	got = markDuplicates(items, []string{"ebible", "crosswire", "helloao"})
	if ref := got[2]; ref.Source != "ebible" || ref.ID != "eng-asv" {
		t.Errorf("helloao ASV with ebible first: %+v", got)
	}
	if _, ok := got[0]; ok {
		t.Errorf("the most preferred copy was hidden: %+v", got)
	}
}

func TestInstalledIsNeverHidden(t *testing.T) {
	a := it("helloao", "eng_kjv", "KJV", "KJV", "en")
	b := it("crosswire", "KJV", "KJV", "KJV", "en")
	b.Installed = true
	if got := markDuplicates([]Item{a, b}, defaultOrder); len(got) != 0 {
		t.Errorf("installed copy hidden: %+v", got)
	}
}

func TestNormaliseOrder(t *testing.T) {
	srcs := []Source{{ID: "crosswire"}, {ID: "ebible"}, {ID: "helloao"}, {ID: "stepbible"}, {ID: "openbible"}, {ID: "x"}}
	for _, c := range []struct{ in, want []string }{
		{nil, []string{"helloao", "crosswire", "stepbible", "ebible", "crosswire"[:0] + "openbible", "x"}},
		{[]string{"ebible", "gone", "ebible", "x"}, []string{"ebible", "x", "helloao", "crosswire", "stepbible", "openbible"}},
	} {
		if got := normaliseOrder(c.in, srcs); !reflect.DeepEqual(got, c.want) {
			t.Errorf("normaliseOrder(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestSourceOrderCommand(t *testing.T) {
	e := setup(t)
	e.enable()
	var src SourcesResult
	e.must("bible.sources", map[string]any{}, &src)
	if len(src.Order) < 4 || !reflect.DeepEqual(src.Order[:4], defaultOrder) || len(src.Sources) != len(src.Order) || src.Sources[0].ID != "helloao" {
		t.Fatalf("default order: %v", src.Order)
	}
	if err := e.run("bible.sources", map[string]any{"order": []string{"ebible", "nope"}}, nil); code(err) != "bad_params" {
		t.Fatalf("unknown ID: %v", err)
	}
	e.must("bible.sources", map[string]any{"order": []string{"ebible", "crosswire"}}, &src)
	if !reflect.DeepEqual(src.Order[:4], []string{"ebible", "crosswire", "helloao", "stepbible"}) {
		t.Fatalf("new order: %v", src.Order)
	}
	// ebible now beats crosswire: the SWORD ASV is the hidden copy.
	var res AvailableResult
	e.must("bible.available", map[string]any{"language": "en", "include_duplicates": true}, &res)
	for _, it := range res.Items {
		if it.Source == "crosswire" && it.ID == "ASV" && (it.DuplicateOf == nil || it.DuplicateOf.Source != "ebible") {
			t.Errorf("crosswire ASV: %+v", it.DuplicateOf)
		}
		if it.Source == "ebible" && it.DuplicateOf != nil {
			t.Errorf("preferred copy hidden: %s", it.ID)
		}
	}
	// The order survives a refresh, which rewrites the source list.
	e.must("bible.sources", map[string]any{"refresh": true}, &src)
	if src.Order[0] != "ebible" {
		t.Errorf("order after refresh: %v", src.Order)
	}
}
