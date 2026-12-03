// Settings → Plugins: the plugins and themes installed on this device, the ones that come with Glossa (which can
// be added back with no download), install from a file, and the one list of items that changed on both sides
// during a sync. Plugins declare their settings card; Glossa draws it with its own controls.

import { Message, pick, run } from "../api";
import { runPluginHandler } from "../connectionentries";
import { switchInput, settingRow, toggleSwitch } from "../controls";
import { badge, button, clear, h } from "../dom";
import { flash } from "../listpicker";
import { SyncConflict, lastSynced, syncButton } from "../pluginwords";
import { announce, conflictCards, connectionNames, settleConflict, syncPlugin } from "../syncaction";
import { applyInstalledThemes } from "../themes";

interface Field { id: string; type: "text" | "secret" | "select" | "checkbox" | "folder" | "loopback"; label: string; help?: string; scope?: string; options?: { value: string; label: string }[]; hidden?: boolean }
interface CardField extends Field { value?: unknown; set: boolean }
interface Card { id: string; name: string; fields: CardField[]; buttons: { id: string; label: string; action?: string }[]; status: { text: string; tone?: string }[]; problem?: string }
interface Info {
  id: string; name: string; version: string; author: string; licence: string; kind: "connection" | "tool" | "sync" | "theme"; description?: string;
  enabled: boolean; not_reviewed: boolean; built_in: boolean; permissions: string[]; status?: string; status_text?: string;
  card?: { fields?: Field[]; buttons?: unknown[] }; can_sync: boolean; links: number; sync_words?: { button?: string; openLabel?: string };
}
interface Included { id: string; name: string; version: string; description?: string }
interface Check {
  manifest: { id: string; name: string; version: string; author: string; licence: string; kind: Info["kind"]; description?: string };
  problems: string[]; permissions: string[]; dropped?: string[]; not_reviewed: boolean; installed: boolean; from_version?: string; more_permissions?: string[];
}
interface StoreItem {
  id: string; name: string; kind: Info["kind"]; version: string; author: string; licence: string; description: string; permissions: string[];
  min_glossa: string; size: number; sha256: string; installed: boolean; installed_version?: string; update: boolean; more_permissions?: string[]; needs_newer_glossa: boolean;
}
interface StoreList { items: StoreItem[]; skipped: { id?: string; reason: string }[] }
interface StoreCheck extends Check { sha256: string }
interface SyncInfo { id: string; name: string; usable: boolean; on_open: boolean; last?: string; last_at?: number; conflicts: number }

const put = (el: HTMLElement, ...c: (Node | string | null)[]) => el.append(...c.filter((x): x is Node | string => x !== null));

const KIND_WORDS: Record<Info["kind"], string> = { connection: "Connection", tool: "Tool", sync: "Sync", theme: "Theme" };

export function pluginsSection(): { el: HTMLElement; show: () => void; focus: () => void } {
  const msg = new Message();
  const attention = h("div", { class: "plugin-attention" });
  const installed = h("div", { class: "plugin-list" });
  const included = h("div", { class: "plugin-included" });
  const storeList = h("div", { class: "store-list", "data-store": "list" });
  const browse = h("div", { class: "settings-card" },
    h("p", { class: "hint" }, "Plugins and themes that a person at Glossa has reviewed. Opening the list fetches it from GitHub (the store’s own page) and sends nothing about you."),
    h("div", { class: "row" }, button("Browse plugins and themes", (e) => void openStore(e.currentTarget as HTMLButtonElement), { "data-plugin": "browse" })),
    storeList);
  const el = h("div", { class: "plugins" }, msg.el, attention,
    h("h3", {}, "Installed"), installed,
    h("h3", {}, "Included with Glossa"), included,
    h("h3", {}, "Browse plugins and themes"), browse,
    h("h3", {}, "Install from file"),
    h("div", { class: "settings-card" },
      h("p", { class: "hint" }, "For plugins and themes you wrote or were given as a folder or a .zip file. Glossa shows what it asks for first, and it starts turned off."),
      h("div", { class: "row" },
        button("Choose a folder…", () => void fromFile("folder"), { "data-plugin": "install-folder" }),
        button("Choose a .zip file…", () => void fromFile("file"), { "data-plugin": "install-zip" }))));

  async function show() {
    let list: { installed: Info[]; included: Included[] };
    let syncs: SyncInfo[] = [];
    try {
      list = await run("plugin.list");
      syncs = await run<SyncInfo[]>("connect.sync_list").catch(() => []);
    } catch (e) {
      return msg.error(e);
    }
    clear(installed, list.installed.length ? list.installed.map((p) => card(p, syncs.find((s) => s.id === p.id)))
      : h("p", { class: "hint", "data-plugin": "none" }, "Nothing is installed yet."));
    clear(included, list.included.length ? list.included.map((p) => h("div", { class: "settings-card plugin-card", "data-included": p.id },
      h("div", { class: "connection-head" }, h("h4", {}, p.name), badge("Included", "")),
      p.description ? h("p", { class: "hint" }, p.description) : null,
      button("Add back", async () => { await attempt(() => run("plugin.add_back", { id: p.id })); void show(); }, { "aria-label": `Add back ${p.name}` })))
      : h("p", { class: "hint" }, "Nothing that came with Glossa has been removed."));
    await conflicts();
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

  // Browse: fetch the store's list (only now), and list what it holds with Install or Update.
  async function openStore(b: HTMLButtonElement) {
    b.disabled = true;
    msg.info("Fetching the list…");
    try {
      const list = await run<StoreList>("store.index");
      msg.info("");
      drawStore(list);
    } catch (e) {
      clear(storeList);
      msg.error(e);
    } finally {
      b.disabled = false;
    }
  }

  function drawStore(list: StoreList) {
    clear(storeList,
      list.items.length ? list.items.map((it) => storeRow(it, list)) : h("p", { class: "hint", "data-store": "empty" }, "The store lists nothing yet."),
      list.skipped.length ? h("p", { class: "hint" }, `${list.skipped.length} listing${list.skipped.length === 1 ? "" : "s"} could not be read and left out.`) : null);
  }

  function storeRow(it: StoreItem, list: StoreList): HTMLElement {
    const action = it.needs_newer_glossa
      ? h("p", { class: "hint" }, `It needs Glossa ${it.min_glossa} or newer.`)
      : it.installed && !it.update ? badge("Installed", "")
      : button(it.update ? "Update" : "Install", async (e) => {
        const b = e.currentTarget as HTMLButtonElement;
        b.disabled = true;
        const done = await fromStore(it);
        b.disabled = false;
        if (done) {
          Object.assign(it, { installed: true, installed_version: it.version, update: false, more_permissions: undefined });
          drawStore(list);
          void show();
        }
      }, { "data-store-install": it.id, "aria-label": `${it.update ? "Update" : "Install"} ${it.name}` });
    return h("section", { class: "settings-card plugin-card", "data-store-item": it.id, "aria-label": it.name },
      h("div", { class: "connection-head" }, h("h4", {}, it.name), h("span", { class: "plugin-version" }, `Version ${it.version}`), badge(KIND_WORDS[it.kind], ""),
        it.update ? badge(`Update from ${it.installed_version}`, "warn") : null),
      h("p", { class: "hint" }, `By ${it.author}. Licence: ${it.licence}.`),
      h("p", {}, it.description),
      h("details", { class: "plugin-perms" }, h("summary", {}, it.permissions.length ? "What it can do" : "It asks for no permissions"),
        h("ul", {}, it.permissions.map((x) => h("li", {}, x)))),
      it.update && it.more_permissions?.length ? h("p", { class: "msg warn" }, "This update asks for more than before. You will be asked again.") : null,
      h("div", { class: "row" }, action));
  }

  // Install or update from the store: download and check it, show the install screen, ask once.
  async function fromStore(it: StoreItem): Promise<Info | null> {
    try {
      msg.info(`Downloading ${it.name}…`);
      const chk = await run<StoreCheck>("store.check", { id: it.id });
      msg.info("");
      if (!(await installScreen(chk, FROM_STORE))) return null;
      const done = await run<Info>("store.install", { id: it.id, sha256: chk.sha256, approved: true });
      flash(`${done.name} is installed${done.kind === "theme" ? "." : " and turned off."}`);
      await applyInstalledThemes();
      return done;
    } catch (e) {
      msg.error(e);
      return null;
    }
  }

  // The one list of conflicts: items that changed on both sides, or whose page is gone.
  async function conflicts() {
    const out = await run<{ conflicts: SyncConflict[] }>("connect.sync_conflicts").catch(() => ({ conflicts: [] as SyncConflict[] }));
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

  function card(p: Info, sync?: SyncInfo): HTMLElement {
    const cardEl = h("section", { class: "settings-card plugin-card", "data-plugin": p.id, "aria-label": p.name });
    const stopped = p.status === "stopped";
    put(cardEl,
      h("div", { class: "connection-head" }, h("h4", {}, p.name), h("span", { class: "plugin-version" }, `Version ${p.version}`),
        badge(KIND_WORDS[p.kind], ""), p.not_reviewed ? badge("Not reviewed", "warn") : null, p.built_in ? badge("Included", "") : null,
        stopped ? badge(p.status_text ?? "Stopped", "bad") : null),
      h("p", { class: "hint" }, `By ${p.author}. Licence: ${p.licence}.`),
      p.description ? h("p", {}, p.description) : null,
      h("details", { class: "plugin-perms" }, h("summary", {}, p.permissions.length ? "What it can do" : "It asks for no permissions"),
        h("ul", {}, p.permissions.map((x) => h("li", {}, x)))),
      toggleSwitch({
        label: p.kind === "theme" ? `Offer ${p.name} in Appearance` : `Use ${p.name}`, checked: p.enabled,
        hint: p.kind === "theme" ? "A theme only changes colours and fonts." : stopped ? "Turn it off and on again to restart it." : p.enabled ? undefined : "Off until you turn it on.",
        onChange: async (on) => { await attempt(() => run(on ? "plugin.enable" : "plugin.disable", { id: p.id })); await applyInstalledThemes(); void show(); },
      }));
    if (p.enabled && p.kind !== "theme") {
      const body = h("div", { class: "plugin-settings" });
      cardEl.append(body);
      void drawCard(body, p.id, noteFor(p.id));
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
        onChange: async (on) => { await attempt(() => run("connect.sync_set_on_open", { id: p.id, on })); } }),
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
    if (answer === null) return;
    if (await attempt(() => run("plugin.remove", { id: p.id, keep_links: answer }))) {
      await applyInstalledThemes();
      void show();
    }
  }

  // The settings card: fields, buttons and status lines, drawn from what the plugin declared.
  // Each plugin's card keeps one message line. It is kept when the page is drawn again, so what a button said (an error in
  // plain words, say) is still there after the card refreshes.
  const notes = new Map<string, Message>();
  const noteFor = (id: string): Message => { let n = notes.get(id); if (!n) notes.set(id, (n = new Message())); return n; };

  async function drawCard(host: HTMLElement, id: string, note: Message) {
    let c: Card;
    try {
      c = await run<Card>("plugin.card", { id });
    } catch (e) {
      return clear(host, h("p", { class: "msg error" }, (e as Error).message));
    }
    // A button or field can change what the whole card may do (Pair makes Sync now usable), so the page is drawn again.
    const redraw = () => void show();
    const rows: Node[] = c.fields.map((f) => fieldRow(id, f, redraw));
    clear(host,
      ...rows,
      c.buttons.length ? h("div", { class: "row wrap" }, c.buttons.map((b) => button(b.label, async () => {
        note.clear();
        if (b.action === "syncAll") await syncAll(id, note);
        else await runPluginHandler(id, "button", { id: b.id }, note);
        redraw();
      }, { "data-plugin-button": b.id }))) : null,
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
      await conflicts();
    } catch (e) {
      note.error(e);
    }
  }

  function fieldRow(id: string, f: CardField, redraw: () => void): HTMLElement {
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
        return settingRow(f.label, hint ? `${hint} ${shown}` : shown, button(f.set ? "Change…" : "Choose a folder…", async () => {
          const p = await pick("folder", f.label).catch(() => "");
          if (p) await save(p);
        }, { "data-field": f.id }));
      }
      case "loopback": {
        const input = h("input", { type: "text", autocomplete: "off", spellcheck: "false", value: typeof f.value === "string" ? f.value : "", placeholder: "127.0.0.1:31310", "aria-label": f.label, "data-field": f.id }) as HTMLInputElement;
        const use = button("Use this address", () => {
          if (!input.value.trim()) return msg.error(new Error("Type the address of the program, such as 127.0.0.1:31310."));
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

const FROM_FILE = "It comes from a file, so nobody at Glossa has reviewed it. Only install it if you trust where it came from.";
const FROM_STORE = "It comes from the Glossa store, where a person at Glossa reviews every plugin and theme before it is listed. Glossa checked that the file is the one that was reviewed.";
export const FROM_ASSISTANT = "The assistant wrote it, so nobody at Glossa has reviewed it. Only install it if you trust what it does.";

// installFromPath is Install from file for a folder or .zip at path: check it, show the install screen (Not reviewed,
// what it asks for) and install only when the person presses Install. A plugin lands turned off. It returns the
// installed plugin, or null when it was cancelled, refused or failed (the reason is shown in msg).
export async function installFromPath(path: string, msg: Message, from: string = FROM_FILE): Promise<Info | null> {
  try {
    msg.info("");
    const chk = await run<Check>("plugin.check_file", { path });
    if (!(await installScreen(chk, from))) return null;
    const done = await run<Info>("plugin.install", { path, approved: true });
    flash(`${done.name} is installed${done.kind === "theme" ? "." : " and turned off."}`);
    await applyInstalledThemes();
    return done;
  } catch (e) {
    msg.error(e);
    return null;
  }
}

function installScreen(c: Check, from: string): Promise<boolean> {
  return new Promise((resolve) => {
    const m = c.manifest;
    const ok = c.problems.length === 0;
    // A reviewed update shows only what is new; everything else it asks for, the person has approved before.
    const reviewedUpdate = c.not_reviewed === false && c.installed;
    const dlg = h("dialog", { class: "any-dialog plugin-install", "aria-labelledby": "plugin-install-h" });
    put(dlg,
      h("h3", { id: "plugin-install-h" }, ok ? `${c.installed ? "Update" : "Install"} ${m.name}?` : `${m.name || "This plugin"} cannot be installed`),
      h("p", { class: "row wrap" }, badge(KIND_WORDS[m.kind] ?? "Plugin", ""), c.not_reviewed !== false ? badge("Not reviewed", "warn") : badge("Reviewed", ""),
        h("span", { class: "hint" }, ` Version ${m.version}${c.from_version ? `, replacing ${c.from_version}` : ""}. By ${m.author}. Licence: ${m.licence}.`)),
      m.description ? h("p", {}, m.description) : null,
      c.problems.length ? h("div", { class: "plugin-problems" }, h("h4", {}, "What is wrong"), h("ul", {}, c.problems.map((p) => h("li", {}, p)))) : null,
      reviewedUpdate
        ? h("div", { class: "plugin-permissions" }, c.more_permissions?.length ? [h("h4", {}, "This update also asks to"), h("ul", {}, c.more_permissions.map((p) => h("li", {}, p)))] : h("p", { class: "hint" }, "It asks for nothing new."))
        : c.permissions.length ? h("div", { class: "plugin-permissions" }, h("h4", {}, "It asks to"), h("ul", {}, c.permissions.map((p) => h("li", {}, p)))) : (m.kind === "theme" ? null : h("p", { class: "hint" }, "It asks for nothing.")),
      !reviewedUpdate && c.more_permissions?.length ? h("p", { class: "msg warn plugin-more" }, `This update asks for more than before: ${c.more_permissions.join(" ")}`) : null,
      c.dropped?.length ? h("div", { class: "plugin-dropped" }, h("h4", {}, "Left out of the theme"), h("p", { class: "hint" }, "A theme can only set Glossa’s colours, sizes and fonts."), h("ul", {}, c.dropped.map((d) => h("li", {}, d)))) : null,
      h("p", { class: "hint" }, from),
      h("div", { class: "row end" },
        button(ok ? "Cancel" : "Close", () => { dlg.close(); resolve(false); }),
        ok ? button(c.installed ? "Update" : "Install", () => { dlg.close(); resolve(true); }, { class: "primary", "data-plugin-approve": "1" }) : null));
    dlg.addEventListener("cancel", () => resolve(false));
    dlg.addEventListener("close", () => dlg.remove());
    document.body.append(dlg);
    dlg.showModal();
  });
}
