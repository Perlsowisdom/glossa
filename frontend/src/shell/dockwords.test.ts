import { describe, expect, it } from "vitest";
import { dockFailText, onTopLabel, otherSide, parseSide, pickerNotes, sideLabel, swapLabel, untitled } from "./dockwords";

describe("dock words", () => {
  it("knows the sides", () => {
    expect(parseSide("left")).toBe("left");
    expect(parseSide("right")).toBe("right");
    expect(parseSide("top")).toBeNull();
    expect(parseSide(undefined)).toBeNull();
    expect(otherSide("left")).toBe("right");
    expect(otherSide("right")).toBe("left");
    expect(sideLabel("left")).toBe("Left edge");
    expect(swapLabel("left")).toBe("Move to the right edge");
    expect(onTopLabel(true)).toBe("Keep on top (on)");
  });

  it("names an untitled note", () => {
    expect(untitled({ title: "  " })).toBe("Untitled");
    expect(untitled({ title: "Prologue" })).toBe("Prologue");
  });

  it("puts the open note first, then the newest, each once", () => {
    const recent = [
      { id: "a", title: "A", updated_at: 1 },
      { id: "b", title: "B", updated_at: 3 },
      { id: "c", title: "C", updated_at: 2 },
    ];
    expect(pickerNotes(recent, null).map((n) => n.id)).toEqual(["b", "c", "a"]);
    expect(pickerNotes(recent, { id: "c", title: "C" }).map((n) => n.id)).toEqual(["c", "b", "a"]);
    expect(pickerNotes(recent, { id: "z", title: "Z" }).map((n) => n.id)).toEqual(["z", "b", "c", "a"]);
    expect(pickerNotes(recent, null, 2).map((n) => n.id)).toEqual(["b", "c"]);
  });

  it("says in one line what failed", () => {
    expect(dockFailText(new Error("could not move the window: denied"))).toBe("Could not dock the window: could not move the window: denied.");
    expect(dockFailText("the screen has no room to dock to.")).toBe("Could not dock the window: the screen has no room to dock to.");
    expect(dockFailText(undefined)).toBe("Could not dock the window.");
    expect(dockFailText(null, true)).toBe("Could not go back to the full window.");
  });
});
