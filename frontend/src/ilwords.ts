// The interlinear pane and the Reader's Edition: the pure parts (docs/tasks/T109). The pane lists one verse as columns,
// one for each word, under row headings; "hide helps for words I know" hides the lines under a word the person knows.
// document/ilpane.ts draws the pane; document/interlinear.ts draws the stacks.

import type { ReverseOriginal } from "./api";
import { Edition, ILKind, LineKey, Lines, Stack, lineLabel, reverseRunOf, runOf, scriptOf, scriptLang } from "./interlinearwords";

// ---- The three ways to show interlinear --------------------------------------------------------------------------

export type ILMode = "off" | "inline" | "pane";
export const MODES: { mode: ILMode; label: string }[] = [
  { mode: "off", label: "Off" },
  { mode: "inline", label: "Inline: lines under each word" },
  { mode: "pane", label: "Pane: rows under the Bible text" },
];

// modeOf reads a tab: interlinear is on, and the pane is its other way of showing it.
export function modeOf(t: { interlinear?: boolean; ilpane?: boolean }): ILMode {
  return t.interlinear !== true ? "off" : t.ilpane === true ? "pane" : "inline";
}

// tabFor is what a tab keeps for a mode (undefined clears a field).
export function tabFor(mode: ILMode): { interlinear: true | undefined; ilpane: true | undefined } {
  return { interlinear: mode === "off" ? undefined : true, ilpane: mode === "pane" ? true : undefined };
}

// ---- Columns -----------------------------------------------------------------------------------------------------

// A Col is one column of the pane: one original word (in a reverse interlinear an English word with no original is a column
// with only its English).
export interface Col {
  english: string; // the English word, on the first column of its word; "" on the others
  start: boolean; // the first column of an English word
  tagged: boolean;
  tix: number; // which of the verse's words that carry numbers this is (the nth word the Bible text draws as .w); -1 when none
  strongs: string[]; // the numbers of this column, for counting and for lists
  strong: string; // the number shown (the main one)
  text: string; // the original word
  order?: number;
  translit: string;
  lemma: string;
  morph: string;
  gloss: string;
  script: "he" | "grc" | "";
}

const isPrefix = (n: string) => /^H9\d{3}/.test(n);

function colOfStack(s: Stack, lang: string, tix: number): Col {
  const strongs = s.strongs.filter((n) => !isPrefix(n));
  const own = strongs.length ? strongs : s.strongs;
  const script = s.strongs.some((n) => n.startsWith("H")) ? "he" : s.strongs.some((n) => n.startsWith("G")) ? "grc" : scriptLang(lang) === "he" ? "he" : "";
  return { english: "", start: true, tagged: s.strongs.length > 0, tix, strongs: own, strong: own[own.length - 1] ?? "", text: s.text, translit: s.translit, lemma: s.lemma,
    morph: s.morph, gloss: s.gloss, script };
}

function colOfOriginal(o: ReverseOriginal, english: string, start: boolean, tix: number): Col {
  return { english: start ? english : "", start, tagged: true, tix, strongs: [o.strong], strong: o.strong, text: o.text ?? "", order: o.order, translit: o.translit ?? "",
    lemma: o.lemma ?? "", morph: o.morph ?? "", gloss: o.gloss ?? "", script: scriptOf(o) };
}

// columnsOf reads a verse's markup as the pane's columns, in the verse's own order. For a STEPBible text that is the order of the
// original; for a Bible with Strong's numbers it is the English order, each word followed by its originals.
export function columnsOf(kind: ILKind, markup: string, edition: Edition, data: Map<number, ReverseOriginal[]>, lang: string): Col[] {
  const out: Col[] = [];
  let tix = 0;
  if (kind === "original") {
    for (const i of runOf(markup, edition)) if (i.kind === "stack") out.push(colOfStack(i.stack, lang, i.stack.strongs.length ? tix++ : -1));
    return out;
  }
  for (const i of reverseRunOf(markup, data)) {
    if (i.kind !== "word") continue;
    if (!i.tagged) {
      out.push({ english: i.text, start: true, tagged: false, tix: -1, strongs: [], strong: "", text: "", translit: "", lemma: "", morph: "", gloss: "", script: "" });
      continue;
    }
    const at = tix++;
    const os = i.originals.length ? i.originals : i.strongs.map((strong) => ({ strong }));
    os.forEach((o, n) => out.push(colOfOriginal(o, i.text, n === 0, at)));
  }
  return out;
}

// ---- Rows --------------------------------------------------------------------------------------------------------

export type RowKey = LineKey | "english";
export interface Row {
  key: RowKey;
  label: string;
  toggle: LineKey | null; // the line a right-click on its heading turns on or off; null for a row that is always there
}

// rowsFor are the rows of the pane, top to bottom, for the lines chosen: English first in a reverse interlinear, the original first in a
// STEPBible text. The word order number is not a row of its own: it is the small number after the original.
export function rowsFor(kind: ILKind, lines: Lines): Row[] {
  const out: Row[] = [];
  if (kind === "reverse") {
    out.push({ key: "english", label: "English", toggle: null });
    if (lines.original) out.push({ key: "original", label: lineLabel("original", kind), toggle: "original" });
    for (const k of ["translit", "lemma", "strongs", "morph", "gloss"] as LineKey[]) if (lines[k]) out.push({ key: k, label: lineLabel(k, kind), toggle: k });
    return out;
  }
  out.push({ key: "original", label: "Original", toggle: null });
  for (const k of ["translit", "lemma", "strongs", "morph", "gloss"] as LineKey[]) if (lines[k]) out.push({ key: k, label: lineLabel(k, kind), toggle: k });
  return out;
}

// cellText is what a column says in a row.
export function cellText(c: Col, key: RowKey): string {
  switch (key) {
    case "english": return c.english;
    case "original": return c.text;
    case "order": return c.order ? String(c.order) : "";
    case "translit": return c.translit;
    case "lemma": return c.lemma;
    case "strongs": return c.strongs.length ? c.strongs.join(" ") : "";
    case "morph": return c.morph;
    case "gloss": return c.gloss;
  }
}

// colLabel is what a column says to a screen reader.
export function colLabel(c: Col): string {
  return [c.english, c.text, c.translit, c.strong, c.morph, c.gloss ? `“${c.gloss}”` : ""].filter(Boolean).join(" · ");
}

// ---- Reader's Edition ----------------------------------------------------------------------------------------------

// Known: hide the lines under a word when its number occurs more than `over` times in the book (0: not by count), and/or when the
// person has it in one of their word lists.
export interface Known {
  over: number;
  lists: boolean;
}
export const KNOWN_OVERS = [30, 50, 100, 200];
export const defaultKnown = (): Known => ({ over: 0, lists: false });

export function savedKnown(json: string | null | undefined): Known {
  if (!json) return defaultKnown();
  try {
    const v = JSON.parse(json) as Record<string, unknown>;
    const over = typeof v?.over === "number" && Number.isFinite(v.over) && v.over > 0 ? Math.floor(v.over) : 0;
    return { over, lists: v?.lists === true };
  } catch {
    return defaultKnown();
  }
}

export const knownOn = (k: Known) => k.over > 0 || k.lists;

// baseOf drops the letter a number may end in (H1254A is H1254), as bible.strongcounts counts.
export function baseOf(n: string): string {
  const m = /^([HG])0*(\d+)[A-Za-z]?$/.exec(n.trim());
  return m ? m[1] + m[2] : n.trim();
}

// ListedWords are the words in the person's word lists, by Strong's number and by lemma.
export interface ListedWords {
  strongs: Set<string>;
  lemmas: Set<string>;
}
export const noListed = (): ListedWords => ({ strongs: new Set(), lemmas: new Set() });

// listedOf reads the entries of word lists (list.items): a number, or failing that the lemma or the word itself, names the word.
export function listedOf(entries: { strong?: string; lemma?: string; word?: string }[]): ListedWords {
  const out = noListed();
  for (const e of entries) {
    if (e.strong) out.strongs.add(baseOf(e.strong));
    const l = (e.lemma || (e.strong ? "" : e.word) || "").normalize("NFC").trim();
    if (l) out.lemmas.add(l);
  }
  return out;
}

// isKnown says whether the person knows a word: all its numbers are used more than `over` times in the book, or any of its numbers
// or its lemma is in a word list. The numbers of prefixes (H9003, "in") are not counted.
export function isKnown(strongs: string[], lemmas: string[], k: Known, counts: Map<string, number> | undefined, listed: ListedWords): boolean {
  const nums = strongs.filter((n) => !isPrefix(n)).map(baseOf);
  if (k.over > 0 && counts && nums.length > 0 && nums.every((n) => (counts.get(n) ?? 0) > k.over)) return true;
  if (k.lists) {
    if (nums.some((n) => listed.strongs.has(n))) return true;
    if (lemmas.some((l) => l && listed.lemmas.has(l.normalize("NFC").trim()))) return true;
  }
  return false;
}

// ---- Word actions ----------------------------------------------------------------------------------------------

// A WordRef is a word an action works on, read from a stack or a column.
export interface WordRef {
  text: string; // the word as shown (the original, or the English where there is none)
  strongs: string[];
  lemma: string;
  gloss: string;
  morph: string;
}

export function wordRefOf(c: Col): WordRef {
  return { text: c.text || c.english, strongs: c.strongs, lemma: c.lemma, gloss: c.gloss, morph: c.morph };
}

// mainStrong is the number a word is searched and listed by: the last number that is not a prefix's.
export function mainStrong(w: WordRef): string {
  const own = w.strongs.filter((n) => !isPrefix(n));
  return (own.length ? own : w.strongs)[(own.length ? own : w.strongs).length - 1] ?? "";
}

// listParams are the list.add parameters for a word list.
export function listParams(w: WordRef): Record<string, unknown> {
  const strong = mainStrong(w);
  return { word: w.text || w.lemma || strong, strong: strong || undefined, lemma: w.lemma || undefined, language: strong.startsWith("H") ? "hbo" : strong.startsWith("G") ? "grc" : undefined };
}

