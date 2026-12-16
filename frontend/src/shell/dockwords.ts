// The words and small rules of Dock to side (shell/menu.ts, shell/dockstrip.ts), apart from the page so they can be tested.

export type DockSide = "left" | "right";

export function parseSide(v: unknown): DockSide | null {
  return v === "left" || v === "right" ? v : null;
}

export function otherSide(s: DockSide): DockSide {
  return s === "left" ? "right" : "left";
}

export const sideLabel = (s: DockSide): string => (s === "left" ? "Left edge" : "Right edge");

// dockFailText is the one line shown when the window could not be docked (or put back); the window stays as it was.
export function dockFailText(err: unknown, undocking = false): string {
  const raw = (err instanceof Error ? err.message : typeof err === "string" ? err : "").trim().replace(/[.\s]+$/, "");
  const what = undocking ? "Could not go back to the full window" : "Could not dock the window";
  return raw ? `${what}: ${raw}.` : `${what}.`;
}

export const FULL_SCREEN_WHILE_DOCKED = "Go back to the full window first";

export const STRIP_TITLE = "Glossa notes";

export function swapLabel(s: DockSide): string {
  return `Move to the ${otherSide(s)} edge`;
}

export function onTopLabel(on: boolean): string {
  return on ? "Keep on top (on)" : "Keep on top";
}

export interface PickerNote {
  id: string;
  title: string;
  updated_at?: number;
}

export const untitled = (n: { title?: string }): string => n.title?.trim() || "Untitled";

// pickerNotes is the strip's list of notes: the open note first (even when it is not in the recent list), then the most
// recently changed ones, each once, at most max in all.
export function pickerNotes(recent: PickerNote[], open: PickerNote | null, max = 12): PickerNote[] {
  const rest = [...recent].sort((a, b) => (b.updated_at ?? 0) - (a.updated_at ?? 0));
  const out: PickerNote[] = [];
  const seen = new Set<string>();
  for (const n of [...(open ? [open] : []), ...rest]) {
    if (seen.has(n.id)) continue;
    seen.add(n.id);
    out.push(n);
    if (out.length >= max) break;
  }
  return out;
}
