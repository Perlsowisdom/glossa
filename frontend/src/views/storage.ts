// Settings → Storage: the places books and Bibles are kept (folders here, the synced copy, other
// devices), which places have each one, and keeping a book on this device or freeing its space.
// The rules are in the core (storage.overview, storage.free, sync.fetch).

import { Message, run } from "../api";
import { segmented } from "../controls";
import { badge, button, clear, h } from "../dom";
import { formatTime } from "../helpers";
import { fetchBook, refreshSync, showProblem } from "../syncstate";
import { sizeText } from "../syncwords";

interface Place { id: string; kind: "folder" | "bibles" | "sync" | "device"; name: string; path?: string; online: boolean; note?: string; count: number; bytes: number; at?: number }
interface Book { id: string; kind: "book" | "bible"; title: string; bytes: number; places: string[]; here: boolean; can_keep: boolean; can_free: boolean }
interface Overview { places: Place[]; books: Book[] }

export function storageSection(): { el: HTMLElement; show: () => void } {
  const msg = new Message();
  const places = h("div", { class: "settings-card" });
  const books = h("div", { class: "settings-card" });
  const search = h("input", { type: "search", placeholder: "Find a book", "aria-label": "Find a book" }) as HTMLInputElement;
  let onlyOne = false;
  let data: Overview = { places: [], books: [] };
  let busy = false;

  const filter = segmented({ label: "Which books to list", options: [["all", "All"], ["one", "Only one copy"]], value: "all", onChange: (v) => { onlyOne = v === "one"; paintBooks(); } });
  search.addEventListener("input", () => paintBooks());

  function placeRow(p: Place): HTMLElement {
    const detail = [p.path, p.kind === "device" && p.at ? `as of ${formatTime(p.at)}` : ""].filter(Boolean).join(" · ");
    return h("div", { class: "storage-row" },
      h("div", {},
        h("strong", {}, p.name), " ",
        p.kind === "device" ? badge("Other device") : p.online ? badge("Available", "ok") : badge(p.note ?? "Not available", "warn"),
        detail ? h("small", { class: "hint" }, detail) : null),
      h("span", {}, p.kind === "sync" && !p.online ? "" : `${p.count} ${p.kind === "folder" ? "book" : p.kind === "bibles" ? "Bible" : "item"}${p.count === 1 ? "" : "s"} · ${sizeText(p.bytes)}`));
  }

  async function act(work: () => Promise<unknown>) {
    if (busy) return;
    busy = true;
    msg.clear();
    try {
      await work();
    } catch (e) {
      showProblem(msg, e);
    } finally {
      busy = false;
    }
    await load();
  }

  function bookRow(b: Book): HTMLElement {
    const names = data.places.filter((p) => b.places.includes(p.id)).map((p) => p.name);
    return h("div", { class: "storage-row" },
      h("div", {},
        h("strong", {}, b.title), " ",
        b.kind === "bible" ? badge("Bible") : null, " ",
        b.places.length === 1 ? badge("Only one copy", "warn") : null,
        h("small", { class: "hint" }, names.join(", ") || "No copy found")),
      h("div", { class: "row" },
        h("span", { class: "hint" }, sizeText(b.bytes)),
        b.can_keep ? button("Keep on this device", () => void act(async () => {
          await refreshSync(); // the status may date from before sync was set up or unlocked
          await fetchBook(b.id, msg);
        })) : null,
        b.can_free ? button("Free up space", () => void act(() => run("storage.free", { item_id: b.id }))) : null));
  }

  function paintBooks() {
    const q = search.value.trim().toLowerCase();
    const list = data.books.filter((b) => (!onlyOne || b.places.length === 1) && b.title.toLowerCase().includes(q));
    clear(books, list.length ? list.map(bookRow) : h("p", { class: "hint" }, data.books.length ? "Nothing matches." : "No books yet."));
  }

  async function load() {
    try {
      data = await run<Overview>("storage.overview");
    } catch (e) {
      return showProblem(msg, e);
    }
    clear(places, data.places.length ? data.places.map(placeRow) : h("p", { class: "hint" }, "Nothing is stored yet."));
    paintBooks();
  }

  const el = h("div", {},
    h("h3", {}, "Places"), places,
    h("h3", {}, "Books and Bibles"),
    h("div", { class: "row wrap" }, search, filter),
    h("p", { class: "hint" }, "Free up space removes only copies that came from your other devices, after checking the synced copy. If a cloud app carries your sync folder, make sure it has finished uploading first. Other devices are shown as they were at their last sync."),
    msg.el, books);
  return { el, show: () => void load() };
}
