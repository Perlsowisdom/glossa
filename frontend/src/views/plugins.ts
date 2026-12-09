// Settings → Plugins, the manager: every plugin and theme installed on this device in one list, each with its kind,
// version, a short description, badges and a switch; a search box; the plugins that come with Glossa in their own group
// (a removed one can be added back with no download); one switch at the top that turns everything off and back on as it
// was; a button to Find new plugins (the store, its own page); and Install from file. A plugin's own options are on its own page (pluginpage.ts).

import { Message, pick, run } from "../api";
import { switchInput, toggleSwitch } from "../controls";
import { badge, button, clear, h } from "../dom";
import { KIND_WORDS, filterBy, matchesText, pageId, splitInstalled } from "../pluginlist";
import { Info, PluginList, askStoreFor, forgetUpdate, updateFor } from "../pluginstate";
import { conflictCards, connectionNames, settleConflict } from "../syncaction";
import { applyInstalledThemes } from "../themes";
import { flash } from "../listpicker";
import type { SyncConflict } from "../pluginwords";
import { browseView } from "./pluginbrowse";
import { FROM_ASSISTANT, fromStore, installFromPath } from "./plugininstall";
import { PluginHost, removePlugin } from "./pluginpage";

export { FROM_ASSISTANT, installFromPath };

export interface ManagerHost extends PluginHost {
  // listed gives Settings the installed plugins, so each one that has settings gets its page in the list.
  listed(installed: Info[]): void;
}

export function pluginsSection(host: ManagerHost): { el: HTMLElement; show: () => void; focus: () => void } {
  const msg = new Message();
  const attention = h("div", { class: "plugin-attention" });
  const master = h("div", { class: "settings-card plugin-master", "data-plugin-master": "1" });
  const own = h("div", { class: "plugin-list", "data-plugin-group": "installed" });
  const included = h("div", { class: "plugin-list plugin-included", "data-plugin-group": "included" });
  const search = h("input", { type: "search", class: "plugin-search", placeholder: "Search installed plugins and themes", "aria-label": "Search installed plugins and themes", autocomplete: "off", "data-plugin-search": "1" }) as HTMLInputElement;

  const installedView = h("div", { class: "plugin-installed", "data-plugin-view": "installed" },
    master, attention,
    h("div", { class: "row wrap plugin-toolbar" }, search,
      button("Find new plugins", () => host.open("plugins-browse"), { class: "primary", "data-plugin": "browse" })),
    h("h3", {}, "Installed"), own,
    h("h3", {}, "Included with Glossa"), included,
    h("h3", {}, "Install from file"),
    h("div", { class: "settings-card" },
      h("p", { class: "hint" }, "For plugins and themes you wrote or were given as a folder or a .zip file. Glossa shows what it asks for first, and it starts turned off."),
      h("div", { class: "row" },
        button("Choose a folder…", () => void fromFile("folder"), { "data-plugin": "install-folder" }),
        button("Choose a .zip file…", () => void fromFile("file"), { "data-plugin": "install-zip" }))));
  const el = h("div", { class: "plugins" }, msg.el, installedView);

  let list: PluginList = { installed: [], included: [], all_off: false };
  search.addEventListener("input", () => draw());

  async function show() {
    try {
      list = await run<PluginList>("plugin.list");
    } catch (e) {
      return msg.error(e);
    }
    host.listed(list.installed);
    draw();
    await conflicts();
  }

  function draw() {
    const q = search.value;
    drawMaster();
    const groups = splitInstalled(filterBy(list.installed, q));
    clear(own, groups.own.length ? groups.own.map(row)
      : q.trim() ? h("div", { class: "settings-card" }, h("p", { class: "hint", "data-plugin": "none" }, "Nothing installed matches."),
        h("div", { class: "row wrap" }, button(`Search the store for "${q.trim()}"`, () => { askStoreFor(q); host.open("plugins-browse"); }, { "data-plugin": "store-search" })))
      : h("p", { class: "hint", "data-plugin": "none" }, "Nothing is installed yet."));
    const gone = list.included.filter((p) => matchesText(`${p.name} ${p.description ?? ""}`, q));
    clear(included, groups.included.map(row), gone.map((p) => h("div", { class: "settings-card plugin-card", "data-included": p.id },
      h("div", { class: "connection-head" }, h("h4", {}, p.name), badge("Included", ""), badge("Removed", "")),
      p.description ? h("p", { class: "hint" }, p.description) : null,
      button("Add back", async () => { await attempt(() => run("plugin.add_back", { id: p.id })); void show(); }, { "aria-label": `Add back ${p.name}` }))),
      !groups.included.length && !gone.length ? h("p", { class: "hint" }, q.trim() ? "Nothing that came with Glossa matches." : "Nothing that came with Glossa has been removed.") : null);
  }

  function drawMaster() {
    clear(master, toggleSwitch({
      label: "Use plugins and themes", checked: !list.all_off,
      hint: "Turn this off to stop every plugin and theme at once, for example if one misbehaves. Each keeps its own switch, and turning this back on puts everything as it was.",
      onChange: async (on) => {
        await attempt(() => run("plugin.all_off", { off: !on }));
        await applyInstalledThemes();
        void show();
      },
    }), list.all_off ? h("p", { class: "msg warn", "data-plugin-paused": "1" }, "All plugins and themes are off. Nothing of theirs is running, and Sync through a plugin waits.") : null);
  }

  function row(p: Info): HTMLElement {
    const stopped = p.status === "stopped";
    const hasPage = (!!p.card || !!p.commands?.length) && p.kind !== "theme";
    const newer = updateFor(p.id);
    const sw = switchInput(p.enabled, async (on) => {
      await attempt(() => run(on ? "plugin.enable" : "plugin.disable", { id: p.id }));
      await applyInstalledThemes();
      void show();
    }, { "aria-label": p.kind === "theme" ? `Offer ${p.name} in Appearance` : `Use ${p.name}`, "data-plugin-switch": p.id });
    return h("section", { class: `settings-card plugin-row${list.all_off ? " paused" : ""}`, "data-plugin-row": p.id, "aria-label": p.name },
      h("div", { class: "plugin-row-main" },
        h("div", { class: "connection-head" }, h("h4", {}, p.name), h("span", { class: "plugin-version" }, `Version ${p.version}`),
          badge(KIND_WORDS[p.kind], ""), p.not_reviewed ? badge("Not reviewed", "warn") : null, p.built_in ? badge("Included", "") : null,
          newer ? badge("Update available", "warn") : null, stopped ? badge(p.status_text ?? "Stopped", "bad") : null,
          h("div", { class: "plugin-row-switch" }, sw)),
        p.description ? h("p", { class: "plugin-desc" }, p.description) : null,
        h("div", { class: "row wrap plugin-row-links" },
          hasPage ? h("a", { href: `#settings/${pageId(p.id)}`, "data-plugin-options": p.id, "aria-label": `Options for ${p.name}`, onclick: (e: Event) => { e.preventDefault(); host.open(pageId(p.id)); } }, "Options") : null,
          newer ? button("Update", async (e) => {
            const b = e.currentTarget as HTMLButtonElement;
            b.disabled = true;
            const done = await fromStore(newer, msg);
            b.disabled = false;
            if (done) { forgetUpdate(p.id); void show(); }
          }, { "data-plugin-update": p.id, "aria-label": `Update ${p.name}` }) : null,
          hasPage ? null : button("Remove", async () => { if (await removePlugin(p, msg)) void show(); }, { class: "link danger-link", "data-plugin-remove": p.id, "aria-label": `Remove ${p.name}` }))));
  }

  async function attempt<T>(fn: () => Promise<T>): Promise<T | null> {
    try {
      msg.info("");
      return await fn();
    } catch (e) {
      msg.error(e);
      return null;
    }
  }

  // The one list of conflicts: items that changed on both sides, or whose page is gone.
  async function conflicts() {
    const out = await run<{ conflicts: SyncConflict[] }>("connect.sync.conflicts").catch(() => ({ conflicts: [] as SyncConflict[] }));
    clear(attention);
    if (!out.conflicts.length) return;
    const names = await connectionNames();
    attention.append(conflictCards(out.conflicts, names, (c, choice) => void settle(c, choice)));
  }

  async function settle(c: SyncConflict, choice: string) {
    if (await attempt(() => settleConflict(c, choice))) {
      flash("Settled.");
      await conflicts();
    }
  }

  // Install from file: choose it, then check, show what it asks for, ask once.
  async function fromFile(kind: "file" | "folder") {
    let path = "";
    try {
      path = await pick(kind, kind === "folder" ? "Choose a plugin folder" : "Choose a plugin .zip file");
    } catch (e) {
      return msg.error(e);
    }
    if (!path) return;
    if (await installFromPath(path, msg)) void show();
  }

  return { el, show: () => void show(), focus: () => el.querySelector<HTMLElement>("button")?.focus() };
}

// The Find new plugins page: the store’s list, asked for only when the page is opened.
export function browsePageSection(host: ManagerHost): { el: HTMLElement; show: () => void; focus: () => void } {
  const msg = new Message();
  const browse = browseView(msg, { changed: () => host.changed() });
  const el = h("div", { class: "plugins" }, msg.el, browse.el);
  return { el, show: () => void browse.open(), focus: () => el.querySelector<HTMLElement>("input, button")?.focus() };
}
