// One plugin's own page in Settings, under the "Plugins" heading. It holds what the plugin's card holds (fields, key,
// buttons, status lines) drawn from what the plugin declared, plus what it asks for in plain words, Update when the store
// list the person opened shows a newer version, and Remove. A plugin that is off still has its page, with a line saying so.

import { Message, checkCloud, pick, run } from "../api";
import { cloudLine } from "../cloudwords";
import { runPluginHandler } from "../connectionentries";
import { settingRow, switchInput, toggleSwitch } from "../controls";
import { badge, button, clear, h } from "../dom";
import { KIND_WORDS } from "../pluginlist";
import { Card, CardField, Info, PluginList, SyncInfo, forgetUpdate, updateFor } from "../pluginstate";
import { SyncConflict, lastSynced, syncButton } from "../pluginwords";
import { flash } from "../listpicker";
import { announce, conflictCards, connectionNames, settleConflict, syncPlugin } from "../syncaction";
import { applyInstalledThemes } from "../themes";
import { fromStore } from "./plugininstall";

export interface PluginHost {
  // changed says the plugins changed (installed, removed, switched), so the lists and the Settings list are drawn again.
  changed(): void;
  // open goes to a Settings page by its address (for example "plugins").
  open(page: string): void;
}

const put = (el: HTMLElement, ...c: (Node | string | null)[]) => el.append(...c.filter((x): x is Node | string => x !== null));

// backToPlugins leads from the store or one plugin's page to the Plugins list, which is the only entry for them.
export function backToPlugins(host: PluginHost): HTMLElement {
  return button("← All plugins", () => host.open("plugins"), { class: "link plugin-back" });
}

export function pluginPage(id: string, host: PluginHost): { el: HTMLElement; show: () => void; focus: () => void } {
  const msg = new Message();
  const attention = h("div", { class: "plugin-attention" });
  const body = h("div", { class: "plugin-page" });
  const title = h("h2", { tabindex: "-1" }, id);
  const el = h("section", { class: "settings-section", "data-plugin-page": id }, backToPlugins(host), title, msg.el, attention, body);

  // Several things redraw the page at once (a button, a saved key, the page opening). Only the newest draw may
  // put its result on screen, or an older one that read the plugin before a change could land last and show stale values.
  let drawn = 0;
  async function show() {
    const mine = ++drawn;
    let list: PluginList;
    let syncs: SyncInfo[] = [];
    try {
      list = await run<PluginList>("plugin.list");
      syncs = await run<SyncInfo[]>("connect.sync.list").catch(() => []);
    } catch (e) {
      return mine === drawn ? msg.error(e) : undefined;
    }
    if (mine !== drawn) return;
    const p = list.installed.find((x) => x.id === id);
    if (!p) {
      host.changed();
      return host.open("plugins");
    }
    title.textContent = p.name;
    clear(body, page(p, list.all_off, syncs.find((s) => s.id === id)));
    await conflicts();
  }

  // The items of this plugin that changed on both sides, or whose page is gone, with the choices for each.
  async function conflicts() {
    const out = await run<{ conflicts: SyncConflict[] }>("connect.sync.conflicts").catch(() => ({ conflicts: [] as SyncConflict[] }));
    const mine = out.conflicts.filter((c) => c.source === id);
    clear(attention);
    if (!mine.length) return;
    const names = await connectionNames();
    attention.append(conflictCards(mine, names, (c, choice) => void settle(c, choice)));
  }

  async function settle(c: SyncConflict, choice: string) {
    if (await attempt(() => settleConflict(c, choice))) {
      flash("Settled.");
      await conflicts();
    }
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

  function page(p: Info, allOff: boolean, sync?: SyncInfo): HTMLElement {
    const stopped = p.status === "stopped";
    const newer = updateFor(p.id);
    const cardEl = h("section", { class: "settings-card plugin-card", "data-plugin": p.id, "aria-label": p.name });
    put(cardEl,
      h("div", { class: "connection-head" }, h("span", { class: "plugin-version" }, `Version ${p.version}`),
        badge(KIND_WORDS[p.kind], ""), p.not_reviewed ? badge("Not reviewed", "warn") : null, p.built_in ? badge("Included", "") : null,
        stopped ? badge(p.status_text ?? "Stopped", "bad") : null),
      h("p", { class: "hint" }, `By ${p.author}. Licence: ${p.licence}.`),
      p.description ? h("p", {}, p.description) : null,
      h("div", { class: "plugin-perms" }, p.permissions.length
        ? [h("h4", {}, "It can"), h("ul", {}, p.permissions.map((x) => h("li", {}, x)))]
        : h("p", { class: "hint" }, "It asks for no permissions.")),
      p.commands?.length ? h("div", { class: "plugin-commands", "data-plugin-commands": p.id },
        h("h4", {}, "Commands other apps can run"),
        h("ul", {}, p.commands.map((c) => h("li", {}, h("span", { class: "mono" }, c.id.split(".").slice(2).join(".")), ` — ${c.description}`, c.writes ? [" ", badge("writes", "")] : null))),
        h("p", { class: "hint" }, p.enabled ? "Other apps and AI tools can find and run these while the plugin is on." : "Other apps can run these once you turn the plugin on.")) : null,
      newer ? h("div", { class: "plugin-update row wrap" },
        h("span", {}, `Version ${newer.version} is available.`),
        button("Update", async (e) => {
          const b = e.currentTarget as HTMLButtonElement;
          b.disabled = true;
          const done = await fromStore(newer, msg);
          b.disabled = false;
          if (done) { forgetUpdate(p.id); host.changed(); void show(); }
        }, { "data-plugin-update": p.id, "aria-label": `Update ${p.name}` })) : null,
      toggleSwitch({
        label: p.kind === "theme" ? `Offer ${p.name} in Appearance` : `Use ${p.name}`, checked: p.enabled,
        hint: p.kind === "theme" ? "A theme only changes colours and fonts." : stopped ? "Turn it off and on again to restart it." : p.enabled ? undefined : "Off until you turn it on.",
        onChange: async (on) => { await attempt(() => run(on ? "plugin.enable" : "plugin.disable", { id: p.id })); await applyInstalledThemes(); host.changed(); void show(); },
      }));
    if (!p.enabled) {
      cardEl.append(h("p", { class: "hint plugin-off", "data-plugin-off": p.id }, "It is off. Turn it on to use it and to see its options here."));
    } else if (allOff && p.kind !== "theme") {
      cardEl.append(h("p", { class: "msg warn plugin-off", "data-plugin-off": "all" }, "All plugins are turned off, so this one is not running. ",
        button("Turn them back on", () => host.open("plugins"), { class: "link" })));
    } else if (p.kind !== "theme") {
      const settings = h("div", { class: "plugin-settings" });
      cardEl.append(settings);
      void drawCard(settings, p.id, noteFor(p.id), () => void show());
      if (sync && p.can_sync) cardEl.append(syncRow(p, sync));
    }
    cardEl.append(h("div", { class: "row" }, button("Remove", () => void remove(p), { class: "danger", "data-plugin-remove": p.id, "aria-label": `Remove ${p.name}` })));
    return cardEl;
  }

  function syncRow(p: Info, s: SyncInfo): HTMLElement {
    const note = h("p", { class: "msg plugin-last", "aria-live": "polite", "data-plugin-last": p.id }, s.last && !s.last_at ? s.last : lastSynced(s.last_at ?? 0, Date.now()));
    const said = h("p", { class: "hint plugin-said", "data-plugin-said": p.id }, s.last ?? "");
    return h("div", { class: "plugin-sync" },
      toggleSwitch({ label: p.sync_words?.openLabel || `Sync with ${p.name} when Glossa opens`, checked: s.on_open, hint: "Kept on this device. It never stops Glossa from opening.",
        onChange: async (on) => { await attempt(() => run("connect.sync.set_on_open", { id: p.id, on })); } }),
      h("div", { class: "row" }, button(p.sync_words?.button || syncButton(p.name), async (e) => {
        const b = e.currentTarget as HTMLButtonElement;
        b.disabled = true;
        const r = await attempt(() => syncPlugin(p.id));
        b.disabled = false;
        if (r) {
          said.textContent = r.message;
          note.textContent = lastSynced(Date.now(), Date.now());
          announce({ message: r.message, conflicts: [] });
          await conflicts();
        }
      }, { "data-plugin-sync": p.id, disabled: !s.usable }), note), said);
  }

  async function remove(p: Info) {
    if (await removePlugin(p, msg)) {
      host.changed();
      host.open("plugins");
    }
  }

  return { el, show: () => void show(), focus: () => title.focus() };
}

// removePlugin asks, then removes the plugin: its code, settings and key. It says whether it was removed.
export async function removePlugin(p: Info, msg: Message): Promise<boolean> {
  {
    const keep = h("input", { type: "checkbox", checked: true, id: "plugin-keep-links" }) as HTMLInputElement;
    const answer = await new Promise<boolean | null>((resolve) => {
      const dlg = h("dialog", { class: "confirm plugin-remove", "aria-labelledby": "plugin-remove-h" });
      put(dlg, h("h2", { id: "plugin-remove-h" }, `Remove ${p.name}?`),
        h("p", {}, "This deletes its code, its settings and its key. Notes and sermons it made stay as ordinary notes and sermons."),
        p.links ? h("label", { class: "row" }, keep, h("span", {}, ` Keep its ${p.links} link${p.links === 1 ? "" : "s"} to items outside Glossa, so adding it back finds the same items`)) : null,
        h("div", { class: "row confirm-actions" },
          button("Cancel", () => { dlg.close(); resolve(null); }),
          button("Remove", () => { dlg.close(); resolve(keep.checked); }, { class: "danger-solid", "data-plugin-confirm-remove": "1" })));
      dlg.addEventListener("cancel", () => resolve(null));
      dlg.addEventListener("close", () => dlg.remove());
      document.body.append(dlg);
      dlg.showModal();
    });
    if (answer === null) return false;
    try {
      msg.info("");
      await run("plugin.remove", { id: p.id, keep_links: answer });
      await applyInstalledThemes();
      return true;
    } catch (e) {
      msg.error(e);
      return false;
    }
  }
}

// Each plugin's card keeps one message line. It is kept when the page is drawn again, so what a button said (an error in
// plain words, say) is still there after the card refreshes.
const notes = new Map<string, Message>();
const noteFor = (id: string): Message => { let n = notes.get(id); if (!n) notes.set(id, (n = new Message())); return n; };

// The settings card: fields, buttons and status lines, drawn from what the plugin declared.
async function drawCard(host: HTMLElement, id: string, note: Message, redraw: () => void) {
  let c: Card;
  try {
    c = await run<Card>("plugin.card", { id });
  } catch (e) {
    return clear(host, h("p", { class: "msg error" }, (e as Error).message));
  }
  // A button or field can change what the whole card may do (Pair makes Sync now usable), so the page is drawn again.
  const rows: Node[] = c.fields.map((f) => fieldRow(id, f, note, redraw));
  clear(host,
    ...rows,
    c.buttons.length ? h("div", { class: "row wrap" }, c.buttons.map((b) => button(b.label, async () => {
      note.clear();
      if (b.action === "syncAll") await syncAll(id, note);
      else await runPluginHandler(id, "button", { id: b.id }, note);
      redraw();
    }, { "data-plugin-button": b.id }))) : null,
    c.allowed_books ? h("div", { class: "row wrap" }, button("Forget books you allowed", async () => {
      note.clear();
      try { await run("plugin.forget_files", { id }); note.ok("Forgotten. It will ask before sending those books again."); } catch (e) { note.error(e); }
      redraw();
    }, { "data-plugin-forget-files": "1", title: `${c.allowed_books} book${c.allowed_books === 1 ? "" : "s"} you said Always to` })) : null,
    note.el,
    c.problem ? h("p", { class: "msg error plugin-problem" }, c.problem) : null,
    c.status.map((l) => h("p", { class: `connection-status plugin-status ${l.tone ?? "ok"}`, "data-tone": l.tone ?? "ok" }, l.text)));
}

// A button that syncs and asks for everything again: the same summary and list as the card's sync button.
async function syncAll(id: string, note: Message) {
  note.info("Working…");
  try {
    const r = await syncPlugin(id, true);
    note.ok(r.message);
    announce(r);
  } catch (e) {
    note.error(e);
  }
}

function fieldRow(id: string, f: CardField, note: Message, redraw: () => void): HTMLElement {
  const attempt = async (fn: () => Promise<unknown>) => { try { note.clear(); await fn(); } catch (e) { note.error(e); } };
  const save = (value: unknown) => attempt(() => run("plugin.set_setting", { id, key: f.id, value })).then(() => redraw());
  const hint = f.help;
  switch (f.type) {
    case "checkbox":
      return settingRow(f.label, hint, switchInput(f.value === true, (on) => void save(on), { "aria-label": f.label, "data-field": f.id }));
    case "select": {
      const sel = h("select", { "aria-label": f.label, "data-field": f.id }, [h("option", { value: "" }, "Choose…"), ...(f.options ?? []).map((o) => h("option", { value: o.value }, o.label))]) as HTMLSelectElement;
      sel.value = typeof f.value === "string" ? f.value : "";
      sel.addEventListener("change", () => sel.value && void save(sel.value));
      return settingRow(f.label, hint, sel);
    }
    case "folder": {
      const shown = typeof f.value === "string" && f.value ? f.value : "No folder chosen";
      const row = settingRow(f.label, hint ? `${hint} ${shown}` : shown, button(f.set ? "Change…" : "Choose a folder…", async () => {
        const p = await pick("folder", f.label).catch(() => "");
        if (p) await save(p);
      }, { "data-field": f.id }));
      // A folder inside Google Drive, iCloud Drive, OneDrive or Dropbox gets that service's one-line tip.
      if (typeof f.value === "string" && f.value) {
        void checkCloud(f.value).then((c) => {
          const line = cloudLine(c);
          if (line) row.querySelector(".setting-text")?.append(h("small", { class: "hint cloud-tip", role: "status", "data-cloud-tip": "" }, line));
        });
      }
      return row;
    }
    case "loopback": {
      const input = h("input", { type: "text", autocomplete: "off", spellcheck: "false", value: typeof f.value === "string" ? f.value : "", placeholder: "127.0.0.1:31310", "aria-label": f.label, "data-field": f.id }) as HTMLInputElement;
      const use = button("Use this address", () => {
        if (!input.value.trim()) return note.error(new Error("Type the address of the program, such as 127.0.0.1:31310."));
        void save(input.value);
      }, { "data-field-save": f.id });
      const find = f.set ? button("Clear", () => void save(""), { "data-field-clear": f.id }) : null;
      input.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); use.click(); } });
      return settingRow(f.label, hint, h("div", { class: "row wrap" }, input, use, find));
    }
    case "secret": {
      const input = h("input", { type: "password", autocomplete: "off", "aria-label": f.label, "data-field": f.id, placeholder: f.set ? "A key is saved" : "" }) as HTMLInputElement;
      const keep = button("Save", async () => {
        if (!input.value.trim()) return;
        await attempt(() => run("plugin.set_secret", { id, value: input.value }));
        input.value = "";
        redraw();
      }, { "data-field-save": f.id });
      const clearBtn = f.set ? button("Remove key", async () => { await attempt(() => run("plugin.clear_secret", { id })); redraw(); }) : null;
      return settingRow(f.label, hint, h("div", { class: "row" }, input, keep, clearBtn));
    }
    default: {
      const input = h("input", { type: "text", value: typeof f.value === "string" ? f.value : "", "aria-label": f.label, "data-field": f.id }) as HTMLInputElement;
      input.addEventListener("change", () => void save(input.value));
      return settingRow(f.label, hint, input);
    }
  }
}

