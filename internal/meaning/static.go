package meaning

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

// A model file (.glsm) holds an embedding table as 8-bit numbers with one scale per row:
//
//	"GLSM1\n", a little-endian uint32 header length, the header as JSON,
//	the vocabulary as one token per line (header.Vocab lines),
//	header.Rows float32 scales, then header.Rows*header.Dim int8 values.
//
// A row's value i is int8[i] * scale. The converter (cmd/glossa-models) writes it.
const magic = "GLSM1\n"

// Header describes a model file.
type Header struct {
	Name    string `json:"name"`    // e.g. potion-base-8M
	Version string `json:"version"` // the original's pinned revision
	Kind    string `json:"kind"`    // static
	Dim     int    `json:"dim"`
	Rows    int    `json:"rows"`
	Vocab   int    `json:"vocab"`
	Licence string `json:"licence"`
}

// Static is a static embedding model (Model2Vec): a text's fingerprint is the average of its
// tokens' rows, scaled to length one.
type Static struct {
	Header
	tok    *Tokenizer
	scales []float32
	values []int8
}

// maxTokens is how many tokens of a text are read, as Model2Vec does by default.
const maxTokens = 512

// ReadStatic reads a static model file.
func ReadStatic(r io.Reader) (*Static, error) {
	br := bufio.NewReader(r)
	m := make([]byte, len(magic))
	if _, err := io.ReadFull(br, m); err != nil || string(m) != magic {
		return nil, errors.New("meaning: not a model file")
	}
	var n uint32
	if err := binary.Read(br, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	if n > 1<<16 {
		return nil, errors.New("meaning: model header too long")
	}
	raw := make([]byte, n)
	if _, err := io.ReadFull(br, raw); err != nil {
		return nil, err
	}
	s := &Static{}
	if err := json.Unmarshal(raw, &s.Header); err != nil {
		return nil, err
	}
	if s.Kind != "static" || s.Dim <= 0 || s.Rows <= 0 || s.Rows > 1<<22 || s.Dim > 4096 || s.Vocab != s.Rows {
		return nil, fmt.Errorf("meaning: unexpected model %+v", s.Header)
	}
	vocab := make([]string, s.Vocab)
	for i := range vocab {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		vocab[i] = strings.TrimSuffix(line, "\n")
	}
	s.scales = make([]float32, s.Rows)
	if err := binary.Read(br, binary.LittleEndian, s.scales); err != nil {
		return nil, err
	}
	s.values = make([]int8, s.Rows*s.Dim)
	if err := binary.Read(br, binary.LittleEndian, s.values); err != nil {
		return nil, err
	}
	s.tok = NewTokenizer(vocab)
	return s, nil
}

// WriteStatic writes a model file from float rows, one per vocabulary token.
func WriteStatic(w io.Writer, h Header, vocab []string, rows [][]float32) error {
	h.Kind, h.Rows, h.Vocab = "static", len(rows), len(vocab)
	if len(rows) != len(vocab) || len(rows) == 0 {
		return errors.New("meaning: one row per token is needed")
	}
	h.Dim = len(rows[0])
	raw, err := json.Marshal(h)
	if err != nil {
		return err
	}
	bw := bufio.NewWriter(w)
	bw.WriteString(magic)
	binary.Write(bw, binary.LittleEndian, uint32(len(raw)))
	bw.Write(raw)
	for _, v := range vocab {
		if strings.Contains(v, "\n") {
			return fmt.Errorf("meaning: token %q has a line break", v)
		}
		bw.WriteString(v + "\n")
	}
	values := make([]int8, 0, len(rows)*h.Dim)
	scales := make([]float32, len(rows))
	for i, row := range rows {
		if len(row) != h.Dim {
			return errors.New("meaning: rows differ in length")
		}
		var top float32
		for _, x := range row {
			top = max(top, float32(math.Abs(float64(x))))
		}
		scales[i] = top / 127
		for _, x := range row {
			q := int8(0)
			if top > 0 {
				q = int8(math.Round(float64(x / scales[i])))
			}
			values = append(values, q)
		}
	}
	binary.Write(bw, binary.LittleEndian, scales)
	binary.Write(bw, binary.LittleEndian, values)
	return bw.Flush()
}

// Embed is text's fingerprint: Dim numbers of length one, or nil when no token is known.
func (s *Static) Embed(text string) []float32 {
	ids := s.tok.IDs(text)
	out := make([]float32, s.Dim)
	n := 0
	for _, id := range ids {
		if id < 0 || id == s.tok.unk {
			continue // Model2Vec leaves unknown words out
		}
		if n == maxTokens {
			break
		}
		n++
		row, sc := s.values[id*s.Dim:(id+1)*s.Dim], s.scales[id]
		for i, q := range row {
			out[i] += float32(q) * sc
		}
	}
	if n == 0 {
		return nil
	}
	return unit(out)
}

// unit scales v to length one.
func unit(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return v
	}
	inv := float32(1 / math.Sqrt(sum))
	for i := range v {
		v[i] *= inv
	}
	return v
}

// Similarity is the cosine similarity of two fingerprints of length one: 1 is the same meaning.
func Similarity(a, b []float32) float32 {
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
