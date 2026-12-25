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
	// DefaultMaculaGreek and DefaultMaculaHebrew are Clear Bible's MACULA repositories at a fixed commit (not the moving
	// main branch). The Hebrew table is a Git LFS file, so it comes from the media host, which serves the file itself.
	DefaultMaculaGreek  = "https://raw.githubusercontent.com/Clear-Bible/macula-greek/" + maculaGreekCommit
	DefaultMaculaHebrew = "https://media.githubusercontent.com/media/Clear-Bible/macula-hebrew/" + maculaHebrewCommit
	maculaGreekCommit   = "8423afe47b9e8f24b7772e808af45c7159a6fe7e" // tag 24.06.17 and later work on main
	maculaHebrewCommit  = "47db250bd55d0d8577f2a94fba114ef16c35b23c" // tag 26.04.13 and later work on main
	// DefaultFathers is the release of the verse-by-verse Church Fathers module.
	DefaultFathers = "https://github.com/narski00/bible-commentaries/releases/download/files"
	// DefaultOpenScriptures is the Open Scriptures Hebrew Lexicon repository at a fixed commit.
	DefaultOpenScriptures = "https://raw.githubusercontent.com/openscriptures/HebrewLexicon/21c9add13bc727d3a951361778e97e3ff7afd1ce"
)

// dataset is one built-in item: its files (relative to the source URL) and how to install them.
type dataset struct {
	source, id, name, abbr, lang, kind string
	about, rights, attribution         string
	rightsHolder                       string // shown in the licence record, when the item has one
	public                             bool   // public domain, not CC BY 4.0
	licenceURL                         string // where a public-domain item says so, when not the Berean terms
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

func maculaAboutGreek(text string) string {
	return "The Greek of " + text + ", every word with its Strong's number, morphology, lemma and an English gloss (the Berean " +
		"Interlinear's, public domain). Left out, because they are \"used with permission\" and not CC BY: the United Bible " +
		"Societies' semantic domains and Louw-Nida numbers. Also left out: the Mandarin glosses and the syntax trees. " +
		"There is no transliteration line."
}

// The licence words of the MACULA repositories (their LICENSE.md, at the commits above).
const (
	maculaGreekRights = "MACULA Greek Linguistic Datasets (github.com/Clear-Bible/macula-greek): \"© 2022-2024 by Biblica, Inc is licensed " +
		"under CC BY 4.0\". Attribution: \"MACULA Greek Linguistic Datasets, available at https://github.com/Clear-Bible/macula-greek/\". " +
		"Parts from other sources: the Nestle 1904 text and morphology (biblicalhumanities.org, CC0); the SBLGNT (Logos Bible Software, " +
		"CC BY 4.0); \"The Berean Interlinear Bible (@gloss). The Berean Bible and Majority Bible texts are officially placed into the " +
		"public domain as of April 30, 2023\"; \"Cherith Glosses for the Greek New Testament, by Andi Wu, Copyright (C) 2023 by Cherith " +
		"Analytics, licensed under a Creative Commons Attribution 4.0 International License\". Not installed: \"Word sense data from " +
		"the United Bible Societies MARBLE project (@ln, @domain). Used with permission.\""
	maculaGreekAttribution = "MACULA Greek Linguistic Datasets, available at https://github.com/Clear-Bible/macula-greek/. " +
		"© Biblica, Inc, CC BY 4.0. Glosses: Berean Interlinear Bible (public domain) and Cherith Analytics (Andi Wu), CC BY 4.0"
	maculaHebrewRights = "MACULA Hebrew Linguistic Datasets (github.com/Clear-Bible/macula-hebrew): \"© 2022-2024 by Biblica, Inc is licensed " +
		"under CC BY 4.0\". Attribution: \"MACULA Hebrew Linguistic Datasets, available at https://github.com/Clear-Bible/macula-hebrew/\". " +
		"Parts from other sources: the Westminster Leningrad Codex text, \"released into the public domain by the Groves Center\" " +
		"(tanach.us: \"All biblical Hebrew text, in any format, may be viewed or copied without restriction\"); the Open Scriptures Hebrew " +
		"Bible morphology and the Groves Center's Westminster syntax, each CC BY 4.0; \"Cherith Glosses for the Hebrew Old Testament, by " +
		"Andi Wu, Copyright (C) 2022 by Cherith Analytics, is licensed under a Creative Commons Attribution 4.0 International License\". " +
		"Not installed: \"Semantic Dictionary of Biblical Hebrew, edited by Reinier de Blois, ©2000-2021 United Bible Societies. Used with " +
		"permission.\""
	maculaHebrewAttribution = "MACULA Hebrew Linguistic Datasets, available at https://github.com/Clear-Bible/macula-hebrew/. " +
		"© Biblica, Inc, CC BY 4.0. Morphology: Open Scriptures Hebrew Bible, CC BY 4.0. Glosses: Cherith Analytics (Andi Wu), CC BY 4.0"
)

// bdbRights quotes the Hebrew Lexicon repository's readme.
const bdbRights = "OSHB Hebrew Lexicon (github.com/openscriptures/HebrewLexicon): \"These files are released under the " +
	"Creative Commons Attribution 4.0 International license. The actual text of Brown, Driver, Briggs and Strong's Hebrew " +
	"dictionary remain in the public domain. For attribution purposes, credit the Open Scriptures Hebrew Bible Project.\""

// fathersRights quotes the module's own licence line.
const fathersRights = "Fathers.zip (github.com/narski00/bible-commentaries): \"Public Domain. Old printed translations whose " +
	"copyright has expired, and translations by AI (marked) that the Historical Christian Faith project has given to the " +
	"public domain. Selected and arranged by verse from its Commentaries Database and Writings Database.\" Excerpts whose " +
	"source or rights were unclear were left out by the packager. Glossa also leaves out translations dated after 1930."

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
	{source: "stepbible", id: "TFLSJ", name: "Full Greek lexicon (STEPBible, Liddell-Scott-Jones)", abbr: "LSJ",
		lang: "en", kind: "dictionary",
		about: "Liddell, Scott and Jones' full Greek-English lexicon for the words of the New Testament and the Greek " +
			"Old Testament, from the Perseus text, formatted by Tyndale House and keyed to Strong's numbers. Much longer " +
			"and more technical than the brief Abbott-Smith lexicon.",
		rights: stepRights, attribution: "Translators Formatted full LSJ Bible lexicon (TFLSJ), from the Perseus Liddell-Scott-Jones" + stepAttribution,
		files: []string{
			"Lexicons/TFLSJ  0-5624 - Translators Formatted full LSJ Bible lexicon - STEPBible.org CC BY.txt",
			"Lexicons/TFLSJ extra - Translators Formatted full LSJ Bible lexicon - STEPBible.org CC BY.txt",
		}, size: 33000000, install: installSTEPLexicon(true)},
	{source: "openscriptures", id: "BDB", name: "Full Hebrew lexicon (Brown-Driver-Briggs)", abbr: "BDB",
		lang: "en", kind: "dictionary",
		about: "Brown, Driver and Briggs' Hebrew and Aramaic lexicon, as transcribed by the Open Scriptures Hebrew Bible " +
			"project and keyed to Strong's numbers. The transcription is still being worked on: some entries are short " +
			"or lack references, and some words in other ancient languages are missing.",
		rights: bdbRights, attribution: "Brown-Driver-Briggs Hebrew lexicon, Open Scriptures Hebrew Bible Project, CC BY 4.0, github.com/openscriptures/HebrewLexicon",
		files: []string{"LexicalIndex.xml", "BrownDriverBriggs.xml"}, size: 4695503, install: installBDB},
	{source: "fathers", id: "Fathers", name: "Church Fathers and later writers, verse by verse", abbr: "Fathers",
		lang: "en", kind: "commentary",
		about: "What early Church writers and some later ones said about each verse, with the author, date and work on every " +
			"passage, from the Historical Christian Faith database. About a third of the passages are translations made by " +
			"AI from the original languages; each of those is marked \"AI translation\", so check it before quoting it. The " +
			"rest are translations published up to 1930 (newer ones in the download are left out). A large download that takes about a minute to set up.",
		rights: fathersRights, attribution: "Historical Christian Faith Commentaries Database, arranged by verse by narski00/bible-commentaries. Public domain",
		public: true, licenceURL: "https://github.com/HistoricalChristianFaith/Commentaries-Database/blob/master/LICENSE",
		files: []string{"Fathers.zip"}, size: 54227894, install: installFathers},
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
	{source: "macula-greek", id: "MACULA-SBLGNT", name: "Greek New Testament, SBL edition, with word data (MACULA Greek)", abbr: "MACULA-SBLGNT",
		lang: "grc", kind: "bible",
		about:  maculaAboutGreek("the SBL Greek New Testament (Holmes, 2010, CC BY 4.0)"),
		rights: maculaGreekRights, attribution: maculaGreekAttribution, rightsHolder: "Biblica, Inc",
		files: []string{"SBLGNT/tsv/macula-greek-SBLGNT.tsv"}, size: 20843282, install: installMacula(false)},
	{source: "macula-greek", id: "MACULA-N1904", name: "Greek New Testament, Nestle 1904, with word data (MACULA Greek)", abbr: "MACULA-N1904",
		lang: "grc", kind: "bible",
		about:  maculaAboutGreek("the Nestle 1904 Greek New Testament (public domain; its morphology is CC0, from biblicalhumanities.org)"),
		rights: maculaGreekRights, attribution: maculaGreekAttribution, rightsHolder: "Biblica, Inc",
		files: []string{"Nestle1904/tsv/macula-greek-Nestle1904.tsv"}, size: 19566178, install: installMacula(false)},
	{source: "macula-hebrew", id: "MACULA-WLC", name: "Hebrew Old Testament, Westminster Leningrad Codex, with word data (MACULA Hebrew)", abbr: "MACULA-WLC",
		lang: "hbo", kind: "bible",
		about: "The Westminster Leningrad Codex (public domain, Groves Center) in the Hebrew verse numbering, with every word split " +
			"into its prefixes, stem and suffixes, each word with its Strong's number, morphology (Open Scriptures Hebrew Bible, " +
			"CC BY 4.0), lemma, transliteration and an English gloss (Cherith glosses, CC BY 4.0). Left out, because they are " +
			"\"used with permission\" and not CC BY: the United Bible Societies' semantic domains and word senses. Also left out: " +
			"the Septuagint equivalents and the Mandarin glosses. The prefixes carry no Strong's number here.",
		rights: maculaHebrewRights, attribution: maculaHebrewAttribution, rightsHolder: "Biblica, Inc",
		files: []string{"WLC/tsv/macula-hebrew.tsv"}, size: 84382719, install: installMacula(true)},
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
		{ID: "openscriptures", Name: "Open Scriptures", Kind: KindData, URL: s.openscriptures},
		{ID: "fathers", Name: "Historical Christian Faith", Kind: KindData, URL: s.fathers},
		{ID: "sblgnt", Name: "SBL Greek New Testament (Faithlife)", Kind: KindData, URL: s.sblgnt},
		{ID: "berean", Name: "Berean Bible", Kind: KindData, URL: s.berean},
		{ID: "macula-greek", Name: "MACULA Greek (Clear Bible)", Kind: KindData, URL: s.maculaGreek},
		{ID: "macula-hebrew", Name: "MACULA Hebrew (Clear Bible)", Kind: KindData, URL: s.maculaHebrew},
	}
}

func (s *Service) dataItems(src Source) []Item {
	switch src.ID {
	case "stepbible":
		src.URL = s.stepbible
	case "openbible":
		src.URL = s.openbible
	case "openscriptures":
		src.URL = s.openscriptures
	case "fathers":
		src.URL = s.fathers
	case "sblgnt":
		src.URL = s.sblgnt
	case "berean":
		src.URL = s.berean
	case "macula-greek":
		src.URL = s.maculaGreek
	case "macula-hebrew":
		src.URL = s.maculaHebrew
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
			if d.licenceURL != "" {
				lic.URL = d.licenceURL
			}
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

// installMacula installs a MACULA table (docs/adr/0022 addendum): the Greek ones as English-numbered New Testaments, the
// Hebrew one in the Hebrew numbering of the Westminster Leningrad Codex.
func installMacula(hebrew bool) func(context.Context, *Service, bible.InstallOptions, []string) (bible.Meta, []string, error) {
	return func(ctx context.Context, s *Service, o bible.InstallOptions, paths []string) (bible.Meta, []string, error) {
		rs, done, err := openAll(paths)
		if err != nil {
			return bible.Meta{}, nil, err
		}
		defer done()
		o.Versification = "english"
		if hebrew {
			o.Versification = "hebrew"
		}
		return s.lib.InstallMacula(ctx, o, hebrew, rs)
	}
}

func installSTEPLexicon(meanings bool) func(context.Context, *Service, bible.InstallOptions, []string) (bible.Meta, []string, error) {
	return func(ctx context.Context, s *Service, o bible.InstallOptions, paths []string) (bible.Meta, []string, error) {
		rs, done, err := openAll(paths)
		if err != nil {
			return bible.Meta{}, nil, err
		}
		defer done()
		var heads []bible.Headword
		for _, r := range rs {
			h, err := bible.ReadSTEPLexicon(r, meanings)
			if err != nil {
				return bible.Meta{}, nil, err
			}
			heads = append(heads, h...)
		}
		o.Kind = bible.KindLexicon
		m, err := s.lib.InstallHeadwords(ctx, o, heads)
		return m, nil, err
	}
}

func installFathers(ctx context.Context, s *Service, o bible.InstallOptions, paths []string) (bible.Meta, []string, error) {
	o.Kind = bible.KindCommentary
	return s.lib.InstallFathers(ctx, paths[0], o)
}

// installBDB takes the lexical index first and the lexicon second.
func installBDB(ctx context.Context, s *Service, o bible.InstallOptions, paths []string) (bible.Meta, []string, error) {
	rs, done, err := openAll(paths)
	if err != nil {
		return bible.Meta{}, nil, err
	}
	defer done()
	heads, err := bible.ReadBDB(rs[0], rs[1])
	if err != nil {
		return bible.Meta{}, nil, err
	}
	o.Kind = bible.KindLexicon
	m, err := s.lib.InstallHeadwords(ctx, o, heads)
	return m, nil, err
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
