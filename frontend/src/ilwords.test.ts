import { describe, expect, it } from "vitest";
import type { ReverseOriginal } from "./api";
import { baseOf, cellText, columnsOf, isKnown, listParams, listedOf, mainStrong, modeOf, noListed, rowsFor, savedKnown, tabFor, wordRefOf } from "./ilwords";
import { defaultLines } from "./interlinearwords";

const hebrew =
  '<w s="H7225" m="HR/Ncfsa" g="in/ beginning" t="be./re.Shit" l="רֵאשִׁית" p="H9003/H7225">בְּרֵאשִׁ֖ית</w> <w s="H1254" g="he created" t="ba.Ra\'" l="בָּרָא">בָּרָ֣א</w> <w g="x">אֵ֥ת</w>';
const english = '<w s="H7225">In the beginning</w> <w s="H430 H1254">God created</w> the <w s="H853">first</w>.';
const data = new Map<number, ReverseOriginal[]>([
  [0, [{ strong: "H7225", text: "בְּרֵאשִׁית", translit: "be.re.Shit", order: 1, gloss: "in/ beginning" }]],
  [1, [{ strong: "H1254", text: "בָּרָא", order: 2 }, { strong: "H430", text: "אֱלֹהִים", order: 3 }]],
]);

describe("modes", () => {
  it("reads the tab and writes it back", () => {
    expect(modeOf({})).toBe("off");
    expect(modeOf({ interlinear: true })).toBe("inline");
    expect(modeOf({ interlinear: true, ilpane: true })).toBe("pane");
    expect(modeOf({ ilpane: true })).toBe("off");
    expect(tabFor("pane")).toEqual({ interlinear: true, ilpane: true });
    expect(tabFor("inline")).toEqual({ interlinear: true, ilpane: undefined });
    expect(tabFor("off")).toEqual({ interlinear: undefined, ilpane: undefined });
  });
});

describe("columns", () => {
  it("makes one column for each original word of a STEPBible text, numbering the words with numbers", () => {
    const cols = columnsOf("original", hebrew, "na", new Map(), "hbo");
    expect(cols.map((c) => c.text)).toEqual(["בְּרֵאשִׁ֖ית", "בָּרָ֣א", "אֵ֥ת"]);
    expect(cols.map((c) => c.tix)).toEqual([0, 1, -1]);
    expect(cols[0]).toMatchObject({ strong: "H7225", translit: "be./re.Shit", script: "he", tagged: true });
    expect(cols[2].tagged).toBe(false);
  });

  it("makes one column for each original behind an English word, the English on the first", () => {
    const cols = columnsOf("reverse", english, "na", data, "en");
    expect(cols.map((c) => c.english)).toEqual(["In the beginning", "God created", "", "the", "first"]);
    expect(cols.map((c) => c.tix)).toEqual([0, 1, 1, -1, 2]);
    expect(cols.map((c) => c.order)).toEqual([1, 2, 3, undefined, undefined]);
    expect(cols[4]).toMatchObject({ strong: "H853", text: "", tagged: true });
  });

  it("keeps a word without a number as an English-only column", () => {
    const cols = columnsOf("reverse", 'In <w s="G1">the</w> end', "na", new Map(), "en");
    expect(cols.map((c) => [c.english, c.tix])).toEqual([["In", -1], ["the", 0], ["end", -1]]);
  });
});

describe("rows", () => {
  it("lists the rows the lines chosen leave, English first for a reverse interlinear", () => {
    const l = { ...defaultLines("study", "reverse"), lemma: true, strongs: true };
    expect(rowsFor("reverse", l).map((r) => r.key)).toEqual(["english", "original", "translit", "lemma", "strongs"]);
    expect(rowsFor("reverse", { ...l, original: false }).map((r) => r.key)).toEqual(["english", "translit", "lemma", "strongs"]);
    expect(rowsFor("original", { ...l, gloss: true }).map((r) => r.key)).toEqual(["original", "translit", "lemma", "strongs", "gloss"]);
    expect(rowsFor("original", l)[0].toggle).toBeNull();
  });

  it("says what a column holds in each row", () => {
    const [c] = columnsOf("reverse", english, "na", data, "en");
    expect(cellText(c, "english")).toBe("In the beginning");
    expect(cellText(c, "strongs")).toBe("H7225");
    expect(cellText(c, "order")).toBe("1");
    expect(cellText(c, "morph")).toBe("");
  });
});

describe("known words", () => {
  const counts = new Map([["H430", 2600], ["H1254", 40], ["G3056", 330]]);
  const none = noListed();
  it("saves and reads the choice", () => {
    expect(savedKnown(null)).toEqual({ over: 0, lists: false });
    expect(savedKnown('{"over":50,"lists":true}')).toEqual({ over: 50, lists: true });
    expect(savedKnown('{"over":-3,"lists":"yes"}')).toEqual({ over: 0, lists: false });
    expect(savedKnown("not json")).toEqual({ over: 0, lists: false });
  });
  it("is known when every number is used more than N times in the book", () => {
    expect(isKnown(["H430"], [], { over: 100, lists: false }, counts, none)).toBe(true);
    expect(isKnown(["H1254"], [], { over: 30, lists: false }, counts, none)).toBe(true);
    expect(isKnown(["H1254"], [], { over: 50, lists: false }, counts, none)).toBe(false);
    expect(isKnown(["H430", "H1254"], [], { over: 100, lists: false }, counts, none)).toBe(false);
    expect(isKnown(["H9999"], [], { over: 1, lists: false }, counts, none)).toBe(false);
    expect(isKnown(["H430"], [], { over: 100, lists: false }, undefined, none)).toBe(false);
    expect(isKnown(["H9003", "H430"], [], { over: 100, lists: false }, counts, none)).toBe(true);
    expect(isKnown(["H430"], [], { over: 0, lists: false }, counts, none)).toBe(false);
  });
  it("is known when a word list has its number or its lemma", () => {
    const listed = listedOf([{ strong: "G0026", word: "agape" }, { lemma: "λόγος" }, { word: "ἀρχή" }]);
    const on = { over: 0, lists: true };
    expect(isKnown(["G26"], [], on, undefined, listed)).toBe(true); // G0026 as written in a list is G26
    expect(isKnown(["G3056"], ["λόγος"], on, undefined, listed)).toBe(true);
    expect(isKnown(["G746"], ["ἀρχή"], on, undefined, listed)).toBe(true);
    expect(isKnown(["G746"], ["ἀρχή"], { over: 0, lists: false }, undefined, listed)).toBe(false);
    expect(listedOf([{ strong: "G26", word: "love" }]).strongs.has("G26")).toBe(true);
    expect(baseOf("H1254A")).toBe("H1254");
  });
});

describe("word actions", () => {
  it("lists a word by its main number and lemma", () => {
    const c = columnsOf("original", hebrew, "na", new Map(), "hbo")[0];
    const w = wordRefOf(c);
    expect(mainStrong(w)).toBe("H7225");
    expect(listParams(w)).toMatchObject({ word: "בְּרֵאשִׁ֖ית", strong: "H7225", lemma: "רֵאשִׁית", language: "hbo" });
  });
});
