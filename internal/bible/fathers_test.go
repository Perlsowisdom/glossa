package bible

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLabelExcerpts(t *testing.T) {
	got := labelExcerpts("\x1e{\"a\":\"Bede\",\"y\":735,\"src\":\"On Luke\",\"v2\":4} Text <i>one</i>\x1e{\"a\":\"Aquinas\",\"mt\":true} machine\x1e{\"p\":[1,2,0]}\x1e{\"a\":\"Jerome\",\"q\":1} late\x1e{\"a\":\"Origen\",\"q\":0} two",
		[]bool{true, false})
	want := "<p><b>Bede, AD 735, On Luke (to verse 4)</b></p><p> Text <i>one</i></p><p><b>Origen</b></p><p> two</p>"
	if got != want {
		t.Errorf("%q", got)
	}
}

func TestTranslatorsKeptByDate(t *testing.T) {
	dir := t.TempDir()
	table := `{"tr":[["M. Dods","1867",""],["J. Savage","1961",""],["","","Ante-Nicene Fathers vol. 1"],["A. Modern","",""],["C. D. Yonge","1854–55",""],["E. Sanford","1930",""],["L. Zucker","1933",""]]}`
	if err := os.WriteFile(filepath.Join(dir, "works.json"), []byte(table), 0o600); err != nil {
		t.Fatal(err)
	}
	keep, err := translators(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []bool{true, false, true, false, true, true, false}; !slices.Equal(keep, want) {
		t.Errorf("kept %v, want %v", keep, want)
	}
}
