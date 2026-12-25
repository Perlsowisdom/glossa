// The shared document renderer's contract. Every kind of tab (a Bible, a commentary, a book or PDF, a
// note, a sermon, a list, the compact browsers) is drawn by a DocView, mounted once per pane that
// shows it. The pane (document/studygrid.ts) gives each view a DocHost to reach the grid with.
// Only the current tab of each visible pane is mounted; destroy() frees everything, PDFs included.

import { Module, run } from "../api";
import { installedBibles } from "../bibles";
import type { Book } from "../helpers";
import type { Tab, TabSpec } from "./grid";
import type { MarkScope } from "../highlightspanel";
import type { SpeechSource } from "../readaloud";

export interface DocHost {
  tab(): Tab;
  ref(): string; // the passage this pane shows
  go(ref: string): void; // move this pane, and the panes linked to it
  update(patch: Partial<TabSpec>): void; // remember the view's state in its tab
  open(spec: TabSpec): void; // open another tab in this pane
  replace(spec: TabSpec): void; // show something else in this tab, as a note that became a sermon
  mode(): "read" | "study";
  close(): void; // close this tab
}

// The pane's bar offers whichever of these a view has: ☰ Contents (a place to go, with the recent
// places), and in ⋯ searching, printing and copying a link to the place shown.
export interface DocMenu {
  contents?(anchor: HTMLElement): void;
  link?(): string | null; // an app address of the place shown, e.g. #passage/John.1
  search?(anchor: HTMLElement): void;
  find?(query: string, anchor: HTMLElement): void | Promise<void>; // the Reader bar's "search in what is open"
  print?(): void;
  bibles?(anchor: HTMLElement): void; // the list of Bibles, opened from the version part of the tab, or in Read mode the top bar (studygrid.ts)
  passage?(anchor: HTMLElement): void; // the book and chapter chooser, opened from the passage part of the tab (studygrid.ts)
  ink?: { writing(): boolean; shown(): boolean; toggleWriting(): void; toggleShown(): void } | null; // a PDF: ink on its pages
  interlinear?(): { on: boolean; why: string; toggle(): void }; // a Bible: the word stacks of the original (why is empty when it is on offer)
  interlinearModes?(): { mode: "off" | "inline" | "pane"; can: boolean; set(mode: "off" | "inline" | "pane"): void }; // a Bible: the choice the Interlinear button offers (can: its Bible can show interlinear)
  interlinearButton?(which?: "inline" | "pane"): void; // a Bible: the Interlinear button on its tab (Alt+I): turn it on or off, or say what is missing and offer the data
  layout?: { current(): "pages" | "scroll"; set(l: "pages" | "scroll"): void }; // a book: Pages or Scroll
}

export interface DocView {
  el: HTMLElement;
  placeBox?: HTMLElement; // the passage or chapter box in the pane's bar
  tools?: HTMLElement; // extra controls in the pane's bar
  menu?: DocMenu;
  refChanged?(ref: string): void;
  speech?: SpeechSource; // Read aloud: what this document offers to be read (readaloud.ts)
  markScope?(): MarkScope | null; // where its highlights are, for the sidebar's Highlights tool
  focus?(): void;
  destroy(): void;
}

// The books of the Bible, fetched once. The installed Bibles come from bibles.ts, which keeps
// them current as Bibles are installed and removed.
let booksP: Promise<Book[]> | null = null;

export function bibleModules(): Promise<Module[]> {
  return installedBibles();
}

export function bibleBooks(): Promise<Book[]> {
  if (!booksP) booksP = run<Book[]>("verse.books").catch(() => { booksP = null; return []; });
  return booksP;
}

export function tabLabel(t: Tab): string {
  if (t.title) return t.title;
  switch (t.kind) {
    case "bible": return t.modules?.join(", ") || "Bible"; // a read tab has a title: "ESV · Isaiah 64"
    case "commentary": return "Commentary";
    case "book": return "Book";
    case "note": return "Note";
    case "sermon": return "Sermon";
    case "list": return "List";
    case "library": return "Library";
    case "work": return "Documents";
    case "new": return "New tab";
  }
}

// Passage-led tabs follow the pane's passage; the place box shows it.
export function followsPassage(t: Tab): boolean {
  return t.kind === "bible" || t.kind === "commentary";
}
