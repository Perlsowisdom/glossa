// Notes: the pieces shared by the notes beside the Bible text (below), the note page (notepage.ts)
// and the Notes section (views/notes.ts): where a note is attached in words, deleting with Undo,
// the sidebar's Notes tool and the history drawer that restores earlier versions.

import { Change, Message, Note, RunError, run } from "./api";
import { button, clear, h } from "./dom";
import { binned } from "./deletenotice";
import { formatTime, pictureChange, summarise } from "./helpers";
import { appOfChange } from "./localapiwords";
import { icon } from "./icons";
import { NotePage, notePage } from "./notepage";
import { Focus, Group, captionFor, dedupe, emptyLine, movePin, newestFirst, pinsOf, relatedGroups, togglePin, withoutPinned, focusKey } from "./sidebarwords";
import { loadPref, savePref } from "./state";
import { firstLine } from "./workwords";

// Where a note is attached, in words.
export function placeOf(n: Note): string {
  if (n.item_id) return `${n.ref?.display ? n.ref.display + " " : ""}${n.item_title ? `in ${n.item_title}` : "in a book"}`.replace(/^in/, "In");
  if (n.ref?.display) return n.ref.display;
  return "";
}

export const noteName = (n: Note) => n.title || "Untitled";

// deleteNote deletes a note and offers Undo in the message; Recently deleted keeps it afterwards.
export async function deleteNote(msg: Message, n: Note, changed: () => void) {
  const ok = await msg.attempt(() => run("note.delete", { id: n.id }));
  if (ok === undefined) return;
  binned(msg, noteName(n), () => run("note.restore", { id: n.id }), changed);
  changed();
}

// The notes beside the Bible text -------------------------------------------------------------------
// The right sidebar's Notes tool: small cards for the notes related to what the focused pane shows (T71), the notes
// the person pinned above them, a search box that finds any note, and the note page in its compact form. Choosing a
// card opens it there; "Open in a tab" opens the full page in Study.
//
// Relevant means: for a Bible passage, the notes on those verses; for a book, the notes made in it (and, for a book typed
// Bible, the notes on the verses it is at); for a note or sermon, the notes it links to, those that link to it and those
// that share its tags. Each is one indexed command (note.list by verse or book, note.related), and the panel asks again
// only when the focus changes, not at every redraw of the grid.

export interface NotesOptions {
  // scope returns the reference a new note is attached to, or null for none.
  scope: () => { ref: string; display: string } | null;
  // focus says what the focused pane shows.
  focus: () => Promise<Focus | null>;
  openTab(n: Note): void;
}

export const PINS_KEY = "glossa.notes.pinned";
export const NOTE_DRAG = "application/x-glossa-note";

export function notesPanel(opts: NotesOptions) {
  const msg = new Message();
  const caption = h("p", { class: "side-caption" });
  const list = h("div", { class: "side-groups", "aria-live": "polite" });
  const newBtn = h("button", { type: "button", class: "ghost-btn text side-new", "aria-keyshortcuts": "Alt+N" }, icon("plus"), h("span", {}, "New note"));
  newBtn.addEventListener("click", () => open());
  const search = h("input", { type: "search", class: "side-search", placeholder: "Find a note by title or text", "aria-label": "Find a note", autocomplete: "off", spellcheck: "false" });
  const listView = h("div", { class: "side-list" }, h("div", { class: "side-head" }, caption, newBtn), search, msg.el, list);
  const pageView = h("div", { class: "side-page", hidden: true });
  const el = h("section", { class: "notes-panel", "aria-label": "Notes" }, listView, pageView);
  let page: NotePage | null = null;
  let pins = pinsOf(loadPref<unknown>(PINS_KEY, []));
  let shownKey: string | null = null; // the focus the list was last drawn for
  let seq = 0;

  const savePins = () => savePref(PINS_KEY, pins);

  async function refresh() {
    if (page) return;
    const n = ++seq;
    const focus = await opts.focus();
    shownKey = focusKey(focus);
    const q = search.value.trim();
    const [pinned, groups] = await Promise.all([loadPinned(), q ? searchGroups(q) : relatedFor(focus)]);
    if (n !== seq || page) return;
    caption.textContent = q ? "Notes found" : captionFor(focus);
    drawList(pinned, q ? groups : withoutPinned(groups, new Set(pins)), q ? "No note has those words." : emptyLine(focus));
  }

  // focusChanged says whether the focused pane now shows something other than what the list was drawn for.
  async function focusChanged(): Promise<boolean> {
    return focusKey(await opts.focus()) !== shownKey;
  }

  async function loadPinned(): Promise<Note[]> {
    if (!pins.length) return [];
    const got = await Promise.all(pins.map((id) => run<Note>("note.get", { id }).catch((e: unknown) => (e instanceof RunError && e.info.code === "not_found" ? "gone" : null))));
    // A deleted note's pin is dropped; one that could not be read now is kept for next time.
    const gone = pins.filter((_, i) => got[i] === "gone");
    if (gone.length) {
      pins = pins.filter((id) => !gone.includes(id));
      savePins();
    }
    return got.filter((x): x is Note => !!x && x !== "gone");
  }

  async function relatedFor(f: Focus | null): Promise<Group[]> {
    if (!f) return [];
    try {
      switch (f.kind) {
        case "passage":
          return [{ why: "", notes: await run<Note[]>("note.list", { ref: f.ref, limit: 100 }) }];
        case "book": {
          const lists = [run<Note[]>("note.list", { item_id: f.itemId, limit: 100 })];
          if (f.bibleBook && f.ref) lists.push(run<Note[]>("note.list", { ref: f.ref, limit: 100 }));
          return [{ why: "", notes: newestFirst(dedupe((await Promise.all(lists)).flat())) }];
        }
        case "doc":
          return relatedGroups(await run<{ links_to: Note[]; linked_from: Note[]; same_tags: Note[] }>("note.related", { id: f.id }));
      }
    } catch (e) {
      msg.error(e);
      return [];
    }
  }

  async function searchGroups(q: string): Promise<Group[]> {
    const found = await msg.attempt(() => run<Note[]>("note.search", { query: q, limit: 50 }));
    return [{ why: "", notes: found ?? [] }];
  }

  function drawList(pinned: Note[], groups: Group[], empty: string) {
    const out: Node[] = [];
    if (pinned.length) {
      out.push(h("section", { class: "side-group pinned", "aria-label": "Pinned notes" },
        h("h4", { class: "side-group-title" }, "Pinned"),
        h("ul", { class: "side-notes" }, pinned.map((n) => card(n, true)))));
    }
    const any = groups.some((g) => g.notes.length > 0);
    for (const g of groups) {
      if (!g.notes.length) continue;
      out.push(h("section", { class: "side-group related", "aria-label": g.why || "Notes" },
        g.why ? h("h4", { class: "side-group-title" }, g.why) : pinned.length ? h("h4", { class: "side-group-title" }, "Related") : null,
        h("ul", { class: "side-notes" }, g.notes.map((n) => card(n, false)))));
    }
    if (!any) out.push(h("p", { class: "side-empty" }, empty));
    clear(list, out);
  }

  function card(n: Note, pinned: boolean): HTMLElement {
    const place = placeOf(n);
    const line = firstLine(n.body.replace(/<\/?u>/g, ""), 140);
    const b = h("button", { type: "button", class: "side-note" },
      h("span", { class: "side-note-title" }, n.title || h("span", { class: "untitled" }, "Untitled")),
      line ? h("span", { class: "side-note-line" }, line) : null,
      h("span", { class: "side-note-meta" }, [place, ...n.tags.map((t) => `#${t}`), `Changed ${formatTime(n.updated_at)}`].filter(Boolean).join(" · ")));
    b.addEventListener("click", () => open(n.id));
    const name = noteName(n);
    const pin = h("button", { type: "button", class: "side-pin", "aria-pressed": String(pinned), "aria-label": `${pinned ? "Unpin" : "Pin"} ${name}`, title: pinned ? "Unpin" : "Pin to the top" }, icon("pin"));
    pin.addEventListener("click", () => {
      pins = togglePin(pins, n.id);
      savePins();
      void refresh();
    });
    const li = h("li", { class: "side-card", "data-note": n.id, "data-pinned": String(pinned), draggable: "true" }, b, pin);
    li.addEventListener("dragstart", (e) => {
      e.dataTransfer?.setData(NOTE_DRAG, JSON.stringify({ id: n.id, title: name }));
      e.dataTransfer?.setData("text/plain", name);
      if (e.dataTransfer) e.dataTransfer.effectAllowed = "copyMove";
      dragging = pinned ? n.id : null;
    });
    li.addEventListener("dragend", () => { dragging = null; });
    if (pinned) {
      li.addEventListener("dragover", (e) => { if (dragging && dragging !== n.id) { e.preventDefault(); li.classList.add("drop-here"); } });
      li.addEventListener("dragleave", () => li.classList.remove("drop-here"));
      li.addEventListener("drop", (e) => {
        li.classList.remove("drop-here");
        if (!dragging || dragging === n.id) return;
        e.preventDefault();
        pins = movePin(pins, dragging, pins.indexOf(n.id));
        dragging = null;
        savePins();
        void refresh();
      });
      // The keyboard's way to reorder: Alt+Up and Alt+Down on a pinned card.
      b.addEventListener("keydown", (e) => {
        if (!e.altKey || (e.key !== "ArrowUp" && e.key !== "ArrowDown")) return;
        e.preventDefault();
        pins = movePin(pins, n.id, pins.indexOf(n.id) + (e.key === "ArrowUp" ? -1 : 1));
        savePins();
        void refresh().then(() => el.querySelector<HTMLElement>(`li[data-note="${n.id}"] .side-note`)?.focus());
      });
    }
    return li;
  }
  let dragging: string | null = null;

  let timer = 0;
  search.addEventListener("input", () => {
    window.clearTimeout(timer);
    timer = window.setTimeout(() => void refresh(), 200);
  });
  search.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && search.value) {
      e.stopPropagation();
      search.value = "";
      void refresh();
    }
  });

  // open shows a note (or a new one, on ref or a place in a book) in the compact page.
  function open(id?: string, ref?: string, place?: { itemId: string; title: string; locator: Record<string, unknown> }) {
    void close(false);
    const scope = opts.scope();
    const back = h("button", { type: "button", class: "crumb crumb-back", title: "Back to the notes" }, icon("prev"), h("span", {}, "Notes"));
    back.addEventListener("click", () => void close(true));
    page = notePage({
      id, ref: id ? undefined : ref ?? (place ? undefined : scope?.display), place, variant: "compact", home: back,
      onDeleted: () => void close(true),
      more: [["Open in a tab", () => {
        const n = page?.note();
        if (!n) return msg.info("Write something first.");
        void close(true);
        opts.openTab(n);
      }]],
    });
    clear(pageView, page.el);
    listView.hidden = true;
    pageView.hidden = false;
    if (id) page.focus();
  }

  async function close(showList: boolean) {
    const p = page;
    page = null;
    if (p) {
      await p.flush();
      p.destroy();
    }
    if (!showList) return;
    clear(pageView);
    pageView.hidden = true;
    listView.hidden = false;
    await refresh();
  }

  // Alt+N works anywhere while this panel is on screen.
  document.addEventListener("keydown", (e) => {
    if (e.altKey && !e.ctrlKey && e.key.toLowerCase() === "n" && el.offsetParent !== null && !document.querySelector(".work-view:not([hidden])")) {
      e.preventDefault();
      open();
    }
  });

  return {
    el,
    refresh,
    focusChanged,
    // showList leaves any open note (saving it) and lists the notes related to what is shown.
    showList: () => { search.value = ""; return close(true); },
    create: (ref?: string) => open(undefined, ref),
    createOn: (place: { itemId: string; title: string; locator: Record<string, unknown> }) => open(undefined, undefined, place),
  };
}

// History -------------------------------------------------------------------------------------------

const BOOKKEEPING = new Set(["updated_at", "created_at"]);

// historyDrawer lists a note's earlier versions. Choosing one restores it; the restore is recorded
// like any other change, so "Undo" (or the history itself) brings the later text back.
export function historyDrawer(msg: Message, changed: () => void) {
  const body = h("div", {});
  const title = h("h3", {}, "History");
  const el = h("dialog", { class: "drawer" },
    h("div", { class: "row between" }, title, button("Close", () => el.close(), { "aria-label": "Close history" })),
    body);
  title.id = "history-" + Math.random().toString(36).slice(2);
  el.setAttribute("aria-labelledby", title.id);

  async function open(n: Note) {
    title.textContent = `History: ${noteName(n)}`;
    clear(body, h("p", { class: "hint" }, "Loading…"));
    if (!el.open) el.showModal();
    const inner = new Message();
    const changes = await inner.attempt(() => run<Change[]>("history.list", { object_type: "notes", object_id: n.id }));
    if (!changes) return clear(body, inner.el);
    // One command can record several changes (a field and its timestamp); show each group once,
    // and restore to its last change.
    const groups: Change[][] = [];
    for (const c of changes) {
      if (BOOKKEEPING.has(c.field) && groups.length) groups[groups.length - 1].push(c);
      else groups.push([c]);
    }
    const latest = changes[changes.length - 1];
    clear(body, inner.el, h("p", { class: "hint" }, "Oldest first. Restoring returns the note to how it was just after that change, and can itself be undone."),
      h("ol", { class: "history" }, groups.map((g, i) => {
        const c = g[0];
        const last = g[g.length - 1];
        return h("li", {},
          h("div", { class: "row between" },
            h("strong", {}, describeChange(g), appOfChange(c.command) ? ` by ${appOfChange(c.command)}` : ""),
            h("span", { class: "hint" }, formatTime(c.created_at))),
          g.some((x) => x.field === "body_md" && pictureChange(x.before, x.after))
            ? h("p", { class: "small history-picture" }, "Picture: " + g.filter((x) => x.field === "body_md").map((x) => pictureChange(x.before, x.after)).filter(Boolean).join("; "))
            : null,
          c.op === "update" && c.field !== "anchor_id" ? h("p", { class: "small" }, h("del", {}, summarise(c.before)), " → ", h("ins", {}, summarise(c.after))) : null,
          i < groups.length - 1 && c.op !== "delete"
            ? button("Restore this version", async () => {
              const ok = await inner.attempt(() => run("history.restore", { object_type: "notes", object_id: n.id, change_id: last.id }));
              if (ok === undefined) return;
              el.close();
              clear(msg.el, "Note restored to an earlier version. ", button("Undo", async () => {
                const back = await msg.attempt(() => run("history.restore", { object_type: "notes", object_id: n.id, change_id: latest.id }));
                if (back !== undefined) {
                  msg.ok("Restore undone.");
                  changed();
                }
              }));
              msg.el.className = "msg ok";
              msg.el.setAttribute("role", "status");
              changed();
            }, { "aria-label": `Restore the version from ${formatTime(c.created_at)}` })
            : null);
      })));
  }
  return { el, open };
}

function describeChange(g: Change[]): string {
  const c = g[0];
  if (c.op === "create") return "Created";
  if (c.op === "delete") return "Deleted";
  if (c.op === "update") {
    const f = g.map((x) => x.field).filter((x) => !BOOKKEEPING.has(x));
    const names = f.map((x) => (x === "body_md" ? "text" : x === "anchor_id" ? "place" : x === "deleted_at" ? "restored" : x));
    return `Changed ${names.join(" and ") || "note"}`;
  }
  return c.op;
}
