package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// glossa.books.file (the books.file permission, ADR 0025): a plugin gets a handle to the original file of one library book, to send it
// somewhere with net.fetch (bodyBytes or multipart). The handle is the same kind net.download gives: the plugin cannot read the bytes.
//
// Licences come first. The file leaves the computer, so it goes only after the licence check for a whole file (assistant.Gate.File, given
// to the manager as a function because the assistant package imports this one): a personal copy, a work that may not be kept or given
// to others, and a work with a limit on copying out are all refused. With no gate there is no file. Only a book the person's library
// holds as a file counts: a Bible or reference module, a note, a sermon or any other item is refused, whatever its licence says.

// FileGate says why the file of library book itemID may not leave this computer, or nil when it may.
type FileGate func(ctx context.Context, itemID string) error

// BookFile is a book's file, as Glossa read it.
type BookFile struct {
	Data   []byte
	Name   string
	Format string
}

// BookFiles reads the original file of a book for a plugin (books.file). What it returns has been through the licence check.
type BookFiles interface {
	File(ctx context.Context, bookID string) (BookFile, error)
}

// maxBookFile is the largest book file a plugin may be given (what a plugin can hold at once). Tests lower it.
var maxBookFile = int64(maxHeldFile)

type registryBookFiles struct {
	reg  *command.Registry
	env  *command.Env
	gate FileGate
}

// NewRegistryBookFiles reads book files for a plugin from the registry's library commands, each one passing gate first. A nil gate gives no file.
func NewRegistryBookFiles(reg *command.Registry, env *command.Env, gate FileGate) BookFiles {
	return registryBookFiles{reg: reg, env: env, gate: gate}
}

func (b registryBookFiles) File(ctx context.Context, id string) (BookFile, error) {
	if b.gate == nil || b.reg == nil || b.env == nil || b.env.Store == nil {
		return BookFile{}, errors.New("sending a book's file is not available here")
	}
	if !bookIDRe.MatchString(id) {
		return BookFile{}, errors.New("that is not a book id")
	}
	raw, err := b.reg.Run(ctx, b.env, "library.item", []byte(fmt.Sprintf(`{"id":%q}`, id)))
	if err != nil {
		return BookFile{}, plainFail(err)
	}
	enc, err := json.Marshal(raw)
	if err != nil {
		return BookFile{}, err
	}
	var it struct {
		Kind     string `json:"kind"`
		Title    string `json:"title"`
		Source   string `json:"source"`
		ModuleID string `json:"module_id"`
		Files    []struct {
			Path   string `json:"path"`
			Format string `json:"format"`
			Online bool   `json:"online"`
		} `json:"files"`
	}
	if err := json.Unmarshal(enc, &it); err != nil {
		return BookFile{}, err
	}
	title := firstNonEmpty(it.Title, id)
	// Only a book the person's library holds as a file, put there by adding or scanning a file: anything else (a module Glossa ships or
	// installs, a note, a sermon) follows terms Glossa cannot read from a licence row, so it is refused.
	if it.Kind != "book" || it.Source != "import" || it.ModuleID != "" {
		return BookFile{}, fmt.Errorf("Not sent: %q is not a book file in your library, so there is no file to send.", title)
	}
	if err := b.gate(ctx, id); err != nil {
		var pc *PersonalCopyError
		// A personal copy the person has allowed passes: the licence was read and checked in full, and this was its only objection.
		if !(personalOK(ctx) && errors.As(err, &pc)) {
			return BookFile{}, err
		}
	}
	for _, f := range it.Files {
		if !f.Online || f.Path == "" {
			continue
		}
		st, err := os.Stat(f.Path)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		if st.Size() > maxBookFile {
			return BookFile{}, fmt.Errorf("%q is bigger than %d MB, which is the most a plugin can hold at once", title, maxBookFile>>20)
		}
		data, err := os.ReadFile(f.Path)
		if err != nil {
			return BookFile{}, fmt.Errorf("Glossa could not read the file of %q: %w", title, err)
		}
		if int64(len(data)) > maxBookFile {
			return BookFile{}, fmt.Errorf("%q is bigger than %d MB, which is the most a plugin can hold at once", title, maxBookFile>>20)
		}
		return BookFile{Data: data, Name: filepath.Base(f.Path), Format: strings.ToLower(f.Format)}, nil
	}
	return BookFile{}, fmt.Errorf("the file of %q is not on this computer right now (is its drive connected?)", title)
}

// booksFile is glossa.books.file. It runs off the plugin's goroutine.
func (r *Runtime) booksFile(ctx context.Context, inv *Invocation, id string) (any, error) {
	if r.svc.BookFiles == nil {
		return nil, errors.New("sending a book's file is not available here")
	}
	f, err := r.svc.BookFiles.File(ctx, id)
	var pc *PersonalCopyError
	if errors.As(err, &pc) {
		f, err = r.personalCopy(ctx, inv, id, pc)
	}
	if err != nil {
		return nil, err
	}
	h, err := r.Hold(f.Data)
	if err != nil {
		return nil, err
	}
	return map[string]any{"file": h, "name": f.Name, "size": len(f.Data), "format": f.Format}, nil
}
