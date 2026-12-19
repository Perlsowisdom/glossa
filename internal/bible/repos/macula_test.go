package repos

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/command"
)

// setupMacula is setup with the MACULA download folders pointed at the fake server, which serves the tables in testdata
// under the paths the datasets name.
func setupMacula(t *testing.T) *env {
	t.Helper()
	tmp := t.TempDir()
	for _, k := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(k, tmp)
	}
	f := newFake(t, "1.0")
	for path, file := range map[string]string{
		"/macg/SBLGNT/tsv/macula-greek-SBLGNT.tsv":         "macula-greek-sblgnt-sample.tsv",
		"/macg/Nestle1904/tsv/macula-greek-Nestle1904.tsv": "macula-greek-n1904-sample.tsv",
		"/mach/WLC/tsv/macula-hebrew.tsv":                  "macula-hebrew-sample.tsv",
	} {
		data, err := os.ReadFile(filepath.Join("..", "testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		f.files[path] = data
	}
	e := &env{t: t, f: f, reg: command.NewRegistry(), dir: t.TempDir()}
	e.lib = bible.NewLibrary(filepath.Join(e.dir, "modules"))
	t.Cleanup(e.lib.Close)
	bible.RegisterLibrary(e.reg, e.lib)
	Register(e.reg, filepath.Join(e.dir, "catalogues"), e.lib, WithHTTPClient(f.srv.Client()),
		WithURLs(f.srv.URL+"/master.conf", f.srv.URL+"/sword/raw", f.srv.URL+"/ebible"),
		WithDataURLs(f.srv.URL+"/step", f.srv.URL+"/ob"), WithSBLGNTURL(f.srv.URL+"/sbl"),
		WithMaculaURLs(f.srv.URL+"/macg", f.srv.URL+"/mach"),
		WithHelloAOURL(f.srv.URL+"/helloao/api"), WithRetryDelays(time.Millisecond, time.Millisecond))
	return e
}

func TestInstallMacula(t *testing.T) {
	e := setupMacula(t)
	e.enable()
	for _, tc := range []struct{ source, item, lang, id string }{
		{"macula-greek", "MACULA-SBLGNT", "grc", "macula-sblgnt"},
		{"macula-greek", "MACULA-N1904", "grc", "macula-n1904"},
		{"macula-hebrew", "MACULA-WLC", "hbo", "macula-wlc"},
	} {
		it := e.item(tc.source, tc.item)
		if it.Licence.SPDX != "CC-BY-4.0" || it.Licence.URL == "" || !strings.Contains(it.Licence.Attribution, "github.com/Clear-Bible/macula-") ||
			!strings.Contains(it.Rights, "Used with permission") || !strings.Contains(it.About, "Left out") {
			t.Errorf("%s licence: %+v / %s", tc.item, it.Licence, it.Rights)
		}
		var res GetResult
		e.must("bible.get", map[string]any{"source": tc.source, "item": tc.item, "accept_licence": true}, &res)
		if res.Module == nil || res.Module.Language != tc.lang || res.Module.Version != bible.MaculaVersion || res.Module.ID != tc.id {
			t.Fatalf("%s: %+v", tc.item, res.Module)
		}
		if o, ok := bible.OriginalTestament(*res.Module); !ok || (o == 0) != (tc.lang == "hbo") {
			t.Errorf("%s: original testament %d %v", tc.item, o, ok)
		}
	}
	var read struct {
		Verses []bible.Verse `json:"verses"`
	}
	e.must("bible.read", map[string]any{"module": "macula-sblgnt", "ref": "Matt 1:1"}, &read)
	if len(read.Verses) != 1 || !strings.HasPrefix(read.Verses[0].Text, "Βίβλος γενέσεως") {
		t.Errorf("Matt 1:1: %+v", read.Verses)
	}
}

// The pinned download folders name a fixed commit, never a branch.
func TestMaculaPinnedCommits(t *testing.T) {
	for _, u := range []string{DefaultMaculaGreek, DefaultMaculaHebrew} {
		if i := strings.LastIndex(u, "/"); len(u[i+1:]) != 40 {
			t.Errorf("%s does not end in a full commit hash", u)
		}
	}
}
