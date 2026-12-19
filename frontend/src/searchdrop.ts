// The search dropdown under the rail's search icon: one box that searches the Bibles, the library's
// books and the notes at once while you type, and shows the best few of each. Words that name a
// passage also offer to go there. Enter, or "See all", opens the full results in the Search view.

import { Note, Ref, run } from "./api";
import { button, clear, h } from "./dom";
import { markSegments } from "./helpers";
import { Locator, openBook } from "./document/open";
import { noteName, placeOf } from "./notes";
import { navigate } from "./state";
import { openVerse, type SearchTab } from "./views/search";
import { firstLine } from "./workwords";

interface VerseHit { module: string; ref: string; text: string; snippet?: string }
interface BookHit { item_id: string; file_id: string; title: string; heading?: string; locator: Locator; snippet: string }

export interface SearchDropOptions {
  recent: string[];
  // all opens the Search view on a tab with these words; done closes the dropdown.
  all(q: string, tab?: SearchTab): void;
  done(): void;
}

const EACH = 4; // results shown per group
const WAIT_MS = 250; // pause in typing before searching

const marked = (snippet: string) => markSegments(snippet).map((s) => (s.mark ? h("mark", {}, s.text) : s.text));

export function searchDrop(o: SearchDropOptions) {
  const input = h("input", { type: "search", "aria-label": "Search", placeholder: "Words, a passage, a note…", autocomplete: "off",
    "aria-controls": "search-drop-results" });
  const results = h("div", { id: "search-drop-results", class: "search-drop-results", "aria-live": "polite" });
  const form = h("form", { role: "search" }, input);
  let seq = 0;
  let timer = 0;

  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const q = input.value.trim();
    if (q) o.all(q);
  });
  input.addEventListener("input", () => {
    clearTimeout(timer);
    timer = window.setTimeout(() => void search(input.value.trim()), WAIT_MS);
  });
  // Down from the box goes into the results; up and down move between them.
  const el = h("div", { class: "pop-body search-flyout search-drop" }, form, results);
  el.addEventListener("keydown", (e) => {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const items = [input, ...results.querySelectorAll<HTMLElement>("button")];
    const at = items.indexOf(document.activeElement as HTMLElement);
    if (at < 0) return;
    e.preventDefault();
    items[Math.max(0, Math.min(items.length - 1, at + (e.key === "ArrowDown" ? 1 : -1)))].focus();
  });

  function group(label: string, rows: HTMLElement[], tab?: SearchTab, q?: string) {
    if (!rows.length) return null;
    return h("section", { class: "search-drop-group" },
      h("h2", { class: "pop-title" }, label),
      h("ul", { class: "plain" }, rows),
      tab && q ? button(`See all in ${label}`, () => o.all(q, tab), { class: "link see-all" }) : null);
  }

  function row(title: string, badge: string, text: (string | HTMLElement)[], open: () => void) {
    const b = button("", () => { o.done(); open(); }, { class: "search-drop-hit" });
    clear(b, h("span", { class: "row" }, h("strong", {}, title), badge ? h("span", { class: "badge" }, badge) : null),
      text.length ? h("span", { class: "hint" }, text) : null);
    return h("li", {}, b);
  }

  function showRecent() {
    clear(results, o.recent.length
      ? group("Recent searches", o.recent.map((q) => h("li", {}, button(q, () => { input.value = q; void search(q); input.focus(); }, { class: "link" }))))
      : h("p", { class: "hint" }, "Search your Bibles, books and notes. Misspellings and other forms of a word still match."));
  }

  async function search(q: string) {
    const mine = ++seq;
    if (q.length < 2) return showRecent();
    const none = <T>(p: Promise<T>, empty: T) => p.catch(() => empty);
    const [passage, verses, books, notes] = await Promise.all([
      /\d/.test(q) || q.split(/\s+/).length === 1 ? none(run<Ref>("verse.parse", { ref: q }), null) : Promise.resolve(null),
      none(run<VerseHit[]>("bible.search", { query: q, limit: EACH }), []),
      none(run<{ hits: BookHit[] }>("search.query", { query: q, limit: EACH }).then((r) => r.hits), []),
      none(run<Note[]>("note.search", { query: q, limit: EACH }), []),
    ]);
    if (mine !== seq) return; // a later search is on its way
    const groups = [
      passage ? group("Passage", [row(`Go to ${passage.display}`, "", [], () => void openVerse(passage.display))]) : null,
      group("Bibles", verses.map((v) => row(v.ref, v.module, marked(v.snippet || v.text), () => void openVerse(v.ref, v.module))), "bibles", q),
      group("Books", books.map((b) => row([b.title, b.heading].filter(Boolean).join(" · "), "", marked(b.snippet), () => {
        navigate("reader");
        openBook({ itemId: b.item_id, fileId: b.file_id, locator: b.locator });
      })), "library", q),
      group("Notes", notes.map((n) => row(noteName(n), placeOf(n), [firstLine(n.body, 120)], () => { location.hash = `#notes/note/${n.id}`; })), "notes", q),
    ].filter((g) => g !== null);
    clear(results, groups.length ? groups : h("p", { class: "hint" }, "No matches. Press Enter to search with more options."));
  }

  showRecent();
  return { el, focus: () => input.focus() };
}
