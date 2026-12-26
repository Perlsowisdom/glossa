// Reader: today's reading as one line, then the study grid (document/studygrid.ts). Study mode shows the whole grid, with
// only the pane tabs above the panes; Read mode shows the selected pane's document alone, full width, under a slim bar with
// that pane's place controls. Search in what is open, Bibles, reading settings, grid presets and ⋯ are tools on the left rail
// (shell/rail.ts, set here with setRailTools). Switching keeps your place because the same view stays mounted.

import { listenTo } from "../audioplayer";
import { showTimelineFor } from "./timeline";
import { Message } from "../api";
import { segmented, settingRow } from "../controls";
import { button, h } from "../dom";
import { icon } from "../icons";
import { studyGrid } from "../document/studygrid";
import { setOpener } from "../document/open";
import { openGridPresets, setGridPresets } from "../gridhook";
import { todayCard } from "../plancard";
import { closePopover, popoverOpen, togglePopover } from "../popover";
import { bookZoom, currentLayout, setBookZoom, setLayout } from "../booklayout";
import { ReadingPrefs, SPACINGS, TEXT_SIZES, focusing, gridButtonPlace, stepSize } from "../shellwords";
import { navigate, onPrefs, prefs, setPrefs, state } from "../state";
import { RailTool, setRailTools } from "../shell/railtools";
import { openReport } from "./report";
import { sidebar } from "./sidebar";

const NOTHING_TO_PRINT = "Select a pane with a passage, book or note to print.";

export function readerView() {
  const msg = new Message();
  const side = sidebar();
  const today = todayCard();
  // In Read mode the selected pane's reader controls (place, version, contents, ⋯) live in the slim top bar. Study has no bar.
  const controls = h("div", { class: "reader-controls", role: "group", "aria-label": "Reader controls for the selected pane", hidden: true });
  const grid = studyGrid({
    mode: () => prefs.reading.mode,
    defaultTab: () => ({ kind: "bible" }),
    controls,
  });
  setGridPresets((anchor) => grid.presets(anchor));
  setOpener((spec) => grid.open(spec));

  // Reader and Study are separate places on the left rail (shell/rail.ts); this view is the one reading area under both, so
  // the Reader's book and position and Study's panes and tabs are both still here after switching. The mode is set by the rail.
  // For a note or a sermon the Reader is Focus: only that page shows, at the full width of the window, and it stays editable.
  // The rail and the sidebar are hidden (style.css); the rail slides in over the page when the pointer reaches the left edge or
  // with Alt+0 or F6 (shell/rail.ts, whatever the user's Hide setting), and Esc puts it away. Esc with the rail hidden leaves, to Study.
  const isFocus = () => focusing(prefs.reading.mode, grid.selectedKind());
  function syncMode() {
    const on = isFocus();
    el.toggleAttribute("data-focus", on);
    document.querySelector(".shell")?.toggleAttribute("data-focus", on && !el.hidden);
    syncBar();
    syncTools();
  }
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || e.defaultPrevented || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey || !isFocus() || el.hidden) return;
    if (popoverOpen() || document.querySelector("dialog[open]")) return;
    e.preventDefault();
    navigate("study");
    grid.focus();
  });

  // The rail's tools --------------------------------------------------------------------------------
  const NOTHING_TO_SEARCH = "The selected pane has nothing to search. Select a pane with a Bible or a book.";
  // Search in what is open: the selected pane's Bibles or book, in a popover beside the rail icon.
  function findIn(anchor: HTMLElement) {
    const v = grid.selectedView();
    if (v?.menu?.search) v.menu.search(anchor);
    else msg.info(NOTHING_TO_SEARCH);
  }
  function readingSettings(anchor: HTMLElement, onClose: () => void) {
    togglePopover(anchor, () => readingControls(), { label: "Reading settings", side: "right", onClose });
  }
  // Grid presets on the rail (the default); when "Grid presets on the rail" is off they are in More.
  function gridPresets(anchor: HTMLElement) {
    openGridPresets(anchor);
  }
  function more(anchor: HTMLElement, onClose: () => void) {
    togglePopover(anchor, () => h("div", { class: "menu-list" },
      button("Passage report", () => state.parsed && openReport("passage", state.parsed.osis),
        { title: "Everything your library holds about this passage, in one place" }),
      button("Notes on this passage", () => side.notesHere()),
      button("Listen to a recording", () => { closePopover(); if (state.parsed) void listenTo(state.parsed.display); }),
      button("People, places and events", () => state.parsed && showTimelineFor(state.parsed.display)),
      printItem(),
      gridButtonPlace(prefs.reading.mode, prefs.rail) === "toolbar" ? button("Grid presets", () => { closePopover(); queueMicrotask(() => gridPresets(anchor)); }) : null,
      button("Reading plans", () => navigate("plans"))), { label: "More", side: "right", menu: true, onClose });
  }
  // railTools says which tools the rail offers for the mode and the selected pane. Focus has none.
  function railTools(): RailTool[] {
    if (isFocus() || el.hidden) return [];
    const study = prefs.reading.mode === "study";
    const list: RailTool[] = [
      { id: "find", group: "find", icon: "findpage", label: "Find in this pane", popup: "dialog", keys: "Control+F", run: (a) => findIn(a) },
    ];
    if (study && grid.selectedView()?.menu?.bibles) {
      list.push({ id: "bibles", group: "find", icon: "book-plus", label: "Bibles", popup: "dialog", run: (a) => grid.selectedView()?.menu?.bibles?.(a) });
    }
    if ((!study) || showsBook()) {
      list.push({ id: "aa", group: "layout", glyph: "Aa", label: "Reading settings", popup: "dialog", className: "aa-btn", run: readingSettings });
    }
    if (gridButtonPlace(prefs.reading.mode, prefs.rail) === "rail") {
      list.push({ id: "grid", group: "layout", icon: "grid", label: "Grid presets", popup: "dialog", className: "rail-grid", run: (a) => gridPresets(a) });
    }
    list.push({ id: "more", group: "layout", icon: "more", label: "More", popup: "menu", run: more });
    return list;
  }
  function syncTools() {
    setRailTools(railTools());
  }

  // Print or save in ⋯ is there but off, with the reason, when the selected pane has nothing to print.
  function printItem(): HTMLElement {
    const can = !!grid.selectedView()?.menu?.print;
    const b = button("Print or save…", () => print(), { title: can ? "Print, or save as PDF, Word, a web page or Markdown" : NOTHING_TO_PRINT });
    if (!can) {
      b.disabled = true;
      return h("div", {}, b, h("p", { class: "hint menu-hint" }, NOTHING_TO_PRINT));
    }
    return b;
  }
  // print is Print or save for the selected pane (also Ctrl+P); with nothing to print it says so.
  function print() {
    const p = grid.selectedView()?.menu?.print;
    if (p) p();
    else msg.info(NOTHING_TO_PRINT);
  }

  const bar = h("div", { class: "topbar", role: "group", "aria-label": "Reader", hidden: true }, controls,
    // Phone width only: the study tools are one tap away while reading.
    h("button", { type: "button", class: "icon-btn phone-only phone-study", "aria-label": "Study tools", onclick: () => document.dispatchEvent(new CustomEvent("glossa:study-tools")) }, icon("panel")));
  // The bar is there in Read mode only, and only while the selected pane has controls to put in it.
  function syncBar() {
    bar.hidden = prefs.reading.mode !== "read" || isFocus() || controls.hidden;
  }

  const el = h("div", { class: "view reader" },
    h("h1", { class: "sr-only" }, "Reader"),
    bar, today.el, msg.el, grid.el);

  // applyPrefs shows the mode, the reading settings and where the grid button goes.
  let lastMode = prefs.reading.mode;
  function applyPrefs() {
    const r = prefs.reading;
    el.dataset.mode = r.mode;
    queueMicrotask(fit);
    syncMode();
    el.style.setProperty("--text-size", `${r.size / 100}`);
    el.dataset.font = r.font;
    el.dataset.width = r.width;
    el.dataset.theme = r.theme;
    el.dataset.tagged = String(r.taggedWords);
    el.style.setProperty("--line-height", String(SPACINGS[r.spacing]));
    if (r.mode !== lastMode) {
      lastMode = r.mode;
      grid.render();
    }
  }
  // In Study mode the Aa tool is there while the selected pane shows a book (Pages / Scroll, PDF zoom).
  const showsBook = () => grid.selectedView()?.markScope?.()?.kind === "item";
  const syncAa = () => syncMode();
  document.addEventListener("glossa:pane-changed", syncAa);
  // A book's pane says what it holds once the book has opened.
  document.addEventListener("glossa:book-section", syncAa);
  // fit keeps the Read top bar on one line: first the section label shortens ("3 / 1070"), then the
  // contents and Bibles buttons move into the pane's ⋯ menu, and as a last resort the bar wraps.
  let fitting = false;
  function fit() {
    if (fitting) return;
    fitting = true;
    try {
      const over = () => bar.scrollWidth > bar.clientWidth + 1;
      delete bar.dataset.fit;
      for (const stage of ["compact", "menu", "wrap"]) {
        if (!over()) break;
        bar.dataset.fit = stage;
      }
    } finally {
      fitting = false;
    }
  }
  new ResizeObserver(() => fit()).observe(bar);
  new MutationObserver(() => { syncBar(); fit(); }).observe(controls, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ["hidden"] });
  document.addEventListener("glossa:pane-changed", fit);
  document.addEventListener("glossa:book-section", fit);

  onPrefs(applyPrefs);
  applyPrefs();

  async function show() {
    syncMode();
    void today.refresh();
  }

  return { el, show, print, focus: () => grid.focus() };
}

// readingControls are the Read mode settings, in the Aa popover and in Settings → Appearance.
export function readingControls(): HTMLElement {
  const size = h("output", { "aria-live": "polite", class: "size-out" }, `${prefs.reading.size}%`);
  const set = (patch: Partial<ReadingPrefs>) => {
    setPrefs({ reading: { ...prefs.reading, ...patch } });
    size.textContent = `${prefs.reading.size}%`;
  };
  const choice = <K extends "font" | "width" | "spacing" | "theme">(key: K, label: string, hint: string | undefined, options: [ReadingPrefs[K], string][]) =>
    settingRow(label, hint, segmented({ label, value: prefs.reading[key], small: true, options, onChange: (v) => set({ [key]: v } as Partial<ReadingPrefs>) }));
  const stepper = h("div", { class: "stepper", role: "group", "aria-label": "Text size" },
    button("A−", () => set({ size: stepSize(prefs.reading.size, -1) }), { "aria-label": "Smaller text", title: `Smaller (down to ${TEXT_SIZES[0]}%)` }),
    size,
    button("A+", () => set({ size: stepSize(prefs.reading.size, 1) }), { "aria-label": "Larger text", title: `Larger (up to ${TEXT_SIZES[TEXT_SIZES.length - 1]}%)` }));
  const zoomOut = h("output", { "aria-live": "polite", class: "size-out" }, `${Math.round(bookZoom() * 100)}%`);
  const stepZoom = (d: number) => { zoomOut.textContent = `${Math.round(setBookZoom(Math.round((bookZoom() + d) * 10) / 10) * 100)}%`; };
  const zoom = h("div", { class: "stepper", role: "group", "aria-label": "PDF zoom" },
    button("−", () => stepZoom(-0.1), { "aria-label": "Zoom out" }), zoomOut, button("+", () => stepZoom(0.1), { "aria-label": "Zoom in" }));
  return h("div", { class: "pop-body reading-controls" },
    h("h2", { class: "pop-title" }, "Reading"),
    settingRow("Text size", undefined, stepper),
    choice("font", "Typeface", undefined, [["serif", "Book"], ["sans", "Plain"]]),
    choice("width", "Line length", undefined, [["narrow", "Comfortable"], ["wide", "Full width"]]),
    choice("spacing", "Line spacing", undefined, [["tight", "Tight"], ["normal", "Normal"], ["loose", "Loose"]]),
    choice("theme", "Page", "Read mode's own page colour.", [["auto", "App"], ["light", "Light"], ["sepia", "Sepia"], ["dark", "Dark"]]),
    settingRow("Books", "Scroll flows a book from start to end with no page turning. Kept on this device.", segmented({ label: "Books", value: currentLayout(), small: true,
      options: [["pages", "Pages"], ["scroll", "Scroll"]], onChange: (v) => setLayout(v) })),
    settingRow("PDF zoom", "How large a PDF's pages are drawn. Kept on this device.", zoom));
}
