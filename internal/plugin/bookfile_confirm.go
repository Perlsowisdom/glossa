package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/Perlsowisdom/glossa/internal/store"
)

// Personal copies with confirmation (ADR 0025 addendum, T95). A personal copy of an imported book, whose licence lets a copy be kept
// and sets no limit on copying it out, goes to a plugin only after the person confirms, in a dialog Glossa draws (never one the
// plugin made). The question is made here from the book's title, the plugin's name and its declared hosts, so a plugin cannot word it.

// Error codes books.file gives a plugin, in e.code. Neither message carries the book's title or any other detail.
const (
	CodeNeedsConfirmation = "needs_confirmation" // a personal copy, and nobody was there to ask (a sync run, or a call the person did not start)
	CodeDeclined          = "declined"           // the person was asked and said no
)

// The answers to the confirmation.
const (
	ChoiceOnce   = "once"   // Send this time
	ChoiceAlways = "always" // Always for this book with this plugin
	ChoiceNo     = "no"     // Don't send (the default; anything else is read as this)
)

// PersonalCopyError is what the licence check gives for a personal copy the person may allow. It stays inside Glossa: the plugin gets
// needs_confirmation or declined instead, or the file.
type PersonalCopyError struct {
	Title  string
	Reason error // why a copy that has not been confirmed does not go
}

func (e *PersonalCopyError) Error() string {
	if e.Reason != nil {
		return e.Reason.Error()
	}
	return "Not sent: this is a personal copy."
}
func (e *PersonalCopyError) Unwrap() error { return e.Reason }

type personalOKKey struct{}

// withPersonalOK marks a context as one whose personal copy the person has allowed. The licence is still read and checked in full.
func withPersonalOK(ctx context.Context) context.Context {
	return context.WithValue(ctx, personalOKKey{}, true)
}

func personalOK(ctx context.Context) bool { ok, _ := ctx.Value(personalOKKey{}).(bool); return ok }

// ConfirmRequest is the question Glossa draws for the person. Every part is Glossa's: nothing in it comes from the plugin's code.
type ConfirmRequest struct {
	ID     int      `json:"id"`
	Book   string   `json:"book" desc:"The book's title"`
	Plugin string   `json:"plugin" desc:"The plugin's name"`
	Hosts  []string `json:"hosts" desc:"The hosts the plugin declared it may send to"`
}

// FileAllow remembers the books a person said "Always" to, per book and plugin.
type FileAllow interface {
	Allowed(ctx context.Context, plugin, book string) bool
	Allow(ctx context.Context, plugin, book string) error
	// Forget drops everything allowed for the plugin.
	Forget(ctx context.Context, plugin string) error
	Count(ctx context.Context, plugin string) int
}

// StoreFileAllow keeps the allowed books in library.db as a setting called "plugin.device.books-file/<plugin>". It is a per-device
// setting, so it never syncs (see store/remote.go): the person's yes on this computer is not carried to another one. It is kept apart
// from the plugin's own settings, which the plugin can write, so the plugin cannot give itself an Always.
type StoreFileAllow struct{ Store *store.Store }

func allowKey(plugin string) string { return "plugin.device.books-file/" + plugin }

func (s StoreFileAllow) load(ctx context.Context, plugin string) []string {
	var raw string
	if err := s.Store.QueryRow(ctx, `SELECT value_json FROM settings WHERE key = ?`, allowKey(plugin)).Scan(&raw); err != nil {
		return nil
	}
	var v struct {
		Books []string `json:"books"`
	}
	if json.Unmarshal([]byte(raw), &v) != nil {
		return nil
	}
	return v.Books
}

func (s StoreFileAllow) Allowed(ctx context.Context, plugin, book string) bool {
	for _, b := range s.load(ctx, plugin) {
		if b == book {
			return true
		}
	}
	return false
}

func (s StoreFileAllow) Count(ctx context.Context, plugin string) int {
	return len(s.load(ctx, plugin))
}

func (s StoreFileAllow) Allow(ctx context.Context, plugin, book string) error {
	if s.Allowed(ctx, plugin, book) {
		return nil
	}
	books := append(s.load(ctx, plugin), book)
	sort.Strings(books)
	raw, err := json.Marshal(map[string]any{"books": books})
	if err != nil {
		return err
	}
	key := allowKey(plugin)
	return s.Store.Write(ctx, "plugin.books_file_allow", func(tx *store.Tx) error {
		k := store.Row{"key": key}
		if _, err := tx.Get("settings", k); errors.Is(err, store.ErrNotFound) {
			return tx.Create("settings", store.Row{"key": key, "value_json": string(raw)})
		} else if err != nil {
			return err
		}
		return tx.Update("settings", k, store.Row{"value_json": string(raw)})
	})
}

func (s StoreFileAllow) Forget(ctx context.Context, plugin string) error {
	key := allowKey(plugin)
	return s.Store.Write(ctx, "plugin.books_file_forget", func(tx *store.Tx) error {
		k := store.Row{"key": key}
		if _, err := tx.Get("settings", k); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil
			}
			return err
		}
		return tx.Delete("settings", k)
	})
}

// personalCopy settles a personal copy: the remembered Always, or the person's answer. It then reads the file again with the licence
// checked afresh (it may have changed while the dialog was open). inv is the call the person started, or nil.
func (r *Runtime) personalCopy(ctx context.Context, inv *Invocation, id string, pc *PersonalCopyError) (BookFile, error) {
	always := false
	if r.svc.FileAllow == nil || !r.svc.FileAllow.Allowed(ctx, r.m.ID, id) {
		if inv == nil {
			return BookFile{}, &codedError{code: CodeNeedsConfirmation, plain: true,
				msg: "This book needs the person's confirmation before its file is sent, and nobody was there to ask."}
		}
		switch r.askFile(ctx, inv, pc.Title) {
		case ChoiceOnce:
		case ChoiceAlways:
			always = true
		default:
			return BookFile{}, &codedError{code: CodeDeclined, plain: true, msg: "The person chose not to send this book."}
		}
	}
	f, err := r.svc.BookFiles.File(withPersonalOK(ctx), id)
	if err != nil {
		return BookFile{}, err
	}
	if always && r.svc.FileAllow != nil {
		_ = r.svc.FileAllow.Allow(ctx, r.m.ID, id)
	}
	return f, nil
}

// askFile puts the question to the person and waits. Anything but a clear "once" or "always" is no.
func (r *Runtime) askFile(ctx context.Context, inv *Invocation, title string) string {
	hosts := make([]string, 0, len(r.perms.Hosts))
	for h := range r.perms.Hosts {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	req := ConfirmRequest{Book: title, Plugin: r.name(), Hosts: hosts}
	var choice string
	if r.svc.ConfirmFile != nil {
		choice = r.svc.ConfirmFile(ctx, req)
	} else {
		ch := make(chan string, 1)
		r.mu.Lock()
		r.dlgID++
		req.ID = r.dlgID
		if r.cfm == nil {
			r.cfm = map[int]chan string{}
		}
		r.cfm[req.ID] = ch
		r.mu.Unlock()
		defer func() { r.mu.Lock(); delete(r.cfm, req.ID); r.mu.Unlock() }()
		select {
		case inv.events <- Event{Kind: "confirm", Confirm: &req}:
		default:
			return ChoiceNo
		}
		select {
		case choice = <-ch:
		case <-ctx.Done():
		case <-time.After(r.lim.DialogWait):
		}
	}
	if choice == ChoiceOnce || choice == ChoiceAlways {
		return choice
	}
	return ChoiceNo
}

// ReplyConfirm gives the person's answer to a confirmation Glossa asked. Only Glossa's own interface calls it.
func (r *Runtime) ReplyConfirm(id int, choice string) {
	r.mu.Lock()
	ch := r.cfm[id]
	r.mu.Unlock()
	if ch != nil {
		select {
		case ch <- choice:
		default:
		}
	}
}
