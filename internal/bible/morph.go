package bible

import (
	"regexp"
	"strings"
)

// The grammar codes of tagged texts, read into named features so that bible.grammar can search them: Robinson's Greek
// codes (STEPBible TAGNT, MACULA Greek and the KJV's "robinson:") and the Open Scriptures Hebrew codes (STEPBible TAHOT,
// MACULA Hebrew and "oshm:"). The names are the values bible.grammar takes. frontend/src/morphwords.ts says the same
// codes in words for the reader.

// parsing is what one part of a word's code says. A Hebrew word with prefixes or suffixes has a part for each.
type parsing struct {
	pos, stem, tense, voice, mood, form string
	person, gender, number, wcase       string
	state                               string
}

// String says the parsing in words, in the order a grammar gives them.
func (p parsing) String() string {
	person := p.person
	if person != "" {
		person += " person"
	}
	var out []string
	for _, s := range []string{p.pos, p.stem, p.tense, p.voice, p.mood, p.form, person, p.wcase, p.gender, p.number, p.state} {
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " ")
}

var (
	greekPOS = map[string]string{
		"N": "noun", "A": "adjective", "T": "article", "V": "verb", "P": "pronoun", "R": "pronoun", "C": "pronoun",
		"D": "pronoun", "K": "pronoun", "I": "pronoun", "X": "pronoun", "Q": "pronoun", "F": "pronoun", "S": "pronoun",
		"ADV": "adverb", "CONJ": "conjunction", "COND": "conjunction", "PRT": "particle", "PREP": "preposition",
		"INJ": "interjection",
	}
	greekTense  = map[byte]string{'P': "present", 'I': "imperfect", 'F': "future", 'A': "aorist", 'R': "perfect", 'L': "pluperfect"}
	greekVoice  = map[byte]string{'A': "active", 'M': "middle", 'D': "middle", 'P': "passive", 'O': "passive", 'E': "middle or passive", 'N': "middle or passive", 'Q': "active"}
	greekMood   = map[byte]string{'I': "indicative", 'S': "subjunctive", 'O': "optative", 'M': "imperative", 'N': "infinitive", 'P': "participle"}
	greekCase   = map[string]string{"N": "nominative", "G": "genitive", "D": "dative", "A": "accusative", "V": "vocative"}
	numbers     = map[string]string{"S": "singular", "P": "plural", "D": "dual", "s": "singular", "p": "plural", "d": "dual"}
	genders     = map[string]string{"M": "masculine", "F": "feminine", "N": "neuter", "m": "masculine", "f": "feminine", "b": "common", "c": "common"}
	persons     = map[string]string{"1": "first", "2": "second", "3": "third"}
	hebrewPOS   = map[byte]string{'A': "adjective", 'C': "conjunction", 'c': "conjunction", 'D': "adverb", 'N': "noun", 'P': "pronoun", 'R': "preposition", 'S': "suffix", 'T': "particle"}
	hebrewState = map[string]string{"a": "absolute", "c": "construct", "d": "determined"}
	hebrewStem  = map[byte]string{
		'q': "qal", 'N': "niphal", 'p': "piel", 'P': "pual", 'h': "hiphil", 'H': "hophal", 't': "hithpael",
		'D': "nithpael", 'u': "hothpaal", 'o': "polel", 'O': "polal", 'r': "hithpolel", 'v': "hishtaphel", 'c': "tiphil",
	}
	aramaicStem = map[byte]string{
		'q': "peal", 'Q': "peil", 'u': "hithpeel", 'i': "ithpeel", 'p': "pael", 'P': "ithpaal", 'M': "hithpaal",
		'a': "aphel", 'h': "haphel", 'e': "shaphel", 'H': "hophal",
	}
	hebrewForm = map[byte]string{
		'p': "perfect", 'q': "sequential perfect", 'i': "imperfect", 'w': "sequential imperfect",
		'u': "conjunctive imperfect", 'h': "cohortative", 'j': "jussive", 'v': "imperative", 'r': "participle",
		's': "passive participle", 'a': "infinitive absolute", 'c': "infinitive construct",
	}

	greekNominal = regexp.MustCompile(`^([123])?([NGDAV])([SP])([MFN])?$`)
	greekVerb    = regexp.MustCompile(`^2?([PIFARL])([AMPEDONQ])([ISOMNP])$`)
	greekFinite  = regexp.MustCompile(`^([123])([SP])$`)
	greekJoined  = regexp.MustCompile(`^G[0-9]+[A-Za-z]?=`)
	hebrewCode   = regexp.MustCompile(`^[HA][ACcDNPRSTV]`)
)

// parseMorph reads a word's grammar code (the m attribute, which may hold several codes with their sources named).
func parseMorph(morph string) []parsing {
	var out []parsing
	// A Greek word made of two ("CONJ + G1565=D-APM") joins its codes with " + ".
	for _, code := range strings.Fields(morph) {
		source, rest, named := strings.Cut(code, ":")
		if !named {
			source, rest = "", code
		}
		switch strings.ToLower(source) {
		case "", "robinson", "oshm":
		default:
			continue
		}
		rest = greekJoined.ReplaceAllString(rest, "")
		if p, ok := parseGreek(rest); ok && !strings.EqualFold(source, "oshm") {
			out = append(out, p)
		} else if hebrewCode.MatchString(rest) && !strings.EqualFold(source, "robinson") {
			for _, part := range strings.Split(rest[1:], "/") {
				if p, ok := parseHebrew(part, rest[0] == 'A'); ok {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

func (p *parsing) nominal(s string) {
	if m := greekNominal.FindStringSubmatch(s); m != nil {
		p.person, p.wcase, p.number, p.gender = persons[m[1]], greekCase[m[2]], numbers[m[3]], genders[m[4]]
	}
}

func parseGreek(code string) (parsing, bool) {
	f := strings.Split(code, "-")
	p := parsing{pos: greekPOS[f[0]]}
	if p.pos == "" {
		return p, false
	}
	if p.pos != "verb" {
		if len(f) > 1 {
			p.nominal(f[1])
		}
		return p, true
	}
	if len(f) < 2 {
		return p, true
	}
	m := greekVerb.FindStringSubmatch(f[1])
	if m == nil {
		return p, true
	}
	p.tense, p.voice, p.mood = greekTense[m[1][0]], greekVoice[m[2][0]], greekMood[m[3][0]]
	if len(f) > 2 {
		if n := greekFinite.FindStringSubmatch(f[2]); n != nil {
			p.person, p.number = persons[n[1]], numbers[n[2]]
		} else {
			p.nominal(f[2])
		}
	}
	return p, true
}

func parseHebrew(s string, aramaic bool) (parsing, bool) {
	if s == "" {
		return parsing{}, false
	}
	p := parsing{pos: hebrewPOS[s[0]]}
	at := func(i int) string {
		if i < len(s) {
			return s[i : i+1]
		}
		return ""
	}
	agreement := func(i int) { p.person, p.gender, p.number = persons[at(i)], genders[at(i+1)], numbers[at(i+2)] }
	inflection := func(i int) { p.gender, p.number, p.state = genders[at(i)], numbers[at(i+1)], hebrewState[at(i+2)] }
	switch s[0] {
	case 'N', 'A':
		inflection(2)
	case 'P', 'S':
		agreement(2)
	case 'T':
		if at(1) == "d" {
			p.pos = "article"
		}
	case 'V':
		p.pos = "verb"
		if len(s) < 3 {
			return p, true
		}
		if aramaic {
			p.stem = aramaicStem[s[1]]
		} else {
			p.stem = hebrewStem[s[1]]
		}
		p.form = hebrewForm[s[2]]
		if persons[at(3)] != "" {
			agreement(3)
		} else if len(s) > 4 { // an infinitive has a state only, which its name already says
			inflection(3)
		}
	}
	return p, p.pos != ""
}
