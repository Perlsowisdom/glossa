// Reading time. Glossa keeps reading sessions on this computer and sends them nowhere on its own; this plugin sends them to BookFusion
// only when the person turned on "Send reading time to BookFusion" in its card, which is off until they do. Only books linked to BookFusion
// are reported, and only reading after the switch was turned on. A session that is still growing is reported again for what it grew by.

import { authed, bad } from "./api";
import { BookLink, get, put, readingTimeOn } from "./state";

const KEEP_MS = 14 * 24 * 3600 * 1000;

// Returns how many seconds were sent.
export async function sendReadingTime(books: BookLink[], tk: string): Promise<number> {
  if (!(await readingTimeOn())) {
    await put("rtFrom", 0);
    await put("rtOffAt", Date.now());
    return 0;
  }
  let from = Number(await get<number>("rtFrom")) || 0;
  if (!from) {
    from = Number(await get<number>("rtOffAt")) || Date.now();
    await put("rtFrom", from);
  }
  const bf = new Map(books.map((b) => [b.bookId, b.bfId]));
  const sessions = await glossa.reading.sessions({ since: Math.max(from, Date.now() - KEEP_MS) });
  const sent = ((await get<Record<string, number>>("rt")) || {}) as Record<string, number>;
  const records: Record<string, unknown>[] = [];
  const after: Record<string, number> = {};
  for (const s of sessions) {
    after[s.id] = sent[s.id] || 0;
    const book = bf.get(s.bookId);
    const extra = s.seconds - after[s.id];
    if (!book || extra < 1) continue;
    const apiId = /^\d+$/.test(book) ? Number(book) : book;
    records.push({
      book_id: apiId, started_at: new Date(after[s.id] ? s.end - extra * 1000 : s.start).toISOString(), ended_at: new Date(s.end).toISOString(), duration: Math.round(extra),
    });
    after[s.id] = s.seconds;
  }
  if (!records.length) return 0;
  const r = await authed("POST", "/api/user/reading/track", { records }, tk);
  if (!r.ok) throw bad(r, "BookFusion didn’t take the reading time");
  await put("rt", after);
  return records.reduce((n, x) => n + Number(x.duration), 0);
}
