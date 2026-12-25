// The left rail: the places (Search, Library, Reader, Study, Documents), the Reader's tools under them
// (Find, Bibles, Reading settings, Grid presets, More: views/reader.ts sets them), and Rail settings and Help at the bottom. Condensed shows icons with a tooltip on hover and
// on keyboard focus; Expanded adds labels. With "Hide automatically" the rail slides away and comes
// back over the page when the pointer reaches the left edge, from the "show rail" button, or from
// Alt+0 or F6. Focus (a note or sermon in Read mode) hides the rail the same way, whatever the setting, and Esc puts it away. At phone width the same element becomes a dock at the bottom (style.css).

import { chip, named, segmented, settingRow, tip, toggleSwitch } from "../controls";
import { bound } from "../api";
import { button, h } from "../dom";
import { icon } from "../icons";
import { closePopover, popoverOpen, togglePopover } from "../popover";
import {
  HIDEABLE, PLACES, PlaceId, RAIL_PLACES, ReaderMode, addRecent, railPlaces, toggleHidden,
} from "../shellwords";
import { loadPref, onPrefs, prefs, savePref, setPrefs } from "../state";
import { onSync, syncNow } from "../syncstate";
import { reportProblem } from "../problems";
import { onRailTools } from "./railtools";
import { overflowName, shortcut } from "./railwords";
import { onUpdateReady, updateReady, updateSection } from "../updates";
import { indicator } from "../syncwords";
import { searchDrop } from "../searchdrop";
import type { SearchTab } from "../views/search";

export interface RailHooks {
  go(place: PlaceId): void;
  search(query: string, tab?: SearchTab): void;
  settings(page?: string): void;
  menu?(anchor: HTMLElement): void; // the Menu button at the top (shell/menu.ts)
}

// A tool the Reader puts on the rail while it is shown: an icon (or the text glyph "Aa") that opens a popover or runs an action
// beside the icon. Find and Bibles are in the first group, the rest in the second.
export interface RailTool {
  id: string;
  label: string;
  group: "find" | "layout";
  icon?: string;
  glyph?: string;
  popup?: "dialog" | "menu";
  keys?: string;
  className?: string;
  run(anchor: HTMLElement, onClose: () => void): void;
}

const GROUPS: { id: RailTool["group"]; label: string }[] = [
  { id: "find", label: "Find and go" },
  { id: "layout", label: "Reading and layout" },
];

const ICONS: Record<string, string> = { search: "search", library: "library", reader: "reader", study: "study", work: "work" };
const RECENT_KEY = "glossa.search.recent";

function placeLabel(p: PlaceId): string {
  return PLACES.find((x) => x.id === p)?.label ?? p;
}

// item is one rail entry: an icon and a label, which Condensed shows as a tooltip.
function item(tag: "a" | "button", name: string, label: string, attrs: Record<string, unknown>): HTMLElement {
  return h(tag as "a", { class: "rail-item", ...attrs }, icon(name), h("span", { class: "rail-label" }, label));
}

export function rail(shell: HTMLElement, hooks: RailHooks) {
  let place: PlaceId = "reader";

  const links = new Map<PlaceId, HTMLElement>();
  for (const p of RAIL_PLACES) {
    const key = RAIL_PLACES.indexOf(p) + 1;
    const el = p === "search"
      ? item("button", "search", placeLabel(p), { type: "button", "aria-haspopup": "dialog", "aria-expanded": "false", "aria-keyshortcuts": `Alt+${key}` })
      : item("a", ICONS[p], placeLabel(p), { href: `#${PLACES.find((x) => x.id === p)!.views[0].id}`, "aria-keyshortcuts": `Alt+${key}` });
    el.addEventListener("click", (e) => {
      e.preventDefault();
      if (p === "search") openSearch(el);
      else hooks.go(p);
    });
    links.set(p, el);
  }
  // The Reader's tools (setTools). Items are kept between calls so the keyboard stays on the one that was pressed.
  const toolsBox = h("div", { class: "rail-tools", role: "group", "aria-label": "Reader tools", hidden: true });
  const toolEls = new Map<string, { el: HTMLElement; tool: RailTool }>();
  let tools: RailTool[] = [];
  let toolsSig = "";
  function paintTools() {
    toolsBox.hidden = !(tools.length > 0 && (place === "study" || place === "reader"));
    paintMore();
    const sig = JSON.stringify(tools.map((t) => [t.id, t.label, t.group, t.icon, t.glyph, t.popup, t.keys, t.className]));
    for (const t of tools) if (toolEls.has(t.id)) toolEls.get(t.id)!.tool = t;
    if (sig === toolsSig) return;
    toolsSig = sig;
    const keep = new Set(tools.map((t) => t.id));
    for (const id of [...toolEls.keys()]) if (!keep.has(id)) toolEls.delete(id);
    const kids: HTMLElement[] = [];
    for (const g of GROUPS) {
      const mine = tools.filter((t) => t.group === g.id);
      if (mine.length === 0) continue;
      kids.push(h("div", { class: "rail-sep", role: "separator" }), h("div", { class: "rail-cap", "aria-hidden": "true" }, g.label));
      for (const t of mine) {
        let e = toolEls.get(t.id);
        if (!e) {
          const attrs: Record<string, unknown> = { type: "button", class: `rail-item rail-tool ${t.className ?? ""}`, "data-tool": t.id };
          if (t.popup) { attrs["aria-haspopup"] = t.popup; attrs["aria-expanded"] = "false"; }
          if (t.keys) attrs["aria-keyshortcuts"] = t.keys;
          const el = t.icon ? item("button", t.icon, t.label, attrs)
            : h("button", attrs as never, h("span", { class: "rail-aa", "aria-hidden": "true" }, t.glyph ?? ""), h("span", { class: "rail-label" }, t.label));
          e = { el, tool: t };
          const entry = e;
          el.addEventListener("click", () => entry.tool.run(el, afterPopover));
          toolEls.set(t.id, e);
        }
        kids.push(e.el);
      }
    }
    toolsBox.replaceChildren(...kids);
  }
  const settingsBtn = item("button", "sliders", "Rail settings", { type: "button", "aria-haspopup": "dialog", "aria-expanded": "false" });
  // At phone width the rail is a dock that cannot be condensed or hidden, so this entry is plain Settings.
  const phone = typeof matchMedia === "function" ? matchMedia("(max-width: 700px)") : null;
  const paintSettings = () => {
    settingsBtn.querySelector(".rail-label")!.textContent = phone?.matches ? "Settings" : "Rail settings";
    if (phone?.matches) settingsBtn.removeAttribute("aria-haspopup");
    else settingsBtn.setAttribute("aria-haspopup", "dialog");
  };
  phone?.addEventListener("change", paintSettings);
  paintSettings();
  settingsBtn.addEventListener("click", () => phone?.matches ? hooks.settings() : togglePopover(settingsBtn, () => h("div", { class: "pop-body" },
    h("h2", { class: "pop-title" }, "Rail settings"),
    railControls(),
    button("All settings…", () => { closePopover(); hooks.settings(); }, { class: "link", "aria-keyshortcuts": "Control+," })),
  { label: "Rail settings", side: side(), onClose: afterPopover }));
  const helpBtn = item("button", "help", "Help", { type: "button", "aria-haspopup": "dialog", "aria-expanded": "false" });
  helpBtn.addEventListener("click", () => togglePopover(helpBtn, () => helpContent(hooks), { label: "Help", side: side(), onClose: afterPopover }));

  // The web browser (ADR 0033), where the desktop app has it: its own window.
  const webBtn = item("button", "globe", "Web browser", { type: "button", class: "rail-item rail-web", hidden: !bound()?.OpenWebBrowser });
  webBtn.addEventListener("click", () => {
    bound()?.OpenWebBrowser?.().catch((e) => togglePopover(webBtn,
      () => h("div", { class: "pop-body" }, h("p", {}, `The web browser did not open. ${e}`)),
      { label: "Web browser", side: side(), onClose: afterPopover }));
  });

  // Phone width: the dock has no room for the tools or Help, so one button holds them (style.css shows it there only).
  // With tools it opens a menu of them and Help, with the same icons, labels and shortcuts; without, it is Help.
  const moreBtn = item("button", "more", "Tools", { type: "button", class: "rail-item rail-more", "aria-haspopup": "menu", "aria-expanded": "false" });
  const shownTools = () => (place === "study" || place === "reader" ? tools : []);
  function paintMore() {
    const n = overflowName(shownTools().length);
    moreBtn.setAttribute("aria-label", n.name);
    moreBtn.setAttribute("aria-haspopup", shownTools().length > 0 ? "menu" : "dialog");
    moreBtn.querySelector(".rail-label")!.textContent = n.label;
    moreBtn.replaceChild(icon(shownTools().length > 0 ? "more" : "help"), moreBtn.querySelector(".icon")!);
  }
  // In a phone's dock a popover opens above the dock, inside the window, not beside the button.
  function aboveDock(el: HTMLElement | null) {
    if (!el || side() !== "below") return;
    const put = () => {
      const r = moreBtn.getBoundingClientRect();
      const vw = document.documentElement.clientWidth;
      el.style.left = "8px"; // measured from the left edge, so the width isn't squeezed by the place beside the button
      el.style.maxWidth = `${vw - 16}px`;
      el.style.maxHeight = `${Math.max(120, r.top - 16)}px`;
      el.style.overflowY = "auto";
      el.style.left = `${Math.max(8, Math.min(r.left, vw - el.offsetWidth - 8))}px`;
      el.style.top = `${Math.max(8, r.top - el.offsetHeight - 6)}px`;
    };
    put();
    // A popover that grows after it opens (Help's update line) is placed again by popover.ts: put it back above the dock.
    const watch = new MutationObserver(() => {
      watch.disconnect();
      put();
      if (el.isConnected) watch.observe(el, { attributes: true, attributeFilter: ["style"] });
    });
    watch.observe(el, { attributes: true, attributeFilter: ["style"] });
  }
  const lastPopover = () => [...document.body.querySelectorAll<HTMLElement>(":scope > .popover")].pop() ?? null;
  function openMore() {
    const list = shownTools();
    if (list.length === 0) {
      togglePopover(moreBtn, () => helpContent(hooks), { label: "Help", side: "below", onClose: afterPopover });
      aboveDock(lastPopover());
      return;
    }
    const entry = (label: string, ic: Node, keys: string | undefined, go: () => void) => {
      const b = h("button", { type: "button", class: "menu-item rail-more-item" },
        ic, h("span", { class: "rail-more-label" }, label), keys ? h("kbd", {}, shortcut(keys)) : []);
      if (keys) b.setAttribute("aria-keyshortcuts", keys);
      b.addEventListener("click", go);
      return b;
    };
    togglePopover(moreBtn, () => h("div", { class: "menu-list" },
      list.map((t) => {
        const ic = t.icon ? icon(t.icon) : h("span", { class: "rail-aa", "aria-hidden": "true" }, t.glyph ?? "");
        return entry(t.label, ic, t.keys, () => {
          closePopover();
          t.run(moreBtn, afterPopover);
          aboveDock(lastPopover());
        });
      }),
      entry("Help", icon("help"), undefined, () => {
        closePopover();
        togglePopover(moreBtn, () => helpContent(hooks), { label: "Help", side: "below", onClose: afterPopover });
        aboveDock(lastPopover());
      })), { label: "Tools", side: "below", menu: true, onClose: afterPopover });
    aboveDock(lastPopover());
    lastPopover()?.querySelector<HTMLElement>("[role=menuitem]")?.focus();
  }
  moreBtn.addEventListener("click", openMore);

  // The small sync status: only there once sync is set up. It says how things stand and opens Settings → Sync.
  const syncBtn = item("a", "sync", "Sync", { href: "#settings/sync", class: "rail-item rail-sync", hidden: true });
  syncBtn.addEventListener("click", (e) => {
    e.preventDefault();
    hooks.settings("sync");
  });
  const paintSync = () => {
    const i = indicator(syncNow.status);
    syncBtn.hidden = !i;
    if (!i) return;
    syncBtn.dataset.state = i.state;
    syncBtn.title = i.label;
    syncBtn.setAttribute("aria-label", i.label);
    syncBtn.querySelector(".rail-label")!.textContent = i.short;
  };
  onSync(paintSync);

  // A newer version is ready: shown until it is installed, even after "Later" on the notice. Opens Settings → Updates.
  const updateBtn = item("a", "download", "Update", { href: "#settings/updates", class: "rail-item rail-update", hidden: true });
  updateBtn.addEventListener("click", (e) => {
    e.preventDefault();
    hooks.settings("updates");
  });
  const paintUpdate = () => {
    const u = updateReady();
    updateBtn.hidden = !u;
    if (!u) return;
    const label = `Glossa ${u.version} is ready. Open Settings, Updates.`;
    updateBtn.title = label;
    updateBtn.setAttribute("aria-label", label);
  };
  onUpdateReady(paintUpdate);
  paintUpdate();

  // The ? button gets a dot while a newer version is ready, with a tooltip that says so.
  const paintHelp = () => {
    const ready = !!updateReady();
    helpBtn.classList.toggle("rail-has-update", ready);
    if (ready) {
      helpBtn.title = "Help (update ready)";
      helpBtn.setAttribute("aria-label", "Help (update ready)");
    } else {
      helpBtn.removeAttribute("title");
      helpBtn.removeAttribute("aria-label");
    }
  };
  onUpdateReady(paintHelp);
  paintHelp();

  // The Menu button sits first on the rail. It is not a ".rail-item": the places list stays the places.
  const menuBtn = h("button", { type: "button", class: "rail-menu", "aria-haspopup": "menu", "aria-expanded": "false" }, icon("menu"), h("span", { class: "rail-label" }, "Menu"));
  menuBtn.addEventListener("click", () => hooks.menu?.(menuBtn));
  menuBtn.hidden = !hooks.menu;

  const nav = h("nav", { class: "rail", "aria-label": "Places" },
    h("div", { class: "rail-top" }, menuBtn, [...links.values()], moreBtn, toolsBox),
    h("div", { class: "rail-bottom" }, updateBtn, syncBtn, webBtn, settingsBtn, helpBtn));
  const edge = h("div", { class: "rail-edge", "aria-hidden": "true" });
  const reveal = h("button", { type: "button", class: "rail-reveal", "aria-label": "Show the rail", title: "Show the rail (Alt+0)" }, icon("rail"));

  // Arrow keys move between rail entries, as in a toolbar.
  nav.addEventListener("keydown", (e) => {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp" && e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    const items = [...nav.querySelectorAll<HTMLElement>(".rail-item, .rail-menu")].filter((x) => x.offsetParent !== null);
    const i = items.indexOf(document.activeElement as HTMLElement);
    if (i < 0) return;
    e.preventDefault();
    const d = e.key === "ArrowDown" || e.key === "ArrowRight" ? 1 : -1;
    items[(i + d + items.length) % items.length].focus();
  });

  function side(): "right" | "below" {
    return matchMedia("(max-width: 700px)").matches ? "below" : "right";
  }

  // Auto-hide -------------------------------------------------------------------------------------
  // The rail hides itself by the setting, and always in Focus (a note or sermon in Read mode, views/reader.ts).
  const focusing = () => shell.hasAttribute("data-focus");
  const hiding = () => prefs.rail.autoHide || focusing();
  function peek(on: boolean) {
    shell.classList.toggle("peek", on && hiding());
  }
  function keyboardInside(): boolean {
    return nav.querySelector(":focus-visible") !== null;
  }
  function maybeHide(x?: number) {
    if (!hiding() || !shell.classList.contains("peek")) return;
    if (popoverOpen() || keyboardInside()) return;
    if (x !== undefined && x <= nav.getBoundingClientRect().right + 16) return;
    peek(false);
  }
  function afterPopover() {
    setTimeout(() => maybeHide(lastX), 0);
  }
  let lastX = 0;
  edge.addEventListener("pointerenter", () => peek(true));
  document.addEventListener("pointermove", (e) => {
    lastX = e.clientX;
    maybeHide(e.clientX);
  });
  nav.addEventListener("focusout", () => setTimeout(() => {
    if (!nav.contains(document.activeElement)) maybeHide(lastX);
  }, 0));
  reveal.addEventListener("click", () => focus());
  // In Focus, Esc puts a rail that has slid in away again; only then does the next Esc leave Focus (views/reader.ts).
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || e.defaultPrevented || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) return;
    if (!focusing() || !shell.classList.contains("peek") || popoverOpen() || document.querySelector("dialog[open]")) return;
    e.preventDefault();
    peek(false);
    if (nav.contains(document.activeElement)) document.querySelector<HTMLElement>("main")?.focus();
  }, true);

  // Search flyout ---------------------------------------------------------------------------------
  function openSearch(anchor: HTMLElement) {
    togglePopover(anchor, () => {
      const remember = (q: string) => savePref(RECENT_KEY, addRecent(loadPref<string[]>(RECENT_KEY, []), q));
      const drop = searchDrop({
        recent: loadPref<string[]>(RECENT_KEY, []),
        all: (q, tab) => {
          remember(q);
          closePopover();
          hooks.search(q, tab);
        },
        done: closePopover,
      });
      drop.el.append(button("More ways to search…", () => {
        closePopover();
        hooks.go("search");
      }, { class: "link" }));
      return drop.el;
    }, { label: "Search", side: side(), className: "flyout search-drop-pop", onClose: afterPopover });
  }

  // Applying preferences and context --------------------------------------------------------------
  function apply() {
    const r = prefs.rail;
    shell.dataset.rail = r.width;
    shell.classList.toggle("autohide", hiding());
    if (!hiding()) shell.classList.remove("peek");
    const shown = railPlaces(r);
    for (const [p, el] of links) el.hidden = !shown.includes(p);
    paintTools();
  }
  onPrefs(apply);
  onRailTools((list) => { tools = list; paintTools(); });
  // Focus is set on the shell by the Reader; the rail follows it.
  new MutationObserver(apply).observe(shell, { attributes: true, attributeFilter: ["data-focus"] });
  apply();

  function setContext(p: PlaceId, _mode: ReaderMode) {
    place = p;
    for (const [lp, el] of links) {
      if (lp === p) el.setAttribute("aria-current", "page");
      else el.removeAttribute("aria-current");
    }
    apply();
  }

  // focus brings the rail back (when hidden) and puts the keyboard on the current place.
  function focus() {
    peek(true);
    const target = (links.get(place) && !links.get(place)!.hidden ? links.get(place) : links.get("reader"))!;
    target.focus();
  }

  return { el: nav, edge, reveal, setContext, focus, openHelp: () => { peek(true); helpBtn.click(); }, openSearch: () => openSearch(links.get("search")!) };
}

// railControls are the rail's settings, shown in the Rail settings popover and in Settings →
// Appearance. Each change is saved at once.
export function railControls(): HTMLElement {
  const r = prefs.rail;
  const set = (patch: Partial<typeof r>) => setPrefs({ rail: { ...prefs.rail, ...patch } });
  const [showMark, showLine] = tip("The Reader and Study are always there.", "Show on the rail");
  return h("div", { class: "rail-controls" },
    settingRow("Width", "Icons only, or icons with their names.", segmented({
      label: "Rail width", value: r.width, small: true,
      options: [["condensed", "Condensed"], ["expanded", "Expanded"]],
      onChange: (width) => set({ width }),
    })),
    h("div", { class: "setting stacked" },
      h("div", { class: "setting-text" }, named(h("span", { class: "setting-label", id: "rail-show" }, "Show on the rail"), showMark), showLine),
      h("div", { class: "chips-row", role: "group", "aria-labelledby": "rail-show" },
        HIDEABLE.map((p) => chip({ label: placeLabel(p), checked: !r.hidden.includes(p), onChange: (on) => setPrefs({ rail: toggleHidden(prefs.rail, p, !on) }) })))),
    toggleSwitch({ label: "Hide automatically", checked: r.autoHide, onChange: (autoHide) => set({ autoHide }),
      hint: "The rail comes back when you point at the left edge of the window, or press Alt+0." }),
    toggleSwitch({ label: "Grid presets on the rail", checked: r.gridOnRail, onChange: (gridOnRail) => set({ gridOnRail }),
      hint: "In Study. When off, they are in the More menu." }));
}

function helpContent(hooks: RailHooks): HTMLElement {
  const keys: [string, string][] = [
    ["Alt+1 to Alt+5", "Search, Library, Reader, Study, Documents"],
    ["Alt+0 or F6", "Go to the rail (it slides in over a note or sermon in Focus)"],
    ["Ctrl+L", "Type a passage"],
    ["Alt+← and Alt+→", "Previous and next chapter"],
    ["Alt+↓ on a Bible tab", "Choose the Bible"],
    ["Alt+↑ on a Bible tab", "Choose the book and chapter"],
    ["Alt+I", "Interlinear on or off for the Bible in the selected pane"],
    ["Ctrl+.", "Show or hide the right sidebar"],
    ["Alt+N", "New note"],
    ["Ctrl+T", "New tab page in the selected pane (the Reader goes to Study first)"],
    ["Ctrl+Shift+T", "Reopen the last closed tab (Study)"],
    ["Ctrl+Shift+D", "Duplicate the current tab next to it (Study)"],
    ["Esc", "In Focus on a note or sermon: hide the rail, then leave Focus"],
    ["Ctrl+,", "Settings"],
  ];
  return h("div", { class: "pop-body help" },
    updateSection(() => { closePopover(); hooks.settings("updates"); }),
    h("h2", { class: "pop-title" }, "Keyboard shortcuts"),
    h("dl", { class: "keys" }, keys.map(([k, what]) => [h("dt", {}, h("kbd", {}, k)), h("dd", {}, what)])),
    h("div", { class: "pop-links" },
      button("Every command Glossa has…", () => { closePopover(); hooks.settings("commands"); }, { class: "link" }),
      button("Report a problem…", () => void reportProblem(), { class: "link" }),
      button("About Glossa", () => { closePopover(); hooks.settings("about"); }, { class: "link" })));
}
