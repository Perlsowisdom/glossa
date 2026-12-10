import { describe, expect, it } from "vitest";
import type { Note } from "./api";
import { dedupe, focusKey, focusOf, inPinOrder, movePin, newestFirst, pinsOf, relatedGroups, togglePin, withoutPinned } from "./sidebarwords";

const note = (id: string, at = 0): Note => ({ id, title: id, body: "", tags: [], created_at: at, updated_at: at });

describe("what the focused pane makes relevant", () => {
  const bibles = new Set(["bible-book"]);
  it("follows the passage of a Bible or commentary", () => {
    expect(focusOf({ kind: "bible" }, "Romans 8", bibles)).toEqual({ kind: "passage", ref: "Romans 8" });
    expect(focusOf({ kind: "commentary" }, "", bibles)).toBeNull();
  });
  it("knows a book, and whether it is typed Bible", () => {
    expect(focusOf({ kind: "book", itemId: "x", title: "Calvin" }, "Romans 8", bibles)).toMatchObject({ kind: "book", bibleBook: false });
    expect(focusOf({ kind: "book", itemId: "bible-book" }, "Romans 8", bibles)).toMatchObject({ bibleBook: true, ref: "Romans 8" });
  });
  it("takes a note or sermon by its id, and nothing for a list or the Library", () => {
    expect(focusOf({ kind: "note", target: "n1", title: "Grace" }, "", bibles)).toEqual({ kind: "doc", docKind: "note", id: "n1", title: "Grace" });
    expect(focusOf({ kind: "sermon" }, "", bibles)).toBeNull();
    expect(focusOf({ kind: "library" }, "Romans 8", bibles)).toBeNull();
  });
  it("gives one key to focuses that list the same notes", () => {
    const a = focusOf({ kind: "book", itemId: "x" }, "Romans 8", bibles);
    const b = focusOf({ kind: "book", itemId: "x" }, "John 3", bibles); // a plain book ignores the passage
    expect(focusKey(a)).toBe(focusKey(b));
    expect(focusKey(focusOf({ kind: "book", itemId: "bible-book" }, "Romans 8", bibles))).not.toBe(focusKey(focusOf({ kind: "book", itemId: "bible-book" }, "John 3", bibles)));
  });
});

describe("related notes", () => {
  it("keeps each note once and the newest first", () => {
    expect(dedupe([note("a"), note("b"), note("a")]).map((n) => n.id)).toEqual(["a", "b"]);
    expect(newestFirst([note("a", 1), note("b", 3), note("c", 2)]).map((n) => n.id)).toEqual(["b", "c", "a"]);
  });
  it("leaves pinned notes to the top and drops groups that empty", () => {
    const groups = relatedGroups({ links_to: [note("a")], linked_from: [note("b")], same_tags: [] });
    expect(groups.map((g) => g.notes.length)).toEqual([1, 1]);
    expect(withoutPinned(groups, new Set(["a"])).map((g) => g.notes.map((n) => n.id))).toEqual([["b"]]);
  });
});

describe("pins", () => {
  it("pins at the end and unpins", () => {
    expect(togglePin(["a", "b"], "c")).toEqual(["a", "b", "c"]);
    expect(togglePin(["a", "b", "c"], "b")).toEqual(["a", "c"]);
  });
  it("moves a pin and keeps the others in order", () => {
    expect(movePin(["a", "b", "c"], "c", 0)).toEqual(["c", "a", "b"]);
    expect(movePin(["a", "b", "c"], "a", 9)).toEqual(["b", "c", "a"]);
    expect(movePin(["a", "b"], "z", 0)).toEqual(["a", "b"]);
  });
  it("reads what was saved, whatever it is", () => {
    expect(pinsOf(["a", "a", "", 3, "b"])).toEqual(["a", "b"]);
    expect(pinsOf({ a: 1 })).toEqual([]);
    expect(pinsOf(null)).toEqual([]);
  });
  it("shows the pinned notes in their order and skips one that was deleted", () => {
    expect(inPinOrder(["c", "gone", "a"], [note("a"), note("c")]).map((n) => n.id)).toEqual(["c", "a"]);
  });
});
