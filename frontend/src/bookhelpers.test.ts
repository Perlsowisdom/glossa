import { describe, expect, it } from "vitest";
import { currentEntry, pageRects } from "./bookhelpers";

describe("pageRects", () => {
  const page = { left: 100, top: 50, width: 200, height: 400 };
  it("normalises to fractions of the page and merges a line's pieces", () => {
    const r = pageRects([
      { left: 120, top: 90, width: 40, height: 10 },
      { left: 160, top: 90, width: 20, height: 10 },
      { left: 110, top: 110, width: 0, height: 10 },
      { left: 110, top: 130, width: 50, height: 10 },
    ], page);
    expect(r).toEqual([[0.1, 0.1, 0.3, 0.025], [0.05, 0.2, 0.25, 0.025]]);
  });
});

describe("contents", () => {
  const toc = [
    { title: "One", section: 1, level: 1 },
    { title: "One A", section: 1, anchor: "bk-a", level: 2 },
    { title: "Two", section: 3, level: 1 },
  ];
  it("finds the entry for a section", () => {
    expect(currentEntry(toc, 1)).toBe(0);
    expect(currentEntry(toc, 2)).toBe(0);
    expect(currentEntry(toc, 5)).toBe(2);
    expect(currentEntry([{ title: "Late", section: 4, level: 1 }], 2)).toBe(-1);
  });
});

import { effectiveLayout, pageAtOffset, renderPlan } from "./bookhelpers";

describe("scroll mode helpers", () => {
  it("defaults to scroll on narrow screens unless chosen", () => {
    expect(effectiveLayout(null, 400)).toBe("scroll");
    expect(effectiveLayout(null, 1200)).toBe("pages");
    expect(effectiveLayout("pages", 400)).toBe("pages");
    expect(effectiveLayout("scroll", 1200)).toBe("scroll");
    expect(effectiveLayout("junk", 699)).toBe("scroll");
    expect(effectiveLayout(undefined, 700)).toBe("pages");
  });
  it("finds the page at an offset", () => {
    const tops = [0, 100, 200, 300];
    expect(pageAtOffset(tops, -5)).toBe(1);
    expect(pageAtOffset(tops, 99)).toBe(1);
    expect(pageAtOffset(tops, 100)).toBe(2);
    expect(pageAtOffset(tops, 999)).toBe(4);
    expect(pageAtOffset([], 10)).toBe(0);
  });
  it("renders near pages and frees far ones", () => {
    expect(renderPlan([5, 6, 7], [], 2)).toEqual({ render: [5, 6, 7], free: [] });
    expect(renderPlan([5, 6, 7], [3, 5, 6], 2)).toEqual({ render: [7], free: [] });
    expect(renderPlan([20, 21], [1, 2, 3, 19, 20], 2)).toEqual({ render: [21], free: [1, 2, 3] });
    expect(renderPlan([], [1, 2], 2)).toEqual({ render: [], free: [] });
  });
});
