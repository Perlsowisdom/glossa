// Documents' notes view: every note, one folder (its notes and sermons together) or one tag, as
// cards with the title, first line, folder, tags and when it was edited. Double-click or Enter opens
// an item in the Study grid; its ⋯ menu moves it to a folder (the keyboard way to do what dragging
// onto a folder does), edits its details, shows its history or deletes it to the bin.

import { onPhone } from "../phone";
import { Message, Note, run } from "../api";
import { binned, offerUndo } from "../deletenotice";
import { docChip, tagAdder } from "../docpage";
import { entriesFor, refreshConnections, signature, watchMenu } from "../connectionentries";
import { openInStudy } from "../document/open";
import { emptyInk, serializeInk } from "../editor/ink";
import { button, clear, h } from "../dom";
import { icon } from "../icons";
import { deleteNote, historyDrawer, noteName, placeOf } from "../notes";
import { NotePage, notePage } from "../notepage";
import { closePopover, openPopover } from "../popover";
import { openExport } from "../printexport";
import { passageText, untitled } from "../sermonwords";
import { keepFocus, sideGroup, sideHead } from "../facetside";
import { NOTE_GROUPS, NO_NOTE_FILTER, NoteFilter, NoteGroup, NoteSources, choose, countLabel, filterCount, filterParams, isFiltered, sideOptions, withSermons } from "../noteswords";
import { loadPref, navigate, savePref } from "../state";
import {
  WorkItem, actionMenu, draggableItem, emptyState, folderName, loadFolders, moreButton, moveMenu, onWorkChanged, workChanged,
} from "../work";
import { templateEntry } from "../templates";
import { Scope, editedText, firstLine, newChoices, preachedText, scopeHash, scopeOf } from "../workwords";
import type { SermonDoc } from "./sermons";

const FILTER_KEY = "glossa.notes.filter";
const PAGE = 60;

type TagChange = { id: string; added: string[]; removed: string[] };
type Card = { kind: "note"; at: number; note: Note } | { kind: "sermon"; at: number; doc: SermonDoc };

export function notesSectionView() {
  const msg = new Message();
  const title = h("h1", { class: "work-h1" });
  const sub = h("p", { class: "hint work-sub", "aria-live": "polite" });
  const query = h("input", { type: "search", placeholder: "Search titles, text and tags", "aria-label": "Search", class: "work-search" });
  const filterBtn = h("button", { type: "button", class: "filter-btn icon-only", title: "Filter", "aria-label": "Filter", "aria-expanded": "false", "aria-controls": "notes-filter-side" },
    icon("filter"), h("span", { class: "filter-count" }));
  const filterSide = h("aside", { class: "lib-filter-side", id: "notes-filter-side", "aria-label": "Filter notes", hidden: true });
  const newBtn = h("button", { type: "button", class: "primary new-btn", "aria-haspopup": "menu", "aria-expanded": "false", "aria-keyshortcuts": "Alt+N" }, icon("plus"), h("span", {}, "New"));
  const list = h("ul", { class: "work-cards", "aria-label": "Notes and sermons" });
  const more = h("div", { class: "row center" });
  const pickBar = h("div", { class: "pick-bar", role: "group", "aria-label": "Selected notes", hidden: true });
  const drawer = historyDrawer(msg, () => void refresh());
  const index = h("div", { class: "notes-index" },
    h("div", { class: "work-head" }, h("div", { class: "work-heading" }, title, sub), newBtn),
    h("div", { class: "work-tools" }, query, filterBtn), pickBar,
    msg.el, h("div", { class: "notes-body" }, filterSide, h("div", { class: "notes-main" }, list, more)));
  const pageHost = h("div", { class: "work-page", hidden: true });
  const el = h("div", { class: "view work-view" }, index, pageHost, drawer.el);
  let page: NotePage | null = null;

  let scope: Scope = { kind: "all" };
  let cards: Card[] = [];
  let selected = "";
  const picked = new Set<string>(); // the notes ticked, to tag together
  let pickFrom = ""; // where a Shift+click's range starts
  let limit = PAGE;
  let timer = 0;
  let seq = 0;

  let filter: NoteFilter = NO_NOTE_FILTER;
  let sources: NoteSources | null = null;
  let sideOpen = loadPref<boolean>(FILTER_KEY, false) === true;
  const folded = new Set<string>();
  const expandedGroups = new Set<string>();

  const params = () => {
    const p: Record<string, unknown> = filterParams(filter, query.value);
    if (scope.kind === "folder") p.folder_id = scope.id;
    if (scope.kind === "tag") p.tag = scope.tag;
    return p;
  };
  const filtered = () => isFiltered(filter, query.value);

  async function refresh() {
    const n = ++seq;
    const folder = scope.kind === "folder" ? scope.id : "";
    // Sermons sit in folders beside notes; the note-only filters leave them out.
    const wantSermons = folder && withSermons(filter);
    const [notes, docs] = await Promise.all([
      msg.attempt(() => run<Note[]>("note.search", { ...params(), limit: limit + 1 })),
      wantSermons
        ? msg.attempt(() => run<SermonDoc[]>("document.list", { folder_id: folder, ...(query.value.trim() ? { query: query.value.trim() } : {}) }))
        : Promise.resolve([] as SermonDoc[]),
      loadFolders(),
    ]);
    if (n !== seq || !notes) return;
    cards = [
      ...notes.slice(0, limit).map((note): Card => ({ kind: "note", at: note.updated_at, note })),
      ...(docs ?? []).map((doc): Card => ({ kind: "sermon", at: doc.updated_at, doc })),
    ].sort((a, b) => b.at - a.at);
    renderHead(notes.length > limit, docs?.length ?? 0);
    const here = new Set(cards.map((c) => (c.kind === "note" ? c.note.id : "")));
    for (const id of picked) if (!here.has(id)) picked.delete(id);
    renderCards();
    if (!pickBar.contains(document.activeElement)) renderPickBar();
    clear(more, notes.length > limit ? button("Show more", () => { limit += PAGE; void refresh(); }) : null);
  }

  function scopeName(): string {
    if (scope.kind === "folder") return folderName(scope.id) || "Folder";
    if (scope.kind === "tag") return scope.tag;
    return "All notes";
  }

  function renderHead(moreNotes: boolean, sermons: number) {
    clear(title, scope.kind === "all" ? "All notes" : [icon(scope.kind === "tag" ? "tag" : "folder"), h("span", {}, scopeName())]);
    const notes = cards.length - sermons;
    const parts = [`${notes}${moreNotes ? "+" : ""} ${notes === 1 ? "note" : "notes"}`];
    if (scope.kind === "folder") parts.push(`${sermons} ${sermons === 1 ? "sermon" : "sermons"}`);
    sub.textContent = `${parts.join(" and ")}${filtered() ? " found" : ""}, most recently edited first`;
    query.placeholder = scope.kind === "folder" ? `Search ${scopeName()}` : scope.kind === "tag" ? `Search notes tagged ${scope.tag}` : "Search titles, text and tags";
    drawFilterButton();
  }

  function renderCards() {
    if (cards.length === 0) {
      const what = scope.kind === "folder" ? "This folder is empty" : scope.kind === "tag" ? "No notes with this tag" : "No notes yet";
      clear(list, h("li", { class: "work-empty" }, filtered()
        ? emptyState("search", "Nothing matches", "Try other words, or clear the filters.")
        : emptyState(scope.kind === "folder" ? "folder" : "notes", what,
          scope.kind === "folder" ? "Make a note or a sermon here with New, or drag notes and sermons onto the folder."
            : "Select New to write one. Notes you write beside the Bible text show here too.")));
      return;
    }
    clear(list, cards.map((c) => (c.kind === "note" ? noteCard(c.note) : sermonCard(c.doc))));
  }

  // Several notes at once ----------------------------------------------------------------------------

  const pickedNotes = () => cards.flatMap((c) => (c.kind === "note" && picked.has(c.note.id) ? [c.note] : []));

  // tick puts a note among the picked ones or takes it out; with range, every note from the last one ticked to this one.
  function tick(id: string, on: boolean, range = false) {
    const ids = cards.flatMap((c) => (c.kind === "note" ? [c.note.id] : []));
    const from = range ? ids.indexOf(pickFrom) : -1;
    const to = ids.indexOf(id);
    for (const x of from < 0 ? [id] : ids.slice(Math.min(from, to), Math.max(from, to) + 1)) {
      if (on) picked.add(x);
      else picked.delete(x);
    }
    pickFrom = id;
    showPicked();
  }

  function showPicked() {
    for (const box of list.querySelectorAll<HTMLInputElement>(".card-pick")) box.checked = picked.has(box.value);
    list.classList.toggle("picking", picked.size > 0);
    renderPickBar();
  }

  // The bar over the list while notes are ticked: the tags they have, each with ×, and a box to add one to all of them.
  function renderPickBar() {
    const notes = pickedNotes();
    pickBar.hidden = notes.length === 0;
    if (!notes.length) return clear(pickBar);
    const count = new Map<string, number>();
    for (const n of notes) for (const t of n.tags) count.set(t, (count.get(t) ?? 0) + 1);
    const everywhere = () => [...count].filter(([, n]) => n === notes.length).map(([t]) => t);
    const plus = docChip({ kind: "add", label: "+ tag", title: "Add a tag to the selected notes",
      onClick: () => tagAdder(plus, everywhere, (t) => void tagPicked({ add: [t] })) });
    clear(pickBar, h("strong", { "aria-live": "polite" }, `${notes.length} selected`),
      [...count].sort(([a], [b]) => a.localeCompare(b)).map(([t, n]) => docChip({
        kind: "tag", label: [h("span", { class: "hash", "aria-hidden": "true" }, "#"), t, n < notes.length ? h("small", {}, `${n} of ${notes.length}`) : null],
        title: n < notes.length ? `${n} of the ${notes.length} selected notes have it` : "Every selected note has it",
        removeLabel: `Remove tag ${t} from the selected notes`, onRemove: () => void tagPicked({ remove: [t] }),
      })),
      plus, h("span", { class: "spacer" }),
      button("Clear", () => { picked.clear(); showPicked(); list.querySelector<HTMLElement>(".work-card")?.focus(); }, { class: "link", title: "Select none (Esc)" }));
  }

  async function tagPicked(change: { add?: string[]; remove?: string[] }) {
    const tag = (change.add ?? change.remove)![0];
    const done = await msg.attempt(() => run<TagChange[]>("note.tag", { ids: pickedNotes().map((n) => n.id), ...change }));
    if (!done) return;
    await afterTagging();
    if (!done.length) return;
    const n = `${done.length} ${done.length === 1 ? "note" : "notes"}`;
    offerUndo(msg, change.add ? `Added ${tag} to ${n}.` : `Removed ${tag} from ${n}.`, async () => {
      // Only the notes that changed go back, so one that had the tag before keeps it.
      const ids = done.map((d) => d.id);
      if (!await msg.attempt(() => run("note.tag", { ids, ...(change.add ? { remove: [tag] } : { add: [tag] }) }))) return;
      msg.clear();
      await afterTagging();
    });
  }

  // afterTagging draws the list again, keeps the ticks and puts the keyboard back on "+ tag".
  async function afterTagging() {
    await refresh();
    renderPickBar();
    pickBar.querySelector<HTMLElement>(".chip-add")?.focus();
    workChanged();
  }

  // card is one item's card: focusable, selected by a click, opened by a double-click or Enter.
  function card(item: WorkItem, kindLabel: string, iconName: string, open: () => void, menu: (b: HTMLElement) => void, ...body: (Node | null)[]): HTMLElement {
    const li = h("li", {
      class: `work-card${selected === item.id ? " on" : ""}`, tabindex: "0", "data-kind": item.kind,
      "aria-label": `${kindLabel}: ${item.title}`, "aria-selected": String(selected === item.id), title: "Double-click to open in Study",
    },
    h("div", { class: "card-top" },
      h("span", { class: `kind-badge kind-${item.kind}` }, icon(iconName), kindLabel),
      h("span", { class: "card-tools" }, item.kind === "note" ? tickBox(item) : null, moreButton(`Actions for ${item.title}`, menu))),
    ...body);
    li.addEventListener("click", (e) => {
      // There is no double-click on a phone: a tap opens it.
      if (onPhone()) return open();
      pick(item.id, li);
      if (item.kind === "note" && (e.ctrlKey || e.metaKey || e.shiftKey)) tick(item.id, e.shiftKey || !picked.has(item.id), e.shiftKey);
    });
    li.addEventListener("dblclick", open);
    li.addEventListener("focus", () => pick(item.id, li));
    li.addEventListener("keydown", (e) => {
      if (e.target !== li) return;
      if (e.key === "Enter") { e.preventDefault(); open(); }
      else if (e.key === " " && item.kind === "note") { e.preventDefault(); tick(item.id, !picked.has(item.id)); }
      else if (e.key === "Escape" && picked.size) { e.preventDefault(); picked.clear(); showPicked(); }
      else if (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10")) { e.preventDefault(); menu(li.querySelector<HTMLElement>(".more-btn")!); }
      else if (e.key === "ArrowDown" || e.key === "ArrowRight") { e.preventDefault(); (li.nextElementSibling as HTMLElement | null)?.focus(); }
      else if (e.key === "ArrowUp" || e.key === "ArrowLeft") { e.preventDefault(); (li.previousElementSibling as HTMLElement | null)?.focus(); }
    });
    return li;
  }

  function tickBox(item: WorkItem): HTMLElement {
    const box = h("input", { type: "checkbox", class: "card-pick", value: item.id, title: "Select (Space)", "aria-label": `Select ${item.title}` });
    box.checked = picked.has(item.id);
    box.addEventListener("click", (e) => { e.stopPropagation(); tick(item.id, box.checked, e.shiftKey); });
    box.addEventListener("dblclick", (e) => e.stopPropagation());
    return box;
  }

  function pick(id: string, li: HTMLElement) {
    selected = id;
    for (const x of list.querySelectorAll(".work-card.on")) { x.classList.remove("on"); x.setAttribute("aria-selected", "false"); }
    li.classList.add("on");
    li.setAttribute("aria-selected", "true");
  }

  function meta(...bits: (Node | null)[]): HTMLElement | null {
    const shown = bits.filter((b): b is Node => !!b);
    return shown.length ? h("div", { class: "card-meta" }, shown) : null;
  }

  function folderChip(id?: string): Node | null {
    if (!id || (scope.kind === "folder" && scope.id === id)) return null;
    return h("span", { class: "meta-chip folder-chip", title: "Folder" }, icon("folder"), folderName(id));
  }

  function noteCard(n: Note): HTMLElement {
    const item: WorkItem = { kind: "note", id: n.id, title: noteName(n), folder_id: n.folder_id };
    const open = () => openInStudy({ kind: "note", target: n.id, title: noteName(n) });
    const line = firstLine(n.body);
    const place = placeOf(n);
    const li = card(item, "Note", "notes", open, (b) => actionMenu(b, `Actions for ${noteName(n)}`, [
      ["Open here", () => openPage(n.id)],
      ["Open in Study", open],
      ["Move to folder…", () => moveMenu(b, msg, item)],
      ["History", () => void drawer.open(n)],
      ["Print or save…", () => openExport({ title: noteName(n), sources: [{ kind: "note", id: n.id }] })],
      "-",
      ["Delete", () => void deleteNote(msg, n, () => workChanged()), "danger"],
    ]),
    h("h3", { class: "card-title" }, n.title || h("span", { class: "untitled" }, "Untitled")),
    h("p", { class: `card-line${line ? "" : " none"}` }, line || "No text yet"),
    meta(place ? h("span", { class: "meta-chip place-chip" }, place) : null, folderChip(n.folder_id),
      ...n.tags.map((t) => h("span", { class: "meta-chip tag-chip" }, `#${t}`))),
    h("p", { class: "card-foot" }, editedText(n.updated_at)));
    draggableItem(li, () => item, () => ({ kind: "note", target: n.id, title: noteName(n) }));
    return li;
  }

  function sermonCard(d: SermonDoc): HTMLElement {
    const name = d.title || untitled(d.kind);
    const item: WorkItem = { kind: "sermon", id: d.id, title: name, folder_id: d.folder_id };
    const open = () => openInStudy({ kind: "sermon", target: d.id, title: name });
    const kind = { sermon: "Sermon", lesson: "Lesson", study: "Bible study" }[d.kind] ?? "Sermon";
    const points = d.points.filter((p) => p.level !== 2).map((p) => p.h).filter(Boolean).join(" · ");
    const line = points || firstLine(d.body);
    const li = card(item, kind, "sermon", open, (b) => actionMenu(b, `Actions for ${name}`, [
      ["Open in Study", open],
      ["Edit outline and text", () => navigate(`sermons/${d.id}`)],
      ["Move to folder…", () => moveMenu(b, msg, item)],
      ["Print or save…", () => openExport({ title: name, sources: [{ kind: "document", id: d.id }] })],
      "-",
      ["Delete", () => void deleteSermon(msg, d), "danger"],
    ]),
    h("h3", { class: "card-title" }, name),
    h("p", { class: `card-line${line ? "" : " none"}` }, line || "No outline or text yet"),
    meta(passageText(d) ? h("span", { class: "meta-chip place-chip" }, passageText(d)) : null,
      d.preached_on ? h("span", { class: "meta-chip" }, `Preached ${preachedText(d.preached_on)}`) : null,
      d.theme ? h("span", { class: "meta-chip theme-chip" }, d.theme) : null, folderChip(d.folder_id)),
    h("p", { class: "card-foot" }, editedText(d.updated_at)));
    draggableItem(li, () => item, () => ({ kind: "sermon", target: d.id, title: name }));
    return li;
  }

  // Editing and making things -----------------------------------------------------------------------

  // openPage shows one note as a page in place of the list; a new note when no id is given, starting with body (a template's).
  function openPage(id?: string, body?: string) {
    void closePage(false);
    const back = button("", () => void closePage(true), { class: "crumb crumb-back", title: "Back to the list" });
    back.append(icon("prev"), h("span", {}, "Documents"));
    page = notePage({
      id, body,
      folderId: !id && scope.kind === "folder" ? scope.id : undefined,
      tags: !id && scope.kind === "tag" ? [scope.tag] : undefined,
      home: back,
      onSaved: (n) => { selected = n.id; },
      onDeleted: () => void closePage(true),
      more: [["Open in Study", () => {
        const n = page?.note();
        if (n) openInStudy({ kind: "note", target: n.id, title: noteName(n) });
      }]],
    });
    clear(pageHost, page.el);
    index.hidden = true;
    pageHost.hidden = false;
    main()?.scrollTo({ top: 0 });
  }

  async function closePage(showList: boolean) {
    const p = page;
    page = null;
    if (p) {
      await p.flush();
      p.destroy();
    }
    if (!showList) return;
    clear(pageHost);
    pageHost.hidden = true;
    index.hidden = false;
    await refresh();
    list.querySelector<HTMLElement>(".work-card.on")?.focus();
  }

  const main = () => el.closest("main");
  const edit = (n: Note | null) => openPage(n?.id);

  async function newSermon(body = "") {
    const folder = scope.kind === "folder" ? scope.id : undefined;
    const d = await msg.attempt(() => run<SermonDoc>("document.create", { kind: "sermon", body, ...(folder ? { folder_id: folder } : {}) }));
    if (!d) return;
    workChanged();
    navigate(`sermons/${d.id}?new`);
  }

  // A handwritten note is an ordinary note whose body is one empty ink block; it opens as a Study tab.
  async function newHandwritten() {
    const folder = scope.kind === "folder" ? scope.id : undefined;
    const n = await msg.attempt(() => run<Note>("note.create", { title: "", body: serializeInk(emptyInk()), ...(folder ? { folder_id: folder } : {}) }));
    if (!n) return;
    workChanged();
    void refresh();
    openInStudy({ kind: "note", target: n.id, title: noteName(n) });
  }

  // The New menu offers imports only from connections that can be used now; it asks again after opening, so
  // a connection turned on meanwhile shows up at once.
  function openNewMenu() {
    const choices = newChoices("notes", scope.kind === "folder" ? scopeName() : undefined);
    const body = h("div", { class: "menu-list" }, choices.map((c) =>
      button("", () => (c.kind === "note" ? edit(null) : c.kind === "handwritten" ? void newHandwritten() : void newSermon()), {})));
    [...body.querySelectorAll("button")].forEach((b, i) => b.append(icon(choices[i].kind === "note" ? "notes" : choices[i].kind === "handwritten" ? "pen" : "sermon"), h("span", {}, choices[i].label)));
    body.append(templateEntry(newBtn, msg, ["note", "sermon"], (kind, text) => (kind === "note" ? openPage(undefined, text) : void newSermon(text))));
    const imports: [string, () => void][] = [];
    imports.push(...entriesFor("work", { msg }));
    if (imports.length) body.append(h("div", { class: "menu-sep", role: "separator" }));
    for (const [label, fn] of imports) {
      const b = button("", fn, { class: "plugin-entry" });
      b.append(icon("link"), h("span", {}, label));
      body.append(b);
    }
    openPopover(newBtn, body, { label: "New", menu: true });
  }
  newBtn.addEventListener("click", () => {
    const before = signature("work", null);
    openNewMenu();
    watchMenu("work", null, openNewMenu);
    void refreshConnections().then(() => {
      if (signature("work", null) !== before && document.querySelector(".popover")) { closePopover(true); openNewMenu(); }
    });
  });

  // The filter sidebar ----------------------------------------------------------------------------------

  function drawFilterButton() {
    const n = filterCount(filter);
    filterBtn.querySelector(".filter-count")!.textContent = n ? String(n) : "";
    filterBtn.classList.toggle("on", n > 0);
    filterBtn.setAttribute("aria-label", countLabel(n));
    filterBtn.title = countLabel(n);
  }

  function setFilter(f: NoteFilter) {
    filter = f;
    limit = PAGE;
    drawSide();
    void refresh();
  }

  function drawSide() {
    filterSide.hidden = !sideOpen;
    filterBtn.setAttribute("aria-expanded", String(sideOpen));
    drawFilterButton();
    if (!sideOpen) return;
    const refocus = keepFocus(filterSide);
    clear(filterSide,
      sideHead("Filter notes", filterCount(filter) > 0, () => setFilter(NO_NOTE_FILTER), () => setSide(false)),
      NOTE_GROUPS.map(({ id, label }) => group(id, label)),
      h("p", { class: "hint side-foot" }, "Choose one in each list. The search box filters the text."));
    refocus();
  }

  function group(id: NoteGroup, label: string): HTMLElement | null {
    return sideGroup({
      id, label, idPrefix: "notes", options: sideOptions(id, sources, filter), chosen: new Set(filter[id] ? [filter[id]] : []),
      folded, expanded: expandedGroups, onToggle: (v, on) => setFilter(choose(filter, id, v, on)), redraw: drawSide,
    });
  }

  function setSide(open: boolean) {
    sideOpen = open;
    savePref(FILTER_KEY, open);
    drawSide();
    if (!open) filterBtn.focus();
  }

  filterBtn.addEventListener("click", () => setSide(!sideOpen));
  drawSide();

  async function loadSources() {
    const s = await msg.attempt(() => run<NoteSources>("note.sources"));
    if (!s) return;
    sources = s;
    drawSide();
  }

  query.addEventListener("input", () => {
    clearTimeout(timer);
    timer = window.setTimeout(() => void refresh(), 220);
  });
  query.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && query.value) { e.preventDefault(); query.value = ""; void refresh(); }
  });
  document.addEventListener("keydown", (e) => {
    if (e.altKey && !e.ctrlKey && e.key.toLowerCase() === "n" && el.offsetParent !== null) {
      e.preventDefault();
      edit(null);
    }
  });
  onWorkChanged(() => { if (el.offsetParent !== null) void refresh(); });

  return {
    el,
    focus: () => query.focus(),
    // Ctrl+P prints the note that is open.
    print: () => page?.print(),
    show: async () => {
      const next = /^#notes\/note\//.test(location.hash) ? scope : scopeOf(location.hash);
      // #notes/note/<id> opens one note's page, so links and other views can point at it.
      const asked = /^#notes\/note\/(.+)$/.exec(location.hash)?.[1];
      if (asked) {
        history.replaceState(null, "", `#${scopeHash(scope)}`);
        openPage(decodeURIComponent(asked));
        return;
      }
      if (JSON.stringify(next) !== JSON.stringify(scope)) {
        scope = next;
        picked.clear();
        limit = PAGE;
        query.value = "";
      }
      if (page) await closePage(true);
      await Promise.all([loadSources(), refresh()]);
    },
  };
}

// deleteSermon puts a sermon in the bin and offers Undo.
export async function deleteSermon(msg: Message, d: SermonDoc): Promise<void> {
  if (await msg.attempt(() => run("document.delete", { id: d.id })) === undefined) return;
  binned(msg, d.title || untitled(d.kind), () => run("document.restore", { id: d.id }), workChanged);
  workChanged();
}
