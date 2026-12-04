package logosimport

import "github.com/Perlsowisdom/glossa/internal/bookmatch"

// The matcher lives in internal/bookmatch so the reader can use it for highlight files without importing From Logos.
type (
	FreeItem = bookmatch.FreeItem
	Book     = bookmatch.Book
	Match    = bookmatch.Match
)

const (
	Certain = bookmatch.Certain
	Likely  = bookmatch.Likely
)

var (
	MatchAll        = bookmatch.MatchAll
	MatchAllSources = bookmatch.MatchAllSources
	freeKinds       = bookmatch.FreeKinds
)
