// Installing a plugin or theme: from a file, from the store, or from the assistant's draft. Every route ends at the same
// install screen: what it asks for in plain words, "Not reviewed" unless it came from the store, and one question.
// A plugin lands turned off.

import { Message, run } from "../api";
import { badge, button, h } from "../dom";
import { flash } from "../listpicker";
import { KIND_WORDS } from "../pluginlist";
import type { Check, Info, StoreCheck, StoreItem } from "../pluginstate";
import { applyInstalledThemes } from "../themes";

const put = (el: HTMLElement, ...c: (Node | string | null)[]) => el.append(...c.filter((x): x is Node | string => x !== null));

export const FROM_FILE = "It comes from a file, so nobody at Glossa has reviewed it. Only install it if you trust where it came from.";
export const FROM_STORE = "It comes from the Glossa store, where a person at Glossa reviews every plugin and theme before it is listed. Glossa checked that the file is the one that was reviewed.";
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

// fromStore installs or updates from the store: download and check it, show the install screen, ask once. The
// fingerprint the check returned goes to the install, so the approval is for exactly that file.
export async function fromStore(it: StoreItem, msg: Message): Promise<Info | null> {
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
      c.adds_commands ? h("p", { class: "plugin-commands", "data-plugin-commands": "1" }, c.adds_commands) : null,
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
