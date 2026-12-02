import { describe, expect, it } from "vitest";
import { NodeLike, Painted, cover, nodeAt, paintFor, partsOf, pointOf, tidyRange } from "./verserange";

// A tiny stand-in for the DOM: elements with children, and text nodes.
type N = NodeLike & { childNodes: N[] };
const text = (data: string): N => ({ nodeType: 3, data, childNodes: [], parentNode: null });
function el(kids: N[], dataset: Record<string, string> = {}): N {
  const e: N = { nodeType: 1, childNodes: kids, parentNode: null, dataset };
  for (const k of kids) k.parentNode = e;
  return e;
}

// Romans 8:28 drawn as the page draws it: a verse number, then the text with a tagged word and
// words of Christ inside it.
function verse28() {
  const and = text("And we ");
  const know = text("know");
  const rest = text(" that all things");
  const vt = el([and, el([know], { strongs: "G1492" }), el([rest])], { tb: "45008028" });
  const num = el([text("28")]);
  const v = el([num, text(" "), vt, text(" ")]);
  return { v, vt, and, know, rest, num };
}

describe("a selection's place in a verse", () => {
  it("counts characters of the verse's text, through nested words", () => {
    const { and, know, rest } = verse28();
    expect(pointOf(and, 4)).toEqual({ verse: 45008028, offset: 4 });
    expect(pointOf(know, 0)).toEqual({ verse: 45008028, offset: 7 });
    expect(pointOf(know, 4)).toEqual({ verse: 45008028, offset: 11 });
    expect(pointOf(rest, 5)).toEqual({ verse: 45008028, offset: 16 });
  });
});

describe("back from a place to the page", () => {
  it("round-trips every offset", () => {
    const { vt } = verse28();
    for (let i = 0; i <= 27; i++) {
      const at = nodeAt(vt, i)!;
      expect(pointOf(at.node, at.offset)!.offset).toBe(i);
    }
  });
});

describe("tidying a selection's range", () => {
  const verses = [{ verse: 45008028, length: 27 }, { verse: 45008029, length: 24 }];
  const p = (verse: number, offset: number) => ({ verse, offset });
  it("drops a verse the selection only touches at its edge", () => {
    expect(tidyRange({ start: p(45008028, 4), end: p(45008029, 0) }, verses)).toEqual({ start: p(45008028, 4), end: p(45008028, 27) });
    expect(tidyRange({ start: p(45008028, 27), end: p(45008029, 3) }, verses)).toEqual({ start: p(45008029, 0), end: p(45008029, 3) });
  });
});

describe("the words of a range", () => {
  const texts = [{ verse: 45008028, text: "And we know that all things" }, { verse: 45008029, text: "For whom he did foreknow" }];
  it("cuts words across two verses, starting and ending mid-verse", () => {
    expect(partsOf({ start: { verse: 45008028, offset: 21 }, end: { verse: 45008029, offset: 8 } }, texts))
      .toEqual([{ verse: 45008028, text: "things" }, { verse: 45008029, text: "For whom" }]);
  });
});

describe("painting a verse", () => {
  const hl = (id: string, created_at: number, extra: Partial<Painted>): Painted => ({ id, style: "yellow", created_at, verse_start: 45008028, verse_end: 45008028, ...extra });
  it("lets the newer highlight win where two overlap", () => {
    const segs = cover([{ start: 0, end: 20, hl: hl("old", 1, {}) }], { start: 5, end: 10, hl: hl("new", 2, {}) });
    expect(segs.map((s) => [s.start, s.end, s.hl.id])).toEqual([[0, 5, "old"], [5, 10, "new"], [10, 20, "old"]]);
  });
  it("runs a range spanning verses to the end of the first and from the start of the next", () => {
    const span = hl("s", 1, { range: { start: { verse: 45008028, offset: 21 }, end: { verse: 45008029, offset: 8 } }, module: "KJV", verse_end: 45008029 });
    expect(paintFor([span], 45008028, 27, "KJV").segments.map((s) => [s.start, s.end])).toEqual([[21, 27]]);
    expect(paintFor([span], 45008029, 24, "KJV").segments.map((s) => [s.start, s.end])).toEqual([[0, 8]]);
  });
});
