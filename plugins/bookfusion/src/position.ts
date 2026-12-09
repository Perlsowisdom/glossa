// The reading position, both ways. Each side's position carries a time; the newer one wins. What the two sides looked like at the last
// sync is kept on the book's link (`pos`), so a move the plugin made itself is not sent straight back, and nothing is moved when neither
// side changed. A move into Glossa goes through glossa.reading.setPosition, which follows into an open book only if the person has not
// moved since, so nothing jumps while they read.

import { authed, bad } from "./api";
import { BookLink } from "./state";

interface Place { spine?: number; cfi?: string; page?: number }

const keyOf = (p: Place): string => `${p.spine ?? ""}|${p.cfi ?? ""}|${p.page ?? ""}`;

const when = (iso: unknown): number => {
  const t = Date.parse(String(iso || ""));
  return Number.isFinite(t) ? t : 0;
};

export interface PositionOutcome { pulled: boolean; pushed: boolean }

export async function syncPosition(b: BookLink, tk: string): Promise<PositionOutcome> {
  const none: PositionOutcome = { pulled: false, pushed: false };
  const r = await authed("GET", `/api/user/books/${encodeURIComponent(b.bfId)}/reading_position`, undefined, tk);
  if (r.status !== 404 && !r.ok) throw bad(r, "BookFusion didn’t give the reading position");
  const theirs = r.ok && r.json && typeof r.json === "object" ? r.json : null;
  const ours = await glossa.reading.position(b.bookId);

  const bPlace: Place | null = theirs && theirs.chapter_index !== undefined && theirs.chapter_index !== null
    ? (b.fmt === "pdf" ? { page: Number(theirs.chapter_index) } : { spine: Number(theirs.chapter_index), cfi: theirs.cfi ? String(theirs.cfi) : undefined })
    : null;
  const bT = theirs ? when(theirs.updated_at) : 0;
  const gPlace: Place | null = ours ? (b.fmt === "pdf" || ours.format === "pdf" ? { page: ours.page } : { spine: ours.spine, cfi: ours.cfi }) : null;
  const gT = ours ? ours.updatedAt : 0;
  if (!bPlace && !gPlace) return none;

  const st = b.pos;
  if (bPlace && gPlace && keyOf(bPlace) === keyOf(gPlace)) {
    b.pos = { key: keyOf(gPlace), g: gT, b: bT };
    return none;
  }
  const gChanged = !!gPlace && (!st || gT !== st.g || keyOf(gPlace) !== st.key);
  const bChanged = !!bPlace && (!st || bT !== st.b);
  let pull: boolean;
  if (!gPlace) pull = true;
  else if (!bPlace) pull = false;
  else if (gChanged && !bChanged) pull = false;
  else if (bChanged && !gChanged) pull = true;
  else if (!gChanged && !bChanged) return none;
  else pull = bT > gT; // both moved: the newer one wins

  if (pull && bPlace) {
    const to = b.fmt === "pdf" ? { page: bPlace.page } : { spine: bPlace.spine, cfi: bPlace.cfi };
    await glossa.reading.setPosition(b.bookId, to);
    // Glossa may write the place a little differently (its own CFI for the paragraph), so what is remembered is what Glossa now holds.
    const now = await glossa.reading.position(b.bookId);
    const mine: Place = now ? (b.fmt === "pdf" || now.format === "pdf" ? { page: now.page } : { spine: now.spine, cfi: now.cfi }) : bPlace;
    b.pos = { key: keyOf(mine), g: now ? now.updatedAt : 0, b: bT };
    return { pulled: true, pushed: false };
  }
  if (!pull && gPlace) {
    const sent = new Date(gT || Date.now()).toISOString();
    const body = b.fmt === "pdf" ? { chapter_index: gPlace.page ?? 0, updated_at: sent } : { chapter_index: gPlace.spine ?? 0, cfi: gPlace.cfi || "", updated_at: sent };
    const w = await authed("POST", `/api/user/books/${encodeURIComponent(b.bfId)}/reading_position`, body, tk);
    if (!w.ok) throw bad(w, "BookFusion didn’t take the reading position");
    b.pos = { key: keyOf(gPlace), g: gT, b: when(w.json && w.json.updated_at) || gT };
    return { pulled: false, pushed: true };
  }
  return none;
}
