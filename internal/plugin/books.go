package plugin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// glossa.books.add (the books.add permission, ADR 0017 addendum of T56a): a plugin hands Glossa a book file it holds as a handle and
// a few details about the book, and Glossa adds it the way the person adds a book by hand: it is copied into the library folder and
// scanned (library.add_files), so the format check and the duplicate rule are the ones for any book. There is no call here that
// changes or removes a book: the details only fill in a book this call has just added, and a book that was already in the library is
// left exactly as it is.

// BooksIntoEnv is for tests of the whole app: the folder books a plugin adds are copied into, so a test never writes in the person's
// Documents folder. Without it (and without Manager.BooksInto) the library folder in Documents is used.
const BooksIntoEnv = "GLOSSA_PLUGIN_BOOKS_INTO"

// maxAddBytes is the largest file a plugin may add (what a plugin can hold at once). Tests lower it.
var maxAddBytes = int64(maxHeldFile)

// NewBook is a book a plugin wants added.
type NewBook struct {
	Name      string // the file's name, with its extension; the extension says the format
	Data      []byte
	Title     string
	Subtitle  string
	Authors   []string
	Publisher string
	ISBN      string
	Series    string
	SeriesNo  string
	Language  string
	Year      int
}

// AddedBook says what happened. Added is false when the library already had this exact file; ID is the library book either way.
type AddedBook struct {
	ID    string
	Added bool
}

var addFormats = map[string]string{".epub": "epub", ".pdf": "pdf", ".docx": "docx", ".html": "html", ".htm": "html", ".xhtml": "html",
	".md": "md", ".markdown": "md", ".txt": "txt"}

// booksAdd is the plugin-facing call. in is what the plugin gave; the file is the bytes behind its handle.
func (r *Runtime) booksAdd(ctx context.Context, in map[string]any, file []byte) (any, error) {
	if r.svc.Books == nil {
		return nil, errors.New("there is no library open")
	}
	b := NewBook{Name: str(in["name"]), Data: file, Title: str(in["title"]), Subtitle: str(in["subtitle"]), Publisher: str(in["publisher"]),
		ISBN: str(in["isbn"]), Series: str(in["series"]), SeriesNo: str(in["seriesNo"]), Language: str(in["language"])}
	if n, ok := in["year"].(float64); ok && n >= 1 && n <= 3000 {
		b.Year = int(n)
	}
	if list, ok := in["authors"].([]any); ok {
		for _, a := range list {
			if s := strings.TrimSpace(str(a)); s != "" && len(b.Authors) < 20 {
				b.Authors = append(b.Authors, s)
			}
		}
	}
	got, err := r.svc.Books.Add(ctx, b)
	if err != nil {
		return nil, err
	}
	return map[string]any{"bookId": got.ID, "added": got.Added, "alreadyThere": !got.Added}, nil
}

// cleanBookName keeps a plain file name: no folders, no characters a file system refuses, up to 120 characters before the extension.
func cleanBookName(name string) (string, string, error) {
	name = strings.TrimSpace(name)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	ext := strings.ToLower(filepath.Ext(name))
	format, ok := addFormats[ext]
	if !ok {
		return "", "", errors.New("that is not a kind of book Glossa can read (EPUB, PDF, Word, HTML, Markdown or plain text)")
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	var sb strings.Builder
	for _, c := range stem {
		switch {
		case c < 32, strings.ContainsRune(`<>:"/\|?*`, c):
			sb.WriteRune(' ')
		default:
			sb.WriteRune(c)
		}
	}
	stem = strings.Join(strings.Fields(sb.String()), " ")
	if r := []rune(stem); len(r) > 120 {
		stem = strings.TrimSpace(string(r[:120]))
	}
	stem = strings.Trim(stem, ". ")
	if stem == "" {
		stem = "book"
	}
	return stem + ext, format, nil
}

// looksLike says whether the bytes are what the format says: a zip for EPUB and Word, "%PDF-" for PDF, text for the rest.
func looksLike(format string, data []byte) bool {
	switch format {
	case "epub", "docx":
		return bytes.HasPrefix(data, []byte("PK\x03\x04"))
	case "pdf":
		head := data[:min(len(data), 1024)]
		return bytes.Contains(head, []byte("%PDF-"))
	}
	return utf8.Valid(data[:min(len(data), 4096)]) && !bytes.Contains(data[:min(len(data), 4096)], []byte{0})
}

// registryBooks adds books through the library's own commands.
type registryBooks struct {
	reg  *command.Registry
	env  *command.Env
	into string
}

func (b registryBooks) run(ctx context.Context, id string, params, out any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	res, err := b.reg.Run(ctx, b.env, id, raw)
	if err != nil {
		var ce *command.Error
		if errors.As(err, &ce) {
			return errors.New(ce.Message)
		}
		return err
	}
	if out == nil {
		return nil
	}
	back, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return json.Unmarshal(back, out)
}

func (b registryBooks) Add(ctx context.Context, nb NewBook) (AddedBook, error) {
	if b.env == nil || b.env.Store == nil {
		return AddedBook{}, errors.New("there is no library open")
	}
	name, format, err := cleanBookName(nb.Name)
	if err != nil {
		return AddedBook{}, err
	}
	switch {
	case len(nb.Data) == 0:
		return AddedBook{}, errors.New("that file is empty")
	case int64(len(nb.Data)) > maxAddBytes:
		return AddedBook{}, fmt.Errorf("that book is bigger than %d MB, which is the most a plugin can add", maxAddBytes>>20)
	case !looksLike(format, nb.Data):
		return AddedBook{}, fmt.Errorf("that file is not really %s", strings.ToUpper(format))
	}
	sum := sha256.Sum256(nb.Data)
	hash := hex.EncodeToString(sum[:])
	if id, err := b.bookWith(ctx, hash); err != nil || id != "" {
		return AddedBook{ID: id}, err // the library has this exact file: it is left as it is
	}
	tmp, err := os.MkdirTemp("", "glossa-plugin-book-")
	if err != nil {
		return AddedBook{}, err
	}
	defer os.RemoveAll(tmp)
	src := filepath.Join(tmp, name)
	if err := os.WriteFile(src, nb.Data, 0o600); err != nil {
		return AddedBook{}, err
	}
	var added struct {
		Added  int `json:"added"`
		Errors []struct {
			Error string `json:"error"`
		} `json:"errors"`
	}
	if err := b.run(ctx, "library.add_files", map[string]any{"files": []string{src}, "into": b.into}, &added); err != nil {
		return AddedBook{}, err
	}
	id, err := b.bookWith(ctx, hash)
	if err != nil {
		return AddedBook{}, err
	}
	if id == "" {
		why := "Glossa could not add that book"
		if len(added.Errors) > 0 {
			why += ": " + added.Errors[0].Error
		}
		return AddedBook{}, errors.New(why)
	}
	b.describe(ctx, id, nb)
	return AddedBook{ID: id, Added: true}, nil
}

// bookWith finds the live library book that has a file with this hash ("" when none).
func (b registryBooks) bookWith(ctx context.Context, hash string) (string, error) {
	var id string
	rows, err := b.env.Store.Query(ctx, `SELECT f.item_id FROM files f JOIN items i ON i.id = f.item_id
		WHERE f.sha256 = ? AND f.deleted_at IS NULL AND i.deleted_at IS NULL ORDER BY f.id LIMIT 1`, hash)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	if rows.Next() {
		err = rows.Scan(&id)
	}
	if err == nil {
		err = rows.Err()
	}
	return id, err
}

// describe puts the details the plugin gave on the book this call added. It never fails the add: the book is in either way.
func (b registryBooks) describe(ctx context.Context, id string, nb NewBook) {
	p := map[string]any{"id": id}
	set := func(key, v string) {
		if v = strings.TrimSpace(v); v != "" && len(v) <= 300 {
			p[key] = v
		}
	}
	set("title", nb.Title)
	set("subtitle", nb.Subtitle)
	set("publisher", nb.Publisher)
	set("isbn", nb.ISBN)
	set("series", nb.Series)
	set("series_no", nb.SeriesNo)
	set("language", nb.Language)
	if nb.Year > 0 {
		p["year"] = nb.Year
	}
	if len(nb.Authors) > 0 {
		p["authors"] = nb.Authors
	}
	if len(p) > 1 {
		_ = b.run(ctx, "library.update_item", p, nil)
	}
}
