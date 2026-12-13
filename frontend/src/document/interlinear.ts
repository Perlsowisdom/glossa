// The interlinear display of a Bible tab (docs/adr/0022): each tagged word is a stack of lines, in the order of the
// original, drawn from the words' attributes (markup.ts, interlinearwords.ts). It is a way of drawing a verse, not a
// module kind: document/bible.ts chooses it for a tab whose Bible has the original words.
//
// The lines under the original are drawn with CSS (content: attr(data-text)), so the verse's text, as the browser
// selects and copies it, and as highlights count characters in it, is the original words and nothing else.
// A stack is also a button: a click looks the word up in the Word tool (bible.ts).

import { h } from "../dom";
import { Edition, RunItem, Stack, isRtl, runOf, scriptLang, stackLabel, verseDirection } from "../interlinearwords";
import { Lines, savedEdition, savedLines } from "../interlinearwords";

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
