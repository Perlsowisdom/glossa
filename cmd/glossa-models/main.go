// glossa-models converts a pinned original model into the 8-bit model file Glossa downloads from its
// models release (ADR 0030). It is a tool for the people who publish that release, not part of the app.
//
//	go run ./cmd/glossa-models -dir <folder with model.safetensors and tokenizer.json> \
//	    -name potion-base-8M -version <revision> -licence MIT -out potion-base-8M.glsm
//
// A BERT model (a folder with config.json, such as all-MiniLM-L6-v2) is written as a "bert" model file.
package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/meaning"
)

func main() {
	dir := flag.String("dir", "", "folder holding the original model.safetensors and tokenizer.json")
	h := meaning.Header{}
	flag.StringVar(&h.Name, "name", "", "model name")
	flag.StringVar(&h.Version, "version", "", "the original's pinned revision")
	flag.StringVar(&h.Licence, "licence", "", "the original's licence")
	out := flag.String("out", "", "model file to write")
	flag.Parse()
	if err := run(*dir, h, *out); err != nil {
		fmt.Fprintln(os.Stderr, "glossa-models:", err)
		os.Exit(1)
	}
}

func run(dir string, h meaning.Header, out string) error {
	if dir == "" || out == "" || h.Name == "" || h.Version == "" || h.Licence == "" {
		return errors.New("-dir, -name, -version, -licence and -out are all needed")
	}
	vocab, err := readVocab(filepath.Join(dir, "tokenizer.json"))
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err == nil {
		return runBERT(dir, h, vocab, out)
	}
	rows, err := readTable(filepath.Join(dir, "model.safetensors"), "embeddings")
	if err != nil {
		return err
	}
	if len(rows) != len(vocab) {
		return fmt.Errorf("%d rows for %d tokens", len(rows), len(vocab))
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := meaning.WriteStatic(f, h, vocab, rows); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// readVocab is tokenizer.json's WordPiece vocabulary, in id order.
func readVocab(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var t struct {
		Model struct {
			Type  string         `json:"type"`
			Vocab map[string]int `json:"vocab"`
		} `json:"model"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	if t.Model.Type != "WordPiece" {
		return nil, fmt.Errorf("tokenizer is %s, not WordPiece", t.Model.Type)
	}
	vocab := make([]string, len(t.Model.Vocab))
	for w, id := range t.Model.Vocab {
		if id < 0 || id >= len(vocab) || vocab[id] != "" {
			return nil, fmt.Errorf("token ids are not 0 to %d", len(vocab)-1)
		}
		vocab[id] = w
	}
	return vocab, nil
}

// runBERT converts a BERT encoder: every float32 tensor but the unused pooler, in name order.
func runBERT(dir string, h meaning.Header, vocab []string, out string) error {
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		return err
	}
	var cfg struct {
		Layers int     `json:"num_hidden_layers"`
		Heads  int     `json:"num_attention_heads"`
		Hidden int     `json:"hidden_size"`
		Eps    float64 `json:"layer_norm_eps"`
		Act    string  `json:"hidden_act"`
		Vocab  int     `json:"vocab_size"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	if cfg.Act != "gelu" || cfg.Vocab != len(vocab) {
		return fmt.Errorf("config: activation %q, %d tokens for %d in the vocabulary", cfg.Act, cfg.Vocab, len(vocab))
	}
	all, err := readAll(filepath.Join(dir, "model.safetensors"))
	if err != nil {
		return err
	}
	var tensors []meaning.NamedTensor
	for _, t := range all {
		if !strings.HasPrefix(t.Name, "pooler.") {
			tensors = append(tensors, t)
		}
	}
	h.Dim = cfg.Hidden
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	// sentence-transformers reads at most 256 tokens of a text with this model.
	c := meaning.BERTConfig{Layers: cfg.Layers, Heads: cfg.Heads, Eps: cfg.Eps, MaxLen: 256}
	if err := meaning.WriteBERT(f, h, c, vocab, tensors); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// readAll reads every float32 tensor of a safetensors file, sorted by name.
func readAll(path string) ([]meaning.NamedTensor, error) {
	raw, header, n, err := safetensors(path)
	if err != nil {
		return nil, err
	}
	var out []meaning.NamedTensor
	for name, rawT := range header {
		var t struct {
			Dtype   string   `json:"dtype"`
			Shape   []int    `json:"shape"`
			Offsets [2]int64 `json:"data_offsets"`
		}
		if json.Unmarshal(rawT, &t) != nil || t.Dtype != "F32" {
			continue // __metadata__, position_ids
		}
		size := int64(4)
		for _, d := range t.Shape {
			size *= int64(d)
		}
		data := raw[8+n:]
		if t.Offsets[0] < 0 || t.Offsets[1]-t.Offsets[0] != size || t.Offsets[1] > int64(len(data)) {
			return nil, fmt.Errorf("tensor %s: bad offsets", name)
		}
		data = data[t.Offsets[0]:t.Offsets[1]]
		vals := make([]float32, size/4)
		for i := range vals {
			vals[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
		}
		out = append(out, meaning.NamedTensor{Tensor: meaning.Tensor{Name: name, Shape: t.Shape}, Data: vals})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func safetensors(path string) ([]byte, map[string]json.RawMessage, uint64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, 0, err
	}
	if len(raw) < 8 {
		return nil, nil, 0, errors.New("safetensors file too short")
	}
	n := binary.LittleEndian.Uint64(raw)
	if n > uint64(len(raw)-8) {
		return nil, nil, 0, errors.New("safetensors header too long")
	}
	var header map[string]json.RawMessage
	if err := json.Unmarshal(raw[8:8+n], &header); err != nil {
		return nil, nil, 0, err
	}
	return raw, header, n, nil
}

// readTable reads one 2-D float32 tensor from a safetensors file: an 8-byte header length, a JSON
// header, then the data.
func readTable(path, name string) ([][]float32, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 8 {
		return nil, errors.New("safetensors file too short")
	}
	n := binary.LittleEndian.Uint64(raw)
	if n > uint64(len(raw)-8) {
		return nil, errors.New("safetensors header too long")
	}
	var header map[string]json.RawMessage
	if err := json.Unmarshal(raw[8:8+n], &header); err != nil {
		return nil, err
	}
	var t struct {
		Dtype   string   `json:"dtype"`
		Shape   []int    `json:"shape"`
		Offsets [2]int64 `json:"data_offsets"`
	}
	if err := json.Unmarshal(header[name], &t); err != nil {
		return nil, fmt.Errorf("tensor %s: %w", name, err)
	}
	if t.Dtype != "F32" || len(t.Shape) != 2 {
		return nil, fmt.Errorf("tensor %s is %s %v, not a 2-D F32 table", name, t.Dtype, t.Shape)
	}
	data := raw[8+n:]
	size := int64(t.Shape[0]) * int64(t.Shape[1]) * 4
	if t.Offsets[0] < 0 || t.Offsets[1]-t.Offsets[0] != size || t.Offsets[1] > int64(len(data)) {
		return nil, fmt.Errorf("tensor %s: bad offsets", name)
	}
	data = data[t.Offsets[0]:t.Offsets[1]]
	rows := make([][]float32, t.Shape[0])
	for i := range rows {
		rows[i] = make([]float32, t.Shape[1])
		for j := range rows[i] {
			rows[i][j] = math.Float32frombits(binary.LittleEndian.Uint32(data[(i*t.Shape[1]+j)*4:]))
		}
	}
	return rows, nil
}
