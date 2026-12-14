package plugin_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/assistant"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/plugin"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// These tests run books.file against the real licence check (assistant.BookFileGate) and the real library commands.

func epubBytes(title string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) { w, _ := zw.Create(name); w.Write([]byte(body)) }
	add("mimetype", "application/epub+zip")
	add("META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`)
	add("OEBPS/content.opf", `<?xml version="1.0" encoding="UTF-8"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="uid">urn:uuid:`+strings.ReplaceAll(title, " ", "-")+`</dc:identifier><dc:title>`+title+`</dc:title></metadata><manifest><item id="c1" href="c.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="c1"/></spine></package>`)
	add("OEBPS/c.xhtml", `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>1</title></head><body><p>`+title+`</p></body></html>`)
	zw.Close()
	return buf.Bytes()
}

func TestBookFileGoesOnlyWhereTheLicenceLetsACopyLeave(t *testing.T) {
	ctx := context.Background()
	reg := command.NewRegistry()
	core.Register(reg)
	library.Register(reg)
	s, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	env := &command.Env{Store: s}
	run := func(id string, params, out any) {
		t.Helper()
		raw, _ := json.Marshal(params)
		res, err := reg.Run(ctx, env, id, raw)
		if err != nil {
			t.Fatal(id, err)
		}
		if out != nil {
			b, _ := json.Marshal(res)
			json.Unmarshal(b, out)
		}
	}
	src, into := t.TempDir(), t.TempDir()
	type book struct {
		set  map[string]any
		want string // "" when the file goes, else a part of the refusal
	}
	cases := map[string]book{
		"Own work":       {set: map[string]any{"type": "own_work"}},
		"Public domain":  {set: map[string]any{"type": "public_domain"}},
		"Free to share":  {set: map[string]any{"type": "creative_commons", "spdx": "CC-BY-4.0"}},
		"Open other":     {set: map[string]any{"type": "open_other"}},
		"Personal":       {set: map[string]any{"type": "personal_purchase"}, want: "personal copy"},
		"Unknown":        {set: map[string]any{"type": "unknown"}, want: "personal copy"},
		"No copy":        {set: map[string]any{"type": "public_domain", "store_allowed": false}, want: "does not allow keeping a copy"},
		"No sharing":     {set: map[string]any{"type": "public_domain", "share_allowed": false}, want: "does not allow giving copies to others"},
		"Limited":        {set: map[string]any{"type": "own_work", "export_limit": map[string]any{"pages": 3}}, want: "limits how much of it may be copied out"},
		"Open, no share": {set: map[string]any{"type": "open_other", "share_allowed": false}, want: "personal copy"},
	}
	files := map[string][]byte{}
	for title := range cases {
		files[title] = epubBytes(title)
		if err := os.WriteFile(filepath.Join(src, title+".epub"), files[title], 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var listed struct{ Added int }
	run("library.add_files", map[string]any{"files": []string{src}, "into": into}, &listed)
	var items struct {
		Items []struct{ ID, Title string }
	}
	run("library.items", map[string]any{}, &items)
	ids := map[string]string{}
	for _, it := range items.Items {
		ids[it.Title] = it.ID
	}
	if len(ids) != len(cases) {
		t.Fatalf("the library has %v", ids)
	}
	for title, c := range cases {
		p := map[string]any{"item_ids": []string{ids[title]}}
		for k, v := range c.set {
			p[k] = v
		}
		run("library.set_licence", p, nil)
	}

	bf := plugin.NewRegistryBookFiles(reg, env, plugin.FileGate(assistant.BookFileGate(reg, env)))
	for title, c := range cases {
		got, err := bf.File(ctx, ids[title])
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: should go, got %v", title, err)
		case c.want == "" && (!bytes.Equal(got.Data, files[title]) || got.Format != "epub" || got.Name != title+".epub"):
			t.Errorf("%s: the file is not the book's (%d bytes, %q, %q)", title, len(got.Data), got.Format, got.Name)
		case c.want != "" && (err == nil || !strings.HasPrefix(err.Error(), "Not sent") || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: should be refused with %q, got %v", title, c.want, err)
		case c.want != "" && len(got.Data) != 0:
			t.Errorf("%s: a refused book gave bytes", title)
		}
	}
	// A book with no licence on record counts as a personal copy: it does not go.
	if _, err := bf.File(ctx, "nothing-here"); err == nil {
		t.Error("an unknown book gave a file")
	}
	// A plugin with no licence check wired gets nothing at all.
	if _, err := plugin.NewRegistryBookFiles(reg, env, nil).File(ctx, ids["Own work"]); err == nil {
		t.Error("a file went with no licence check")
	}
}
