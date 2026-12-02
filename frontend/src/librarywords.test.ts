import { describe, expect, it } from "vitest";

import { Book, Filters, applyFilters, options } from "./librarywords";

const books: Book[] = [
  { id: "1", title: "Institutes", authors: ["John Calvin"], year: 1559, type: "Theology", tradition: "Reformed", licence_name: "Public domain" },
  { id: "2", title: "Romans", authors: ["John Calvin"], year: 1540, type: "Commentary (New Testament)", tradition: "Reformed", licence_name: "Public domain" },
  { id: "3", title: "KJV", authors: [], year: 1611, type: "Bible", licence_name: "Public domain" },
  { id: "4", title: "Small Catechism", authors: ["Martin Luther"], year: 1529, type: "Theology", tradition: "Lutheran", licence_name: "Free to share" },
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

