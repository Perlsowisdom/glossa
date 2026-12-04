package csljson

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseWrappedAndBare(t *testing.T) {
	in := `{"items":[{"id":"1/ABC","type":"book","title":"Romans","author":[{"family":"Moo","given":"Douglas J."}],
	  "issued":{"date-parts":[["1996"]]},"volume":3,"edition":"2","number-of-volumes":4},{"id":"","type":"book"}]}`
	items, err := Parse([]byte(in))
	if err != nil || len(items) != 1 {
		t.Fatalf("items=%v err=%v", items, err)
	}
	it := items[0]
	if it.Year() != 1996 || it.Volume != "3" || it.Edition != "2" || it.NumberOfVolumes != "4" {
		t.Errorf("%+v", it)
	}
	if got := it.Creators()[0].Display(); got != "Moo, Douglas J." {
		t.Errorf("display %q", got)
	}
	bare, err := Parse([]byte(`[{"id":"x","type":"webpage"}]`))
	if err != nil || len(bare) != 1 {
		t.Errorf("bare: %v %v", bare, err)
	}
}

func TestDates(t *testing.T) {
	var d Date
	if err := json.Unmarshal([]byte(`{"date-parts":[[2020,5,3],[2020,6]]}`), &d); err != nil {
		t.Fatal(err)
	}
	if d.Year != 2020 || d.Month != 5 || d.Day != 3 || d.End == nil || d.End.Month != 6 {
		t.Errorf("%+v", d)
	}
	b, _ := json.Marshal(d)
	var back Date
	if err := json.Unmarshal(b, &back); err != nil || back.Day != 3 || back.End.Month != 6 {
		t.Errorf("round trip %s %+v %v", b, back, err)
	}
	var lit Date
	json.Unmarshal([]byte(`{"literal":"Spring 1999"}`), &lit)
	if lit.Literal != "Spring 1999" || lit.Year != 0 || lit.IsZero() {
		t.Errorf("%+v", lit)
	}
}

func TestOrganisationName(t *testing.T) {
	if (Name{Literal: "Zondervan"}).Display() != "Zondervan" {
		t.Error("literal")
	}
}

func TestSanitizeLimitsWhatComesFromOutside(t *testing.T) {
	big := strings.Repeat("é", 3000)
	it, err := Sanitize([]byte(`{"id":"x","type":"book","title":"` + big + `","abstract":"` + big + `","script":"<b>","author":[{"family":"Moo","extra":"y"}],"issued":{"literal":"` + big + `"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(it.Title)) > 1000 || len(it.Title) > 2000 || len(it.Abstract) <= len(it.Title) || len(it.Abstract) > 20000 || len(it.Issued.Literal) > 2000 {
		t.Errorf("text was not cut as it should: %d %d %d", len(it.Title), len(it.Abstract), len(it.Issued.Literal))
	}
	if !utf8.ValidString(it.Title) {
		t.Error("a cut split a character")
	}
	var names []string
	for i := 0; i < 300; i++ {
		names = append(names, `{"family":"F"}`)
	}
	it, err = Sanitize([]byte(`{"id":"x","type":"book","author":[` + strings.Join(names, ",") + `]}`))
	if err != nil || len(it.Author) != 200 {
		t.Errorf("names: %d %v", len(it.Author), err)
	}
	for _, bad := range []string{`{"id":"","type":"book"}`, `{"id":"x","type":"<b>"}`, `{"id":"x"}`, `[1]`, `{"id":"x","type":"book","title":"` + strings.Repeat("a", MaxItemBytes) + `"}`} {
		if _, err := Sanitize([]byte(bad)); err == nil {
			t.Errorf("accepted %.40s", bad)
		}
	}
}
