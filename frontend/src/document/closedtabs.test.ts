import { describe, expect, it } from "vitest";
import { MAX_CLOSED, closedBetween, remember, reopen } from "./closedtabs";
import { Grid, TabSpec, activeTab, applyPreset, closePane, closeTab, dropTab, emptyGrid, findPane, openTab, panes } from "./grid";

const note = (n: number): TabSpec => ({ kind: "note", target: `n${n}`, title: `Note ${n}` });

function withTabs(count: number): Grid {
  let g = emptyGrid("John 1");
  for (let i = 1; i <= count; i++) g = openTab(g, note(i));
  return g;
}
const idOf = (g: Grid, title: string) => panes(g).flatMap((p) => p.tabs).find((t) => t.title === title)!.id;
const titles = (g: Grid) => panes(g).map((p) => p.tabs.map((t) => t.title));

describe("closed tabs", () => {
  it("closing a tab is noticed with its pane and place, a moved tab is not", () => {
    const g = withTabs(3);
    const gone = closedBetween(g, closeTab(g, idOf(g, "Note 2")));
    expect(gone).toHaveLength(1);
    expect(gone[0]).toMatchObject({ index: 1, spec: { kind: "note", target: "n2" } });
    expect(gone[0].spec).not.toHaveProperty("id");
    const split = applyPreset(g, 2, 1, () => ({ kind: "bible" }));
    expect(closedBetween(g, split)).toHaveLength(0);
    const moved = dropTab(g, idOf(g, "Note 3"), panes(g)[0].id, "right")!;
    expect(closedBetween(g, moved)).toHaveLength(0);
  });

  it("the place a book opens at once is not kept", () => {
    let g = emptyGrid("John 1");
    g = openTab(g, { kind: "book", itemId: "b1", title: "Book", section: 4, locator: { x: 1 }, anchor: "p9", offset: 3 });
    const gone = closedBetween(g, closeTab(g, idOf(g, "Book")))[0];
    expect(gone.spec).toMatchObject({ itemId: "b1", section: 4 });
    expect(gone.spec.locator).toBeUndefined();
    expect(gone.spec.anchor).toBeUndefined();
  });

  it("closing a pane lists every tab it held, in strip order", () => {
    const g = applyPreset(withTabs(2), 2, 1, () => ({ kind: "bible" }));
    const first = panes(g)[0];
    const gone = closedBetween(g, closePane(g, first.id));
    expect(gone.map((c) => c.index)).toEqual(first.tabs.map((_, i) => i));
  });

  it("keeps the last 20, forgetting the oldest", () => {
    let list = remember([], []);
    for (let i = 0; i < MAX_CLOSED + 5; i++) list = remember(list, [{ spec: note(i), paneId: "p1", index: 0 }]);
    expect(list).toHaveLength(MAX_CLOSED);
    expect(list[0].spec.target).toBe("n5");
    expect(list[MAX_CLOSED - 1].spec.target).toBe(`n${MAX_CLOSED + 4}`);
  });

  it("reopens the last one in its pane at its place, then the one before it", () => {
    let g = withTabs(3);
    let list = remember([], closedBetween(g, closeTab(g, idOf(g, "Note 1"))));
    g = closeTab(g, idOf(g, "Note 1"));
    const g2 = closeTab(g, idOf(g, "Note 2"));
    list = remember(list, closedBetween(g, g2));
    const back = reopen(g2, list)!;
    expect(titles(back.grid)).toEqual([["Note 2", "Note 3"]]);
    expect(activeTab(back.grid.root as never)?.title).toBe("Note 2");
    const back2 = reopen(back.grid, back.list)!;
    expect(titles(back2.grid)).toEqual([["Note 1", "Note 2", "Note 3"]]);
    expect(back2.list).toHaveLength(0);
    expect(reopen(back2.grid, back2.list)).toBeNull();
  });

  it("goes to the pane it was closed from, even when another pane is selected", () => {
    const g = applyPreset(withTabs(3), 2, 1, () => ({ kind: "bible" }));
    const [left, right] = panes(g);
    const target = left.tabs[0];
    const closed = closeTab(g, target.id);
    const list = remember([], closedBetween(g, closed));
    const back = reopen({ ...closed, selected: right.id }, list)!;
    expect(findPane(back.grid, left.id)!.pane.tabs.map((t) => t.target)).toEqual([target.target, left.tabs[1].target]);
    expect(back.grid.selected).toBe(left.id);
  });

  it("uses the selected pane when the old pane is gone, and makes one when none is left", () => {
    const g = applyPreset(withTabs(1), 2, 1, () => ({ kind: "bible" }));
    const [left, right] = panes(g);
    const closed = closePane(g, left.id);
    const list = remember([], closedBetween(g, closed));
    expect(findPane(closed, left.id)).toBeNull();
    const back = reopen(closed, list)!;
    expect(panes(back.grid)).toHaveLength(1);
    expect(back.grid.selected).toBe(right.id);
    const none = closeTab(closeTab(emptyGrid("John 1"), "x"), "y");
    const only = openTab(none, note(9));
    const empty = closeTab(only, idOf(only, "Note 9"));
    expect(panes(empty)).toHaveLength(0);
    const again = reopen(empty, remember([], closedBetween(only, empty)))!;
    expect(panes(again.grid)[0].tabs[0].target).toBe("n9");
  });
});
