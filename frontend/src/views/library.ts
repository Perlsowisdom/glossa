// Library: adding books in one step (files, folders or drag and drop), the folders being watched,
// and the catalogue. The catalogue has one Filter button whose popover holds every facet (any
// choice within a facet, every facet across them), the active filters as removable chips with
// Clear all, a count, covers in a grid or rows in a list, and a detail pane with Read, Open in Study
// and the licence folded away. Every action is a library.* or facet.* command.

import { onPhone } from "../phone";
import { ask } from "../ask";
import { AddResult, CollectionNode, Facet, Folder, Item, ItemSummary, Message, Vocabulary, bound, checkCloud, pick, pickFiles, run, runQuiet } from "../api";
import { inLibraryWindow } from "../windowwords";
import { segmented } from "../controls";
import { badge, button, clear, field, h, id as newId } from "../dom";
import { changedFields, formatTime } from "../helpers";
import { icon } from "../icons";
import { cloudLines } from "../cloudwords";
import { collectionsSidebar } from "../collections";
import { facetChooser, traditionsPanel } from "../facets";
import { countText, facetValue, reasonText } from "../facetwords";
import { keepFocus, sideGroup, sideHead } from "../facetside";
import { aiEditor, licenceChooser, licenceLine, originText, plainName, termsText } from "../licence";
import { CHOICES } from "../licencewords";
import { FACETS, FacetId, Filters, activeCount, applyFilters, chips, countLine, coverHue, initials, options, tickRange, toggle } from "../librarywords";
import { NOTICE_MS } from "../deletewords";
import { DuplicateBook, DuplicateGroup, leftBehind, othersThan } from "../duplicatewords";
import { sizeText } from "../syncwords";
import { workChanged } from "../work";
import { draggableSpec } from "../document/drag";
import { openInStudy, readBook } from "../document/open";
import { syncNow } from "../syncstate";
import { loadPref, savePref } from "../state";

const FETCH = 1000;
const SHOW = 120;
const VIEW_KEY = "glossa.library.view";
const FILTER_KEY = "glossa.library.filter";
const READABLE = new Set(["epub", "pdf", "docx", "html", "md", "txt"]);

// fromSync says a book has no file here but sync is on, so opening it can download it.
function fromSync(it: { files?: unknown[] }): boolean {
  return !!syncNow.status?.configured && (it.files ?? []).length === 0;
}

interface ScanResult {
  added: number; changed: number; removed: number; moved: number; restored: number; unchanged: number;
  errors: { rel_path: string; error: string }[];
}

export function libraryView() {
  let folders: Folder[] = [];
  const addMsg = new Message();
  const folderMsg = new Message();
  const folderList = h("div", { class: "table-wrap" });
  let side!: ReturnType<typeof collectionsSidebar>;
  const items = catalogue(() => folders, () => side);
  side = collectionsSidebar({
    folders: () => folders, vocab: () => items.vocab(), picked: (n) => items.filterCollection(n),
    changed: () => items.refresh(), say: (t) => items.say(t),
  });
  items.slot.append(side.bar);
  side.el.append(items.rules.el); // reachable any time, with or without books
  const refreshAll = () => { items.booksChanged(); void items.refresh(); void side.reload(); };

  // Adding books: one button, two ways.
  const menu = h("div", { class: "menu", role: "menu", hidden: true },
    button("Choose files…", () => { closeMenu(); void chooseFiles(); }, { role: "menuitem" }),
    button("Choose a folder…", () => { closeMenu(); void chooseFolder(); }, { role: "menuitem" }));
  const addButton = h("button", { type: "button", class: "primary new-btn", "aria-haspopup": "menu", "aria-expanded": "false" }, icon("plus"), h("span", {}, "Add books"));
  addButton.addEventListener("click", () => (menu.hidden ? openMenu() : closeMenu()));
  const menuWrap = h("div", { class: "menu-wrap" }, addButton, menu);
  function openMenu() {
    menu.hidden = false;
    addButton.setAttribute("aria-expanded", "true");
    menu.querySelector("button")?.focus();
  }
  function closeMenu() {
    menu.hidden = true;
    addButton.setAttribute("aria-expanded", "false");
  }
  menu.addEventListener("keydown", (e) => {
    if (e.key === "Escape") { closeMenu(); addButton.focus(); }
  });
  document.addEventListener("click", (e) => {
    if (!menu.hidden && !menuWrap.contains(e.target as Node)) closeMenu();
  });

  async function chooseFiles() {
    const files = await addMsg.attempt(() => pickFiles("Choose books to add"));
    if (files?.length) void add(files);
  }
  async function chooseFolder() {
    const dir = await addMsg.attempt(() => pick("folder", "Choose a folder of books"));
    if (dir) void add([dir]);
  }

  // add adds files and folders; a dropped mix goes through here too.
  async function add(paths: string[]) {
    addMsg.info(paths.length === 1 ? "Adding books… a large folder can take a while." : `Adding ${paths.length} items…`);
    const [r, cloud] = await Promise.all([
      addMsg.attempt(() => run<AddResult>("library.add", { paths })),
      Promise.all(paths.map(checkCloud)).then(cloudLines),
    ]);
    if (!r) return;
    clear(addMsg.el, r.summary, cloud ? h("small", { class: "hint cloud-tip", "data-cloud-tip": "" }, " ", cloud) : null,
      r.added ? [" ", button("Review", () => items.review(r.since), { class: "link" })] : null,
      r.errors.length ? h("details", {}, h("summary", {}, "Why some files were not added"),
        h("ul", {}, r.errors.map((e) => h("li", {}, h("code", {}, e.rel_path), ` ${e.error}`)))) : null);
    addMsg.el.className = "msg ok";
    addMsg.el.setAttribute("role", "status");
    void showFolders();
    refreshAll();
  }

  // The library in its own window (ADR 0026); the library window itself has no such button.
  function popOut(): HTMLElement | null {
    if (inLibraryWindow() || !bound()?.OpenLibraryWindow) return null;
    const b = h("button", { type: "button", title: "Show the library in a second window" }, icon("library"), h("span", {}, "Open library in its own window"));
    b.addEventListener("click", () => void addMsg.attempt(() => bound()!.OpenLibraryWindow!()));
    return b;
  }

  const foldersBox = h("details", { class: "lib-folders" },
    h("summary", {}, h("span", { class: "lib-folders-title" }, "Folders on this computer"), h("span", { class: "hint" }, " · where your books are kept")),
    h("div", { class: "row between lib-folders-head" },
      h("p", { class: "hint" }, "Files you choose are copied into Documents/Glossa Library. Folders stay where they are and are checked for new books every few minutes."),
      button("Look for moved drives", async () => {
        if (await folderMsg.attempt(() => run("library.locate"))) {
          folderMsg.ok("Checked connected drives.");
          void showFolders();
        }
      })),
    folderMsg.el, folderList);

  const el = h("div", { class: "view library-view" },
    h("div", { class: "work-head" },
      h("div", { class: "work-heading" }, h("h1", { class: "work-h1" }, "Library"),
        h("p", { class: "hint work-sub" }, "EPUB, PDF, Word, HTML, Markdown and text files. You can also drop them on the window.")),
      h("div", { class: "row" }, popOut(), menuWrap)),
    addMsg.el,
    h("div", { class: "lib-body" }, side.el, items.el),
    foldersBox);

  async function showFolders() {
    const fs = await folderMsg.attempt(() => run<Folder[]>("library.folders"));
    if (!fs) return;
    folders = fs;
    clear(folderList, fs.length === 0 ? h("p", { class: "empty" }, "No folders yet. Choose Add books to start.") :
      h("table", { class: "list" },
        h("thead", {}, h("tr", {}, ["Name", "Where", "Status", ""].map((t) => h("th", { scope: "col" }, t)))),
        h("tbody", {}, fs.map((f) => h("tr", {},
          h("td", {}, h("strong", {}, f.label || "Untitled")),
          h("td", { class: "path" }, f.path),
          h("td", {}, f.online ? badge("Online", "ok") : badge("Offline", "warn"),
            !f.online && f.last_seen_at ? h("small", { class: "hint" }, ` last seen ${formatTime(f.last_seen_at)}`) : null),
          h("td", { class: "actions" },
            button("Check now", () => void scan(f), { disabled: !f.online, "aria-label": `Check ${f.label || f.path} for new books` }),
            button("Books", () => items.filterFolder(f), { "aria-label": `Show books in ${f.label || f.path}` }),
            button("Remove", () => void removeFolder(f), { class: "danger", "aria-label": `Remove ${f.label || f.path}` })))))));
  }

  async function scan(f: Folder) {
    addMsg.clear();
    folderMsg.info(`Checking ${f.label || f.path}…`);
    const r = await folderMsg.attempt(() => run<ScanResult>("library.scan", { folder_id: f.id }));
    if (!r) return;
    const news = [[r.added, "added"], [r.changed, "changed"], [r.moved, "moved"], [r.restored, "back"], [r.removed, "gone"]]
      .filter(([n]) => Number(n) > 0).map(([n, w]) => `${n} ${w}`);
    clear(folderMsg.el,
      `Checked ${f.label || f.path}: ${news.length ? news.join(", ") : "no changes"}.`,
      r.errors.length ? h("details", {}, h("summary", {}, `${r.errors.length} files could not be read`),
        h("ul", {}, r.errors.map((e) => h("li", {}, h("code", {}, e.rel_path), ` ${e.error}`)))) : null);
    folderMsg.el.className = "msg ok";
    refreshAll();
  }

  async function removeFolder(f: Folder) {
    if (!(await ask(`Remove ${f.label || f.path}?`, "It and its books leave the library. The files on your computer are not touched.", "Remove"))) return;
    const r = await folderMsg.attempt(() => run<{ items: number; files: number }>("library.remove_folder", { id: f.id }));
    if (!r) return;
    folderMsg.ok(`Removed ${f.label || f.path} (${r.items} books).`);
    void showFolders();
    refreshAll();
  }

  async function show() {
    await showFolders();
    refreshAll();
  }
  return { el, show, drop: add, changed: () => { void showFolders(); refreshAll(); } };
}

// catalogue is the filtered list of books in a grid of covers or a list, with a detail pane.
function catalogue(getFolders: () => Folder[], getSide: () => ReturnType<typeof collectionsSidebar>) {
  const msg = new Message();
  const text = h("input", { type: "search", class: "work-search", placeholder: "Find a title or author", "aria-label": "Find a title or author", autocomplete: "off" });
  const filterBtn = h("button", { type: "button", class: "filter-btn icon-only", title: "Filter", "aria-label": "Filter", "aria-expanded": "false", "aria-controls": "lib-filter-side" },
    icon("filter"), h("span", { class: "filter-count" }));
  const chipsRow = h("div", { class: "chips-row active-chips", "aria-label": "Active filters" });
  const count = h("span", { class: "lib-count", "aria-live": "polite" });
  let mode: "grid" | "list" = loadPref<string>(VIEW_KEY, "grid") === "list" ? "list" : "grid";
  const modeSwitch = segmented<"grid" | "list">({ label: "Show books as", small: true, value: mode, options: [["grid", "Covers"], ["list", "List"]],
    onChange: (v) => { mode = v; savePref(VIEW_KEY, v); render(); } });
  [...modeSwitch.querySelectorAll(".seg-opt > span")].forEach((s, i) => s.prepend(icon(i === 0 ? "covers" : "rows")));
  let vocab: Vocabulary = { types: [], traditions: [] };
  const results = h("div", { class: "lib-results", "aria-live": "polite" });
  const more = h("div", { class: "row center" });
  const detail = h("aside", { class: "lib-detail", "aria-label": "Book details", hidden: true });
  const scopeRow = h("div", { class: "lib-scope", hidden: true });
  const selection = h("div", { class: "selbar lib-selbar", hidden: true });
  const bulk = h("div", { class: "card", hidden: true });
  const slot = h("div", {});
  const rules = traditionsPanel(() => { void loadVocab().then(changedBooks); });
  // Nothing to look at in a library with no books, so the button is hidden until there is one.
  const lookAgain = h("p", { hidden: true }, button("Look again at books without a type", () => void suggestAll()));
  rules.el.append(lookAgain);

  const dupBtn = button("Find duplicates", () => void findDuplicates(), { class: "link small", title: "Look for books that are in the library twice" });
  const dups = h("div", { class: "card lib-dups", hidden: true, "aria-label": "Duplicate books" });
  let dupGroups: DuplicateGroup[] = [];
  const notDupes = new Set<string>(); // groups set aside with Not duplicates, until the app is closed
  let all: ItemSummary[] = [];
  let filters: Filters = {};
  let shownMax = SHOW;
  let since = 0;
  let folder: Folder | null = null;
  let collection: CollectionNode | null = null;
  let selectedId = "";
  const ticked = new Set<string>();
  let lastTicked = ""; // the book ticked last, where a Shift-click range starts
  let seq = 0;

  const filterSide = h("aside", { class: "lib-filter-side", id: "lib-filter-side", "aria-label": "Filter books", hidden: true });
  let sideOpen = loadPref<boolean>(FILTER_KEY, false) === true;
  const folded = new Set<string>();
  const expandedFacets = new Set<string>();

  const el = h("section", { class: "lib-catalogue", "aria-label": "Books" },
    slot,
    h("div", { class: "work-tools lib-tools" }, text, filterBtn, chipsRow, h("div", { class: "lib-right" }, count, dupBtn, modeSwitch)),
    scopeRow, msg.el, selection, bulk, dups,
    h("div", { class: "lib-cat-body" }, filterSide,
      h("div", { class: "lib-panes" }, h("div", { class: "lib-main" }, results, more), detail)));

  // Data ------------------------------------------------------------------------------------------

  async function loadVocab() {
    const v = await msg.attempt(() => run<Vocabulary>("facet.vocabulary"));
    if (!v) return;
    vocab = v;
    rules.reload();
  }

  // refresh loads every book in the collection, folder or new arrivals being shown; the facets then
  // filter them here, so counts and combinations answer at once.
  async function refresh() {
    const n = ++seq;
    if (!vocab.types.length) await loadVocab();
    const base: Record<string, unknown> = { limit: FETCH };
    if (collection) base.collection_id = collection.id;
    if (folder) base.folder_id = folder.id;
    if (since) base.added_since = since;
    const got: ItemSummary[] = [];
    for (let offset = 0; ; offset += FETCH) {
      const r = await msg.attempt(() => run<{ items: ItemSummary[]; total: number }>("library.items", { ...base, offset }));
      if (!r || n !== seq) return;
      got.push(...r.items);
      if (got.length >= r.total || r.items.length === 0) break;
    }
    all = got;
    void showLookAgain(!!(collection || folder || since));
    for (const id of [...ticked]) if (!all.some((b) => b.id === id)) ticked.delete(id);
    render();
    if (selectedId && !detail.hidden && all.some((b) => b.id === selectedId)) void openDetail(selectedId);
  }

  // showLookAgain shows the button when the whole library (not just what is on screen) has a book.
  // The whole-library answer is kept from the last time the whole library was listed; only a change to the
  // books (books added or removed: refreshAll) asks again, so a refresh inside a folder or collection costs nothing.
  let anyBooks: boolean | null = null;
  async function showLookAgain(scoped: boolean) {
    if (!scoped) anyBooks = all.length > 0;
    else if (anyBooks === null) {
      const r = await run<{ total: number }>("library.items", { limit: 1 }).catch(() => null);
      if (r) anyBooks = r.total > 0;
    }
    if (anyBooks !== null) lookAgain.hidden = !anyBooks;
  }

  function shown(): ItemSummary[] {
    return applyFilters(all, filters, text.value);
  }

  // Drawing ---------------------------------------------------------------------------------------

  function render() {
    const list = shown();
    count.textContent = countLine(list.length, all.length);
    if (selectedId && !list.some((b) => b.id === selectedId)) {
      selectedId = "";
      detail.hidden = true;
    }
    renderChips();
    drawSide();
    renderScope();
    results.dataset.mode = mode;
    if (list.length === 0) {
      clear(results, all.length === 0
        ? emptyLib(since || folder || collection ? "No books here" : "No books yet", since || folder || collection ? "Nothing in this part of your library." : onPhone() ? "Add a book to read and search it here." : "Choose Add books, or drop files on the window.")
        : emptyLib("No books match", "Try fewer filters, or other words.", button("Clear all filters", () => clearAll(), { class: "primary" })));
      clear(more);
      updateSelection();
      return;
    }
    const page = list.slice(0, shownMax);
    clear(results, mode === "grid" ? grid(page) : table(page));
    clear(more, list.length > shownMax ? button(`Show ${Math.min(SHOW, list.length - shownMax)} more`, () => { shownMax += SHOW; render(); }) : null);
    updateSelection();
  }

  function emptyLib(title: string, hint: string, action?: HTMLElement): HTMLElement {
    return h("div", { class: "empty-state" }, h("span", { class: "empty-icon" }, icon("library")),
      h("p", { class: "empty-title" }, title), h("p", { class: "hint" }, hint), action ?? null);
  }

  function grid(page: ItemSummary[]): HTMLElement {
    const order = page.map((b) => b.id);
    return h("ul", { class: `cover-grid${ticked.size ? " has-ticks" : ""}`, "aria-label": "Books" }, page.map((b) => {
      const box = h("input", { type: "checkbox", class: "tick-input tile-tick", checked: ticked.has(b.id), "aria-label": `Select ${b.title || "Untitled"}`, tabindex: "0" });
      box.addEventListener("click", (e) => {
        e.stopPropagation();
        tick(b.id, (e as MouseEvent).shiftKey, order, box.checked);
      });
      const tile = h("li", {
        class: `book-tile${b.id === selectedId ? " on" : ""}${ticked.has(b.id) ? " ticked" : ""}`, tabindex: "0", "aria-selected": String(b.id === selectedId),
        "aria-label": `${b.title || "Untitled"}${b.authors.length ? ", " + b.authors.join(", ") : ""}`, title: "Double-click to read", "data-id": b.id,
      }, box, cover(b, false, b.id), h("div", { class: "tile-caption" },
        h("span", { class: "tile-title" }, b.title || "Untitled"),
        h("span", { class: "tile-author" }, b.authors.join(", ") || " "),
        b.status !== "online" ? statusBadge(b.status) : null));
      tile.addEventListener("click", (e) => {
        if (e.ctrlKey || e.metaKey) tick(b.id, false, order, !ticked.has(b.id));
        else if (e.shiftKey) tick(b.id, true, order, true);
        else select(b.id, tile);
      });
      tile.addEventListener("dblclick", (e) => { if (!e.ctrlKey && !e.metaKey && !e.shiftKey) void read(b); });
      tile.addEventListener("keydown", (e) => {
        if (e.target !== tile) return;
        if (e.key === "Enter") { e.preventDefault(); void read(b); }
        else if (e.key === " ") { e.preventDefault(); select(b.id, tile); }
        else if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
          e.preventDefault();
          ((e.key === "ArrowRight" ? tile.nextElementSibling : tile.previousElementSibling) as HTMLElement | null)?.focus();
        }
      });
      draggableSpec(tile, () => ({ kind: "book", itemId: b.id, title: b.title || "Untitled" }));
      return tile;
    }));
  }

  function table(page: ItemSummary[]): HTMLElement {
    const allBox = h("input", { type: "checkbox", class: "tick-input", "aria-label": "Select every book shown", checked: page.length > 0 && page.every((b) => ticked.has(b.id)) });
    allBox.addEventListener("change", () => {
      for (const b of page) allBox.checked ? ticked.add(b.id) : ticked.delete(b.id);
      render();
    });
    return h("div", { class: "table-wrap lib-table-wrap" }, h("table", { class: "list lib-table" },
      h("thead", {}, h("tr", {}, h("th", { scope: "col", class: "tick-col" }, allBox),
        ["Title", "Authors", "Year", "Type", "Tradition", "Licence"].map((t, i) => h("th", { scope: "col", class: i >= 4 ? "opt-col" : null }, t)))),
      h("tbody", {}, page.map((b) => {
        const box = h("input", { type: "checkbox", class: "tick-input", value: b.id, checked: ticked.has(b.id), "aria-label": `Select ${b.title || "Untitled"}` });
        box.addEventListener("click", (e) => {
          e.stopPropagation();
          tick(b.id, e.shiftKey, page.map((x) => x.id), box.checked);
        });
        const tr = h("tr", { tabindex: "0", class: b.id === selectedId ? "on" : "", "aria-selected": String(b.id === selectedId), title: "Double-click to read" },
          h("td", { class: "tick-col" }, box),
          h("td", { class: "lib-title-cell" }, h("span", { class: "mini-cover", style: `--hue:${coverHue(b)}`, "aria-hidden": "true" }),
            h("span", {}, h("strong", {}, b.title || "Untitled"), b.subtitle ? h("small", { class: "hint" }, b.subtitle) : null,
              b.status !== "online" ? statusBadge(b.status) : null)),
          h("td", {}, b.authors.join(", ")),
          h("td", { class: "num" }, b.year || ""),
          h("td", {}, facetValue(b.type)),
          h("td", { class: "opt-col" }, facetValue(b.tradition)),
          h("td", { class: "opt-col" }, b.licence_name || plainName(b.licence, b.licence_kind)));
        tr.addEventListener("click", () => select(b.id, tr));
        tr.addEventListener("dblclick", () => void read(b));
        tr.addEventListener("keydown", (e) => {
          if (e.target !== tr) return;
          if (e.key === "Enter") { e.preventDefault(); void read(b); }
          else if (e.key === " ") { e.preventDefault(); select(b.id, tr); }
          else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            e.preventDefault();
            ((e.key === "ArrowDown" ? tr.nextElementSibling : tr.previousElementSibling) as HTMLElement | null)?.focus();
          }
        });
        draggableSpec(tr, () => ({ kind: "book", itemId: b.id, title: b.title || "Untitled" }));
        return tr;
      }))));
  }

  // tick ticks or unticks a book; with Shift, every book from the last tick to this one, in the order shown.
  function tick(id: string, range: boolean, order: string[], on: boolean) {
    for (const x of range ? tickRange(order, lastTicked, id) : [id]) on ? ticked.add(x) : ticked.delete(x);
    lastTicked = id;
    syncTicks();
  }

  // syncTicks makes the tiles and rows show what is ticked, without drawing them again (which would lose the focus).
  function syncTicks() {
    results.querySelector(".cover-grid")?.classList.toggle("has-ticks", ticked.size > 0);
    for (const n of results.querySelectorAll<HTMLElement>("[data-id]")) n.classList.toggle("ticked", ticked.has(n.dataset.id!));
    for (const box of results.querySelectorAll<HTMLInputElement>("input.tick-input")) {
      const id = box.closest<HTMLElement>("[data-id]")?.dataset.id ?? box.value;
      if (id) box.checked = ticked.has(id);
    }
    updateSelection();
  }

  function select(id: string, node: HTMLElement) {
    selectedId = id;
    for (const x of results.querySelectorAll(".on")) { x.classList.remove("on"); x.setAttribute("aria-selected", "false"); }
    node.classList.add("on");
    node.setAttribute("aria-selected", "true");
    void openDetail(id);
  }

  // Filters ---------------------------------------------------------------------------------------

  function renderChips() {
    const cs = chips(filters);
    clear(chipsRow, cs.map((c) => h("span", { class: "chip filter-chip" }, c.label,
      button("×", () => setFilters(toggle(filters, c.facet, c.value, false)), { class: "chip-x", "aria-label": `Remove the filter ${c.label}` }))),
    cs.length ? button("Clear all", () => clearAll(), { class: "link small" }) : null);
    const n = activeCount(filters);
    filterBtn.querySelector(".filter-count")!.textContent = n ? String(n) : "";
    filterBtn.classList.toggle("on", n > 0);
    filterBtn.setAttribute("aria-label", n ? `Filter, ${n} chosen` : "Filter");
    filterBtn.title = n ? `Filter, ${n} chosen` : "Filter";
  }

  function setFilters(f: Filters) {
    filters = f;
    shownMax = SHOW;
    render();
  }

  function clearAll() {
    text.value = "";
    setFilters({});
  }

  function drawSide() {
    filterSide.hidden = !sideOpen;
    filterBtn.setAttribute("aria-expanded", String(sideOpen));
    if (!sideOpen) return;
    const base = applyFilters(all, {}, text.value);
    const refocus = keepFocus(filterSide);
    clear(filterSide,
      sideHead("Filter books", activeCount(filters) > 0, () => setFilters({}), () => setSide(false)),
      FACETS.map(({ id, label }) => facetGroup(id, label, base)),
      h("p", { class: "hint side-foot", "aria-live": "polite" }, `${shown().length.toLocaleString("en")} of ${all.length.toLocaleString("en")} books shown`));
    refocus();
  }

  function setSide(open: boolean) {
    sideOpen = open;
    savePref(FILTER_KEY, open);
    drawSide();
    if (!open) filterBtn.focus();
  }

  function facetGroup(id: FacetId, label: string, base: ItemSummary[]): HTMLElement | null {
    const order = id === "type" ? vocab.types : id === "tradition" ? vocab.traditions : id === "licence" ? CHOICES.map(([, name]) => name) : [];
    return sideGroup({
      id, label, idPrefix: "lib", options: options(base, id, filters, order).map((o) => ({ ...o, label: o.value })),
      chosen: new Set(filters[id] ?? []), folded, expanded: expandedFacets,
      onToggle: (v, on) => setFilters(toggle(filters, id, v, on)), redraw: drawSide,
    });
  }

  filterBtn.addEventListener("click", () => setSide(!sideOpen));
  drawSide();

  let typing = 0;
  text.addEventListener("input", () => {
    clearTimeout(typing);
    typing = window.setTimeout(() => { shownMax = SHOW; render(); }, 120);
  });
  text.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && text.value) { e.preventDefault(); text.value = ""; render(); }
  });

  // The part of the library shown: a collection, a library folder or the books just added.
  function renderScope() {
    const parts: HTMLElement[] = [];
    if (since) parts.push(h("span", { class: "scope-chip" }, "Just added", button("×", () => { since = 0; void refresh(); }, { class: "chip-x", "aria-label": "Show all books" })));
    if (folder) {
      const f = folder;
      parts.push(h("span", { class: "scope-chip" }, icon("folder"), `In ${f.label || f.path}`, button("×", () => { folder = null; void refresh(); }, { class: "chip-x", "aria-label": "Show books in every folder" })));
    }
    scopeRow.hidden = parts.length === 0;
    clear(scopeRow, parts);
  }

  // Selection and bulk changes (covers and list) --------------------------------------------------------

  function updateSelection() {
    const ids = [...ticked];
    selection.hidden = ids.length === 0;
    clear(selection, h("span", { class: "sel-label" }, `${ids.length} selected`),
      button("Set licence", () => openBulk(), { class: "primary" }),
      button("Set type or tradition", () => openBulkFacets()),
      button("Add to collection", () => openAddTo()),
      collection?.kind === "manual" ? button("Take out of this collection", () => void getSide().removeFrom(ids)) : null,
      button("Remove", () => void removeBooks(ids), { title: "Remove from the library; files on disk are kept" }),
      button("Clear selection", () => { ticked.clear(); render(); }, { class: "link small" }));
    if (!ids.length) bulk.hidden = true;
  }

  // removeBooks takes books out of the library at once, with no question; Undo in the notice brings them back.
  // The files on disk are never touched, and a rescan does not add the books again.
  async function removeBooks(ids: string[]): Promise<boolean> {
    const r = await msg.attempt(() => run<{ removed: number; ids: string[] | null }>("library.remove_items", { item_ids: ids }));
    if (!r) return false;
    for (const id of ids) ticked.delete(id);
    bulk.hidden = true;
    clear(msg.el, `Removed ${countText(r.removed)}. Their files on your disk are kept. `, button("Undo", async () => {
      const removed = r.ids ?? [];
      for (const id of removed) {
        if (await msg.attempt(() => run("bin.restore", { kind: "book", id })) === undefined) return;
      }
      msg.ok(`${countText(removed.length)} back in the library.`);
      changedBooks();
      workChanged();
    }, { class: "link" }));
    msg.el.className = "msg ok";
    msg.el.setAttribute("role", "status");
    const text = msg.el.textContent;
    window.setTimeout(() => { if (msg.el.textContent === text) msg.clear(); }, NOTICE_MS);
    workChanged();
    anyBooks = null;
    changedBooks();
    return true;
  }

  // Duplicates ------------------------------------------------------------------------------------

  async function findDuplicates() {
    const r = await msg.attempt(() => run<{ groups: DuplicateGroup[] }>("library.duplicates", { limit: 200, ...(folder ? { folder_id: folder.id } : {}) }));
    if (!r) return;
    dupGroups = r.groups;
    drawDuplicates();
    dups.hidden = false;
    dups.scrollIntoView?.({ block: "nearest" });
  }

  function drawDuplicates() {
    const groups = dupGroups.filter((g) => !notDupes.has(groupKey(g)));
    clear(dups, h("div", { class: "row between" },
      h("strong", {}, groups.length ? `${groups.length} ${groups.length === 1 ? "group" : "groups"} of books that look alike` : "No duplicates found."),
      button("Close", () => { dups.hidden = true; }, { class: "link small" })),
      groups.map(dupCard));
  }

  const groupKey = (g: DuplicateGroup) => g.books.map((b) => b.id).sort().join(",");

  function dupDetail(b: DuplicateBook): string {
    const n = (c: number, one: string, many: string) => (c > 0 ? `${c} ${c === 1 ? one : many}` : "");
    return [b.formats.join(", ").toUpperCase(), b.folders.join(", "), sizeText(b.size_bytes), b.year ? String(b.year) : "",
      `added ${formatTime(b.added_at)}`, n(b.highlights, "highlight", "highlights"), n(b.notes, "note", "notes"),
      n(b.sessions, "reading session", "reading sessions"), n(b.collections, "collection", "collections")].filter(Boolean).join(" · ");
  }

  function dupCard(g: DuplicateGroup): HTMLElement {
    let keep = g.books[0].id;
    const name = newId("keep");
    const warn = h("p", { class: "hint" });
    const tags = new Map<string, HTMLElement>();
    const go = button("Keep this one, remove the others", async () => {
      go.disabled = true;
      const ok = await removeBooks(othersThan(g, keep));
      if (ok) { dupGroups = dupGroups.filter((x) => x !== g); drawDuplicates(); } else go.disabled = false;
    }, { class: "primary" });
    const sync = () => {
      for (const [bid, tag] of tags) tag.textContent = bid === keep ? "Keep" : "Remove";
      warn.textContent = leftBehind(g.books, keep);
      warn.hidden = !warn.textContent;
    };
    const rows = g.books.map((b) => {
      const tag = h("strong", { class: "dup-tag" });
      tags.set(b.id, tag);
      return h("label", { class: "dup-row" },
        h("input", { type: "radio", name, checked: b.id === keep, onchange: () => { keep = b.id; sync(); } }),
        h("span", {}, h("span", {}, tag, " ", b.title, b.authors.length ? ` by ${b.authors.join(", ")}` : ""), h("small", { class: "hint" }, dupDetail(b))));
    });
    sync();
    return h("div", { class: "dup-group" },
      h("h3", {}, g.reason === "same_file" ? "Exact copies" : "Looks like the same book"),
      rows, warn,
      h("div", { class: "row" }, go, button("Not duplicates", () => { notDupes.add(groupKey(g)); drawDuplicates(); }, { class: "link" })));
  }

  function openBulk() {
    const ids = [...ticked];
    const chooser = licenceChooser(`Licence for ${countText(ids.length)}`);
    const bmsg = new Message();
    clear(bulk, chooser.el, h("div", { class: "row" },
      button("Set licence", async () => {
        const r = await bmsg.attempt(() => run<{ updated: number }>("library.set_licence", { item_ids: ids, ...chooser.value() }));
        if (!r) return;
        bulk.hidden = true;
        msg.ok(`Licence set for ${countText(r.updated)}.`);
        void refresh();
      }, { class: "primary" }),
      button("Cancel", () => { bulk.hidden = true; })), bmsg.el);
    bulk.hidden = false;
    bulk.querySelector<HTMLInputElement>("input")?.focus();
  }

  function openAddTo() {
    clear(bulk, getSide().addTo([...ticked], () => { bulk.hidden = true; }));
    bulk.hidden = false;
    bulk.querySelector<HTMLElement>("select, button")?.focus();
  }

  function openBulkFacets() {
    const ids = [...ticked];
    const chooser = facetChooser(vocab, true);
    const bmsg = new Message();
    clear(bulk, h("fieldset", {}, h("legend", {}, `Type and tradition for ${countText(ids.length)}`), chooser.el),
      h("div", { class: "row" },
        button("Set", async () => {
          const p = chooser.value(ids);
          if (!p) return bmsg.info("Choose a type or a tradition first.");
          const r = await bmsg.attempt(() => run<{ updated: number }>("facet.set", p));
          if (!r) return;
          bulk.hidden = true;
          msg.ok(`Changed ${countText(r.updated)}.`);
          void loadVocab().then(changedBooks);
        }, { class: "primary" }),
        button("Cancel", () => { bulk.hidden = true; })), bmsg.el);
    bulk.hidden = false;
    bulk.querySelector<HTMLElement>("select")?.focus();
  }

  async function suggestAll() {
    const r = await msg.attempt(() => run<{ typed: number; traditions: number; unsure: number }>("facet.suggest", { redo: true }));
    if (!r) return;
    msg.ok(`Set ${countText(r.typed)} automatically (${r.unsure} had nothing to go on). Anything you chose yourself was left alone.`);
    changedBooks();
  }

  function changedBooks() {
    void refresh();
    void getSide().reload();
  }

  // The detail pane -------------------------------------------------------------------------------

  async function openDetail(id: string, editLicence = false, editFacets = false) {
    const it = await msg.attempt(() => run<Item>("library.item", { id }));
    if (!it || id !== selectedId) return;
    detail.hidden = false;
    const summary = all.find((b) => b.id === id);
    clear(detail, itemDetail(it, summary, getFolders(), vocab, editLicence, editFacets, close, () => { changedBooks(); }, () => void removeBooks([it.id])));
  }

  function close() {
    detail.hidden = true;
    const on = results.querySelector<HTMLElement>(".on");
    selectedId = "";
    on?.classList.remove("on");
    on?.focus();
  }

  async function read(b: ItemSummary) {
    const it = await msg.attempt(() => run<Item>("library.item", { id: b.id }));
    const f = it?.files?.find((x) => x.online && READABLE.has(x.format));
    if (it && !f && fromSync(it)) return readBook({ itemId: it.id });
    if (!it || !f) return msg.info(`"${b.title || "This book"}" has no file that can be read here right now.`);
    readBook({ itemId: it.id, fileId: f.id });
  }

  return {
    el, refresh, slot, rules, vocab: () => vocab, say: (t: string) => msg.ok(t),
    booksChanged: () => { anyBooks = null; },
    filterCollection(n: CollectionNode | null) {
      collection = n;
      since = 0;
      shownMax = SHOW;
      void refresh();
    },
    filterFolder(f: Folder) {
      folder = f;
      since = 0;
      shownMax = SHOW;
      void refresh();
      el.scrollIntoView({ block: "start" });
    },
    // review lists only the books added since t.
    review(t: number) {
      since = t;
      folder = null;
      collection = null;
      getSide().reset();
      text.value = "";
      filters = {};
      void refresh();
      el.scrollIntoView({ block: "start" });
    },
  };
}

function statusBadge(s: string) {
  return s === "online" ? badge("Online", "ok") : s === "offline" ? badge("Offline", "warn") : badge("Missing", "bad");
}

// coverUrls remembers each book's cover picture for the session (null: it has none).
const coverUrls = new Map<string, string | null>();
const coverWaiting: Array<() => void> = [];
let coverActive = 0;

function coverNext(): void {
  while (coverActive < 3 && coverWaiting.length) { coverActive++; coverWaiting.shift()!(); }
}

// coverImage asks for a book's cover picture a few at a time and lays it over the drawn card when it comes.
function coverImage(card: HTMLElement, id: string, size: number): void {
  const put = (url: string | null | undefined) => { if (url) card.append(h("img", { class: "cover-img", src: url, alt: "", draggable: "false" })); };
  if (coverUrls.has(id)) return put(coverUrls.get(id));
  const fetchIt = () => {
    if (coverUrls.has(id)) { coverActive--; coverNext(); return put(coverUrls.get(id)); }
    runQuiet<{ none?: boolean; data_url?: string }>("library.cover", { item_id: id, size })
      .then((r) => { const url = r.data_url ?? null; coverUrls.set(id, url); if (card.isConnected) put(url); })
      .catch(() => {})
      .finally(() => { coverActive--; coverNext(); });
  };
  const start = () => { coverWaiting.push(fetchIt); coverNext(); };
  if (typeof IntersectionObserver === "undefined") return start();
  const seen = new IntersectionObserver((entries) => {
    if (entries.some((e) => e.isIntersecting)) { seen.disconnect(); start(); }
  }, { rootMargin: "200px" });
  seen.observe(card);
}

// cover draws a book's cover from its type and title, and shows the book's own cover picture over it
// when it has one (pass the book's id to ask for it).
function cover(b: Pick<ItemSummary, "title" | "type" | "authors" | "year">, big = false, id?: string): HTMLElement {
  const card = h("div", { class: `book-cover${big ? " big" : ""}`, style: `--hue:${coverHue({ title: b.title || "Untitled", type: b.type })}`, "aria-hidden": "true" },
    h("span", { class: "cover-type" }, b.type ? b.type.replace(/ \(.*\)$/, "") : ""),
    h("span", { class: "cover-title" }, b.title || "Untitled"),
    h("span", { class: "cover-rule" }),
    h("span", { class: "cover-author" }, b.authors.join(", ")),
    h("span", { class: "cover-mark" }, initials(b.title || "?")));
  if (id) coverImage(card, id, big ? 600 : 300);
  return card;
}

const EDITABLE = ["title", "subtitle", "kind", "year", "language", "publisher", "series", "series_no", "isbn"] as const;
const LABELS: Record<string, string> = {
  title: "Title", subtitle: "Subtitle", kind: "Kind", year: "Year", language: "Language", publisher: "Publisher",
  series: "Series", series_no: "Number in series", isbn: "ISBN",
};

function itemDetail(it: Item, summary: ItemSummary | undefined, folders: Folder[], vocab: Vocabulary, editLicence: boolean, editFacets: boolean,
  close: () => void, saved: () => void, remove: () => void) {
  const msg = new Message();
  const inputs: Record<string, HTMLInputElement> = {};
  for (const k of EDITABLE) {
    inputs[k] = h("input", { type: k === "year" ? "number" : "text", value: (it[k] as string | number) || "", autocomplete: "off" });
  }
  const authors = it.people.filter((p) => !p.role || p.role === "author").map((p) => p.name);
  const authorsBox = h("textarea", { rows: 2 }, authors.join("\n"));
  const removed: Facet[] = [];
  const facetList = h("ul", { class: "facets" });
  const renderFacets = () => clear(facetList, it.facets.filter((f) => !removed.includes(f)).map((f) =>
    h("li", {}, badge(`${f.facet}: ${f.value}`), button("×", () => { removed.push(f); renderFacets(); }, { "aria-label": `Remove ${f.facet} ${f.value}`, class: "icon" }))));
  renderFacets();
  const newFacet = h("input", { type: "text", placeholder: "subject", autocomplete: "off" });
  const newValue = h("input", { type: "text", placeholder: "e.g. Christology", autocomplete: "off" });

  const refreshed = async () => {
    const fresh = await msg.attempt(() => run<Item>("library.item", { id: it.id }));
    if (fresh) saved();
  };

  const chooser = licenceChooser("Change licence");
  chooser.set(it.licence, it.licence_kind);
  const aiRule = aiEditor(it.licence_kind, it.licence?.type === "own_work", async (p) => {
    if (await msg.attempt(() => run("library.set_licence", { item_ids: [it.id], ...p })) === undefined) return;
    await refreshed();
  }, { kind: "book", id: it.id });
  const licenceEditor = h("div", { hidden: !editLicence, class: "licence-edit" }, chooser.el, aiRule,
    h("div", { class: "row" },
      button("Save licence", async () => {
        if (await msg.attempt(() => run("library.set_licence", { item_ids: [it.id], ...chooser.value() })) === undefined) return;
        await refreshed();
      }, { class: "primary" }),
      button("Cancel", () => { licenceEditor.hidden = true; })));

  const facetOf = (name: string) => it.facets.find((f) => f.facet === name);
  const typeNow = facetOf("type"), tradNow = facetOf("tradition");
  const by = (f?: Facet) => (f ? (f.origin === "user" ? "user" : "auto") : undefined);
  const facetChoice = facetChooser(vocab, false, { type: typeNow?.value, typeBy: by(typeNow), tradition: tradNow?.value, traditionBy: by(tradNow) });
  const facetEditor = h("div", { class: "facet-edit", hidden: !editFacets }, facetChoice.el,
    h("div", { class: "row" },
      button("Save", async () => {
        const p = facetChoice.value([it.id]);
        if (!p) { facetEditor.hidden = true; return; }
        if (await msg.attempt(() => run("facet.set", p)) === undefined) return;
        await refreshed();
      }, { class: "primary" }),
      button("Cancel", () => { facetEditor.hidden = true; })));
  const changeFacets = button("Change", () => { facetEditor.hidden = false; facetEditor.querySelector<HTMLElement>("select")?.focus(); },
    { class: "link small", "aria-label": "Change the type and tradition of this book" });

  const form = h("form", { "aria-label": "Edit book details" },
    h("div", { class: "grid2" }, EDITABLE.map((k) => field(LABELS[k], inputs[k]))),
    field("Authors", authorsBox, "One per line"),
    h("h4", {}, "Facets"), facetList,
    h("div", { class: "row wrap end" }, field("Facet", newFacet), field("Value", newValue)),
    h("div", { class: "row" }, h("button", { type: "submit", class: "primary" }, "Save details")));
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const before: Record<string, unknown> = {};
    const next: Record<string, unknown> = {};
    for (const k of EDITABLE) {
      before[k] = k === "year" ? it.year || 0 : it[k] || "";
      next[k] = k === "year" ? Number(inputs[k].value) || 0 : inputs[k].value.trim();
    }
    const p: Record<string, unknown> = { id: it.id, ...changedFields(before, next) };
    const nextAuthors = authorsBox.value.split("\n").map((a) => a.trim()).filter(Boolean);
    if (JSON.stringify(nextAuthors) !== JSON.stringify(authors)) p.authors = nextAuthors;
    if (removed.length) p.remove_facets = removed.map(({ facet, value, origin }) => ({ facet, value, ...(origin ? { origin } : {}) }));
    if (newFacet.value.trim() && newValue.value.trim()) p.add_facets = [{ facet: newFacet.value.trim(), value: newValue.value.trim(), origin: "user" }];
    if (Object.keys(p).length === 1) return msg.info("Nothing has changed.");
    if (await msg.attempt(() => run<Item>("library.update_item", p))) saved();
  });

  const folderName = (id: string) => folders.find((f) => f.id === id)?.label ?? "";
  const file = (it.files ?? []).find((f) => f.online && READABLE.has(f.format));
  // A book another device shared has no file here until it is opened; opening it downloads it.
  const later = !file && fromSync(it);
  const readBtn = h("button", { type: "button", class: "primary", disabled: !file && !later, title: file ? "Read it on its own page" : later ? "Downloads from your sync folder, then opens" : "No file of this book can be opened right now" }, icon("reader"), h("span", {}, "Read"));
  readBtn.addEventListener("click", () => (file || later) && readBook({ itemId: it.id, ...(file ? { fileId: file.id } : {}) }));
  const studyBtn = h("button", { type: "button", disabled: !file && !later, title: "Open it in a tab of the Study grid, beside what is open" }, icon("study"), h("span", {}, "Open in Study"));
  studyBtn.addEventListener("click", () => (file || later) && openInStudy({ kind: "book", itemId: it.id, ...(file ? { fileId: file.id } : {}), title: it.title || "Untitled" }));
  const facetLine = (label: string, f?: Facet) => [h("dt", {}, label), h("dd", {}, h("span", {}, facetValue(f?.value)),
    f ? h("small", { class: "hint" }, reasonText(by(f), f.reason)) : null)];
  const lic = it.licence;

  const pane = h("div", { class: "lib-detail-body" },
    h("div", { class: "lib-detail-top" },
      cover({ title: it.title, type: typeNow?.value ?? summary?.type, authors, year: it.year }, true, it.id),
      h("button", { type: "button", class: "icon-btn detail-close", title: "Close", "aria-label": "Close book details", onclick: close }, icon("close"))),
    h("h2", { class: "lib-detail-title", tabindex: "-1" }, it.title || "Untitled"),
    it.subtitle ? h("p", { class: "lib-detail-sub" }, it.subtitle) : null,
    h("p", { class: "lib-detail-by" }, [authors.join(", "), it.year ? String(it.year) : ""].filter(Boolean).join(" · ") || "No author given"),
    it.status !== "online" ? h("p", {}, statusBadge(it.status)) : null,
    h("div", { class: "row lib-detail-actions" }, readBtn, studyBtn),
    h("div", { class: "row" }, button("Remove from library", remove, { class: "link small", title: "Files on disk are kept" })),
    msg.el,
    h("dl", { class: "lib-facts" }, facetLine("Type", typeNow), facetLine("Tradition", tradNow),
      it.language ? [h("dt", {}, "Language"), h("dd", {}, it.language)] : null,
      it.publisher ? [h("dt", {}, "Publisher"), h("dd", {}, it.publisher)] : null,
      it.series ? [h("dt", {}, "Series"), h("dd", {}, it.series, it.series_no ? ` ${it.series_no}` : "")] : null),
    h("div", { class: "row lib-facts-change" }, changeFacets),
    facetEditor,
    h("details", { class: "lib-fold", open: editLicence },
      h("summary", {}, h("span", {}, "Licence"), h("span", { class: "fold-value" }, plainName(lic, it.licence_kind))),
      h("p", {}, licenceLine(lic, "book", () => { licenceEditor.hidden = false; licenceEditor.querySelector<HTMLInputElement>("input:checked")?.focus(); }, it.licence_kind)),
      lic ? h("p", { class: "hint" }, termsText(lic)) : null,
      lic?.origin ? h("p", { class: "hint" }, originText(lic.origin, "book")) : null,
      licenceEditor),
    h("details", { class: "lib-fold" },
      h("summary", {}, h("span", {}, "Files"), h("span", { class: "fold-value" }, String((it.files ?? []).length))),
      h("ul", { class: "files" }, (it.files ?? []).map((f) => h("li", {},
        h("code", {}, f.rel_path || f.path), " ", badge(f.format || "file"), " ",
        f.online ? badge("Online", "ok") : badge("Offline", "warn"),
        f.folder_id && folderName(f.folder_id) ? h("small", { class: "hint" }, ` in ${folderName(f.folder_id)}`) : null)))),
    h("details", { class: "lib-fold" }, h("summary", {}, h("span", {}, "Edit details")), form));
  queueMicrotask(() => {
    if (editFacets) pane.querySelector<HTMLElement>(".facet-edit select")?.focus();
  });
  return pane;
}
