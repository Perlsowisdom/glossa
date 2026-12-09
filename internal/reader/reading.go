package reader

import (
	"context"
	"strconv"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/annotations"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// Reading sessions and the reading place, for the plugins that have the "reading" permission (T68a, ADR 0017 addendum, ADR 0009
// note). The interface sends a beat every few seconds while a book is open, the window has focus and the person did something in the
// last few minutes. A beat is the whole of what Glossa knows about when someone read: it never says what was read.

const (
	// beatGap is the longest time between two beats that still counts as one stretch of reading. The interface beats every 15 s, so
	// a longer silence means the person stopped (or the window lost focus, or the book was closed): the next beat starts a new session.
	beatGapMS = 45_000
	// maxSessions is the most one list of sessions holds.
	maxSessions = 5000
)

// BeatParams is what book.reading_beat takes.
type BeatParams struct {
	ItemID string `json:"item_id" required:"true" desc:"The library book that is open and being read"`
}

// beatCmd counts the time since the last beat when it is within beatGapMS, and otherwise starts a new session. Time only goes
// forward: a beat that arrives with the clock set back changes nothing.
func (s *service) beatCmd(ctx context.Context, env *command.Env, p BeatParams) (store.ReadingSession, error) {
	if err := itemExists(ctx, env.Store, p.ItemID); err != nil {
		return store.ReadingSession{}, err
	}
	t := s.ms()
	last, ok, err := env.Store.LastReadingSession(ctx, p.ItemID)
	if err != nil {
		return store.ReadingSession{}, err
	}
	switch {
	case ok && t < last.EndedAt:
		return last, nil
	case ok && t-last.EndedAt <= beatGapMS:
		last.EndedAt = t
		last.Seconds = int((t - last.StartedAt) / 1000)
	case ok && last.Seconds == 0: // a lone beat that nothing followed: reuse its row
		last.StartedAt, last.EndedAt = t, t
	default:
		last = store.ReadingSession{ItemID: p.ItemID, StartedAt: t, EndedAt: t}
	}
	return last, env.Store.PutReadingSession(ctx, last)
}

// SessionsParams is what book.reading_sessions takes.
type SessionsParams struct {
	Since int64 `json:"since,omitempty" desc:"Only sessions that ended at or after this time, in Unix milliseconds"`
	Limit int   `json:"limit,omitempty" desc:"At most this many, oldest first (default 1000)"`
}

func (s *service) sessionsCmd(ctx context.Context, env *command.Env, p SessionsParams) ([]store.ReadingSession, error) {
	if env.Store == nil {
		return nil, command.Errorf("unavailable", "no library is open")
	}
	limit := p.Limit
	if limit < 1 {
		limit = 1000
	}
	return env.Store.ReadingSessions(ctx, max(p.Since, 0), min(limit, maxSessions))
}

// Place is where a book is open, in the terms other reading apps use: the chapter or page counted from 0 and, for an EPUB, a CFI.
type Place struct {
	ItemID    string `json:"item_id"`
	Saved     bool   `json:"saved" desc:"Whether a position has been saved for the book"`
	Format    string `json:"format,omitempty" enum:"epub,pdf,other" desc:"epub, pdf, or other for the formats with one section"`
	Spine     *int   `json:"spine,omitempty" desc:"EPUB: the chapter's place in the reading order, from 0"`
	CFI       string `json:"cfi,omitempty" desc:"EPUB: the place as an EPUB CFI, with the chapter's own part"`
	Page      *int   `json:"page,omitempty" desc:"PDF: the page, from 0"`
	Para      int    `json:"para,omitempty" desc:"Glossa's own paragraph number at the top of the view, 0 for the start of the section"`
	UpdatedAt int64  `json:"updated_at,omitempty" desc:"When the position was saved, in Unix milliseconds"`
}

func (s *service) placeCmd(ctx context.Context, env *command.Env, p BookParams) (Place, error) {
	b, err := s.open(ctx, env, p.ItemID, p.FileID)
	if err != nil {
		return Place{}, err
	}
	pos, err := loadPosition(ctx, env.Store, b.item.ID)
	if err != nil {
		return Place{}, err
	}
	return s.placeOf(b, pos), nil
}

// placeOf describes a saved position. A chapter that cannot be read still gives its number.
func (s *service) placeOf(b book, pos *Position) Place {
	out := Place{ItemID: b.item.ID}
	if pos == nil || pos.Section < 1 {
		return out
	}
	out.Saved, out.UpdatedAt, out.Para = true, pos.UpdatedAt, pos.Para
	switch b.file.Format {
	case "pdf":
		out.Format = "pdf"
		pg := pos.Section - 1
		out.Page = &pg
	case "epub":
		out.Format = "epub"
		sp := pos.Section - 1
		out.Spine = &sp
		if t, err := openText(b); err == nil {
			defer t.Close()
			out.CFI = epubPlace(t, pos.Section, pos.Para)
		}
	default:
		out.Format = "other"
	}
	return out
}

// epubPlace is the CFI of the top of a paragraph: the chapter's own part, then the steps down to its first text. Without a
// paragraph, or when the chapter cannot be read, it is the chapter's CFI alone.
func epubPlace(t *bookText, section, para int) string {
	base := strings.TrimSuffix(t.e.cfi(section), ")")
	if para < 1 {
		return base + ")"
	}
	ch, err := t.chapter(section)
	if err != nil {
		return base + ")"
	}
	path, off, ok := cfiAt(ch.r.runs, para, 0, false)
	if !ok {
		return base + ")"
	}
	var sb strings.Builder
	sb.WriteString(base)
	for _, n := range path {
		sb.WriteString("/" + strconv.Itoa(n))
	}
	sb.WriteString(":" + strconv.Itoa(off) + ")")
	return sb.String()
}

// SetPlaceParams is what book.set_place takes.
type SetPlaceParams struct {
	BookParams
	Spine *int   `json:"spine,omitempty" desc:"EPUB: the chapter's place in the reading order, from 0"`
	CFI   string `json:"cfi,omitempty" desc:"EPUB: an EPUB CFI; it finds the paragraph, and the chapter when spine is not given"`
	Page  *int   `json:"page,omitempty" desc:"PDF: the page, from 0"`
	// AskedAt is when whoever wants the move asked for it, in Unix milliseconds. An open book follows the move only if the
	// person has not moved since; the reader's own events carry this time.
	AskedAt int64 `json:"asked_at,omitempty" desc:"When the move was asked for, in Unix milliseconds; an open book follows it only if the person has not moved since"`
}

// setPlaceCmd moves the saved position the way the reader does (book.set_position, logged like any change). It does not know
// whether the book is open in a window: the caller says so with an event, and the reader decides whether to follow.
func (s *service) setPlaceCmd(ctx context.Context, env *command.Env, p SetPlaceParams) (Place, error) {
	b, err := s.open(ctx, env, p.ItemID, p.FileID)
	if err != nil {
		return Place{}, err
	}
	section, para := 1, 0
	switch b.file.Format {
	case "pdf":
		if p.Page == nil {
			return Place{}, command.Errorf("bad_params", "give the page")
		}
		n, err := pdfPages(b.file.Path)
		if err != nil {
			return Place{}, unreadable(err)
		}
		if *p.Page < 0 || *p.Page >= n {
			return Place{}, command.Errorf("not_found", "the book has no page %d (the first is 0)", *p.Page)
		}
		section = *p.Page + 1
	case "epub":
		section, para, err = s.epubTarget(b, p)
		if err != nil {
			return Place{}, err
		}
	}
	pos, err := s.setPositionCmd(ctx, env, SetPositionParams{BookParams: BookParams{ItemID: b.item.ID, FileID: b.file.ID}, Section: section, Para: para})
	if err != nil {
		return Place{}, err
	}
	return s.placeOf(b, &pos), nil
}

// epubTarget turns a spine number and a CFI into the section and paragraph the reader keeps. A CFI that does not fit the
// chapter still moves to the chapter.
func (s *service) epubTarget(b book, p SetPlaceParams) (section, para int, err error) {
	var rng *annotations.CFIRange
	if p.CFI != "" {
		r, perr := annotations.ParseCFI(p.CFI)
		if perr != nil && p.Spine == nil {
			return 0, 0, command.Errorf("bad_params", "that is not a place in an EPUB: %v", perr)
		}
		if perr == nil {
			rng = &r
		}
	}
	switch {
	case p.Spine != nil:
		section = *p.Spine + 1
	case rng != nil && rng.Spine > 0:
		section = rng.Spine
	default:
		return 0, 0, command.Errorf("bad_params", "give the chapter (spine) or a CFI that names it")
	}
	t, err := openText(b)
	if err != nil {
		return 0, 0, err
	}
	defer t.Close()
	if section < 1 || section > t.sections() {
		return 0, 0, command.Errorf("not_found", "the book has no chapter %d (the first is 0)", section-1)
	}
	if rng != nil && (rng.Spine == 0 || rng.Spine == section) {
		if ch, cerr := t.chapter(section); cerr == nil {
			steps := make([]int, len(rng.Start.Steps))
			for i, st := range rng.Start.Steps {
				steps[i] = st.N
			}
			if pa, _, ok := positionOf(ch.r.runs, steps, rng.Start.Offset, false); ok {
				para = pa
			}
		}
	}
	return section, para, nil
}
