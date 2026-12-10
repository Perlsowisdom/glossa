package backup

import (
	"bytes"
	"context"
	"database/sql"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/picture"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// A backup copy of the library holds the pictures (they live in library.db), and a data export writes them beside the notes
// and brings them back on import.
func TestPicturesInBackupAndExport(t *testing.T) {
	ctx := context.Background()
	s, dir := openStore(t)
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 5, 4)))
	p, err := picture.Add(ctx, s, b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	body := "Look\n\n" + picture.Ref{ID: p.ID, Caption: "Map"}.Line()
	if err := s.Write(ctx, "note.create", func(tx *store.Tx) error {
		return tx.Create("notes", store.Row{"id": "N1", "body_md": body, "created_at": int64(1), "updated_at": int64(1)})
	}); err != nil {
		t.Fatal(err)
	}
	r := registry(dir)

	bk := run[BackupResult](t, r, s, "backup.create", BackupParams{})
	db, err := sql.Open("sqlite", bk.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM picture_data WHERE id = ?`, p.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the backup copy lacks the picture: %d %v", n, err)
	}

	ex := run[ExportResult](t, r, s, "export.data", ExportParams{Path: filepath.Join(dir, "out")})
	file := filepath.Join(ex.Path, "pictures", p.ID+".png")
	data, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(data, b.Bytes()) {
		t.Fatalf("the export has no picture file: %v", err)
	}

	s2, dir2 := openStore(t)
	run[ImportResult](t, registry(dir2), s2, "import.data", ImportParams{Path: ex.Path})
	info, err := picture.Lookup(ctx, s2, p.ID)
	if err != nil || !info.Present {
		t.Fatalf("the imported note's picture is missing: %+v %v", info, err)
	}
}
