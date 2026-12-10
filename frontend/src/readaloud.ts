// Read aloud: the computer's own voices, through the Web Speech API (speechSynthesis) in the webview. Nothing
// is downloaded or sent anywhere; online voices some browsers list are never used (speechwords.ts localVoices).
// A pane's document (a Bible, a book, a note) offers a SpeechSource; this file reads it one verse or paragraph
// at a time, highlights and scrolls to the one being read, turns the chapter or section when it reaches the end,
// and stops cleanly. Only one thing is ever read at once. The choosing is in speechwords.ts (tested).

import { h } from "./dom";
import { icon } from "./icons";
import { openPopover } from "./popover";
import {
  NO_ENGINE, Piece, SpeechPrefs, Unit, chooseVoice, chunks, continueAfter, firstVisibleIndex, normalizeSpeech, pauseAfter,
  startPlan, step, unitText,
} from "./speechwords";

export interface SpeechUnit extends Unit { el: HTMLElement }

export interface SpeechSource {
  el: HTMLElement; // the document's element: when it is gone or hidden, reading stops
  units(): SpeechUnit[]; // what can be read now, in order
  more?(): Promise<boolean>; // turn to the next chapter or section; true when there is new text
  nothing?(): string; // what to say when there is nothing to read here (a PDF's pages are pictures)
  lang?(): string; // the text's language, to choose a voice
  label: string; // what is read, for the controls ("this chapter")
}

export type SpeechState = "idle" | "playing" | "paused";

// Settings, kept on this device --------------------------------------------------------------------------

const KEY = "glossa.speech";
export const speechPrefs: SpeechPrefs = (() => {
  try { return normalizeSpeech(JSON.parse(localStorage.getItem(KEY) ?? "null")); } catch { return normalizeSpeech(null); }
})();

export function setSpeechPrefs(patch: Partial<SpeechPrefs>): void {
  Object.assign(speechPrefs, normalizeSpeech({ ...speechPrefs, ...patch }));
  try { localStorage.setItem(KEY, JSON.stringify(speechPrefs)); } catch { /* storage full or blocked: kept for this run */ }
  document.dispatchEvent(new Event("glossa:speech-prefs"));
}

// The engine ----------------------------------------------------------------------------------------------

type Synth = SpeechSynthesis;
const synth = (): Synth | null => {
  const s = (window as unknown as { speechSynthesis?: Synth }).speechSynthesis;
  return s && typeof s.speak === "function" && typeof (window as unknown as { SpeechSynthesisUtterance?: unknown }).SpeechSynthesisUtterance === "function" ? s : null;
};

// systemVoices: the voices made on this computer (an engine may list none until it has loaded them).
export function systemVoices(): SpeechSynthesisVoice[] {
  const s = synth();
  if (!s) return [];
  return s.getVoices().filter((v) => v.localService !== false);
}

// voicesReady waits a moment for the voice list to load. It resolves with the voices (none when there is no engine).
export function voicesReady(wait = 1500): Promise<SpeechSynthesisVoice[]> {
  const s = synth();
  if (!s) return Promise.resolve([]);
  if (systemVoices().length) return Promise.resolve(systemVoices());
  return new Promise((done) => {
    let finished = false;
    const end = () => {
      if (finished) return;
      finished = true;
      clearTimeout(t);
      s.removeEventListener?.("voiceschanged", end);
      done(systemVoices());
    };
    const t = setTimeout(end, wait);
    s.addEventListener?.("voiceschanged", end);
  });
}

let source: SpeechSource | null = null;
let units: SpeechUnit[] = [];
let at = -1;
let parts: string[] = [];
let partAt = 0;
let state: SpeechState = "idle";
let token = 0; // a new read, a stop or a move makes the earlier utterances' callbacks do nothing
let pauseTimer = 0;
let lit: HTMLElement | null = null;
let selectedSource: () => SpeechSource | null = () => null;

const notify = () => document.dispatchEvent(new Event("glossa:speech"));

export const speechState = (): SpeechState => state;
export const speaking = (s: SpeechSource | null | undefined): boolean => !!s && s === source && state !== "idle";
export const currentUnit = (): SpeechUnit | null => (state === "idle" ? null : units[at] ?? null);

function light(el: HTMLElement | null) {
  if (lit && lit !== el) lit.classList.remove("reading-now");
  lit = el;
  if (el) el.classList.add("reading-now");
}

function scrollParent(el: HTMLElement): HTMLElement {
  for (let p = el.parentElement; p; p = p.parentElement) {
    const o = getComputedStyle(p).overflowY;
    if ((o === "auto" || o === "scroll") && p.scrollHeight > p.clientHeight) return p;
  }
  return document.documentElement;
}

function viewport(el: HTMLElement): { top: number; bottom: number } {
  const p = scrollParent(el);
  const r = p === document.documentElement ? { top: 0, bottom: window.innerHeight } : p.getBoundingClientRect();
  return { top: r.top, bottom: r.bottom };
}

function bring(el: HTMLElement) {
  const v = viewport(el);
  const r = el.getBoundingClientRect();
  if (r.top < v.top + 4 || r.bottom > v.bottom - 4) el.scrollIntoView({ block: "center" });
}

// stop ends reading at once: the voice is silenced, the highlight is taken off, and nothing carries on.
export function stopReading(): void {
  token++;
  clearTimeout(pauseTimer);
  const s = synth();
  if (state !== "idle") try { s?.cancel(); } catch { /* the engine is gone */ }
  state = "idle";
  light(null);
  source = null;
  units = [];
  at = -1;
  parts = [];
  notify();
}

// stopIf stops only when this document is the one being read (its pane closed, its page turned away).
export function stopIf(s: SpeechSource | null | undefined): void {
  if (s && s === source) stopReading();
}

function stillThere(): boolean {
  return !!source && source.el.isConnected && source.el.offsetParent !== null;
}

function voiceFor(): SpeechSynthesisVoice | null {
  return chooseVoice(systemVoices(), speechPrefs.voice, source?.lang?.() ?? "", navigator.language || "");
}

function utter(text: string, onend: () => void, onfail: (e: string) => void, lang = ""): void {
  const s = synth()!;
  const Utt = (window as unknown as { SpeechSynthesisUtterance: new (t: string) => SpeechSynthesisUtterance }).SpeechSynthesisUtterance;
  const u = new Utt(text);
  const v = voiceFor();
  if (v) { u.voice = v; u.lang = v.lang; } else if (lang) u.lang = lang;
  u.rate = speechPrefs.rate;
  const mine = token;
  u.onend = () => { if (mine === token && state === "playing") onend(); };
  u.onerror = (e) => {
    const code = (e as SpeechSynthesisErrorEvent).error;
    if (mine !== token || code === "canceled" || code === "interrupted") return;
    onfail(String(code || "error"));
  };
  s.speak(u);
}

function say() {
  if (state !== "playing" || !source) return;
  if (partAt >= parts.length) return void finishUnit();
  utter(parts[partAt], () => { partAt++; say(); }, (e) => failed(e), source.lang?.() ?? "");
}

function failed(code: string) {
  stopReading();
  document.dispatchEvent(new CustomEvent("glossa:speech-error", { detail: { code } }));
}

function finishUnit() {
  const u = units[at];
  const wait = u ? pauseAfter(u.kind) : 0;
  const mine = token;
  if (!wait) return void advance(1);
  pauseTimer = window.setTimeout(() => { if (mine === token && state === "playing") advance(1); }, wait);
}

function speakUnit(i: number, offset = 0) {
  if (!source) return;
  if (!stillThere()) return stopReading();
  if (!units[i]?.el.isConnected) {
    // The text was drawn again (a Bible was changed, a highlight made): take the units again, keeping the place.
    const was = units[i]?.key;
    units = source.units();
    if (was !== undefined) {
      const j = units.findIndex((u) => u.key === was);
      i = j < 0 ? Math.min(i, units.length - 1) : j;
    }
    if (!units.length) return stopReading();
  }
  const mine = ++token;
  clearTimeout(pauseTimer);
  try { synth()?.cancel(); } catch { /* the engine is gone */ }
  at = i;
  const u = units[i];
  light(u.el);
  bring(u.el);
  parts = chunks(offset ? u.text.slice(offset) : u.text);
  partAt = 0;
  state = "playing";
  notify();
  if (!parts.length) return void (mine === token && advance(1));
  // Some engines drop a speak() sent in the same turn as a cancel(); one turn later is safe.
  setTimeout(() => { if (mine === token && state === "playing") say(); }, 0);
}

// advance moves by n units, turning the chapter or section at the end and stopping at the end of the book.
function advance(n: number) {
  if (!source) return;
  const r = step(at, n, units.length);
  if (r.past === 0) return speakUnit(r.index);
  if (r.past === -1) return speakUnit(0);
  void turn();
}

async function turn() {
  const s = source;
  const mine = token;
  if (!s) return;
  const last = units[at]?.key;
  light(units[at]?.el ?? null);
  if (!s.more) return stopReading();
  let ok = false;
  try { ok = await s.more(); } catch { ok = false; }
  if (mine !== token || s !== source) return;
  if (!ok) return stopReading();
  units = s.units();
  const i = continueAfter(units, last);
  if (i < 0 || !units.length) return stopReading();
  speakUnit(i);
}

// speechRedrawn: the document drew its text again while being read; the highlight goes back on the unit being read.
export function speechRedrawn(s: SpeechSource): void {
  if (s !== source || state === "idle") return;
  const key = units[at]?.key;
  units = s.units();
  const j = key === undefined ? at : units.findIndex((u) => u.key === key);
  if (j >= 0 && j < units.length) { at = j; light(units[j].el); }
}

// startReading reads a document from the selection in it, else from the top of what is on screen.
export async function startReading(s: SpeechSource): Promise<boolean> {
  stopReading(); // a new read: the earlier voice is silenced first
  const mine = token;
  const voices = await voicesReady();
  if (mine !== token) return false;
  if (!synth() || !voices.length) {
    document.dispatchEvent(new CustomEvent("glossa:speech-error", { detail: { code: "none" } }));
    return false;
  }
  const us = s.units();
  if (!us.length) {
    document.dispatchEvent(new CustomEvent("glossa:speech-error", { detail: { code: "empty", text: s.nothing?.() } }));
    return false;
  }
  source = s;
  units = us;
  const sel = window.getSelection();
  let selection: { index: number; text: string } | null = null;
  if (sel && !sel.isCollapsed && sel.rangeCount) {
    const r = sel.getRangeAt(0);
    const i = us.findIndex((u) => u.el.contains(r.startContainer) || (r.startContainer.contains?.(u.el) && r.intersectsNode(u.el)));
    if (i >= 0) selection = { index: i, text: sel.toString() };
  }
  const v = viewport(us[0].el);
  const first = firstVisibleIndex(us.map((u) => u.el.getBoundingClientRect()), v.top, v.bottom);
  const plan = startPlan(us, selection, first);
  if (plan.index < 0) return stopReading(), false;
  state = "playing";
  speakUnit(plan.index, plan.offset);
  return true;
}

// toggleReading: start reading this document; or pause or resume it when it is the one being read.
export async function toggleReading(s: SpeechSource): Promise<void> {
  if (s === source && state === "playing") {
    try { synth()?.pause(); } catch { /* the engine is gone */ }
    state = "paused";
    notify();
  } else if (s === source && state === "paused") {
    state = "playing";
    try { synth()?.resume(); } catch { /* the engine is gone */ }
    notify();
  } else {
    await startReading(s);
  }
}

// moveReading goes to the next or previous verse or paragraph of what is being read.
export function moveReading(by: 1 | -1): void {
  if (!source || state === "idle") return;
  advance(by);
}

// The engine's own sample: this is how a voice sounds, for Settings.
export async function testVoice(): Promise<boolean> {
  stopReading();
  const voices = await voicesReady();
  if (!synth() || !voices.length) return false;
  const v = chooseVoice(voices, speechPrefs.voice, "", navigator.language || "");
  const Utt = (window as unknown as { SpeechSynthesisUtterance: new (t: string) => SpeechSynthesisUtterance }).SpeechSynthesisUtterance;
  const u = new Utt("This is how this voice sounds. The Lord is my shepherd; I shall not want.");
  if (v) { u.voice = v; u.lang = v.lang; }
  u.rate = speechPrefs.rate;
  synth()!.cancel();
  synth()!.speak(u);
  return true;
}

// Stopping ---------------------------------------------------------------------------------------------------
// Reading stops when the pane closes or its document goes (the document calls stopIf), when another pane or tab
// is chosen, when the app is hidden or left, and when anything else is read.

export function watchSelected(fn: () => SpeechSource | null): void {
  selectedSource = fn;
}

// Choosing another pane, or another tab in this one, stops it. (A note read from its own page's ⋯ menu is not in the grid;
// it stops when its page is no longer showing, see stillThere.)
// (Guarded: the pure tests import files that import this one, in a place with no page.)
const inPage = typeof document !== "undefined";
if (inPage) {
  document.addEventListener("glossa:pane-changed", () => {
    if (state === "idle" || !source) return;
    if (!source.el.isConnected || (source.el.closest(".grid-pane") && selectedSource() !== source)) stopReading();
  });
  document.addEventListener("visibilitychange", () => { if (document.hidden) stopReading(); });
  window.addEventListener("pagehide", () => stopReading());
  window.addEventListener("hashchange", () => setTimeout(() => { if (state !== "idle" && !stillThere()) stopReading(); }, 0));
}

// Reading the page -------------------------------------------------------------------------------------------

// What is on the page but not read: verse numbers, footnote markers and their notes, hidden text, pictures, buttons.
const SKIP = ".vnum, sup, sub.fn, .fn, .footnote, .noteref, [role='doc-noteref'], [role='doc-footnote'], [aria-hidden='true'], .sr-only, script, style, svg, img, button, .attribution, a[href^='#fn'], a[href^='#note'], a[href^='#ftn'], a[href^='#en-']";

// piecesOf lists an element's text in pieces, the skipped ones marked.
export function piecesOf(root: Element, skip = SKIP): Piece[] {
  const out: Piece[] = [];
  const walk = (n: Node, skipped: boolean) => {
    if (n.nodeType === 3) return void out.push({ text: n.nodeValue ?? "", skip: skipped });
    if (n.nodeType !== 1) return;
    const e = n as Element;
    const s = skipped || (e !== root && e.matches(skip));
    for (const k of e.childNodes) walk(k, s);
  };
  walk(root, false);
  return out;
}

export const textOfElement = (e: Element, skip?: string): string => unitText(piecesOf(e, skip));

export const BLOCKS = "h1,h2,h3,h4,h5,h6,p,li,blockquote,pre,dt,dd,figcaption,td,th";

// blockUnits turns the paragraphs, list items and headings inside root into units (the innermost block of each).
export function blockUnits(root: Element, headingText: (t: string) => string = (t) => t): SpeechUnit[] {
  const out: SpeechUnit[] = [];
  for (const e of root.querySelectorAll<HTMLElement>(BLOCKS)) {
    if (e.querySelector(BLOCKS) || e.closest(SKIP)) continue;
    const heading = /^H[1-6]$/.test(e.tagName);
    const text = heading ? headingText(textOfElement(e)) : textOfElement(e);
    if (text) out.push({ el: e, kind: heading ? "heading" : "para", text });
  }
  return out;
}

// The controls ------------------------------------------------------------------------------------------------

function iconBtn(name: string, label: string, onclick: () => void, extra: Record<string, unknown> = {}): HTMLButtonElement {
  return h("button", { type: "button", class: "icon-btn", "aria-label": label, title: label, ...extra, onclick }, icon(name));
}

// say a short message under a button: no speech engine, nothing to read.
export function speechNotice(anchor: HTMLElement, text: string): void {
  openPopover(anchor, h("div", { class: "pop-body speech-notice", role: "status" }, h("p", {}, text)), { label: "Read aloud", side: "below" });
}

export const NOTICES: Record<string, string> = {
  none: NO_ENGINE,
  empty: "There is nothing here to read aloud.",
};

// speechControls is the group in the top bar: Read aloud (and pause), and while reading Previous, Stop and Next.
export function speechControls(get: () => SpeechSource | null): HTMLElement {
  const play: HTMLButtonElement = iconBtn("play", "Read aloud", () => {
    const s = get();
    if (!s) return;
    if (!engineKnownMissing || speechState() !== "idle") void toggleReading(s).then(sync);
    else speechNotice(play, NO_ENGINE);
  }, { "aria-keyshortcuts": "Alt+R", "data-speak": "play" });
  const prev = iconBtn("skipprev", "Previous verse or paragraph", () => moveReading(-1), { "data-speak": "prev", "aria-keyshortcuts": "Alt+Shift+ArrowUp" });
  const stop = iconBtn("stop", "Stop reading", () => stopReading(), { "data-speak": "stop", "aria-keyshortcuts": "Alt+Shift+R" });
  const next = iconBtn("skipnext", "Next verse or paragraph", () => moveReading(1), { "data-speak": "next", "aria-keyshortcuts": "Alt+Shift+ArrowDown" });
  const el = h("div", { class: "speak-bar", role: "group", "aria-label": "Read aloud" }, prev, play, stop, next);

  function sync() {
    const s = get();
    const mine = speaking(s);
    const st = mine ? speechState() : "idle";
    play.replaceChildren(icon(st === "playing" ? "pause" : "play"));
    const label = st === "playing" ? "Pause reading" : st === "paused" ? "Resume reading" : engineKnownMissing ? NO_ENGINE : `Read aloud (Alt+R)`;
    play.setAttribute("aria-label", st === "idle" && engineKnownMissing ? "Read aloud: no speech engine" : label);
    play.title = label;
    play.setAttribute("aria-pressed", String(st === "playing"));
    play.classList.toggle("on", st !== "idle");
    play.toggleAttribute("aria-disabled", st === "idle" && engineKnownMissing);
    for (const b of [prev, stop, next]) b.hidden = !mine;
    el.dataset.state = st;
  }
  const on = () => sync();
  document.addEventListener("glossa:speech", on);
  document.addEventListener("glossa:engine", on);
  const onErr = (e: Event) => {
    if (!get() || !el.isConnected || el.offsetParent === null) return;
    const d = (e as CustomEvent<{ code: string; text?: string }>).detail;
    speechNotice(play, d.text ?? NOTICES[d.code] ?? "The voice stopped. Choose another in Settings, under Reading, Read aloud.");
  };
  document.addEventListener("glossa:speech-error", onErr);
  void probeEngine();
  sync();
  return el;
}

// Whether this webview has a speech engine at all, learnt once, so the button can say so before it is pressed.
let engineKnownMissing = false;
let probed = false;
export async function probeEngine(): Promise<boolean> {
  const v = await voicesReady();
  const missing = !synth() || v.length === 0;
  if (!probed || missing !== engineKnownMissing) {
    probed = true;
    engineKnownMissing = missing;
    document.dispatchEvent(new Event("glossa:engine"));
  }
  return !missing;
}
export const engineMissing = () => engineKnownMissing;
export async function recheckEngine(): Promise<boolean> {
  probed = false;
  return probeEngine();
}

// Keys: Alt+R reads, pauses and resumes the selected pane's document; Alt+Shift+R stops; Alt+Shift+Down and Up move
// to the next and previous verse or paragraph while reading.
if (inPage) document.addEventListener("keydown", (e) => {
  if (!e.altKey || e.ctrlKey || e.metaKey) return;
  if (e.code === "KeyR") {
    e.preventDefault();
    if (e.repeat) return;
    if (e.shiftKey) return stopReading();
    const s = state !== "idle" ? source : selectedSource();
    if (!s) return;
    if (engineKnownMissing && state === "idle") {
      const a = document.querySelector<HTMLElement>(".speak-bar [data-speak=play]");
      if (a) speechNotice(a, NO_ENGINE);
      return;
    }
    void toggleReading(s);
  } else if (e.shiftKey && (e.key === "ArrowDown" || e.key === "ArrowUp") && state !== "idle") {
    e.preventDefault();
    moveReading(e.key === "ArrowDown" ? 1 : -1);
  }
}, true);
