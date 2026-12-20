package meaning

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"runtime"
	"strings"
	"sync"
)

// A BERT model file (kind "bert", used for all-MiniLM-L6-v2) starts like a static one: magic, header,
// vocabulary. Then come header.Tensors in order: a 2-D tensor as one float32 scale per row followed by
// its int8 values, anything else as float32 values. Fingerprints are the mean of the last layer's token
// vectors, scaled to length one, as sentence-transformers makes them.

// Tensor names one tensor of a BERT model file.
type Tensor struct {
	Name  string `json:"name"`
	Shape []int  `json:"shape"`
}

// BERTConfig is the shape of a BERT encoder.
type BERTConfig struct {
	Layers int     `json:"layers"`
	Heads  int     `json:"heads"`
	Eps    float64 `json:"eps"`
	MaxLen int     `json:"max_len"` // most tokens read, [CLS] and [SEP] included
}

type bertHeader struct {
	Header
	BERTConfig
	Tensors []Tensor `json:"tensors"`
}

type tensor struct {
	rows, cols int
	scales     []float32 // 2-D only
	q          []int8    // 2-D only
	f          []float32 // 1-D only
}

// BERT is a small transformer encoder run with 8-bit weights.
type BERT struct {
	Header
	BERTConfig
	tok      *Tokenizer
	cls, sep int
	t        map[string]*tensor
}

// NamedTensor is a tensor's name and float32 values, for WriteBERT.
type NamedTensor struct {
	Tensor
	Data []float32
}

func readHead(br *bufio.Reader, into any) ([]byte, error) {
	m := make([]byte, len(magic))
	if _, err := io.ReadFull(br, m); err != nil || string(m) != magic {
		return nil, errors.New("meaning: not a model file")
	}
	var n uint32
	if err := binary.Read(br, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	if n > 1<<20 {
		return nil, errors.New("meaning: model header too long")
	}
	raw := make([]byte, n)
	if _, err := io.ReadFull(br, raw); err != nil {
		return nil, err
	}
	return raw, json.Unmarshal(raw, into)
}

func readVocabLines(br *bufio.Reader, n int) ([]string, error) {
	vocab := make([]string, n)
	for i := range vocab {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		vocab[i] = strings.TrimSuffix(line, "\n")
	}
	return vocab, nil
}

// ReadBERT reads a BERT model file.
func ReadBERT(r io.Reader) (*BERT, error) {
	br := bufio.NewReader(r)
	var h bertHeader
	if _, err := readHead(br, &h); err != nil {
		return nil, err
	}
	if h.Kind != "bert" || h.Dim <= 0 || h.Heads <= 0 || h.Dim%h.Heads != 0 || h.Layers <= 0 || h.MaxLen < 3 || h.Vocab <= 0 || h.Vocab > 1<<20 {
		return nil, fmt.Errorf("meaning: unexpected model %+v", h.Header)
	}
	vocab, err := readVocabLines(br, h.Vocab)
	if err != nil {
		return nil, err
	}
	b := &BERT{Header: h.Header, BERTConfig: h.BERTConfig, tok: NewTokenizer(vocab), t: map[string]*tensor{}}
	for _, d := range h.Tensors {
		t := &tensor{}
		switch len(d.Shape) {
		case 2:
			t.rows, t.cols = d.Shape[0], d.Shape[1]
			if t.rows <= 0 || t.cols <= 0 || t.rows*t.cols > 1<<26 {
				return nil, fmt.Errorf("meaning: tensor %s is too big", d.Name)
			}
			t.scales, t.q = make([]float32, t.rows), make([]int8, t.rows*t.cols)
			if err := binary.Read(br, binary.LittleEndian, t.scales); err != nil {
				return nil, err
			}
			if err := binary.Read(br, binary.LittleEndian, t.q); err != nil {
				return nil, err
			}
		case 1:
			if d.Shape[0] <= 0 || d.Shape[0] > 1<<20 {
				return nil, fmt.Errorf("meaning: tensor %s is too big", d.Name)
			}
			t.cols, t.f = d.Shape[0], make([]float32, d.Shape[0])
			if err := binary.Read(br, binary.LittleEndian, t.f); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("meaning: tensor %s has %d dimensions", d.Name, len(d.Shape))
		}
		b.t[d.Name] = t
	}
	var ok bool
	if b.cls, ok = b.tok.ids["[CLS]"]; !ok {
		return nil, errors.New("meaning: no [CLS] token")
	}
	if b.sep, ok = b.tok.ids["[SEP]"]; !ok {
		return nil, errors.New("meaning: no [SEP] token")
	}
	return b, b.check()
}

// check makes sure every tensor the encoder uses is there with the right shape, so Embed cannot fail.
// rows is the least number of rows (a table may have more, as position embeddings do); 0 means 1-D.
func (b *BERT) check() error {
	d, ffn := b.Dim, 0
	if t := b.t["encoder.layer.0.intermediate.dense.weight"]; t != nil {
		ffn = t.rows
	}
	type shape struct{ rows, cols int }
	need := map[string]shape{
		"embeddings.word_embeddings.weight": {b.Vocab, d}, "embeddings.position_embeddings.weight": {b.MaxLen, d},
		"embeddings.token_type_embeddings.weight": {1, d}, "embeddings.LayerNorm.weight": {0, d}, "embeddings.LayerNorm.bias": {0, d},
	}
	for l := range b.Layers {
		p := fmt.Sprintf("encoder.layer.%d.", l)
		for _, n := range []string{"attention.self.query", "attention.self.key", "attention.self.value", "attention.output.dense"} {
			need[p+n+".weight"], need[p+n+".bias"] = shape{d, d}, shape{0, d}
		}
		need[p+"intermediate.dense.weight"], need[p+"intermediate.dense.bias"] = shape{max(ffn, 1), d}, shape{0, ffn}
		need[p+"output.dense.weight"], need[p+"output.dense.bias"] = shape{d, ffn}, shape{0, d}
		for _, n := range []string{"attention.output.LayerNorm", "output.LayerNorm"} {
			need[p+n+".weight"], need[p+n+".bias"] = shape{0, d}, shape{0, d}
		}
	}
	for name, want := range need {
		t := b.t[name]
		ok := t != nil && t.cols == want.cols && (want.rows == 0) == (t.q == nil) && t.rows >= want.rows
		if ok && want.rows > 0 && !strings.HasPrefix(name, "embeddings.") {
			ok = t.rows == want.rows // a layer's weights are exactly their size
		}
		if !ok {
			return fmt.Errorf("meaning: tensor %s is missing or the wrong shape", name)
		}
	}
	return nil
}

// WriteBERT writes a BERT model file: 2-D tensors in 8 bits, one scale per row, the rest as float32.
func WriteBERT(w io.Writer, h Header, c BERTConfig, vocab []string, tensors []NamedTensor) error {
	bh := bertHeader{Header: h, BERTConfig: c}
	bh.Kind, bh.Vocab = "bert", len(vocab)
	for _, t := range tensors {
		bh.Tensors = append(bh.Tensors, t.Tensor)
	}
	raw, err := json.Marshal(bh)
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
	for _, t := range tensors {
		if len(t.Shape) != 2 {
			binary.Write(bw, binary.LittleEndian, t.Data)
			continue
		}
		rows, cols := t.Shape[0], t.Shape[1]
		scales, q := make([]float32, rows), make([]int8, rows*cols)
		for i := range rows {
			var top float32
			for _, x := range t.Data[i*cols : (i+1)*cols] {
				top = max(top, float32(math.Abs(float64(x))))
			}
			scales[i] = top / 127
			for j, x := range t.Data[i*cols : (i+1)*cols] {
				if top > 0 {
					q[i*cols+j] = int8(math.Round(float64(x / scales[i])))
				}
			}
		}
		binary.Write(bw, binary.LittleEndian, scales)
		binary.Write(bw, binary.LittleEndian, q)
	}
	return bw.Flush()
}

// Embed is text's fingerprint: Dim numbers of length one.
func (b *BERT) Embed(text string) []float32 {
	ids := append([]int{b.cls}, b.tok.IDs(text)...)
	if len(ids) > b.MaxLen-1 {
		ids = ids[:b.MaxLen-1]
	}
	ids = append(ids, b.sep)
	n, d := len(ids), b.Dim
	x := make([]float32, n*d)
	word, pos, typ := b.t["embeddings.word_embeddings.weight"], b.t["embeddings.position_embeddings.weight"], b.t["embeddings.token_type_embeddings.weight"]
	for i, id := range ids {
		if id < 0 {
			id = b.tok.unk
		}
		row := x[i*d : (i+1)*d]
		word.addRow(id, row)
		pos.addRow(i, row)
		typ.addRow(0, row)
	}
	b.norm(x, "embeddings.LayerNorm")
	for l := range b.Layers {
		x = b.layer(x, n, fmt.Sprintf("encoder.layer.%d.", l))
	}
	out := make([]float32, d)
	for i := range n {
		for j, v := range x[i*d : (i+1)*d] {
			out[j] += v
		}
	}
	return unit(out)
}

func (t *tensor) addRow(i int, dst []float32) {
	sc := t.scales[i]
	for j, q := range t.q[i*t.cols : (i+1)*t.cols] {
		dst[j] += float32(q) * sc
	}
}

// norm is LayerNorm of each token's vector, in place.
func (b *BERT) norm(x []float32, name string) {
	g, beta, d := b.t[name+".weight"].f, b.t[name+".bias"].f, b.Dim
	for i := 0; i < len(x); i += d {
		row := x[i : i+d]
		var mean, vari float64
		for _, v := range row {
			mean += float64(v)
		}
		mean /= float64(d)
		for _, v := range row {
			vari += (float64(v) - mean) * (float64(v) - mean)
		}
		inv := 1 / math.Sqrt(vari/float64(d)+b.Eps)
		for j, v := range row {
			row[j] = float32((float64(v)-mean)*inv)*g[j] + beta[j]
		}
	}
}

// linear is x (n rows of t.cols) times the weight's transpose plus the bias, spread over the processors.
func (b *BERT) linear(x []float32, n int, name string) []float32 {
	w, bias := b.t[name+".weight"], b.t[name+".bias"].f
	in, out := w.cols, w.rows
	y := make([]float32, n*out)
	workers := min(runtime.NumCPU(), out)
	var wg sync.WaitGroup
	for k := range workers {
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			for o := lo; o < hi; o++ {
				row, sc := w.q[o*in:(o+1)*in], w.scales[o]
				for i := range n {
					xi := x[i*in : (i+1)*in]
					var sum float32
					for j, q := range row {
						sum += xi[j] * float32(q)
					}
					y[i*out+o] = sum*sc + bias[o]
				}
			}
		}(k*out/workers, (k+1)*out/workers)
	}
	wg.Wait()
	return y
}

func (b *BERT) layer(x []float32, n int, p string) []float32 {
	d, heads := b.Dim, b.Heads
	hd := d / heads
	q := b.linear(x, n, p+"attention.self.query")
	k := b.linear(x, n, p+"attention.self.key")
	v := b.linear(x, n, p+"attention.self.value")
	ctx := make([]float32, n*d)
	scale := float32(1 / math.Sqrt(float64(hd)))
	att := make([]float32, n)
	for h := range heads {
		o := h * hd
		for i := range n {
			top := float32(math.Inf(-1))
			for j := range n {
				var s float32
				for c := range hd {
					s += q[i*d+o+c] * k[j*d+o+c]
				}
				att[j] = s * scale
				top = max(top, att[j])
			}
			var sum float32
			for j := range n {
				att[j] = float32(math.Exp(float64(att[j] - top)))
				sum += att[j]
			}
			for j := range n {
				a := att[j] / sum
				for c := range hd {
					ctx[i*d+o+c] += a * v[j*d+o+c]
				}
			}
		}
	}
	a := b.linear(ctx, n, p+"attention.output.dense")
	for i := range a {
		a[i] += x[i]
	}
	b.norm(a, p+"attention.output.LayerNorm")
	f := b.linear(a, n, p+"intermediate.dense")
	for i, v := range f {
		f[i] = float32(0.5 * float64(v) * (1 + math.Erf(float64(v)/math.Sqrt2)))
	}
	o := b.linear(f, n, p+"output.dense")
	for i := range o {
		o[i] += a[i]
	}
	b.norm(o, p+"output.LayerNorm")
	return o
}
