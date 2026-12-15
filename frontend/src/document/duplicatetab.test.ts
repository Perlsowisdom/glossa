import { describe, expect, it } from "vitest";
import { duplicateBlock, duplicateSpec, duplicateTab } from "./duplicatetab";
import { TabSpec, emptyGrid, findPane, openTab, panes, updateTab } from "./grid";

const note = (n: number): TabSpec => ({ kind: "note", target: `n${n}`, title: `Note ${n}` });

describe("duplicate tab", () => {
  it("copies the saved state next to the tab, makes it current and gives it a new id", () => {
    let g = emptyGrid("John 1");
    g = openTab(g, { kind: "bible", modules: ["KJV", "ESV"], interlinear: true, title: "John 3" });
    g = openTab(g, note(2));
    const first = panes(g)[0].tabs[0];
    const n = duplicateTab(g, first.id)!;
    const tabs = panes(n)[0].tabs;
    expect(tabs.map((t) => t.title)).toEqual(["John 3", "John 3", "Note 2"]);
    expect(tabs[1]).toMatchObject({ kind: "bible", modules: ["KJV", "ESV"], interlinear: true });
    expect(tabs[1].id).not.toBe(first.id);
    expect(panes(n)[0].active).toBe(tabs[1].id);
    expect(panes(g)[0].tabs).toHaveLength(2); // the grid it was given is untouched
  });

  it("keeps the book's place but not the place it opens at once", () => {
    let g = emptyGrid("John 1");
    g = openTab(g, { kind: "book", itemId: "b1", fileId: "f", section: 4, para: 7, locator: { x: 1 }, anchor: "p9", offset: 3 });
    const tab = panes(g)[0].tabs[0];
    expect(duplicateSpec(tab)).toEqual({ kind: "book", itemId: "b1", fileId: "f", section: 4, para: 7 });
    const copy = panes(duplicateTab(g, tab.id)!)[0].tabs[1];
    expect(copy).toMatchObject({ section: 4, para: 7 });
    expect(copy).not.toHaveProperty("anchor");
  });

  it("the copy is independent: changing one leaves the other", () => {
    let g = emptyGrid("John 1");
    g = openTab(g, { kind: "book", itemId: "b1", section: 4, modules: ["a"] });
    const id = panes(g)[0].tabs[0].id;
    let n = duplicateTab(g, id)!;
    const [a, b] = panes(n)[0].tabs;
    n = updateTab(n, b.id, { section: 9 });
    expect(panes(n)[0].tabs[0].section).toBe(4);
    expect(panes(n)[0].tabs[1].section).toBe(9);
    expect(duplicateSpec(a).modules).not.toBe(a.modules);
  });

  it("goes into the tab's own pane, not the selected one", () => {
    let g = emptyGrid("John 1");
    g = openTab(g, note(1));
    const paneId = panes(g)[0].id;
    g = { ...g, selected: "elsewhere" };
    const n = duplicateTab(g, panes(g)[0].tabs[0].id)!;
    expect(findPane(n, paneId)!.pane.tabs).toHaveLength(2);
  });

  it("refuses a New tab page and a missing tab, with a reason", () => {
    let g = emptyGrid("John 1");
    g = openTab(g, { kind: "new" });
    const tab = panes(g)[0].tabs[0];
    expect(duplicateBlock(tab)).toMatch(/nothing to copy/);
    expect(duplicateTab(g, tab.id)).toBeNull();
    expect(duplicateTab(g, "nope")).toBeNull();
    expect(duplicateBlock(null)).not.toBe("");
    expect(duplicateBlock({ ...tab, kind: "note" })).toBe("");
  });
});
