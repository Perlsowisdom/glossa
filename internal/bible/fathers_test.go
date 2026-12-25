package bible

import "testing"

func TestLabelExcerpts(t *testing.T) {
	got := labelExcerpts("\x1e{\"a\":\"Bede\",\"y\":735,\"src\":\"On Luke\",\"mt\":true,\"q\":4} Text <i>one</i>\x1e{\"a\":\"Jerome\"} two")
	want := "<p><b>Bede, AD 735, On Luke [AI translation]</b></p><p> Text <i>one</i></p><p><b>Jerome</b></p><p> two</p>"
	if got != want {
		t.Errorf("%q", got)
	}
}
