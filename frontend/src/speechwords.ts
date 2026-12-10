// The thinking behind Read aloud, with no DOM so it is unit-tested (speechwords.test.ts): turning what is on
// the page into things to say, where to start (a selection, else the top of the screen), how long a
// paragraph may be before it is cut for the voice, which voices are offered and which one is chosen. The
// browser side (readaloud.ts) walks the page and talks to speechSynthesis; this file decides.

// What is said ---------------------------------------------------------------------------------------

// A piece of a verse or paragraph as drawn. A piece with skip set is a verse number, a footnote marker or
// anything else that is on the page but is not read.
export interface Piece { text: string; skip?: boolean }

export type UnitKind = "verse" | "para" | "heading";

// A Unit is one verse, paragraph or heading: what is highlighted and what next/previous move by.
// key is the verse's number in a Bible (so reading can carry on after it when the chapter is shown whole).
export interface Unit { key?: number; kind: UnitKind; text: string }

const SUPERSCRIPT = "¹²³⁰⁴⁵⁶⁷⁸⁹";

// cleanSpoken tidies text for the voice: one space between words, no footnote marks left in it.
export function cleanSpoken(raw: string): string {
  return raw
    .replace(new RegExp(`[${SUPERSCRIPT}]+`, "g"), " ") // superscript numbers
    .replace(/\[\s*(?:\d{1,3}|[a-z])\s*\]/gi, " ") // [1] and [a]
    .replace(/[†‡§¶]/g, " ") // dagger, double dagger, section and pilcrow signs
    .replace(/(^|\s)\*+(?=\s|$)/g, " ") // a lone asterisk
    .replace(/[ ​⁠﻿]/g, " ")
    .replace(/\s+/g, " ")
    .replace(/\s+([,.;:!?])/g, "$1")
    .trim();
}

// unitText joins the pieces that are read. The text of a verse is often in several pieces that touch (a tagged word, an
// italic word), so they are joined as they are; what is skipped leaves a space so the words either side do not run together.
export function unitText(pieces: Piece[]): string {
  return cleanSpoken(pieces.map((p) => (p.skip ? " " : p.text)).join(""));
}

// stripHeadingNumber drops a heading's own numbering ("3.", "2.1", "IV.", "§ 5"), not a book's number ("1 Corinthians").
export function stripHeadingNumber(text: string): string {
  const t = text.trim().replace(/^§\s*\d+(?:\.\d+)*[.)]?\s+/, "");
  return t.replace(/^(?:\d+(?:\.\d+)*[.)]|\d+(?:\.\d+)+|[IVXLCDM]+[.)]|\(\w{1,3}\))\s+/, "").trim() || t;
}

// chunks cuts a unit's text into pieces a voice can take one at a time: whole sentences, packed up to max
// characters (long utterances are cut off by some engines). A sentence longer than max is cut at commas or spaces.
export function chunks(text: string, max = 220): string[] {
  const t = cleanSpoken(text);
  if (!t) return [];
  const sentences = t.match(/[^.!?…]+(?:[.!?…]+["'”’)\]]*|$)\s*/g) ?? [t];
  const out: string[] = [];
  let cur = "";
  const push = () => { if (cur.trim()) out.push(cur.trim()); cur = ""; };
  for (const s of sentences) {
    if (s.length > max) {
      push();
      let rest = s.trim();
      while (rest.length > max) {
        let at = rest.lastIndexOf(",", max);
        if (at < max / 3) at = rest.lastIndexOf(" ", max);
        if (at < 1) at = max;
        out.push(rest.slice(0, at + 1).trim());
        rest = rest.slice(at + 1).trim();
      }
      cur = rest;
      continue;
    }
    if ((cur + s).length > max) push();
    cur += s;
  }
  push();
  return out;
}

// pauseAfter: how long to wait after a unit, in milliseconds. A heading gets a short pause.
export function pauseAfter(kind: UnitKind): number {
  return kind === "heading" ? 500 : 0;
}

// Where to start ---------------------------------------------------------------------------------------

// resumeOffset is where in a unit's text to start when the selection starts inside it: at the word the
// selection starts with. 0 when the selection is not found in it (reading then begins at the unit's start).
export function resumeOffset(unit: string, selected: string): number {
  const sel = cleanSpoken(selected);
  if (!sel) return 0;
  const prefix = sel.slice(0, 40);
  const at = unit.indexOf(prefix);
  if (at <= 0) return 0;
  let s = at;
  while (s > 0 && unit[s - 1] !== " ") s--; // a selection that begins in the middle of a word starts that word
  return s;
}

export interface Start { index: number; offset: number }

// startPlan: from the selection when there is one (the unit it starts in, and where in that unit), else from the
// first unit on screen. index is -1 when there is nothing to read.
export function startPlan(units: Unit[], selection: { index: number; text: string } | null, firstVisible: number): Start {
  if (!units.length) return { index: -1, offset: 0 };
  if (selection && selection.index >= 0 && selection.index < units.length) {
    return { index: selection.index, offset: resumeOffset(units[selection.index].text, selection.text) };
  }
  return { index: Math.min(Math.max(0, firstVisible), units.length - 1), offset: 0 };
}

// firstVisibleIndex: the first box whose bottom is below the top of the viewport (the one being read from at the top of the screen).
export function firstVisibleIndex(boxes: { top: number; bottom: number }[], viewTop: number, viewBottom: number): number {
  const i = boxes.findIndex((b) => b.bottom > viewTop + 2 && b.top < viewBottom);
  return i < 0 ? 0 : i;
}

// step moves by delta units. past is set when it would go beyond either end (reading then turns the page, or stops).
export function step(index: number, delta: number, length: number): { index: number; past: -1 | 0 | 1 } {
  const to = index + delta;
  if (to < 0) return { index: 0, past: -1 };
  if (to >= length) return { index: length - 1, past: 1 };
  return { index: to, past: 0 };
}

// continueAfter: once the page has turned, the unit to carry on from. A new chapter starts at its top; a chapter shown
// whole after a few verses carries on after the last verse read.
export function continueAfter(units: Unit[], lastKey: number | undefined): number {
  if (lastKey === undefined) return 0;
  let i = units.findIndex((u) => u.key !== undefined && u.key > lastKey);
  if (i < 0) return units.some((u) => u.key !== undefined && u.key <= lastKey) ? -1 : 0;
  while (i > 0 && units[i - 1].key === undefined) i--; // a new chapter starts at its heading, which has no number of its own
  return i;
}

// Settings ---------------------------------------------------------------------------------------------

export const RATES: [number, string][] = [[0.75, "Slower"], [1, "Normal"], [1.25, "Faster"], [1.5, "Fast"], [2, "Fastest"]];

export interface SpeechPrefs { voice: string; rate: number }

export function normalizeSpeech(v: unknown): SpeechPrefs {
  const o = (v && typeof v === "object" ? v : {}) as Partial<Record<keyof SpeechPrefs, unknown>>;
  const r = typeof o.rate === "number" && isFinite(o.rate) ? o.rate : 1;
  const rate = RATES.reduce((best, [x]) => (Math.abs(x - r) < Math.abs(best - r) ? x : best), 1);
  return { voice: typeof o.voice === "string" ? o.voice : "", rate };
}

// Voices -----------------------------------------------------------------------------------------------

export interface VoiceInfo { name: string; lang: string; voiceURI: string; localService?: boolean; default?: boolean }

// localVoices keeps only the voices made on this computer. A voice that is made online (some browsers list
// them beside the system ones) is never offered: nothing leaves the computer.
export function localVoices<V extends VoiceInfo>(list: V[]): V[] {
  return list.filter((v) => v.localService !== false);
}

const norm = (l: string) => l.toLowerCase().replace(/_/g, "-");
export const primaryLang = (l: string) => norm(l).split("-")[0];

// chooseVoice: the one saved if it is still here, else a voice in the book's language, else one in the
// language of the app, else the system's default, else the first.
export function chooseVoice<V extends VoiceInfo>(list: V[], saved: string, bookLang: string, appLang: string): V | null {
  const voices = localVoices(list);
  if (!voices.length) return null;
  const s = saved && voices.find((v) => v.voiceURI === saved);
  if (s) return s;
  for (const want of [bookLang, appLang]) {
    if (!want) continue;
    const exact = voices.find((v) => norm(v.lang) === norm(want));
    if (exact) return exact;
    const same = voices.find((v) => primaryLang(v.lang) === primaryLang(want));
    if (same) return same;
  }
  return voices.find((v) => v.default) ?? voices[0];
}

export interface VoiceGroup<V extends VoiceInfo> { lang: string; label: string; voices: V[] }

// groupVoices lists the voices by language, the preferred language first, then A to Z by language name.
export function groupVoices<V extends VoiceInfo>(list: V[], preferred: string, label: (code: string) => string = (c) => c): VoiceGroup<V>[] {
  const by = new Map<string, V[]>();
  for (const v of localVoices(list)) {
    const k = primaryLang(v.lang) || "und";
    by.set(k, [...(by.get(k) ?? []), v]);
  }
  const want = primaryLang(preferred || "");
  return [...by.entries()]
    .map(([lang, voices]) => ({ lang, label: label(lang), voices: [...voices].sort((a, b) => a.name.localeCompare(b.name)) }))
    .sort((a, b) => (a.lang === want ? -1 : b.lang === want ? 1 : a.label.localeCompare(b.label)));
}

export const NO_ENGINE = "Reading aloud needs a speech engine; this computer's webview has none.";
