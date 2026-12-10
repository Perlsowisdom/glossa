// The note or sermon open now, so the assistant can send it as context and insert a draft into it.
// Note and sermon pages register themselves; the one last typed in (or else any one on screen) is
// the open one.

export interface OpenDoc {
  kind: "note" | "sermon";
  el: HTMLElement;
  id(): string | null;
  title(): string;
  insert(md: string): void;
  text(): string; // its text as the editor holds it
  flush?(): Promise<void>; // save what the person typed, before a sync reads it
  reload?(): Promise<void>; // show what is saved now, after a sync changed it
}

const docs = new Set<OpenDoc>();
let last: OpenDoc | null = null;

// DOC_EVENT is sent on document when a note or sermon page appears, goes or is typed in, for the tools that follow what is open.
export const DOC_EVENT = "glossa:doc-changed";
const changed = () => { if (typeof document !== "undefined") document.dispatchEvent(new Event(DOC_EVENT)); };

export function registerDoc(d: OpenDoc): () => void {
  docs.add(d);
  const mark = () => {
    const was = last;
    last = d;
    if (was !== d) changed();
  };
  d.el.addEventListener("focusin", mark);
  changed();
  return () => {
    docs.delete(d);
    d.el.removeEventListener("focusin", mark);
    if (last === d) last = null;
    changed();
  };
}

// flushOpenDocs saves the unsaved edits of every open note and sermon, so a sync works from what the person sees.
export async function flushOpenDocs(): Promise<void> {
  await Promise.all([...docs].map((d) => d.flush?.().catch(() => {})));
}

// reloadOpenDocs shows the new text in the open pages a sync changed. A page the person has edited since is not
// replaced: its flush saved those edits first, so a sync never changes what they have not saved.
export async function reloadOpenDocs(refs: { kind: string; item_id: string }[]): Promise<void> {
  for (const d of [...docs]) {
    const id = d.id();
    if (id && refs.some((r) => r.item_id === id && r.kind === d.kind)) await d.reload?.().catch(() => {});
  }
}

const shown = (d: OpenDoc) => d.el.isConnected && d.el.offsetParent !== null && !d.el.closest("#rightbar") && !!d.id();

// shownDocs are the notes and sermons on screen now, the one last typed in first.
export function shownDocs(): OpenDoc[] {
  const on = [...docs].filter(shown);
  return last && on.includes(last) ? [last, ...on.filter((d) => d !== last)] : on;
}

export function activeDoc(): OpenDoc | null {
  if (last && shown(last)) return last;
  for (const d of docs) if (shown(d)) return d;
  return null;
}
