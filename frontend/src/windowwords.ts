// The library window (ADR 0026) is a second Glossa window with only the Library in it. Opening a book there
// sends a message to the main window; these are the two ends of that message, and which window this is.

import type { TabSpec } from "./document/grid";

export type WindowMode = "" | "library";

let mode: WindowMode = "";
export function setWindowMode(m: string): void {
  mode = m === "library" ? "library" : "";
}
export function inLibraryWindow(): boolean {
  return mode === "library";
}

// openMessage is what the library window sends: the tab to open and whether it is for Study or Read.
export function openMessage(spec: TabSpec, readingMode: string): string {
  return JSON.stringify({ spec, mode: readingMode === "study" ? "study" : "read" });
}

// parseOpen reads what the main window receives. Anything that is not a book, note or other tab with a kind
// is dropped, so a stray file cannot make the window do something else.
export function parseOpen(payload: unknown): { spec: TabSpec; mode: "read" | "study" } | null {
  let v: unknown = payload;
  if (typeof v === "string") {
    try {
      v = JSON.parse(v);
    } catch {
      return null;
    }
  }
  if (!v || typeof v !== "object") return null;
  const o = v as { spec?: unknown; mode?: unknown };
  const spec = o.spec as { kind?: unknown } | undefined;
  if (!spec || typeof spec !== "object" || typeof spec.kind !== "string" || spec.kind !== "book") return null;
  return { spec: o.spec as TabSpec, mode: o.mode === "study" ? "study" : "read" };
}
