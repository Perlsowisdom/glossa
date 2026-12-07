// Find new plugins: the reviewed store's plugins and themes, with search, a filter by kind, a details view, and Install or Update.
// The store is only asked when the page is opened (open()), never before.

import { Message, run } from "../api";
import { badge, button, clear, h } from "../dom";
import { KIND_WORDS, Kind, KindFilter, browseOrder } from "../pluginlist";
import { StoreItem, StoreList, forgetUpdate, rememberStore, takeStoreWords } from "../pluginstate";
import { fromStore } from "./plugininstall";

const KINDS: [KindFilter, string][] = [["all", "All"], ["connection", "Connections"], ["tool", "Tools"], ["sync", "Sync"], ["theme", "Themes"]];

export function browseView(msg: Message, o: { changed(): void }): { el: HTMLElement; open: () => Promise<void> } {
  let list: StoreList = { items: [], skipped: [] };
  let query = "";
  let kind: KindFilter = "all";
  let detail: string | null = null;
  const results = h("div", { class: "store-list", "data-store": "list" });
  const search = h("input", { type: "search", class: "plugin-search", placeholder: "Search plugins and themes", "aria-label": "Search the store", autocomplete: "off", "data-browse-search": "1" }) as HTMLInputElement;
  const kinds = h("select", { "aria-label": "Show", "data-browse-kind": "1" }, KINDS.map(([v, l]) => h("option", { value: v }, l))) as HTMLSelectElement;
  const controls = h("div", { class: "row wrap plugin-toolbar" }, search, kinds);
  const el = h("div", { class: "plugin-browse", "data-plugin-view": "browse" },
    h("p", { class: "hint" }, "Plugins and themes that a person at Glossa has reviewed. Opening this page fetches the list from GitHub (the store’s own page) and sends nothing about you."),
    controls, results);
  search.addEventListener("input", () => { query = search.value; draw(); });
  kinds.addEventListener("change", () => { kind = kinds.value as KindFilter; draw(); });

  async function open() {
    detail = null;
    const words = takeStoreWords();
    if (words) { query = words; search.value = words; }
    controls.hidden = true;
    msg.info("Fetching the list…");
    clear(results);
    try {
      list = await run<StoreList>("store.index");
      rememberStore(list.items);
      msg.info("");
      controls.hidden = false;
      draw();
    } catch (e) {
      msg.error(e);
    }
  }

  function draw() {
    if (detail) {
      const it = list.items.find((i) => i.id === detail);
      if (it) return clear(results, details(it));
      detail = null;
    }
    controls.hidden = false;
    const shown = browseOrder(list.items, query, kind);
    clear(results,
      shown.length ? shown.map(row)
        : list.items.length ? h("p", { class: "hint", "data-store": "nomatch" }, "Nothing matches.")
        : h("p", { class: "hint", "data-store": "empty" }, "The store lists nothing yet."),
      list.skipped.length ? h("p", { class: "hint" }, `${list.skipped.length} listing${list.skipped.length === 1 ? "" : "s"} could not be read and left out.`) : null);
  }

  // action is what the person can do with an item: Install, Update, nothing (it is installed), or why not.
  function action(it: StoreItem): HTMLElement {
    if (it.needs_newer_glossa) return h("p", { class: "hint" }, `It needs Glossa ${it.min_glossa} or newer.`);
    if (it.installed && !it.update) return badge("Installed", "");
    return button(it.update ? "Update" : "Install", async (e) => {
      const b = e.currentTarget as HTMLButtonElement;
      b.disabled = true;
      const done = await fromStore(it, msg);
      b.disabled = false;
      if (done) {
        forgetUpdate(it.id);
        draw();
        o.changed();
      }
    }, { "data-store-install": it.id, "aria-label": `${it.update ? "Update" : "Install"} ${it.name}` });
  }

  function row(it: StoreItem): HTMLElement {
    return h("section", { class: "settings-card plugin-card", "data-store-item": it.id, "aria-label": it.name },
      h("div", { class: "connection-head" }, h("h4", {}, it.name), h("span", { class: "plugin-version" }, `Version ${it.version}`), badge(KIND_WORDS[it.kind as Kind], ""),
        it.update ? badge(`Update from ${it.installed_version}`, "warn") : null),
      h("p", { class: "hint" }, `By ${it.author}. Licence: ${it.licence}.`),
      h("p", {}, it.description),
      it.update && it.more_permissions?.length ? h("p", { class: "msg warn" }, "This update asks for more than before. You will be asked again.") : null,
      h("div", { class: "row" }, button("Details", () => { detail = it.id; draw(); results.scrollIntoView?.({ block: "start" }); }, { "data-store-details": it.id, "aria-label": `Details of ${it.name}` }), action(it)));
  }

  function details(it: StoreItem): HTMLElement {
    controls.hidden = true;
    return h("section", { class: "settings-card plugin-details", "data-store-detail": it.id, "aria-label": it.name },
      h("div", { class: "row" }, button("← All plugins and themes", () => { detail = null; draw(); }, { "data-store-detail-back": "1" })),
      h("div", { class: "connection-head" }, h("h4", {}, it.name), badge(KIND_WORDS[it.kind as Kind], ""),
        it.update ? badge("Update available", "warn") : it.installed ? badge("Installed", "") : null),
      h("p", {}, it.description),
      h("dl", { class: "plugin-facts" },
        h("dt", {}, "Version"), h("dd", {}, it.version + (it.installed_version && it.installed_version !== it.version ? ` (you have ${it.installed_version})` : "")),
        h("dt", {}, "Author"), h("dd", {}, it.author),
        h("dt", {}, "Licence"), h("dd", {}, it.licence),
        h("dt", {}, "Needs Glossa"), h("dd", {}, `${it.min_glossa} or newer`)),
      h("div", { class: "plugin-perms" }, it.permissions.length
        ? [h("h4", {}, "It asks to"), h("ul", {}, it.permissions.map((x) => h("li", {}, x)))]
        : h("p", { class: "hint" }, "It asks for no permissions.")),
      it.update && it.more_permissions?.length ? h("p", { class: "msg warn" }, "This update asks for more than before. You will be asked again.") : null,
      h("div", { class: "row" }, action(it)));
  }

  return { el, open };
}
