package document

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// A template is shared as one small JSON file. It names its format and version, so that a later plugin store can carry the
// same file and a newer layout is refused instead of half read.
const (
	templateExt     = ".glossa-template"
	templateFormat  = "glossa-template"
	templateVersion = 1
	// JSON can write one byte of text as six, so a file may be that much larger than the longest text.
	maxTemplateFile = 6*maxBody + 4096
)

type templateFile struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Body    string `json:"body"`
}

type TemplateExportParams struct {
	ID   string `json:"id" required:"true" desc:"The template to share"`
	Path string `json:"path,omitempty" desc:"Where to write the file; without it the file's text comes back in data"`
}

type TemplateExportResult struct {
	Name     string `json:"name"`
	Path     string `json:"path,omitempty" desc:"The file written"`
	FileName string `json:"file_name" desc:"A name for the file, ending .glossa-template"`
	Data     string `json:"data,omitempty" desc:"The file's text, when no path was given"`
}

func templateExport(ctx context.Context, env *command.Env, p TemplateExportParams) (TemplateExportResult, error) {
	all, err := templateList(ctx, env, TemplateListParams{})
	if err != nil {
		return TemplateExportResult{}, err
	}
	for _, t := range all {
		if t.ID != p.ID {
			continue
		}
		raw, err := json.MarshalIndent(templateFile{templateFormat, templateVersion, t.Kind, t.Name, t.Body}, "", "  ")
		if err != nil {
			return TemplateExportResult{}, err
		}
		res := TemplateExportResult{Name: t.Name, FileName: templateFileName(t.Name)}
		if p.Path == "" {
			res.Data = string(raw)
			return res, nil
		}
		res.Path = p.Path
		if !strings.EqualFold(filepath.Ext(res.Path), templateExt) {
			res.Path += templateExt
		}
		if err := os.WriteFile(res.Path, raw, 0o644); err != nil {
			return TemplateExportResult{}, command.Errorf("failed", "the file could not be written: %v", err)
		}
		return res, nil
	}
	return TemplateExportResult{}, noTemplate(p.ID)
}

// templateFileName is the template's name without the characters a file name cannot hold.
func templateFileName(name string) string {
	clean := strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return -1
		}
		return r
	}, name)
	if clean = strings.Trim(clean, " ."); clean == "" {
		clean = "template"
	}
	return clean + templateExt
}

type TemplateImportParams struct {
	Path string `json:"path,omitempty" desc:"A .glossa-template file"`
	Data string `json:"data,omitempty" desc:"Or the file's text"`
}

func templateImport(ctx context.Context, env *command.Env, p TemplateImportParams) (Template, error) {
	raw, err := readTemplateFile(p)
	if err != nil {
		return Template{}, err
	}
	var f templateFile
	if json.Unmarshal(raw, &f) != nil || f.Format != templateFormat {
		return Template{}, command.Errorf("bad_params", "that is not a Glossa template file")
	}
	if f.Version != templateVersion {
		return Template{}, command.Errorf("bad_params", "that template file needs a newer Glossa")
	}
	// Always a new one, so importing never replaces a template the person already has.
	return templateSave(ctx, env, TemplateSaveParams{Kind: f.Kind, Name: f.Name, Body: f.Body})
}

func readTemplateFile(p TemplateImportParams) ([]byte, error) {
	tooBig := command.Errorf("bad_params", "that file is too big to be a template")
	switch {
	case (p.Data == "") == (p.Path == ""):
		return nil, command.Errorf("bad_params", "template.import: give path or data, one of the two")
	case p.Data != "":
		if len(p.Data) > maxTemplateFile {
			return nil, tooBig
		}
		return []byte(p.Data), nil
	}
	fi, err := os.Stat(p.Path)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, command.Errorf("not_found", "that file is not there")
	}
	if fi.Size() > maxTemplateFile {
		return nil, tooBig
	}
	return os.ReadFile(p.Path)
}
