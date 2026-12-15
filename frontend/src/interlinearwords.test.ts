import { describe, expect, it } from "vitest";
import { parseMarkup, plainText } from "./markupwords";
import {
  defaultLines, editionFor, glossText, isRtl, lineAvailable, linesFor, partsOf, readingDiffers, reinstallParams, runOf, savedEdition, savedLines, spokenGloss, stackLabel, stacksOf,
  missingOriginals, originalFor, originalItem, verseDirection, whyNot, withLine,
} from "./interlinearwords";

// Gen 1:1 as the module holds it (internal/bible/step_test.go): the first word has a prefix, the second none.
const hebrew =
  '<w s="H7225" m="HR/Ncfsa" g="in/ beginning" t="be./re.Shit" l="רֵאשִׁית" u="בְּ/רֵאשִׁ֖ית" p="H9003/H7225">בְּרֵאשִׁ֖ית</w> ' +
  '<w s="H1254" m="HVqp3ms" g="he created" t="ba.Ra\'" l="בָּרָא">בָּרָ֣א</w> ' +
  '<w s="H853" m="HTo" g="&lt;obj.&gt;" t="\'et" l="אֵת">אֵ֥ת</w>';
const greek = '<w s="G1722" m="PREP" g="In" t="En" l="ἐν">Ἐν</w> <w s="G746" m="N-DSF" g="[the] beginning" t="archē" l="ἀρχή">ἀρχῇ</w>';

describe("stacks from tagged words", () => {
  it("keeps the order of the original and every line", () => {
    const s = stacksOf(hebrew);
    expect(s.map((x) => x.text)).toEqual(["בְּרֵאשִׁ֖ית", "בָּרָ֣א", "אֵ֥ת"]);
    expect(s[1]).toMatchObject({ strongs: ["H1254"], morph: "HVqp3ms", gloss: "he created", translit: "ba.Ra'", lemma: "בָּרָא", parts: [], partStrongs: "H1254" });
    expect(s[2].gloss).toBe("<obj.>");
  });

  it("splits a word at its prefix, with the gloss and the numbers split to match", () => {
    const [first] = stacksOf(hebrew);
    expect(first.parts).toEqual([
      { text: "בְּ", gloss: "in", strong: "H9003" },
      { text: "רֵאשִׁ֖ית", gloss: "beginning", strong: "H7225" },
    ]);
    expect(first.partStrongs).toBe("H9003/H7225");
    expect(first.strongs).toEqual(["H7225"]);
  });

  it("does not split when the pieces do not match", () => {
    expect(partsOf("a/b/c", "x/y", "H1/H2/H3")).toEqual([]);
    expect(partsOf("ab", "x", "H1")).toEqual([]);
    expect(partsOf("a/b", "x/y", "H1")).toEqual([{ text: "a", gloss: "x", strong: "" }, { text: "b", gloss: "y", strong: "" }]);
  });

  it("keeps the text between words, and leaves notes and headings out", () => {
    const items = runOf('<h>Heading</h><w s="G1" g="a">α</w> <f>note</f><w s="G2" g="b">β</w>');
    expect(items.map((i) => (i.kind === "stack" ? i.stack.text : `"${i.text}"`))).toEqual(["α", '" "', "β"]);
  });

  it("reads a module installed before interlinear lines: no transliteration, lemma or parts", () => {
    const [s] = stacksOf('<w s="G25" m="V-AAI-3S" g="loved">ἠγάπησεν</w>');
    expect(s).toMatchObject({ translit: "", lemma: "", parts: [], gloss: "loved", partStrongs: "G25" });
  });

  it("describes a stack for hover and for a screen reader", () => {
    const [first] = stacksOf(hebrew);
    expect(stackLabel(first).split("\n")).toEqual([
      "בְּרֵאשִׁ֖ית: in/ beginning · be./re.Shit · H9003/H7225 · HR/Ncfsa · lemma רֵאשִׁית", "בְּ H9003 in", "רֵאשִׁ֖ית H7225 beginning"]);
  });
});

describe("right to left", () => {
  it("runs Hebrew and Aramaic right to left, Greek left to right", () => {
    for (const l of ["hbo", "he", "heb", "arc", "he-IL"]) expect(isRtl(l)).toBe(true);
    for (const l of ["grc", "el", "en", "", undefined]) expect(isRtl(l)).toBe(false);
  });

  it("takes a verse's direction from the module's language, else from its Hebrew numbers", () => {
    expect(verseDirection("hbo", stacksOf(hebrew))).toBe("rtl");
    expect(verseDirection("grc", stacksOf(greek))).toBe("ltr");
    expect(verseDirection("", stacksOf(hebrew))).toBe("rtl");
    expect(verseDirection("", stacksOf(greek))).toBe("ltr");
    expect(verseDirection("", [])).toBe("ltr");
  });
});

describe("the lines", () => {
  it("shows the original and English in the Reader, the main lines in Study", () => {
    expect(defaultLines("read")).toEqual({ translit: false, gloss: true, strongs: false, morph: false, lemma: false });
    expect(defaultLines("study")).toEqual({ translit: true, gloss: true, strongs: false, morph: false, lemma: false });
  });

  it("uses the mode's default until a choice is made, then the same choice in both", () => {
    expect(linesFor(null, "read").translit).toBe(false);
    expect(linesFor(null, "study").translit).toBe(true);
    const chosen = withLine(defaultLines("read"), "strongs", true);
    expect(linesFor(chosen, "read")).toEqual(linesFor(chosen, "study"));
    expect(linesFor(chosen, "study").strongs).toBe(true);
    expect(withLine(chosen, "gloss", false).gloss).toBe(false);
    expect(chosen.gloss).toBe(true); // the choice is a new object
  });

  it("reads the kept choice, ignoring what is not there or not valid", () => {
    expect(savedLines(null)).toBeNull();
    expect(savedLines("not json")).toBeNull();
    expect(savedLines("[1]")?.gloss).toBe(true);
    expect(savedLines('{"translit":true,"gloss":false,"morph":"yes"}')).toEqual({ translit: true, gloss: false, strongs: false, morph: false, lemma: false });
  });

  it("offers transliteration and lemma only where the module has them", () => {
    expect(lineAvailable("translit", "ready")).toBe(true);
    expect(lineAvailable("lemma", "old")).toBe(false);
    expect(lineAvailable("translit", "old")).toBe(false);
    expect(lineAvailable("gloss", "old")).toBe(true);
    expect(lineAvailable("morph", "old")).toBe(true);
  });
});

describe("which Bibles", () => {
  it("is on offer for one Bible with the original words, and says why not otherwise", () => {
    expect(whyNot([{ id: "tahot", interlinear: "ready" }])).toBe("");
    expect(whyNot([{ id: "tagnt", interlinear: "old" }])).toBe("");
    expect(whyNot([{ id: "kjv" }])).toMatch(/TAHOT/);
    expect(whyNot([{ id: "a", interlinear: "ready" }, { id: "b", interlinear: "ready" }])).toMatch(/one Bible/);
    expect(whyNot([])).toMatch(/one Bible/);
  });

  it("offers a reinstall only for an old STEPBible text, naming the item it came from", () => {
    const src = "https://raw.githubusercontent.com/STEPBible/STEPBible-Data/master#TAGNT";
    expect(reinstallParams({ id: "tagnt", source: src, interlinear: "old" })).toEqual({ source: "stepbible", item: "TAGNT", id: "tagnt", replace: true, accept_licence: true });
    expect(reinstallParams({ id: "tagnt", source: src, interlinear: "ready" })).toBeNull();
    expect(reinstallParams({ id: "x", source: "https://example.org#TAGNT", interlinear: "old" })?.item).toBe("TAGNT");
    expect(reinstallParams({ id: "x", source: "", interlinear: "old" })).toBeNull();
  });
});

describe("read aloud in interlinear mode", () => {
  it("reads the English line: supplied words are read, markers for untranslated words are not", () => {
    expect(spokenGloss("in/ [the] beginning")).toBe("in the beginning");
    expect(spokenGloss("<obj.>")).toBe("");
    expect(spokenGloss("and/ <obj.>")).toBe("and");
    expect(glossText(hebrew)).toBe("in beginning he created");
    expect(glossText(greek)).toBe("In the beginning");
  });
});

describe("the SBL edition reading", () => {
  // <w e="N"> is a word the SBL edition lacks; <y> is a word only it has (and its space is kept inside the element).
  const verse = '<w s="G1722" g="In">Ἐν</w> <w s="G1510" g="was" e="N">ἦν</w> <w s="G3056" g="Word">Λόγος</w><y s="G2532" g="and"> καὶ</y>';

  it("reads the Nestle-Aland words by default and the SBL edition's on request", () => {
    expect(stacksOf(verse).map((s) => s.text)).toEqual(["Ἐν", "ἦν", "Λόγος"]);
    expect(stacksOf(verse, "sbl").map((s) => s.text)).toEqual(["Ἐν", "Λόγος", "καὶ"]);
    expect(glossText(verse, "sbl")).toBe("In Word and");
    // the SBL-only word is set apart from the one before it
    expect(runOf(verse, "sbl").slice(-2).map((i) => i.kind)).toEqual(["text", "stack"]);
  });

  it("takes the Nestle-Aland reading from a module that does not record the SBL edition", () => {
    expect(editionFor("sbl", "ready")).toBe("sbl");
    expect(editionFor("sbl", "old")).toBe("na");
    expect(editionFor("sbl", undefined)).toBe("na");
    expect(savedEdition("sbl")).toBe("sbl");
    expect(savedEdition("garbage")).toBe("na");
    expect(savedEdition(null)).toBe("na");
  });

  it("knows which verses read differently, and offers a reinstall for a Greek text without the SBL edition", () => {
    expect(readingDiffers(verse)).toBe(true);
    expect(readingDiffers('<w s="G1722" g="In">Ἐν</w>')).toBe(false);
    const src = "https://raw.githubusercontent.com/STEPBible/STEPBible-Data/master#TAGNT";
    expect(reinstallParams({ id: "tagnt", source: src, interlinear: "ready", editions: "old" })?.item).toBe("TAGNT");
    expect(reinstallParams({ id: "tagnt", source: src, interlinear: "ready", editions: "ready" })).toBeNull();
  });

  it("leaves the SBL-only word out of a verse's plain text", () => {
    expect(plainText(parseMarkup(verse))).toBe("Ἐν ἦν Λόγος");
  });
});

describe("the STEPBible texts", () => {
  const tahot = { id: "tahot", source: "https://raw.githubusercontent.com/STEPBible/STEPBible-Data/master#TAHOT", interlinear: "ready", books: ["Gen", "Ps"] };
  const tagnt = { id: "tagnt", source: "https://x/master#TAGNT", interlinear: "ready", books: ["John"] };
  it("knows which text a module is", () => {
    expect(originalItem(tahot)).toBe("TAHOT");
    expect(originalItem({ source: "https://x/y#TAGNT" })).toBe("TAGNT");
    expect(originalItem({ source: "https://ebible.org/eng-web" })).toBe("");
    expect(originalItem({})).toBe("");
  });
  it("lists what is not installed", () => {
    expect(missingOriginals([])).toEqual(["TAHOT", "TAGNT"]);
    expect(missingOriginals([{ source: "x#TAHOT" }])).toEqual(["TAGNT"]);
    expect(missingOriginals([tahot, tagnt])).toEqual([]);
  });
  it("picks the text for a book", () => {
    expect(originalFor([tahot, tagnt], "Gen", "old")).toBe("tahot");
    expect(originalFor([tahot, tagnt], "John", "new")).toBe("tagnt");
    expect(originalFor([tagnt], "Gen", "old")).toBeNull();
    expect(originalFor([tagnt], "Rom", "new")).toBeNull();
    expect(originalFor([{ ...tagnt, books: [] }], "Rom", "new")).toBe("tagnt");
    expect(originalFor([{ id: "web", source: "x" }], "John", "new")).toBeNull();
    expect(originalFor([{ ...tagnt, id: "old", interlinear: "old" }, tagnt], "John", "new")).toBe("tagnt");
    expect(originalFor([{ ...tagnt, id: "old", interlinear: "old" }], "John", "new")).toBe("old");
  });
});
