package bible

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/verse"
)

// Made-up lines in the layout of the SBLGNT book files (title line, then "Book C:V<TAB>text"), with a byte order mark and
// Windows line ends, the apparatus signs, and a line that is not a verse of the New Testament.
func TestInstallSBLGNTFiles(t *testing.T) {
	lib := NewLibrary(t.TempDir())
	t.Cleanup(lib.Close)
	jude := "\xef\xbb\xbfΙΟΥΔΑ\r\nJude 1:1\tΙούδας ⸀δοῦλος, ⸂ἀδελφὸς δὲ⸃ Ἰακώβου· \r\nJude 1:2\tἔλεος ὑμῖν.\r\n"
	mark := "ΚΑΤΑ ΜΑΡΚΟΝ\nMark 16:9\t⟦Ἀναστὰς δὲ πρωῒ.\nMark 16:10\tἐκείνη πορευθεῖσα.⟧\nMark 99:1\tnot a verse\nGen 1:1\tnot a New Testament book\n"
	m, warnings, err := lib.InstallSBLGNT(context.Background(), InstallOptions{ID: "sbl", Name: "SBLGNT", Language: "grc", Versification: "english"},
		[]io.Reader{strings.NewReader(mark), strings.NewReader(jude)})
	if err != nil {
		t.Fatal(err)
	}
	if m.VerseCount != 4 || len(warnings) != 2 {
		t.Errorf("verses %d, warnings %v", m.VerseCount, warnings)
	}
	mod, err := lib.Get("sbl")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[verse.ID]string{
		65001001: "Ιούδας δοῦλος, ἀδελφὸς δὲ Ἰακώβου·", // the signs are gone, the spaces are tidy
		41016009: "⟦Ἀναστὰς δὲ πρωῒ.",                  // the edition's brackets stay
		41016010: "ἐκείνη πορευθεῖσα.⟧",
	} {
		vs, err := mod.Read(context.Background(), verse.Range{Start: id, End: id})
		if err != nil || len(vs) != 1 || vs[0].Text != want {
			t.Errorf("%d: %v %v", id, vs, err)
		}
	}
}
