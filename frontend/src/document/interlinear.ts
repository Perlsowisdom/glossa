// The interlinear display of a Bible tab (docs/adr/0022): each tagged word is a stack of lines, in the order of the
// original, drawn from the words' attributes (markup.ts, interlinearwords.ts). It is a way of drawing a verse, not a
// module kind: document/bible.ts chooses it for a tab whose Bible has the original words.
//
// The lines under the original are drawn with CSS (content: attr(data-text)), so the verse's text, as the browser
// selects and copies it, and as highlights count characters in it, is the original words and nothing else.
// A stack is also a button: a click looks the word up in the Word tool (bible.ts).

import type { ReverseOriginal } from "../api";
import { button, h } from "../dom";
import { Known, ListedWords, WordRef, isKnown, listParams, mainStrong, savedKnown } from "../ilwords";
import { closePopover } from "../popover";
import { popMenuAt } from "./contextmenu";
import { Edition, RunItem, Stack, isRtl, runOf, scriptLang, stackLabel, verseDirection } from "../interlinearwords";
import { Lines, ReverseItem, reverseLabel, reverseRunOf, savedEdition, savedLines, scriptOf } from "../interlinearwords";

const LINES: [string, keyof Lines, (s: Stack) => string][] = [
  ["il-translit", "translit", (s) => s.translit],
  ["il-gloss", "gloss", (s) => s.gloss],
  ["il-strongs", "strongs", (s) => s.partStrongs],
  ["il-morph", "morph", (s) => s.morph],
  ["il-lemma", "lemma", (s) => s.lemma],
];

// stackEl draws one word. Every line is there, empty when the module has nothing for it; which lines show is
// a class on the Bible text (showLines), so turning a line on or off redraws nothing.
export function stackEl(s: Stack, lang: string): HTMLElement {
  const rtlWord = isRtl(lang);
  lang = scriptLang(lang);
  const el = h("span", {
    class: "w il-stack", role: "button", tabindex: "-1", "data-strongs": s.strongs.join(" ") || null, "data-morph": s.morph || null,
    "data-gloss": s.gloss || null, title: stackLabel(s), "aria-label": stackLabel(s).replace(/\n/g, "; "),
  }, h("span", { class: "il-orig", lang: lang || null }, s.text));
  for (const [cls, , text] of LINES) {
    const t = text(s);
    // The lemma is in the original script; every other line is left to right (transliteration, English, numbers, grammar codes).
    const own = cls === "il-lemma";
    el.append(h("span", { class: `il-line ${cls}`, "data-text": t, dir: own && rtlWord ? "rtl" : "ltr", lang: own ? lang || null : null, "aria-hidden": "true" }));
  }
  WORDS.set(el, [{ text: s.text, strongs: s.strongs, lemma: s.lemma, gloss: s.gloss, morph: s.morph }]);
  return el;
}

// runNodes draws a verse's markup as stacks with the text between them (the spaces: they keep the verse's text whole).
export function runNodes(markup: string, lang: string, edition: Edition = "na"): { nodes: Node[]; dir: "rtl" | "ltr" } {
  const items: RunItem[] = runOf(markup, edition);
  const stacks = items.flatMap((i) => (i.kind === "stack" ? [i.stack] : []));
  const dir = verseDirection(lang, stacks);
  const nodes = items.map((i) => (i.kind === "stack" ? stackEl(i.stack, lang) : document.createTextNode(i.text)));
  return { nodes, dir };
}

// The lines of one original in a reverse interlinear, top to bottom. The original and the lemma are in the script of the
// original (right to left for Hebrew); every other line is left to right.
const REVERSE_LINES: [string, (o: ReverseOriginal) => string][] = [
  ["il-translit", (o) => o.translit ?? ""],
  ["il-lemma", (o) => o.lemma ?? ""],
  ["il-strongs", (o) => o.strong],
  ["il-morph", (o) => o.morph ?? ""],
  ["il-gloss", (o) => o.gloss ?? ""],
];

function cellEl(o: ReverseOriginal | null): HTMLElement {
  const script = o ? scriptOf(o) : "";
  const rtl = script === "he";
  const cell = h("span", { class: "il-cell", dir: rtl ? "rtl" : "ltr" });
  // The word order number is a small subscript after the original (CSS, from data-order).
  cell.append(h("span", { class: "il-line il-original", "data-text": o?.text ?? "", "data-order": o?.order ? String(o.order) : null, lang: script || null, dir: rtl ? "rtl" : "ltr", "aria-hidden": "true" }));
  for (const [cls, text] of REVERSE_LINES) {
    const own = cls === "il-lemma";
    cell.append(h("span", { class: `il-line ${cls}`, "data-text": o ? text(o) : "", dir: own && rtl ? "rtl" : "ltr", lang: own ? script || null : null, "aria-hidden": "true" }));
  }
  return cell;
}

// reverseStackEl draws one English word with the originals behind it. The English is the stack's only text (selected, copied and
// highlighted as the ordinary Bible text); the cells under it are drawn from data-text. A word with no data keeps its place with
// empty lines, so the lines of every stack in a row align. Only a tagged word is a button (it opens the Word tool).
export function reverseStackEl(it: Extract<ReverseItem, { kind: "word" }>): HTMLElement {
  const label = it.tagged ? reverseLabel(it.text, it.originals) : "";
  const cells = it.tagged ? it.originals.map(cellEl) : [cellEl(null)];
  const hebrew = it.originals.length > 0 && it.originals.every((o) => scriptOf(o) === "he");
  const el = h("span", {
    class: it.tagged ? "w il-stack il-rev-stack" : "il-stack il-rev-stack il-blank", role: it.tagged ? "button" : null, tabindex: it.tagged ? "-1" : null,
    "data-strongs": it.strongs.join(" ") || null, "data-gloss": it.originals.map((o) => o.gloss).filter(Boolean).join("; ") || null,
    title: label || null, "aria-label": label ? label.replace(/\n/g, "; ") : null,
  }, h("span", { class: "il-eng" }, it.text), h("span", { class: "il-cells", dir: hebrew ? "rtl" : "ltr", "aria-hidden": "true" }, cells));
  WORDS.set(el, it.tagged ? (it.originals.length ? it.originals : it.strongs.map((strong): ReverseOriginal => ({ strong }))).map((o) => ({
    text: o.text || it.text, strongs: [o.strong], lemma: o.lemma ?? "", gloss: o.gloss ?? "", morph: o.morph ?? "" })) : []);
  return el;
}

// reverseNodes draws an English verse's markup as stacks with the text between them (the spaces keep the verse's text whole).
export function reverseNodes(markup: string, data: Map<number, ReverseOriginal[]>): Node[] {
  return reverseRunOf(markup, data).map((i) => (i.kind === "word" ? reverseStackEl(i) : document.createTextNode(i.text)));
}

// showLines says which lines the Bible text shows: a class for each line that is off.
export function showLines(text: HTMLElement, lines: Lines): void {
  for (const k of Object.keys(lines) as (keyof Lines)[]) text.classList.toggle(`il-no-${k}`, !lines[k]);
}

// The lines a person has chosen are kept on this device, and shared by the Reader and Study once chosen.
const KEY = "glossa.interlinear.lines";
export const LINES_EVENT = "glossa:interlinear-lines";

export function chosenLines(): Lines | null {
  try {
    return savedLines(localStorage.getItem(KEY));
  } catch {
    return null;
  }
}

export function keepLines(l: Lines): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(l));
  } catch {
    /* a convenience only */
  }
  document.dispatchEvent(new Event(LINES_EVENT));
}

// The reading a Greek text shows (Nestle-Aland, or the words of the SBL edition) is kept on this device beside the lines.
const EDITION_KEY = "glossa.interlinear.edition";

export function chosenEdition(): Edition {
  try {
    return savedEdition(localStorage.getItem(EDITION_KEY));
  } catch {
    return "na";
  }
}

export function keepEdition(e: Edition): void {
  try {
    localStorage.setItem(EDITION_KEY, e);
  } catch {
    /* a convenience only */
  }
  document.dispatchEvent(new Event(LINES_EVENT));
}

// ---- Reader's Edition: hide the lines under the words a person knows --------------------------------------------------------

// The words a stack stands for, to count, list and act on: one for a STEPBible stack, one for each original of a reverse stack.
const WORDS = new WeakMap<Element, WordRef[]>();
export const wordsOfStack = (el: Element | null): WordRef[] => (el ? WORDS.get(el) ?? [] : []);

const KNOWN_KEY = "glossa.interlinear.known";

export function chosenKnown(): Known {
  try {
    return savedKnown(localStorage.getItem(KNOWN_KEY));
  } catch {
    return savedKnown(null);
  }
}

export function keepKnown(k: Known): void {
  try {
    localStorage.setItem(KNOWN_KEY, JSON.stringify(k));
  } catch {
    /* a convenience only */
  }
  document.dispatchEvent(new Event(LINES_EVENT));
}

// What decides a word is known: the choice, the counts of each book (by book number) and the person's word lists.
export interface KnownCtx {
  known: Known;
  counts(book: number): Map<string, number> | undefined;
  listed: ListedWords;
}

// applyKnown marks the stacks of root the person knows (CSS hides the lines under them, so the verse's text and the layout are
// unchanged). bookOf says which book a stack is in.
export function applyKnown(root: HTMLElement, ctx: KnownCtx, bookOf: (el: Element) => number): void {
  for (const el of root.querySelectorAll<HTMLElement>(".il-stack:not(.il-blank)")) {
    const ws = wordsOfStack(el);
    const on = ws.length > 0 && isKnown(ws.flatMap((w) => w.strongs), ws.map((w) => w.lemma), ctx.known, ctx.counts(bookOf(el)), ctx.listed);
    el.classList.toggle("il-known", on);
  }
}

// ---- Word actions -----------------------------------------------------------------------------------------------------------

export interface WordActions {
  lookUp(w: WordRef): void; // the Word tool
  search(strong: string): void; // this Bible, for a Strong's number
  addToList(w: WordRef, params: Record<string, unknown>): void;
  copy(text: string): void;
}

// wordMenu opens the actions of a word at the pointer (or beside the element, for the menu key). Several words (a stack with
// more than one original) each get their own items, named by their number.
export function wordMenu(e: MouseEvent, ws: WordRef[], a: WordActions): void {
  if (ws.length === 0) return;
  const run = (fn: () => void) => () => { closePopover(); setTimeout(fn, 0); };
  const items: HTMLElement[] = [];
  for (const w of ws) {
    const strong = mainStrong(w);
    const tag = ws.length > 1 && strong ? ` ${strong}` : "";
    const short = w.text.length > 24 ? `${w.text.slice(0, 24)}…` : w.text;
    items.push(button(`Look up “${short}”`, run(() => a.lookUp(w)), { class: "il-act-lookup" }));
    if (strong) items.push(button(`Search this Bible for ${strong}`, run(() => a.search(strong)), { class: "il-act-search" }));
    items.push(button(`Add${tag} to a word list…`, run(() => a.addToList(w, listParams(w))), { class: "il-act-list" }));
    if (w.text) items.push(button(`Copy the word${tag}`, run(() => a.copy(w.text)), { class: "il-act-copy" }));
    if (w.lemma) items.push(button(`Copy the lemma${tag}`, run(() => a.copy(w.lemma)), { class: "il-act-lemma" }));
  }
  popMenuAt(e, h("div", {}, items), "Word");
}
