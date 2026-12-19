package meaning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/store"
)

const osis = `<?xml version="1.0" encoding="UTF-8"?>
<osis xmlns="http://www.bibletechnologies.net/2003/OSIS/namespace">
<osisText osisIDWork="T" xml:lang="en"><header><work osisWork="T"><title>Test</title></work></header>
<div type="book" osisID="John"><chapter osisID="John.6">
<verse osisID="John.6.35">I am the bread of life.</verse>
<verse osisID="John.6.36">Joy and love to you.</verse>
</chapter></div></osisText></osis>`

func TestLevelsDownloadAndSearch(t *testing.T) {
	ctx := context.Background()
	var model bytes.Buffer
	vocab := []string{"[UNK]", "bread", "loaf", "joy", "love", "gladness"}
	rows := [][]float32{{0, 0, 0}, {1, 0.1, 0}, {0.9, 0.2, 0}, {0, 1, 0}, {0.1, 1, 0}, {0, 0.9, 0.1}}
	if err := WriteStatic(&model, Header{Name: "tiny", Version: "1", Licence: "MIT"}, vocab, rows); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(model.Bytes())
	serve := model.Bytes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(serve) }))
	defer srv.Close()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "t.osis"), []byte(osis), 0o644); err != nil {
		t.Fatal(err)
	}
	bibles := bible.NewLibrary(filepath.Join(dir, "modules"))
	defer bibles.Close()
	if _, _, err := bibles.Install(ctx, bible.InstallOptions{Path: filepath.Join(dir, "t.osis"), ID: "t", Language: "en"}); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	env := &command.Env{Store: st}
	r := command.NewRegistry()
	core.Register(r)
	s := &Service{Dir: filepath.Join(dir, "meaning"), Base: srv.URL + "/", HTTP: srv.Client(), Bibles: bibles,
		Models: []Model{{Level: Quick, File: "tiny.glsm", Size: int64(model.Len()), SHA256: hex.EncodeToString(sum[:])}}}
	s.Register(r)
	run := func(id, params string, out any) error {
		res, err := r.Run(ctx, env, id, json.RawMessage(params))
		if err == nil && out != nil {
			b, _ := json.Marshal(res)
			err = json.Unmarshal(b, out)
		}
		return err
	}
	if err := run("note.create", `{"title":"Gladness","body":"gladness"}`, nil); err != nil {
		t.Fatal(err)
	}

	var cerr *command.Error
	if err := run("search.meaning", `{"q":"loaf"}`, nil); !errors.As(err, &cerr) || cerr.Code != "unavailable" {
		t.Fatalf("search while off: %v", err)
	}
	serve = append([]byte{1}, model.Bytes()[1:]...) // same size, wrong bytes
	if err := run("meaning.set_level", `{"level":"quick"}`, nil); err == nil {
		t.Fatal("a file with the wrong checksum was accepted")
	}
	if got := levelOf(s.Dir, s.Models); got != Off {
		t.Fatalf("after a bad download the level is %s", got)
	}
	serve = model.Bytes()
	var info LevelInfo
	if err := run("meaning.set_level", `{"level":"quick"}`, &info); err != nil || info.Level != Quick {
		t.Fatalf("set quick: %+v %v", info, err)
	}

	var res []Result
	if err := run("search.meaning", `{"q":"a loaf","limit":2}`, &res); err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Ref != "John 6:35" {
		t.Fatalf("loaf: %+v", res)
	}
	if err := run("search.meaning", `{"q":"joy"}`, &res); err != nil {
		t.Fatal(err)
	}
	if len(res) != 3 || res[0].Kind == "verse" && res[0].Ref == "John 6:35" || res[2].Ref != "John 6:35" {
		t.Fatalf("joy: %+v", res) // the note and John 6:36 come before the bread verse
	}

	if err := run("meaning.set_level", `{"level":"off"}`, &info); err != nil || info.Level != Off {
		t.Fatalf("set off: %+v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "tiny.glsm")); !os.IsNotExist(err) {
		t.Fatalf("off kept the model: %v", err)
	}
}
