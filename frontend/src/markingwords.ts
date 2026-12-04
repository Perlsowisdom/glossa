// Rules for marking text, kept apart from the DOM so they are tested (markingwords.test.ts): the
// six highlight colours and how a style names a colour and a mark (solid, underline, strikethrough or
// outline), which highlights a new one replaces, and where the floating selection toolbar goes.

export type Colour = "yellow" | "green" | "blue" | "pink" | "purple" | "orange";

export const COLOURS: { id: Colour; label: string }[] = [
  { id: "yellow", label: "Yellow" }, { id: "green", label: "Green" }, { id: "blue", label: "Blue" },
  { id: "pink", label: "Pink" }, { id: "purple", label: "Purple" }, { id: "orange", label: "Orange" },
];

// How a highlight is drawn: a solid background, or one of three lines in the colour.
export type Look = "solid" | "underline" | "strikethrough" | "outline";

export const LOOKS: { id: Exclude<Look, "solid">; label: string }[] = [
  { id: "underline", label: "Underline" }, { id: "strikethrough", label: "Strikethrough" }, { id: "outline", label: "Outline" },
];

export interface Style {
  colour: Colour;
  look: Look;
}

// parseStyle reads a stored style: "green", "green-underline", "green-strikethrough", "green-outline", or the
// older "underline" (yellow).
export function parseStyle(style: string): Style {
  if (style === "underline") return { colour: "yellow", look: "underline" };
  const look = LOOKS.find((l) => style.endsWith(`-${l.id}`))?.id ?? "solid";
  const c = (look === "solid" ? style : style.slice(0, style.length - look.length - 1)) as Colour;
  return { colour: COLOURS.some((x) => x.id === c) ? c : "yellow", look };
}

export function styleOf(s: Style): string {
  return s.look === "solid" ? s.colour : `${s.colour}-${s.look}`;
}

// hlClasses are the classes that draw a highlight of a style.
export function hlClasses(style: string): string[] {
  const s = parseStyle(style);
  const mark = { solid: "", underline: "hl-u", strikethrough: "hl-s", outline: "hl-o" }[s.look];
  return mark ? ["hl", `hl-${s.colour}`, mark] : ["hl", `hl-${s.colour}`];
}

// lookWord names a mark in words for lists ("" for a solid one).
export function lookWord(look: Look): string {
  return look === "solid" ? "" : look;
}

// replaced lists the verse highlights a new one over a..b takes the place of: those wholly inside it.
export function replaced<T extends { id: string; verse_start?: number; verse_end?: number }>(list: T[], a: number, b: number): T[] {
  return list.filter((x) => x.verse_start !== undefined && x.verse_end !== undefined && x.verse_start >= a && x.verse_end <= b);
}

export interface Box { left: number; top: number; width: number; height: number }

// toolbarPlace puts a toolbar of size bar just above the target, centred on it, kept inside the
// view with a margin; when there is no room above it goes just below.
export function toolbarPlace(target: Box, bar: { width: number; height: number }, view: { width: number; height: number }, gap = 8, margin = 8): { left: number; top: number; below: boolean } {
  const centre = target.left + target.width / 2;
  const left = Math.round(Math.min(Math.max(margin, centre - bar.width / 2), Math.max(margin, view.width - bar.width - margin)));
  const above = target.top - gap - bar.height;
  if (above >= margin) return { left, top: Math.round(above), below: false };
  const below = Math.min(target.top + target.height + gap, view.height - bar.height - margin);
  return { left, top: Math.round(Math.max(margin, below)), below: true };
}

// wordAround finds the word in text that covers offset: letters, marks, digits and inner
// apostrophes or hyphens. It returns [start, end), or null between words.
export function wordAround(text: string, offset: number): [number, number] | null {
  const isWord = (ch: string) => /[\p{L}\p{M}\p{N}]/u.test(ch);
  const inner = (i: number) => /['’-]/.test(text[i] ?? "") && isWord(text[i - 1] ?? "") && isWord(text[i + 1] ?? "");
  let at = offset;
  if (!isWord(text[at] ?? "") && !inner(at)) {
    if (at > 0 && isWord(text[at - 1])) at -= 1;
    else return null;
  }
  let a = at;
  let b = at;
  while (a > 0 && (isWord(text[a - 1]) || inner(a - 1))) a--;
  while (b < text.length && (isWord(text[b]) || inner(b))) b++;
  return a < b ? [a, b] : null;
}
