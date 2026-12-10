import { describe, expect, it } from "vitest";
import {
  RAIL_PLACES, focusing, isView, modeOfRoute, normalizeReading, normalizeRail, normalizeTools, placeForKey, placeOf, readingRoute, stepSize, viewKey,
} from "./shellwords";

describe("rail preferences", () => {
  it("keeps valid values and drops the rest", () => {
    expect(normalizeRail({ width: "expanded", autoHide: true, hidden: ["work", "reader", "x", "search"], gridOnRail: false }))
      .toEqual({ width: "expanded", autoHide: true, hidden: ["search", "work"], gridOnRail: false });
  });
});

describe("right sidebar tools", () => {
  it("keeps the saved order, drops unknown and repeated tools, adds new ones", () => {
    const t = normalizeTools([{ id: "word", shown: false }, { id: "nope" }, { id: "chat" }, { id: "word" }]);
    expect(t).toEqual([
      { id: "word", shown: false }, { id: "compare", shown: true }, { id: "chat", shown: true }, { id: "related", shown: true },
      { id: "notes", shown: true }, { id: "highlights", shown: true },
    ]);
  });
});

describe("reading preferences", () => {
  it("steps text sizes", () => {
    expect(stepSize(100, 1)).toBe(115);
    expect(stepSize(85, -1)).toBe(85);
    expect(stepSize(150, 1)).toBe(150);
    expect(stepSize(99, 1)).toBe(115);
  });
});


describe("Focus", () => {
  it("is Read mode on a note or sermon only; books and Bibles keep Read, and Study mode never focuses", () => {
    expect(focusing("read", "note")).toBe(true);
    expect(focusing("read", "sermon")).toBe(true);
    for (const kind of ["bible", "book", "commentary", "list", "library", "work", undefined]) expect(focusing("read", kind)).toBe(false);
    expect(focusing("study", "note")).toBe(false);
  });
});

describe("Reader and Study places", () => {
  it("are two rail places with their own Alt shortcuts, side by side", () => {
    expect(RAIL_PLACES).toEqual(["search", "library", "reader", "study", "work"]);
    expect(placeForKey("3")).toBe("reader");
    expect(placeForKey("4")).toBe("study");
    expect(placeForKey("5")).toBe("work");
    expect(placeForKey("6")).toBeNull();
  });
  it("study is a route of its own, in its own place", () => {
    expect(isView("study")).toBe(true);
    expect(placeOf("study").id).toBe("study");
    expect(placeOf("reader").id).toBe("reader");
  });
  it("a route that only says reader goes to the view used last; study and a named Reader keep theirs", () => {
    expect(readingRoute("reader", "study")).toBe("study");
    expect(readingRoute("reader", "read")).toBe("reader");
    expect(readingRoute("study", "read")).toBe("study");
    expect(readingRoute("library", "study")).toBe("library");
  });
  it("shows the mode of the route, and both routes share one mounted view", () => {
    expect(modeOfRoute("study")).toBe("study");
    expect(modeOfRoute("reader")).toBe("read");
    expect(modeOfRoute("notes")).toBeNull();
    expect(viewKey("study")).toBe(viewKey("reader"));
    expect(viewKey("notes")).toBe("notes");
  });
  it("layout saved before the split still says which one it was in", () => {
    expect(normalizeReading({ mode: "study" }).mode).toBe("study");
    expect(normalizeReading({ mode: "read" }).mode).toBe("read");
    expect(normalizeReading({}).mode).toBe("read");
    expect(normalizeReading({ mode: "bogus" }).mode).toBe("read");
    // a saved rail from before has no Study entry and never hid it
    expect(normalizeRail({ hidden: ["study", "reader"] }).hidden).toEqual([]);
  });
});
