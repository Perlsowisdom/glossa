// The interlinear display's pure parts (docs/adr/0022): reading a verse's tagged words as word stacks, the
// right-to-left rule, the lines a person has chosen, and when a module needs reinstalling to have them.
// document/interlinear.ts draws the stacks.

import { MarkupNode, parseMarkup } from "./markupwords";

// A Part is one piece of a Hebrew word split at its prefixes and suffixes ("in/ beginning").
export interface Part {
  text: string;
  gloss: string;
  strong: string;
}

// A Stack is one original word with what the module knows about it. Lines the module lacks are empty.
export interface Stack {
  text: string; // the word in the original script, parts joined
  strongs: string[]; // the numbers the word is tagged with (the main one last, as markup.ts reads them)
  morph: string;
  gloss: string; // as the source gives it: supplied words in [ ] or < >, parts split with "/"
  translit: string;
  lemma: string;
  parts: Part[]; // empty unless the word has prefixes or suffixes
  partStrongs: string; // "H9003/H7225", or the word's own number when it is not split
}

// A RunItem is a stack, or the text between stacks (the spaces, so the verse's text is kept whole).
export type RunItem = { kind: "stack"; stack: Stack } | { kind: "text"; text: string };

const SKIP = new Set(["f", "x", "h"]);

function strongsOf(s: string | undefined): string[] {
  return (s ?? "").split(/\s+/).filter((n) => /^[HG]\d+[A-Za-z]?$/.test(n));
}

// partsOf splits a word at "/" when its text, gloss and numbers split into the same number of pieces.
// A gloss with a different count (the source's own variants) is not split, so the parts never mislead.
export function partsOf(text: string, gloss: string, strongs: string): Part[] {
  const t = text.split("/");
  if (t.length < 2) return [];
  const g = gloss.split("/").map((x) => x.trim());
  const s = strongs.split("/");
  if (g.length !== t.length) return [];
  return t.map((x, i) => ({ text: x, gloss: g[i], strong: s.length === t.length ? s[i] : "" }));
}

function stackOf(n: MarkupNode): Stack | null {
  const strongs = strongsOf(n.attrs.s);
  const own = (m: MarkupNode): string => (m.tag === "" ? m.text : m.children.map(own).join(""));
  const text = own(n);
  if (!text.trim()) return null;
  const gloss = n.attrs.g ?? "";
  const partStrongs = n.attrs.p ?? "";
  const parts = partsOf(n.attrs.u ?? "", gloss, partStrongs);
  return { text, strongs, morph: n.attrs.m ?? "", gloss, translit: n.attrs.t ?? "", lemma: n.attrs.l ?? "", parts,
    partStrongs: partStrongs || strongs[strongs.length - 1] || "" };
}

// runOf reads a verse's markup as stacks in the order of the original, with the text between them. Notes and
// headings are left out. A tagged word without a Strong's number is still a stack (the original and its gloss).
export function runOf(markup: string): RunItem[] {
  const out: RunItem[] = [];
  const walk = (nodes: MarkupNode[]) => {
    for (const n of nodes) {
      if (n.tag === "") out.push({ kind: "text", text: n.text });
      else if (SKIP.has(n.tag)) continue;
      else if (n.tag === "w") {
        const s = stackOf(n);
        if (s) out.push({ kind: "stack", stack: s });
      } else walk(n.children);
    }
  };
  walk(parseMarkup(markup));
  return out;
}

export function stacksOf(markup: string): Stack[] {
  return runOf(markup).flatMap((i) => (i.kind === "stack" ? [i.stack] : []));
}

// ---- Direction ----------------------------------------------------------------------------------------------

const RTL = new Set(["he", "hbo", "heb", "iw", "arc", "ar", "fa", "syc", "yi"]);

// isRtl says whether text in this language runs right to left (a BCP 47 tag, or the ISO 639-3 code a module may carry).
export function isRtl(lang: string | undefined): boolean {
  return RTL.has((lang ?? "").toLowerCase().split(/[-_]/)[0]);
}

// scriptLang is the language tag to put on original-script text: browsers know "he" for Hebrew, not "hbo".
export function scriptLang(lang: string | undefined): string {
  const l = (lang ?? "").toLowerCase();
  return l === "hbo" || l === "heb" ? "he" : l;
}

// verseDirection is the direction a verse's run of stacks takes: the module's language, or Hebrew numbers when it has none.
export function verseDirection(lang: string | undefined, stacks: Stack[]): "rtl" | "ltr" {
  if (lang) return isRtl(lang) ? "rtl" : "ltr";
  return stacks.length > 0 && stacks.every((s) => s.strongs.some((n) => n.startsWith("H"))) ? "rtl" : "ltr";
}

// ---- Lines --------------------------------------------------------------------------------------------------

export const LINE_KEYS = ["translit", "gloss", "strongs", "morph", "lemma"] as const;
export type LineKey = (typeof LINE_KEYS)[number];
export type Lines = Record<LineKey, boolean>;

export const LINE_LABELS: Record<LineKey, string> = {
  translit: "Transliteration", gloss: "English", strongs: "Strong's", morph: "Grammar", lemma: "Lemma",
};

// The original script is always shown. In the Reader a stack is the original and its English; in a Study pane it
// has all the main lines (the transliteration too). Strong's number, grammar and lemma are for the person to turn on.
export function defaultLines(mode: "read" | "study"): Lines {
  return { translit: mode === "study", gloss: true, strongs: false, morph: false, lemma: false };
}

// savedLines reads the lines kept on this device; null when the person has not chosen yet.
export function savedLines(json: string | null | undefined): Lines | null {
  if (!json) return null;
  try {
    const v = JSON.parse(json) as Record<string, unknown>;
    if (!v || typeof v !== "object") return null;
    const base = defaultLines("read");
    return Object.fromEntries(LINE_KEYS.map((k) => [k, typeof v[k] === "boolean" ? v[k] : base[k]])) as Lines;
  } catch {
    return null;
  }
}

// linesFor is what a pane shows: the chosen lines (the same in the Reader and in Study once chosen), or its mode's default.
export function linesFor(saved: Lines | null, mode: "read" | "study"): Lines {
  return saved ?? defaultLines(mode);
}

// withLine turns one line on or off. The result is the whole choice, to be kept and shared by both modes.
export function withLine(current: Lines, key: LineKey, on: boolean): Lines {
  return { ...current, [key]: on };
}

// A module installed before the interlinear change has no transliteration or lemma to show.
export function lineAvailable(key: LineKey, interlinear: string | undefined): boolean {
  if (interlinear === "ready") return true;
  return key !== "translit" && key !== "lemma";
}

// ---- Modules ------------------------------------------------------------------------------------------------

export interface ILModule {
  id: string;
  source?: string;
  interlinear?: string;
}

// canInterlinear says why interlinear is not on offer for the Bibles shown ("" when it is): it needs one Bible whose
// words carry the original, which today is the STEPBible Hebrew and Greek texts.
export function whyNot(modules: ILModule[]): string {
  if (modules.length !== 1) return "Show one Bible to use interlinear";
  return modules[0].interlinear ? "" : "Interlinear needs the Hebrew (TAHOT) or Greek (TAGNT) text from Library → Get Bibles";
}

// reinstallParams are the bible.get parameters that install a STEPBible text again, or null for any other module.
export function reinstallParams(m: ILModule): { source: string; item: string; id: string; replace: true; accept_licence: true } | null {
  if (m.interlinear !== "old") return null;
  const item = /#(TAHOT|TAGNT)$/.exec(m.source ?? "")?.[1];
  return item ? { source: "stepbible", item, id: m.id, replace: true, accept_licence: true } : null;
}

// ---- Words for the eye, the ear and the pointer -------------------------------------------------------------

// stackLabel is what hovering a stack shows and what a screen reader says: the original, its English, then what the
// module knows. A split Hebrew word lists its parts.
export function stackLabel(s: Stack): string {
  const bits = [s.gloss ? `${s.text}: ${s.gloss}` : s.text, s.translit, s.partStrongs || s.strongs.join(" "), s.morph, s.lemma ? `lemma ${s.lemma}` : ""];
  const head = bits.filter(Boolean).join(" · ");
  return s.parts.length ? `${head}\n${s.parts.map((p) => `${p.text} ${p.strong} ${p.gloss}`.replace(/\s+/g, " ").trim()).join("\n")}` : head;
}

// spokenGloss is a gloss as read aloud: supplied words ([the]) are read, a marker for a word with no English (<obj.>)
// is not, and the split between parts is a space.
export function spokenGloss(g: string): string {
  return g.replace(/<[^>]*>/g, " ").replace(/[[\]]/g, "").replace(/\//g, " ").replace(/\s+/g, " ").trim();
}

// glossText is a verse's English line, to be read aloud in interlinear mode.
export function glossText(markup: string): string {
  return stacksOf(markup).map((s) => spokenGloss(s.gloss)).filter(Boolean).join(" ");
}
