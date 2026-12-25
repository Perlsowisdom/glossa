// A note as a page you write on: where it is filed, a large title, its details as chips (folder,
// verses, tags), a slim toolbar and then the text. The same page is in Documents, in a Study tab and,
// smaller, in the right sidebar. A new note is made by its first change, so opening a page and
// leaving it empty makes nothing. Changes save on their own after a pause.

import { Message, Note, Ref, run } from "./api";
import { offerUndo } from "./deletenotice";
import { button, clear, h } from "./dom";
import { openPopover, closePopover } from "./popover";
import { navigate } from "./state";
import {
  actionsMenu, docChip, pageHead, quotePopover, refPopover, saveIndicator, tagAdder, titleBox, verseRefPopover,
} from "./docpage";
import type { RichEditor } from "./editor";
import { icon } from "./icons";
import { deleteNote, historyDrawer, noteName } from "./notes";
import { openExport } from "./printexport";
import { folderName, loadFolders, moveMenu, onWorkChanged, workChanged } from "./work";
import { editedText } from "./workwords";
import { editorInserts } from "./insertpop";
import { citeStyleMenu } from "./citepicker";
import { connectionMenu, watchMenu } from "./connectionentries";
import { registerDoc } from "./activedoc";
import { saveAsTemplate } from "./templates";
import { SpeechSource, SpeechUnit, blockUnits, speaking, stopIf, toggleReading } from "./readaloud";

const SAVE_AFTER = 900;

export interface NotePageOptions {
  id?: string; // an existing note; none for a new one
  body?: string; // the text a new note starts with (a template's); the note is still made by its first change
  ref?: string; // where a new note is attached
  folderId?: string; // the folder a new note goes in
  tags?: string[]; // a new note's first tags
  place?: { itemId: string; title: string; locator: Record<string, unknown> }; // a new note on a place in a book
  variant?: "page" | "compact";
  // Called when the note is first made and whenever its title changes, for tab titles and lists.
  onSaved?(n: Note): void;
  // Called when the note goes to the bin.
  onDeleted?(): void;
  // Called when the note was turned into a sermon, Bible study or lesson; the default opens it in Documents.
  onTurned?(d: { id: string; kind: string; title: string }): void;
  // More menu entries this place offers, such as "Open in a tab".
  more?: [string, () => void][];
  // The first crumb, e.g. a link back to the list.
  home?: Node;
}

export interface NotePage {
  el: HTMLElement;
  focus(): void;
  flush(): Promise<void>;
  destroy(): void;
  note(): Note | null;
  insert(md: string): void; // put Markdown (a verse quotation) in the text at the cursor
  print(): void; // Print or save for this note
  speech: SpeechSource; // Read aloud (readaloud.ts)
}

export function notePage(o: NotePageOptions): NotePage {
  const compact = o.variant === "compact";
  const msg = new Message();
  const status = saveIndicator();
  const drawer = historyDrawer(msg, () => void reload());
  const crumbs = h("span", { class: "crumb-path" });
  const chips = h("div", { class: "page-chips", role: "group", "aria-label": "Details" });
  const edHost = h("div", { class: "page-text", "aria-busy": "true" });
  const tbox = titleBox({ value: "", placeholder: "Untitled", label: "Title", compact,
    onInput: (v) => { title = v; changed(); }, onEnter: () => toText(), onTab: () => toText("start") });
  const el = h("article", { class: `doc-page note-page${compact ? " compact" : ""}`, "aria-label": "Note" },
    pageHead({ crumbs: [crumbs], title: tbox.el, status: status.el, menu: (b) => menu(b), menuLabel: "Note actions" }),
    msg.el, chips, edHost, drawer.el);

  let note: Note | null = null;
  let title = "";
  let tags = [...(o.tags ?? [])];
  let ref: Ref | null = null;
  let folder = o.folderId ?? "";
  let editor: RichEditor | null = null;
  let timer = 0;
  let dirty = false;
  let saving: Promise<void> | null = null;
  let alive = true;
  let titleTaken = false; // a new note's title box already had the keyboard
  let wanted: { at?: "start" } | null = null; // the person left the title before the text was ready
  let tagsChanged = false; // changed here since the last save; otherwise the saved tags count (another place may tag this note)


  function toText(at?: "start") {
    if (editor) editor.focus(at);
    else wanted = { at };
  }

    // With a way back (Documents, the sidebar), the crumbs are that link and the folder; elsewhere
  // they say where the note is filed.
  function renderCrumbs() {
    const sep = () => h("span", { class: "crumb-sep", "aria-hidden": "true" }, "›");
    const where = folder ? h("span", { class: "crumb" }, folderName(folder) || "Folder") : null;
    if (o.home) clear(crumbs, o.home, where ? [sep(), where] : null);
    else clear(crumbs, h("span", { class: "crumb" }, "Documents"), sep(), where ?? h("span", { class: "crumb" }, "Notes"));
  }

  function renderChips() {
    const items: Node[] = [];
    if (!compact || folder) {
      items.push(docChip({ kind: "folder", label: [icon("folder"), folder ? folderName(folder) || "Folder" : "No folder"],
        title: "Move to a folder", onClick: (b) => moveTo(b) }));
    }
    const book = note ? (note.item_id ? note.item_title || "a book" : "") : !ref && o.place ? o.place.title || "a book" : "";
    if (book) {
      items.push(docChip({ kind: "plain", label: [icon("library"), `In ${book}`],
        title: "Attached to a place in a book", onClick: (b) => editRef(b), removeLabel: `Take the note off ${book}`, onRemove: note ? () => void detach() : undefined }));
    } else if (ref) {
      items.push(docChip({ kind: "verse", label: [h("span", { class: "star", "aria-hidden": "true" }, "✦"), ref.display],
        title: "Change the verses", onClick: (b) => editRef(b), removeLabel: `Remove ${ref.display}`, onRemove: () => void detach() }));
    } else {
      items.push(docChip({ kind: "add", label: "+ verses", title: "Attach the note to verses", onClick: (b) => editRef(b) }));
    }
    for (const t of tags) {
      items.push(docChip({ kind: "tag", label: [h("span", { class: "hash", "aria-hidden": "true" }, "#"), t],
        title: `Tag ${t}`, removeLabel: `Remove tag ${t}`, onRemove: () => removeTag(t) }));
    }
    const plus = docChip({ kind: "add", label: "+ tag", title: "Add a tag", onClick: () => startTag(plus) });
    items.push(plus);
    if (note && !compact) items.push(h("span", { class: "page-edited" }, editedText(note.updated_at)));
    // The tag box is opened again only while the keyboard is in it: a save that redraws the chips must not take
    // the keyboard back from wherever the person has gone.
    const open = chips.querySelector<HTMLElement>(".tag-adder");
    const box = open?.contains(document.activeElement) ? open.querySelector<HTMLInputElement>(".tag-box") : null;
    const typed = box?.value ?? "";
    if (box) box.value = ""; // the old box goes with the redraw, and must not add its half-typed tag
    clear(chips, items);
    if (box) {
      startTag(plus);
      const next = chips.querySelector<HTMLInputElement>(".tag-box");
      if (next) next.value = typed;
    }
  }

  function setTags(to: string[]) {
    tags = to;
    tagsChanged = true;
    renderChips();
    changed();
  }

  function removeTag(t: string) {
    setTags(tags.filter((x) => x !== t));
    focusAdd("tag");
    offerUndo(msg, `Removed the tag ${t}.`, () => { if (!tags.includes(t)) setTags([...tags, t]); msg.clear(); });
  }

  // focusAdd keeps the keyboard among the chips after one of them has gone.
  function focusAdd(what: "tag" | "verses") {
    [...chips.querySelectorAll<HTMLElement>(".chip-add")].find((c) => c.textContent === `+ ${what}`)?.focus();
  }

  // detach takes the note off its verses or its place in a book, and offers to put it back.
  async function detach() {
    const was = { ref, item: note?.item_id, locator: note?.locator, name: note?.item_id ? note.item_title || "the book" : ref?.display ?? "" };
    const moved = async (to: Record<string, unknown>) => {
      if (!note) return true;
      const got = await msg.attempt(() => run<Note>("note.move", { id: note!.id, ...to }));
      if (got) note = got;
      return !!got;
    };
    if (!await moved({ free: true })) return;
    ref = null;
    renderChips();
    focusAdd("verses");
    offerUndo(msg, `Removed ${was.name}.`, async () => {
      if (!await moved(was.item ? { item_id: was.item, locator: was.locator ?? {} } : { ref: was.ref!.display })) return;
      ref = note ? note.ref ?? null : was.ref;
      renderChips();
      msg.clear();
    });
  }

  function startTag(plus: HTMLElement) {
    tagAdder(plus, () => tags, (t) => {
      setTags([...tags, t]);
    });
  }

  function editRef(b: HTMLElement) {
    const inBook = !!note?.item_id;
    refPopover(b, {
      title: inBook ? "Attach to verses instead" : ref ? "Verses" : "Attach to verses",
      value: ref?.display ?? "", action: ref ? "Change" : "Attach",
      onSave: async (r) => {
        ref = r;
        if (note) {
          const got = await msg.attempt(() => run<Note>("note.move", { id: note!.id, ref: r.display }));
          if (got) note = got;
        } else changed();
        renderChips();
      },
    });
  }

  async function moveTo(b: HTMLElement) {
    await loadFolders();
    if (!note) {
      // A note not made yet is made first, so it can be filed.
      dirty = true;
      await save();
      if (!note) return;
    }
    moveMenu(b, msg, { kind: "note", id: note.id, title: noteName(note), folder_id: note.folder_id });
  }

  const conn = connectionMenu("note");

  function print() {
    if (note) openExport({ title: noteName(note), sources: [{ kind: "note", id: note.id }] });
    else msg.info("Write something first.");
  }

  // menu opens at once from what is known, then asks again: when a connection was turned on or paired since,
  // the entries are added without reopening the page.
  function menu(b: HTMLElement) {
    const id = note?.id ?? null;
    const before = conn.signature(id);
    buildMenu(b);
    watchMenu("note", id, () => buildMenu(b));
    void conn.refresh(id).then(() => {
      if (conn.signature(id) !== before && document.querySelector(".popover")) { closePopover(true); buildMenu(b); }
    });
  }

  // Read aloud: the title, then each paragraph, heading and list item, in order.
  const speech: SpeechSource = {
    el,
    label: "this note",
    nothing: () => "Write something first: there is nothing in this note to read aloud.",
    units() {
      const out: SpeechUnit[] = [];
      const t = tbox.value().trim();
      if (t) out.push({ el: tbox.el, kind: "heading", text: t });
      const root = edHost.querySelector("[contenteditable]") ?? edHost;
      return [...out, ...blockUnits(root)];
    },
  };

  function buildMenu(b: HTMLElement) {
    const n = note;
    actionsMenu(b, "Note actions", [
      ...(o.more ?? []).map(([l, fn]): [string, () => void] => [l, fn]),
      ["Move to folder…", () => void moveTo(b)],
      ["Turn into…", () => setTimeout(() => turnMenu(b), 0)],
      ["Citation style…", () => setTimeout(() => { if (n) void citeStyleMenu(b, n.id, () => editor?.refreshCites(true), (w) => msg.info(w)); else msg.info("Write something first."); }, 0)],
      ...conn.entries(n?.id ?? null, msg, save),
      [speaking(speech) ? "Stop reading aloud" : "Read aloud", () => (speaking(speech) ? stopIf(speech) : void toggleReading(speech))],
      ["Save as a template…", () => setTimeout(() => saveAsTemplate(b, msg, "note", title, editor?.getMarkdown() ?? ""), 0)],
      ["Print or export…", print],
      ["History", () => { if (n) void drawer.open(n); else msg.info("A new note has no history yet."); }],
      "-",
      ["Delete", () => void remove(), "danger"],
    ]);
  }

  // turnMenu offers Sermon, Bible study and Lesson; the choice is one command.
  function turnMenu(anchor: HTMLElement) {
    if (!note && !dirty) { msg.info("Write something first."); return; }
    const kinds: [string, string][] = [["sermon", "Sermon"], ["study", "Bible study"], ["lesson", "Lesson"]];
    openPopover(anchor, h("div", { class: "menu-list turn-menu" }, h("p", { class: "pop-title" }, "Turn into"),
      kinds.map(([k, label]) => button(label, () => void turn(k)))), { label: "Turn into", menu: true });
  }

  async function turn(kind: string) {
    await save();
    if (!note) return;
    const id = note.id;
    const d = await msg.attempt(() => run<{ id: string; kind: string; title: string }>("note.turn_into", { id, kind }));
    if (!d) return;
    clearTimeout(timer);
    dirty = false;
    workChanged();
    if (o.onTurned) o.onTurned(d);
    else navigate(`sermons/${d.id}`);
  }

  async function remove() {
    if (!note) {
      o.onDeleted?.();
      return;
    }
    clearTimeout(timer);
    dirty = false;
    await deleteNote(msg, note, () => workChanged());
    o.onDeleted?.();
  }

  function changed() {
    dirty = true;
    status.set("dirty");
    clearTimeout(timer);
    timer = window.setTimeout(() => void save(), SAVE_AFTER);
  }

  async function save(): Promise<void> {
    clearTimeout(timer);
    if (saving) await saving;
    if (!dirty) return;
    const body = editor?.getMarkdown() ?? note?.body ?? "";
    // An untouched new note is not made.
    if (!note && !title && !body.trim() && tags.length === (o.tags?.length ?? 0) && (!ref || !!o.ref)) {
      dirty = false;
      return;
    }
    dirty = false;
    const withTags = tagsChanged;
    tagsChanged = false;
    status.set("saving");
    saving = (async () => {
      const before = note ? noteName(note) : "";
      const got = await msg.attempt(() => note
        ? run<Note>("note.update", { id: note.id, title, body, ...(withTags ? { tags } : {}) })
        : run<Note>("note.create", { title, body, tags, ...(ref ? { ref: ref.display } : {}), ...(folder ? { folder_id: folder } : {}),
          ...(o.place && !ref ? { item_id: o.place.itemId, locator: o.place.locator } : {}) }));
      if (!got) {
        dirty = true;
        tagsChanged ||= withTags;
        status.set("error");
        return;
      }
      const made = !note;
      note = got;
      if (made) void conn.refresh(got.id);
      status.set("saved", got.updated_at);
      if (made || noteName(got) !== before) {
        o.onSaved?.(got);
        workChanged();
      }
      if (made) {
        renderChips();
        editor?.setFoldKey(got.id);
      }
    })();
    await saving;
    saving = null;
  }

  // Another place filed this note, took it out of its folder (or renamed the folder) or tagged it: the crumbs, the chips and
  // the folder the move menu starts from follow, so no open page keeps showing a folder or tags the note has left.
  let shownFolder = "";
  async function followFolder() {
    if (!note || !alive) return;
    await loadFolders().catch(() => []);
    const n = await run<Note>("note.get", { id: note.id }).catch(() => null);
    if (!n || !alive || !note) return;
    note.folder_id = n.folder_id;
    folder = n.folder_id ?? "";
    const now = `${folder}|${folderName(folder)}`;
    const retagged = !tagsChanged && !saving && n.tags.join() !== [...tags].sort().join();
    if (retagged) tags = [...n.tags];
    if (now === shownFolder && !retagged) return;
    shownFolder = now;
    renderCrumbs();
    renderChips();
  }
  const stopWork = onWorkChanged(() => void followFolder());

  async function reload() {
    if (!note) return;
    const n = await msg.attempt(() => run<Note>("note.get", { id: note!.id }));
    if (!n || !alive) return;
    fill(n);
    editor?.setMarkdown(n.body);
  }

  function fill(n: Note) {
    note = n;
    title = n.title;
    void conn.refresh(n.id);
    tags = [...n.tags];
    ref = n.ref ?? null;
    folder = n.folder_id ?? "";
    shownFolder = `${folder}|${folderName(folder)}`;
    tbox.set(n.title);
    status.set("saved", n.updated_at);
    renderCrumbs();
    renderChips();
  }

  async function start() {
    await loadFolders().catch(() => []);
    if (o.id) {
      const n = await msg.attempt(() => run<Note>("note.get", { id: o.id! }));
      if (!n || !alive) return;
      fill(n);
    } else {
      status.set("new");
      if (o.ref) ref = await run<Ref>("verse.parse", { ref: o.ref }).catch(() => null);
      renderCrumbs();
      renderChips();
    }
    const { createEditor } = await import("./editor");
    if (!alive) return;
    edHost.removeAttribute("aria-busy");
    editor = createEditor(edHost, {
      markdown: note?.body ?? o.body ?? "", placeholder: "Write here, or type / to insert",
      label: "Text of the note", variant: compact ? "compact" : "page", onChange: changed, foldKey: note?.id ?? "",
      onVerseRef: verseRefPopover,
      ...editorInserts({
        say: (w) => msg.info(w), passage: () => ref?.display ?? "", self: () => note?.id,
        quote: (anchor) => quotePopover(anchor, ref?.display ?? "", (md) => editor?.insertMarkdown(md)),
      }),
    });
    // Never take the keyboard back from wherever the person has gone since.
    if (wanted && (document.activeElement === tbox.el || document.activeElement === document.body)) editor.focus(wanted.at);
    else if (!o.id && !titleTaken) tbox.focus();
    unregister = registerDoc({ kind: "note", el, id: () => note?.id ?? null, title: () => title || noteName(note ?? ({} as Note)), insert: (md) => editor?.insertMarkdown(md), text: () => editor?.getMarkdown() ?? "", flush: save, reload: async () => { if (!dirty) await reload(); } });
  }
  let unregister = () => {};

  // Leaving the page or the window saves first.
  const onUnload = () => void save();
  window.addEventListener("beforeunload", onUnload);
  const onKey = (e: KeyboardEvent) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s" && el.contains(document.activeElement)) {
      e.preventDefault();
      dirty = true;
      void save();
    }
  };
  el.addEventListener("keydown", onKey);
  renderCrumbs();
  void start();
  // A new note takes the keyboard as soon as the caller has put its page on screen, so nothing typed
  // while the text is still loading goes elsewhere.
  if (!o.id) queueMicrotask(() => {
    if (!alive) return;
    tbox.focus();
    titleTaken = document.activeElement === tbox.el;
  });

  return {
    el,
    note: () => note,
    insert: (md) => editor?.insertMarkdown(md),
    print,
    speech,
    focus: () => (note?.title || !tbox.value() ? (note ? editor?.focus() : tbox.focus()) : editor?.focus()),
    flush: save,
    destroy() {
      void save().finally(() => {
        editor?.destroy();
        editor = null;
      });
      alive = false;
      stopIf(speech);
      unregister();
      stopWork();
      window.removeEventListener("beforeunload", onUnload);
    },
  };
}
