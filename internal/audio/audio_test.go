package audio

import "testing"

func TestChapter(t *testing.T) {
	for _, c := range []struct {
		ref  string
		step int
		want string
	}{
		{"John 3:16", 0, "JHN/3"},
		{"Gen 1", -1, "GEN/1"},
		{"Gen 50", 1, "EXO/1"},
		{"Exod 1", -1, "GEN/50"},
		{"Ps 150", 1, "PRO/1"},
		{"Joel 3", 1, "AMO/1"},
		{"Matt 1", -1, "MAL/4"},
		{"Rev 22", 1, "REV/22"},
	} {
		got, err := chapter(ChapterParams{Ref: c.ref, Step: c.step})
		if err != nil || got.URL != base+c.want+"/audio/souer.mp3" {
			t.Errorf("%s %+d: %s %v", c.ref, c.step, got.URL, err)
		}
	}
	if _, err := chapter(ChapterParams{Ref: "John 3", Reader: "nobody"}); err == nil {
		t.Error("want an error for an unknown reader")
	}
}
