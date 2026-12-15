package repos

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/licence"
)

// The fake Free Use Bible API serves a short translation list and complete.json files for two
// translations: one public domain and one CC BY-ND. Its other entries test the licence gate.

func haoEntry(id, name, notice, url string, lic map[string]any) map[string]any {
	e := map[string]any{"id": id, "name": name, "englishName": name, "shortName": id, "language": "spa",
		"languageEnglishName": "Spanish", "website": "https://example.org/" + id, "licenseUrl": url,
		"availableFormats": []string{"json"}, "completeTranslationApiLink": "/helloao/api/" + id + "/complete.json",
		"numberOfBooks": 1, "totalNumberOfChapters": 1, "totalNumberOfVerses": 2}
	if notice != "" {
		e["licenseNotice"] = notice
	}
	if lic != nil {
		e["license"] = lic
	}
	return e
}

func haoTermsMap(attribution, commercial, derivatives string, copyleft, pd bool) map[string]any {
	return map[string]any{"attribution": attribution, "commercialUse": commercial, "derivatives": derivatives,
		"copyleft": copyleft, "publicDomain": pd}
}

// haoJohn is John 3 with a heading, a paragraph, words of Jesus, a footnote and a Hebrew-style
// subtitle's poetry in a second book-less verse.
func haoJohn() map[string]any {
	return map[string]any{
		"translation": map[string]any{"id": "x"},
		"books": []any{
			map[string]any{"id": "JHN", "name": "Juan", "chapters": []any{map[string]any{
				"chapter": map[string]any{"number": 3,
					"content": []any{
						map[string]any{"type": "heading", "content": []string{"Nicodemo"}},
						map[string]any{"type": "line_break", "paragraph": "p"},
						map[string]any{"type": "verse", "number": 16, "content": []any{
							"Porque de tal manera amó Dios",
							map[string]any{"noteId": 1},
							map[string]any{"text": "al mundo.", "wordsOfJesus": true},
						}},
						map[string]any{"type": "line_break"},
						map[string]any{"type": "verse", "number": 17, "content": []any{
							map[string]any{"text": "Dios no envió a su Hijo", "poem": 1},
							map[string]any{"text": "para condenar.", "poem": 2},
						}},
					},
					"footnotes": []any{map[string]any{"noteId": 1, "text": "Otros: tanto. Ver Gn 1:1|GEN 1:1.", "caller": "+"}},
				},
				"numberOfVerses": 2,
			}}},
			map[string]any{"id": "ZZZ", "name": "Unknown", "chapters": []any{}},
		}}
}

func addHelloAOFiles(t *testing.T, f *fake) {
	t.Helper()
	list := map[string]any{"translations": []any{
		haoEntry("PDX", "Public Domain Test", "", "https://example.org/PDX/LICENSE", haoTermsMap("not-required", "allowed", "allowed", false, true)),
		haoEntry("NDX", "No Derivatives Test", "Example Society",
			"https://creativecommons.org/licenses/by-nd/4.0/", haoTermsMap("required", "allowed", "not-allowed", false, false)),
		haoEntry("NCSA", "Share Alike NC Test", "", "https://creativecommons.org/licenses/by-nc-sa/4.0/",
			haoTermsMap("required", "not-allowed", "allowed", true, false)),
		haoEntry("FLAKY", "Flaky Server Test", "", "x", haoTermsMap("not-required", "allowed", "allowed", false, true)),
		haoEntry("CUT", "Cut Download Test", "", "x", haoTermsMap("not-required", "allowed", "allowed", false, true)),
		// Not offered: licences that cannot be matched, or that the summary contradicts.
		haoEntry("ARR", "All Rights Reserved Test", "", "https://ebible.org/Scriptures/details.php?id=arr",
			haoTermsMap("required", "not-allowed", "not-allowed", false, false)),
		haoEntry("NOSUM", "No Summary Test", "", "https://example.org/unknown", nil),
		haoEntry("CLASH", "Clash Test", "", "https://creativecommons.org/licenses/by/4.0/",
			haoTermsMap("required", "not-allowed", "allowed", false, false)),
		haoEntry("PDLINK", "Public Domain Link Test", "", "https://creativecommons.org/publicdomain/mark/1.0/",
			haoTermsMap("required", "allowed", "allowed", false, false)),
	}}
	f.files["/helloao/api/available_translations.json"], _ = json.Marshal(list)
	john, _ := json.Marshal(haoJohn())
	for _, id := range []string{"PDX", "NDX", "NCSA", "FLAKY", "CUT"} {
		f.files["/helloao/api/"+id+"/complete.json"] = john
	}
}

func TestHelloAOListing(t *testing.T) {
	e := setup(t)
	var agents []string
	var mu sync.Mutex
	e.f.hook = func(w http.ResponseWriter, r *http.Request) bool {
		mu.Lock()
		agents = append(agents, r.Header.Get("User-Agent"))
		mu.Unlock()
		return false
	}
	e.enable()
	var src SourcesResult
	e.must("bible.sources", map[string]any{}, &src)
	var got Source
	for _, s := range src.Sources {
		if s.ID == "helloao" {
			got = s
		}
	}
	if got.Name != "Free Use Bible API" || got.Kind != KindHelloAO || got.Items != 5 || got.Error != "" {
		t.Fatalf("source: %+v", got)
	}
	var res AvailableResult
	e.must("bible.available", map[string]any{"source": "helloao", "limit": 100}, &res)
	ids := map[string]Item{}
	for _, it := range res.Items {
		ids[it.ID] = it
	}
	for _, gone := range []string{"ARR", "NOSUM", "CLASH", "PDLINK"} {
		if _, ok := ids[gone]; ok {
			t.Errorf("%s is offered although its licence cannot be mapped", gone)
		}
	}
	pd, nd, nc := ids["PDX"], ids["NDX"], ids["NCSA"]
	if !pd.Supported || pd.Licence.Type != licence.PublicDomain || !pd.LicenceClear || pd.SourceName != "Free Use Bible API" || pd.Language != "es" {
		t.Errorf("PDX: %+v", pd)
	}
	// ND and NC licences take the path eBible.org's resolved ones take: Creative Commons with the
	// terms in the SPDX identifier, and no commercial use for NC.
	if nd.Licence.Type != licence.CreativeCommons || nd.Licence.SPDX != "CC-BY-ND-4.0" || !nd.LicenceClear || !nd.Licence.Commercial ||
		!strings.Contains(nd.Licence.Attribution, "Example Society") || !strings.Contains(nd.Licence.Attribution, "bible.helloao.org") {
		t.Errorf("NDX: %+v", nd.Licence)
	}
	if nc.Licence.SPDX != "CC-BY-NC-SA-4.0" || nc.Licence.Commercial {
		t.Errorf("NCSA: %+v", nc.Licence)
	}
	if !strings.Contains(nd.Rights, "creativecommons.org/licenses/by-nd/4.0") || !strings.Contains(nd.Rights, "https://bible.helloao.org/") {
		t.Errorf("rights: %q", nd.Rights)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, a := range agents {
		if !strings.HasPrefix(a, "Glossa") {
			t.Errorf("User-Agent %q", a)
		}
	}
}

func TestHelloAOInstall(t *testing.T) {
	e := setup(t)
	e.enable()
	var pre GetResult
	e.must("bible.get", map[string]any{"source": "helloao", "item": "NDX", "preview": true}, &pre)
	if pre.Module != nil || pre.Size == 0 || e.f.hit("/helloao/api/NDX/complete.json") != 1 { // one HEAD, no GET
		t.Fatalf("preview: %+v hits %d", pre, e.f.hit("/helloao/api/NDX/"))
	}
	var res GetResult
	e.must("bible.get", map[string]any{"source": "helloao", "item": "NDX", "accept_licence": true}, &res)
	m := res.Module
	if m == nil || m.ID != "ndx" || m.Licence.SPDX != "CC-BY-ND-4.0" || !m.Licence.Confirmed || m.Source != "https://bible.helloao.org/api/NDX/" && !strings.HasSuffix(m.Source, "/helloao/api/NDX/") {
		t.Fatalf("module: %+v", m)
	}
	if len(res.Warnings) == 0 || !strings.Contains(strings.Join(res.Warnings, " "), "ZZZ") {
		t.Errorf("warnings: %v", res.Warnings)
	}
	var p bible.Passage
	e.must("bible.read", map[string]any{"module": "ndx", "ref": "John 3:16-17", "markup": true}, &p)
	if len(p.Verses) != 2 {
		t.Fatalf("passage: %+v", p)
	}
	v16, v17 := p.Verses[0].Text, p.Verses[1].Text
	if v16 != "Porque de tal manera amó Dios al mundo." {
		t.Errorf("John 3:16: %q", v16)
	}
	mk := p.Verses[0].Markup
	if !strings.Contains(mk, "Otros: tanto. Ver Gn 1:1") || strings.Contains(mk, "|GEN") || !strings.Contains(mk, "Nicodemo") {
		t.Errorf("John 3:16 markup lacks its footnote or heading: %q", mk)
	}
	if !strings.Contains(v17, "Dios no envió a su Hijo") || !strings.Contains(v17, "para condenar.") {
		t.Errorf("John 3:17: %q", v17)
	}
	var prog []Progress
	e.must("bible.progress", struct{}{}, &prog)
	if len(prog) != 0 {
		t.Errorf("progress left: %+v", prog)
	}
	if left, _ := filepath.Glob(filepath.Join(os.Getenv("TMP"), "glossa-*")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
	// Installing it again needs replace, as for the other sources.
	if err := e.run("bible.get", map[string]any{"source": "helloao", "item": "NDX", "accept_licence": true}, nil); code(err) != "bad_params" {
		t.Errorf("second install: %v", err)
	}
	// A public domain translation needs no attribution.
	e.must("bible.get", map[string]any{"source": "helloao", "item": "PDX"}, &res)
	if res.Module == nil || res.Module.Licence.Type != licence.PublicDomain {
		t.Errorf("PDX: %+v", res.Module)
	}
}

func TestHelloAORetryAndFailedDownload(t *testing.T) {
	e := setup(t)
	e.enable()
	var mu sync.Mutex
	failed := 0
	e.f.hook = func(w http.ResponseWriter, r *http.Request) bool {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/helloao/api/FLAKY/complete.json" && r.Method == http.MethodGet && failed < 2:
			failed++
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return true
		case r.URL.Path == "/helloao/api/CUT/complete.json" && r.Method == http.MethodGet:
			// The body stops short of its declared length: the connection drops midway.
			w.Header().Set("Content-Length", "100000")
			w.Write([]byte(`{"books":[{"id":"JHN","chapters":[`))
			return true
		}
		return false
	}
	var res GetResult
	e.must("bible.get", map[string]any{"source": "helloao", "item": "FLAKY"}, &res)
	if res.Module == nil || e.f.hit("/helloao/api/FLAKY/complete.json") != 4 { // HEAD for the size, two 503s, then the file
		t.Fatalf("flaky: %+v hits %d", res.Module, e.f.hit("/helloao/api/FLAKY/"))
	}

	err := e.run("bible.get", map[string]any{"source": "helloao", "item": "CUT"}, nil)
	if err == nil || code(err) != "failed" {
		t.Fatalf("cut download: %v", err)
	}
	if e.f.hit("/helloao/api/CUT/complete.json") != 4 { // HEAD for the size, the first try and two retries
		t.Errorf("tries: %d", e.f.hit("/helloao/api/CUT/"))
	}
	var mods []bible.Meta
	e.must("bible.modules", map[string]any{}, &mods)
	for _, m := range mods {
		if m.ID == "cut" {
			t.Errorf("half-installed module: %+v", m)
		}
	}
	if _, err := os.Stat(filepath.Join(e.dir, "modules", "cut.db")); err == nil {
		t.Error("cut.db exists")
	}
	if left, _ := filepath.Glob(filepath.Join(os.Getenv("TMP"), "glossa-*")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
	var prog []Progress
	e.must("bible.progress", struct{}{}, &prog)
	if len(prog) != 0 {
		t.Errorf("progress left: %+v", prog)
	}
}

func TestHelloAOBadJSONInstallsNothing(t *testing.T) {
	e := setup(t)
	e.enable()
	e.f.files["/helloao/api/PDX/complete.json"] = []byte(`{"books":[`)
	if err := e.run("bible.get", map[string]any{"source": "helloao", "item": "PDX"}, nil); err == nil {
		t.Fatal("a broken file installed")
	}
	var mods []bible.Meta
	e.must("bible.modules", map[string]any{}, &mods)
	if len(mods) != 0 {
		t.Errorf("modules: %+v", mods)
	}
}

func TestHelloAOLicenceMapping(t *testing.T) {
	for _, c := range []struct {
		name   string
		t      helloaoTranslation
		offer  bool
		typ    licence.Type
		spdx   string
		commer bool
	}{
		{"public domain", helloaoTranslation{ID: "A", License: &helloaoTerms{PublicDomain: true}}, true, licence.PublicDomain, "", true},
		{"cc by from notice", helloaoTranslation{ID: "B", LicenseNotice: "Licensed CC BY-SA 4.0"}, true, licence.CreativeCommons, "CC-BY-SA-4.0", true},
		{"cc by nc nd from link", helloaoTranslation{ID: "C", LicenseURL: "https://creativecommons.org/licenses/by-nc-nd/4.0/"}, true, licence.CreativeCommons, "CC-BY-NC-ND-4.0", false},
		{"unknown", helloaoTranslation{ID: "D", LicenseURL: "https://example.org/terms"}, false, "", "", false},
		{"restricted notice", helloaoTranslation{ID: "E", LicenseNotice: "All rights reserved"}, false, "", "", false},
	} {
		m, ok := helloaoLicence(c.t)
		if ok != c.offer {
			t.Errorf("%s: offered %v, want %v", c.name, ok, c.offer)
			continue
		}
		if ok && (m.Licence.Type != c.typ || m.Licence.SPDX != c.spdx || m.Licence.Commercial != c.commer || !m.Clear) {
			t.Errorf("%s: %+v", c.name, m)
		}
	}
}
