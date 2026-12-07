package assistant

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/plugin"
)

// A plugin or theme the assistant writes is a draft: a few text files. Nothing here installs, turns on or
// approves anything. A draft is checked in a temporary folder that is removed again; "Install draft" in the
// chat stages the files in one and hands its path to the same Install from file screen (plugin.check_file,
// then plugin.install after the person approves), so "Not reviewed", the permission list and the plugin limits
// are the ones every plugin from a file gets.

// DraftFile is one file of a draft.
type DraftFile struct {
	Path    string `json:"path" required:"true" desc:"A plain path inside the plugin folder, such as plugin.json or main.js"`
	Content string `json:"content" desc:"The file's text"`
}

var reservedNames = map[string]bool{"con": true, "prn": true, "aux": true, "nul": true, "com1": true, "com2": true, "com3": true, "com4": true,
	"com5": true, "com6": true, "com7": true, "com8": true, "com9": true, "lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true,
	"lpt5": true, "lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true}

// CleanDraft refuses a draft that could not be installed or that reaches outside its folder: paths with "..",
// a drive or a leading slash, names Windows cannot hold, the same name twice, and more than the install
// limits. It returns the files with their paths cleaned.
func CleanDraft(files []DraftFile) ([]DraftFile, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("the draft has no files; it needs at least plugin.json")
	}
	if len(files) > plugin.MaxFiles {
		return nil, fmt.Errorf("the draft has %d files, and %d is the most", len(files), plugin.MaxFiles)
	}
	out := make([]DraftFile, 0, len(files))
	seen := map[string]bool{}
	var total int
	for _, f := range files {
		name, err := plugin.SafeEntryName(strings.TrimSpace(f.Path))
		if err != nil {
			return nil, err
		}
		for _, part := range strings.Split(name, "/") {
			stem, _, _ := strings.Cut(strings.ToLower(part), ".")
			if reservedNames[stem] || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
				return nil, fmt.Errorf("the file name %q is not allowed", f.Path)
			}
		}
		if seen[strings.ToLower(name)] {
			return nil, fmt.Errorf("the draft has %s twice", name)
		}
		seen[strings.ToLower(name)] = true
		if len(f.Content) > plugin.MaxFileBytes {
			return nil, fmt.Errorf("%s is bigger than %d MB", name, plugin.MaxFileBytes>>20)
		}
		if total += len(f.Content); total > plugin.MaxTotalBytes {
			return nil, fmt.Errorf("the draft holds more than %d MB", plugin.MaxTotalBytes>>20)
		}
		out = append(out, DraftFile{Path: name, Content: f.Content})
	}
	return out, nil
}

// writeDraft writes cleaned files into dir. A file may not sit where a folder of another file is.
func writeDraft(dir string, files []DraftFile) error {
	for _, f := range files {
		target := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("%s clashes with another file's folder", f.Path)
		}
		if err := os.WriteFile(target, []byte(f.Content), 0o644); err != nil {
			return fmt.Errorf("%s cannot be written: %v", f.Path, err)
		}
	}
	return nil
}

// DraftCheck is what checking a draft found, in plain words.
type DraftCheck struct {
	Name        string   `json:"name,omitempty"`
	ID          string   `json:"id,omitempty"`
	Kind        string   `json:"kind,omitempty" desc:"connection, tool, sync or theme"`
	Description string   `json:"description,omitempty"`
	Permissions []string `json:"permissions" desc:"What it asks for, in plain words"`
	Problems    []string `json:"problems" desc:"What is wrong; empty when nothing is"`
	Files       []string `json:"files"`
	OK          bool     `json:"ok"`
}

// CheckDraft runs the install check on a draft: the manifest, its permissions in words, a trial load of the code
// in a runtime with no permissions, the handlers and calls the code needs, and a theme's stylesheet against the
// design tokens. It writes only to a temporary folder, which it removes, and uses no network.
func CheckDraft(files []DraftFile) (DraftCheck, error) {
	clean, err := CleanDraft(files)
	if err != nil {
		return DraftCheck{}, err
	}
	dir, err := os.MkdirTemp("", "glossa-draft-")
	if err != nil {
		return DraftCheck{}, err
	}
	defer os.RemoveAll(dir)
	if err := writeDraft(dir, clean); err != nil {
		return DraftCheck{}, err
	}
	rep := plugin.Check(dir)
	out := DraftCheck{Name: rep.Manifest.Name, ID: rep.Manifest.ID, Kind: string(rep.Manifest.Kind), Description: rep.Manifest.Description,
		Permissions: rep.Permissions, Problems: append([]string{}, rep.Problems...), Files: []string{}}
	for _, f := range clean {
		out.Files = append(out.Files, f.Path)
	}
	if out.Permissions == nil {
		out.Permissions = []string{}
	}
	for _, d := range rep.Dropped {
		out.Problems = append(out.Problems, "The stylesheet has something a theme may not hold, which Glossa would leave out: "+d)
	}
	if rep.Manifest.Main != "" && len(rep.Problems) == 0 {
		for _, f := range clean {
			if f.Path == rep.Manifest.Main {
				out.Problems = append(out.Problems, plugin.Lint(rep.Manifest, f.Content)...)
			}
		}
	}
	out.OK = len(out.Problems) == 0
	return out, nil
}

// Text is the check as the model reads it.
func (c DraftCheck) Text() string {
	var b strings.Builder
	if c.Name != "" {
		fmt.Fprintf(&b, "Checked %q (%s). Files: %s.\n", c.Name, c.Kind, strings.Join(c.Files, ", "))
	}
	if len(c.Permissions) > 0 {
		b.WriteString("It asks to:\n")
		for _, p := range c.Permissions {
			b.WriteString("- " + p + "\n")
		}
	}
	if c.OK {
		b.WriteString("No problems found. Nothing was installed: the person installs a draft themselves, from the card.")
		return b.String()
	}
	b.WriteString("Problems to fix, then check again:\n")
	for _, p := range c.Problems {
		b.WriteString("- " + p + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// Label is the tool line the person sees.
func (c DraftCheck) Label() string {
	name := c.Name
	if name == "" {
		name = "the draft"
	}
	if c.OK {
		return "Checked " + name + ": no problems"
	}
	return fmt.Sprintf("Checked %s: %d to fix", name, len(c.Problems))
}

// Commands -----------------------------------------------------------------------------------------------

const stagePrefix = "glossa-draft-"

// DraftParams is a draft's files.
type DraftParams struct {
	Files []DraftFile `json:"files" required:"true" desc:"The draft's files, each with a path and its text"`
}

func (s *service) draftCheck(_ context.Context, _ *command.Env, p DraftParams) (DraftCheck, error) {
	c, err := CheckDraft(p.Files)
	if err != nil {
		return DraftCheck{}, command.Errorf("bad_params", "%v", err)
	}
	return c, nil
}

// StagedDraft is a draft written to a temporary folder.
type StagedDraft struct {
	Path string `json:"path" desc:"The folder; give it to plugin.check_file and plugin.install, then to assistant.draft.discard"`
}

func (s *service) draftStage(_ context.Context, _ *command.Env, p DraftParams) (StagedDraft, error) {
	clean, err := CleanDraft(p.Files)
	if err != nil {
		return StagedDraft{}, command.Errorf("bad_params", "%v", err)
	}
	sweepStaged()
	dir, err := os.MkdirTemp("", stagePrefix)
	if err != nil {
		return StagedDraft{}, err
	}
	if err := writeDraft(dir, clean); err != nil {
		os.RemoveAll(dir)
		return StagedDraft{}, command.Errorf("bad_params", "%v", err)
	}
	return StagedDraft{Path: dir}, nil
}

// stagedDir is true for a folder draftStage made: a direct child of the temporary folder with its prefix.
func stagedDir(p string) bool {
	p = filepath.Clean(p)
	return filepath.Dir(p) == filepath.Clean(os.TempDir()) && strings.HasPrefix(filepath.Base(p), stagePrefix)
}

// sweepStaged removes staged drafts a closed app left behind.
func sweepStaged() {
	entries, _ := os.ReadDir(os.TempDir())
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), stagePrefix) {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			os.RemoveAll(filepath.Join(os.TempDir(), e.Name()))
		}
	}
}

// PathParams names a staged draft.
type PathParams struct {
	Path string `json:"path" required:"true" desc:"The folder to remove"`
}

func (s *service) draftDiscard(_ context.Context, _ *command.Env, p PathParams) (map[string]bool, error) {
	if !stagedDir(p.Path) {
		return nil, command.Errorf("bad_params", "that is not a draft folder")
	}
	return map[string]bool{"removed": os.RemoveAll(p.Path) == nil}, nil
}

// SaveDraftParams saves a draft where the person chose.
type SaveDraftParams struct {
	Files  []DraftFile `json:"files" required:"true" desc:"The draft's files, each with a path and its text"`
	Format string      `json:"format" required:"true" enum:"folder,zip" desc:"folder: a new folder named after the plugin inside the folder in to; zip: a .zip file at to"`
	To     string      `json:"to" required:"true" desc:"The folder, or the .zip file, the person chose"`
}

// SavedDraft says where a draft went.
type SavedDraft struct {
	Path string `json:"path"`
}

func (s *service) draftSave(_ context.Context, _ *command.Env, p SaveDraftParams) (SavedDraft, error) {
	clean, err := CleanDraft(p.Files)
	if err != nil {
		return SavedDraft{}, command.Errorf("bad_params", "%v", err)
	}
	switch p.Format {
	case "zip":
		if !strings.HasSuffix(strings.ToLower(p.To), ".zip") {
			p.To += ".zip"
		}
		return SavedDraft{Path: p.To}, saveZip(p.To, clean)
	case "folder":
		dir := filepath.Join(p.To, draftFolderName(clean))
		if _, err := os.Stat(dir); err == nil {
			return SavedDraft{}, command.Errorf("bad_params", "there is already a folder called %s there", filepath.Base(dir))
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return SavedDraft{}, err
		}
		if err := writeDraft(dir, clean); err != nil {
			os.RemoveAll(dir)
			return SavedDraft{}, command.Errorf("bad_params", "%v", err)
		}
		return SavedDraft{Path: dir}, nil
	}
	return SavedDraft{}, command.Errorf("bad_params", "format is folder or zip")
}

// draftFolderName is the plugin's id from its plugin.json, or a plain default.
func draftFolderName(files []DraftFile) string {
	for _, f := range files {
		if f.Path == "plugin.json" {
			var m struct {
				ID string `json:"id"`
			}
			if json.Unmarshal([]byte(f.Content), &m) == nil && m.ID != "" && !strings.ContainsAny(m.ID, `/\:.`) {
				return m.ID
			}
		}
	}
	return "plugin-draft"
}

func saveZip(to string, files []DraftFile) (err error) {
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
	}()
	zw := zip.NewWriter(out)
	for _, f := range files {
		w, err := zw.Create(f.Path)
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(f.Content)); err != nil {
			return err
		}
	}
	return zw.Close()
}
