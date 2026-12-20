package meaning

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
<verse osisID="John.6.35">I am the <w lemma="strong:G740">bread</w> of life.</verse>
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
	bert := tinyBERT(t, "")
	bertSum := sha256.Sum256(bert)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/bert.glsm") {
			w.Write(bert)
			return
		}
		w.Write(serve)
	}))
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
	if _, err := bibles.InstallHeadwords(ctx, bible.InstallOptions{ID: "lex", Name: "Lexicon", Kind: bible.KindLexicon},
		[]bible.Headword{{Key: "G740", Strong: "G740", Gloss: "bread, loaf", Text: "bread"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := bibles.InstallCrossRefs(ctx, bible.InstallOptions{ID: "xref", Name: "Cross-references"},
		strings.NewReader("John.6.35\tJohn.6.36\t10\n"), 25); err != nil {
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
	bible.RegisterLibrary(r, bibles)
	s := &Service{Dir: filepath.Join(dir, "meaning"), Base: srv.URL + "/", HTTP: srv.Client(), Bibles: bibles,
		Models: []Model{{Level: Quick, File: "tiny.glsm", Size: int64(model.Len()), SHA256: hex.EncodeToString(sum[:])},
			{Level: Better, File: "bert.glsm", Size: int64(len(bert)), SHA256: hex.EncodeToString(bertSum[:])}}}
	s.Register(r)
	run := func(id, params string, out any) error {
		res, err := r.Run(ctx, env, id, json.RawMessage(params))
		if res, ok := out.(*[]Result); ok {
			*res = nil // decode afresh: omitted fields must not keep the last search's values
		}
		if err == nil && out != nil {
			b, _ := json.Marshal(res)
			err = json.Unmarshal(b, out)
		}
		return err
	}
	if err := run("note.create", `{"title":"Gladness","body":"gladness"}`, nil); err != nil {
		t.Fatal(err)
	}
	if err := run("note.create", `{"title":"On bread","body":"daily","ref":"John 6:35"}`, nil); err != nil {
		t.Fatal(err)
	}

	// Off: the graph alone. The lexicon's meaning leads to the tagged verse, then to its cross-reference and note.
	var res []Result
	if err := run("search.meaning", `{"q":"a loaf"}`, &res); err != nil {
		t.Fatal(err)
	}
	why := map[string]string{}
	for _, r := range res {
		why[r.Ref+r.Text] = r.Why
	}
	if len(res) != 3 || res[0].Ref != "John 6:35" || res[0].Why != "uses G740, bread, loaf" ||
		why["John 6:36Joy and love to you."] != "a cross-reference from John 6:35" || why["On bread"] != "a note on John 6:35" {
		t.Fatalf("graph: %+v", res)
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

	if err := run("search.meaning", `{"q":"gladness"}`, &res); err != nil {
		t.Fatal(err)
	}
	top2 := func(res []Result) bool {
		return len(res) >= 2 && res[0].Text+res[1].Text == "GladnessJoy and love to you." || res[1].Text+res[0].Text == "GladnessJoy and love to you."
	}
	if !top2(res) {
		t.Fatalf("gladness: %+v", res) // no meaning or verse shares the word: the model finds them
	}

	// The fingerprints were saved: a new start reads them and finds the same.
	for _, f := range []string{"t.prints", "notes.prints"} {
		if _, err := os.Stat(filepath.Join(s.Dir, "tiny", f)); err != nil {
			t.Fatal(err)
		}
	}
	again := &Service{Dir: s.Dir, Models: s.Models, Bibles: bibles}
	var res2 []Result
	if res2, err = again.search(ctx, env, SearchParams{Q: "gladness"}); err != nil || !top2(res2) {
		t.Fatalf("after a restart: %+v %v", res2, err)
	}

	// Better downloads its model and re-checks the best results; going back to Quick deletes it.
	if err := run("meaning.set_level", `{"level":"better"}`, &info); err != nil || info.Level != Better {
		t.Fatalf("set better: %+v %v", info, err)
	}
	if err := run("search.meaning", `{"q":"gladness"}`, &res); err != nil || s.bert == nil || len(s.checked) == 0 {
		t.Fatalf("better: %+v %v", res, err)
	}
	if err := run("meaning.set_level", `{"level":"quick"}`, &info); err != nil || info.Level != Quick {
		t.Fatalf("back to quick: %+v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "bert.glsm")); !os.IsNotExist(err) {
		t.Fatalf("quick kept Better's model: %v", err)
	}

	if err := run("meaning.set_level", `{"level":"off"}`, &info); err != nil || info.Level != Off {
		t.Fatalf("set off: %+v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "tiny.glsm")); !os.IsNotExist(err) {
		t.Fatalf("off kept the model: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "tiny")); !os.IsNotExist(err) {
		t.Fatalf("off kept the fingerprints: %v", err)
	}
}
