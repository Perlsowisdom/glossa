import { describe, expect, it } from "vitest";
import { NEW_TAB_GROUPS, newTabItems, stepLink } from "./newtabwords";
import { TAB_KINDS, emptyGrid, openTab, restore } from "./grid";

describe("the New tab list", () => {
  it("has the + menu's five choices in order, each with an icon and a tab to open", () => {
    expect(newTabItems().map((i) => i.label)).toEqual(["Bible", "Book from your library…", "Library browser", "Documents browser", "New note"]);
    expect(newTabItems().map((i) => i.spec.kind)).toEqual(["bible", "book", "library", "work", "note"]);
    for (const i of newTabItems()) expect(i.icon).not.toBe("");
    expect(new Set(newTabItems().map((i) => i.id)).size).toBe(newTabItems().length);
    expect(NEW_TAB_GROUPS.every((g) => g.head && g.items.length)).toBe(true);
  });

  it("never offers the New tab page itself", () => {
    expect(newTabItems().some((i) => i.spec.kind === "new")).toBe(false);
  });

  it("a New tab page is a tab kind that survives a save and restore", () => {
    expect(TAB_KINDS).toContain("new");
    const g = openTab(emptyGrid("John 1"), { kind: "new" });
    const back = restore(JSON.parse(JSON.stringify(g)));
    expect(back.root && "tabs" in back.root ? back.root.tabs.map((t) => t.kind) : []).toEqual(["new"]);
  });
});

describe("arrow keys on the links", () => {
  it("move one link, stop at the ends, jump with Home and End", () => {
    expect(stepLink("ArrowDown", 0, 5)).toBe(1);
    expect(stepLink("ArrowRight", 4, 5)).toBe(4);
    expect(stepLink("ArrowUp", 0, 5)).toBe(0);
    expect(stepLink("ArrowLeft", 3, 5)).toBe(2);
    expect(stepLink("Home", 3, 5)).toBe(0);
    expect(stepLink("End", 1, 5)).toBe(4);
    expect(stepLink("a", 1, 5)).toBeNull();
    expect(stepLink("ArrowDown", 0, 0)).toBeNull();
  });
});
