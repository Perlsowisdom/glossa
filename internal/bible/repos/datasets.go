package repos

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/licence"
)

// KindData is a source of openly licensed datasets that Glossa knows by name: STEPBible's
// tagged texts and lexicons and OpenBible.info's cross-references. Their items are listed
// without downloading a catalogue.
const KindData = "data"

const (
	DefaultSTEPBible = "https://raw.githubusercontent.com/STEPBible/STEPBible-Data/master"
	DefaultOpenBible = "https://a.openbible.info/data"
	// DefaultSBLGNT is the folder of the SBL Greek New Testament's book files in Faithlife's repository (CC BY 4.0).
	DefaultSBLGNT = "https://raw.githubusercontent.com/Faithlife/SBLGNT/master/data/sblgnt/text"
	// DefaultBerean is where the Berean Standard Bible's translation tables are (public domain since 30 April 2023).
	DefaultBerean = "https://bereanbible.com"
)

// dataset is one built-in item: its files (relative to the source URL) and how to install them.
type dataset struct {
	source, id, name, abbr, lang, kind string
	about, rights, attribution         string
	rightsHolder                       string // shown in the licence record, when the item has one
	public                             bool   // public domain, not CC BY 4.0
	files                              []string
	size                               int64
	install                            func(ctx context.Context, s *Service, o bible.InstallOptions, paths []string) (bible.Meta, []string, error)
}

// stepAttribution is what the file headers of STEPBible's data ask for: credit to Tyndale House and STEPBible.org, with
// a link to the data repository.
const stepAttribution = ", STEPBible.org, based on work at Tyndale House Cambridge, CC BY 4.0, STEPBible.github.io/STEPBible-Data"

// stepRights quotes the licence block of the TAGNT file header (the other STEPBible files carry the same words).
const stepRights = "STEPBible Data (STEPBible.github.io/STEPBible-Data): \"Data created by www.STEPBible.org based on work " +
	"at Tyndale House Cambridge (CC BY 4.0)\". \"This licence allows you to: Include any part of this data in software or " +
	"publications and send it to AI servers without requesting permission; Download the data and reformat it for your " +
	"application; Attribute the data to Tyndale House and STEPBible.org, and include a link to " +
	"STEPBible.github.io/STEPBible-Data as the source of this data. Please do not post copies of this data file elsewhere, " +
	"so that this remains the single up-to-date source.\""

const sblgntCopyright = "© Society of Biblical Literature and Logos Bible Software 2010"

var datasets = []dataset{
	{source: "stepbible", id: "TAHOT", name: "Hebrew Old Testament with Strong's numbers (STEPBible TAHOT)", abbr: "TAHOT",
		lang: "hbo", kind: "bible",
		about: "The Leningrad Codex text with every word tagged with its extended Strong's number, morphology and an " +
			"English gloss, in English verse numbering. Translators Amalgamated Hebrew OT by STEPBible.org.",
		rights: stepRights, attribution: "Translators Amalgamated Hebrew OT (TAHOT)" + stepAttribution,
		files: []string{
			"Translators Amalgamated OT+NT/TAHOT Gen-Deu - Translators Amalgamated Hebrew OT - STEPBible.org CC BY.txt",
			"Translators Amalgamated OT+NT/TAHOT Jos-Est - Translators Amalgamated Hebrew OT - STEPBible.org CC BY.txt",
			"Translators Amalgamated OT+NT/TAHOT Job-Sng - Translators Amalgamated Hebrew OT - STEPBible.org CC BY.txt",
			"Translators Amalgamated OT+NT/TAHOT Isa-Mal - Translators Amalgamated Hebrew OT - STEPBible.org CC BY.txt",
		}, size: 70208913, install: installSTEPText},
	{source: "stepbible", id: "TAGNT", name: "Greek New Testament with Strong's numbers (STEPBible TAGNT)", abbr: "TAGNT",
		lang: "grc", kind: "bible",
		about: "The Greek New Testament (the words of the Nestle-Aland 27th and 28th editions) with every word tagged with " +
			"its Strong's number, morphology and an English gloss. It also marks which words the SBL edition has, for the " +
			"interlinear's SBL choice (in NA28 spelling, not the SBLGNT text). Translators Amalgamated Greek NT by STEPBible.org.",
		rights: stepRights, attribution: "Translators Amalgamated Greek NT (TAGNT)" + stepAttribution,
		files: []string{
			"Translators Amalgamated OT+NT/TAGNT Mat-Jhn - Translators Amalgamated Greek NT - STEPBible.org CC-BY.txt",
			"Translators Amalgamated OT+NT/TAGNT Act-Rev - Translators Amalgamated Greek NT - STEPBible.org CC-BY.txt",
		}, size: 30128964, install: installSTEPText},
	{source: "stepbible", id: "TBESG", name: "Greek lexicon (STEPBible brief lexicon, Abbott-Smith)", abbr: "TBESG",
		lang: "en", kind: "dictionary",
		about: "Brief definitions for every Greek Strong's number, from Abbott-Smith's Manual Greek Lexicon of the New " +
			"Testament, edited by Tyndale House to match the extended Strong's numbers.",
		rights: stepRights, attribution: "Translators Brief lexicon of Extended Strongs for Greek (TBESG)" + stepAttribution,
		files: []string{"Lexicons/TBESG - Translators Brief lexicon of Extended Strongs for Greek - STEPBible.org CC BY.txt"},
		size:  4736912, install: installSTEPLexicon(true)},
	{source: "stepbible", id: "TBESH", name: "Hebrew word list (STEPBible brief lexicon, glosses)", abbr: "TBESH",
		lang: "en", kind: "dictionary",
		about: "The Hebrew word, transliteration, part of speech and a short English gloss for every Hebrew Strong's " +
			"number. The longer definitions in this file come from the Abridged BDB of Online Bible, which asks for " +
			"permission before use, so Glossa keeps only the glosses written by Tyndale House.",
		rights: stepRights + "\nTBESH: \"Meaning: These are based on the Abridged BDB by Online Bible, © Larry Pierce of " +
			"OnlineBible.net. They are for guidance only. Permission should be gained from Online Bible before these are " +
			"applied in any project.\" (Not installed.)",
		attribution: "Translators Brief lexicon of Extended Strongs for Hebrew (TBESH)" + stepAttribution,
		files:       []string{"Lexicons/TBESH - Translators Brief lexicon of Extended Strongs for Hebrew - STEPBible.org CC BY.txt"},
		size:        3288045, install: installSTEPLexicon(false)},
	{source: "sblgnt", id: "SBLGNT", name: "The Greek New Testament: SBL Edition (SBLGNT)", abbr: "SBLGNT",
		lang: "grc", kind: "bible",
		about: "The Greek New Testament edited by Michael W. Holmes (2010), with its own spelling, accents and punctuation, " +
			"including the Pericope Adulterae (John 7:53-8:11) in its brackets. Plain text from Faithlife's repository: the " +
			"signs that point to the apparatus are left out, and there are no Strong's numbers or grammar.",
		rights: sblgntCopyright + ". The SBLGNT is licensed under a Creative Commons Attribution 4.0 International " +
			"Licence (creativecommons.org/licenses/by/4.0/). Source: github.com/Faithlife/SBLGNT.",
		attribution:  "The Greek New Testament: SBL Edition. " + sblgntCopyright + ". CC BY 4.0. github.com/Faithlife/SBLGNT",
		rightsHolder: "Society of Biblical Literature and Logos Bible Software",
		files:        bible.SBLGNTBookFiles(), size: 1768791, install: installSBLGNT},
	{source: "openbible", id: "cross-references", name: "Cross-references (OpenBible.info)", abbr: "OBXR",
		lang: "en", kind: "commentary",
		about: "About 340,000 cross-references between Bible verses, ranked by readers' votes. Glossa keeps the 25 " +
			"best for each verse.",
		rights:      "OpenBible.info cross-references: \"licensed under a Creative Commons Attribution License\" (CC BY 4.0).",
		attribution: "Cross-references from OpenBible.info, CC BY 4.0",
		files:       []string{"cross-references.zip"}, size: 1983632, install: installOpenBible},
	{source: "berean", id: "BSB", name: "Berean Standard Bible with original-language alignment", abbr: "BSB",
		lang: "en", kind: "bible", public: true,
		about: "The Berean Standard Bible (2023), with every English phrase tied to the Hebrew, Aramaic or Greek word it " +
			"translates: the word, its place in the original verse, transliteration, parsing and Strong's number. " +
			"It makes the reverse interlinear a true alignment instead of a match by Strong's number. About 85 MB to download.",
		rights: bsbRights, attribution: bsbAttribution, files: []string{"bsb_tables.tsv"}, size: 85525369, install: installBSB},
}

// bsbRights quotes the terms at berean.bible/terms.htm (docs/sources/bsb-tables.md).
const bsbRights = "Berean Bible terms (berean.bible/terms.htm): \"The Berean Bible and Majority Bible texts are officially " +
	"dedicated to the public domain as of April 30, 2023. All uses are freely permitted.\" Clarification of 1 December 2026: " +
	"\"All files offered for download via BereanBible.com ... are dedicated to the public domain. This includes (but is not " +
	"limited to) audio files, outlines, study resources, texts, ebooks, and translation tables.\""

// bsbAttribution is the credit the Berean terms ask for, though they do not require it.
const bsbAttribution = "The Holy Bible, Berean Standard Bible, BSB is produced in cooperation with Bible Hub, Discovery Bible, " +
	"OpenBible.com, and the Berean Bible Translation Committee. This text of God's Word has been dedicated to the public domain."

// dataSources are the built-in dataset sources.
func (s *Service) dataSources() []Source {
	return []Source{
		{ID: "stepbible", Name: "STEPBible", Kind: KindData, URL: s.stepbible},
		{ID: "openbible", Name: "OpenBible.info", Kind: KindData, URL: s.openbible},
		{ID: "sblgnt", Name: "SBL Greek New Testament (Faithlife)", Kind: KindData, URL: s.sblgnt},
		{ID: "berean", Name: "Berean Bible", Kind: KindData, URL: s.berean},
	}
}

func (s *Service) dataItems(src Source) []Item {
	switch src.ID {
	case "stepbible":
		src.URL = s.stepbible
	case "openbible":
		src.URL = s.openbible
	case "sblgnt":
		src.URL = s.sblgnt
	case "berean":
		src.URL = s.berean
	}
	var out []Item
	for _, d := range datasets {
		if d.source != src.ID {
			continue
		}
		lic := must(licence.CreativeCommons, "CC-BY-4.0")
		lic.URL = "https://creativecommons.org/licenses/by/4.0/"
		if d.public {
			lic = must(licence.PublicDomain, "")
			lic.URL = "https://berean.bible/terms.htm"
			lic.Origin = licence.FromFile
		}
		lic.Attribution = d.attribution
		lic.RightsHolder = d.rightsHolder
		lic = lic.WithAIWords(d.rights)
		it := Item{Source: src.ID, SourceName: src.Name, ID: d.id, Name: d.name, Abbreviation: d.abbr, Kind: d.kind,
			Size: d.size, Licence: lic, LicenceClear: true, Rights: d.rights, About: d.about, Supported: true,
			Origin: strings.TrimRight(src.URL, "/") + "#" + d.id, base: src.URL}
		it.Language, it.LanguageName = lang(d.lang, "")
		if d.lang == "hbo" {
			it.LanguageName = "Hebrew"
		}
		if d.lang == "grc" {
			it.LanguageName = "Greek"
		}
		out = append(out, it)
	}
	return out
}

func findDataset(source, id string) (dataset, bool) {
	for _, d := range datasets {
		if d.source == source && d.id == id {
			return d, true
		}
	}
	return dataset{}, false
}

// installData downloads a dataset's files into a temporary folder and installs them.
func (s *Service) installData(ctx context.Context, key string, it Item, o bible.InstallOptions) (bible.Meta, []string, error) {
	d, ok := findDataset(it.Source, it.ID)
	if !ok {
		return bible.Meta{}, nil, fmt.Errorf("no dataset %s", it.ID)
	}
	dir, err := os.MkdirTemp("", "glossa-data-*")
	if err != nil {
		return bible.Meta{}, nil, err
	}
	defer os.RemoveAll(dir)
	var paths []string
	var total int64
	for i, f := range d.files {
		p := filepath.Join(dir, fmt.Sprintf("%d%s", i, filepath.Ext(f)))
		n, err := s.download(ctx, key, it.base+"/"+escapePath(f), p, total)
		if err != nil {
			return bible.Meta{}, nil, err
		}
		total += n
		paths = append(paths, p)
	}
	s.setProgress(key, func(p *Progress) { p.Phase = "converting" })
	return d.install(ctx, s, o, paths)
}

// escapePath escapes each part of a slash-separated path for a URL.
func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

func openAll(paths []string) ([]io.Reader, func(), error) {
	var rs []io.Reader
	var fs []*os.File
	done := func() {
		for _, f := range fs {
			f.Close()
		}
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			done()
			return nil, nil, err
		}
		fs = append(fs, f)
		rs = append(rs, f)
	}
	return rs, done, nil
}

func installSTEPText(ctx context.Context, s *Service, o bible.InstallOptions, paths []string) (bible.Meta, []string, error) {
	rs, done, err := openAll(paths)
	if err != nil {
		return bible.Meta{}, nil, err
	}
	defer done()
	o.Versification = "english"
	return s.lib.InstallSTEP(ctx, o, rs)
}

func installBSB(ctx context.Context, s *Service, o bible.InstallOptions, paths []string) (bible.Meta, []string, error) {
	f, err := os.Open(paths[0])
	if err != nil {
		return bible.Meta{}, nil, err
	}
	defer f.Close()
	o.Versification = "english"
	return s.lib.InstallBSB(ctx, o, f)
}

func installSBLGNT(ctx context.Context, s *Service, o bible.InstallOptions, paths []string) (bible.Meta, []string, error) {
	rs, done, err := openAll(paths)
	if err != nil {
		return bible.Meta{}, nil, err
	}
	defer done()
	o.Versification = "english"
	return s.lib.InstallSBLGNT(ctx, o, rs)
}

func installSTEPLexicon(meanings bool) func(context.Context, *Service, bible.InstallOptions, []string) (bible.Meta, []string, error) {
	return func(ctx context.Context, s *Service, o bible.InstallOptions, paths []string) (bible.Meta, []string, error) {
		f, err := os.Open(paths[0])
		if err != nil {
			return bible.Meta{}, nil, err
		}
		defer f.Close()
		heads, err := bible.ReadSTEPLexicon(f, meanings)
		if err != nil {
			return bible.Meta{}, nil, err
		}
		o.Kind = bible.KindLexicon
		m, err := s.lib.InstallHeadwords(ctx, o, heads)
		return m, nil, err
	}
}

func installOpenBible(ctx context.Context, s *Service, o bible.InstallOptions, paths []string) (bible.Meta, []string, error) {
	dir := filepath.Join(filepath.Dir(paths[0]), "unzipped")
	if err := unzipTo(paths[0], dir, ".txt"); err != nil {
		return bible.Meta{}, nil, err
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "*.txt"))
	if len(matches) == 0 {
		return bible.Meta{}, nil, fmt.Errorf("the download holds no cross-reference list")
	}
	f, err := os.Open(matches[0])
	if err != nil {
		return bible.Meta{}, nil, err
	}
	defer f.Close()
	return s.lib.InstallCrossRefs(ctx, o, f, 25)
}

// unzipTo extracts the files of a zip archive with the given extension into dir, flat, refusing
// archives that expand beyond maxDownload.
func unzipTo(path, dir, ext string) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("the download is not a zip archive: %w", err)
	}
	defer zr.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var total int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !strings.EqualFold(filepath.Ext(f.Name), ext) {
			continue
		}
		if err := extract(f, filepath.Join(dir, filepath.Base(f.Name)), &total); err != nil {
			return err
		}
	}
	return nil
}

func extract(f *zip.File, dest string, total *int64) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	n, err := io.Copy(out, io.LimitReader(r, maxDownload-*total+1))
	*total += n
	if err == nil && *total > maxDownload {
		err = fmt.Errorf("the archive expands beyond %d bytes", int64(maxDownload))
	}
	return err
}
