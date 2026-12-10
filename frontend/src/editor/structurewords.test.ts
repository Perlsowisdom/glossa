import { describe, expect, it } from "vitest";
import { carryFolds, foldedRange, outlineMarks, STRIP_GAP, STRIP_WIDTH, stripFits, stripTop } from "./structurewords";

describe("folding", () => {
  it("hides a section up to the next heading as high", () => {
    // # A, p, ## B, p, # C, p
    const levels = [1, 0, 2, 0, 1, 0];
    expect(foldedRange(levels, [true, false, false, false, false, false])).toEqual([false, true, true, true, false, false]);
    expect(foldedRange(levels, [false, false, true, false, false, false])).toEqual([false, false, false, true, false, false]);
  });
});

describe("outline numbering", () => {
  it("numbers by depth", () => {
    expect(outlineMarks([1, 2, 2, 3, 1, 2])).toEqual([
      { depth: 0, label: "1" }, { depth: 1, label: "a" }, { depth: 1, label: "b" }, { depth: 2, label: "i" },
      { depth: 0, label: "2" }, { depth: 1, label: "a" },
    ]);
  });
});

describe("folds follow an edited heading", () => {
  it("re-saves the key when the words change", () => {
    const folded = new Set(["1|Alpha|0"]);
    const changed = carryFolds(new Map([["a", "1|Alpha|0"]]), new Map([["a", "1|Alpha two|0"]]), folded);
    expect(changed).toBe(true);
    expect([...folded]).toEqual(["1|Alpha two|0"]);
  });
});

describe("the table of contents beside the text", () => {
  it("needs room for its gap from the text and its own width, and is away without it", () => {
    expect(stripFits(STRIP_GAP + STRIP_WIDTH + 4)).toBe(true);
    expect(stripFits(STRIP_GAP + STRIP_WIDTH + 3)).toBe(false);
    expect(STRIP_GAP).toBeGreaterThanOrEqual(24);
  });
  it("sits at the middle of the editor in view, wherever the page is scrolled", () => {
    // 2000 px editor, a 40 px tall strip, below a 48 px toolbar: scrolled to the top, 950 px in view
    expect(stripTop(48, 950, 40, 2000)).toBe(479);
    // scrolled down 1000 px: the part in view runs from 1000 to 1950
    expect(stripTop(1000, 1950, 40, 2000)).toBe(1455);
  });
  it("stays inside a short editor and under the toolbar", () => {
    expect(stripTop(48, 300, 40, 300)).toBe(154);
    expect(stripTop(48, 100, 200, 100)).toBe(48);
  });
});
