package store

import (
	"context"
	"database/sql"
	"errors"
)

// This device's copies of picture bytes (picture_data; never logged, never in a change record or a snapshot).
// The shared description of a picture is the pictures table, written through Write like any other row; the bytes are
// kept here, next to it, in the same file, so a backup of library.db holds them and a picture row and its bytes
// can be written in one step. ADR 0021.

// PutPictureData keeps the bytes of a picture on this device. Putting the same id again changes nothing.
func (s *Store) PutPictureData(ctx context.Context, id string, data []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO picture_data (id, data) VALUES (?, ?) ON CONFLICT(id) DO NOTHING`, id, data)
	return err
}

// PictureData reads the bytes of a picture; ok is false when this device does not have them (yet).
func (s *Store) PictureData(ctx context.Context, id string) (data []byte, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT data FROM picture_data WHERE id = ?`, id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return data, err == nil, err
}

// HasPictureData tells whether this device holds the bytes of a picture.
func (s *Store) HasPictureData(ctx context.Context, id string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM picture_data WHERE id = ?`, id).Scan(&n)
	return n > 0, err
}

// PictureDataIDs lists the pictures whose bytes this device holds.
func (s *Store) PictureDataIDs(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM picture_data`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// DeletePictureData removes this device's copy of a picture's bytes.
func (s *Store) DeletePictureData(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM picture_data WHERE id = ?`, id)
	return err
}
