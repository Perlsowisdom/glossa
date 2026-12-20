import { describe, expect, it } from "vitest";

import { Book, Filters, applyFilters, options, tickRange, visibleOptions } from "./librarywords";

const books: Book[] = [
  { id: "1", title: "Institutes", authors: ["John Calvin"], year: 1559, type: "Theology", tradition: "Reformed", licence_name: "Free to use" },
  { id: "2", title: "Romans", authors: ["John Calvin"], year: 1540, type: "Commentary (New Testament)", tradition: "Reformed", licence_name: "Free to use" },
  { id: "3", title: "KJV", authors: [], year: 1611, type: "Bible", licence_name: "Free to use" },
  { id: "4", title: "Small Catechism", authors: ["Martin Luther"], year: 1529, type: "Theology", tradition: "Lutheran", licence_name: "Open, with credit" },
  { id: "5", title: "Notes on Mark", authors: ["A. Writer", "B. Helper"], type: "Commentary (New Testament)", tradition: "Reformed", licence_name: "Personal copy" },
];

const ids = (bs: Book[]) => bs.map((b) => b.id);

describe("filter combination", () => {
  it("needs every facet across them (AND)", () => {
    const f: Filters = { type: ["Bible", "Commentary (New Testament)"], tradition: ["Reformed"] };
    expect(ids(applyFilters(books, f))).toEqual(["2", "5"]);
    expect(ids(applyFilters(books, { ...f, era: ["1500 to 1699"] }))).toEqual(["2"]);
  });
});

describe("options", () => {
  it("counts each value given the other facets", () => {
    const got = options(books, "type", { tradition: ["Reformed"] }, ["Bible", "Commentary (New Testament)", "Theology"]);
    expect(got).toEqual([{ value: "Commentary (New Testament)", count: 2 }, { value: "Theology", count: 1 }]);
  });
});


describe("visibleOptions", () => {
  const many = Array.from({ length: 12 }, (_, i) => ({ value: `A${i}`, count: 1 }));
  it("cuts a long facet to 8, keeping chosen values", () => {
    expect(visibleOptions(many, new Set(), false).map((o) => o.value)).toEqual(many.slice(0, 8).map((o) => o.value));
    expect(visibleOptions(many, new Set(["A10"]), false).map((o) => o.value)).toContain("A10");
  });
  it("shows everything when expanded or short", () => {
    expect(visibleOptions(many, new Set(), true)).toHaveLength(12);
    expect(visibleOptions(many.slice(0, 8), new Set(), false)).toHaveLength(8);
  });
});

describe("tickRange", () => {
  const order = ["a", "b", "c", "d", "e"];
  it("ticks from the last tick to the click, in either direction", () => {
    expect(tickRange(order, "b", "d")).toEqual(["b", "c", "d"]);
    expect(tickRange(order, "d", "b")).toEqual(["b", "c", "d"]);
  });
  it("is just the click with no earlier tick, or one that is no longer shown", () => {
    expect(tickRange(order, "", "c")).toEqual(["c"]);
    expect(tickRange(order, "zz", "c")).toEqual(["c"]);
  });
});
