// Pieces Documents' views share: the folder list (folder.list, kept fresh), the "work changed" signal
// that keeps the column's counts and the open view in step, moving an item to a folder by menu or by
// drag and drop, and where Documents meets the bin.

import { Message, run } from "./api";
import { button, h } from "./dom";
import { icon } from "./icons";
import { closePopover, openPopover } from "./popover";
import { DRAG_TYPE } from "./document/drag";
import type { TabSpec } from "./document/grid";
import { FolderRow, folderPath, moveTargets } from "./workwords";

export type ItemKind = "note" | "sermon";

export interface WorkItem {
  kind: ItemKind;
  id: string;
  title: string;
  folder_id?: string;
}

// The folders, loaded once and refreshed whenever work changes.
let folderRows: FolderRow[] = [];
let loading: Promise<FolderRow[]> | null = null;

export function folders(): FolderRow[] {
  return folderRows;
}

export function loadFolders(): Promise<FolderRow[]> {
  loading ??= run<FolderRow[]>("folder.list").then((f) => (folderRows = f)).finally(() => { loading = null; });
  return loading;
}

export function folderName(id?: string): string {
  return folderPath(folderRows, id);
}

const CHANGED = "glossa:work-changed";

// workChanged tells Documents' column and views that notes, sermons, lists or folders changed.
export function workChanged(): void {
  document.dispatchEvent(new Event(CHANGED));
}

// onWorkChanged runs fn each time work changes; the function it returns stops listening (a page that closes must).
export function onWorkChanged(fn: () => void): () => void {
  document.addEventListener(CHANGED, fn);
  return () => document.removeEventListener(CHANGED, fn);
}

// moveItem files a note or sermon in a folder ("" for none) and says so.
export async function moveItem(msg: Message, item: WorkItem, folder: string): Promise<boolean> {
  if ((item.folder_id ?? "") === folder) return false;
  const ok = item.kind === "note"
    ? await msg.attempt(() => run("note.move", { id: item.id, folder_id: folder }))
    : await msg.attempt(() => run("document.move", { id: item.id, folder_id: folder }));
  if (ok === undefined) return false;
  await loadFolders();
  msg.ok(folder ? `Moved "${item.title}" to ${folderName(folder)}.` : `Took "${item.title}" out of its folder.`);
  workChanged();
  return true;
}

// moveMenu is the keyboard way to move an item: a menu of folders beside the button that opened it.
export function moveMenu(anchor: HTMLElement, msg: Message, item: WorkItem): void {
  const targets = moveTargets(folderRows);
  const body = h("div", { class: "menu-list move-menu" },
    h("p", { class: "pop-title" }, "Move to folder"),
    targets.length === 1 ? h("p", { class: "hint move-none" }, "No folders yet. Make one below.") : null,
    targets.map((t) => {
      const here = (item.folder_id ?? "") === t.id;
      return button(t.label, () => void moveItem(msg, item, t.id), {
        class: `move-target depth-${t.depth}${here ? " here" : ""}`, disabled: here, "aria-current": here ? "true" : null,
      });
    }));
  for (const [i, b] of [...body.querySelectorAll("button")].entries()) {
    b.prepend(icon(targets[i].id ? "folder" : "notes"));
  }
  // A folder can be made here, so a note or sermon that needs a new one does not send the writer elsewhere first.
  const fresh = button("New folder…", () => setTimeout(() => newFolderForm(anchor, msg, item), 0), { class: "move-new" });
  fresh.prepend(icon("plus"));
  body.append(h("hr", { class: "menu-sep" }), fresh);
  openPopover(anchor, body, { label: `Move ${item.title} to a folder`, menu: true, className: "move-pop" });
}

// newFolderForm asks for a name, makes the folder at the top level and files the item in it.
function newFolderForm(anchor: HTMLElement, msg: Message, item: WorkItem): void {
  const input = h("input", { type: "text", class: "new-folder-name", placeholder: "Folder name", "aria-label": "Name of the new folder", maxlength: "120", autocomplete: "off" });
  const ok = h("button", { type: "submit", class: "primary" }, "Make and move");
  const form = h("form", { class: "pop-body new-folder" },
    h("p", { class: "pop-title" }, `New folder for ${item.title}`), input, h("div", { class: "row" }, ok));
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const name = input.value.trim();
    if (!name) { input.focus(); return; }
    ok.disabled = true;
    const f = await msg.attempt(() => run<{ id: string }>("folder.create", { name }));
    ok.disabled = false;
    if (!f) return;
    await loadFolders();
    closePopover(true);
    // The folder is there whether or not the move works, so every list shows it.
    workChanged();
    await moveItem(msg, item, f.id);
  });
  openPopover(anchor, form, { label: "New folder", className: "move-pop" });
  input.focus();
}

// Dragging ------------------------------------------------------------------------------------------

export const ITEM_TYPE = "application/x-glossa-work";

// draggableItem lets a card or row be dragged onto a folder, or into the study grid as a tab.
export function draggableItem(el: HTMLElement, item: () => WorkItem, spec: () => TabSpec): void {
  el.draggable = true;
  el.addEventListener("dragstart", (e) => {
    if (!e.dataTransfer) return;
    const it = item();
    e.dataTransfer.setData(ITEM_TYPE, JSON.stringify(it));
    e.dataTransfer.setData(DRAG_TYPE, JSON.stringify(spec()));
    e.dataTransfer.setData("text/plain", it.title);
    e.dataTransfer.effectAllowed = "copyMove";
    el.classList.add("dragging");
    document.body.classList.add("dragging-item");
  });
  el.addEventListener("dragend", () => {
    el.classList.remove("dragging");
    document.body.classList.remove("dragging-item");
  });
}

export function droppedItem(e: DragEvent): WorkItem | null {
  const raw = e.dataTransfer?.getData(ITEM_TYPE);
  if (!raw) return null;
  try {
    return JSON.parse(raw) as WorkItem;
  } catch {
    return null;
  }
}

export function carriesItem(e: DragEvent): boolean {
  return !!e.dataTransfer?.types.includes(ITEM_TYPE);
}

// itemMenuButton is the ⋯ button that opens an item's menu.
export function moreButton(label: string, open: (anchor: HTMLElement) => void): HTMLButtonElement {
  const b = h("button", { type: "button", class: "icon-btn more-btn", title: "More", "aria-label": label, "aria-haspopup": "menu", "aria-expanded": "false" }, icon("more"));
  b.addEventListener("click", (e) => { e.stopPropagation(); open(b); });
  b.addEventListener("dblclick", (e) => e.stopPropagation());
  return b;
}

// menu opens a menu of actions beside anchor; null entries are left out and "-" draws a line.
export function actionMenu(anchor: HTMLElement, label: string, items: ([string, () => void, string?] | "-" | null)[]): void {
  const body = h("div", { class: "menu-list" });
  for (const it of items) {
    if (!it) continue;
    if (it === "-") body.append(h("hr", { class: "menu-sep" }));
    else body.append(button(it[0], it[1], it[2] ? { class: it[2] } : {}));
  }
  openPopover(anchor, body, { label, menu: true });
}

// emptyState is the friendly message for a view with nothing in it.
export function emptyState(iconName: string, title: string, hint: string, action?: HTMLElement): HTMLElement {
  return h("div", { class: "empty-state" }, h("span", { class: "empty-icon" }, icon(iconName)),
    h("p", { class: "empty-title" }, title), h("p", { class: "hint" }, hint), action ?? null);
}
