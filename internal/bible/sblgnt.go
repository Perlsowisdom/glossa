package bible

import (
	"bufio"
	"context"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/verse"
)

// The SBL Greek New Testament (Faithlife/SBLGNT on GitHub, CC BY 4.0) is published as one text file for each book:
// a title line, then one line for each verse, "Matt 1:1<TAB>text". The text carries the signs that point into the
// apparatus (⸀ ⸂ ⸃ and the dotted pair ⸁ ⸄ ⸅); Glossa does not install the apparatus, so it leaves those signs out. The
// brackets ⟦ ⟧ around the Pericope Adulterae (John 7:53-8:11) and the others the edition prints are kept: they are part of
// the text the edition shows.

// sblgntBooks are the book names the files use in a verse reference, in the order of the books from Matthew (verse book 40).
var sblgntBooks = strings.Fields("Matt Mark Luke John Acts Rom 1Cor 2Cor Gal Eph Phil Col 1Thess 2Thess 1Tim 2Tim Titus Phlm " +
	"Heb Jas 1Pet 2Pet 1John 2John 3John Jude Rev")

var (
	sblgntLine  = regexp.MustCompile(`^([1-3]?[A-Za-z]+) ([0-9]+):([0-9]+)\t(.*)$`)
	sblgntSigns = strings.NewReplacer("⸀", "", "⸁", "", "⸂", "", "⸃", "", "⸄", "", "⸅", "")
)

// SBLGNTBookFiles lists the file names of the books, as the repository has them (Matt.txt, Mark.txt and so on).
func SBLGNTBookFiles() []string {
	out := make([]string, len(sblgntBooks))
	for i, b := range sblgntBooks {
		out[i] = b + ".txt"
	}
	return out
}

// InstallSBLGNT makes one Bible module from the SBLGNT book files, read in order. The Greek is the edition's own
// spelling, accents and punctuation; there are no Strong's numbers or grammar.
func (l *Library) InstallSBLGNT(ctx context.Context, o InstallOptions, files []io.Reader) (Meta, []string, error) {
	b := newBuilder()
	for _, f := range files {
		if err := readSBLGNT(ctx, f, b); err != nil {
			return Meta{}, nil, err
		}
	}
	return l.finish(ctx, o, Doc{}, b)
}

func readSBLGNT(ctx context.Context, r io.Reader, b *builder) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for n := 0; sc.Scan(); n++ {
		if n%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		line := strings.TrimPrefix(strings.TrimRight(sc.Text(), "\r"), "\xef\xbb\xbf")
		m := sblgntLine.FindStringSubmatch(line)
		if m == nil {
			continue // the title, or a blank line
		}
		book := -1
		for i, name := range sblgntBooks {
			if name == m[1] {
				book = 40 + i
			}
		}
		c, _ := strconv.Atoi(m[2])
		v, _ := strconv.Atoi(m[3])
		id, err := verse.Make(book, c, v)
		if book < 0 || err != nil {
			b.warn("%s: not a verse of the New Testament", line[:strings.IndexByte(line, '\t')])
			continue
		}
		text := strings.TrimSpace(sblgntSigns.Replace(m[4]))
		if text == "" {
			continue
		}
		b.startVerse(id, id)
		b.addText(text)
	}
	b.endVerse()
	return sc.Err()
}
