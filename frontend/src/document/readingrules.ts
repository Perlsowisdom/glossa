// The rules for when reading counts and when a moved place is followed. They are plain functions so they can be tested;
// bookreading.ts applies them to the open book panes.

// BEAT_EVERY is how often an open book that is being read sends a beat (the core counts the time between beats). It stays well
// under the core's 45-second gap.
export const BEAT_EVERY = 15_000;

// IDLE_AFTER is how long without the mouse, keys, scrolling or touch before the person is no longer counted as reading.
export const IDLE_AFTER = 3 * 60_000;

export interface OpenBook {
  itemId: string;
  touched: number; // when the person last used this book's pane (0 = never)
}

// beatTarget says which book to send a beat for, or null for none. Reading counts only while the window has focus and is shown and
// the person did something in the last few minutes; of several open books it is the one used last (or the only one).
export function beatTarget(now: number, lastActive: number, focused: boolean, books: OpenBook[]): string | null {
  if (!focused || books.length === 0 || now - lastActive > IDLE_AFTER) return null;
  if (books.length === 1) return books[0].itemId;
  let best: OpenBook | null = null;
  for (const b of books) if (b.touched > 0 && (!best || b.touched > best.touched)) best = b;
  return best?.itemId ?? null;
}

// shouldFollow says whether an open book goes to a place a plugin moved it to: only if the person has not moved since the plugin
// asked. Otherwise the person's own place stands, and it is saved over the plugin's.
export function shouldFollow(lastMoved: number, askedAt: number): boolean {
  return lastMoved <= askedAt;
}
