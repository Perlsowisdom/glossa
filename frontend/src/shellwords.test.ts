import { describe, expect, it } from "vitest";
import { normalizeRail, normalizeTools, stepSize } from "./shellwords";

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

