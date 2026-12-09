// The words and the small logic of the local API's interface (ADR 0019): what an app wants, what it may do, and
// what the events from Glossa's core mean. Pure, so it is tested without the interface.

export type Level = "open" | "read" | "write";

// What each level lets an app do, in plain words. The order is the order they are shown in.
export const LEVEL_WORDS: [Level, string][] = [
  ["open", "open passages and books in Glossa"],
  ["read", "read your library"],
  ["write", "add and change notes, highlights and lists"],
];

export interface AskInfo {
  id: string;
  name: string;
  levels: Level[];
}

export interface AppInfo {
  id: string;
  name: string;
  levels: Level[];
  connected_at: number;
}

export interface ApiStatus {
  enabled: boolean;
  running: boolean;
  address?: string;
  port?: number;
}

export const SWITCH_LABEL = "Let other apps on this computer use Glossa";
export const SWITCH_HINT = "Off unless you turn it on. Apps on this computer can then ask to open places in Glossa, read your library or change it, and you approve each app first. Nothing is sent over the internet.";
export const PRIVACY_NOTE = "Lets apps on this computer open places in Glossa and use your library, each one only after you allow it. It never uses the internet.";

const isLevel = (x: unknown): x is Level => LEVEL_WORDS.some(([l]) => l === x);

// levelWords lists what the levels allow, in order and without repeats.
export function levelWords(levels: string[]): string[] {
  return LEVEL_WORDS.filter(([l]) => levels.includes(l)).map(([, w]) => w);
}

// parseAsk reads the event that says an app wants to connect; anything else gives null.
export function parseAsk(data: unknown): AskInfo | null {
  const d = data as { id?: unknown; name?: unknown; levels?: unknown } | null;
  if (!d || typeof d.id !== "string" || typeof d.name !== "string" || !d.name.trim() || !Array.isArray(d.levels)) return null;
  const levels = d.levels.filter(isLevel);
  return levels.length ? { id: d.id, name: d.name.trim(), levels } : null;
}

export interface OpenTarget {
  address?: string;
  search?: string;
}

// parseOpen reads the event that asks the window to show a place: an app address or a search.
export function parseOpen(data: unknown): OpenTarget | null {
  const d = data as { address?: unknown; search?: unknown } | null;
  if (d && typeof d.address === "string" && /^#(passage|book|notes\/note|sermons)\//.test(d.address)) return { address: d.address };
  if (d && typeof d.search === "string" && d.search.trim()) return { search: d.search.trim() };
  return null;
}

// appOfChange is the app that made a change in the history, from the command it was logged under
// ("note.create via Sermon Prep"), or "" for a change made in Glossa itself.
export function appOfChange(command: string): string {
  const i = command.indexOf(" via ");
  return i < 0 ? "" : command.slice(i + 5);
}
