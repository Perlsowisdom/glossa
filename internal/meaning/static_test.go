package meaning

import (
	"bytes"
	"os"
	"reflect"
	"testing"
)

func TestTokenizer(t *testing.T) {
	tok := NewTokenizer([]string{"[UNK]", "god", "so", "loved", "the", "world", ",", "!", "un", "##believ", "##able", "moise"})
	for _, c := range []struct {
		in   string
		want []int
	}{
		{"God so LOVED the world!", []int{1, 2, 3, 4, 5, 7}},
		{"so,world", []int{2, 6, 5}},      // punctuation splits words
		{"unbelievable", []int{8, 9, 10}}, // longest pieces first
		{"unbelievably", []int{0}},        // a word with an unknown piece is unknown as a whole
		{"Moïse\u0000\tso", []int{11, 2}}, // accents stripped, control characters dropped
	} {
		if got := tok.IDs(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("IDs(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestStaticRoundTripAndEmbed(t *testing.T) {
	vocab := []string{"[UNK]", "love", "joy", "bread"}
	rows := [][]float32{{9, 9, 9}, {1, 0, 0}, {0.8, 0.6, 0}, {0, 0, -2}}
	var buf bytes.Buffer
	if err := WriteStatic(&buf, Header{Name: "tiny", Version: "1", Licence: "MIT"}, vocab, rows); err != nil {
		t.Fatal(err)
	}
	m, err := ReadStatic(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "tiny" || m.Dim != 3 || m.Rows != 4 {
		t.Fatalf("header %+v", m.Header)
	}
	love, joy, bread := m.Embed("love"), m.Embed("joy"), m.Embed("bread")
	if s := Similarity(love, love); s < 0.999 {
		t.Errorf("self similarity %f", s)
	}
	if !(Similarity(love, joy) > Similarity(love, bread)) {
		t.Errorf("love~joy %f, love~bread %f", Similarity(love, joy), Similarity(love, bread))
	}
	if m.Embed("zzz") != nil { // only unknown words: no fingerprint
		t.Error("fingerprint for unknown words")
	}
	if got := m.Embed("love zzz"); Similarity(got, love) < 0.999 { // unknown words are left out
		t.Errorf("unknown word changed the fingerprint: %v", got)
	}
	if _, err := ReadStatic(bytes.NewReader([]byte("nope"))); err == nil {
		t.Error("read a file that is not a model")
	}
}

// TestRealModel checks a converted model's sense, when GLOSSA_MEANING_MODEL names one
// (cmd/glossa-models writes it); the models are not kept in the repository.
func TestRealModel(t *testing.T) {
	path := os.Getenv("GLOSSA_MEANING_MODEL")
	if path == "" {
		t.Skip("GLOSSA_MEANING_MODEL not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := ReadStatic(f)
	if err != nil {
		t.Fatal(err)
	}
	q := m.Embed("God keeps his promises")
	near := m.Embed("The Lord is faithful to all his promises")
	far := m.Embed("The price of barley rose in the market")
	if !(Similarity(q, near) > Similarity(q, far)+0.1) {
		t.Errorf("near %f, far %f", Similarity(q, near), Similarity(q, far))
	}
}
