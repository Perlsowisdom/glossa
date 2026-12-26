// Search: tabs for words in the installed Bibles, words in the library's books, notes, and books that
// cite a passage (views/librarysearch.ts). The rail's search dropdown (searchdrop.ts) shows the best
// few of each as you type and opens this view for the rest.

import { installedBibles } from "../bibles";
import { bibleBooks, type BibleBook } from "../biblebooks";
import { openBook, type Locator } from "../document/open";
import { chip } from "../controls";
import { Message, Module, Note, Ref, paramEnum, run } from "../api";
import { clear, field, h, select } from "../dom";
import { markSegments } from "../helpers";
import { navigate, setModules, setPassage, state } from "../state";
import { grammarPanel } from "./grammarsearch";
import { citingPanel, librarySearchPanel } from "./librarysearch";
import { noteName, placeOf } from "../notes";
import { firstLine } from "../workwords";
import { icon } from "../icons";
import { onPhone } from "../phone";

interface Hit {
  id: number;
  end: number;
  module: string;
  ref: string;
  text: string;
  snippet?: string;
  score: number;
}

const BOOK = "book:";

interface BookHit {
  item_id: string;
  file_id: string;
  title: string;
  heading?: string;
  locator: Locator;
  snippet: string;
}

const MODE_LABELS: Record<string, string> = {
  all: "All the words", any: "Any of the words", phrase: "Exact phrase", fts: "Search syntax",
};

export type SearchTab = "bibles" | "library" | "notes";

// Other parts of the app (the rail's search dropdown, the Reader's search box) search through
// searchFor; the Search view runs the words on the tab asked for when it is next shown.
let pending: { words: string; tab: SearchTab } | null = null;

export function searchFor(words: string, tab: SearchTab = "bibles") {
  if (!words.trim()) return;
  pending = { words: words.trim(), tab };
  navigate("search");
}

// openVerse shows a passage in the Reader, adding the Bible it was found in when it is not shown.
export async function openVerse(ref: string, module?: string): Promise<boolean> {
  const p = await run<Ref>("verse.parse", { ref }).catch(() => null);
  if (!p) return false;
  if (module && !state.modules.includes(module)) setModules([module, ...state.modules]);
  navigate("reader");
  setPassage(p.display, p);
  return true;
}

export function searchView() {
  const msg = new Message();
  const query = h("input", { type: "search", id: "search-q", autocomplete: "off", placeholder: "e.g. love one another" });
  const mode = select([], "all");
  paramEnum("bible.search", "mode").then((ms) => ms.forEach((m) => mode.append(h("option", { value: m, selected: m === "all" }, MODE_LABELS[m] ?? m))));
  const within = h("input", { type: "text", placeholder: "e.g. John, or Rom–Gal", autocomplete: "off" });
  const strong = h("input", { type: "text", placeholder: "e.g. G26", autocomplete: "off" });
  const modules = h("div", { class: "module-picker", role: "group", "aria-label": "Bibles to search" });
  const results = h("ol", { class: "results" });
  const count = h("p", { class: "hint", role: "status", "aria-live": "polite" });
  let installed: Module[] = [];
  let books: BibleBook[] = [];

  const submit = h("button", { type: "submit", class: "primary" }, "Search");
  // A phone shows the box alone; how to match and where to look are folded under it.
  const form = h("form", { class: "card", role: "search", "aria-label": "Search the Bibles" }, onPhone() ? [
    h("div", { class: "phone-search" }, query, submit),
    h("details", { class: "phone-filters" }, h("summary", {}, icon("sliders"), "Filters"),
      field("Match", mode),
      field("Only in", within, "Optional reference range"),
      field("Strong's number", strong, "Optional; for Bibles tagged with Strong's numbers"),
      modules),
  ] : [
    h("div", { class: "grid3" },
      field("Words", query),
      field("Match", mode),
      field("Only in", within, "Optional reference range")),
    h("div", { class: "grid3" }, field("Strong's number", strong, "Optional; for Bibles tagged with Strong's numbers")),
    modules,
    h("div", { class: "row" }, submit),
  ]);
  if (onPhone()) query.setAttribute("aria-label", "Words");
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    if (onPhone()) query.blur(); // puts the keyboard away, so the results show
    search();
  });

  // Before the first search a phone offers a few to tap, rather than an empty page.
  const start = onPhone() ? h("div", { class: "empty-state" }, h("span", { class: "empty-icon" }, icon("search")),
    h("p", { class: "empty-title" }, "Search your Bibles"), h("p", { class: "hint" }, "Type a word or a phrase, or try one of these."),
    h("div", { class: "phone-tries" }, ["love one another", "light of the world", "born again"].map((w) =>
      h("button", { type: "button", onclick: () => { query.value = w; void search(); } }, w)))) : null;
  const bibleTab = h("div", {},
    h("p", { class: "hint" }, "Searches the text of your installed Bibles, and of library books typed Bible."),
    form, msg.el, count, results, start);
  const library = librarySearchPanel();
  const notes = notesPanel();
  const citing = citingPanel();
  const grammar = grammarPanel(async (ref, module) => {
    if (!(await openVerse(ref, module))) msg.error(`Could not open ${ref}.`);
  });
  const tabs = searchTabs([
    { id: "bibles", label: "Bibles", el: bibleTab, focus: () => query.focus(), words: () => query.value, take: (w) => { query.value = w; void search(); } },
    { id: "library", label: "Books", el: library.el, focus: library.focus, show: library.show, words: library.words, take: (w) => void library.ask(w) },
    { id: "notes", label: "Notes", el: notes.el, focus: notes.focus, words: () => notes.words(), take: (w) => void notes.ask(w) },
    { id: "citing", label: "Books citing a passage", el: citing.el, focus: citing.focus, show: citing.show },
    { id: "grammar", label: "Greek and Hebrew", el: grammar.el, focus: grammar.focus },
  ]);
  const el = h("div", { class: "view" }, h("h1", {}, "Search"), tabs.el);

  async function search() {
    const p: Record<string, unknown> = { mode: mode.value || "all", limit: 200 };
    if (query.value.trim()) p.query = query.value.trim();
    if (strong.value.trim()) p.strong = strong.value.trim();
    if (within.value.trim()) p.ref = within.value.trim();
    const chosen = [...modules.querySelectorAll<HTMLInputElement>("input:checked")].map((b) => b.value);
    const bookIds = chosen.filter((v) => v.startsWith(BOOK)).map((v) => v.slice(BOOK.length));
    const mods = chosen.filter((v) => !v.startsWith(BOOK));
    if (mods.length) p.modules = mods;
    start?.remove();
    count.textContent = "Searching…";
    // Books are searched by their words only: a verse range or Strong's number applies to Bibles.
    const inBooks = bookIds.length > 0 && !!query.value.trim() && !strong.value.trim() && !within.value.trim();
    const hits = bookIds.length > 0 && mods.length === 0 ? [] : await msg.attempt(() => run<Hit[]>("bible.search", p));
    if (!hits) return void (count.textContent = "");
    const bookHits = inBooks ? ((await msg.attempt(() => run<{ hits: BookHit[] }>("search.query", { query: query.value.trim(), mode: mode.value || "all", item_ids: bookIds, limit: 50 })))?.hits ?? []) : [];
    const total = hits.length + bookHits.length;
    count.textContent = total === 0 ? "No matches." : `${total} matches${hits.length === 200 ? " (showing the best 200 Bible verses)" : ""}.`;
    clear(results, [...bookHits.map((hit) => {
      const open = h("button", { type: "button", class: "link" }, [hit.title, hit.heading].filter(Boolean).join(" · "));
      open.addEventListener("click", () => {
        navigate("reader");
        openBook({ itemId: hit.item_id, fileId: hit.file_id, locator: hit.locator });
      });
      return h("li", {}, h("div", { class: "row" }, open, h("span", { class: "badge" }, "book")),
        h("p", {}, markSegments(hit.snippet).map((s) => (s.mark ? h("mark", {}, s.text) : s.text))));
    }), ...hits.map((hit) => {
      const name = installed.find((m) => m.id === hit.module)?.abbreviation || hit.module;
      const segs = markSegments(hit.snippet || hit.text);
      const open = h("button", { type: "button", class: "link" }, hit.ref);
      open.addEventListener("click", () => openRef(hit));
      return h("li", {},
        h("div", { class: "row" }, open, h("span", { class: "badge" }, name)),
        h("p", {}, segs.map((s) => (s.mark ? h("mark", {}, s.text) : s.text))));
    })]);
  }

  async function openRef(hit: Hit) {
    if (!(await openVerse(hit.ref, hit.module))) msg.error(`Could not open ${hit.ref}.`);
  }

  async function show() {
    const asked = pending;
    pending = null;
    if (asked?.tab === "library") {
      tabs.select(1);
      return library.ask(asked.words);
    }
    if (asked?.tab === "notes") {
      tabs.select(2);
      return notes.ask(asked.words);
    }
    if (asked) {
      tabs.select(0);
      query.value = asked.words;
    }
    installed = await installedBibles();
    books = await bibleBooks();
    const checked = new Set([...modules.querySelectorAll<HTMLInputElement>("input:checked")].map((b) => b.value));
    clear(modules, h("span", { class: "hint" }, installed.length || books.length ? "Bibles:" : "No Bibles installed."),
      installed.map((m) => chip({ label: m.abbreviation || m.id, title: m.name, value: m.id, checked: checked.size ? checked.has(m.id) : true })),
      books.map((b) => chip({ label: `${b.title} · book`, title: `${b.title}, a library book typed Bible`, value: BOOK + b.id, checked: checked.size ? checked.has(BOOK + b.id) : true })));
    if (asked) await search();
  }

  // notesPanel finds notes by their words, tags and title, newest first.
  function notesPanel() {
    const nmsg = new Message();
    const words = h("input", { type: "search", autocomplete: "off", placeholder: "e.g. covenant" });
    const found = h("ol", { class: "results" });
    const said = h("p", { class: "hint", role: "status", "aria-live": "polite" });
    const nform = h("form", { class: "card", role: "search", "aria-label": "Search the notes" },
      h("div", { class: "grid3" }, field("Words", words, "In a note's title, text or tags")),
      h("div", { class: "row" }, h("button", { type: "submit", class: "primary" }, "Search notes")));
    nform.addEventListener("submit", (e) => {
      e.preventDefault();
      void find();
    });
    async function find() {
      if (!words.value.trim()) return;
      said.textContent = "Searching…";
      const list = await nmsg.attempt(() => run<Note[]>("note.search", { query: words.value.trim(), limit: 100 }));
      if (!list) return void (said.textContent = "");
      said.textContent = list.length === 0 ? "No matches." : `${list.length}${list.length === 100 ? "+" : ""} ${list.length === 1 ? "note" : "notes"}.`;
      clear(found, list.map((n) => {
        const open = h("button", { type: "button", class: "link" }, noteName(n));
        open.addEventListener("click", () => { location.hash = `#notes/note/${n.id}`; });
        const place = placeOf(n);
        return h("li", {}, h("div", { class: "row" }, open, place ? h("span", { class: "badge" }, place) : null),
          h("p", {}, firstLine(n.body, 200)));
      }));
    }
    return {
      el: h("div", {}, nform, nmsg.el, said, found),
      focus: () => words.focus(),
      words: () => words.value,
      ask(q: string) {
        words.value = q;
        return find();
      },
    };
  }

  return { el, show, focus: tabs.focus };
}

interface Tab {
  id: string;
  label: string;
  el: HTMLElement;
  focus(): void;
  show?(): void;
  // A tab that searches by words gives them, and takes those of the tab the person comes from.
  words?(): string;
  take?(words: string): void;
}

// searchTabs is a tab list (arrow keys move between tabs) over one panel per tab.
function searchTabs(tabs: Tab[]) {
  let current = 0;
  let typed = ""; // the words last being searched for, carried from tab to tab
  // choose is the person picking a tab: it opens with the words they were searching for.
  const choose = (i: number, focus: boolean) => {
    typed = tabs[current].words?.().trim() || typed;
    select(i, focus);
    const t = tabs[i];
    if (typed && t.take && t.words!().trim() !== typed) t.take(typed);
  };
  const buttons = tabs.map((t, i) => {
    const b = h("button", { type: "button", role: "tab", id: `search-tab-${t.id}`, "aria-controls": `search-panel-${t.id}` }, t.label);
    b.addEventListener("click", () => choose(i, true));
    b.addEventListener("keydown", (e) => {
      const d = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
      if (!d) return;
      e.preventDefault();
      choose((current + d + tabs.length) % tabs.length, false);
      buttons[current].focus();
    });
    t.el.id = `search-panel-${t.id}`;
    t.el.setAttribute("role", "tabpanel");
    t.el.setAttribute("aria-labelledby", b.id);
    return b;
  });
  function select(i: number, focus: boolean) {
    current = i;
    const strip = buttons[i].parentElement;
    if (strip && onPhone()) strip.scrollLeft = buttons[i].offsetLeft - 16;
    tabs.forEach((t, j) => {
      t.el.hidden = j !== i;
      buttons[j].setAttribute("aria-selected", String(j === i));
      buttons[j].tabIndex = j === i ? 0 : -1;
    });
    tabs[i].show?.();
    if (focus) tabs[i].focus();
  }
  select(0, false);
  const el = h("div", {}, h("div", { class: "tabs", role: "tablist", "aria-label": "What to search" }, buttons), tabs.map((t) => t.el));
  return { el, focus: () => tabs[current].focus(), select: (i: number) => select(i, false) };
}
