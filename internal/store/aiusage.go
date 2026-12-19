package store

import (
	"context"
	"database/sql"
	"errors"
)

// aiSendsKeep is how long a send is kept: the longest window a cap may have (licence.maxAICapDays) with a margin.
const aiSendsKeep = 400 * 24 * 60 * 60 * 1000

// AIGrant is what ReserveAISend allowed.
type AIGrant struct {
	Granted int   // characters recorded as sent
	Oldest  int64 // Unix milliseconds of the oldest send still in the window, or 0 when there is none
}

// ReserveAISend records that up to want characters of a work go to an online model, as far as the cap
// allows: the window since (Unix milliseconds) may hold capChars in all. With all, it records want or
// nothing. The check and the record are one statement, so two programs sharing the library cannot both
// take the last of the share. Like reading_sessions, the table is local to the device and never logged.
func (s *Store) ReserveAISend(ctx context.Context, kind, id string, since, now int64, capChars, want int, all bool) (AIGrant, error) {
	var g AIGrant
	allInt := 0
	if all {
		allInt = 1
	}
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO ai_sends (work_kind, work_id, chars, sent_at)
		SELECT ?, ?, g, ? FROM (
			SELECT CASE WHEN ? = 1 AND avail < ? THEN 0 ELSE MAX(0, MIN(?, avail)) END AS g FROM (
				SELECT ? - COALESCE((SELECT SUM(chars) FROM ai_sends WHERE work_kind = ? AND work_id = ? AND sent_at >= ?), 0) AS avail))
		WHERE g > 0 RETURNING chars`,
		kind, id, now, allInt, want, want, capChars, kind, id, since).Scan(&g.Granted)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return g, err
	}
	_, g.Oldest, err = s.AISent(ctx, kind, id, since)
	return g, err
}

// AISent is the characters of a work sent since the time (Unix milliseconds), and when the oldest of those was sent.
func (s *Store) AISent(ctx context.Context, kind, id string, since int64) (used int, oldest int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(chars), 0), COALESCE(MIN(sent_at), 0) FROM ai_sends
		WHERE work_kind = ? AND work_id = ? AND sent_at >= ?`, kind, id, since).Scan(&used, &oldest)
	return used, oldest, err
}

// WorkSize is a work's kept size in characters, or false when none is kept.
func (s *Store) WorkSize(ctx context.Context, kind, id string) (int, bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT chars FROM work_sizes WHERE work_kind = ? AND work_id = ?`, kind, id).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return n, err == nil, err
}

// PutWorkSize keeps a work's size.
func (s *Store) PutWorkSize(ctx context.Context, kind, id string, chars int) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO work_sizes (work_kind, work_id, chars) VALUES (?, ?, ?)
		ON CONFLICT(work_kind, work_id) DO UPDATE SET chars = excluded.chars`, kind, id, chars)
	return err
}

// pruneAISends deletes the sends too old to count in any window.
func (s *Store) pruneAISends(now int64) error {
	_, err := s.db.Exec(`DELETE FROM ai_sends WHERE sent_at < ?`, now-aiSendsKeep)
	return err
}
