import { describe, expect, it } from "vitest";
import { alignColumns, neighbourChapters, parseError, highlightFor, selectionRuns, pictureChange, pictureWords, summarise } from "./helpers";

describe("parseError", () => {
  it("reads code: message strings", () => {
    expect(parseError("not_found: no note 7")).toEqual({ code: "not_found", message: "no note 7" });
  });
});

describe("neighbourChapters", () => {
  const books = [
    { number: 1, osis: "Gen", name: "Genesis", chapters: 50 },
    { number: 2, osis: "Exod", name: "Exodus", chapters: 40 },
  ];
  it("moves within a book", () => {
    expect(neighbourChapters(1002001, books)).toEqual({ prev: "Gen 1", next: "Gen 3" });
  });
  it("crosses books and stops at the ends", () => {
    expect(neighbourChapters(1050001, books)).toEqual({ prev: "Gen 49", next: "Exod 1" });
    expect(neighbourChapters(1001001, books).prev).toBeNull();
    expect(neighbourChapters(2040001, books).next).toBeNull();
  });
  it("names a one-chapter book by its verses, since \"Phlm 1\" reads as verse 1", () => {
    const nt = [{ number: 56, osis: "Titus", name: "Titus", chapters: 3 }, { number: 57, osis: "Phlm", name: "Philemon", chapters: 1 }];
    expect(neighbourChapters(56003001, nt).next).toBe("Phlm 1:1-999");
  });
});

it("alignColumns matches verses by base ID", () => {
  const v = (id: number) => ({ id, base_id: id, end: 0, ref: "", text: String(id) });
  const rows = alignColumns([
    { module: "a", ref: "", attribution: "", verses: [v(1), v(2)] },
    { module: "b", ref: "", attribution: "", verses: [v(2), v(3)] },
  ]);
  expect(rows.map((r) => r.base)).toEqual([1, 2, 3]);
  expect(rows[0].cells[1]).toBeNull();
  expect(rows[1].cells.map((c) => c?.text)).toEqual(["2", "2"]);
});

it("selectionRuns", () => {
  const order = [1, 2, 3, 4, 5];
  expect(selectionRuns(order, new Set([2, 3, 5]))).toEqual([[2, 3], [5, 5]]);
  expect(selectionRuns(order, new Set())).toEqual([]);
  expect(selectionRuns(order, new Set([1, 2, 3, 4, 5]))).toEqual([[1, 5]]);
});

it("highlightFor takes the newest highlight over a verse", () => {
  const list = [{ id: "a", verse_start: 10, verse_end: 20 }, { id: "b", verse_start: 12, verse_end: 14 }];
  expect(highlightFor(list, 13)?.id).toBe("b");
  expect(highlightFor(list, 18)?.id).toBe("a");
  expect(highlightFor(list, 30)).toBeUndefined();
});

describe("pictures in a note's history", () => {
  const a = "a".repeat(64);
  const b = "b".repeat(64);
  it("say what was added or removed, and show the placeholder", () => {
    expect(pictureChange("Hi", `Hi\n\n![Map](picture:${a})`)).toBe("added a picture");
    expect(pictureChange(`![Map](picture:${a})\n\n![](picture:${b})`, "x")).toBe("removed 2 pictures");
    expect(pictureChange(`![Map](picture:${a})`, `![Map](picture:${b})`)).toBe("added a picture and removed a picture");
    expect(pictureChange(`![Map](picture:${a})`, `![Bigger map](picture:${a}?w=300)`)).toBe("");
    expect(pictureChange(null, "text")).toBe("");
    expect(pictureWords(`Intro\n![The map](picture:${a}?w=200)\n![](picture:${b})`)).toBe("Intro\n[picture: The map]\n[picture]");
    expect(summarise(`![The map](picture:${a})`)).toBe("[picture: The map]");
  });
});
