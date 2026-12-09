package store

import (
	"context"
	"database/sql"
	"errors"
)

// ReadingSession is one stretch of reading a book on this device (reading_sessions: never logged, never synced).
type ReadingSession struct {
	ID        string `json:"id"`
	ItemID    string `json:"item_id"`
	StartedAt int64  `json:"started_at"` // Unix milliseconds
	EndedAt   int64  `json:"ended_at"`
	Seconds   int    `json:"seconds"`
}

// LastReadingSession is the book's most recent session, or false when it has none.
func (s *Store) LastReadingSession(ctx context.Context, itemID string) (ReadingSession, bool, error) {
	var r ReadingSession
	err := s.db.QueryRowContext(ctx, `SELECT id, item_id, started_at, ended_at, seconds FROM reading_sessions
		WHERE item_id = ? ORDER BY ended_at DESC, started_at DESC LIMIT 1`, itemID).Scan(&r.ID, &r.ItemID, &r.StartedAt, &r.EndedAt, &r.Seconds)
	if errors.Is(err, sql.ErrNoRows) {
		return ReadingSession{}, false, nil
	}
	return r, err == nil, err
}

// PutReadingSession writes a session, or replaces the one with its id.
func (s *Store) PutReadingSession(ctx context.Context, r ReadingSession) error {
	if r.ID == "" {
		r.ID = NewID()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO reading_sessions (id, item_id, started_at, ended_at, seconds) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET started_at = excluded.started_at, ended_at = excluded.ended_at, seconds = excluded.seconds`,
		r.ID, r.ItemID, r.StartedAt, r.EndedAt, r.Seconds)
	return err
}

// ReadingSessions lists the sessions that ended at or after since (Unix milliseconds) and have counted time, oldest first.
func (s *Store) ReadingSessions(ctx context.Context, since int64, limit int) ([]ReadingSession, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, item_id, started_at, ended_at, seconds FROM reading_sessions
		WHERE ended_at >= ? AND seconds > 0 ORDER BY ended_at, id LIMIT ?`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReadingSession{}
	for rows.Next() {
		var r ReadingSession
		if err := rows.Scan(&r.ID, &r.ItemID, &r.StartedAt, &r.EndedAt, &r.Seconds); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
