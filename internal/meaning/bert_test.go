package meaning

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"

	"go.uber.org/goleak"
)

// tinyBERT is a random two-layer encoder in the model-file format.
func tinyBERT(t *testing.T, drop string) []byte {
	t.Helper()
	r := rand.New(rand.NewSource(1))
	const d, ffn = 8, 16
	vocab := []string{"[PAD]", "[UNK]", "[CLS]", "[SEP]", "love", "joy", "bread"}
	var ts []NamedTensor
	add := func(name string, shape ...int) {
		if name == drop {
			return
		}
		n := 1
		for _, s := range shape {
			n *= s
		}
		data := make([]float32, n)
		for i := range data {
			data[i] = float32(r.NormFloat64() * 0.3)
		}
		ts = append(ts, NamedTensor{Tensor{name, shape}, data})
	}
	add("embeddings.word_embeddings.weight", len(vocab), d)
	add("embeddings.position_embeddings.weight", 16, d)
	add("embeddings.token_type_embeddings.weight", 2, d)
	add("embeddings.LayerNorm.weight", d)
	add("embeddings.LayerNorm.bias", d)
	for l := range 2 {
		p := fmt.Sprintf("encoder.layer.%d.", l)
		for _, n := range []string{"attention.self.query", "attention.self.key", "attention.self.value", "attention.output.dense"} {
			add(p+n+".weight", d, d)
			add(p+n+".bias", d)
		}
		add(p+"intermediate.dense.weight", ffn, d)
		add(p+"intermediate.dense.bias", ffn)
		add(p+"output.dense.weight", d, ffn)
		add(p+"output.dense.bias", d)
		for _, n := range []string{"attention.output.LayerNorm", "output.LayerNorm"} {
			add(p+n+".weight", d)
			add(p+n+".bias", d)
		}
	}
	var buf bytes.Buffer
	if err := WriteBERT(&buf, Header{Name: "tiny", Dim: d}, BERTConfig{Layers: 2, Heads: 2, Eps: 1e-12, MaxLen: 16}, vocab, ts); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBERTEmbed(t *testing.T) {
	defer goleak.VerifyNone(t)
	b, err := ReadBERT(bytes.NewReader(tinyBERT(t, "")))
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("love joy ", 40) // more tokens than MaxLen: cut, not a crash
	for _, text := range []string{"love", "joy and bread", "", long} {
		v := b.Embed(text)
		var n float32
		for _, x := range v {
			n += x * x
		}
		if len(v) != 8 || n < 0.999 || n > 1.001 {
			t.Fatalf("Embed(%q) = %v", text[:min(10, len(text))], v)
		}
	}
	if !reflect.DeepEqual(b.Embed("joy"), b.Embed("joy")) {
		t.Fatal("Embed is not repeatable")
	}
	if _, err := ReadBERT(bytes.NewReader(tinyBERT(t, "encoder.layer.1.output.dense.bias"))); err == nil {
		t.Fatal("a model with a missing tensor was accepted")
	}
}

// TestBERTMatchesReference compares with float32 numpy run on the original weights. It runs only with
// GLOSSA_MINILM_MODEL (a converted file) and GLOSSA_MINILM_REF (the reference's JSON).
func TestBERTMatchesReference(t *testing.T) {
	path, refPath := os.Getenv("GLOSSA_MINILM_MODEL"), os.Getenv("GLOSSA_MINILM_REF")
	if path == "" || refPath == "" {
		t.Skip("GLOSSA_MINILM_MODEL and GLOSSA_MINILM_REF are not set")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, err := ReadBERT(f)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(refPath)
	if err != nil {
		t.Fatal(err)
	}
	var ref []struct {
		Text string    `json:"text"`
		IDs  []int     `json:"ids"`
		Vec  []float32 `json:"vec"`
	}
	if err := json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	for _, r := range ref {
		ids := append(append([]int{b.cls}, b.tok.IDs(r.Text)...), b.sep)
		if !reflect.DeepEqual(ids, r.IDs) {
			t.Errorf("%q: tokens %v, reference %v", r.Text, ids, r.IDs)
		}
		if c := Similarity(b.Embed(r.Text), r.Vec); c < 0.99 {
			t.Errorf("%q: cosine with the reference %.4f", r.Text, c)
		} else {
			t.Logf("%q: cosine %.5f", r.Text, c)
		}
	}
}
