package reader

import (
	"context"
	"database/sql"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/annotations"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/logosimport"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// BookMatch is a library book a file's "about" record may be.
type BookMatch struct {
	ItemID  string   `json:"item_id"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
	How     string   `json:"how" enum:"given,remembered,isbn,title" desc:"given: chosen by the person; remembered: confirmed before; isbn: the same ISBN; title: the same title and author"`
}

// isbn13 writes an ISBN-10 or ISBN-13 as ISBN-13 digits, so the two forms of one book agree.
func isbn13(s string) string {
	c := cleanISBN(s)
	switch len(c) {
	case 13:
		return c
	case 10:
		core := "978" + c[:9]
		sum := 0
		for i, r := range core {
			d := int(r - '0')
			if i%2 == 1 {
				d *= 3
			}
			sum += d
		}
		return core + string(rune('0'+(10-sum%10)%10))
	}
	return ""
}

// matchKeys are the ways a file's about record is remembered: each ISBN, and the title with the authors' surnames.
func matchKeys(a annotations.About) []string {
	var keys []string
	for _, id := range a.Identifier {
		if n := isbn13(id); n != "" {
			keys = append(keys, "isbn:"+n)
		}
	}
	if t := strings.Join(strings.Fields(strings.ToLower(a.Title)), " "); t != "" {
		keys = append(keys, "title:"+t+"|"+strings.ToLower(strings.Join(a.Creator, ";")))
	}
	return keys
}

func (s *service) bookMatch(ctx context.Context, env *command.Env, id, how string) (BookMatch, bool) {
	res, err := s.reg.Run(ctx, env, "library.item", []byte(`{"id":"`+id+`"}`))
	if err != nil {
		return BookMatch{}, false
	}
	it, ok := res.(library.Item)
	if !ok {
		return BookMatch{}, false
	}
	m := BookMatch{ItemID: it.ID, Title: it.Title, Authors: []string{}, How: how}
	for _, p := range it.People {
		if p.Role == "author" {
			m.Authors = append(m.Authors, p.Name)
		}
	}
	return m, true
}

// findBook looks for the library book a file is about: one the person confirmed before, then the same ISBN, then the
// same title and author by From Logos's rules (logosimport.MatchAll). It never guesses past that.
func (s *service) findBook(ctx context.Context, env *command.Env, a annotations.About) (BookMatch, bool) {
	keys := matchKeys(a)
	for _, k := range keys {
		var id string
		err := env.Store.QueryRow(ctx, `SELECT m.item_id FROM annotation_matches m JOIN items i ON i.id = m.item_id
			WHERE m.match_key = ? AND i.deleted_at IS NULL`, k).Scan(&id)
		if err == nil {
			if m, ok := s.bookMatch(ctx, env, id, "remembered"); ok {
				return m, true
			}
		} else if err != sql.ErrNoRows {
			return BookMatch{}, false
		}
	}
	want := map[string]bool{}
	for _, k := range keys {
		if strings.HasPrefix(k, "isbn:") {
			want[strings.TrimPrefix(k, "isbn:")] = true
		}
	}
	if len(want) > 0 {
		rows, err := env.Store.Query(ctx, `SELECT id, isbn FROM items WHERE deleted_at IS NULL AND isbn IS NOT NULL AND isbn <> ''`)
		if err == nil {
			var hit string
			for rows.Next() {
				var id, isbn string
				if rows.Scan(&id, &isbn) == nil && want[isbn13(isbn)] && hit == "" {
					hit = id
				}
			}
			rows.Close()
			if hit != "" {
				if m, ok := s.bookMatch(ctx, env, hit, "isbn"); ok {
					return m, true
				}
			}
		}
	}
	if strings.TrimSpace(a.Title) == "" {
		return BookMatch{}, false
	}
	var free []logosimport.FreeItem
	for offset := 0; ; offset += 1000 {
		res, err := s.reg.Run(ctx, env, "library.items", []byte(`{"limit":1000,"offset":`+itoa(offset)+`}`))
		if err != nil {
			break
		}
		list, ok := res.(library.ItemsResult)
		if !ok {
			break
		}
		for _, it := range list.Items {
			name := it.Title
			if it.Subtitle != "" {
				name += ": " + it.Subtitle
			}
			free = append(free, logosimport.FreeItem{Source: "library", ID: it.ID, Name: name, About: strings.Join(it.Authors, "; "), Language: it.Language, Kind: "any", Installed: true})
		}
		if len(list.Items) < 1000 {
			break
		}
	}
	got := logosimport.MatchAll([]logosimport.Book{{Title: a.Title, Authors: strings.Join(a.Creator, "; "), Type: "text.monograph"}}, free)
	if m, ok := got[0]; ok {
		return s.bookMatch(ctx, env, m.Item.ID, "title")
	}
	return BookMatch{}, false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// rememberMatch keeps that a file's about record is this book, so the person is not asked again.
func rememberMatch(tx *store.Tx, a annotations.About, itemID string, at int64) error {
	for _, k := range matchKeys(a) {
		cur, err := tx.Get("annotation_matches", store.Row{"match_key": k})
		if err != nil {
			if err := tx.Create("annotation_matches", store.Row{"match_key": k, "item_id": itemID, "confirmed_at": at}); err != nil {
				return err
			}
			continue
		}
		if cur["item_id"] != itemID {
			if err := tx.Update("annotation_matches", store.Row{"match_key": k}, store.Row{"item_id": itemID, "confirmed_at": at}); err != nil {
				return err
			}
		}
	}
	return nil
}
