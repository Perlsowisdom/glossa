package meaning

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

// Fingerprints are kept under meaning/<model>/ so a search after a restart does not remake them:
// one file per Bible (<module>.prints) and one for notes (notes.prints). They are never synced.
const printsMagic = "GLMP1\n"

type printsHeader struct {
	Model   string `json:"model"`             // SHA-256 of the model that made them
	Created int64  `json:"created,omitempty"` // the Bible's created_at: a reinstalled Bible is fingerprinted again
	Dim     int    `json:"dim"`
}

type print struct {
	id, end verse.ID
	vec     []int8
}

type notePrint struct {
	hash  [32]byte
	title string
	vec   []int8
}

func (s *Service) printsDir() string {
	return filepath.Join(s.Dir, strings.TrimSuffix(s.Models[0].File, ".glsm"))
}

// readPrints opens a fingerprint file and checks its header; a missing or stale file gives nil, nil.
func readPrints(path string, want printsHeader, each func(r *bufio.Reader) error) (bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	magic := make([]byte, len(printsMagic))
	if _, err := io.ReadFull(r, magic); err != nil || string(magic) != printsMagic {
		return false, nil
	}
	line, err := r.ReadBytes('\n')
	var h printsHeader
	if err != nil || json.Unmarshal(line, &h) != nil || h != want {
		return false, nil
	}
	for {
		if _, err := r.Peek(1); err == io.EOF {
			return true, nil
		}
		if err := each(r); err != nil {
			return false, nil // a damaged file is remade
		}
	}
}

// writePrints writes to a temporary file first, so a crash never leaves half a file.
func writePrints(path string, h printsHeader, body func(w *bufio.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	w := bufio.NewWriter(tmp)
	head, _ := json.Marshal(h)
	w.WriteString(printsMagic)
	w.Write(append(head, '\n'))
	err = body(w)
	if err == nil {
		err = w.Flush()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func readVec(r *bufio.Reader, dim int) ([]int8, error) {
	b := make([]byte, dim)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	v := make([]int8, dim)
	for i, x := range b {
		v[i] = int8(x)
	}
	return v, nil
}

func writeVec(w *bufio.Writer, v []int8) {
	for _, x := range v {
		w.WriteByte(byte(x))
	}
}

// baseBible is the Bible whose fingerprints stand for every translation: the one named, or the first English one.
func (s *Service) baseBible(id string) (string, error) {
	if id != "" || s.Bibles == nil {
		return id, nil
	}
	metas, err := s.Bibles.List()
	if err != nil {
		return "", err
	}
	for _, m := range metas {
		if _, orig := bible.OriginalTestament(m); m.Kind == bible.KindBible && !orig && strings.HasPrefix(m.Language, "en") {
			return m.ID, nil
		}
	}
	return "", nil
}

// versePrints fingerprints one Bible, or reads the fingerprints made before.
func (s *Service) versePrints(ctx context.Context, id string) ([]print, error) {
	if p, ok := s.verses[id]; ok {
		return p, nil
	}
	m, err := s.Bibles.Get(id)
	if err != nil {
		return nil, err
	}
	h := printsHeader{Model: s.Models[0].SHA256, Created: m.CreatedAt, Dim: s.model.Dim}
	path := filepath.Join(s.printsDir(), id+".prints")
	var prints []print
	ok, err := readPrints(path, h, func(r *bufio.Reader) error {
		var ids [2]int32
		if err := binary.Read(r, binary.LittleEndian, &ids); err != nil {
			return err
		}
		vec, err := readVec(r, h.Dim)
		prints = append(prints, print{id: verse.ID(ids[0]), end: verse.ID(ids[1]), vec: vec})
		return err
	})
	if err != nil {
		return nil, err
	}
	if !ok {
		vs, err := m.Read(ctx, verse.Range{Start: 0, End: math.MaxInt32})
		if err != nil {
			return nil, err
		}
		prints = make([]print, 0, len(vs))
		for _, v := range vs {
			if vec := quantize(s.model.Embed(v.Text)); vec != nil {
				prints = append(prints, print{id: v.ID, end: v.End, vec: vec})
			}
		}
		err = writePrints(path, h, func(w *bufio.Writer) error {
			for _, p := range prints {
				binary.Write(w, binary.LittleEndian, [2]int32{int32(p.id), int32(p.end)})
				writeVec(w, p.vec)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if s.verses == nil {
		s.verses = map[string][]print{}
	}
	s.verses[id] = prints
	return prints, nil
}

// notePrints fingerprints the notes that are new or changed since the last search, and saves the set when it changed.
func (s *Service) notePrints(ctx context.Context, env *command.Env) (map[string]notePrint, error) {
	h := printsHeader{Model: s.Models[0].SHA256, Dim: s.model.Dim}
	path := filepath.Join(s.printsDir(), "notes.prints")
	if s.notes == nil {
		s.notes = map[string]notePrint{}
		_, err := readPrints(path, h, func(r *bufio.Reader) error {
			var n uint16
			if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
				return err
			}
			id := make([]byte, n)
			var p notePrint
			if _, err := io.ReadFull(r, id); err != nil {
				return err
			}
			if _, err := io.ReadFull(r, p.hash[:]); err != nil {
				return err
			}
			vec, err := readVec(r, h.Dim)
			p.vec = vec
			s.notes[string(id)] = p
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	rows, err := env.Store.Query(ctx, `SELECT id, COALESCE(title, ''), body_md FROM notes WHERE deleted_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	next := map[string]notePrint{}
	changed := false
	for rows.Next() {
		var id, title, body string
		if err := rows.Scan(&id, &title, &body); err != nil {
			return nil, err
		}
		h := sha256.Sum256([]byte(title + "\n" + body))
		p, ok := s.notes[id]
		if !ok || p.hash != h {
			p, changed = notePrint{hash: h, vec: quantize(s.model.Embed(title + "\n" + body))}, true
		}
		p.title = noteLabel(title, body)
		if p.vec != nil {
			next[id] = p
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if changed || len(next) != len(s.notes) {
		err = writePrints(path, h, func(w *bufio.Writer) error {
			for id, p := range next {
				binary.Write(w, binary.LittleEndian, uint16(len(id)))
				w.WriteString(id)
				w.Write(p.hash[:])
				writeVec(w, p.vec)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	s.notes = next
	return next, nil
}

// noteLabel is a note's title, or the start of its text when it has none.
func noteLabel(title, body string) string {
	if strings.TrimSpace(title) != "" {
		return title
	}
	body = strings.Join(strings.Fields(body), " ")
	if r := []rune(body); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return body
}

// quantize keeps a unit vector in 8 bits: 127 stands for 1.
func quantize(v []float32) []int8 {
	if v == nil {
		return nil
	}
	out := make([]int8, len(v))
	for i, x := range v {
		out[i] = int8(math.Round(float64(x) * 127))
	}
	return out
}

func dot(a, b []int8) float64 {
	var sum int32
	for i := range a {
		sum += int32(a[i]) * int32(b[i])
	}
	return float64(sum) / (127 * 127)
}
