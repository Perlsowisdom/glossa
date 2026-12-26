// The study grid: up to 3 columns of up to 3 panes, each pane with its own tabs, + for a new tab,
// a place box, a link button and a ⋯ menu. Tabs are dragged between panes (or onto an edge, to
// split one), and rows from the Library browser, Documents and the sidebar's Related cards drag in
// too. The layout model is document/grid.ts; this file only draws it and turns gestures into
// changes. Only the current tab of each visible pane is mounted, so hidden PDFs are not kept drawn.
// Read mode draws the selected pane alone.

import { Ref, run } from "../api";
import { segmented, segmentedValue } from "../controls";
import { button, clear, h } from "../dom";
import { MODES } from "../ilwords";
import { icon } from "../icons";
import { closePopover, openPopover, reanchorPopover, togglePopover } from "../popover";
import { passageLabel, splitBibleTitle, versionLabel } from "../bibletabwords";
import { loadPref, navigate, onPassage, savePref, setPassage, state } from "../state";
import {
  Grid, MAX_PANES, MoveTarget, GridNode, PRESET_COLUMNS, PRESET_ROWS, MAX_SIBLINGS, Split, isSplit, Pane, Tab, TabSpec, Zone, activeTab, applyPreset, closePane, closeTab, dropTab,
  equalise, findPane, keepPlaces, findSplit, findTab, insertTab, moveTab, openBookTab, openTab, paneRef, panes, resizeSplit, restore,
  selectPane, selectTab, setLinked, setRef, shape, updateTab,
} from "./grid";
import { DRAG_TYPE, dragging, setDragging } from "./drag";
import { duplicateBlock, duplicateTab } from "./duplicatetab";
import { ClosedTab, closedBetween, remember, reopen } from "./closedtabs";
import { setSelectedTab, setSelectedView, setTabList } from "../gridhook";
import { mountDoc } from "./mount";
import { newTabItems } from "./newtabwords";
import { popMenuAt } from "./contextmenu";
import { CtxItem, editable, otherSide, paneMenuItems, tabMenuItems } from "./tabmenuwords";
import { DocHost, DocView, followsPassage, tabLabel } from "./view";
import { paneMenu as paneMenuGroups } from "../docwords";
import { speechControls, watchSelected } from "../readaloud";
import { flash } from "../listpicker";
import { onPhone } from "../phone";

const GRID_KEY = "glossa.grid";
const STEP = 0.05;

// zoneAt picks where a drop lands from the pointer's place in the pane: near an edge splits it,
// the middle (or the tab strip) moves the tab into it.
export function zoneAt(x: number, y: number, w: number, h: number, overBar: boolean): Zone {
  if (overBar) return "center";
  const fx = x / w;
  const fy = y / h;
  const edges: [Zone, number][] = [["left", fx], ["right", 1 - fx], ["top", fy], ["bottom", 1 - fy]];
  const [zone, d] = edges.reduce((a, b) => (b[1] < a[1] ? b : a));
  return d < 0.25 ? zone : "center";
}

interface PaneUI {
  el: HTMLElement;
  tabs: HTMLElement;
  place: HTMLElement;
  tools: HTMLElement;
  link: HTMLButtonElement;
  contents: HTMLButtonElement;
  more: HTMLButtonElement;
  speak: HTMLElement;
  end: HTMLElement; // Study: the pane's Read aloud and pane menu, at the end of its tab bar
  body: HTMLElement;
  preview: HTMLElement;
}

interface Mounted {
  view: DocView;
  paneId: string;
}

export interface StudyGridOptions {
  mode(): "read" | "study";
  defaultTab(): TabSpec;
  // Read mode's slot for the selected pane's reader controls (place, version, contents, ⋯). Study has no top bar: the tabs
  // choose the passage and the Bible, and the rail has the rest, so the slot stays empty there.
  controls: HTMLElement;
}

export function studyGrid(o: StudyGridOptions) {
  let g: Grid = restore(loadPref(GRID_KEY, null));
  if (!g.passage) g = { ...g, passage: state.ref || loadPref("glossa.ref", "John 1") };
  if (panes(g).length === 0) g = openTab(g, o.defaultTab());

  const el = h("div", { class: "study-grid", role: "region", "aria-label": "Study grid" });
  const uis = new Map<string, PaneUI>();
  const splitEls = new Map<string, HTMLElement>(); // a split's element is kept, so redraws do not reset panes' scroll
  const mounted = new Map<string, Mounted>();
  let syncing = false;
  let closed: ClosedTab[] = []; // the last tabs closed, newest last (closedtabs.ts)
  let rendering = false;
  let again = false;

  // setGrid saves a change and redraws. A change made while drawing (a view naming its tab as it
  // mounts) is drawn straight after.
  function setGrid(n: Grid | null) {
    if (!n || n === g) return;
    if (onPhone()) n = keepPlaces(g, n);
    // Every way a tab goes away (its ×, Delete, a middle click, closing the pane) passes here, so Ctrl+Shift+T knows them all.
    closed = remember(closed, closedBetween(g, n));
    g = n;
    savePref(GRID_KEY, g);
    render();
  }

  function render() {
    if (rendering) {
      again = true;
      return;
    }
    rendering = true;
    try {
      do {
        again = false;
        draw();
      } while (again);
    } finally {
      rendering = false;
    }
  }

  // select highlights a pane without redrawing, so a click that selects it still lands.
  function select(paneId: string) {
    const n = selectPane(g, paneId);
    if (n === g) return;
    g = n;
    savePref(GRID_KEY, g);
    for (const [id, ui] of uis) ui.el.classList.toggle("selected", id === paneId);
    syncControls();
    syncPassage();
    document.dispatchEvent(new Event("glossa:pane-changed"));
  }

  // Hosts ----------------------------------------------------------------------------------------------

  function hostFor(tabId: string, initial: Tab): DocHost {
    return {
      tab: () => findTab(g, tabId)?.tab ?? initial,
      ref: () => {
        const f = findTab(g, tabId);
        return f ? paneRef(g, f.pane) : g.passage;
      },
      go: (ref) => {
        const f = findTab(g, tabId);
        if (f) setGrid(setRef(g, f.pane.id, ref));
      },
      update: (patch) => setGrid(updateTab(g, tabId, patch)),
      replace: (spec) => {
        const m = mounted.get(tabId);
        if (m) { mounted.delete(tabId); queueMicrotask(() => m.view.destroy()); }
        setGrid(updateTab(g, tabId, { modules: undefined, itemId: undefined, fileId: undefined, section: undefined, para: undefined, ...spec }));
      },
      open: (spec) => {
        const f = findTab(g, tabId);
        setGrid(openTab(g, spec, f?.pane.id));
      },
      close: () => { setGrid(closeTab(g, tabId)); focusSelected(); },
      mode: o.mode,
    };
  }

  // Drawing --------------------------------------------------------------------------------------------

  function setChildren(parent: Element, kids: Node[]) {
    const now = [...parent.childNodes];
    if (now.length === kids.length && now.every((n, i) => n === kids[i])) return;
    parent.replaceChildren(...kids);
  }

  // Taking a pane out of the page and putting it back (Reader to Study and back) resets how far its book is scrolled. So the
  // scroll of everything inside is noted when leaving a view and put back on returning to it: each view keeps its place.
  const scrolled = new WeakMap<Element, { read?: number; study?: number }>();
  let drawn: "read" | "study" | null = null;
  function noteScroll(m: "read" | "study") {
    for (const e of el.querySelectorAll<HTMLElement>("*")) {
      if (e.scrollTop > 0 || scrolled.has(e)) scrolled.set(e, { ...scrolled.get(e), [m]: e.scrollTop });
    }
  }
  function restoreScroll(m: "read" | "study") {
    const put = () => {
      for (const e of el.querySelectorAll<HTMLElement>("*")) {
        const top = scrolled.get(e)?.[m];
        if (top !== undefined && e.scrollTop !== top) e.scrollTop = top;
      }
    };
    put();
    requestAnimationFrame(put);
  }

  function draw() {
    const read = o.mode() === "read";
    const now = read ? "read" : "study";
    const switching = drawn !== null && drawn !== now;
    if (switching) noteScroll(drawn!);
    drawn = now;
    el.dataset.mode = now;
    const sel = findPane(g, g.selected)?.pane ?? panes(g)[0];
    if (!sel) {
      for (const [id, m] of mounted) { m.view.destroy(); mounted.delete(id); }
      clear(el, h("div", { class: "grid-empty" },
        h("p", {}, "Nothing is open."),
        h("div", { class: "row wrap" },
          button("Open a Bible", () => setGrid(openTab(g, { kind: "bible" })), { class: "primary" }),
          button("Open the Library browser", () => setGrid(openTab(g, { kind: "library" }))))));
      return;
    }
    // Which tabs are on screen: each pane's current tab, or in Read mode the selected pane's only.
    const visible = new Map<string, Pane>();
    for (const p of read ? [sel] : panes(g)) visible.set(activeTab(p)!.id, p);
    for (const [id, m] of mounted) {
      const p = visible.get(id);
      if (!p || p.id !== m.paneId) {
        m.view.destroy();
        mounted.delete(id);
      }
    }
    for (const [id] of uis) if (!findPane(g, id)) uis.delete(id);

    // The grid is a tree: a split lays its children out side by side or one above the other.
    const used = new Set<string>();
    const nodeEl = (n: GridNode): HTMLElement => {
      if (!isSplit(n)) return drawPane(n, sel.id === n.id);
      used.add(n.id);
      let se = splitEls.get(n.id);
      if (!se) {
        se = h("div", { class: "grid-split" });
        splitEls.set(n.id, se);
      }
      se.dataset.dir = n.dir;
      se.style.flexGrow = String(n.size);
      const kids: HTMLElement[] = [];
      n.kids.forEach((k, i) => {
        if (i > 0) kids.push(gutter(n, i - 1));
        kids.push(nodeEl(k));
      });
      setChildren(se, kids);
      return se;
    };
    // A pane's size is its share of a split (0.5 for half). Alone in Read mode it must fill the
    // window: a lone flex item with flex-grow below 1 takes only that fraction of the free space.
    // The same goes for a lone pane left at the root of Study mode after the others are closed.
    const top = read ? drawPane(sel, true) : nodeEl(g.root!);
    top.style.flexGrow = "1";
    setChildren(el, [top]);
    for (const id of [...splitEls.keys()]) if (!used.has(id)) splitEls.delete(id);
    for (const m of mounted.values()) {
      const p = findPane(g, m.paneId)?.pane;
      if (p) m.view.refChanged?.(paneRef(g, p));
    }
    syncControls();
    syncPassage();
    if (switching) restoreScroll(now);
    document.dispatchEvent(new Event("glossa:pane-changed"));
  }

  // syncControls puts the reader controls where they go. Read mode: the selected pane's, in the top bar (a pane whose tab has
  // none, a note or a browser, leaves the slot empty and hidden). Study: no top bar; each pane's Read aloud and pane menu sit at
  // the end of its own tab bar.
  function hasControls(v: DocView | null | undefined): boolean {
    return !!(v?.placeBox || v?.menu?.contents || v?.tools || v?.speech);
  }
  function syncControls() {
    const study = o.mode() === "study";
    for (const [id, u] of uis) {
      const v = viewOf(id);
      u.speak.toggleAttribute("hidden", !v?.speech);
      setChildren(u.end, study && hasControls(v) ? [u.speak, u.more] : []);
    }
    const ui = uis.get(g.selected);
    const show = !study && !!ui && hasControls(selectedView());
    setChildren(o.controls, show && ui ? [ui.place, ui.tools, ui.speak, ui.contents, ui.more] : []);
    o.controls.hidden = !show;
  }

  function drawPane(p: Pane, selected: boolean): HTMLElement {
    let ui = uis.get(p.id);
    if (!ui) {
      ui = paneUI(p.id);
      uis.set(p.id, ui);
    }
    const tab = activeTab(p)!;
    ui.el.classList.toggle("selected", selected);
    ui.el.style.flexGrow = String(p.size);
    ui.el.setAttribute("aria-label", `Pane ${paneNumber(p.id)}: ${tabLabel(tab)}`);

    // The tabs are drawn again on every change; the keyboard stays on the one it was on.
    const f = document.activeElement as HTMLElement | null;
    const keep = f && ui.tabs.contains(f) ? (f.dataset.ver ? `[data-ver="${f.dataset.ver}"]` : f.dataset.pass ? `[data-pass="${f.dataset.pass}"]` : f.dataset.il ? `[data-il="${f.dataset.il}"]` : f.dataset.tab ? `[data-tab="${f.dataset.tab}"]` : "") : "";
    clear(ui.tabs, p.tabs.map((t) => tabButton(p, t)));
    if (keep) ui.tabs.querySelector<HTMLElement>(keep)?.focus();
    const strip = ui.tabs.parentElement!;
    const on = ui.tabs.querySelector<HTMLElement>(".grid-tab.on");
    // Keep the current tab in view when the strip is too narrow for all of them.
    if (on) requestAnimationFrame(() => {
      const a = on.offsetLeft - strip.offsetLeft;
      if (a < strip.scrollLeft || a + on.offsetWidth > strip.scrollLeft + strip.clientWidth) strip.scrollLeft = a - 8;
    });
    ui.link.setAttribute("aria-pressed", String(p.linked));
    ui.link.replaceChildren(icon(p.linked ? "link" : "unlink"));
    const linkText = p.linked ? "Linked: follows the shared passage. Press to keep its own." : "Not linked: keeps its own passage. Press to follow the shared one.";
    ui.link.title = linkText;
    ui.link.setAttribute("aria-label", p.linked ? "Linked to the other panes" : "Not linked to the other panes");

    let m = mounted.get(tab.id);
    if (!m) {
      m = { view: mountDoc(tab, hostFor(tab.id, tab)), paneId: p.id };
      mounted.set(tab.id, m);
    }
    setChildren(ui.body, [m.view.el]);
    setChildren(ui.place, m.view.placeBox ? [m.view.placeBox] : []);
    // Read mode draws no tabs, so a Bible's version control is in the top bar there.
    const inBar = o.mode() === "read" && tab.kind === "bible" ? splitBibleTitle(tabLabel(tab)) : null;
    const hadBar = ui.tools.contains(document.activeElement);
    const hadIl = hadBar && !!(document.activeElement as HTMLElement | null)?.classList.contains("grid-tab-il");
    if (inBar) ui.tools.replaceChildren(versionButton(p, tab, inBar.version, true, "bar"), interlinearButton(p, tab, "bar"));
    else {
      versionBtns.delete(`bar:${tab.id}`);
      setChildren(ui.tools, m.view.tools ? [m.view.tools] : []);
    }
    if (hadBar) ui.tools.querySelector<HTMLElement>(hadIl ? ".grid-tab-il" : ".grid-tab-ver")?.focus();
    ui.link.hidden = !followsPassage(tab) && !p.tabs.some(followsPassage);
    ui.contents.hidden = !m.view.menu?.contents;
    return ui.el;
  }

  function paneNumber(id: string): number {
    return panes(g).findIndex((p) => p.id === id) + 1;
  }

  // The version control of each Bible tab as last drawn, so an open list follows it when the tabs are drawn again.
  const versionBtns = new Map<string, HTMLElement>();

  // openVersions opens the shown Bible tab's list of Bibles (or its passage chooser) under its control.
  function openVersions(t: Tab, anchor: HTMLElement, which: "bibles" | "passage" = "bibles") {
    mounted.get(t.id)?.view.menu?.[which]?.(anchor);
  }

  // onlySwitches says whether a click on a button in a Bible tab was a way to that tab, not a use of the button:
  // it is the click that brought its pane to the front, or the rest of a double click that brought the tab there.
  let cameFrom = "";
  function onlySwitches(paneId: string, e: MouseEvent): boolean {
    return e.detail > 1 || (e.detail === 1 && cameFrom !== paneId);
  }

  // versionButton is the "ESV ▾" control. It lives in the Bible's tab, and in Read mode (which draws
  // no tabs) in the top bar. An open list follows it when it is drawn again.
  function versionButton(p: Pane, t: Tab, version: string, on: boolean, where: "tab" | "bar"): HTMLElement {
    const vb = h("button", { type: "button", class: `grid-tab-ver${where === "bar" ? " in-bar" : ""}`, "aria-haspopup": "dialog", "aria-expanded": "false",
      tabindex: on ? "0" : "-1", "aria-label": versionLabel(version), title: `${versionLabel(version)} (Alt+↓)`, draggable: where === "tab" ? "true" : null,
      "data-ver": where === "tab" ? t.id : null },
    h("span", { class: "grid-tab-ver-text" }, version), h("span", { class: "grid-tab-caret", "aria-hidden": "true" }, "▾"));
    vb.addEventListener("click", (e) => {
      e.stopPropagation();
      if (where === "tab" && onlySwitches(p.id, e)) return;
      openVersions(t, vb);
    });
    const key = `${where}:${t.id}`;
    const old = versionBtns.get(key);
    versionBtns.set(key, vb);
    if (old) reanchorPopover(old, vb);
    return vb;
  }

  // passageButton is the "Isaiah 64 ▾" control beside the version button: it opens the book and chapter chooser.
  function passageButton(p: Pane, t: Tab, passage: string, on: boolean): HTMLElement {
    const pb = h("button", { type: "button", class: "grid-tab-pass", "aria-haspopup": "dialog", "aria-expanded": "false", tabindex: on ? "0" : "-1",
      "aria-label": passageLabel(passage), title: `${passageLabel(passage)} (Alt+↑)`, draggable: "true", "data-pass": t.id },
    h("span", { class: "grid-tab-pass-text" }, passage), h("span", { class: "grid-tab-caret", "aria-hidden": "true" }, "▾"));
    pb.addEventListener("click", (e) => {
      e.stopPropagation();
      if (onlySwitches(p.id, e)) return;
      openVersions(t, pb, "passage");
    });
    const key = `pass:${t.id}`;
    const old = versionBtns.get(key);
    versionBtns.set(key, pb);
    if (old) reanchorPopover(old, pb);
    return pb;
  }

  // interlinearButton turns the original words (Hebrew or Greek, with English under each) on or off for a Bible tab. It is the
  // same in the tab and, in Read mode, in the top bar. Without the STEPBible text the Bible says what is missing and offers it.
  function interlinearButton(p: Pane, t: Tab, where: "tab" | "bar"): HTMLElement {
    const on = t.interlinear === true;
    const label = on ? "Turn off interlinear" : "Interlinear";
    const b = h("button", { type: "button", class: `icon-btn grid-tab-il${where === "bar" ? " in-bar" : ""}`, "aria-pressed": String(on), "aria-label": label,
      title: on ? "Interlinear: off, inline or pane (Alt+I)" : "Interlinear: the original words with the English, under each word or in a pane (Alt+I)", "aria-keyshortcuts": "Alt+I Alt+Shift+I", "data-il": t.id },
    icon("interlinear"));
    b.addEventListener("click", (e) => {
      e.stopPropagation();
      if (where === "tab" && onlySwitches(p.id, e)) return;
      const menu = mounted.get(t.id)?.view.menu;
      const modes = menu?.interlinearModes?.();
      // A Bible that can show interlinear offers the three ways; any other says what it needs (the Bible's own offer).
      if (!modes?.can) return menu?.interlinearButton?.();
      togglePopover(b, () => h("div", { class: "menu-list il-modes" }, MODES.map((m) => button(m.label, () => { closePopover(true); modes.set(m.mode); },
        { class: "menu-item il-mode", "data-mode": m.mode, role: "menuitemradio", "aria-checked": String(modes.mode === m.mode) }))), { label: "Interlinear", side: "below", menu: true });
    });
    return b;
  }

  function tabButton(p: Pane, t: Tab): HTMLElement {
    const on = t.id === p.active;
    const label = tabLabel(t);
    // Only the tab being shown has the version and passage buttons, so a click on any other tab just switches to it.
    const parts = on && t.kind === "bible" ? splitBibleTitle(label) : null;
    const hint = parts ? `${label}. Alt+↓ changes the Bible. Alt+↑ changes the passage.` : label;
    const b = h("button", { type: "button", role: "tab", class: "grid-tab-btn", "aria-selected": String(on), tabindex: on ? "0" : "-1",
      title: hint, "aria-label": label, draggable: "true", "data-tab": t.id }, h("span", { class: "grid-tab-label" }, parts ? "·" : label));
    const dragStart = (e: DragEvent) => {
      setDragging({ tabId: t.id });
      e.dataTransfer?.setData(DRAG_TYPE, t.id);
      e.dataTransfer?.setData("text/plain", label);
      if (e.dataTransfer) e.dataTransfer.effectAllowed = "move";
    };
    const keys = (e: KeyboardEvent) => {
      const i = p.tabs.findIndex((x) => x.id === t.id);
      const d = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
      if (d) {
        e.preventDefault();
        const nt = p.tabs[(i + d + p.tabs.length) % p.tabs.length];
        setGrid(selectTab(g, nt.id));
        uis.get(p.id)?.tabs.querySelector<HTMLElement>(`[data-tab="${nt.id}"]`)?.focus();
      } else if (e.key === "Delete") {
        e.preventDefault();
        setGrid(closeTab(g, t.id));
      } else if (parts && e.altKey && e.key === "ArrowDown") {
        e.preventDefault();
        openVersions(t, uis.get(p.id)?.tabs.querySelector<HTMLElement>(`[data-ver="${t.id}"]`) ?? b);
      } else if (parts && e.altKey && e.key === "ArrowUp") {
        e.preventDefault();
        openVersions(t, uis.get(p.id)?.tabs.querySelector<HTMLElement>(`[data-pass="${t.id}"]`) ?? b, "passage");
      }
    };
    b.addEventListener("click", () => setGrid(selectTab(g, t.id)));
    b.addEventListener("auxclick", (e) => { if (e.button === 1) setGrid(closeTab(g, t.id)); });
    b.addEventListener("keydown", keys);
    b.addEventListener("dragstart", dragStart);
    b.addEventListener("dragend", endDrag);
    const x = h("button", { type: "button", class: "grid-tab-close", "aria-label": `Close ${label}`, title: "Close (Delete)", tabindex: "-1" }, icon("close"));
    x.addEventListener("click", (e) => {
      e.stopPropagation();
      setGrid(closeTab(g, t.id));
    });
    // A Bible tab: the version is its own button, so the tab is a group of two buttons and the close button.
    const ver = parts ? versionButton(p, t, parts.version, on, "tab") : null;
    const pass = parts ? passageButton(p, t, parts.rest, on) : null;
    for (const c of [ver, pass]) {
      if (!c) continue;
      c.addEventListener("auxclick", (e) => { if (e.button === 1) setGrid(closeTab(g, t.id)); });
      c.addEventListener("keydown", keys);
      c.addEventListener("dragstart", dragStart);
      c.addEventListener("dragend", endDrag);
    }
    if (!parts) {
      versionBtns.delete(`tab:${t.id}`);
      versionBtns.delete(`pass:${t.id}`);
    }
    const il = parts && on ? interlinearButton(p, t, "tab") : null;
    il?.addEventListener("keydown", keys);
    const wrap = h("span", { class: `grid-tab${on ? " on" : ""}${parts ? " has-ver" : ""}`, role: "presentation" }, ver, b, pass, il, x);
    // Right-click, the menu key or Shift+F10 on a tab.
    wrap.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      tabContextMenu(e, p, t);
    });
    return wrap;
  }

  function paneUI(paneId: string): PaneUI {
    const tabs = h("div", { class: "grid-tabs", role: "tablist", "aria-label": "Tabs" });
    const plus = h("button", { type: "button", class: "icon-btn grid-plus", "aria-label": "New tab", title: "New tab (Ctrl+T)", "aria-haspopup": "menu", "aria-expanded": "false", "aria-keyshortcuts": "Control+T" }, icon("plus"));
    plus.addEventListener("click", () => togglePopover(plus, () => newTabMenu(paneId), { label: "New tab", side: "below", menu: true }));
    const place = h("div", { class: "grid-place" });
    const tools = h("div", { class: "grid-tools" });
    const link = h("button", { type: "button", class: "icon-btn grid-link", "aria-pressed": "true" });
    link.addEventListener("click", () => {
      const p = findPane(g, paneId)?.pane;
      if (p) setGrid(setLinked(g, paneId, !p.linked));
    });
    const contents: HTMLButtonElement = h("button", { type: "button", class: "icon-btn grid-contents", "aria-label": "Contents", title: "Contents: go to a book, chapter or section",
      "aria-haspopup": "dialog", "aria-expanded": "false" }, icon("contents"));
    contents.addEventListener("click", () => viewOf(paneId)?.menu?.contents?.(contents));
    const more: HTMLButtonElement = h("button", { type: "button", class: "icon-btn", "aria-label": "Pane menu", title: "More", "aria-haspopup": "menu", "aria-expanded": "false" }, icon("more"));
    more.addEventListener("click", () => togglePopover(more, () => paneMenu(paneId, more), { label: "Pane menu", side: "below", menu: true, className: "pane-menu" }));
    // Read aloud: play, previous, stop, next, for the document this pane shows (readaloud.ts).
    const speak = speechControls(() => viewOf(paneId)?.speech ?? null);
    // Read mode draws the place box, version button, contents and ⋯ in the top bar for the selected pane (syncControls).
    const end = h("div", { class: "grid-bar-end" });
    const bar = h("div", { class: "grid-bar" }, h("div", { class: "grid-tabstrip" }, tabs), plus, link, end);
    const body = h("div", { class: "grid-body" });
    const preview = h("div", { class: "grid-preview", hidden: true, "aria-hidden": "true" });
    const pel = h("section", { class: "grid-pane", "data-pane": paneId }, bar, body, preview);
    // A right-click on the page where no view opened a menu of its own (a selection's text menu, ink's) gets the pane's menu.
    // Writing places keep the browser's menu for spelling and paste.
    body.addEventListener("contextmenu", (e) => {
      if (e.defaultPrevented || editable(e.target instanceof Element ? e.target : null)) return;
      e.preventDefault();
      paneContextMenu(e, paneId);
    });
    pel.addEventListener("pointerdown", () => {
      cameFrom = g.selected;
      select(paneId);
    }, true);
    pel.addEventListener("focusin", () => select(paneId));
    // The ⋯ menu's shortcuts work while the keyboard is in the pane.
    pel.addEventListener("keydown", (e) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return;
      const k = e.key.toLowerCase();
      const menu = viewOf(paneId)?.menu;
      if (k === "f" && menu?.search) { e.preventDefault(); menu.search(more); }
      else if (k === "p" && menu?.print) { e.preventDefault(); menu.print(); }
      else if (k === "w") { e.preventDefault(); setGrid(closePane(g, paneId)); focusSelected(); }
    });

    pel.addEventListener("dragover", (e) => {
      if (!dragging) return;
      const r = pel.getBoundingClientRect();
      const zone = zoneAt(e.clientX - r.left, e.clientY - r.top, r.width, r.height, bar.contains(e.target as Node));
      const ok = dragging.tabId ? dropTab(g, dragging.tabId, paneId, zone) !== null : insertTab(g, dragging.spec!, paneId, zone) !== null;
      if (!ok) {
        preview.hidden = true;
        return;
      }
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = dragging.tabId ? "move" : "copy";
      preview.hidden = false;
      preview.dataset.zone = zone;
    });
    pel.addEventListener("dragleave", (e) => {
      if (!pel.contains(e.relatedTarget as Node)) preview.hidden = true;
    });
    pel.addEventListener("drop", (e) => {
      if (!dragging) return;
      e.preventDefault();
      const zone = (preview.dataset.zone as Zone) || "center";
      const d = dragging;
      endDrag();
      setGrid(d.tabId ? dropTab(g, d.tabId, paneId, zone) : insertTab(g, d.spec!, paneId, zone));
    });
    return { el: pel, tabs, place, tools, link, contents, more, speak, end, body, preview };
  }

  // tabContextMenu is the menu on a tab in the strip (tabmenuwords.ts).
  function tabContextMenu(e: MouseEvent, p: Pane, t: Tab) {
    const to = otherSide(panes(g).map((q) => q.id), p.id);
    const items = tabMenuItems({ tabs: p.tabs.length, canReopen: closed.length > 0, canMove: to !== null && moveTab(g, t.id, to, "into") !== null, duplicate: duplicateBlock(t) });
    const run: Record<string, () => void> = {
      duplicate: () => { duplicate(t.id); },
      close: () => { setGrid(closeTab(g, t.id)); focusSelected(); },
      "close-others": () => {
        let n: Grid = g;
        for (const o of p.tabs) if (o.id !== t.id) n = closeTab(n, o.id);
        setGrid(selectTab(n, t.id));
      },
      reopen: () => {
        const back = reopen(g, closed);
        if (!back) return;
        closed = back.list;
        setGrid(back.grid);
        focusSelected();
      },
      "move-side": () => { if (to) setGrid(moveTab(g, t.id, to, "into")); },
    };
    popMenuAt(e, ctxList(items, run), "Tab menu");
  }

  // paneContextMenu is the menu on a pane's page where no text is selected and nothing of the view's own has opened.
  function paneContextMenu(e: MouseEvent, paneId: string) {
    const p = findPane(g, paneId)?.pane;
    const tab = p && activeTab(p);
    if (!p || !tab) return;
    const run: Record<string, () => void> = {
      "new-tab": () => { setGrid(openTab(g, { kind: "new" }, paneId)); focusSelected(); },
      duplicate: () => { duplicate(tab.id); },
      close: () => { setGrid(closeTab(g, tab.id)); focusSelected(); },
    };
    popMenuAt(e, ctxList(paneMenuItems(duplicateBlock(tab)), run), "Pane menu");
  }

  function ctxList(items: CtxItem[], run: Record<string, () => void>): HTMLElement {
    const close = () => closePopover();
    return h("div", {}, items.map((it) => h("button", { type: "button", class: `menu-item${it.danger ? " danger" : ""}`, disabled: !!it.disabled,
      onclick: () => { close(); run[it.id]?.(); } },
    h("span", {}, it.label), it.keys ? h("kbd", { class: "menu-keys" }, it.keys) : null)));
  }

  function endDrag() {
    setDragging(null);
    for (const ui of uis.values()) ui.preview.hidden = true;
  }

  // Menus ----------------------------------------------------------------------------------------------

  function newTabMenu(paneId: string): HTMLElement {
    // The same list the New tab page shows (newtabwords.ts).
    return h("div", { class: "menu-list" }, newTabItems().map((it) =>
      h("button", { type: "button", class: "newtab-menu-item", onclick: () => setGrid(openTab(g, it.spec, paneId)) }, icon(it.icon), h("span", {}, it.label))));
  }

  function viewOf(paneId: string): DocView | undefined {
    const p = findPane(g, paneId)?.pane;
    return p ? mounted.get(activeTab(p)!.id)?.view : undefined;
  }

  // paneMenu is ⋯: what this pane shows, then the layout (docwords.ts paneMenu).
  function paneMenu(paneId: string, anchor: HTMLElement): HTMLElement {
    const p = findPane(g, paneId)?.pane;
    const tab = p && activeTab(p);
    const menu = viewOf(paneId)?.menu ?? {};
    // A menu item that opens another popover waits for the menu to close first.
    const later = (fn: () => void) => () => setTimeout(fn, 0);
    // A narrow top bar folds its Contents button and, in Read mode, the Bible's version button away (style.css); they are offered here instead.
    const ui = uis.get(paneId);
    const folded = (x?: HTMLElement) => !!x && !x.hidden && getComputedStyle(x).display === "none";
    const spec = (): TabSpec | null => (tab ? (({ id: _id, ...rest }) => rest)(tab) : null);
    const groups = paneMenuGroups({
      search: !!menu.search, print: !!menu.print, link: !!menu.link?.(),
      splitRight: !!tab && insertTab(g, spec()!, paneId, "right") !== null,
      splitDown: !!tab && insertTab(g, spec()!, paneId, "bottom") !== null,
      bibles: !!menu.bibles && folded(ui?.tools),
      contents: !!menu.contents && (o.mode() === "study" || folded(ui?.contents)),
      ink: menu.ink ? { writing: menu.ink.writing(), shown: menu.ink.shown() } : undefined,
      layout: menu.layout?.current(),
      duplicate: duplicateBlock(tab),
      interlinear: menu.interlinear ? (({ on, why }) => ({ on, why }))(menu.interlinear()) : undefined,
    });
    const run: Record<string, () => void> = {
      search: later(() => menu.search?.(anchor)),
      print: () => menu.print?.(),
      copylink: () => {
        const l = menu.link?.();
        if (l) void navigator.clipboard.writeText(`${location.origin}${location.pathname}${l}`).then(() => flash("Link copied."), () => flash("The clipboard is not available here."));
      },
      bibles: later(() => menu.bibles?.(anchor)),
      contents: later(() => menu.contents?.(anchor)),
      "layout-scroll": () => menu.layout?.set("scroll"),
      "layout-pages": () => menu.layout?.set("pages"),
      interlinear: () => menu.interlinear?.().toggle(),
      "ink-write": () => menu.ink?.toggleWriting(),
      "ink-show": () => menu.ink?.toggleShown(),
      duplicate: () => duplicate(),
      "split-right": () => { const sp = spec(); if (sp) setGrid(insertTab(g, sp, paneId, "right")); },
      "split-down": () => { const sp = spec(); if (sp) setGrid(insertTab(g, sp, paneId, "bottom")); },
      move: later(() => moveDialog(paneId, anchor)),
      close: () => setGrid(closePane(g, paneId)),
    };
    // A phone shows one pane, so nothing about arranging panes is offered there.
    if (onPhone()) for (const gr of groups) gr.items = gr.items.filter((it) => !["split-right", "split-down", "move", "close"].includes(it.id));
    return h("div", { class: "menu-list grouped-menu" }, groups.map((gr) => [
      h("div", { class: "menu-head", role: "presentation" }, gr.head),
      gr.items.map((it) => h("button", { type: "button", class: `menu-item${it.danger ? " danger" : ""}`, disabled: !!it.disabled, onclick: run[it.id],
        "aria-keyshortcuts": it.keys ? it.keys.replace("Ctrl+", "Control+") : null, title: it.disabled && it.why ? it.why : null },
      h("span", {}, it.label), it.keys ? h("kbd", { class: "menu-keys" }, it.keys) : null)),
    ]));
  }

  // moveDialog is the keyboard way to drag the current tab: beside, above or below a pane, or into it.
  function moveDialog(paneId: string, anchor: HTMLElement) {
    const p = findPane(g, paneId)?.pane;
    const tab = p && activeTab(p);
    if (!p || !tab) return;
    const all = panes(g);
    // The panes are pills ("Pane 2"); the line under them says what the chosen one shows.
    const paneNote = h("p", { class: "hint", "aria-live": "polite" });
    const target = segmented<string>({ label: "Pane", options: all.map((q, i): [string, string] => [q.id, `Pane ${i + 1}${q.id === paneId ? " (this one)" : ""}`]), value: paneId,
      onChange: () => refresh() });
    const targetId = () => segmentedValue(target) || paneId;
    const wheres: [MoveTarget, string][] = [["into", "Into it, as a tab"], ["left", "To its left"], ["right", "To its right"], ["above", "Above it"], ["below", "Below it"]];
    const radios = h("fieldset", {}, h("legend", {}, "Where"));
    let where: MoveTarget = "into";
    const go = h("button", { type: "submit", class: "primary" }, "Move");
    const note = h("p", { class: "hint", role: "status" });
    function refresh() {
      const okFor = (w: MoveTarget) => moveTab(g, tab!.id, targetId(), w) !== null;
      const first = wheres.find(([w]) => okFor(w))?.[0] ?? null;
      where = first ?? "into";
      const pills = segmented<MoveTarget>({ label: "Where", options: wheres, value: where, onChange: (w) => { where = w; } });
      for (const r of pills.querySelectorAll<HTMLInputElement>("input")) r.disabled = !okFor(r.value as MoveTarget);
      if (!first) for (const r of pills.querySelectorAll<HTMLInputElement>("input")) r.checked = false;
      clear(radios, h("legend", {}, "Where"), pills);
      go.disabled = !first;
      const shown = all.find((q) => q.id === targetId());
      paneNote.textContent = shown ? `Shows ${tabLabel(activeTab(shown)!)}.` : "";
      note.textContent = first ? "" : `There is no room there: the grid holds at most ${MAX_PANES} panes, and ${MAX_SIBLINGS} in one row or column.`;
    }
    refresh();
    const form = h("form", { class: "pop-body move-to" }, h("h2", { class: "pop-title" }, `Move “${tabLabel(tab)}”`), target, paneNote, radios, note, h("div", { class: "row" }, go));
    form.addEventListener("submit", (e) => {
      e.preventDefault();
      const w = where;
      const n = moveTab(g, tab.id, targetId(), w);
      closePopover();
      setGrid(n);
      focusSelected();
    });
    openPopover(anchor, form, { label: "Move to", side: "below" });
  }

  // presetPicker is the 3 × 3 chooser, and Make panes equal.
  function presetPicker(): HTMLElement {
    const [cols, rows] = shape(g);
    const cells: HTMLButtonElement[] = [];
    const caption = h("p", { class: "hint", "aria-live": "polite" }, `Now ${cols} × ${rows}`);
    const mark = (c: number, r: number) => {
      for (const b of cells) b.classList.toggle("lit", Number(b.dataset.c) <= c && Number(b.dataset.r) <= r);
      caption.textContent = `${c} ${c === 1 ? "column" : "columns"} of ${r} ${r === 1 ? "pane" : "panes"}`;
    };
    const chooser = h("div", { class: "preset-grid", role: "group", "aria-label": "Columns and panes" });
    for (let r = 1; r <= PRESET_ROWS; r++) {
      for (let c = 1; c <= PRESET_COLUMNS; c++) {
        const b = h("button", { type: "button", class: "preset-cell", "data-c": c, "data-r": r, "aria-label": `${c} × ${r}`,
          "aria-pressed": String(c === cols && r === rows), title: `${c} × ${r}` });
        b.addEventListener("mouseenter", () => mark(c, r));
        b.addEventListener("focus", () => mark(c, r));
        b.addEventListener("click", () => {
          closePopover(true);
          setGrid(applyPreset(g, c, r, o.defaultTab));
        });
        cells.push(b);
        chooser.append(b);
      }
    }
    chooser.addEventListener("mouseleave", () => mark(cols, rows));
    mark(cols, rows);
    return h("div", { class: "pop-body presets" },
      h("h2", { class: "pop-title" }, "Grid"),
      chooser, caption,
      button("Make panes equal", () => { closePopover(true); setGrid(equalise(g)); }));
  }

  // Resizing -------------------------------------------------------------------------------------------

  // gutter is the divider after child i of a split: dragging it moves space between the two beside it.
  function gutter(sp: Split, i: number): HTMLElement {
    const kind = sp.dir === "h" ? "col" : "row";
    const label = sp.dir === "h" ? `Resize the panes beside each other, ${i + 1} and ${i + 2}, in split ${sp.id}` : `Resize the panes above each other, ${i + 1} and ${i + 2}, in split ${sp.id}`;
    const gt = h("div", { class: `grid-gutter ${kind}`, role: "separator", tabindex: "0", "aria-label": label,
      "aria-orientation": kind === "col" ? "vertical" : "horizontal", title: "Drag to resize. Arrow keys work too." });
    const apply = (base: Grid, delta: number) => resizeSplit(base, sp.id, i, delta);
    gt.addEventListener("pointerdown", (e) => {
      e.preventDefault();
      gt.setPointerCapture(e.pointerId);
      const start = g;
      const holder = splitEls.get(sp.id) ?? el;
      const total = kind === "col" ? holder.clientWidth : holder.clientHeight;
      const from = kind === "col" ? e.clientX : e.clientY;
      let last = start;
      const move = (ev: PointerEvent) => {
        last = apply(start, ((kind === "col" ? ev.clientX : ev.clientY) - from) / Math.max(1, total));
        // Draw sizes as the pointer moves; save once it is let go.
        const now = findSplit(last, sp.id);
        for (const k of now?.kids ?? []) {
          const ke = isSplit(k) ? splitEls.get(k.id) : uis.get(k.id)?.el;
          if (ke) ke.style.flexGrow = String(k.size);
        }
      };
      const up = () => {
        gt.removeEventListener("pointermove", move);
        gt.removeEventListener("pointerup", up);
        gt.removeEventListener("pointercancel", up);
        setGrid(last);
      };
      gt.addEventListener("pointermove", move);
      gt.addEventListener("pointerup", up);
      gt.addEventListener("pointercancel", up);
    });
    gt.addEventListener("keydown", (e) => {
      const back = kind === "col" ? "ArrowLeft" : "ArrowUp";
      const fwd = kind === "col" ? "ArrowRight" : "ArrowDown";
      if (e.key !== back && e.key !== fwd) return;
      e.preventDefault();
      setGrid(apply(g, e.key === fwd ? STEP : -STEP));
      el.querySelector<HTMLElement>(`.grid-gutter[aria-label="${label}"]`)?.focus();
    });
    return gt;
  }

  // The passage --------------------------------------------------------------------------------------
  // The sidebar follows the selected pane's passage, and a passage chosen elsewhere (a link in the
  // sidebar, a report, a reading plan) goes to the selected pane.

  let parseSeq = 0;
  function syncPassage() {
    const sel = findPane(g, g.selected)?.pane;
    if (!sel) return;
    const ref = paneRef(g, sel);
    if (!ref || ref === state.ref) return;
    const n = ++parseSeq;
    void run<Ref>("verse.parse", { ref }).then((p) => {
      if (n !== parseSeq || state.ref === p.display) return;
      syncing = true;
      try {
        setPassage(p.display, p);
      } finally {
        syncing = false;
      }
    }).catch(() => {});
  }

  onPassage(() => {
    if (syncing) return;
    const sel = findPane(g, g.selected)?.pane;
    if (!sel) return setGrid(openTab({ ...g, passage: state.ref }, { kind: "bible" }));
    let n = setRef(g, sel.id, state.ref);
    // Make sure something shows the passage.
    const shown = panes(n).some((p) => followsPassage(activeTab(p)!) && (p.linked || p.id === sel.id));
    if (!shown) n = openTab(n, { kind: "bible" }, sel.id);
    setGrid(n);
  });

  function selectedView(): DocView | null {
    const p = findPane(g, g.selected)?.pane;
    return p ? mounted.get(activeTab(p)!.id)?.view ?? null : null;
  }

  function focusSelected() {
    queueMicrotask(() => {
      const v = selectedView();
      if (v?.focus) v.focus();
      else uis.get(g.selected)?.tabs.querySelector<HTMLElement>("[aria-selected=true]")?.focus();
    });
  }

  // duplicate opens a copy of a tab (the selected pane's current one by default) next to it. It says why when it cannot.
  function duplicate(tabId?: string): boolean {
    const p = findPane(g, g.selected)?.pane;
    const id = tabId ?? (p && activeTab(p)?.id) ?? "";
    const why = duplicateBlock(findTab(g, id)?.tab);
    const n = why ? null : duplicateTab(g, id);
    if (!n) { flash(why || "That tab cannot be duplicated."); return false; }
    setGrid(n);
    focusSelected();
    return true;
  }

  // Ctrl+Shift+D duplicates the current tab (Study; the Reader goes to Study first).
  document.addEventListener("keydown", (e) => {
    if (!(e.ctrlKey || e.metaKey) || e.altKey || !e.shiftKey || e.key.toLowerCase() !== "d" || el.offsetParent === null) return;
    e.preventDefault();
    if (e.repeat) return;
    if (o.mode() !== "study") navigate("study");
    duplicate();
  });

  // Ctrl+L in Study opens the selected Bible tab's passage chooser (Study has no passage box; the tab's passage button is the same
  // choice). Read keeps its passage box, which main.ts focuses.
  document.addEventListener("keydown", (e) => {
    if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== "l") return;
    setTimeout(() => {
      if (o.mode() !== "study" || el.offsetParent === null) return;
      const p = findPane(g, g.selected)?.pane;
      const t = p && activeTab(p);
      const anchor = p && t && uis.get(p.id)?.tabs.querySelector<HTMLElement>(`[data-pass="${t.id}"]`);
      if (p && t && anchor) openVersions(t, anchor, "passage");
    }, 0);
  });

  // Alt+I turns interlinear (lines under each word) on or off for the selected pane's Bible; Alt+Shift+I does the same for the pane (the Interlinear button on its tab).
  document.addEventListener("keydown", (e) => {
    if (!e.altKey || e.ctrlKey || e.metaKey || e.key.toLowerCase() !== "i" || el.offsetParent === null) return;
    if ((e.target as Element | null)?.closest?.("textarea, [contenteditable=''], [contenteditable='true']")) return;
    const ask = selectedView()?.menu?.interlinearButton;
    if (!ask) return;
    e.preventDefault();
    if (!e.repeat) ask(e.shiftKey ? "pane" : "inline"); // Alt+I: lines under each word; Alt+Shift+I: the pane
  });

  // Ctrl+T opens a New tab page in the selected pane, Ctrl+Shift+T brings back the last closed tab. The tabs are in Study; the
  // Reader draws none, so there they go to Study first.
  document.addEventListener("keydown", (e) => {
    if (!(e.ctrlKey || e.metaKey) || e.altKey || e.key.toLowerCase() !== "t" || el.offsetParent === null) return;
    e.preventDefault();
    if (e.repeat) return;
    if (o.mode() !== "study") navigate("study");
    if (e.shiftKey) {
      const back = reopen(g, closed);
      if (!back) return;
      closed = back.list;
      setGrid(back.grid);
      focusSelected();
    } else {
      setGrid(openTab(g, { kind: "new" })); // the New tab page, in the selected pane (the first pane when nothing is open)
      focusSelected();
    }
  });

  render();
  setSelectedView(selectedView);
  watchSelected(() => selectedView()?.speech ?? null);
  setSelectedTab(() => {
    if (el.offsetParent === null) return null; // the grid is not on screen (a note page or the Library is)
    const p = findPane(g, g.selected)?.pane;
    const tab = p && activeTab(p);
    return p && tab ? { tab, ref: paneRef(g, p) } : null;
  });

  setTabList({
    tabs: () => panes(g).flatMap((p) => p.tabs.map((t) => ({ id: t.id, kind: t.kind, label: tabLabel(t), current: p.id === g.selected && t.id === activeTab(p)?.id }))),
    select: (id) => setGrid(selectTab(g, id)),
    close: (id) => setGrid(closeTab(g, id)),
    add: () => setGrid(openTab(g, { kind: "new" })),
    canReopen: () => closed.length > 0,
    reopen: () => {
      const back = reopen(g, closed);
      if (!back) return;
      closed = back.list;
      setGrid(back.grid);
    },
  });
  document.dispatchEvent(new Event("glossa:pane-changed"));

  return {
    el,
    render,
    // open shows a tab in the selected pane; a book already open there is reused.
    open(spec: TabSpec) {
      navigate("reader");
      setGrid(spec.kind === "book" ? openBookTab(g, spec) : openTab(g, spec));
      focusSelected();
    },
    presets(anchor: HTMLElement) {
      togglePopover(anchor, presetPicker, { label: "Grid presets", side: anchor.closest(".rail") ? "right" : "below" });
    },
    selectedView,
    // The kind of the selected pane's current tab (note, sermon, bible…), for Focus.
    selectedKind: (): string | undefined => {
      const p = findPane(g, g.selected)?.pane;
      return p ? activeTab(p)?.kind : undefined;
    },
    focus: focusSelected,
    // duplicate is Duplicate tab, for a menu (T97's tab menu) to call: with a tab id it copies that tab, else the selected pane's
    // current one. canDuplicate gives why it cannot ("" when it can).
    duplicate,
    canDuplicate: (tabId: string): string => duplicateBlock(findTab(g, tabId)?.tab),
    empty: () => panes(g).length === 0,
  };
}
