// Package audio gives the addresses of recorded Bible chapters: the Berean Standard Bible's narrations, which
// Berean dedicates to the public domain, served by the Free Use Bible API's audio host. Glossa downloads nothing
// itself; the interface's player streams a chapter when the person presses play, and only once recordings are on.
package audio

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/verse"
)

const base = "https://audio.bible.helloao.org/api/BSB/"

// Attribution names the recordings and their terms.
const Attribution = "Berean Standard Bible audio, dedicated to the public domain (berean.bible/terms.htm), from the Free Use Bible API."

// readers are the narrations offered, by the names the server uses.
var readers = []Reader{{"souer", "Souer"}, {"hays", "Hays"}, {"david", "David"}}

type Reader struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Register adds the recording commands; whether they are on is kept in dataDir.
func Register(r *command.Registry, dataDir string) {
	// The setting is a marker file: recordings are on while it exists. It stays on this device.
	marker := filepath.Join(dataDir, "audio-on")
	on := func() bool { _, err := os.Stat(marker); return err == nil }
	r.Add(
		command.Define("audio.settings", "Show or choose whether recorded Bible chapters may be played. They are streamed from audio.bible.helloao.org, so this is off until turned on.", false,
			func(_ context.Context, _ *command.Env, p SettingsParams) (Settings, error) {
				if p.Enable != nil {
					var err error
					if *p.Enable {
						if err = os.MkdirAll(dataDir, 0o755); err == nil {
							err = os.WriteFile(marker, nil, 0o644)
						}
					} else if err = os.Remove(marker); os.IsNotExist(err) {
						err = nil
					}
					if err != nil {
						return Settings{}, err
					}
				}
				return Settings{Enabled: on(), Readers: readers, Attribution: Attribution}, nil
			}),
		command.Define("audio.chapter", "Give the address of a recording of a Bible chapter (Berean Standard Bible), once recordings are turned on.", false,
			func(_ context.Context, _ *command.Env, p ChapterParams) (Chapter, error) {
				if !on() {
					return Chapter{}, command.Errorf("off", "recorded audio is off; audio.settings turns it on")
				}
				return chapter(p)
			}),
	)
}

type SettingsParams struct {
	Enable *bool `json:"enable,omitempty" desc:"true to allow recordings, false to stop; left out, nothing changes"`
}

type Settings struct {
	Enabled     bool     `json:"enabled"`
	Readers     []Reader `json:"readers"`
	Attribution string   `json:"attribution"`
}

type ChapterParams struct {
	Ref    string `json:"ref" required:"true" desc:"A passage; its first chapter is used, e.g. \"John 3\""`
	Reader string `json:"reader,omitempty" enum:"souer,hays,david" desc:"Whose reading (default souer)"`
	Step   int    `json:"step,omitempty" desc:"1 for the next chapter, -1 for the one before"`
}

type Chapter struct {
	Ref    string `json:"ref" desc:"The chapter, e.g. John 3"`
	URL    string `json:"url" desc:"The recording (MP3)"`
	Reader string `json:"reader"`
}

func chapter(p ChapterParams) (Chapter, error) {
	r, err := verse.Parse(p.Ref)
	if err != nil {
		return Chapter{}, command.Errorf("bad_params", "%v", err)
	}
	who := p.Reader
	if who == "" {
		who = readers[0].ID
	}
	known := false
	for _, x := range readers {
		known = known || x.ID == who
	}
	if !known {
		return Chapter{}, command.Errorf("bad_params", "no reader %q", p.Reader)
	}
	book, ch := r.Start.Book(), r.Start.Chapter()
	b, ok := verse.BookByNumber(book)
	if !ok || book > 66 {
		return Chapter{}, command.Errorf("not_found", "there is no recording of %s", r)
	}
	// Step through the 66 books in order; the ends stay where they are.
	for step := p.Step; step > 0; step-- {
		switch {
		case ch < chapters(b):
			ch++
		case book < 66:
			book, ch = book+1, 1
			b, _ = verse.BookByNumber(book)
		}
	}
	for step := p.Step; step < 0; step++ {
		switch {
		case ch > 1:
			ch--
		case book > 1:
			book--
			b, _ = verse.BookByNumber(book)
			ch = chapters(b)
		}
	}
	if ch > chapters(b) {
		return Chapter{}, command.Errorf("not_found", "there is no recording of %s %d", b.Name, ch)
	}
	return Chapter{Ref: fmt.Sprintf("%s %d", b.Name, ch), Reader: who,
		URL: fmt.Sprintf("%s%s/%d/audio/%s.mp3", base, bible.USFMCode(book), ch, who)}, nil
}

// chapters is a book's chapter count in English numbering (Book.Chapters is the most in any numbering).
func chapters(b verse.Book) int {
	switch b.OSIS {
	case "Ps":
		return 150
	case "Esth":
		return 10
	case "Dan":
		return 12
	case "Joel":
		return 3
	case "Mal":
		return 4
	}
	return b.Chapters
}
