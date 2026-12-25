// A sermon, lesson or Bible study as a page: the note page's layout (title, a slim toolbar, the
// text) with its properties under the title (passage, date preached, theme, kind). Its outline is
// the text's headings, shown by the editor's strip at the right edge as in notes; Ctrl+] and Ctrl+[
// make a heading a sub-point and back. The headings are saved as the outline too (document.update's
// points), for export. Outlines from before are added to the text as headings the first time a
// sermon opens.

import { saveAsTemplate } from "./templates";
import { Message, Ref, run } from "./api";
import { button, clear, h } from "./dom";
import {
  actionsMenu, calendarPopover, docChip, pageHead, quotePopover, refPopover, saveIndicator, titleBox, verseRefPopover,
} from "./docpage";
import { preachedChip } from "./docwords";
import type { RichEditor } from "./editor";
import { offerUndo } from "./deletenotice";
import { parseMarkdown } from "./editor/markdown";
import { icon } from "./icons";
import { openPopover, closePopover } from "./popover";
import { openExport } from "./printexport";
import { registerDoc } from "./activedoc";
import { DocKind, KIND_NAME, migrateOutline, pointsOf, untitled } from "./sermonwords";
import type { SermonDoc } from "./views/sermons";
import { folderName, loadFolders, moveMenu, onWorkChanged, workChanged } from "./work";
import { deleteSermon } from "./views/notes";
import { editorInserts } from "./insertpop";
import { citeStyleMenu } from "./citepicker";
import { connectionMenu, watchMenu } from "./connectionentries";
import { SpeechSource, SpeechUnit, blockUnits, speaking, stopIf, toggleReading } from "./readaloud";

const SAVE_AFTER = 1000;

export interface SermonPageOptions {
  id: string;
  home?: Node; // the way back, as the first crumb
  fresh?: boolean; // just made: the title takes the keyboard
  more?: [string, () => void][];
  onSaved?(d: SermonDoc): void;
  onDeleted?(): void;
}

export interface SermonPage {
  el: HTMLElement;
  focus(): void;
  flush(): Promise<void>;
  destroy(): void;
  doc(): SermonDoc | null;
  print(): void; // Print or save for this sermon
  speech: SpeechSource; // Read aloud (readaloud.ts)
}

const FOLD_KEY = "glossa.sermon.props.folded";

export function sermonPage(o: SermonPageOptions): SermonPage {
  const msg = new Message();
  const status = saveIndicator();
  const crumbs = h("span", { class: "crumb-path" });
  const printBtn = button("", () => { if (d) openExport({ title: d.title || untitled(d.kind), sources: [{ kind: "document", id: d.id }] }); },
    { class: "ghost-btn", "aria-label": "Print or save", title: "Print, or save as PDF, Word, a web page or Markdown (Ctrl+P)" });
  printBtn.append(icon("print"));
  const props = h("dl", { class: "page-props", id: `props-${Math.random().toString(36).slice(2, 8)}` });
  const fold = h("button", { type: "button", class: "props-fold", "aria-controls": props.id, "aria-expanded": "true" });
  const propsHost = h("div", { class: "props-host" }, fold, props);
  let folded = false;
  const edHost = h("div", { class: "page-text", "aria-busy": "true" });
  const tbox = titleBox({ value: "", placeholder: "Untitled sermon", label: "Title", onInput: (v) => { title = v; changed(); }, onEnter: () => editor?.focus(), onTab: () => editor?.focus("start") });
  const page = h("article", { class: "doc-page sermon-page", "aria-label": "Sermon" },
    pageHead({ crumbs: [crumbs], title: tbox.el, status: status.el, extra: [printBtn], menu: (b) => menu(b), menuLabel: "Sermon actions" }),
    msg.el, propsHost, edHost);
  const el = h("div", { class: "sermon-layout" }, page);

  let d: SermonDoc | null = null;
  let editor: RichEditor | null = null;
  let title = "";
  let passages: Ref[] = []; // the sermon's passages, in order
  let timer = 0;
  let dirty = false;
  let saving: Promise<void> | null = null;
  let alive = true;
  let editingTheme = false;


  function renderCrumbs() {
    const sep = () => h("span", { class: "crumb-sep", "aria-hidden": "true" }, "›");
    const where = h("span", { class: "crumb" }, d?.folder_id ? folderName(d.folder_id) || "Folder" : "Sermons");
    clear(crumbs, o.home ?? h("span", { class: "crumb" }, "Documents"), sep(), where);
  }

  // Properties ------------------------------------------------------------------------------------

  function renderProps() {
    if (!d) return;
    const doc = d;
    const row = (label: string, ...value: Node[]) => [h("dt", {}, label), h("dd", {}, value)];
    const chips: Node[] = passages.map((r, i) => docChip({ kind: "verse", label: [h("span", { class: "star", "aria-hidden": "true" }, "✦"), r.display],
      title: "Change this passage", onClick: (b) => editPassage(b, i), removeLabel: `Remove ${r.display}`,
      onRemove: () => removePassage(i) }));
    chips.push(docChip({ kind: "add", label: passages.length ? "+" : "+ passage", title: passages.length ? "Add another passage" : "Choose the passage",
      onClick: (b) => editPassage(b, -1) }));
    const passageChip = h("span", { class: "passage-chips" }, chips);
    const preached = docChip({ kind: doc.preached_on ? "plain" : "add", label: [icon("calendar"), preachedChip(doc.preached_on)], title: "When it was preached or taught",
      onClick: (b) => calendarPopover(b, { value: doc.preached_on ?? "", noneText: "Not preached yet", onPick: (iso) => setFact({ preached_on: iso }) }) });
    let theme: Node;
    if (editingTheme) {
      const input = h("input", { type: "text", class: "inline-chip", value: doc.theme ?? "", maxlength: "200", placeholder: "e.g. Assurance", "aria-label": "Theme" });
      let done = false;
      const finish = (keep: boolean) => {
        if (done) return;
        done = true;
        editingTheme = false;
        if (keep && input.value.trim() !== (doc.theme ?? "")) setFact({ theme: input.value.trim() });
        else renderProps();
        props.querySelector<HTMLElement>("[data-prop=theme]")?.focus();
      };
      input.addEventListener("keydown", (e) => {
        if (e.key === "Enter") { e.preventDefault(); finish(true); }
        if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); finish(false); }
      });
      input.addEventListener("blur", () => finish(true));
      theme = input;
      queueMicrotask(() => input.select());
    } else {
      theme = docChip({ kind: doc.theme ? "plain" : "add", label: doc.theme || "+ theme", title: "The theme or topic, in a few words",
        onClick: () => { editingTheme = true; renderProps(); } });
      (theme as HTMLElement).dataset.prop = "theme";
    }
    const kind = docChip({ kind: "plain", label: [KIND_NAME[doc.kind] ?? "Sermon", icon("chevron")], title: "Sermon, lesson or Bible study",
      onClick: (b) => openPopover(b, h("div", { class: "menu-list kind-menu" }, (["sermon", "lesson", "study"] as DocKind[]).map((k) =>
        button(KIND_NAME[k], () => { if (k !== doc.kind) setFact({ kind: k }); }, { class: k === doc.kind ? "on" : "", "aria-checked": String(k === doc.kind) }))),
      { label: "Kind", menu: true }) });
    drawFold(doc);
    clear(props, row(passages.length > 1 ? "Passages" : "Passage", passageChip), row("Preached", preached), row("Theme", theme), row("Kind", kind));
  }

  // The fold button: unfolded it says "Details"; folded it is one line of chips, such as
  // "Psalms 84 · Sun 15 Nov 2026 · Sermon". The choice is remembered on this device.
  function drawFold(doc: SermonDoc) {
    props.hidden = folded;
    fold.setAttribute("aria-expanded", String(!folded));
    fold.title = folded ? "Show the details" : "Fold the details into one line";
    const parts = folded
      ? [passages.map((r) => r.display).join(" · "), doc.preached_on ? preachedChip(doc.preached_on) : "", doc.theme, KIND_NAME[doc.kind] ?? "Sermon"].filter((x): x is string => !!x)
      : [];
    clear(fold, h("span", { class: "props-arrow", "aria-hidden": "true" }, icon("chevron")),
      folded ? parts.map((x) => h("span", { class: "props-chip" }, x)) : h("span", { class: "props-label" }, "Details"));
  }

  fold.addEventListener("click", () => {
    folded = !folded;
    try { localStorage.setItem(FOLD_KEY, folded ? "1" : "0"); } catch { /* not remembered */ }
    if (d) drawFold(d);
  });

  function removePassage(i: number) {
    const was = passages[i];
    passages = passages.filter((_, k) => k !== i);
    setFact({});
    props.querySelector<HTMLElement>(".passage-chips .chip-add")?.focus();
    offerUndo(msg, `Removed ${was.display}.`, () => { passages = [...passages.slice(0, i), was, ...passages.slice(i)]; setFact({}); msg.clear(); });
  }

  // editPassage changes passage i, or adds one when i is -1.
  function editPassage(b: HTMLElement, i: number) {
    const cur = i >= 0 ? passages[i] : undefined;
    refPopover(b, {
      title: i >= 0 ? "Change passage" : "Add a passage", value: cur?.display ?? "", action: cur ? "Change" : "Add",
      onSave: (r) => { passages = i >= 0 ? passages.map((x, k) => (k === i ? r : x)) : [...passages, r]; setFact({}); },
    });
  }

  // setFact saves one property at once, with whatever else is waiting.
  function setFact(p: Record<string, string>) {
    if (!d) return;
    Object.assign(d, p);
    if (p.kind) tbox.el.dataset.placeholder = untitled(p.kind as DocKind);
    renderProps();
    dirty = true;
    void save();
  }

  // Saving ----------------------------------------------------------------------------------------

  function changed() {
    dirty = true;
    status.set("dirty");
    clearTimeout(timer);
    timer = window.setTimeout(() => void save(), SAVE_AFTER);
  }

  async function save(): Promise<void> {
    clearTimeout(timer);
    if (saving) await saving;
    if (!dirty || !d) return;
    dirty = false;
    status.set("saving");
    const doc = d;
    const body = editor?.getMarkdown() ?? doc.body;
    saving = (async () => {
      const before = doc.title;
      const got = await msg.attempt(() => run<SermonDoc>("document.update", {
        id: doc.id, title, kind: doc.kind, passages: passages.map((r) => r.display), preached_on: doc.preached_on ?? "", theme: doc.theme ?? "",
        body, points: pointsOf(parseMarkdown(body)),
      }));
      if (!got) {
        dirty = true;
        status.set("error");
        return;
      }
      Object.assign(doc, got);
      status.set("saved", got.updated_at);
      if (got.title !== before) workChanged();
      o.onSaved?.(got);
    })();
    await saving;
    saving = null;
  }

  // reloadFromSaved shows what is saved now (a sync changed it): the title, details and text.
  async function reloadFromSaved() {
    if (!d || !alive) return;
    const got = await msg.attempt(() => run<SermonDoc>("document.get", { id: d!.id }));
    if (!got || !alive || dirty) return;
    Object.assign(d, got);
    title = got.title === untitled(got.kind) && !got.body ? "" : got.title;
    passages = (got.passages?.length ? got.passages : got.passage ? [got.passage] : [])
      .map((r) => ({ display: r.display, osis: r.osis, start: r.start, end: r.end }));
    tbox.set(title);
    status.set("saved", got.updated_at);
    renderProps();
    editor?.setMarkdown(got.body);
  }

  // The menu --------------------------------------------------------------------------------------

  // Another place filed this sermon, or took it out of its folder (or renamed the folder): the crumbs follow.
  let shownFolder = "";
  async function followFolder() {
    if (!d || !alive) return;
    await loadFolders().catch(() => []);
    const got = await run<SermonDoc>("document.get", { id: d.id }).catch(() => null);
    if (!got || !alive || !d) return;
    d.folder_id = got.folder_id;
    const now = `${d.folder_id ?? ""}|${folderName(d.folder_id)}`;
    if (now === shownFolder) return;
    shownFolder = now;
    renderCrumbs();
  }
  const stopWork = onWorkChanged(() => void followFolder());

  async function moveTo(b: HTMLElement) {
    if (!d) return;
    await loadFolders();
    moveMenu(b, msg, { kind: "sermon", id: d.id, title: d.title || untitled(d.kind), folder_id: d.folder_id });
  }

  const conn = connectionMenu("sermon");

  // menu opens at once from what is known, then asks again: when a connection was turned on or paired since,
  // the entries are added without reopening the page.
  function menu(b: HTMLElement) {
    const id = d?.id ?? null;
    const before = conn.signature(id);
    buildMenu(b);
    watchMenu("sermon", id, () => buildMenu(b));
    void conn.refresh(id).then(() => {
      if (conn.signature(id) !== before && document.querySelector(".popover")) { closePopover(true); buildMenu(b); }
    });
  }

  // Read aloud: the title, then each paragraph, heading and list item of the text, in order. The details
  // above the text and the outline strip are not part of the text and are not read; sermons have no kind of
  // block that is not spoken.
  const speech: SpeechSource = {
    el,
    label: "this sermon",
    nothing: () => "Write something first: there is nothing in this sermon to read aloud.",
    units() {
      const out: SpeechUnit[] = [];
      const t = tbox.value().trim();
      if (t) out.push({ el: tbox.el, kind: "heading", text: t });
      const root = edHost.querySelector("[contenteditable]") ?? edHost;
      return [...out, ...blockUnits(root)];
    },
  };

  function buildMenu(b: HTMLElement) {
    actionsMenu(b, "Sermon actions", [
      ...(o.more ?? []),
      ["Move to folder…", () => void moveTo(b)],
      ["Citation style…", () => setTimeout(() => { if (d) void citeStyleMenu(b, d.id, () => editor?.refreshCites(true), (w) => msg.info(w)); }, 0)],
      ...conn.entries(d?.id ?? null, msg, save),
      [speaking(speech) ? "Stop reading aloud" : "Read aloud", () => (speaking(speech) ? stopIf(speech) : void toggleReading(speech))],
      ["Save as a template…", () => setTimeout(() => saveAsTemplate(b, msg, "sermon", title, editor?.getMarkdown() ?? ""), 0)],
      ["Print or export…", () => printBtn.click()],
      "-",
      ["Delete", () => void remove(), "danger"],
    ]);
  }

  async function remove() {
    if (!d) return;
    clearTimeout(timer);
    await save();
    dirty = false;
    await deleteSermon(msg, d);
    o.onDeleted?.();
  }

  // Opening ---------------------------------------------------------------------------------------

  async function start() {
    await loadFolders().catch(() => []);
    const got = await msg.attempt(() => run<SermonDoc>("document.get", { id: o.id }));
    if (!got || !alive) return;
    d = got;
    shownFolder = `${got.folder_id ?? ""}|${folderName(got.folder_id)}`;
    void conn.refresh(got.id);
    try { folded = !o.fresh && localStorage.getItem(FOLD_KEY) === "1"; } catch { folded = false; }
    title = got.title === untitled(got.kind) && o.fresh ? "" : got.title;
    passages = (got.passages?.length ? got.passages : got.passage ? [got.passage] : [])
      .map((r) => ({ display: r.display, osis: r.osis, start: r.start, end: r.end }));
    tbox.set(title);
    tbox.el.dataset.placeholder = untitled(got.kind);
    status.set("saved", got.updated_at);
    renderCrumbs();
    renderProps();
    // An outline from before becomes headings in the text, once.
    let body = got.body;
    const missing = migrateOutline(got.points, parseMarkdown(body));
    if (missing) body = body.trim() ? `${body.trimEnd()}\n\n${missing}` : missing;
    const { createEditor } = await import("./editor");
    if (!alive) return;
    edHost.removeAttribute("aria-busy");
    editor = createEditor(edHost, {
      markdown: got.body, placeholder: "Write here, or type / to insert", label: "Text of the sermon or lesson",
      onChange: changed, foldKey: got.id,
      onVerseRef: verseRefPopover,
      ...editorInserts({
        say: (w) => msg.info(w), passage: () => passages[0]?.display ?? "", self: () => d?.id,
        quote: (anchor) => quotePopover(anchor, passages[0]?.display ?? "", (md) => editor?.insertMarkdown(md)),
      }),
    });
    if (missing) {
      editor.setMarkdown(body);
      changed();
    }
    if (o.fresh) tbox.focus();
    unregister = registerDoc({ kind: "sermon", el, id: () => d?.id ?? null, title: () => title || untitled(d?.kind ?? "sermon"), insert: (md) => editor?.insertMarkdown(md), text: () => editor?.getMarkdown() ?? "", flush: save, reload: async () => { if (!dirty) await reloadFromSaved(); } });
  }
  let unregister = () => {};

  const onUnload = () => void save();
  window.addEventListener("beforeunload", onUnload);
  el.addEventListener("keydown", (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
      e.preventDefault();
      dirty = true;
      void save();
    }
  });
  renderCrumbs();
  void start();

  return {
    el,
    doc: () => d,
    print: () => printBtn.click(),
    speech,
    focus: () => (title ? editor?.focus() : tbox.focus()),
    flush: save,
    destroy() {
      alive = false;
      stopIf(speech);
      unregister();
      stopWork();
      window.removeEventListener("beforeunload", onUnload);
      void save().finally(() => {
        editor?.destroy();
        editor = null;
      });
    },
  };
}
