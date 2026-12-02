import { describe, expect, it } from "vitest";
import { matchBooks } from "./bibletabwords";

describe("choosing a passage from the tab", () => {
  const books = [
    { number: 43, osis: "John", name: "John", chapters: 21 },
    { number: 1, osis: "Gen", name: "Genesis", chapters: 50 },
    { number: 67, osis: "Tob", name: "Tobit", chapters: 14 },
    { number: 23, osis: "Isa", name: "Isaiah", chapters: 66 },
  ];
  it("matches books by what is typed, but not a reference with a chapter", () => {
    expect(matchBooks(books, "is").map((b) => b.name)).toEqual(["Isaiah"]);
    expect(matchBooks(books, "Isaiah 6")).toEqual([]);
    expect(matchBooks(books, "  ")).toEqual([]);
  });
});
