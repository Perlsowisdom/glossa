import { describe, expect, it } from "vitest";
import { farFrom, neighbourIn, readingAt } from "./biblescrollwords";

const books = [
  { number: 42, osis: "Luke", name: "Luke", chapters: 24 },
  { number: 43, osis: "John", name: "John", chapters: 21 },
  { number: 44, osis: "Acts", name: "Acts", chapters: 28 },
];
const id = (b: number, c: number, v = 1) => b * 1_000_000 + c * 1000 + v;

describe("neighbourIn", () => {
  it("goes to the next and previous chapter", () => {
    expect(neighbourIn(id(43, 1), 1, books, null)).toBe("John 2");
    expect(neighbourIn(id(43, 2), -1, books, null)).toBe("John 1");
  });
  it("crosses books", () => {
    expect(neighbourIn(id(43, 21), 1, books, null)).toBe("Acts 1");
    expect(neighbourIn(id(43, 1), -1, books, null)).toBe("Luke 24");
  });
  it("stops at the ends of the canon and at a book the Bibles shown lack", () => {
    expect(neighbourIn(id(42, 1), -1, books, null)).toBeNull();
    expect(neighbourIn(id(44, 28), 1, books, null)).toBeNull();
    expect(neighbourIn(id(43, 21), 1, books, new Set(["John", "Luke"]))).toBeNull();
    expect(neighbourIn(id(43, 20), 1, books, new Set(["John"]))).toBe("John 21");
  });
});

describe("readingAt", () => {
  it("is the last chapter whose top is above the line", () => {
    expect(readingAt([-900, -100, 300, 900], 280)).toBe(1);
    expect(readingAt([-900, -100, 300, 900], 300)).toBe(2);
  });
  it("is the first when none is above", () => {
    expect(readingAt([100, 900], 50)).toBe(0);
    expect(readingAt([], 50)).toBe(0);
  });
});

describe("farFrom", () => {
  const view = { top: 0, bottom: 800 };
  const at = (top: number, h = 1000) => ({ top, bottom: top + h });
  it("lets go of chapters well outside the view, not the one being read", () => {
    const spans = [at(-9000), at(-8000), at(-7000), at(-1000), at(0), at(1000), at(2000), at(9000)];
    expect(farFrom(spans, view, 3200, 4)).toEqual([0, 1, 2, 7]);
  });
  it("keeps at least four", () => {
    const spans = [at(-9000), at(-8000), at(0), at(1000)];
    expect(farFrom(spans, view, 3200, 2)).toEqual([]);
  });
  it("never lets go of the chapter being read", () => {
    const spans = [at(-9000), at(-8000), at(-7000), at(-6000), at(-5000), at(2000)];
    expect(farFrom(spans, view, 3200, 0)).toEqual([]);
    expect(farFrom(spans, view, 3200, 3)).toEqual([0, 1]);
  });
});
