package sync

import (
	"testing"

	"github.com/Perlsowisdom/glossa/internal/store"
)

// Templates are settings rows (internal/document), and unlike a device's own settings they travel.
func TestTemplatesSync(t *testing.T) {
	folder := t.TempDir()
	a, b := newDev(t, "a"), newDev(t, "b")
	a.connect(folder)
	b.connect(folder)
	const value = `{"kind":"sermon","name":"Mine","body":"# One"}`
	a.write("template.save", func(tx *store.Tx) error {
		return tx.Create("settings", store.Row{"key": "template.abc", "value_json": value})
	})
	a.sync()
	b.sync()
	var got string
	if err := b.st.QueryRow(t.Context(), `SELECT value_json FROM settings WHERE key = 'template.abc'`).Scan(&got); err != nil || got != value {
		t.Fatalf("on the other device: %q, %v", got, err)
	}
}
