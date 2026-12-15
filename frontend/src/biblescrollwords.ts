// Continuous scrolling in a Bible pane: which chapter comes next, which loaded chapter is the one being read, and which far
// ones to let go. The pane (document/bible.ts) does the drawing; this is the arithmetic, so it can be tested.

import { Book, neighbourChapters } from "./helpers";

// neighbourIn is the chapter before or after the one a verse is in, as a reference ("John 3"), crossing books. It is null at
// the end of the canon and where the next book is not in the Bibles shown (have: their OSIS book IDs; null for no limit).
export function neighbourIn(id: number, dir: 1 | -1, books: Book[], have: Set<string> | null): string | null {
  const ref = neighbourChapters(id, books)[dir > 0 ? "next" : "prev"];
  if (!ref) return null;
  return have && !have.has(ref.split(" ")[0]) ? null : ref;
}

// readingAt is the index of the chapter being read: the last one whose top is at or above the reading line (a point partway
// down the pane), or the first when none is. tops are the chapters' tops in order.
export function readingAt(tops: number[], line: number): number {
  let at = 0;
  for (let i = 0; i < tops.length; i++) {
    if (tops[i] <= line) at = i;
    else break;
  }
  return at;
}

export interface Span { top: number; bottom: number }

// farFrom says which loaded chapters to unload: those wholly further than `far` pixels beyond the pane's edges, never the one
// being read and never so many that fewer than `keep` remain. It returns indexes into spans, which are in order.
export function farFrom(spans: Span[], view: Span, far: number, reading: number, keep = 4): number[] {
  const out: number[] = [];
  let left = spans.length;
  for (let i = 0; i < spans.length && left > keep; i++) {
    if (i === reading || spans[i].bottom > view.top - far) break;
    out.push(i);
    left--;
  }
  const back: number[] = [];
  for (let i = spans.length - 1; i >= 0 && left > keep; i--) {
    if (i === reading || spans[i].top < view.bottom + far) break;
    back.push(i);
    left--;
  }
  return [...out, ...back.reverse()];
}
