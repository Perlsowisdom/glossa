import { describe, expect, it } from "vitest";
import { NO_NOTE_FILTER, choose, countLabel, filterCount, filterParams, isFiltered, sideOptions, withSermons } from "./noteswords";

const sources = {
  bible_books: [{ name: "John", count: 3 }, { name: "Romans", count: 1 }],
  library_books: [{ item_id: "b1", title: "Commentary", count: 2 }, { item_id: "b2", title: "", count: 1 }],
};

describe("noteswords", () => {
  it("chooses one value per group and replaces it", () => {
    let f = choose(NO_NOTE_FILTER, "book", "John", true);
    f = choose(f, "book", "Romans", true);
    expect(f.book).toBe("Romans");
    expect(filterCount(f)).toBe(1);
    expect(choose(f, "book", "John", false)).toBe(f);
    expect(choose(f, "book", "Romans", false).book).toBe("");
  });

  it("counts the three groups but not the search text", () => {
    const f = { book: "John", item: "b1", on: "verses" };
    expect(filterCount(f)).toBe(3);
    expect(isFiltered(NO_NOTE_FILTER, "  ")).toBe(false);
    expect(isFiltered(NO_NOTE_FILTER, "grace")).toBe(true);
    expect(countLabel(0)).toBe("Filter");
    expect(countLabel(2)).toBe("Filter, 2 chosen");
  });

  it("builds the note.search parameters and keeps sermons only when no note filter is on", () => {
    expect(filterParams({ book: "John", item: "", on: "nothing" }, " love ")).toEqual({ query: "love", book: "John", on: "nothing" });
    expect(filterParams(NO_NOTE_FILTER, "")).toEqual({});
    expect(withSermons(NO_NOTE_FILTER)).toBe(true);
    expect(withSermons({ ...NO_NOTE_FILTER, on: "books" })).toBe(false);
  });

  it("lists the rows of each group and keeps a chosen value that has gone", () => {
    expect(sideOptions("on", null, NO_NOTE_FILTER).map((o) => o.value)).toEqual(["verses", "books", "nothing"]);
    expect(sideOptions("book", sources, NO_NOTE_FILTER)).toEqual([
      { value: "John", label: "John", count: 3 }, { value: "Romans", label: "Romans", count: 1 }]);
    expect(sideOptions("item", sources, NO_NOTE_FILTER)[1].label).toBe("Untitled");
    const gone = sideOptions("book", sources, { ...NO_NOTE_FILTER, book: "Acts" });
    expect(gone[gone.length - 1]).toEqual({ value: "Acts", label: "Acts", count: 0 });
  });
});
