package meaning

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// Model is one downloadable model file, checked by its SHA-256 before it is kept (ADR 0030).
type Model struct {
	Level  string // the level that needs it
	File   string
	Size   int64
	SHA256 string
}

// ReleaseURL is the models-1 release of Glossa's own repository.
const ReleaseURL = "https://github.com/Perlsowisdom/glossa/releases/download/models-1/"

// Levels, from least to most.
const (
	Off    = "off"
	Quick  = "quick"
	Better = "better"
)

// Models is every model Glossa offers, one per level, each level needing the ones before it.
var Models = []Model{
	{Level: Quick, File: "potion-base-8M.glsm", Size: 7897127,
		SHA256: "5f2e6539e97a20843479859077764022f7f90119ae0aff7e13c774f582759fb9"},
	{Level: Better, File: "all-MiniLM-L6-v2.glsm", Size: 23103249,
		SHA256: "0b7663bdeb4e6aad29333f53c134c1cd2c2ab723c40977166a111f4799bfab96"},
}

// levelOf is the highest level whose models are all in dir.
func levelOf(dir string, models []Model) string {
	level := Off
	for _, m := range models {
		if _, err := os.Stat(filepath.Join(dir, m.File)); err != nil {
			return level
		}
		level = m.Level
	}
	return level
}

// download fetches m from base into dir, keeping it only when its size and SHA-256 match.
func download(ctx context.Context, client *http.Client, base, dir string, m Model) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+m.File, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", m.File, resp.Status)
	}
	tmp, err := os.CreateTemp(dir, m.File+".*.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, m.Size+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n != m.Size || hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		return errors.New("the downloaded model is not the expected file; nothing was kept")
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, m.File))
}
