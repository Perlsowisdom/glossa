// The plain words around a plugin's sync: the button, when it last ran, and what the person may choose for an
// item that needs them. Pure, so the words are tested without the interface.

export interface SyncConflict { source: string; kind: string; item_id: string; title: string; glossa_excerpt: string; theirs_excerpt: string; removed?: boolean; choices?: Partial<Record<Choice["choice"], { label: string; hint?: string }>> }

export const syncButton = (name: string): string => `Sync with ${name} now`;

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

// lastSynced: "Last synced: just now", "3 minutes ago", "2 hours ago", "yesterday at 14:05" or a date. at is Unix
// milliseconds, 0 when it never ran. fmt formats the clock time and the date (the browser's own by default).
export function lastSynced(at: number, now: number, fmt: { time(d: Date): string; date(d: Date): string } = browserFormat): string {
  if (!at) return "Not synced yet.";
  const ago = Math.max(0, now - at);
  if (ago < MINUTE) return "Last synced: just now";
  if (ago < HOUR) {
    const m = Math.floor(ago / MINUTE);
    return `Last synced: ${m} ${m === 1 ? "minute" : "minutes"} ago`;
  }
  const d = new Date(at);
  const today = new Date(now);
  const sameDay = d.toDateString() === today.toDateString();
  if (sameDay) {
    const h = Math.floor(ago / HOUR);
    return `Last synced: ${h} ${h === 1 ? "hour" : "hours"} ago`;
  }
  const yesterday = new Date(now - DAY).toDateString() === d.toDateString();
  return yesterday ? `Last synced: yesterday at ${fmt.time(d)}` : `Last synced: ${fmt.date(d)} at ${fmt.time(d)}`;
}

const browserFormat = {
  time: (d: Date) => d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }),
  date: (d: Date) => d.toLocaleDateString([], { day: "numeric", month: "long", year: "numeric" }),
};

export interface Choice { choice: "glossa" | "theirs" | "both"; label: string; hint: string }

// choicesFor: the usual three for an item that changed on both sides; for an item whose page is gone, "Send again"
// or "Unlink", and nothing is deleted either way.
export function choicesFor(c: Pick<SyncConflict, "removed" | "choices">, name: string): Choice[] {
  return usualChoices(c, name).map((o) => {
    const w = c.removed ? undefined : c.choices?.[o.choice]; // a connection words its own choices when the usual ones do not fit it
    return w?.label ? { choice: o.choice, label: w.label, hint: w.hint ?? o.hint } : o;
  });
}

function usualChoices(c: Pick<SyncConflict, "removed">, name: string): Choice[] {
  if (c.removed) {
    return [
      { choice: "glossa", label: "Send again", hint: `Makes a new page in ${name} from what is here.` },
      { choice: "theirs", label: "Unlink", hint: "Keeps this note or sermon as it is and stops matching it with the page." },
    ];
  }
  return [
    { choice: "glossa", label: "Keep Glossa’s", hint: `What is in ${name} is replaced.` },
    { choice: "theirs", label: `Keep ${name}’s`, hint: "What is here is replaced." },
    { choice: "both", label: "Keep both", hint: `${name}’s version is saved as a new note, and Glossa’s goes there.` },
  ];
}

export const conflictHeading = (n: number): string => `Needs you (${n})`;

export function conflictIntro(removedOnly: boolean): string {
  return removedOnly
    ? "These pages are gone from the other side. Nothing here has been deleted. Choose what to do."
    : "These changed in both places. Nothing has been changed yet. Choose which to keep.";
}

// summaryNeeds: the tail of a summary that opens the list ("1 needs you").
export const reviewLabel = (n: number): string => (n === 1 ? "Review 1 item" : `Review ${n} items`);
