// Settings: grouped pages down the left side, in five folding groups: Look and reading (Appearance, Writing,
// Right sidebar), Books (Bibles online, Free books, Citations), Your data (Your data, Sync, Privacy, Assistant model),
// Plugins (Plugins, Find new plugins, each plugin's own page) and Advanced (Other apps, Updates, Commands, About). Pages are
// addressed as #settings/<page>, so Help and the sidebar can link straight to one.

import { onPhone } from "../phone";
import { ask } from "../ask";
import { Message, RunError, onEvent, run } from "../api";
import { AssistantConfig, CLIInfo, CLIStatus, LOCAL_CHOICES, ONLINE_CHOICES, SUBSCRIPTIONS, providerLine, subscriptionView } from "../assistantwords";
import { segmented, settingRow, tick, toggleSwitch, named, tip } from "../controls";
import { badge, button, clear, field, h } from "../dom";
import { icon, nibMark } from "../icons";
import { openLogFolder, reportProblem } from "../problems";
import { railControls } from "../shell/rail";
import { APP_THEMES, ToolId, moveTool, showTool, toolLabel } from "../shellwords";
import { loadPref, prefs, savePref, setPrefs } from "../state";
import { FOLD_KEY, NAV_GROUPS, NavGroup, groupOf, isOpen, normalizeFold, opened, toggled } from "../settingsnav";
import { commandsView } from "./commands";
import { citationsSection } from "./citations";
import { pageId } from "../pluginlist";
import { formatTime } from "../helpers";
import { Info, PluginList } from "../pluginstate";
import { ManagerHost, browsePageSection, pluginsSection } from "./plugins";
import { backToPlugins, pluginPage } from "./pluginpage";
import { applyInstalledThemes, chooseTheme, chosenThemeId } from "../themes";
import { dataSection } from "./data";
import { logosSection } from "./logos";
import { readingControls } from "./reader";
import { speechSettings } from "./speechsettings";
import { setSpell, spellOn } from "../spellcheck";
import { storageSection } from "./storage";
import { syncSection } from "./sync";
import { ApiStatus, AppInfo, PRIVACY_NOTE, SWITCH_HINT, SWITCH_LABEL, levelWords } from "../localapiwords";
import { refreshUpdates, restartToUpdate } from "../updates";
import { CHANNELS, Channel, NO_KEY_LINE, UpdateInfo, channelHint, lastCheckedText, lastErrorText, updateAction, versionLine } from "../updatewords";

interface KeyStatus {
  key_set: boolean;
  valid?: boolean;
  message?: string;
  cached_items?: number;
  commercial_allowed?: boolean;
}

interface PageView { el: HTMLElement; show?: () => void; focus?: () => void }
interface Page { id: string; label: string; make: (host: ManagerHost) => PageView }

const PAGES: Page[] = [
  { id: "appearance", label: "Appearance", make: appearancePage },
  { id: "writing", label: "Writing", make: writingPage },
  { id: "sidebar", label: "Right sidebar", make: sidebarPage },
  { id: "search", label: "Search", make: searchPage },
  { id: "online", label: "Bibles online", make: apiBiblePage },
  { id: "freebooks", label: "Free books", make: freeBooksPage },
  { id: "citations", label: "Citations", make: citationsPage },
  { id: "data", label: "Your data", make: dataPage },
  { id: "storage", label: "Storage", make: storagePage },
  { id: "sync", label: "Sync", make: syncPage },
  { id: "privacy", label: "Privacy", make: privacyPage },
  { id: "model", label: "Assistant model", make: modelPage },
  { id: "plugins", label: "Plugins", make: pluginsPage },
  { id: "plugins-browse", label: "Find new plugins", make: browsePage },
  { id: "apps", label: "Other apps", make: appsPage },
  { id: "updates", label: "Updates", make: updatesPage },
  { id: "commands", label: "Commands", make: commandsPage },
  { id: "about", label: "About", make: aboutPage },
];

export function settingsView() {
  const staticPages = PAGES;
  // Each installed plugin that has settings gets its own page, under "Plugins" after Glossa's own pages there.
  let pluginPages: Page[] = [];
  const allPages = () => [...staticPages, ...pluginPages];
  const made = new Map<string, PageView>();
  const links = new Map<string, HTMLAnchorElement>();
  const body = h("div", { class: "settings-page" });
  let current = "appearance";
  let fold = normalizeFold(loadPref<unknown>(FOLD_KEY, {}));
  let hideUpdates = false;

  const pageOf = (id: string) => staticPages.find((p) => p.id === id)!;
  const link = (p: Page) => {
    const a = h("a", { href: `#settings/${p.id}` }, p.label);
    a.addEventListener("click", (e) => {
      e.preventDefault();
      open(p.id, true);
    });
    links.set(p.id, a);
    if (p.id === navId(current)) a.setAttribute("aria-current", "page");
    return h("li", { hidden: p.id === "updates" && hideUpdates }, a);
  };

  // One group of the page list: a heading that is a button (it folds the group) over the pages.
  const groupEls = new Map<string, { box: HTMLElement; head: HTMLButtonElement; list: HTMLElement }>();
  const select = h("select", { class: "settings-select", "aria-label": "Settings page" }) as HTMLSelectElement;
  select.addEventListener("change", () => open(select.value, true));
  // Plugins is one entry with no heading: the store and each plugin's own options are reached from that page.
  const groupPages = (g: NavGroup): Page[] => g.id === "plugins" ? [pageOf("plugins")] : g.pages.map(pageOf);
  const navId = (id: string) => (groupOf(id) === "plugins" ? "plugins" : id);
  const nav = h("nav", { class: "settings-nav", "aria-label": "Settings pages" }, NAV_GROUPS.map((g) => {
    const list = h("ul", { class: "plain", id: `settings-group-${g.id}` }, groupPages(g).map(link));
    const head = h("button", { type: "button", class: "settings-group-head", "aria-controls": list.id, "data-group": g.id },
      h("span", { class: "settings-chevron", "aria-hidden": "true" }, icon("chevron")), g.label) as HTMLButtonElement;
    head.addEventListener("click", () => {
      fold = toggled(g, fold, current);
      savePref(FOLD_KEY, fold);
      paintFold();
    });
    const box = h("div", { class: "settings-group", "data-settings-group": g.id }, g.id === "plugins" ? null : h("h2", {}, head), list);
    groupEls.set(g.id, { box, head, list });
    return box;
  }));

  function paintFold() {
    for (const g of NAV_GROUPS) {
      const e = groupEls.get(g.id)!;
      const on = g.id === "plugins" || isOpen(g, fold, current);
      e.head.setAttribute("aria-expanded", String(on));
      e.list.hidden = !on;
      e.box.classList.toggle("folded", !on);
    }
  }

  function paintSelect() {
    clear(select, NAV_GROUPS.map((g) => h("optgroup", { label: g.label },
      groupPages(g).filter((p) => !(p.id === "updates" && hideUpdates)).map((p) => h("option", { value: p.id, selected: p.id === navId(current) }, p.label)))));
    select.value = navId(current);
  }

  const host: ManagerHost = {
    changed: () => void refreshPlugins(),
    open: (page) => open(page, true),
    listed: (installed) => setPluginPages(installed),
  };

  function setPluginPages(installed: Info[]) {
    const next: Page[] = installed.filter((p) => (p.card || p.commands?.length) && p.kind !== "theme")
      .map((p) => ({ id: pageId(p.id), label: p.name, make: () => pluginPage(p.id, host) }));
    if (next.map((p) => p.id + p.label).join("|") === pluginPages.map((p) => p.id + p.label).join("|")) return;
    pluginPages = next;
    for (const [id, pg] of made) if (id.startsWith("plugin-") && !next.some((p) => p.id === id)) { pg.el.remove(); made.delete(id); }
  }

  async function refreshPlugins() {
    try {
      setPluginPages((await run<PluginList>("plugin.list")).installed);
    } catch { /* the pages are drawn again at the next visit */ }
  }

  // On a phone Settings is the list of pages, then one page with the way back to the list (phone.css shows one of the two).
  const toList = h("button", { type: "button", class: "phone-only settings-back", onclick: () => list() }, icon("prev"), h("span", {}, "Settings"));
  const el = h("div", { class: "view settings" }, toList, h("h1", {}, "Settings"), select, h("div", { class: "settings-body" }, nav, body));
  function list() {
    el.dataset.at = "list";
    history.replaceState(null, "", "#settings");
    el.closest("main")?.scrollTo(0, 0);
  }
  // The Microsoft Store build has no updater, so the page is not offered there.
  void run("update.settings.get").catch(() => {
    hideUpdates = true;
    links.get("updates")?.parentElement?.setAttribute("hidden", "");
    paintSelect();
  });

  function open(id: string, focus = false) {
    const p = allPages().find((x) => x.id === id) ?? staticPages[0];
    current = p.id;
    if (el.dataset.at === "list") el.closest("main")?.scrollTo(0, 0);
    el.dataset.at = "page";
    let page = made.get(p.id);
    if (!page) {
      page = p.make(host);
      made.set(p.id, page);
      body.append(page.el);
    }
    for (const [pid, pg] of made) pg.el.hidden = pid !== p.id;
    for (const [lid, a] of links) {
      if (lid === navId(p.id)) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
    }
    const kept = opened(fold, p.id);
    if (kept !== fold) { fold = kept; savePref(FOLD_KEY, fold); }
    paintFold();
    paintSelect();
    history.replaceState(null, "", `#settings/${p.id}`);
    page.show?.();
    if (focus) (page.focus ? page.focus() : page.el.querySelector<HTMLElement>("h2")?.focus());
  }

  paintFold();
  paintSelect();

  return {
    el,
    show: () => {
      const asked = /^#settings\/([\w-]+)/.exec(location.hash)?.[1];
      if (onPhone() && !asked) { list(); void refreshPlugins(); return; }
      // The Connections page is gone: its links go to Plugins.
      const want = asked === "connections" ? "plugins" : asked;
      const go = () => open(want && allPages().some((p) => p.id === want) ? want : current);
      // A plugin's page is only known once the list of plugins is read.
      if (want?.startsWith("plugin-") && !allPages().some((p) => p.id === want)) void refreshPlugins().then(go);
      else { go(); void refreshPlugins(); }
    },
    focus: () => links.get(navId(current))?.focus(),
  };
}

function pluginsPage(host: ManagerHost): PageView {
  const sec = pluginsSection(host);
  return { el: pageEl("Plugins", "Plugins and themes add things to Glossa. Each one shows what it asks for, and stays off until you turn it on.", sec.el), show: sec.show, focus: sec.focus };
}

function browsePage(host: ManagerHost): PageView {
  const sec = browsePageSection(host);
  return { el: pageEl("Find new plugins", null, backToPlugins(host), sec.el), show: sec.show, focus: sec.focus };
}

function pageEl(title: string, intro: string | null, ...children: (Node | null)[]): HTMLElement {
  const [mark, line] = intro ? tip(intro, title) : [undefined, null];
  return h("section", { class: "settings-section" },
    named(h("h2", { tabindex: "-1" }, title), mark),
    line,
    children);
}

// General -----------------------------------------------------------------------------------------

function appearancePage(): PageView {
  const rail = h("div", {});
  const reading = h("div", {});
  const looks = h("div", { class: "theme-choices", role: "radiogroup", "aria-label": "Look" });
  async function drawLooks() {
    const list = await applyInstalledThemes();
    const now = chosenThemeId();
    const row = (id: string, name: string, note: string) => {
      const r = h("input", { type: "radio", name: "look", value: id, checked: id === now, "data-theme-id": id || "default" }) as HTMLInputElement;
      r.addEventListener("change", () => { chooseTheme(id); });
      return h("label", { class: "theme-choice" }, r, h("span", {}, ` ${name}`), h("span", { class: "hint" }, ` ${note}`));
    };
    clear(looks, row("", "Glossa default", "The colours Glossa comes with."), ...list.map((t) => row(t.id, t.name, "From a theme you installed.")));
    if (!list.length) looks.append(h("p", { class: "hint" }, "Themes you install in Settings → Plugins appear here."));
  }
  const theme = segmented({ label: "Theme", value: prefs.theme, options: APP_THEMES, onChange: (v) => setPrefs({ theme: v }) });
  const el = pageEl("Appearance", null,
    h("h3", {}, "Theme"),
    h("div", { class: "settings-card" },
      settingRow("Colours", "Light, dark, or the same as your computer. Kept on this device.", theme)),
    h("h3", {}, "Look"),
    h("div", { class: "settings-card", "data-appearance": "themes" }, looks),
    h("h3", { class: "wide-only" }, "Rail"),
    h("div", { class: "settings-card wide-only" }, rail),
    h("h3", {}, "Reading"),
    h("p", { class: "hint" }, "How Bible text looks in Read mode. The Aa button in the Reader changes the same settings."),
    h("div", { class: "settings-card" }, reading));
  return {
    el,
    show: () => {
      void drawLooks();
      clear(rail, railControls());
      clear(reading, readingControls(), toggleSwitch({
        label: "Show tagged words", checked: prefs.reading.taggedWords,
        hint: "Underline words that carry Strong's numbers and reach them with the keyboard. A click looks one up either way.",
        onChange: (taggedWords) => setPrefs({ reading: { ...prefs.reading, taggedWords } }),
      }), speechSettings());
    },
  };
}

function writingPage(): PageView {
  const el = pageEl("Writing", null,
    h("div", { class: "settings-card" }, toggleSwitch({
      label: "Check spelling", checked: spellOn(),
      hint: "Underline misspelt words in notes, sermons, titles and the chat box, in your computer's language. It uses your computer's own dictionary and sends nothing anywhere. Kept on this device.",
      onChange: (on) => setSpell(on),
    })));
  return { el };
}

const TOOL_HINTS: Record<ToolId, string> = {
  chat: "Ask questions about what you are reading.",
  related: "Cross-references, commentaries and your notes for the passage.",
  notes: "Your notes on the passage.",
  highlights: "What you have highlighted in the book you are reading.",
  word: "The original word behind a word you look up.",
  compare: "The passage in several Bibles, verse by verse.",
};

function sidebarPage(): PageView {
  const list = h("ol", { class: "tool-order" });
  const toggle = button("", () => setPrefs({ sidebar: { ...prefs.sidebar, open: !prefs.sidebar.open } }));
  const el = pageEl("Right sidebar", "Choose which tools appear in the right sidebar, and their order.", list,
    h("div", { class: "row wrap" }, toggle));

  function render(focus?: { id: ToolId; which: "up" | "down" | "box" }) {
    toggle.textContent = prefs.sidebar.open ? "Hide the sidebar now" : "Show the sidebar now";
    const tools = prefs.sidebar.tools;
    clear(list, tools.map((t, i) => {
      const box = tick({ label: toolLabel(t.id), hint: TOOL_HINTS[t.id], checked: t.shown, attrs: { "data-tool": t.id },
        onChange: (on) => {
          setPrefs({ sidebar: { ...prefs.sidebar, tools: showTool(prefs.sidebar.tools, t.id, on) } });
          render({ id: t.id, which: "box" });
        } });
      box.classList.add("grow");
      const move = (by: -1 | 1) => {
        setPrefs({ sidebar: { ...prefs.sidebar, tools: moveTool(prefs.sidebar.tools, t.id, by) } });
        render({ id: t.id, which: by < 0 ? "up" : "down" });
      };
      const arrow = (which: "up" | "down", by: -1 | 1, disabled: boolean) =>
        h("button", {
          type: "button", class: "icon-btn", "aria-label": `Move ${toolLabel(t.id)} ${which}`, title: `Move ${which}`, disabled,
          "data-tool": t.id, "data-which": which, onclick: () => move(by),
        }, icon(which));
      return h("li", { class: `tool-row${t.shown ? "" : " off"}` }, box,
        arrow("up", -1, i === 0), arrow("down", 1, i === tools.length - 1));
    }));
    if (focus) {
      const sel = focus.which === "box" ? `input[data-tool="${focus.id}"]` : `button[data-tool="${focus.id}"][data-which="${focus.which}"]`;
      let target = list.querySelector<HTMLElement>(sel);
      // At the top or bottom the button is disabled; keep the keyboard on the other one.
      if (target && (target as HTMLButtonElement).disabled) target = list.querySelector<HTMLElement>(`button[data-tool="${focus.id}"]:not([disabled])`);
      target?.focus();
    }
  }
  return { el, show: () => render() };
}

function apiBiblePage(): PageView {
  const msg = new Message();
  const status = h("div", { "aria-live": "polite", class: "key-status" });
  const key = h("input", { type: "password", autocomplete: "off", spellcheck: "false", placeholder: "Paste your key" });

  const save = h("button", { type: "submit", class: "primary" }, "Save key");
  const form = h("form", { "aria-label": "API.Bible key" },
    h("div", { class: "settings-card" },
      settingRow("API.Bible key", "Read Bibles online with your own free key. It is kept in your system keychain and never shown again. Reading sends only the passage you ask for.", status),
      settingRow("New key", undefined, h("div", { class: "row wrap" }, key, save)),
      settingRow("Check or remove", "Checking asks API.Bible whether the key works. Removing also deletes the text saved from it.",
        h("div", { class: "row wrap" },
          button("Check key works", () => check(true)),
          button("Remove key", async () => {
            if (!(await ask("Remove the API.Bible key?", "The key and the text saved from it are removed from this computer. You will need to paste the key again to read Bibles online.", "Remove"))) return;
            if (await msg.attempt(() => run("apibible.clear_key"))) {
              msg.ok("Key removed.");
              check(false);
            }
          }, { class: "danger" })))),
    msg.el);
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const k = key.value.trim();
    key.value = "";
    if (!k) return msg.info("Paste a key first.");
    if (await msg.attempt(() => run("apibible.set_key", { key: k }))) {
      msg.ok("Key saved to the keychain.");
      check(true);
    }
  });

  async function check(verify: boolean) {
    const s = await msg.attempt(() => run<KeyStatus>("apibible.status", verify ? { verify: true } : {}));
    if (!s) return;
    clear(status, h("p", {},
      s.key_set ? badge("Key set", "ok") : badge("No key", "warn"), " ",
      verify && s.key_set ? (s.valid ? badge("Works", "ok") : badge("Not accepted", "bad")) : null, " ",
      s.message && s.key_set ? h("span", { class: "hint" }, s.message) : null,
      s.cached_items ? h("span", { class: "hint" }, ` ${s.cached_items} passages cached.`) : null));
  }

  return { el: pageEl("Bibles online", null, h("h3", {}, "API.Bible"), form), show: () => check(false), focus: () => key.focus() };
}

// Free books: the Bible catalogues and the two free-book libraries. Each is off until turned on, and each says what it sends.
// The status commands read local settings only; turning one on is what asks the service for its list.
function freeBooksPage(): PageView {
  const msg = new Message();
  const card = h("div", { class: "settings-card" });
  const el = pageEl("Free books", "Bibles and public-domain books to download. Each source is off until you turn it on, and nothing about you or your library is sent.",
    card, msg.el);

  async function show() {
    const [cat, ccel, gut] = await Promise.all([
      run<{ enabled: boolean }>("bible.sources").catch(() => null),
      run<{ enabled: boolean; works: number }>("ccel.settings").catch(() => null),
      run<{ enabled: boolean; works: number }>("gutenberg.settings").catch(() => null),
    ]);
    const switchFor = (label: string, hint: string, on: boolean | undefined, set: (on: boolean) => Promise<void>) => toggleSwitch({
      label, checked: !!on, hint,
      onChange: async (v) => { await set(v); void show(); },
    });
    clear(card,
      switchFor("Bible catalogues", "Lists of Bibles to download (CrossWire, eBible.org and others), and the downloads you choose. Turning it on fetches the lists. Find Bibles in Library → Get Bibles.", cat?.enabled, async (on) => {
        if ((await msg.attempt(() => run("bible.sources", { enable: on }))) === undefined || !on) return;
        await msg.attempt(() => run("bible.sources", { refresh: true }));
      }),
      switchFor("Christian Classics Ethereal Library (ccel.org)", "When on, Glossa asks ccel.org for its list of books (once a week at most) and, for a book you choose, its rights note and file. Nothing else is sent.", ccel?.enabled, async (on) => {
        if ((await msg.attempt(() => run("ccel.settings", { enable: on }))) === undefined || !on) return;
        // Turning it on fetches CCEL's list of books once; the cache is kept for a week.
        await msg.attempt(() => run("ccel.refresh"));
      }),
      switchFor("Project Gutenberg (gutenberg.org)", "When on, Glossa asks gutenberg.org for its catalogue file (once a week at most) and, for a book you choose, its file. Nothing else is sent.", gut?.enabled, async (on) => {
        if ((await msg.attempt(() => run("gutenberg.settings", { enable: on }))) === undefined || !on) return;
        await msg.attempt(() => run("gutenberg.refresh"));
      }));
  }
  return { el, show };
}

// shortSends is the first part of a plugin's "what it sends" sentence: up to the first colon, semicolon or bracket.
function shortSends(full: string): string {
  const cut = full.search(/[:;(]|\. /);
  const first = (cut > 0 ? full.slice(0, cut) : full).trim().replace(/[,.]$/, "");
  return first.length < full.length ? first + "." : full;
}

// A change link inside the Privacy overview: it opens the page where the feature is set.
function changeLink(host: ManagerHost, page: string, what: string): HTMLElement {
  return h("a", { href: `#settings/${page}`, class: "privacy-change", "aria-label": `Change ${what}`, onclick: (e: Event) => { e.preventDefault(); host.open(page); } }, "Change");
}

// Privacy is an overview: one row for each feature that can use the network, with where to change it. The status
// commands read local settings only; none uses the network. The full explanations are in docs/privacy.md.
function privacyPage(host: ManagerHost): PageView {
  const card = h("div", { class: "settings-card privacy-list" });
  const el = pageEl("Privacy",
    "Glossa sends nothing about you: no tracking and no usage statistics. Only these features use the internet, and each stays off until you turn it on.",
    card);

  async function show() {
    const [key, cat, ai, ccel, gut, plugins, styles, upd, api, meaning] = await Promise.all([
      run<KeyStatus>("apibible.status").catch(() => null),
      run<{ enabled: boolean }>("bible.sources").catch(() => null),
      run<AssistantConfig>("assistant.config.get").catch(() => null),
      run<{ enabled: boolean }>("ccel.settings").catch(() => null),
      run<{ enabled: boolean }>("gutenberg.settings").catch(() => null),
      run<{ installed: { id: string; name: string; kind: string; enabled: boolean; sends?: string; card?: unknown; commands?: unknown[] }[] }>("plugin.list").then((r) => r.installed.filter((p) => p.kind === "connection" || p.kind === "sync")).catch(() => []),
      run<{ enabled: boolean }>("cite.styles.online").catch(() => null),
      run<{ enabled: boolean }>("update.settings.get").catch(() => null),
      run<ApiStatus>("localapi.settings").catch(() => null),
      run<MeaningLevel>("meaning.level").catch(() => null),
    ]);
    const aiOn = !!ai && ai.provider !== "off";
    const state = (on: boolean | undefined, label = "On") => (on ? badge(label, "ok") : badge("Off"));
    const row = (name: string, note: string, st: HTMLElement, page: string) =>
      settingRow(name, note, h("div", { class: "row" }, st, changeLink(host, page, name)), undefined, true);
    // A plugin's own sentence about what it sends can run long. The row shows its first part on one line, and the whole
    // sentence opens under it, so nothing about what is sent or where is lost.
    const sendsRow = (name: string, full: string, st: HTMLElement, page: string) => {
      const short = shortSends(full);
      const r = row(name, short, st, page);
      if (short === full) return r;
      const hint = r.querySelector<HTMLElement>(".hint")!;
      const d = h("details", { class: "privacy-more" }, h("summary", { class: "hint", id: hint.id, title: "Show all of it" }, short), h("p", { class: "hint" }, full));
      hint.replaceWith(d);
      return r;
    };
    clear(card,
      row("Bible catalogues", "Lists of Bibles to download, and the downloads you choose.", state(cat?.enabled), "freebooks"),
      row("Christian Classics Ethereal Library", "Asks ccel.org for its book list, and for the books you choose.", state(ccel?.enabled), "freebooks"),
      row("Project Gutenberg", "Asks gutenberg.org for its catalogue, and for the books you choose.", state(gut?.enabled), "freebooks"),
      row("Bibles online", "Reads Bibles from API.Bible with your own key.", state(key?.key_set), "online"),
      upd ? row("Updates", "Looks at GitHub’s releases page once a day. Nothing else is sent.", state(upd.enabled), "updates") : null,
      meaning ? row("Search by meaning", "Downloads a small model once from Glossa’s releases on GitHub. Your searches stay here.", state(meaning.level !== "off"), "search") : null,
      row("Citation styles", "Downloads styles from the Citation Style Language project. Your searches stay here.", state(styles?.enabled), "citations"),
      ...plugins.map((p) => sendsRow(p.name, p.sends || "Open its page to see what it asks for.", state(p.enabled), p.card || p.commands?.length ? pageId(p.id) : "plugins")),
      api ? row("Other apps on this computer", PRIVACY_NOTE, state(api.enabled), "apps") : null,
      row("Assistant", !aiOn ? "Nothing is sent." : `${providerLine(ai!)}. The chat shows what is sent first.`,
        badge(!aiOn ? "Off" : ai!.local ? "On this computer" : "On", aiOn ? "ok" : ""), "model"));
  }
  return { el, show };
}

interface MeaningLevel { level: "off" | "quick" | "better"; available: string[]; bytes: number }

const LEVEL_HINTS: Record<string, string> = {
  off: "Search follows the links already in your library: the meanings of the original words, cross-references, and notes and books on the verses it finds.",
  quick: "Also finds verses and notes that say the same thing in other words, with a small model that runs on this computer.",
  better: "Also checks the best matches again with a second, sharper model, so the closest come first. Searches take a moment longer.",
};
const LEVEL_NAMES: Record<string, string> = { off: "Off", quick: "Quick", better: "Better" };

// Search: how far search reaches past your own words (ADR 0030). Quick downloads its model once from
// Glossa's releases on GitHub and checks it; Off deletes it. Searches never leave this computer.
function searchPage(): PageView {
  const msg = new Message();
  const body = h("div", {});
  const el = pageEl("Search",
    "Search already finds other forms of a word and forgives misspellings. Search by meaning finds what is related even when it uses other words.",
    body, msg.el);

  async function set(level: string, size: number) {
    if (size) msg.info(`Downloading the model (${Math.round(size / 1e6)} MB)…`);
    if ((await msg.attempt(() => run("meaning.set_level", { level }))) === undefined) return void show(true);
    msg.ok(level === "off" ? "Search by meaning is off, and its models are deleted." : `Search by meaning is set to ${LEVEL_NAMES[level]}.`);
    void show(true);
  }
  async function show(keep = false) {
    if (!keep) msg.clear();
    const info = await msg.attempt(() => run<MeaningLevel>("meaning.level"));
    if (!info) return;
    const size = info.bytes;
    // The next level up shows what it downloads.
    const next = info.available[info.available.indexOf(info.level) + 1];
    const options = info.available.map((v): [string, string] => [v, v === next && size ? `${LEVEL_NAMES[v]} (${Math.round(size / 1e6)} MB)` : LEVEL_NAMES[v]]);
    clear(body, h("div", { class: "settings-card" },
      settingRow("Search by meaning", LEVEL_HINTS[info.level],
        segmented<string>({ label: "Search by meaning", options, value: info.level, onChange: (v) => void set(v, v === next ? size : 0) }))));
  }
  return { el, show: () => void show() };
}

// Updates: on unless turned off (ADR 0016). The check is one HTTPS GET of the release's latest.json on
// GitHub (the Preview channel also reads the release list); a download is signed and checked before it
// runs (docs/privacy.md).
function updatesPage(): PageView {
  const msg = new Message();
  const body = h("div", {});
  const el = pageEl("Updates",
    "Glossa can look for new versions on its public releases page on GitHub, once a day. It sends only that web request: no account, no identifier.",
    body, msg.el);

  async function setOn(on: boolean) {
    if ((await msg.attempt(() => run("update.settings.set", { enabled: on }))) === undefined) return;
    await refreshUpdates();
    void show();
  }
  async function setChannel(channel: Channel) {
    if ((await msg.attempt(() => run("update.settings.set", { channel }))) === undefined) return;
    // The new channel may offer something else: look at once, so the page and the notice say what is true now.
    const info = await refreshUpdates();
    if (info?.enabled) await checkNow(true);
    else void show();
  }
  async function checkNow(quiet = false) {
    const r = await msg.attempt(() => run<{ newer: boolean; latest?: string; message?: string }>("update.check"));
    if (r) {
      if (r.message) msg.info(r.message);
      else if (r.newer) msg.ok(`Version ${r.latest} is available.`);
      else if (!quiet || r.latest) msg.ok("You have the newest version.");
    }
    await refreshUpdates();
    void show(true);
  }
  async function show(keep = false) {
    if (!keep) msg.clear();
    const info = await msg.attempt(() => run<UpdateInfo>("update.settings.get"));
    if (!info) return;
    const newer = !!info.enabled && !!info.newer;
    const noKey = !info.key_set && !info.manual;
    const check = button("Check for updates", () => void checkNow(), { class: "check-updates" });
    check.disabled = !info.enabled;
    const checkRow = settingRow("Check now", lastCheckedText(info.last_checked) + " " + versionLine(info, newer),
      h("div", { class: "row wrap update-actions" }, check, newer ? button(updateAction(info.manual, noKey), () => void restartToUpdate(msg), { class: "primary" }) : null));
    checkRow.querySelector("small")?.classList.add("update-status");
    clear(body,
      h("div", { class: "settings-card" },
        toggleSwitch({ label: "Check for updates automatically", hint: "Looks at GitHub once a day while Glossa is open.", checked: info.enabled, onChange: (on) => void setOn(on) }),
        settingRow("Channel", channelHint(info.channel), segmented<Channel>({ label: "Channel", options: CHANNELS, value: info.channel, onChange: (c) => void setChannel(c) })),
        checkRow),
      info.last_error ? h("p", { class: "hint update-error" }, lastErrorText(info.last_error)) : null,
      noKey ? h("p", { class: "hint" }, NO_KEY_LINE) : null);
  }
  return { el, show: () => void show() };
}

function dataPage(): PageView {
  const data = dataSection();
  const logos = logosSection();
  return { el: pageEl("Your data", null, data.el, logos.el), show: () => { data.show(); logos.show(); } };
}

function storagePage(): PageView {
  const s = storageSection();
  return { el: pageEl("Storage", null, s.el), show: s.show };
}

function syncPage(): PageView {
  const s = syncSection();
  return { el: pageEl("Sync", null, s.el), show: s.show, focus: s.focus };
}

function citationsPage(): PageView {
  const s = citationsSection();
  return {
    el: pageEl("Citations", "The style that notes and sermons cite in, and more styles to download.", s.el),
    show: s.show, focus: s.focus,
  };
}

// Assistant ---------------------------------------------------------------------------------------

// The Model page chooses the provider, keeps its key in the system keychain (shown back only as
// "Saved"), picks a model from the provider's list and tests the connection. Choosing sends
// nothing; the model list and the test reach the provider only when asked for.
function modelPage(): PageView {
  const msg = new Message();
  const current = h("strong", { class: "provider-current" });
  const chips = h("div", { class: "provider-choices settings-card", hidden: true });
  const change = button("Change", () => toggle(chips.hidden), { "aria-expanded": "false" });
  const saved = h("p", { class: "msg ok", role: "status", "aria-live": "polite" });
  const details = h("div", { class: "assistant-details settings-card" });
  let cfg: AssistantConfig | null = null;
  let tools: CLIInfo[] = []; // Claude Code and Codex, found or not
  const statuses = new Map<string, CLIStatus>(); // what each tool says about its sign-in (assistant.cli.status)
  let signingIn = ""; // the tool whose sign-in is waiting on the browser
  const subs = h("div", { class: "subscriptions settings-card" });

  function toggle(open: boolean) {
    chips.hidden = !open;
    change.setAttribute("aria-expanded", String(open));
    if (open) chips.querySelector<HTMLElement>("[aria-pressed=true]")?.focus();
  }

  const openLink = (url: string) => {
    const rt = (window as unknown as { runtime?: { BrowserOpenURL?: (u: string) => void } }).runtime;
    if (rt?.BrowserOpenURL) rt.BrowserOpenURL(url);
    else window.open(url, "_blank", "noopener");
  };
  const isTool = (id: string) => !!cfg?.presets.find((p) => p.id === id)?.cli;
  const chip = (id: string, label: string) => {
    if (!isTool(id)) {
      return h("button", { type: "button", class: "provider-chip", "aria-pressed": "false", "data-id": id, onclick: () => void pick(id) }, label);
    }
    // A command-line tool is Ready when found on PATH; otherwise the chip is off, with a link to install it.
    const t = tools.find((x) => x.id === id);
    const ready = !!t?.found;
    return h("span", { class: "tool-choice" },
      h("button", {
        type: "button", class: "provider-chip", "aria-pressed": "false", "data-id": id, "data-state": ready ? "ready" : "missing", disabled: !ready,
        title: ready ? t!.path : `${label} was not found on this computer`, onclick: () => void pick(id),
      }, label, h("span", { class: "chip-later" }, ready ? ` · Ready${t!.version ? ` · ${t!.version}` : ""}` : tools.length ? " · Not found" : " · checking…")),
      !ready && t ? h("a", { class: "install-link", href: t.install_url, onclick: (e: Event) => { e.preventDefault(); openLink(t.install_url); } }, `Install ${label}`) : null);
  };
  const labelOf = (id: string) => cfg?.presets.find((p) => p.id === id)?.label ?? id;

  function renderChips() {
    clear(chips,
      h("h3", {}, "Online, with your own key"),
      h("div", { class: "row wrap" }, ONLINE_CHOICES.map((id) => chip(id, labelOf(id)))),
      h("h3", {}, "On this computer"),
      h("div", { class: "row wrap" }, LOCAL_CHOICES.map((id) => chip(id, labelOf(id)))),
      h("h3", {}, "Other"),
      h("div", { class: "row wrap" }, chip("custom", "Custom address"), chip("off", "Off")));
  }

  // Your subscriptions: Claude (through Claude Code) and ChatGPT (through Codex). Choosing one picks that tool
  // as the assistant; the tool does its own signing in and Glossa only runs it.
  function renderSubs() {
    const on = SUBSCRIPTIONS.find((x) => x.id === cfg?.provider);
    clear(subs,
      h("h3", {}, "Your subscriptions"),
      h("div", { class: "row wrap", role: "group", "aria-label": "Your subscriptions" }, SUBSCRIPTIONS.map((x) =>
        h("button", { type: "button", class: "provider-chip", "aria-pressed": String(cfg?.provider === x.id), "data-sub": x.id, onclick: () => void pickSub(x.id) }, x.chip))),
      on ? subPanel(on.id) : h("p", { class: "hint" }, "Choose one to use your Claude or ChatGPT subscription through its own tool, with no key."));
  }

  function subPanel(id: string): HTMLElement {
    const st = statuses.get(id) ?? null;
    const v = subscriptionView(id, st, signingIn === id);
    const t = tools.find((x) => x.id === id);
    const status = new Message();
    const act = async (cmd: string) => {
      signingIn = cmd === "assistant.cli.sign_in" ? id : "";
      renderSubs();
      const r = await status.attempt(() => run<CLIStatus>(cmd, { id }));
      signingIn = "";
      if (r) statuses.set(id, r);
      renderSubs();
    };
    let action: HTMLElement | null = null;
    if (v.action === "install") {
      const url = st?.install_url || t?.install_url || "";
      action = h("a", { class: "install-link", href: url, onclick: (e: Event) => { e.preventDefault(); if (url) openLink(url); } }, v.actionLabel);
    } else if (v.action === "sign-in") {
      action = signingIn === id
        ? h("span", { class: "row wrap" }, h("button", { type: "button", class: "primary", disabled: true }, v.actionLabel),
          button("Cancel", () => void run("assistant.cli.cancel", { id }).catch(() => undefined)))
        : button(v.actionLabel, () => void act("assistant.cli.sign_in"), { class: "primary" });
    } else if (v.action === "sign-out") {
      action = button(v.actionLabel, () => void act("assistant.cli.sign_out"));
    }
    return h("div", { class: "subscription-panel", "data-state": v.state, role: "group", "aria-label": `${SUBSCRIPTIONS.find((x) => x.id === id)?.chip} subscription` },
      h("p", {}, v.intro),
      h("p", { class: "subscription-who", role: "status", "aria-live": "polite" }, v.who),
      h("div", { class: "row wrap" }, action,
        h("a", { class: "refresh-link", href: "#", onclick: (e: Event) => { e.preventDefault(); void loadStatus(id); } }, "Refresh")),
      v.note ? h("p", { class: "hint" }, v.note) : null,
      h("p", { class: "hint" }, "These tools send what they read from your library to their own service. Glossa never sees your sign-in."),
      status.el);
  }

  async function loadStatus(id: string) {
    statuses.delete(id);
    renderSubs();
    const r = await run<CLIStatus>("assistant.cli.status", { id }).catch(() => null);
    if (r) statuses.set(id, r);
    renderSubs();
  }

  async function pickSub(id: string) {
    await pick(id);
    if (!statuses.has(id)) void loadStatus(id);
  }

  async function set(params: object): Promise<boolean> {
    const c = await msg.attempt(() => run<AssistantConfig>("assistant.config.set", params));
    if (c) {
      cfg = c;
      // The AI chat in the right sidebar shows the provider, so it must hear about the change.
      document.dispatchEvent(new CustomEvent("glossa:assistant-changed"));
    }
    return !!c;
  }

  async function pick(id: string) {
    if (!(await set({ provider: id }))) return;
    saved.textContent = id === "off" ? "The assistant is off." : `Saved: ${providerLine(cfg!)}. Nothing has been sent.`;
    render();
    void loadModels();
  }

  function keyForm(c: AssistantConfig): HTMLElement {
    const key = h("input", { type: "password", autocomplete: "off", spellcheck: "false", placeholder: c.key_saved ? "Saved" : "Paste your key", "aria-label": `${c.label} key` });
    const form = h("form", { class: "key-form", "aria-label": `${c.label} key` },
      h("div", { class: "row wrap" }, key, h("button", { type: "submit", class: "primary" }, "Save key"),
        c.key_saved ? button("Remove key", async () => {
          if (await set({ clear_key: true })) { msg.ok("Key removed from the keychain."); render(); }
        }, { class: "danger" }) : null),
      h("p", { class: "key-state" }, c.key_saved ? badge("Saved", "ok") : badge(c.needs_key ? "No key" : "No key needed", c.needs_key ? "warn" : "")));
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      const k = key.value.trim();
      key.value = "";
      if (!k) return msg.info("Paste a key first.");
      if (await set({ key: k })) {
        msg.ok("Key saved to the keychain.");
        render();
        void loadModels();
      }
    });
    return form;
  }

  const models = h("div", { class: "model-chips row wrap", role: "group", "aria-label": "Models" });
  async function loadModels() {
    if (!cfg || cfg.provider === "off" || isTool(cfg.provider) || (cfg.needs_key && !cfg.key_saved)) {
      clear(models, h("span", { class: "hint" }, cfg?.needs_key ? "Save the key to see the models." : ""));
      return;
    }
    clear(models, h("span", { class: "hint" }, "Asking for the models…"));
    let list: string[] = [];
    try {
      list = await run<string[]>("assistant.models");
    } catch (e) {
      clear(models, h("span", { class: "hint" }, e instanceof RunError ? e.info.message : String(e)));
      return;
    }
    const chosen = cfg.model ?? "";
    if (chosen && !list.includes(chosen)) list = [chosen, ...list];
    clear(models, list.length ? list.map((m) => h("button", {
      type: "button", class: "provider-chip model-chip", "aria-pressed": String(m === chosen), "data-model": m,
      onclick: async () => {
        if (await set({ model: m })) {
          for (const b of models.querySelectorAll<HTMLElement>(".model-chip")) b.setAttribute("aria-pressed", String(b.dataset.model === m));
          saved.textContent = `Model: ${m}.`;
        }
      },
    }, m)) : h("span", { class: "hint" }, "This service does not list its models. Type the model's name below."));
  }

  function render() {
    if (!cfg) return;
    current.textContent = providerLine(cfg);
    renderSubs();
    for (const b of chips.querySelectorAll<HTMLElement>(".provider-chip")) b.setAttribute("aria-pressed", String(b.dataset.id === cfg.provider));
    if (cfg.provider === "off") return void clear(details);
    const c = cfg;
    if (isTool(c.provider)) return renderTool(c);
    const addr = h("input", { type: "url", value: c.base_url ?? "", placeholder: "https://…/v1", "aria-label": "Address", spellcheck: "false" });
    const saveAddr = button("Save address", async () => {
      if (await set({ base_url: addr.value.trim() })) { msg.ok("Address saved."); render(); void loadModels(); }
    });
    const typed = h("input", { type: "text", value: c.model ?? "", placeholder: "Model name", "aria-label": "Model name", spellcheck: "false" });
    const test = new Message();
    const where = c.local ? "Runs on this computer: nothing leaves it, and personal copies of books may be read."
      : `Sends to ${hostOf(c.base_url)} over the internet. Personal copies of books are never sent.`;
    const address = h("div", { class: "row wrap" }, addr, saveAddr);
    clear(details,
      h("p", { class: "hint" }, where),
      c.needs_key || c.provider === "local" || c.provider === "custom" ? [h("h3", {}, "Key"), keyForm(c)] : null,
      h("h3", {}, "Model"), models,
      h("div", { class: "row wrap" }, typed, button("Use this model", async () => {
        const m = typed.value.trim();
        if (m && (await set({ model: m }))) { saved.textContent = `Model: ${m}.`; void loadModels(); }
      })),
      c.provider === "custom" ? [h("h3", {}, "Address"), address]
        : h("details", { class: "more-options" }, h("summary", {}, "More options"), field("Address", address, "Change it only for a proxy or another server with the same interface.")),
      h("div", { class: "row wrap test-row" }, button("Test connection", async () => {
        test.info("Testing…");
        const r = await test.attempt(() => run<{ ok: boolean; message: string }>("assistant.test"));
        if (r) (r.ok ? test.ok(r.message) : test.error(new RunError({ code: "unavailable", message: r.message })));
      })),
      test.el);
  }

  // A command-line tool needs no key and offers no model list: it uses the account and model set in
  // the tool itself. The page says what that means for what is sent.
  function renderTool(c: AssistantConfig) {
    const t = tools.find((x) => x.id === c.provider);
    const test = new Message();
    clear(details,
      h("p", { class: "hint" }, t?.found
        ? `Runs ${c.label}${t.version ? ` ${t.version}` : ""} on this computer, signed in as you already are. It makes its own network calls to its own service, so what it reads from your library goes there. Personal copies of books are never given to it.`
        : `${c.label} was not found on this computer.`),
      h("div", { class: "row wrap test-row" }, button("Test connection", async () => {
        test.info("Testing…");
        const r = await test.attempt(() => run<{ ok: boolean; message: string }>("assistant.test"));
        if (r) (r.ok ? test.ok(r.message) : test.error(new RunError({ code: "unavailable", message: r.message })));
      })),
      test.el);
  }

  async function show() {
    cfg = (await msg.attempt(() => run<AssistantConfig>("assistant.config.get"))) ?? null;
    if (!cfg) return;
    tools = [];
    renderChips();
    render();
    void loadModels();
    // Looking for the tools runs each with --version; the chips fill in when that is done.
    tools = await run<CLIInfo[]>("assistant.cli.detect").catch(() => []);
    renderChips();
    render();
    if (SUBSCRIPTIONS.some((x) => x.id === cfg?.provider)) void loadStatus(cfg!.provider);
  }

  const el = pageEl("Assistant model", "Online services use a key kept in your system keychain. Claude Code and Codex use the account already set up on this computer. The assistant only reads your library; what it writes comes as a draft that you check and install yourself.",
    h("div", { class: "settings-card" }, settingRow("Provider", "Who answers the assistant’s questions. Choosing sends nothing.", h("div", { class: "row wrap provider-row" }, current, change))),
    subs, chips, saved, details, msg.el);
  return { el, show };
}

function hostOf(url?: string): string {
  try {
    return new URL(url ?? "").host;
  } catch {
    return url ?? "the service";
  }
}

// Advanced ----------------------------------------------------------------------------------------

// Other apps (ADR 0019): the switch for the local API, where it listens, and the apps the person allowed. Nothing
// here uses the internet; the API listens on this computer only.
function appsPage(): PageView {
  const msg = new Message();
  const card = h("div", { class: "settings-card" });
  const list = h("div", { class: "settings-card" });
  const el = pageEl("Other apps", "Other apps on this computer can open places in Glossa and use your library, but only the ones you allow, and only for what you allowed.", card, h("h3", {}, "Allowed apps"), list, msg.el);

  async function setOn(on: boolean) {
    if ((await msg.attempt(() => run("localapi.settings", { enable: on }))) === undefined) return void show();
    msg.info(on ? "Other apps can now ask to connect." : "Switched off. No app can reach Glossa now; allowed apps stay in the list.");
    void show();
  }
  async function remove(a: AppInfo) {
    if ((await msg.attempt(() => run("localapi.remove", { id: a.id }))) === undefined) return;
    msg.ok(`${a.name} was removed. It has to ask again to connect.`);
    void show();
  }
  async function show() {
    const [st, apps] = await Promise.all([
      msg.attempt(() => run<ApiStatus>("localapi.settings")),
      msg.attempt(() => run<AppInfo[]>("localapi.apps")),
    ]);
    if (!st || !apps) return;
    clear(card,
      toggleSwitch({ label: SWITCH_LABEL, checked: st.enabled, hint: SWITCH_HINT, onChange: (on) => void setOn(on) }),
      st.enabled ? settingRow("Address", "Apps find the port in a small file in Glossa's settings folder.", h("span", { class: "setting-value" }, st.address ? h("code", { id: "localapi-address" }, st.address) : "Not listening")) : null);
    clear(list, ...(apps.length === 0
      ? [h("p", { class: "hint" }, "No apps are allowed yet. An app asks first, and a window opens here for you to allow or deny it.")]
      : apps.map((a) => settingRow(a.name, `Can ${levelWords(a.levels).join(", ")}. Connected ${formatTime(a.connected_at)}.`,
        button("Remove", () => void remove(a), { "aria-label": `Remove ${a.name}` })))));
  }
  onEvent("localapi:changed", () => {
    if (el.isConnected) void show();
  });
  return { el, show };
}

function commandsPage(): PageView {
  const v = commandsView();
  return { el: v.el, show: v.show, focus: v.focus };
}

function aboutPage(): PageView {
  const msg = new Message();
  const info = h("div", { class: "settings-card" });
  const problems = h("div", { class: "settings-card" });
  const text = (t: string | HTMLElement) => h("span", { class: "setting-value" }, t);
  async function show() {
    const [a, log] = await Promise.all([
      msg.attempt(() => run<{ version: string; schema_version: number; device: string }>("app.info")),
      run<{ enabled: boolean }>("problems.status").catch(() => null),
    ]);
    if (a) clear(info,
      settingRow("Version", undefined, text(a.version)),
      settingRow("Library schema", undefined, text(String(a.schema_version))),
      settingRow("This device", "The name this computer goes by in sync and in history.", text(h("code", {}, a.device))),
      settingRow("Licence", undefined, text("AGPL-3.0-only, with a plugin exception")));
    clear(problems,
      toggleSwitch({
        label: "Keep a problem log on this computer", checked: !!log?.enabled,
        hint: "Nothing is sent by itself. Turning it off stops the log and deletes it.",
        onChange: async (on) => {
          await msg.attempt(() => run("problems.settings", { enabled: on }));
          void show();
        },
      }),
      settingRow("Report a problem", "A report opens in your browser as a public GitHub issue, and you press Submit yourself.",
        h("div", { class: "row wrap" },
          button("Open the log folder", () => void openLogFolder(msg)),
          button("Report a problem…", () => void reportProblem()))));
  }
  const el = pageEl("About Glossa", "A free, open-source Bible study app that works offline.", info, h("h3", {}, "Problems"), problems, msg.el);
  el.querySelector("h2")!.prepend(nibMark());
  return { el, show };
}
