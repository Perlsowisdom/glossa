// Reading time and following a moved place for the open book panes (the rules are in readingrules.ts). The core keeps the time; this
// only says "a book is being read" every few seconds, and never says what is read.

import { onEvent, run } from "../api";
import type { BookCtx } from "./bookctx";
import { BEAT_EVERY, OpenBook, beatTarget, shouldFollow } from "./readingrules";
import { show } from "./bookpaging";

const live = new Set<BookCtx>();
let lastActive = 0;
let started = false;

function start() {
  if (started) return;
  started = true;
  const touch = () => { lastActive = Date.now(); };
  for (const ev of ["pointermove", "pointerdown", "keydown", "wheel", "touchstart"]) document.addEventListener(ev, touch, { capture: true, passive: true });
  document.addEventListener("scroll", touch, { capture: true, passive: true });
  window.setInterval(beat, BEAT_EVERY);
  onEvent("book:moved", (d) => moved(d as MovedEvent));
}

function beat() {
  const books: OpenBook[] = [];
  for (const c of live) if (c.alive && c.book) books.push({ itemId: c.book.item_id, touched: c.touched });
  const focused = document.hasFocus() && document.visibilityState === "visible";
  const id = beatTarget(Date.now(), lastActive, focused, books);
  if (id) run("book.reading_beat", { item_id: id }).catch(() => {});
}

interface MovedEvent { item_id: string; section: number; para?: number; asked_at: number }

// moved follows a plugin's move in the panes showing that book, unless the person moved there after the plugin asked.
function moved(ev: MovedEvent) {
  for (const c of live) {
    if (!c.alive || !c.book || c.book.item_id !== ev.item_id || !shouldFollow(c.lastMoved, ev.asked_at)) continue;
    if (ev.section < 1 || ev.section > c.book.sections) continue;
    void show(c, ev.section, ev.para ? { para: ev.para } : {});
  }
}

// trackReading counts the pane's book as open for as long as the pane lives, and notes when the person uses it.
export function trackReading(c: BookCtx): () => void {
  start();
  live.add(c);
  const touch = () => { c.touched = Date.now(); };
  for (const ev of ["pointerdown", "keydown", "wheel", "touchstart"]) c.el.addEventListener(ev, touch, { capture: true, passive: true });
  return () => live.delete(c);
}
