import { describe, expect, it } from "vitest";
import { NO_BIBLE, bibleTitle, booksOf, canRemove, groupBooks, matchBooks, passageLabel, pickBible, splitBibleTitle, toggleBible, versionLabel } from "./bibletabwords";

describe("Bible tab label", () => {
  it("joins versions and passage, and splits them again", () => {
    expect(bibleTitle(["ESV"], "Isaiah 64")).toBe("ESV · Isaiah 64");
    expect(bibleTitle(["ESV", "KJV"], "John 3:16")).toBe("ESV, KJV · John 3:16");
    expect(splitBibleTitle("ESV, KJV · John 3:16")).toEqual({ version: "ESV, KJV", rest: "John 3:16" });
  });
  it("says so when no Bible is chosen", () => {
    expect(bibleTitle([], "John 3")).toBe(`${NO_BIBLE} · John 3`);
    expect(versionLabel(NO_BIBLE)).toBe("Choose a Bible");
  });
  it("has no version part when the label has no separator", () => {
    expect(splitBibleTitle("Bible")).toBeNull();
    expect(splitBibleTitle(" · John 3")).toBeNull();
    expect(splitBibleTitle("ESV · ")).toBeNull();
  });
  it("labels the control for a screen reader", () => {
    expect(versionLabel("ESV")).toBe("Change Bible (ESV)");
  });
});

describe("choosing Bibles", () => {
  const installed = ["esv", "kjv", "web"];
  it("a plain pick replaces what was shown", () => {
    expect(pickBible(["esv", "kjv"], "web")).toEqual(["web"]);
  });
  it("＋ adds beside the others, in the installed order", () => {
    expect(toggleBible(["web"], "esv", installed)).toEqual(["esv", "web"]);
  });
  it("＋ again takes it away, but never the last one", () => {
    expect(toggleBible(["esv", "kjv"], "kjv", installed)).toEqual(["esv"]);
    expect(toggleBible(["esv"], "esv", installed)).toEqual(["esv"]);
    expect(canRemove(["esv"])).toBe(false);
    expect(canRemove(["esv", "kjv"])).toBe(true);
  });
});

describe("choosing a passage from the tab", () => {
  const books = [
    { number: 43, osis: "John", name: "John", chapters: 21 },
    { number: 1, osis: "Gen", name: "Genesis", chapters: 50 },
    { number: 67, osis: "Tob", name: "Tobit", chapters: 14 },
    { number: 23, osis: "Isa", name: "Isaiah", chapters: 66 },
  ];
  it("labels the control for a screen reader", () => {
    expect(passageLabel("Isaiah 64")).toBe("Change passage (Isaiah 64)");
  });
  it("groups the books in Bible order", () => {
    const g = groupBooks(books, null);
    expect(g.old.map((b) => b.name)).toEqual(["Genesis", "Isaiah"]);
    expect(g.new.map((b) => b.name)).toEqual(["John"]);
    expect(g.extra.map((b) => b.name)).toEqual(["Tobit"]);
  });
  it("offers only the books the shown Bibles have", () => {
    const g = groupBooks(books, new Set(["John", "Isa"]));
    expect([...g.old, ...g.new, ...g.extra].map((b) => b.osis)).toEqual(["Isa", "John"]);
  });
  it("joins what the shown Bibles hold, and puts no limit on a Bible that lists nothing", () => {
    expect([...booksOf([["Gen"], ["Gen", "Exod"]])!].sort()).toEqual(["Exod", "Gen"]);
    expect(booksOf([["Gen"], []])).toBeNull();
    expect(booksOf([])).toBeNull();
  });
  it("matches books by what is typed, but not a reference with a chapter", () => {
    expect(matchBooks(books, "is").map((b) => b.name)).toEqual(["Isaiah"]);
    expect(matchBooks(books, "Isaiah 6")).toEqual([]);
    expect(matchBooks(books, "  ")).toEqual([]);
  });
});
