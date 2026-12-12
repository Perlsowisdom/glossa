// The New tab page: what Ctrl+T opens. A quiet list of what the pane's + menu offers (newtabwords.ts), each a link. Choosing one
// turns this tab into that (host.replace), so no further tab opens; a picker or search then shows in this same tab.

import { h } from "../dom";
import { icon } from "../icons";
import { NEW_TAB_GROUPS, stepLink } from "./newtabwords";
import type { DocHost, DocView } from "./view";

export function newTabDoc(host: DocHost): DocView {
  const links: HTMLButtonElement[] = [];
  const groups = NEW_TAB_GROUPS.map((gr, gi) => {
    const hid = `newtab-head-${gi}`;
    const list = h("ul", { class: "plain newtab-list", "aria-labelledby": hid }, gr.items.map((it) => {
      const b = h("button", { type: "button", class: "newtab-link", "data-item": it.id, onclick: () => host.replace(it.spec) }, icon(it.icon), h("span", {}, it.label));
      links.push(b);
      return h("li", {}, b);
    }));
    return h("section", { class: "newtab-group" }, h("h2", { id: hid }, gr.head), list);
  });
  const el = h("div", { class: "doc doc-newtab" }, h("div", { class: "newtab-page" }, h("h1", {}, "New tab"), groups));
  el.addEventListener("keydown", (e) => {
    if (e.key === "Escape" || ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "w")) {
      e.preventDefault();
      e.stopPropagation(); // Ctrl+W closes this tab, not its pane
      host.close();
      return;
    }
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const at = links.indexOf(document.activeElement as HTMLButtonElement);
    const to = stepLink(e.key, at < 0 ? 0 : at, links.length);
    if (to === null) return;
    e.preventDefault();
    links[to]?.focus();
  });
  return { el, focus: () => links[0]?.focus(), destroy() {} };
}
