package sync

import (
	"context"
	"errors"
	"sort"

	"github.com/Perlsowisdom/glossa/internal/picture"
)

// Pictures (ADR 0021, T72). The description of a picture is the `pictures` table, which travels in the change files like any
// other table; the bytes travel as blobs, exactly as a book does (blob.go): cut into pieces of at most 4 MiB (a 10 MB picture is
// three pieces and a manifest, so no file in the folder is larger than a book's piece), each compressed and encrypted with the
// folder's key, named by the SHA-256 of the picture. A picture is sent once whatever number of notes use it. A device that has
// a note naming a picture it does not have yet shows a placeholder until the next sync brings the bytes.

type picRow struct {
	id      string
	size    int64
	deleted int64
}

func (e *Engine) pictureRows(ctx context.Context) ([]picRow, error) {
	rows, err := e.st.Query(ctx, `SELECT id, size_bytes, COALESCE(deleted_at, 0) FROM pictures ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []picRow
	for rows.Next() {
		var r picRow
		if err := rows.Scan(&r.id, &r.size, &r.deleted); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// sendPictures puts into the folder every picture this device has that the folder does not.
func (e *Engine) sendPictures(ctx context.Context, res *BlobResult) error {
	if err := picture.Reconcile(ctx, e.st); err != nil {
		return err
	}
	rows, err := e.pictureRows(ctx)
	if err != nil {
		return err
	}
	have, err := e.blobsInFolder(ctx)
	if err != nil {
		return err
	}
	mine, err := e.st.PictureDataIDs(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.deleted != 0 || !mine[r.id] {
			continue
		}
		if _, ok := have[r.id]; ok {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		data, ok, err := e.st.PictureData(ctx, r.id)
		if err != nil || !ok {
			continue
		}
		wrote, err := e.putBlobData(ctx, r.id, data, func(int64) {})
		switch {
		case errors.Is(err, errChanged):
			// not the bytes its name says: leave it; a sync never sends what does not match.
		case err != nil:
			if errors.Is(err, ErrFolderMissing) || errors.Is(err, context.Canceled) {
				return err
			}
			res.Failed = append(res.Failed, BlobFailure{Name: "picture " + r.id[:8], Error: plain(err)})
		case wrote:
			res.PicturesSent++
		}
	}
	return nil
}

// receivePictures brings the bytes of every picture a note here names (or any live picture) that this device lacks.
func (e *Engine) receivePictures(ctx context.Context, res *BlobResult) error {
	rows, err := e.pictureRows(ctx)
	if err != nil {
		return err
	}
	mine, err := e.st.PictureDataIDs(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.deleted != 0 || mine[r.id] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := e.getBlobData(ctx, r.id, picture.MaxBytes, func(int64) {})
		switch {
		case errors.Is(err, ErrMissingFile):
			res.PicturesWaiting++
		case err != nil:
			if errors.Is(err, ErrFolderMissing) || errors.Is(err, context.Canceled) {
				return err
			}
			res.Failed = append(res.Failed, BlobFailure{Name: "picture " + r.id[:8], Error: plain(err)})
		default:
			if err := e.st.PutPictureData(ctx, r.id, data); err != nil {
				return err
			}
			res.PicturesReceived++
		}
	}
	return nil
}

// collectPictures removes from the folder the blobs of pictures that were deleted (nothing uses them) and have stayed deleted
// for the grace period, which also lets a note that was restored from the bin on a device that was offline find its picture.
func (e *Engine) collectPictures(ctx context.Context, res *BlobResult) error {
	rows, err := e.pictureRows(ctx)
	if err != nil {
		return err
	}
	have, err := e.blobsInFolder(ctx)
	if err != nil {
		return err
	}
	grace := max(e.BlobGrace, 0)
	now := e.Now().UnixMilli()
	var dead []string
	for _, r := range rows {
		if _, ok := have[r.id]; ok && r.deleted != 0 && now-r.deleted >= grace.Milliseconds() {
			dead = append(dead, r.id)
		}
	}
	sort.Strings(dead)
	for _, id := range dead {
		if err := e.removeBlob(ctx, id); err != nil {
			return err
		}
		res.Collected++
	}
	return nil
}
