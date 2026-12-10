// What the AI chat's + button attaches (T71): the shapes assistant.attach answers with, the files it takes and the order
// Insert into note offers pages in. Pure logic; views/chat.ts draws it.

// An attachment as assistant.attach describes it: the chip's label, how much is sent and why it was cut.
export interface Attachment {
  id: string;
  kind: "note" | "sermon" | "passage" | "book" | "file";
  name: string;
  chars: number;
  shortened?: boolean;
  refused?: boolean;
  notice?: string;
  summary: string; // the chip's tooltip
}

// What to attach, as assistant.attach takes it.
export type AttachSpec =
  | { kind: "note" | "sermon"; id: string }
  | { kind: "passage"; ref: string; bible?: string }
  | { kind: "book"; id: string; section?: number }
  | { kind: "file"; path: string };

// The files the + menu takes, and the limit, as Go's assistant.attach enforces them (internal/assistant/attach.go).
export const FILE_EXTENSIONS = [".txt", ".md", ".markdown", ".pdf", ".docx", ".epub"];
export const FILE_LIMIT_WORDS = "Text, Markdown, PDF, DOCX or EPUB, up to 5 MB and 100,000 characters of text.";

export function isAttachableFile(path: string): boolean {
  const i = path.lastIndexOf(".");
  return i >= 0 && FILE_EXTENSIONS.includes(path.slice(i).toLowerCase());
}

// attachKey names a spec, so attaching the same thing twice keeps one chip.
export function attachKey(s: AttachSpec): string {
  switch (s.kind) {
    case "note":
    case "sermon": return `${s.kind}:${s.id}`;
    case "passage": return `passage:${s.bible ?? ""}:${s.ref.toLowerCase()}`;
    case "book": return `book:${s.id}:${s.section ?? 0}`;
    case "file": return `file:${s.path}`;
  }
}

// What a chip says beside the name when the text is not all going: the person should not need the tooltip to know.
export function chipNote(a: Attachment): string {
  return a.refused ? "not sent" : a.shortened ? "shortened" : "";
}

// A page Insert into note can put a draft in.
export interface InsertTarget {
  kind: "note" | "sermon";
  id: string;
  title: string;
  open: boolean; // on screen now
}

// orderTargets lists the open pages first, then the other notes and sermons that match what was typed, newest first as given.
export function orderTargets(open: InsertTarget[], saved: InsertTarget[], query: string): InsertTarget[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const fits = (t: InsertTarget) => words.every((w) => t.title.toLowerCase().includes(w));
  const isOpen = new Set(open.map((t) => `${t.kind}:${t.id}`));
  return [...open.filter(fits), ...saved.filter((t) => !isOpen.has(`${t.kind}:${t.id}`) && fits(t))];
}
