// The grammar codes of tagged texts in plain words: Robinson's Greek codes (the KJV's "robinson:V-AAI-3S" and STEP's)
// and the Open Scriptures Hebrew codes ("oshm:HVqp3ms"). A code of another kind with its source named says nothing
// to a reader, so it is left out; a plain one is given as it is.

type Words = Record<string, string>;

const CASES: Words = { N: "nominative", G: "genitive", D: "dative", A: "accusative", V: "vocative" };
const NUMBERS: Words = { S: "singular", P: "plural", D: "dual" };
const GENDERS: Words = { M: "masculine", F: "feminine", N: "neuter" };
const PERSONS: Words = { "1": "first person", "2": "second person", "3": "third person" };

const GREEK_SPEECH: Words = {
  N: "noun", A: "adjective", T: "article", V: "verb", P: "personal pronoun", R: "relative pronoun", C: "reciprocal pronoun",
  D: "demonstrative pronoun", K: "correlative pronoun", I: "interrogative pronoun", X: "indefinite pronoun",
  Q: "correlative pronoun", F: "reflexive pronoun", S: "possessive pronoun",
  ADV: "adverb", CONJ: "conjunction", COND: "conditional", PRT: "particle", PREP: "preposition", INJ: "interjection",
  ARAM: "Aramaic word", HEB: "Hebrew word",
};
const TENSES: Words = { P: "present", I: "imperfect", F: "future", A: "aorist", R: "perfect", L: "pluperfect" };
const VOICES: Words = { A: "active", M: "middle", P: "passive", E: "middle or passive", D: "middle", O: "passive", N: "middle or passive", Q: "active" };
const MOODS: Words = { I: "indicative", S: "subjunctive", O: "optative", M: "imperative", N: "infinitive", P: "participle" };

// "NSM" is a case, a number and a gender; "1GS" has the person first.
function nominal(s: string): string[] | null {
  const m = /^([123])?([NGDAV])([SP])([MFN])?$/.exec(s);
  return m ? [PERSONS[m[1]], CASES[m[2]], GENDERS[m[4]], NUMBERS[m[3]]].filter(Boolean) : null;
}

function greek(code: string): string {
  const [speech, a, b] = code.split("-");
  const name = GREEK_SPEECH[speech];
  if (!name) return "";
  if (speech !== "V") return [name, ...((a && nominal(a)) || [])].join(", ");
  const m = /^2?([PIFARL])([AMPEDONQ])([ISOMNP])$/.exec(a ?? "");
  if (!m) return "";
  const person = /^([123])([SP])$/.exec(b ?? "");
  const rest = person ? [PERSONS[person[1]], NUMBERS[person[2]]] : (b && nominal(b)) || [];
  return [name, TENSES[m[1]], VOICES[m[2]], MOODS[m[3]], ...rest].join(", ");
}

const STEMS: Words = { q: "qal", N: "niphal", p: "piel", P: "pual", h: "hiphil", H: "hophal", t: "hithpael" };
const ASPECTS: Words = {
  p: "perfect", q: "sequential perfect", i: "imperfect", w: "sequential imperfect", h: "cohortative", j: "jussive", u: "conjunctive imperfect",
  v: "imperative", r: "participle", s: "passive participle", a: "infinitive absolute", c: "infinitive construct",
};
const H_GENDERS: Words = { m: "masculine", f: "feminine", b: "either gender", c: "either gender" };
const H_NUMBERS: Words = { s: "singular", p: "plural", d: "dual" };
const STATES: Words = { a: "absolute", c: "construct", d: "with the article" };

// One part of a Hebrew word: a prefix, the word itself or a suffix.
function hebrewPart(s: string, aramaic: boolean): string {
  const rest = s.slice(1);
  switch (s[0]) {
    case "C": return "and";
    case "R": return "preposition";
    case "D": return "adverb";
    case "T": return rest === "d" ? "article" : "particle";
    case "S": return "suffix";
    case "P": return "pronoun";
    case "A": case "N": {
      const m = /^.([mfbc])([spd])([acd])?$/.exec(rest);
      return [s[0] === "N" ? "noun" : "adjective", ...(m ? [H_GENDERS[m[1]], H_NUMBERS[m[2]], STATES[m[3]]] : [])].filter(Boolean).join(", ");
    }
    case "V": {
      // Aramaic has stems of its own under the same letters, so only Hebrew's are named.
      const stem = aramaic ? "" : STEMS[rest[0]];
      const aspect = ASPECTS[rest[1]];
      if (!aspect) return "verb";
      const tail = rest.slice(2);
      const finite = /^([123])([mfbc])([spd])$/.exec(tail);
      const nom = /^([mfbc])([spd])([acd])$/.exec(tail);
      const more = finite ? [PERSONS[finite[1]], H_GENDERS[finite[2]], H_NUMBERS[finite[3]]]
        : nom ? [H_GENDERS[nom[1]], H_NUMBERS[nom[2]], STATES[nom[3]]] : [];
      return ["verb", stem, aspect, ...more].filter(Boolean).join(", ");
    }
    default: return "";
  }
}

function hebrew(code: string): string {
  if (!/^[HA][CRDTSPANV]/.test(code)) return "";
  const parts = code.slice(1).split("/").map((p) => hebrewPart(p, code[0] === "A"));
  return parts.every(Boolean) ? parts.join(" + ") : "";
}

export function plainMorph(morph: string | null | undefined): string {
  const said = (morph ?? "").split(/\s+/).filter(Boolean).map((one) => {
    const colon = one.indexOf(":");
    const code = one.slice(colon + 1);
    const source = one.slice(0, Math.max(colon, 0)).toLowerCase();
    if (source === "robinson") return greek(code);
    if (source === "oshm") return hebrew(code);
    if (source) return "";
    return greek(code) || hebrew(code) || code;
  });
  return said.filter(Boolean).join("; ");
}
