// The interface shell: the left rail of places (shell/rail.ts), the main area, the right sidebar
// of study tools (views/sidebar.ts) and the slim right rail with its one toggle (shell/rightrail.ts). Places hold the views: Library (your library, Get Bibles, From Logos),
// Reader (reading, and its reading plans page), Documents (notes, sermons, lists, reports), Search and
// Settings (with Commands under Advanced). Every action in the views calls a registered command
// (api.ts); the shell itself only switches views.

import "./mobile";
import "./migrate-first";
import { bound, onEvent, run } from "./api";
import { biblesChanged } from "./bibles";
import { refreshConnections } from "./connectionentries";
import { SyncRunInfo, announceRuns } from "./syncaction";
import { applyInstalledThemes } from "./themes";
import { button, h } from "./dom";
import { closePopover } from "./popover";
import { flash } from "./listpicker";
import { onPhone } from "./phone";
import { closeMarking } from "./marking";
import { keepNativeMenuForWriting } from "./spellcheck";
import { helpContent, rail } from "./shell/rail";
import { phoneBar } from "./shell/phonebar";
import { DockSide, FULL_SCREEN_WHILE_DOCKED, dockFailText, otherSide } from "./shell/dockwords";
import { DockStrip, dockStrip } from "./shell/dockstrip";
import { openMenu } from "./shell/menu";
import { rightRail } from "./shell/rightrail";
import { PLACES, PlaceId, ReaderMode, isView, modeOfRoute, placeForKey, placeOf, readingRoute, viewKey, viewLabel } from "./shellwords";
import { applyTheme, loadPref, onPrefs, prefs, savePref, setNavigator, setPrefs, state } from "./state";
import { binView } from "./views/bin";
import { templatesView } from "./views/templates";
import { biblesView } from "./views/bibles";
import { fromLogosView } from "./views/fromlogos";
import { libraryView } from "./views/library";
import { listsView } from "./views/lists";
import { notesSectionView } from "./views/notes";
import { plansView } from "./views/plans";
import { readerView } from "./views/reader";
import { follow, openReport, reportView } from "./views/report";
import { startLocalApi } from "./localapi";
import { highlightsView } from "./highlightspanel";
import { searchFor, searchView } from "./views/search";
import { sermonsView } from "./views/sermons";
import { startSync } from "./syncstate";
import { startProblems } from "./problems";
import { startUpdates } from "./updates";
import { bootLibraryWindow } from "./librarywindow";
import { openInGrid } from "./document/open";
import { parseOpen, setWindowMode } from "./windowwords";
import { flushOpenDocs, activeDoc, reloadOpenDocs } from "./activedoc";
import { settingsView } from "./views/settings";
import { timelineView } from "./views/timeline";
import { sidebar } from "./views/sidebar";
import { WorkSide, workSide } from "./views/work";

interface View {
  el: HTMLElement;
  // again is true when the view asked for is the one already shown (its own link was clicked).
  show(again?: boolean): void | Promise<void>;
  focus?(): void;
  print?(): void; // Ctrl+P: print what the view has open
  drop?(paths: string[]): void;
  changed?(): void;
}

// "commands" is not a view of its own: it is the Commands page of Settings (#settings/commands).
const makers: Record<string, () => View> = {
  reader: readerView, plans: plansView,
  library: libraryView, bibles: biblesView, fromlogos: fromLogosView, timeline: timelineView,
  notes: notesSectionView, sermons: sermonsView, highlights: highlightsView, lists: listsView, reports: reportView, bin: binView, templates: templatesView,
  search: searchView, settings: settingsView,
};

const LAST_KEY = "glossa.shell.views";
const views = new Map<string, View>();
const main = h("main", { id: "main", tabindex: "-1" });
const placeNavs = new Map<PlaceId, { el: HTMLElement; links: Map<string, HTMLElement> }>();
// The view each place last showed, so going back to Documents returns to the same tab.
const last: Partial<Record<PlaceId, string>> = loadPref(LAST_KEY, {});
let current = "reader";
let theRail: ReturnType<typeof rail>;
let thePhoneBar: ReturnType<typeof phoneBar>;
let theSide: ReturnType<typeof sidebar> | undefined;
let workCol: WorkSide | null = null;

function view(id: string): View {
  let v = views.get(id);
  if (!v) {
    v = makers[id]();
    views.set(id, v);
    main.append(v.el);
  }
  return v;
}

// placeNav is the row of tabs at the top of a place whose views are tabs (the Library).
function placeNav(p: PlaceId): { el: HTMLElement; links: Map<string, HTMLElement> } | null {
  const place = PLACES.find((x) => x.id === p)!;
  if (!place.tabs) return null;
  let nav = placeNavs.get(p);
  if (!nav) {
    const links = new Map<string, HTMLElement>();
    const el = h("nav", { class: "place-tabs", "aria-label": place.label }, h("ul", {}, place.views.map((v) => {
      const a = h("a", { href: `#${v.id}` }, v.label);
      a.addEventListener("click", (e) => {
        e.preventDefault();
        show(v.id, true);
      });
      links.set(v.id, a);
      return h("li", {}, a);
    })));
    nav = { el, links };
    placeNavs.set(p, nav);
    main.prepend(el);
  }
  return nav;
}

function show(target: string, focus = false) {
  let [id, ...rest] = target.split("/");
  let sub = rest.join("/");
  if (id === "commands") [id, sub] = ["settings", "commands"];
  if (!makers[viewKey(id)]) [id, sub] = ["reader", ""];
  // Reader and Study are two places over one reading area. A route that only says "reader" goes to the one used last; "study"
  // and the Reader and Study icons name theirs, and showing one keeps it as the mode for the next time (and the next start).
  // A phone has room for one page at a time, so there the reading area is always the Reader.
  id = onPhone() && viewKey(id) === "reader" ? "reader" : readingRoute(id, prefs.reading.mode);
  const mode = modeOfRoute(id);
  if (mode) setReadingMode(mode);
  // An address inside a view (#sermons/<id>, #settings/model) is kept for the view to open.
  if (sub && !location.hash.startsWith(`#${id}/${sub}`)) history.replaceState(null, "", `#${id}/${sub}`);
  // Choosing Sermons or All notes itself (not an address change) while one item or folder is open means the whole list:
  // the address of the folder, tag or sermon is dropped, or the view would read it again and stay where it was.
  else if (!sub && (id === "sermons" || id === "notes") && focus && location.hash !== `#${id}`) history.replaceState(null, "", `#${id}`);
  else if (!sub && location.hash !== `#${id}` && !location.hash.startsWith(`#${id}/`)) history.replaceState(null, "", `#${id}`);
  closePopover();
  closeMarking();

  const place = placeOf(id);
  const key = viewKey(id);
  const v = view(key);
  const again = current === id;
  current = id;
  // Documents comes back to the folder or tag it showed.
  last[place.id] = (id === "notes" || id === "sermons") && sub ? `${id}/${sub}` : id;
  savePref(LAST_KEY, last);
  for (const [vid, x] of views) x.el.hidden = vid !== key;
  // Focus (reader.ts) hides the rail and sidebar only while the Reader is shown.
  if (id !== "reader") document.querySelector(".shell")?.removeAttribute("data-focus");
  // At phone width the study tools are a sheet over the page they were opened from, so another view puts them away.
  if (onPhone() && again === false && theSide?.isOpen()) theSide.toggle();
  const nav = placeNav(place.id);
  for (const [p, n] of placeNavs) n.el.hidden = p !== place.id;
  // Documents keeps its column of folders, tags and writing beside every one of its views.
  const inWork = place.id === "work";
  if (inWork && !workCol) {
    workCol = workSide((t) => show(t, true));
    main.prepend(workCol.el);
    void workCol.reload();
  }
  main.classList.toggle("with-work", inWork);
  main.classList.toggle("on-reports", id === "reports");
  if (workCol) {
    workCol.el.hidden = !inWork;
    if (inWork) workCol.setCurrent(id);
  }
  if (nav) for (const [lid, a] of nav.links) {
    if (lid === id) {
      a.setAttribute("aria-current", "page");
      const row = a.closest("ul");
      if (row && onPhone()) row.scrollLeft = a.offsetLeft - 16;
    }
    else a.removeAttribute("aria-current");
  }
  theRail.setContext(place.id, prefs.reading.mode);
  thePhoneBar.setContext(place.id);
  document.title = `${viewLabel(id)} · Glossa`;
  main.scrollTop = 0;
  void v.show(again);
  if (focus) (v.focus ? v.focus() : main.focus());
}

function setReadingMode(m: ReaderMode) {
  if (prefs.reading.mode !== m) setPrefs({ reading: { ...prefs.reading, mode: m } });
}

function goPlace(p: PlaceId, focus = true) {
  // The Reader icon means the Reader even when the last view was Study.
  if (p === "reader") setReadingMode("read");
  const place = PLACES.find((x) => x.id === p)!;
  const want = last[p];
  show(want && place.views.some((v) => v.id === want.split("/")[0]) ? want : place.views[0].id, focus);
}

// boot waits briefly for the desktop app's bindings, which are injected alongside the page.
function boot(tries = 10) {
  const app = document.getElementById("app")!;
  if (!bound() && tries > 0) {
    setTimeout(() => boot(tries - 1), 100);
    return;
  }
  if (!bound()) {
    app.replaceChildren(h("main", { class: "view standalone" },
      h("h1", {}, "Glossa"),
      h("p", {}, "This page is the Glossa desktop interface. Run it inside the Glossa app."),
      button("Try again", () => boot())));
    return;
  }
  // Glossa --window library shows only the Library (ADR 0026); the usual window goes on below.
  const api = bound()!;
  void (api.Mode ? api.Mode() : Promise.resolve("")).catch(() => "").then((m) => {
    setWindowMode(m);
    if (m === "library") bootLibraryWindow(app, libraryView);
    else bootMain(app);
  });
}

// The window runtime's full-screen calls (the desktop app only).
function wailsRuntime(): { WindowFullscreen?(): void; WindowUnfullscreen?(): void } | undefined {
  return (window as unknown as { runtime?: { WindowFullscreen?(): void; WindowUnfullscreen?(): void } }).runtime;
}

function bootMain(app: HTMLElement) {
  const shell = h("div", { class: "shell" });
  theRail = rail(shell, {
    go: (p) => goPlace(p),
    search: (q, tab) => searchFor(q, tab),
    settings: (page) => show(page ? `settings/${page}` : "settings", true),
    menu: (anchor) => openMenu(anchor, {
      dock: bound()?.Dock ? (s) => void dock(s) : undefined,
      onTop: bound()?.SetOnTop ? { get: () => onTop, set: (on) => void setOnTop(on) } : undefined,
      fullScreen: wailsRuntime()?.WindowFullscreen ? { get: () => fullScreen, set: (on) => void setFullScreen(on), blocked: docked ? FULL_SCREEN_WHILE_DOCKED : undefined } : undefined,
      print: () => views.get(viewKey(current))?.print?.(),
      report: () => (state.parsed ? () => openReport("passage", state.parsed!.osis) : null),
      settings: () => show("settings", true),
      commands: () => show("settings/commands", true),
      help: () => theRail.openHelp(),
    }),
  });
  const side = theSide = sidebar();
  const settings = (page?: string) => show(page ? `settings/${page}` : "settings", true);
  thePhoneBar = phoneBar({ go: (p) => goPlace(p, p === "search"), // elsewhere the focus would open the keyboard
    settings, studyTools: () => side.open(),
    makeReader: () => { if (!views.has("reader")) view("reader").el.hidden = true; }, help: () => helpContent({ settings }) });
  document.addEventListener("glossa:study-tools", () => side.toggle());
  shell.append(theRail.edge, theRail.reveal, theRail.el, main, side.el, rightRail(() => side.toggle()), thePhoneBar.el);
  app.replaceChildren(shell);
  setNavigator((id) => show(id));
  onPrefs(() => theRail.setContext(placeOf(current).id, prefs.reading.mode));
  // The sidebar's close button hands the keyboard back to the page.
  document.addEventListener("glossa:sidebar-closed", () => main.focus());

  // Dock to side (app/dock.go, shell/dockstrip.ts): the window becomes a narrow notes strip at a screen edge. The rail,
  // sidebar and pages are hidden while it is, and Undock brings back the view you were in. Nothing here is saved, so a
  // start after closing while docked opens as a full window.
  let strip: DockStrip | null = null;
  let docked: DockSide | null = null;
  let onTop = false;
  let onTopBefore = false;
  // Full screen (F11, Menu > Full screen) uses the window runtime; leaving it brings back the earlier window. It is not
  // offered while docked, and docking from full screen leaves full screen first.
  let fullScreen = false;
  async function setFullScreen(on: boolean) {
    const rt = wailsRuntime();
    if (!rt?.WindowFullscreen) return;
    if (on && docked) {
      flash(FULL_SCREEN_WHILE_DOCKED + ".");
      return;
    }
    try {
      if (on) rt.WindowFullscreen();
      else rt.WindowUnfullscreen?.();
      fullScreen = on;
    } catch (err) {
      console.error("full screen:", err);
      flash("Could not change full screen.");
    }
  }
  async function setOnTop(on: boolean) {
    try {
      await bound()!.SetOnTop!(on);
      onTop = on;
      strip?.paintOnTop();
    } catch (err) {
      console.error("keep on top:", err);
    }
  }
  async function dock(s: DockSide) {
    const api = bound();
    if (!api?.Dock) return;
    const first = docked === null;
    // The note being written goes into the strip first; what is open is saved so the strip works from what is on screen.
    const open = first ? activeDoc() : null;
    const openId = open?.kind === "note" ? open.id() : null;
    if (first) await flushOpenDocs();
    if (fullScreen) await setFullScreen(false);
    try {
      await api.Dock(s);
    } catch (err) {
      // The window is as it was (app/dock.go undoes what it started); say what failed.
      console.error("dock:", err);
      flash(dockFailText(err));
      return;
    }
    closePopover();
    docked = s;
    if (!first) {
      strip?.setSide(s);
      return;
    }
    onTopBefore = onTop;
    onTop = true;
    strip = dockStrip({ side: s, openId, onSwap: () => void dock(otherSide(docked!)), onUndock: () => void undock(), onTop: { get: () => onTop, set: (on) => void setOnTop(on) } });
    shell.append(strip.el);
    shell.classList.add("docked");
  }
  async function undock() {
    const s = strip;
    if (!s || !docked) return;
    const ids = await s.destroy();
    s.el.remove();
    strip = null;
    docked = null;
    shell.classList.remove("docked");
    try {
      await bound()?.Undock?.();
    } catch (err) {
      console.error("undock:", err);
      flash(dockFailText(err, true));
    }
    onTop = onTopBefore;
    void reloadOpenDocs(ids.map((id) => ({ kind: "note", item_id: id })));
    main.focus();
  }

  document.addEventListener("keydown", (e) => {
    const ctrl = e.ctrlKey || e.metaKey;
    if (e.altKey && !ctrl && /^[0-9]$/.test(e.key)) {
      const p = placeForKey(e.key);
      if (e.key === "0") {
        e.preventDefault();
        theRail.focus();
      } else if (p) {
        e.preventDefault();
        goPlace(p);
      }
      return;
    }
    // Ctrl+P prints the open item (the Reader's selected pane, an open note or sermon). Where there is nothing
    // to print nothing opens; the window's own print is never reached (it blocks the window).
    if (ctrl && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "p") {
      const taken = e.defaultPrevented; // a pane that can print has already printed
      e.preventDefault();
      if (!taken) views.get(viewKey(current))?.print?.();
      return;
    }
    if (e.key === "F11" && !ctrl && !e.altKey && !e.shiftKey) {
      if (wailsRuntime()?.WindowFullscreen) {
        e.preventDefault();
        void setFullScreen(!fullScreen);
      }
      return;
    }
    if (e.key === "F6" && !ctrl && !e.altKey) {
      e.preventDefault();
      theRail.focus();
    } else if (ctrl && e.key.toLowerCase() === "l") {
      e.preventDefault();
      show("reader", true);
    } else if (ctrl && e.key === ",") {
      e.preventDefault();
      show("settings", true);
    } else if (ctrl && e.key === ".") {
      e.preventDefault();
      side.toggle();
      if (side.isOpen()) side.el.querySelector<HTMLElement>("[role=tab][aria-selected=true]")?.focus();
    } else if (e.key === "Escape" && side.isOpen() && side.el.contains(document.activeElement) && onPhone()) {
      // At phone width the sidebar is a sheet over the page, so Escape closes it.
      side.toggle();
      main.focus();
    }
  });
  // Links in reports and saved notes are app addresses such as #passage/Rom.8.28 (views/report.ts).
  window.addEventListener("hashchange", () => {
    if (location.hash.slice(1).split("/")[0] === "reader") setReadingMode("read"); // a link to #reader names the Reader
    if (!follow(location.hash)) show(location.hash.slice(1));
  });
  // Files and folders dropped on the window are added to the library.
  onEvent("files:dropped", (paths) => {
    if (!Array.isArray(paths) || paths.length === 0) return;
    show("library");
    view("library").drop?.(paths as string[]);
  });
  // The library window asked for a book to be opened here (ADR 0026).
  onEvent("window:open", (payload) => {
    const r = parseOpen(payload);
    if (!r) return;
    show(r.mode === "study" ? "study" : "reader", true);
    openInGrid(r.spec);
  });
  onEvent("library:changed", () => {
    views.get("library")?.changed?.();
    void biblesChanged();
  });
  // A Bible installed from the command line or another window shows when you come back.
  window.addEventListener("focus", () => void biblesChanged());
  void startUpdates();
  startProblems();
  startLocalApi({
    // Another app asked to open a place: use the same routes as a link inside Glossa.
    address: (a) => {
      if (follow(a)) return;
      if (location.hash === a) show(a.slice(1));
      else location.hash = a;
    },
    search: (q) => searchFor(q),
  });
  void startSync();
  void applyInstalledThemes();
  void refreshConnections();
  // Once when Glossa opens, each ready connection whose switch is on syncs, in the background: it never delays
  // start and never opens a dialog, and ends with one summary notice for each.
  void run<{ runs: SyncRunInfo[] }>("connect.sync.start").then((r) => announceRuns(r.runs)).catch(() => {});
  const start = location.hash.slice(1);
  if (!follow(location.hash)) show(start && isView(start.split("/")[0]) ? start : "reader");
}

// The theme is set before the first paint, so a Light choice never flashes dark.
applyTheme();
keepNativeMenuForWriting();
onPrefs(applyTheme);
window.addEventListener("load", () => boot());
