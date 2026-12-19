// The interlinear pane (docs/tasks/T109): a pane along the bottom of the Bible text that lists one verse, the one at the top of
// the view, as columns (one for each word) under row headings on the left: the English, the original with its word order,
// the transliteration, lemma, Strong's number, grammar and gloss. The rows are the interlinear lines (document/interlinear.ts),
// chosen in the interlinear bar or by a right-click on a row heading. The Bible text is the ordinary text: clicking a word in it
// finds its column, and clicking a column finds the word.

import { clear, h } from "../dom";
import { Col, Known, ListedWords, Row, WordRef, cellText, colLabel, isKnown, knownOn, rowsFor, wordRefOf } from "../ilwords";
import { ILKind, LineKey, Lines, lineLabel, lineKeys } from "../interlinearwords";
import { popMenuAt } from "./contextmenu";
import { WordActions, wordMenu } from "./interlinear";

// What the pane needs from the Bible it sits in.
export interface PaneHost {
  kind(): ILKind;
  lines(): Lines;
  setLine(key: LineKey, on: boolean): void;
  known(): { known: Known; counts: Map<string, number> | undefined; listed: ListedWords };
  actions: WordActions;
  // The person chose another original text for a testament (reverse interlinear only).
  setOriginal(testament: "old" | "new", id: string): void;
  // A column was clicked: the word is found in the text, and the Word tool opens.
  picked(tix: number, refs: WordRef[]): void;
}

// What the pane shows: one verse as columns.
export interface PaneVerse {
  label: string; // "John 1:1"
  cols: Col[];
  rtl: boolean; // a Hebrew verse: the first word is at the right
  lang: string;
  // A reverse interlinear with more than one installed original text for this verse's testament: the choice, and the one in use.
  originals?: { testament: "old" | "new"; options: { id: string; name: string }[]; value: string };
}

const HEIGHT_KEY = "glossa.interlinear.pane.height";
const MIN = 90;
const DEFAULT = 190;

export function savedHeight(v: string | null | undefined): number {
  const n = Number(v);
  return Number.isFinite(n) && n >= MIN ? Math.round(n) : DEFAULT;
}

export interface IlPane {
  el: HTMLElement;
  show(v: PaneVerse | null): void; // the verse to list (null: none, the pane says so)
  select(tix: number): void; // the columns of a word of the text (-1: none)
  refresh(): void; // the rows or the known words changed
  destroy(): void;
}

// originalPicker is the choice among the installed original texts of a testament (a labelled list), for the pane's header
// and the inline interlinear's bar.
export function originalPicker(o: NonNullable<PaneVerse["originals"]>, onPick: (id: string) => void): HTMLElement {
  const pick = h("select", { "data-original": o.testament, "aria-label": `Original ${o.testament === "old" ? "Hebrew" : "Greek"} text` },
    o.options.map((x) => h("option", { value: x.id, selected: x.id === o.value }, x.name)));
  pick.addEventListener("change", () => onPick(pick.value));
  return h("label", { class: "il-opt il-pane-original" }, "Original text ", pick);
}

export function ilPane(host: PaneHost): IlPane {
  let verse: PaneVerse | null = null;
  let sel = -1; // the selected word (a column's tix), or -(index + 2) for a word with no number
  let height = (() => { try { return savedHeight(localStorage.getItem(HEIGHT_KEY)); } catch { return DEFAULT; } })();

  const top = h("div", { class: "il-pane-top" });
  const body = h("div", { class: "il-pane-body", tabindex: "-1" });
  const grip = h("div", { class: "il-pane-grip", role: "separator", "aria-orientation": "horizontal", "aria-label": "Height of the interlinear pane",
    "aria-valuemin": String(MIN), tabindex: "0", title: "Drag to change the height of the pane" });
  const el = h("section", { class: "il-pane", role: "region", "aria-label": "Interlinear pane", hidden: true }, grip, top, body);
  const setHeight = (px: number, keep = true) => {
    const max = Math.max(MIN, Math.floor((el.closest<HTMLElement>(".grid-body")?.clientHeight ?? 900) * 0.7));
    height = Math.max(MIN, Math.min(max, Math.round(px)));
    el.style.setProperty("--il-pane-h", `${height}px`);
    grip.setAttribute("aria-valuenow", String(height));
    if (keep) try { localStorage.setItem(HEIGHT_KEY, String(height)); } catch { /* a convenience only */ }
  };
  setHeight(height, false);

  // The height is dragged from the grip, and with the arrow keys.
  grip.addEventListener("pointerdown", (e) => {
    e.preventDefault();
    const y0 = e.clientY, h0 = height;
    grip.setPointerCapture(e.pointerId);
    const move = (m: PointerEvent) => setHeight(h0 + (y0 - m.clientY), false);
    const up = () => { grip.removeEventListener("pointermove", move); grip.removeEventListener("pointerup", up); setHeight(height); };
    grip.addEventListener("pointermove", move);
    grip.addEventListener("pointerup", up);
  });
  grip.addEventListener("keydown", (e) => {
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.preventDefault();
    setHeight(height + (e.key === "ArrowUp" ? 24 : -24));
  });

  // A long verse scrolls sideways: with the wheel, and by dragging.
  body.addEventListener("wheel", (e) => {
    if (e.ctrlKey || body.scrollWidth <= body.clientWidth || Math.abs(e.deltaY) < Math.abs(e.deltaX)) return;
    e.preventDefault();
    body.scrollLeft += body.dir === "rtl" ? -e.deltaY : e.deltaY; // a Hebrew verse reads leftward, so down is leftward
  }, { passive: false });
  let drag: { x: number; left: number; moved: boolean } | null = null;
  body.addEventListener("pointerdown", (e) => {
    if (e.button !== 0) return;
    drag = { x: e.clientX, left: body.scrollLeft, moved: false };
  });
  body.addEventListener("pointermove", (e) => {
    if (!drag) return;
    if (!drag.moved && Math.abs(e.clientX - drag.x) < 5) return;
    drag.moved = true;
    body.classList.add("dragging");
    body.scrollLeft = drag.left - (e.clientX - drag.x);
  });
  const endDrag = () => { body.classList.remove("dragging"); setTimeout(() => { drag = null; }, 0); };
  body.addEventListener("pointerup", endDrag);
  body.addEventListener("pointerleave", () => { if (drag?.moved) endDrag(); else drag = null; });

  const colsOf = (td: Element | null): number[] => {
    const i = Number((td as HTMLElement | null)?.dataset.col);
    if (!verse || !Number.isInteger(i) || !verse.cols[i]) return [];
    const tix = verse.cols[i].tix;
    return tix < 0 ? [i] : verse.cols.flatMap((c, n) => (c.tix === tix ? [n] : []));
  };
  const refsOf = (idx: number[]) => (verse ? idx.map((i) => wordRefOf(verse!.cols[i])) : []);

  body.addEventListener("click", (e) => {
    if (drag?.moved) return;
    const td = (e.target as Element).closest("td[data-col]");
    if (!td || !verse) return;
    const idx = colsOf(td);
    if (idx.length === 0) return;
    const c = verse.cols[idx[0]];
    mark(c.tix >= 0 ? c.tix : -(idx[0] + 2));
    host.picked(c.tix, refsOf(idx));
  });
  body.addEventListener("keydown", (e) => {
    const td = (e.target as Element).closest<HTMLElement>("td.il-p-main[data-col]");
    if (!td || (e.key !== "Enter" && e.key !== " ")) return;
    e.preventDefault();
    td.click();
  });
  body.addEventListener("contextmenu", (e) => {
    const target = e.target as Element;
    const head = target.closest("th[data-row]");
    if (head) { e.preventDefault(); return void rowMenu(e); }
    const td = target.closest("td[data-col]");
    if (!td) return;
    const idx = colsOf(td);
    if (idx.length === 0) return;
    e.preventDefault();
    const refs = refsOf(idx).filter((w) => w.text || w.strongs.length);
    wordMenu(e, refs, host.actions);
  });

  // rowMenu is the rows as checkboxes: the same choice as the lines of the inline interlinear.
  function rowMenu(e: MouseEvent) {
    const kind = host.kind();
    const lines = host.lines();
    const items = lineKeys(kind).map((k) => {
      const input = h("input", { type: "checkbox", checked: lines[k], "data-line": k });
      input.addEventListener("change", () => host.setLine(k, input.checked));
      return h("label", { class: "il-opt il-row-opt" }, input, " ", lineLabel(k, kind));
    });
    popMenuAt(e, h("div", { class: "il-row-menu", role: "group", "aria-label": "Rows" }, items), "Rows of the interlinear pane");
    // popMenuAt turns every button into a menu item; these are checkboxes, so leave them as they are.
    setTimeout(() => document.querySelector<HTMLInputElement>(".il-row-menu input")?.focus(), 0);
  }

  // mark paints the selected word's columns.
  function mark(s: number) {
    sel = s;
    for (const td of body.querySelectorAll<HTMLElement>("td[data-col]")) {
      const c = verse?.cols[Number(td.dataset.col)];
      const on = !!c && (c.tix >= 0 ? c.tix === s : -(Number(td.dataset.col) + 2) === s);
      td.classList.toggle("il-sel", on);
    }
  }

  // known hides the lines under the words the person knows in the columns.
  function known() {
    if (!verse) return;
    const k = host.known();
    const on = knownOn(k.known);
    for (const td of body.querySelectorAll<HTMLElement>("td[data-col]")) {
      const c = verse.cols[Number(td.dataset.col)];
      td.classList.toggle("il-known", on && !!c && c.tagged && isKnown(c.strongs, [c.lemma], k.known, k.counts, k.listed));
    }
  }

  function draw() {
    if (!verse) {
      clear(top);
      clear(body, h("p", { class: "il-pane-empty", role: "status" }, "Scroll to a verse, or click a word in the text, to see its words here."));
      return;
    }
    const kind = host.kind();
    const lines = host.lines();
    const rows = rowsFor(kind, lines);
    // A Hebrew verse runs from the right edge: the body is right to left, so the first word is the rightmost column (and the row
    // headings, the first cell of each row, are at the right too). The text of the lines that are English or transliteration stays
    // left to right; the original and the lemma take the direction of their script.
    body.dir = verse.rtl ? "rtl" : "ltr";
    const order = verse.cols.map((_, i) => i);
    const cell = (c: Col, r: Row, i: number) => {
      const text = cellText(c, r.key);
      const own = r.key === "original" || r.key === "lemma";
      const t = h("span", { class: "il-pane-t", lang: own && c.script ? c.script : null, dir: own && c.script === "he" ? "rtl" : null }, text);
      if (r.key === "original" && kind === "reverse" && lines.order && c.order) t.append(h("sub", { class: "il-pane-order" }, String(c.order)));
      const main = r === rows[0];
      return h("td", { class: `il-p-${r.key}${main ? " il-p-main" : ""}`, "data-col": String(i), dir: own && c.script === "he" ? "rtl" : "ltr", role: main ? "button" : null, tabindex: main && c.tagged ? "0" : null,
        title: main ? colLabel(c) || null : null, "aria-label": main ? colLabel(c) || null : null }, t);
    };
    clear(top, h("span", { class: "il-pane-ref" }, verse.label), h("span", { class: "hint il-pane-hint" }, " Right-click a row heading to choose rows."), originalChoice());
    clear(body, h("table", { class: "il-pane-table" },
      h("tbody", {}, rows.map((r) => h("tr", { "data-row": r.key },
        h("th", { scope: "row", "data-row": r.key, tabindex: "0", dir: "ltr", class: "il-pane-head", title: "Right-click to choose rows" }, r.label),
        order.map((i) => cell(verse!.cols[i], r, i)))))));
    mark(sel);
    known();
    body.scrollLeft = 0; // the start of the verse: the left edge, or for Hebrew the right
  }

  // originalChoice is the small choice of the original text the words come from, in the pane's header.
  const originalChoice = () => (verse?.originals ? originalPicker(verse.originals, (id) => host.setOriginal(verse!.originals!.testament, id)) : null);

  return {
    el,
    show(v) {
      const same = !!v && !!verse && v.label === verse.label && v.cols.length === verse.cols.length;
      verse = v;
      if (!same) sel = -1;
      draw();
    },
    select(tix) {
      mark(tix);
      const td = body.querySelector<HTMLElement>("td.il-sel");
      if (!td) return;
      // Keep the column in view (the row headings are fixed at the left, so leave room for them).
      const box = body.getBoundingClientRect();
      const r = td.getBoundingClientRect();
      const head = body.querySelector("th")?.getBoundingClientRect().width ?? 0;
      if (body.dir === "rtl") {
        // The headings are fixed at the right; scrollLeft is 0 at the right edge and negative beyond it.
        if (r.right > box.right - head) body.scrollLeft += r.right - (box.right - head) + 8;
        else if (r.left < box.left) body.scrollLeft -= box.left - r.left + 8;
      } else if (r.left < box.left + head) body.scrollLeft -= box.left + head - r.left + 8;
      else if (r.right > box.right) body.scrollLeft += r.right - box.right + 8;
    },
    refresh() { draw(); },
    destroy() { el.remove(); },
  };
}

