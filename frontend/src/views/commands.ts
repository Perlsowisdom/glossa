// Commands: every registered command with its schema, run with JSON. This is the same surface
// the CLI and MCP server offer, so anything the interface does can be repeated here.

import { CommandInfo, Message, commands, run, runRaw } from "../api";
import { settingRow } from "../controls";
import { clear, h } from "../dom";
import { exampleParams } from "../helpers";

export function commandsView() {
  const msg = new Message();
  const filter = h("input", { type: "search", id: "cmd-filter", placeholder: "Find a command", autocomplete: "off" });
  const list = h("ul", { class: "cmd-list settings-card", role: "listbox", "aria-label": "Commands" });
  const title = h("h3", {}, "Choose a command");
  const summary = h("p", { class: "hint" }, "Pick one from the list below to see what it takes and run it.");
  const params = h("textarea", { id: "cmd-params", rows: 8, spellcheck: "false", class: "mono" }, "{}");
  const runBtn = h("button", { type: "submit", class: "primary", disabled: true }, "Run");
  const out = h("pre", { class: "mono out", "aria-live": "polite", tabindex: "0", "aria-label": "Result" });
  const schema = h("details", {}, h("summary", {}, "Schema"), h("pre", { class: "mono" }));
  let all: CommandInfo[] = [];
  let pluginNames = new Map<string, string>(); // plugin id -> name, for the commands plugins add
  let current: CommandInfo | null = null;
  let loading = 0; // the number of the newest show(); not 0 while it is still asking
  let busy = false;

  const form = h("form", { class: "console settings-card" },
    title, summary,
    h("label", { for: "cmd-params" }, "Parameters (JSON)"), params,
    h("div", { class: "row" }, runBtn, h("span", { class: "hint" }, "Ctrl+Enter runs")),
    msg.el, out, schema);
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    if (!current) return;
    out.textContent = "";
    const res = await msg.attempt(() => runRaw(current!.id, params.value));
    if (res !== undefined) {
      out.textContent = res ? JSON.stringify(JSON.parse(res), null, 2) : "(no result)";
      msg.ok("Done.");
    }
  });
  params.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) form.requestSubmit();
  });
  filter.addEventListener("input", render);
  filter.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      list.querySelector<HTMLElement>("button")?.focus();
    }
  });
  list.addEventListener("keydown", (e) => {
    const items = [...list.querySelectorAll<HTMLElement>("button")];
    const i = items.indexOf(document.activeElement as HTMLElement);
    if (e.key === "ArrowDown" && i < items.length - 1) { e.preventDefault(); items[i + 1].focus(); }
    if (e.key === "ArrowUp") { e.preventDefault(); (i > 0 ? items[i - 1] : filter).focus(); }
  });

  const el = h("section", { class: "settings-section" },
    h("h2", { tabindex: "-1" }, "Commands"),
    h("p", { class: "hint" }, "Everything Glossa does is a command, here, in the CLI and for AI agents."),
    form,
    h("label", { for: "cmd-filter", class: "sr-only" }, "Find a command"), filter, list);

  // A command a plugin added is plugin.<plugin>.<name>; Glossa's own plugin commands have only two parts.
  const pluginOf = (c: CommandInfo): string | null => { const p = c.id.split("."); return p[0] === "plugin" && p.length === 3 ? p[1] : null; };

  function render() {
    if (busy) {
      clear(list, [h("li", { class: "cmd-loading hint", role: "presentation" }, "Loading commands…")]);
      return;
    }
    const q = filter.value.toLowerCase();
    const shown = all.filter((c) => !q || (c.id + " " + c.summary + " " + (pluginNames.get(pluginOf(c) ?? "") ?? "")).toLowerCase().includes(q));
    // Glossa's own commands first, then each plugin's under its name.
    const rows: HTMLElement[] = shown.filter((c) => !pluginOf(c)).map(row);
    for (const id of [...new Set(shown.map(pluginOf).filter((x): x is string => !!x))]) {
      rows.push(h("li", { class: "cmd-group", role: "presentation", "data-plugin-commands": id }, h("h4", {}, pluginNames.get(id) ?? id), h("p", { class: "hint" }, "Commands this plugin adds. They are here only while it is on.")));
      rows.push(...shown.filter((c) => pluginOf(c) === id).map(row));
    }
    clear(list, rows);
  }

  function row(c: CommandInfo): HTMLElement {
    const pick = h("button", { type: "button", "aria-pressed": String(c === current), "aria-label": `Choose ${c.id}`, onclick: () => choose(c) }, c === current ? "Chosen" : "Choose");
    const line = settingRow(c.id, c.summary, pick, undefined, true);
    const label = line.querySelector(".setting-label")!;
    label.classList.add("mono");
    if (c.writes) label.append(" ", h("span", { class: "badge", title: "Changes something: the library (recorded in the change history), a setting, the keychain or files" }, "writes"));
    return h("li", { role: "option", "aria-selected": String(c === current), class: c === current ? "on" : "" }, line);
  }

  function choose(c: CommandInfo) {
    current = c;
    title.textContent = c.id;
    summary.textContent = c.summary + (c.writes ? " Changes something; changes to the library are recorded in the change history." : "");
    params.value = exampleParams(c.params);
    schema.querySelector("pre")!.textContent = JSON.stringify({ params: c.params, result: c.result }, null, 2);
    runBtn.disabled = false;
    out.textContent = "";
    msg.clear();
    render();
    params.focus();
  }

  // The page is made once and kept while Settings shows other pages, so its list is from the last visit. show() drops
  // that list at once, before the page is painted, and asks again: a plugin turned off since then never flashes in it.
  // A show() that a newer one overtook throws its answer away.
  async function show() {
    const mine = ++loading;
    busy = true;
    list.setAttribute("aria-busy", "true");
    render();
    try {
      const [cmds, names] = await Promise.all([
        commands(true), // plugins add and remove commands while Glossa runs
        run<{ installed: { id: string; name: string }[] }>("plugin.list", {})
          .then((l) => new Map(l.installed.map((p) => [p.id, p.name])))
          .catch(() => null), // the ids are shown instead of names
      ]);
      if (mine !== loading) return;
      all = cmds;
      if (names) pluginNames = names;
      current = current ? all.find((c) => c.id === current!.id) ?? null : null;
    } finally {
      if (mine === loading) {
        busy = false;
        list.removeAttribute("aria-busy");
        render();
      }
    }
  }

  return { el, show, focus: () => filter.focus() };
}
