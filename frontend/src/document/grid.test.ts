import { describe, expect, it } from "vitest";
import { Grid, GridNode, MAX_PANES, MAX_SIBLINGS, MIN_SIZE, Pane, TabSpec, activeTab, applyPreset, canDrop, closeTab, dropTab, emptyGrid, findPane, findTab, insertTab, openBookTab, openTab, paneRef, panes, resizeBetween, restore, selectTab, serialise, isSplit, keepPlaces, setLinked, setRef, updateTab } from "./grid";

const bible: TabSpec = { kind: "bible", modules: ["KJV"] };
const book = (n: number): TabSpec => ({ kind: "book", itemId: `b${n}`, title: `Book ${n}` });

// grid builds a grid from a list of columns, each a list of panes, each a list of tab titles (the
// layout an older save held, so it also tests opening those).
function grid(layout: string[][][]): Grid {
  const columns = layout.map((col) => ({ panes: col.map((pane) => ({ tabs: pane.map((title) => ({ kind: "book", title })) })) }));
  return restore({ columns, passage: "John 1" });
}

// columnsOf reads a grid made of columns back as the same list of columns of panes.
function columnsOf(g: Grid): { size: number; panes: { size: number; tabs: { title?: string; kind: string }[] }[] }[] {
  const r = g.root;
  if (!r) return [];
  const col = (n: GridNode) => (isSplit(n) ? { size: n.size, panes: n.kids as Pane[] } : { size: n.size, panes: [n] });
  return (isSplit(r) && r.dir === "h" ? r.kids.map(col) : [col(r)]).map((c) => ({ size: c.size, panes: c.panes }));
}

// titles shows a grid as the same nesting of tab titles.
function titles(g: Grid): string[][][] {
  return columnsOf(g).map((c) => c.panes.map((p) => p.tabs.map((t) => t.title ?? t.kind)));
}

function tabId(g: Grid, title: string): string {
  for (const p of panes(g)) for (const t of p.tabs) if (t.title === title) return t.id;
  throw new Error(`no tab ${title}`);
}

function paneOf(g: Grid, title: string): string {
  return findTab(g, tabId(g, title))!.pane.id;
}

describe("opening and closing", () => {

  it("opens a new tab in the selected pane and makes it current", () => {
    let g = grid([[["A"]], [["B"]]]);
    g = selectTab(g, tabId(g, "A"));
    g = openTab(g, book(9));
    expect(titles(g)).toEqual([[["A", "Book 9"]], [["B"]]]);
    expect(activeTab(findPane(g, g.selected)!.pane)?.title).toBe("Book 9");
  });

  it("shows a book already open in the pane instead of opening it again", () => {
    let g = grid([[["A"]]]);
    g = openBookTab(g, book(9));
    g = selectTab(g, tabId(g, "A"));
    g = openBookTab(g, book(9));
    expect(titles(g)).toEqual([[["A", "Book 9"]]]);
    expect(activeTab(findPane(g, g.selected)!.pane)?.title).toBe("Book 9");
    // A place in the book opens it there, in a tab of its own.
    g = openBookTab(g, { ...book(9), section: 2 });
    expect(titles(g)).toEqual([[["A", "Book 9", "Book 9"]]]);
  });

  it("closes the pane with its last tab, and the column with its last pane", () => {
    let g = grid([[["A"], ["B"]], [["C"]]]);
    g = closeTab(g, tabId(g, "B"));
    expect(titles(g)).toEqual([[["A"]], [["C"]]]);
    g = closeTab(g, tabId(g, "C"));
    expect(titles(g)).toEqual([[["A"]]]);
    expect(columnsOf(g)[0].size).toBeCloseTo(1);
    g = closeTab(g, tabId(g, "A"));
    expect(g.root).toBeNull();
    expect(g.selected).toBe("");
  });

});

describe("drop rules", () => {
  it("moves a tab into another pane's middle", () => {
    const g = grid([[["A", "B"]], [["C"]]]);
    const n = dropTab(g, tabId(g, "B"), paneOf(g, "C"), "center")!;
    expect(titles(n)).toEqual([[["A"]], [["C", "B"]]]);
    expect(activeTab(findPane(n, n.selected)!.pane)?.title).toBe("B");
  });

  it("splits into a new column on the left or right edge", () => {
    const g = grid([[["A", "B"]]]);
    expect(titles(dropTab(g, tabId(g, "B"), paneOf(g, "A"), "right")!)).toEqual([[["A"]], [["B"]]]);
    expect(titles(dropTab(g, tabId(g, "B"), paneOf(g, "A"), "left")!)).toEqual([[["B"]], [["A"]]]);
  });

  it("refuses a fourth pane in a row or a column", () => {
    const wide = grid([[["A", "D"]], [["B"]], [["C"]]]);
    expect(columnsOf(wide)).toHaveLength(MAX_SIBLINGS);
    expect(dropTab(wide, tabId(wide, "D"), paneOf(wide, "B"), "right")).toBeNull();
    expect(canDrop(wide, tabId(wide, "D"), paneOf(wide, "B"), "left")).toBe(false);
    expect(canDrop(wide, tabId(wide, "D"), paneOf(wide, "B"), "bottom")).toBe(true);
    const tall = grid([[["A", "D"], ["B"], ["C"]]]);
    expect(dropTab(tall, tabId(tall, "D"), paneOf(tall, "B"), "top")).toBeNull();
  });

  it("allows at most 9 panes", () => {
    const full = applyPreset(emptyGrid(), 3, 3, () => bible);
    expect(panes(full)).toHaveLength(MAX_PANES);
    const first = panes(full)[0];
    expect(insertTab(full, { kind: "library" }, first.id, "right")).toBeNull();
    expect(insertTab(full, { kind: "library" }, first.id, "center")).not.toBeNull();
  });

  it("closing a pane collapses a split left with one child", () => {
    let g = grid([[["A", "B"], ["W"]]]);
    g = dropTab(g, tabId(g, "B"), paneOf(g, "A"), "right")!;
    g = closeTab(g, tabId(g, "B"));
    expect(titles(g)).toEqual([[["A"], ["W"]]]);
    g = closeTab(g, tabId(g, "W"));
    expect(g.root).toBe(panes(g)[0]);
    expect(g.root!.size).toBe(1);
  });

});

describe("linking", () => {
  it("moves every linked pane to the passage, and leaves unlinked ones", () => {
    let g = grid([[["A"]], [["B"]], [["C"]]]);
    g = setLinked(g, paneOf(g, "C"), false);
    g = setRef(g, paneOf(g, "A"), "Rom 8");
    const ref = (t: string) => paneRef(g, findPane(g, paneOf(g, t))!.pane);
    expect([ref("A"), ref("B"), ref("C")]).toEqual(["Rom 8", "Rom 8", "John 1"]);
    g = setRef(g, paneOf(g, "C"), "Ps 23");
    expect([ref("A"), ref("C")]).toEqual(["Rom 8", "Ps 23"]);
  });

});

describe("presets", () => {
  const def = (): TabSpec => ({ kind: "bible", title: "default" });

  it("merges extra panes into the last one", () => {
    const g = grid([[["A"], ["B"]], [["C"], ["D"]], [["E"]]]);
    expect(titles(applyPreset(g, 1, 2, def))).toEqual([[["A"], ["B", "C", "D", "E"]]]);
    expect(titles(applyPreset(g, 1, 1, def))).toEqual([[["A", "B", "C", "D", "E"]]]);
  });

});

describe("resizing", () => {
  it("moves space between neighbours, keeping a minimum", () => {
    expect(resizeBetween([0.5, 0.5], 0, 0.1)).toEqual([0.6, 0.4]);
    const [a, b] = resizeBetween([0.5, 0.5], 0, 0.9);
    expect(b).toBeCloseTo(MIN_SIZE);
    expect(a + b).toBeCloseTo(1);
    expect(resizeBetween([0.5, 0.5], 1, 0.1)).toEqual([0.5, 0.5]);
  });

});

describe("saving", () => {
  it("restores what it saved", () => {
    let g = grid([[["A", "B"], ["C"]], [["D"]]]);
    g = setLinked(g, paneOf(g, "D"), false);
    g = updateTab(g, tabId(g, "A"), { section: 4 });
    g = selectTab(g, tabId(g, "C"));
    const back = restore(serialise(g));
    expect(back).toEqual(g);
    // New ids after a restore do not clash with old ones.
    const more = openTab(back, bible);
    const ids = panes(more).flatMap((p) => [p.id, ...p.tabs.map((t) => t.id)]);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it("keeps the original text chosen for interlinear, only with interlinear on", () => {
    const g = openTab(emptyGrid(), { kind: "bible", modules: ["kjvs"], interlinear: true, iloriginal: { ot: "mwlc", nt: "msbl" } });
    const t = panes(restore(serialise(g)))[0].tabs[0];
    expect(t.iloriginal).toEqual({ ot: "mwlc", nt: "msbl" });
    const off = openTab(emptyGrid(), { kind: "bible", modules: ["kjvs"], iloriginal: { nt: "msbl" } });
    expect(panes(restore(serialise(off)))[0].tabs[0].iloriginal).toBeUndefined();
    const junk = restore({ columns: [{ panes: [{ tabs: [{ kind: "bible", id: "x", interlinear: true, iloriginal: { ot: 4, nt: "" } }] }] }] });
    expect(panes(junk)[0].tabs[0].iloriginal).toBeUndefined();
  });

  it("survives damaged saves", () => {
    expect(restore("{not json").root).toBeNull();
    expect(restore(null).root).toBeNull();
    expect(restore({ columns: [{ panes: [{ tabs: [{ kind: "virus" }] }] }] }).root).toBeNull();
    expect(restore({ root: { kids: [{ kids: [] }] } }).root).toBeNull();
    const g = restore({ columns: [{ panes: [{ tabs: [{ kind: "bible", id: "x" }, { kind: "book", id: "x" }], active: "zzz", size: -3 }] }] });
    const p = panes(g)[0];
    expect(p.tabs.map((t) => t.kind)).toEqual(["bible", "book"]);
    expect(new Set(p.tabs.map((t) => t.id)).size).toBe(2);
    expect(p.active).toBe(p.tabs[0].id);
    expect(p.size).toBe(1);
    expect(g.selected).toBe(p.id);
  });

  it("applies the limits to a saved tree, and is not fooled by deep nesting", () => {
    const leaf = (n: number) => ({ tabs: [{ kind: "book", title: `x${n}` }] });
    const g = restore({ root: { kids: [leaf(1), leaf(2), leaf(3), leaf(4)], dir: "h" } });
    expect(panes(g)).toHaveLength(3);
    expect(panes(g)[2].tabs).toHaveLength(2);
    let deep: unknown = leaf(0);
    for (let i = 0; i < 50; i++) deep = { dir: i % 2 ? "h" : "v", kids: [deep, leaf(i)] };
    expect(() => restore({ root: deep })).not.toThrow();
    expect(panes(restore({ root: deep })).length).toBeLessThanOrEqual(MAX_PANES);
  });
});

describe("a phone's tabs", () => {
  it("each keep their own passage, also when the grid is saved and opened again", () => {
    let g = openTab({ ...emptyGrid("John 3") }, bible);
    const john = panes(g)[0].tabs[0].id;
    g = keepPlaces(g, openTab(g, bible));
    const romans = panes(g)[0].tabs[1].id;
    g = setRef(g, g.selected, "Romans 8");
    g = keepPlaces(g, selectTab(g, john));
    expect(g.passage).toBe("John 3");
    g = restore(serialise(g));
    g = keepPlaces(g, selectTab(g, romans));
    expect(g.passage).toBe("Romans 8");
    // Closing the tab shown goes back to the other one's place.
    g = keepPlaces(g, closeTab(g, romans));
    expect(g.passage).toBe("John 3");
  });
  it("go to a passage that was asked for with the change of tab", () => {
    let g = openTab({ ...emptyGrid("John 3") }, bible);
    const john = panes(g)[0].tabs[0].id;
    g = keepPlaces(g, openTab(g, book(1)));
    g = keepPlaces(g, selectTab(setRef(g, g.selected, "Acts 2"), john));
    expect(g.passage).toBe("Acts 2");
  });
});
