// A Bible passage, drawn for one pane: one Bible or several side by side, with verse selection,
// highlights, notes and lists. The pane's place box is the passage box with previous and next
// chapter. Selecting text, or verse numbers, shows the marking toolbar (marking.ts); a word is
// looked up on Alt+click (lookup.ts). Words look like plain text unless Settings → Reading →
// "Show tagged words" is on.

import { onPhone } from "../phone";
import { Highlight, ListEntry, Message, Module, Ref, ReverseOriginal, ReverseResult, SavedList, run } from "../api";
import { biblesChanged, onBibles } from "../bibles";
import { bibleBooks as bibleTypedBooks, bookRows, openAt } from "../biblebooks";
import { farFrom, neighbourIn, readingAt } from "../biblescrollwords";
import { button, clear, h } from "../dom";
import {
  Book, Column, Verse, alignColumns, chapterRef, markSegments, neighbourChapters, selectionRuns, verseParts, verseRangeText,
} from "../helpers";
import { icon } from "../icons";
import { addToList } from "../listpicker";
import { bibleTitle, booksOf, canRemove, groupBooks, matchBooks, pickBible, toggleBible } from "../bibletabwords";
import { renderMarkup } from "../markup";
import { chapterOsis, chapterToggle } from "../chapterwords";
import { closePopover, togglePopover } from "../popover";
import { openExport } from "../printexport";
import { lookUpCard, wordInfo } from "../lookup";
import { attachMarking } from "../marking";
import { hlClasses, replaced, styleOf } from "../markingwords";
import { onPrefs, prefs, setModules, state } from "../state";
import { installFlow } from "../views/bibles";
import { searchFor } from "../views/search";
import { sidebar } from "../views/sidebar";
import { attachContextMenu, selectedIn } from "./contextmenu";
import { chapterGrid, contentsPopover } from "./contentspop";
import { ILMode, KNOWN_OVERS, ListedWords, columnsOf, listedOf, modeOf, noListed, tabFor } from "../ilwords";
import { ilPane, originalPicker } from "./ilpane";
import {
  LINES_EVENT, WordActions, applyKnown, chosenEdition, chosenKnown, chosenLines, keepEdition, keepKnown, keepLines, reverseNodes, runNodes, showLines, wordMenu, wordsOfStack,
} from "./interlinear";
import {
  EDITION_LABELS, Edition, ILKind, LineKey, ORIGINALS, OriginalItem, editionFor, kindOf, lineAvailable, lineKeys, lineLabel, linesFor, missingOriginals, originalChoices, originalFor, readingDiffers,
  chosenOriginal, isRtl, reverseParams, withOriginal, reinstallParams, scriptLang, spokenGloss, taggedBibles, whyNot, withLine,
} from "../interlinearwords";
import { DocHost, DocView, bibleBooks, bibleModules } from "./view";
import { SpeechSource, SpeechUnit, speaking, speechRedrawn, stopIf, textOfElement } from "../readaloud";
import { NodeLike, QuotePart, VerseRange, cpLength, nodeAt, paintFor, partsOf, pointOf, tidyRange, verseTextOf } from "../verserange";

interface Hit { id: number; module: string; ref: string; text: string; snippet?: string }

const FIND_LIMIT = 30;

function iconButton(name: string, label: string, onclick: (e: Event) => void, attrs: Record<string, unknown> = {}): HTMLButtonElement {
  return h("button", { type: "button", class: "icon-btn", "aria-label": label, title: label, ...attrs, onclick }, icon(name));
}

export function bibleDoc(host: DocHost): DocView {
  const msg = new Message();
  const side = sidebar();
  const input = h("input", { type: "search", value: host.ref(), autocomplete: "off", spellcheck: "false", class: "place-input",
    placeholder: "e.g. John 3:16 or Rom 8", "aria-label": "Passage", "aria-keyshortcuts": "Control+L" });
  const prev = iconButton("prev", "Previous chapter", () => step("prev"), { disabled: true, title: "Previous chapter (Alt+←)" });
  const next = iconButton("next", "Next chapter", () => step("next"), { disabled: true, title: "Next chapter (Alt+→)" });
  // Back returns from a jump (a reference followed, a search result, a passage typed); stepping a chapter is not one.
  const trail: string[] = [];
  let noTrail = ""; // the passage a chapter step or Back is going to
  const back = button("Back", () => {
    const to = trail.pop();
    if (!to) return;
    noTrail = to;
    showBack();
    void go(to);
  }, { class: "link small passage-back", hidden: true });
  function showBack() {
    const to = trail[trail.length - 1];
    back.hidden = !to;
    if (!to) return;
    back.title = `Back to ${to}`;
    back.setAttribute("aria-label", `Back to ${to}`);
  }
  const placeBox = h("form", { class: "passage-box" }, back, prev, input, next);
  // On a phone the passage is chosen from the books and chapters, with a box to type in there, so the keyboard stays away.
  if (onPhone()) {
    input.readOnly = true;
    input.setAttribute("aria-haspopup", "dialog");
    input.addEventListener("click", () => openPassage(input));
  }
  placeBox.addEventListener("submit", (e) => {
    e.preventDefault();
    void go(input.value);
  });
  const text = h("article", { class: "bible-text doc-text", tabindex: "-1", "aria-label": "Bible text" });
  const picker = h("div", { class: "module-picker", role: "group", "aria-label": "Bibles to show" });
  const bookBox = h("div");
  // The list of Bibles opens from the version part of this pane's tab (document/studygrid.ts).
  const openBibles = (anchor: HTMLElement) => {
    void loadBooks();
    togglePopover(anchor, () => h("div", { class: "pop-body" },
      h("h2", { class: "pop-title" }, "Bibles to show"),
      h("p", { class: "hint" }, "Click a Bible to read it. Press ＋ to read it beside the others, and ✓ to take it away again."),
      picker, bookBox), { label: "Bibles to show", side: "below" });
  };
  const loadBooks = async () => {
    const bs = await bibleTypedBooks();
    clear(bookBox, bs.length ? bookRows(bs, (b) => { closePopover(); void openAt(b, host.ref(), msg); }) : null);
  };
  // Interlinear: the lines to show, and the prompt to reinstall an old STEPBible text (see ilBar below).
  const ilBar = h("div", { class: "il-bar", role: "group", "aria-label": "Interlinear lines", hidden: true });
  // What the Interlinear button says when the Hebrew and Greek texts are not installed, and the offer to get them.
  const offer = h("div", { class: "il-offer", role: "region", "aria-label": "Interlinear data", hidden: true });
  const el = h("div", { class: "doc doc-bible" }, msg.el, offer, ilBar, text);

  const words = { onRef: (osis: string) => void go(osis) };
  let modules: Module[] = [];
  let loaded = false;
  let markLoaded: () => void = () => {};
  const loading = new Promise<void>((done) => { markLoaded = done; });
  let books: Book[] = [];
  let parsed: Ref | null = null;
  let neighbours: { prev: string | null; next: string | null } = { prev: null, next: null };
  // Verses are selected and highlighted by their English-numbered ID (base_id), so a highlight shows
  // in every Bible that has those verses, whatever its own numbering.
  const selected = new Set<number>();
  let shown: number[] = [];
  let highlights: Highlight[] = [];
  const history: string[] = [];
  let seq = 0;
  let wanted: string | null = null;
  let alive = true;
  // The whole chapter is shown instead of the verses asked for (this pane only; reset on a new passage).
  let expanded = false;
  let expandedFor = "";
  let chapter: { ref: string; start: number; end: number } | null = null;
  // Continuous scrolling: one Bible shown by whole chapters keeps the chapter before and the chapter after loaded as the pane
  // nears either end (the way a book's sections do, document/bookscroll.ts), and lets far chapters go. The pane's passage
  // follows the chapter being read.
  let scrolling = false;
  const ends = { prev: false, next: false }; // nothing more to load that way
  let chunksEl: HTMLElement | null = null; // the loaded chapters, in order
  let reading: HTMLElement | null = null; // the chapter being read
  let growP: Promise<void> | null = null;
  let scroller: HTMLElement | null = null;
  let unbind: () => void = () => {};
  let lastTop = 0;
  let frame = 0;
  let drawnFor = ""; // the passage last drawn, so a new one starts at the top and a redraw of the same one stays put

  function chosen(): string[] {
    const want = host.tab().modules?.length ? host.tab().modules! : state.modules;
    const ids = want.filter((m) => modules.some((x) => x.id === m));
    return ids.length || !modules.length ? ids : [modules[0].id];
  }

  async function go(ref: string) {
    ref = ref.trim();
    if (!ref) return;
    const p = await msg.attempt(() => run<Ref>("verse.parse", { ref }));
    if (!p || !alive) return;
    // The chapter being read is already the pane's passage: going to it is going to its top.
    if (scrolling && parsed?.display === p.display && p.start === parsed.start && p.end === parsed.end) {
      const at = chunkList().find((e) => e.dataset.display === p.display);
      const sc = bind();
      if (at && sc) return void (sc.scrollTop += at.getBoundingClientRect().top - sc.getBoundingClientRect().top - 4);
    }
    if (parsed && parsed.display !== p.display) history.unshift(parsed.display);
    history.splice(20);
    host.go(p.display);
  }

  async function read(ref: string) {
    const n = ++seq;
    wanted = ref;
    input.value = ref;
    if (!ref) return void (scrolling = false, chunksEl = null, clear(text, h("p", { class: "empty" }, "Type a passage in the box above.")));
    const p = await msg.attempt(() => run<Ref>("verse.parse", { ref }));
    if (!p || n !== seq || !alive) return;
    if (parsed && parsed.display !== p.display && p.display !== noTrail) {
      trail.push(parsed.display);
      trail.splice(0, trail.length - 20);
      showBack();
    }
    noTrail = "";
    parsed = p;
    input.value = p.display;
    if (p.display !== expandedFor) expanded = false;
    const co = chapterOsis(p, books);
    chapter = null;
    if (co) {
      const c = await run<Ref>("verse.parse", { ref: co }).catch(() => null);
      if (n !== seq || !alive) return;
      if (c) chapter = { ref: c.osis, start: c.start, end: c.end };
    }
    neighbours = books.length ? neighbourChapters(p.start, books) : { prev: null, next: null };
    prev.disabled = !neighbours.prev;
    next.disabled = !neighbours.next;
    const ids = chosen();
    selected.clear();
    updateSelbar();
    const names = ids.map((id) => modules.find((m) => m.id === id)?.abbreviation || id);
    const title = bibleTitle(names, p.display);
    if (host.tab().title !== title) host.update({ title });
    if (ids.length === 0) {
      shown = [];
      scrolling = false;
      chunksEl = null;
      drawBar();
      clear(text, h("p", { class: "empty" }, modules.length
        ? "Choose a Bible to read this passage: click the Bible name on this tab."
        : ["No Bibles are installed yet. ", h("a", { href: "#bibles" }, "Get Bibles")]));
      return;
    }
    // One Bible, whole chapters: the chapter can be read on from (continuous scrolling).
    const whole = ids.length === 1 && !!chapter && (expanded || (p.start === chapter.start && p.end === chapter.end));
    await loadHighlights([whole && chapter ? chapter.ref : p.osis]);
    const r = await msg.attempt(() => run<{ ref: string; columns: Column[] }>("bible.parallel", { modules: ids, ref: expanded && chapter ? chapter.ref : p.osis, markup: true }));
    if (!r || n !== seq || !alive) return;
    reverseData.clear();
    listedLoaded = false;
    if (ids.length === 1) {
      await fetchReverse(ids[0], expanded && chapter ? chapter.ref : p.osis);
      if (n !== seq || !alive) return;
    }
    const fresh = p.display !== drawnFor;
    drawnFor = p.display;
    if (ids.length === 1) renderSingle(r.columns[0], whole);
    else renderParallel(r.columns);
    // A passage chosen from elsewhere starts at the top; a redraw of the same one (a Bible added, interlinear turned on) stays put.
    if (fresh && !expanded && !speaking(speech)) {
      const sc = bind();
      if (sc) { sc.scrollTop = 0; lastTop = 0; }
    }
    if (expanded) markChosen(p);
    sync();
  }

  // chapterButton sits one line below the passage: show the whole chapter, or only the verses asked for.
  function chapterButton(): HTMLElement | null {
    const t = parsed && chapter ? chapterToggle(parsed, chapter, expanded, books) : null;
    if (!t || !parsed) return null;
    const display = parsed.display;
    return h("p", { class: "chapter-toggle-row" }, button(t.label, () => {
      expanded = t.expand;
      expandedFor = display;
      void read(host.ref());
    }, { class: "chapter-toggle" }));
  }

  // markChosen scrolls the verses asked for into view in the whole chapter and marks them briefly.
  function markChosen(p: Ref) {
    if (speaking(speech)) return; // reading carries on from where it is; it has the view
    const els = [...text.querySelectorAll<HTMLElement>("[data-base]")].filter((e) => Number(e.dataset.base) >= p.start && Number(e.dataset.base) <= p.end);
    for (const e of els) e.classList.add("jumped");
    els[0]?.scrollIntoView({ block: "center" });
  }

  function heading(v: Verse, last: { chapter: number }) {
    const { book, chapter } = verseParts(v.id);
    if (chapter === last.chapter) return null;
    last.chapter = chapter;
    const name = books.find((b) => b.number === book)?.name;
    return h("h3", { class: "chapter" }, name ? `${name} ${chapter}` : `Chapter ${chapter}`);
  }

  function content(v: Verse): Node[] | string {
    return v.markup ? renderMarkup(v.markup, words) : v.text;
  }

  function pick(base: number) {
    if (selected.has(base)) selected.delete(base);
    else selected.add(base);
    updateSelbar();
  }

  // The marking toolbar ---------------------------------------------------------------------------

  const lookUp = (t: string, word: Element | null, at: DOMRect) => void lookUpCard(t, word, at, { showWord: side.showWord, go: (r) => void go(r) });
  const marking = attachMarking(text, {
    highlight: (s, r) => colourWords(styleOf(s), r),
    restyle: async (id, style) => {
      document.getSelection()?.removeAllRanges();
      if (await msg.attempt(() => run("highlight.update", { id, style })) !== undefined) await changed();
    },
    remove: async (id) => {
      document.getSelection()?.removeAllRanges();
      if (await msg.attempt(() => run("highlight.delete", { id })) !== undefined) await changed();
    },
    note: (_t, r) => {
      const rs = r ? selectionRuns(shown, versesIn(r)) : [];
      side.newNote(rs.length ? verseRangeText(rs[0][0], rs[0][1], books) : parsed?.display ?? "");
    },
    lookUp,
    copy: (t) => copy(t),
    list: (r) => {
      const rs = selectionRuns(shown, versesIn(r));
      if (rs.length) addToList("verses", "these verses", rs.map(([a, b]) => ({ verse_start: a, verse_end: b })));
    },
    at: (target) => {
      const v = target.closest<HTMLElement>("[data-hl]");
      if (!v || !text.contains(v) || target.closest(".vnum")) return null;
      const hl = highlights.find((x) => x.id === v.dataset.hl);
      if (!hl) return null;
      selectWhole(hl.id);
      return { id: hl.id, style: hl.style, el: v, text: hl.text || undefined };
    },
  });
  // A click on a tagged word looks it up (Alt+click is marking.ts's). The look-up waits a moment, so that a
  // double click, which selects the word, does not also open it.
  let click = 0;
  text.addEventListener("mousedown", () => clearTimeout(click));
  text.addEventListener("click", (e) => {
    const w = (e.target as Element).closest(".w");
    if (!w || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey || e.detail > 1 || !document.getSelection()?.isCollapsed) return;
    // A stack of the interlinear opens the word study; it needs no setting.
    if (w.classList.contains("il-stack")) return openStack(w);
    // With the interlinear pane, a word of the text is found in the pane.
    if (ilPaneOn()) return pickWord(w);
    click = window.setTimeout(() => {
      if (alive && w.isConnected && document.getSelection()?.isCollapsed) lookUp(w.textContent ?? "", w, w.getBoundingClientRect());
    }, 300);
  });
  // Right-click (or the menu key) on a word stack: look it up, search for it, list it, copy it.
  text.addEventListener("contextmenu", (e) => {
    const stack = (e.target as Element).closest<HTMLElement>(".il-stack");
    if (!stack || stack.classList.contains("il-blank") || selectedIn(text)) return;
    const ws = wordsOfStack(stack);
    if (ws.length === 0) return;
    e.preventDefault();
    actionAnchor = stack;
    wordMenu(e, ws, wordActions);
  });
  function openStack(w: Element) {
    const info = wordInfo(w, w.textContent ?? "");
    if (info) side.showWord(info);
  }

  // With "Show tagged words" on, the words can be reached from the keyboard: Tab enters them, the arrow keys
  // (Home and End too) move between them, and Enter or Space looks the word up. One word is in the Tab order.
  const taggedWords = () => [...text.querySelectorAll<HTMLElement>(".w")];
  function reachWords() {
    const all = taggedWords();
    const keep = all.find((w) => w.tabIndex === 0) ?? all[0];
    for (const w of all) {
      const on = prefs.reading.taggedWords || w.classList.contains("il-stack") || ilPaneOn();
      if (on) { w.setAttribute("role", "button"); w.tabIndex = w === keep ? 0 : -1; }
      else { w.removeAttribute("role"); w.removeAttribute("tabindex"); }
    }
  }
  const offWordPrefs = onPrefs(() => { if (alive) reachWords(); });
  text.addEventListener("keydown", (e) => {
    const w = (e.target as Element).closest<HTMLElement>(".w");
    const stack = !!w?.classList.contains("il-stack");
    if (!w || !(prefs.reading.taggedWords || stack || ilPaneOn()) || e.ctrlKey || e.altKey || e.metaKey) return;
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      if (stack) openStack(w);
      else if (ilPaneOn()) pickWord(w);
      else lookUp(w.textContent ?? "", w, w.getBoundingClientRect());
      return;
    }
    const all = taggedWords();
    const i = all.indexOf(w);
    // In a right-to-left verse the next word is to the left.
    const flip = !!w.closest("[dir=rtl]");
    const fwd = flip ? "ArrowLeft" : "ArrowRight";
    const back = flip ? "ArrowRight" : "ArrowLeft";
    const to = e.key === fwd || e.key === "ArrowDown" ? all[i + 1] : e.key === back || e.key === "ArrowUp" ? all[i - 1]
      : e.key === "Home" ? all[0] : e.key === "End" ? all[all.length - 1] : undefined;
    if (!to) return;
    e.preventDefault();
    for (const x of all) x.tabIndex = x === to ? 0 : -1;
    to.focus();
    to.scrollIntoView({ block: "nearest" });
  });

  function verseEl(v: Verse, module: string) {
    const n = verseParts(v.id).verse;
    const end = v.end && v.end !== v.id ? `–${verseParts(v.end).verse}` : "";
    const base = v.base_id || v.id;
    const num = h("button", { type: "button", class: "vnum", "aria-label": `verse ${n}${end}`, "aria-pressed": "false",
      title: "Select this verse to highlight it, note it or add it to a list" }, `${n}${end}`);
    num.addEventListener("click", () => pick(base));
    // A verse number can be dragged into a note or sermon, where the verse is quoted.
    num.draggable = true;
    num.addEventListener("dragstart", (e) => {
      if (!e.dataTransfer) return;
      e.dataTransfer.setData("application/x-glossa-verse", JSON.stringify({ ref: v.ref, module }));
      e.dataTransfer.setData("text/plain", v.ref);
      e.dataTransfer.effectAllowed = "copy";
    });
    return h("span", { class: "verse", "data-verse": v.id, "data-base": base }, num, " ", verseText(base, module, content(v)), " ");
  }

  // interlinearVerseEl is a verse as word stacks: the verse's run takes the direction of the original (dir), so
  // Hebrew stacks start at the right and wrap leftward, while the lines inside a stack stay left to right.
  function interlinearVerseEl(v: Verse, module: string, lang: string, edition: Edition, kind: ILKind) {
    const n = verseParts(v.id).verse;
    const end = v.end && v.end !== v.id ? `–${verseParts(v.end).verse}` : "";
    const base = v.base_id || v.id;
    const num = h("button", { type: "button", class: "vnum", "aria-label": `verse ${n}${end}`, "aria-pressed": "false",
      title: "Select this verse to highlight it, note it or add it to a list" }, `${n}${end}`);
    num.addEventListener("click", () => pick(base));
    num.draggable = true;
    num.addEventListener("dragstart", (e) => {
      if (!e.dataTransfer) return;
      e.dataTransfer.setData("application/x-glossa-verse", JSON.stringify({ ref: v.ref, module }));
      e.dataTransfer.setData("text/plain", v.ref);
      e.dataTransfer.effectAllowed = "copy";
    });
    if (kind === "reverse") {
      // An English verse: it stays left to right, and the English words are its only text.
      return h("div", { class: "verse il-verse il-rev", "data-verse": v.id, "data-base": base, dir: "ltr", lang: lang || null },
        num, " ", verseText(base, module, reverseNodes(v.markup ?? "", reverseData.get(module + ":" + v.id) ?? new Map())), " ");
    }
    const words = runNodes(v.markup ?? "", lang, edition);
    // The stored text is the Nestle-Aland one: where the SBL reading differs, exact-word highlights would count other characters.
    const differs = edition === "sbl" && readingDiffers(v.markup ?? "");
    return h("div", { class: "verse il-verse", "data-verse": v.id, "data-base": base, dir: words.dir, lang: scriptLang(lang) || null },
      num, " ", verseText(base, module, words.nodes, differs), " ");
  }

  // The lines shown now: the person's choice, or the default of this pane's mode (Reader or Study).
  const ilKind = (): ILKind => kindOf(ilModules()[0]) || "original";
  const currentLines = () => linesFor(chosenLines(), host.mode(), ilKind());
  // The originals behind each tagged English word of the verses drawn (bible.reverse), by module and verse, then by the word's index.
  const reverseData = new Map<string, Map<number, ReverseOriginal[]>>();
  let shownKind: ILKind = "original";
  // fetchReverse asks for the originals of a passage of the Bible shown. A failure is not fatal: the words show their numbers.
  async function fetchReverse(module: string, ref: string) {
    if (!(ilActive() && ilKind() === "reverse")) return;
    const r = await run<ReverseResult>("bible.reverse", { module, ref, ...reverseParams(host.tab().iloriginal) }).catch(() => null);
    if (!r) return;
    for (const v of r.verses) reverseData.set(module + ":" + v.id, new Map(v.words.map((w) => [w.index, w.originals])));
  }
  const ilModules = () => chosen().map((id) => modules.find((m) => m.id === id)).filter((m): m is Module => !!m);
  const ilWhyNot = () => whyNot(ilModules());
  const ilActive = () => host.tab().interlinear === true && ilWhyNot() === "";
  // Interlinear is drawn in one of two ways: lines under each word (inline), or rows in a pane under the Bible text.
  const ilPaneOn = () => ilActive() && host.tab().ilpane === true;
  const ilInline = () => ilActive() && !ilPaneOn();
  // The reading of a Greek text: the person's choice where the module records the SBL edition, else Nestle-Aland.
  const currentEdition = (m: Module | undefined): Edition => editionFor(chosenEdition(), m?.editions);
  let shownEdition: Edition = "na";

  // Word actions: look a word up, search this Bible for its number, add it to a word list, copy it ---------------------
  let actionAnchor: HTMLElement = text;
  const wordActions: WordActions = {
    lookUp: (w) => side.showWord({ text: w.text, strongs: w.strongs, morph: w.morph || undefined, gloss: w.gloss || undefined }),
    search: (strong) => void searchStrong(strong, actionAnchor),
    addToList: (_w, params) => addToList("words", "this word", params, () => { listedLoaded = false; refreshKnown(); }),
    copy: (t) => {
      if (!navigator.clipboard) return msg.info("The clipboard is not available here.");
      void navigator.clipboard.writeText(t).then(() => msg.ok(`Copied “${t}”.`), () => msg.info("The clipboard is not available here."));
    },
  };
  async function searchStrong(strong: string, anchor: HTMLElement) {
    const ids = chosen();
    const hits = await msg.attempt(() => run<Hit[]>("bible.search", { strong, limit: FIND_LIMIT, ...(ids.length ? { modules: ids } : {}) }));
    if (hits) showHits(hits, ids, anchor, undefined, strong);
  }

  // Reader's Edition: hide the lines under the words the person knows -----------------------------------------------------
  const counts = new Map<string, Map<number, Map<string, number>>>(); // module, then book, then number: its uses in the book
  const asked = new Set<string>();
  let listed: ListedWords = noListed();
  let listedLoaded = false;
  let loadingListed = false;
  const bookOfBase = (base: number) => verseParts(base).book;
  const bookOfEl = (e: Element) => bookOfBase(Number(e.closest<HTMLElement>("[data-base]")?.dataset.base ?? 0));
  const countsFor = (book: number) => counts.get(ilModules()[0]?.id ?? "")?.get(book);
  async function ensureCounts(module: string, book: number) {
    const key = `${module}:${book}`;
    const osis = books.find((b) => b.number === book)?.osis;
    if (asked.has(key) || !osis) return;
    asked.add(key);
    const r = await run<{ counts: Record<string, number> }>("bible.strongcounts", { module, book: osis }).catch(() => null);
    if (!r) return void asked.delete(key);
    if (!counts.has(module)) counts.set(module, new Map());
    counts.get(module)!.set(book, new Map(Object.entries(r.counts)));
    if (alive) { paintKnown(); pane.refresh(); }
  }
  async function loadListed() {
    if (loadingListed) return;
    loadingListed = true;
    const lists = await run<SavedList[]>("list.list", { kind: "words" }).catch(() => [] as SavedList[]);
    const entries: ListEntry[] = [];
    for (const l of lists) {
      const r = await run<{ entries: ListEntry[] }>("list.items", { id: l.id }).catch(() => null);
      if (r) entries.push(...r.entries);
    }
    listed = listedOf(entries);
    listedLoaded = true;
    loadingListed = false;
    if (alive) { paintKnown(); pane.refresh(); }
  }
  function paintKnown() {
    if (!alive || !ilInline()) return;
    applyKnown(text, { known: chosenKnown(), counts: countsFor, listed }, bookOfEl);
  }
  // refreshKnown asks for what the choice needs (the counts of the books shown, the word lists), then marks the words.
  function refreshKnown() {
    if (!alive || !ilActive()) return;
    const k = chosenKnown();
    const m = ilModules()[0];
    if (k.over > 0 && m) {
      for (const b of new Set([...text.querySelectorAll<HTMLElement>("[data-base]")].map((e) => bookOfBase(Number(e.dataset.base))))) if (!countsFor(b)) void ensureCounts(m.id, b);
    }
    if (k.lists && !listedLoaded) void loadListed();
    paintKnown();
  }

  // The interlinear pane ----------------------------------------------------------------------------------------------------
  const verseIndex = new Map<number, { module: string; v: Verse; lang: string }>();
  let paneBase = 0; // the verse the pane lists
  // originalsFor is the choice of original text for the testament of a verse: the installed texts that hold its book, and the
  // one in use (the person's choice, or else the one used by default).
  function originalsFor(base: number): { testament: "old" | "new"; options: { id: string; name: string }[]; value: string } | undefined {
    const n = bookOfBase(base);
    const testament = n <= OT_BOOKS ? "old" : "new";
    const options = originalChoices(modules, books.find((b) => b.number === n)?.osis ?? "", testament);
    if (options.length < 2) return undefined;
    const chosen = chosenOriginal(host.tab().iloriginal, testament);
    return { testament, options: options.map((m) => ({ id: m.id, name: m.abbreviation || m.name })), value: options.some((m) => m.id === chosen) ? chosen : options[0].id };
  }
  // setOriginal keeps the choice on this tab and draws the passage again with the other text's words.
  function setOriginal(testament: "old" | "new", id: string) {
    host.update({ iloriginal: withOriginal(host.tab().iloriginal, testament, id) });
    void read(host.ref());
  }
  const pane = ilPane({
    setOriginal,
    kind: ilKind,
    lines: currentLines,
    setLine: (k, on) => keepLines(withLine(currentLines(), k, on)),
    known: () => ({ known: chosenKnown(), counts: countsFor(bookOfBase(paneBase)), listed }),
    actions: wordActions,
    picked: (tix, refs) => {
      if (tix >= 0) markTextWord(tix, true);
      actionAnchor = pane.el;
      if (refs.length) side.showWord({ text: refs[0].text, strongs: refs.flatMap((r) => r.strongs), morph: refs[0].morph || undefined, gloss: refs[0].gloss || undefined });
    },
  });
  el.append(pane.el);
  const verseOf = (base: number) => text.querySelector<HTMLElement>(`.verse[data-base="${base}"]`);
  function showPane(base: number) {
    const e = verseIndex.get(base);
    if (!e || !ilPaneOn()) return void pane.show(null);
    paneBase = base;
    const kind = ilKind();
    const cols = columnsOf(kind, e.v.markup ?? "", "na", reverseData.get(e.module + ":" + e.v.id) ?? new Map(), e.lang);
    const rtl = kind === "original" && (isRtl(e.lang) || (cols.length > 0 && cols.every((c) => c.script === "he")));
    pane.show({ label: `${chapterName(base)}:${verseParts(base).verse}`, cols, rtl, lang: e.lang, originals: kind === "reverse" ? originalsFor(base) : undefined });
    clearTextWord();
  }
  function clearTextWord() { for (const w of text.querySelectorAll(".il-w-sel")) w.classList.remove("il-w-sel"); }
  // markTextWord marks the word of the pane's verse that the column is of, and brings it into view above the pane.
  function markTextWord(tix: number, reveal: boolean) {
    clearTextWord();
    const w = verseOf(paneBase)?.querySelectorAll<HTMLElement>(".w")[tix];
    if (!w) return;
    w.classList.add("il-w-sel");
    const sc = el.closest<HTMLElement>(".grid-body");
    if (!reveal || !sc) return;
    const r = w.getBoundingClientRect(), box = sc.getBoundingClientRect(), under = pane.el.getBoundingClientRect().top;
    if (r.bottom > under - 6 || r.top < box.top) {
      quiet = Date.now() + 600;
      sc.scrollTop += r.top - (box.top + Math.min(box.height * 0.25, 80));
    }
  }
  // pickWord: a word of the text was clicked: its verse is listed in the pane, and its columns are marked.
  function pickWord(w: Element) {
    const v = w.closest<HTMLElement>(".verse[data-base]");
    if (!v) return;
    const base = Number(v.dataset.base);
    const tix = [...v.querySelectorAll(".w")].indexOf(w);
    if (base !== paneBase || !pane.el.querySelector("td")) showPane(base);
    markTextWord(tix, false);
    pane.select(tix);
  }
  // The verse at the top of the view is the one the pane lists; it follows the scroll.
  let paneSc: HTMLElement | null = null;
  let paneFrame = 0;
  let quiet = 0;
  function topBase(): number {
    const vs = [...text.querySelectorAll<HTMLElement>(".verse[data-base]")];
    const sc = el.closest<HTMLElement>(".grid-body");
    if (!vs.length) return 0;
    const line = sc ? readingLine(sc) : 0;
    return Number((vs.find((v) => v.getBoundingClientRect().bottom > line) ?? vs[vs.length - 1]).dataset.base);
  }
  const onPaneScroll = () => {
    if (Date.now() < quiet) return;
    cancelAnimationFrame(paneFrame);
    paneFrame = requestAnimationFrame(() => {
      if (!alive || !ilPaneOn()) return;
      const b = topBase();
      if (b && b !== paneBase) showPane(b);
    });
  };
  function bindPane(on: boolean) {
    const sc = on ? el.closest<HTMLElement>(".grid-body") : null;
    if (sc === paneSc) return;
    paneSc?.removeEventListener("scroll", onPaneScroll);
    paneSc = sc;
    sc?.addEventListener("scroll", onPaneScroll, { passive: true });
  }
  // refreshPane shows or hides the pane after the text is drawn, and lists the verse it was on, or else the top one.
  function refreshPane() {
    const on = ilPaneOn();
    pane.el.hidden = !on;
    text.classList.toggle("il-pane-on", on);
    el.classList.toggle("has-il-pane", on);
    bindPane(on);
    if (!on) return;
    reachWords();
    showPane(paneBase && verseOf(paneBase) ? paneBase : topBase());
  }

  // drawBar fills the interlinear bar: a switch for each line, and for a STEPBible text installed before the
  // transliteration and lemma were kept, the offer to install it again.
  let reinstalling = false;
  let ilMore = false; // the options used less often are folded away, so the bar takes one line of the text's room
  function drawBar() {
    const m = ilModules()[0];
    ilBar.hidden = !ilActive();
    if (ilBar.hidden || !m) return void clear(ilBar);
    const lines = currentLines();
    const kind = ilKind();
    const set = (k: LineKey, on: boolean) => keepLines(withLine(currentLines(), k, on));
    // Only the lines that make sense for the kind in view: a reverse interlinear's lines are the original's; a STEPBible text's, the English's.
    const opts = lineKeys(kind).map((k) => {
      const ok = kind === "reverse" || lineAvailable(k, m.interlinear);
      const input = h("input", { type: "checkbox", checked: lines[k] && ok, disabled: !ok, "data-line": k });
      input.addEventListener("change", () => set(k, input.checked));
      return h("label", { class: "il-opt" }, input, " ", lineLabel(k, kind));
    });
    const re = kind === "original" ? reinstallParams(m) : null;
    const none = kind === "reverse" && !hasOriginal(m);
    // Which words a Greek text shows. Only a text that records the SBL edition offers the choice.
    const edition = currentEdition(m);
    const readings = m.editions === "ready" && ilInline() ? h("span", { class: "il-opts il-editions", role: "radiogroup", "aria-label": "Greek words" },
      (["na", "sbl"] as Edition[]).map((k) => {
        const input = h("input", { type: "radio", name: "il-edition", value: k, checked: edition === k, "data-edition": k });
        input.addEventListener("change", () => { if (input.checked) keepEdition(k); });
        return h("label", { class: "il-opt" }, input, " ", EDITION_LABELS[k]);
      })) : null;
    // On an English Bible drawn inline, the choice of original text for the verse at the top of the view.
    const oc = kind === "reverse" && ilInline() ? originalsFor(topBase()) : undefined;
    const inlineOriginals = oc ? originalPicker(oc, (id) => setOriginal(oc.testament, id)) : null;
    const kn = chosenKnown();
    const over = h("select", { "data-known": "over", "aria-label": "Hide helps for words used more than this many times in the book" },
      [0, ...KNOWN_OVERS].map((n) => h("option", { value: String(n), selected: n === kn.over }, n === 0 ? "Off" : String(n))));
    over.addEventListener("change", () => keepKnown({ ...chosenKnown(), over: Number(over.value) }));
    const listsBox = h("input", { type: "checkbox", checked: kn.lists, "data-known": "lists" });
    listsBox.addEventListener("change", () => keepKnown({ ...chosenKnown(), lists: listsBox.checked }));
    const known = h("span", { class: "il-opts il-known-opts", role: "group", "aria-label": "Reader's Edition: hide helps for words I know" },
      h("label", { class: "il-opt" }, "Hide helps for words used more than ", over, " times in this book"),
      h("label", { class: "il-opt" }, listsBox, " and words in my word lists"));
    clear(ilBar,
      h("span", { class: "il-title" }, "Interlinear"),
      h("span", { class: "il-opts" }, opts),
      button("More options", () => { ilMore = !ilMore; drawBar(); }, { class: "il-more", "aria-expanded": String(ilMore) }),
      button("Turn off", () => setInterlinear(false), { class: "il-off" }),
      ilMore ? [known, inlineOriginals, readings] : null,
      re ? h("p", { class: "il-old", role: "status" },
        m.interlinear === "old"
          ? "This copy of the text was installed before transliteration and lemma were kept, so those lines are empty. "
          : "This copy of the Greek text was installed before the SBL edition was recorded, so only the Nestle-Aland text is offered. ",
        button(reinstalling ? "Reinstalling…" : m.interlinear === "old" ? "Reinstall to get interlinear lines" : "Reinstall to choose the SBL edition",
          () => void reinstall(m.id), { class: "il-reinstall", disabled: reinstalling }),
        " It downloads the text again from STEPBible.") : null,
      none ? h("p", { class: "il-old", role: "status" }, "No Hebrew or Greek text is installed for this book, so the original words come from a Strong's dictionary, with no word order or grammar. ",
        button("Get the Hebrew and Greek for word order and grammar", () => showOffer(testamentHere(), true), { class: "il-reverse-get" })) : null);
  }

  async function reinstall(id: string) {
    const m = modules.find((x) => x.id === id);
    const params = m && reinstallParams(m);
    if (!params || reinstalling) return;
    reinstalling = true;
    drawBar();
    const r = await msg.attempt(() => run("bible.get", params));
    reinstalling = false;
    if (r !== undefined) {
      msg.ok(`Installed ${m!.name} again, with the new interlinear data.`);
      modules = await biblesChanged();
      void read(host.ref());
    }
    drawBar();
  }

  function setInterlinear(on: boolean) {
    setMode(on ? "inline" : "off");
  }
  // setMode is the tab's choice: off, lines under each word, or the pane.
  function setMode(mode: ILMode) {
    host.update(tabFor(mode));
    drawBar();
    void read(host.ref());
  }
  // The mode the tab has, when interlinear can be drawn for its Bible.
  const ilMode = (): ILMode => (ilActive() ? modeOf(host.tab()) : "off");
  let offerMode: "inline" | "pane" = "inline"; // what the Interlinear button asked for, if an offer stands between it and the Bible

  // The Interlinear button (on the tab, and in Read mode's top bar; Alt+I) ------------------------------------------
  // On a Hebrew or Greek text it turns the stacks on or off. On another Bible it opens the Hebrew or Greek text for this passage
  // when that is installed, and when it is not, says so in one line and offers to get it from STEPBible.

  const OT_BOOKS = 39; // book numbers up to Malachi (helpers.ts verseParts)
  // bookHere is the book of the passage, and which testament it is in.
  function bookHere() {
    const at = parsed ? verseParts(parsed.start).book : 0;
    return { at, osis: books.find((b) => b.number === at)?.osis ?? "", testament: (at <= OT_BOOKS ? "old" : "new") as "old" | "new" };
  }
  function testamentHere() { return bookHere().testament; }
  // The Hebrew or Greek text installed for the book of this passage, or null.
  function originalHere() { const b = bookHere(); return b.at > 0 ? originalFor(modules, b.osis, b.testament, chosenOriginal(host.tab().iloriginal, b.testament)) : null; }
  function hasOriginal(_m: Module) { return originalHere() !== null; }

  function askInterlinear(which: "inline" | "pane" = "inline") {
    if (host.tab().interlinear === true || ilWhyNot() === "") {
      closeOffer();
      return setMode(modeOf(host.tab()) === which ? "off" : which);
    }
    if (!offer.hidden) return closeOffer();
    offerMode = which;
    const id = originalHere();
    // A Bible with no Strong's numbers: with none to switch to, the Hebrew or Greek text opens at once when it is installed.
    if (id && taggedBibles(modules).length === 0) return useOriginal(id);
    showOffer(testamentHere());
  }

  // useOriginal shows this passage in another Bible (the Hebrew or Greek text, or a Bible with Strong's numbers), in interlinear.
  function useOriginal(id: string) {
    closeOffer();
    host.update({ modules: [id], ...tabFor(offerMode) });
    renderPicker(); // the list of Bibles shows the one now read, or a click on the Bible read before would do nothing
    void read(host.ref());
  }

  function closeOffer() {
    offer.hidden = true;
    clear(offer);
  }

  // showOffer says what is missing and offers what to do. On a Bible without Strong's numbers: the Bibles that have them, to switch to,
  // and the STEPBible texts (opened when installed, else offered). With stay, the Bible read is a tagged one and only the texts that give
  // word order and grammar are offered, and it stays the Bible read once they are installed.
  function showOffer(testament: "old" | "new", stay = false) {
    const missing = missingOriginals(modules);
    const here = ORIGINALS.find((o) => o.testament === testament)!;
    const items = missing.length ? missing : [here.item];
    const what = items.length === ORIGINALS.length ? "Hebrew and Greek" : ORIGINALS.find((o) => o.item === items[0])!.what;
    const installed = originalHere();
    const tagged = stay ? [] : taggedBibles(modules);
    const current = stay ? undefined : ilModules()[0];
    const lead = current ? `${current.name} has no Strong's numbers, so it cannot show the original words under its English. ` : "";
    const why = stay ? `Word order and grammar come from the STEPBible Hebrew and Greek texts, and none installed has this book.`
      : modules.some((m) => m.interlinear) && !missing.includes(here.item)
        ? `Interlinear needs a ${here.what} text with the original words, and none installed has this book.`
        : items.length === ORIGINALS.length ? "Interlinear shows the Hebrew or Greek words with the English under each, and it needs the STEPBible texts, which are not installed."
          : `Interlinear for this passage needs the ${here.what} text from STEPBible, which is not installed.`;
    const dialog = h("div", { class: "il-offer-dialog" });
    const cell = h("div", { class: "il-offer-cell", "aria-live": "polite" });
    const get = button(stay ? "Get the Hebrew and Greek for word order and grammar (STEPBible, CC BY 4.0)" : `Get the ${what} interlinear data (STEPBible, CC BY 4.0)`,
      () => void getOriginals(items, get, dialog, cell, stay), { class: "primary il-get" });
    const pick = tagged.length ? h("div", { class: "row il-tagged" },
      tagged.map((m) => button(`Read ${m.abbreviation || m.name}`, () => useOriginal(m.id), { class: "il-tagged-pick", "data-m": m.id, title: `${m.name}: its words carry Strong's numbers` }))) : null;
    const open = installed && !stay ? button(`Show the ${here.what} text instead`, () => useOriginal(installed), { class: "il-use-original" }) : null;
    clear(offer,
      h("p", { class: "il-offer-line", role: "status" }, lead, tagged.length ? "Switch to a Bible that has them:" : why),
      pick,
      tagged.length && !installed ? h("p", { class: "il-offer-line" }, why) : null,
      h("div", { class: "row" }, installed && !stay ? open : get, button("Not now", closeOffer, { class: "il-offer-close" })),
      dialog, cell);
    offer.hidden = false;
    (tagged.length ? offer.querySelector<HTMLElement>(".il-tagged-pick") ?? get : installed && !stay ? open ?? get : get).focus();
  }

  // installOne runs the Get Bibles install flow for one text: it shows the size and licence, and downloads only after the
  // person confirms. It says whether the text got installed (false when it was declined or failed).
  function installOne(item: OriginalItem, dialog: HTMLElement, cell: HTMLElement): Promise<boolean> {
    return new Promise((res) => {
      let over = false;
      const finish = (ok: boolean) => {
        if (over) return;
        over = true;
        watch.disconnect();
        clear(dialog);
        clear(cell);
        res(ok);
      };
      // Cancel empties the dialog without a word; a started download has its progress in the cell.
      const watch = new MutationObserver(() => { if (!dialog.firstChild && !cell.firstChild) finish(false); });
      watch.observe(dialog, { childList: true });
      watch.observe(cell, { childList: true });
      void installFlow({ source: "stepbible", id: item }, cell, {
        msg, dialog,
        intro: "This is the text interlinear is drawn from.",
        done: () => { void biblesChanged(); finish(true); },
        failed: () => finish(false),
      }).then(() => { if (!dialog.firstChild && !cell.firstChild) finish(false); });
    });
  }

  async function getOriginals(items: OriginalItem[], get: HTMLButtonElement, dialog: HTMLElement, cell: HTMLElement, stay = false) {
    get.disabled = true;
    for (const item of items) {
      if (!alive || !(await installOne(item, dialog, cell))) {
        get.disabled = false;
        return;
      }
    }
    if (!alive) return;
    modules = await biblesChanged();
    const id = originalHere();
    closeOffer();
    if (stay) return void read(host.ref()); // a tagged Bible stays the one read; the original words now have order and grammar
    if (id) useOriginal(id);
    else msg.ok("Installed. Open a Bible book it covers to read it in interlinear.");
  }

  function applyLines() {
    showLines(text, currentLines());
    if (!alive) return;
    drawBar();
    refreshPane();
    refreshKnown();
  }
  // A change of line only shows or hides lines (CSS); a change of reading draws the verses again.
  const onLines = () => {
    if (!alive) return;
    if (ilActive() && currentEdition(ilModules()[0]) !== shownEdition) void read(host.ref());
    else applyLines();
  };
  document.addEventListener(LINES_EVENT, onLines);
  const offLinePrefs = onPrefs(onLines); // the Reader and Study panes differ in their default lines; a change of mode shows as a change of prefs

  // chunkEl is the verses of one chapter (or of the passage asked for), as a section the scroller can add and drop.
  function chunkEl(c: Column, span: { start: number; end: number; display: string; osis: string }): HTMLElement {
    const last = { chapter: -1 };
    const m = modules.find((x) => x.id === c.module);
    const il = ilInline();
    for (const v of c.verses) verseIndex.set(v.base_id || v.id, { module: c.module, v, lang: m?.language ?? "" });
    return h("section", { class: "bible-chunk", "data-start": span.start, "data-end": span.end, "data-display": span.display, "data-osis": span.osis },
      c.verses.map((v) => [heading(v, last), il ? interlinearVerseEl(v, c.module, m?.language ?? "", shownEdition, shownKind) : verseEl(v, c.module)]));
  }

  const chunkList = () => (chunksEl ? [...chunksEl.children] as HTMLElement[] : []);
  const versesShown = () => [...text.querySelectorAll<HTMLElement>(".verse[data-base]")].map((e) => Number(e.dataset.base));
  const chapterName = (id: number) => {
    const { book, chapter: ch } = verseParts(id);
    return `${books.find((b) => b.number === book)?.name ?? "Chapter"} ${ch}`;
  };

  function renderSingle(c: Column, whole: boolean) {
    const m = modules.find((x) => x.id === c.module);
    const il = ilInline();
    shownKind = ilKind();
    shownEdition = currentEdition(m);
    text.classList.toggle("il", il);
    text.classList.toggle("il-pane-on", ilPaneOn());
    const span = whole && chapter
      ? { start: chapter.start, end: chapter.end, display: chapterName(chapter.start), osis: chapter.ref }
      : { start: parsed?.start ?? 0, end: parsed?.end ?? 0, display: parsed?.display ?? "", osis: parsed?.osis ?? "" };
    const first = chunkEl(c, span);
    chunksEl = h("div", { class: "bible-chunks" }, first);
    const toggle = chapterButton();
    const scroll = whole && c.verses.length > 0;
    clear(text,
      // The Bible's name is in the tab. A pane that reads on through chapters has no heading of its own above them.
      scroll ? null : h("header", {}, h("h2", { class: "module-name" }, m?.name || c.module)),
      c.verses.length === 0 ? h("p", { class: "empty" }, "This Bible has no text for this passage.") : null,
      expanded ? toggle : null, // the whole chapter is below: the way back to the verses asked for is at the top
      chunksEl,
      expanded ? null : toggle,
      c.attribution ? h("footer", { class: "attribution" }, c.attribution) : null);
    scrolling = scroll;
    ends.prev = ends.next = false;
    reading = first;
    shown = versesShown();
    applyLines();
    paint();
    paintMarks();
    drawn();
  }

  // Continuous scrolling ---------------------------------------------------------------------------------------
  // The pane scrolls inside the grid's body. A chapter is added below when the end is near and above when the start is, with
  // what is being read kept exactly where it was, and far chapters are unloaded (the way the book's scroll mode does).

  function bind(): HTMLElement | null {
    const sc = el.closest<HTMLElement>(".grid-body");
    if (sc === scroller) return sc;
    unbind();
    scroller = sc;
    unbind = () => {};
    if (!sc) return null;
    const later = () => { cancelAnimationFrame(frame); frame = requestAnimationFrame(sync); };
    const onScroll = () => {
      if (Math.abs(sc.scrollTop - lastTop) < 1) return; // our own adjustments are not the reader scrolling
      lastTop = sc.scrollTop;
      later();
    };
    sc.addEventListener("scroll", onScroll, { passive: true });
    const watch = new ResizeObserver(later);
    watch.observe(sc);
    lastTop = sc.scrollTop;
    unbind = () => { sc.removeEventListener("scroll", onScroll); watch.disconnect(); cancelAnimationFrame(frame); };
    return sc;
  }

  // sync follows the scroll: the passage becomes the chapter being read, and chapters are added or let go.
  function sync() {
    if (!alive || !scrolling || !chunksEl) return;
    const sc = bind();
    if (!sc || !el.isConnected || sc.clientHeight === 0) return;
    follow(sc);
    const room = sc.clientHeight * 1.5;
    if (!ends.next && sc.scrollHeight - sc.scrollTop - sc.clientHeight < room) void grow(1);
    if (!ends.prev && sc.scrollTop < room) void grow(-1);
    prune(sc);
  }

  // The chapter being read is the one at the top of the pane: a line just under its top edge (a short chapter at the top must not
  // hand the pane's passage to the one below it).
  const readingLine = (sc: HTMLElement) => sc.getBoundingClientRect().top + Math.min(sc.clientHeight * 0.3, 40);

  // follow makes the chapter near the top of the pane the pane's passage: the tab's passage button, the place box and the sidebar.
  function follow(sc: HTMLElement) {
    const list = chunkList();
    if (list.length < 2) return;
    const now = list[readingAt(list.map((e) => e.getBoundingClientRect().top), readingLine(sc))];
    if (now === reading) return;
    reading = now;
    const display = now.dataset.display ?? "";
    if (!display || display === parsed?.display) return;
    const start = Number(now.dataset.start);
    const end = Number(now.dataset.end);
    parsed = { display, osis: now.dataset.osis ?? "", start, end };
    chapter = { ref: parsed.osis, start, end };
    expanded = false;
    expandedFor = "";
    drawnFor = display;
    wanted = display; // this pane drew it: the grid's change of passage must not draw it again
    input.value = display;
    neighbours = neighbourChapters(start, books);
    prev.disabled = !neighbours.prev;
    next.disabled = !neighbours.next;
    text.querySelector(".chapter-toggle-row")?.remove();
    // The pane's passage first: a change of the title alone would show the grid the old passage against this one's new name.
    host.go(display);
    const names = chosen().map((id) => modules.find((m) => m.id === id)?.abbreviation || id);
    host.update({ title: bibleTitle(names, display) });
  }

  // grow adds the next chapter below or the previous one above. When it added one, the pane looks again for whether more is
  // needed; when it did not (the end of the Bible, a failure) it stops, so nothing loops.
  function grow(dir: 1 | -1): Promise<void> {
    if (!growP) growP = load(dir).catch(() => false).then((added) => { growP = null; if (added) sync(); });
    return growP;
  }

  async function load(dir: 1 | -1): Promise<boolean> {
    const key = dir > 0 ? "next" : "prev";
    if (!scrolling || ends[key] || !chunksEl) return false;
    const list = chunkList();
    const edge = dir > 0 ? list[list.length - 1] : list[0];
    const mod = chosen()[0];
    if (!edge || !mod) return false;
    const have = booksOf(chosen().map((id) => modules.find((m) => m.id === id)?.books ?? []));
    const ref = neighbourIn(Number(dir > 0 ? edge.dataset.end : edge.dataset.start), dir, books, have);
    if (!ref) return !(ends[key] = true);
    const mine = seq;
    const p = await run<Ref>("verse.parse", { ref });
    const r = await run<{ columns: Column[] }>("bible.parallel", { modules: [mod], ref: p.osis, markup: true });
    const marks = await run<Highlight[]>("highlight.list", { ref: p.osis, on: "verses" }).catch(() => [] as Highlight[]);
    await fetchReverse(mod, p.osis);
    if (mine !== seq || !alive || !scrolling || !chunksEl || !edge.isConnected) return false;
    const c = r.columns[0];
    if (!c || c.verses.length === 0) return !(ends[key] = true);
    highlights = [...highlights.filter((x) => !marks.some((y) => y.id === x.id)), ...marks];
    const sec = chunkEl(c, { start: p.start, end: p.end, display: p.display, osis: p.osis });
    const sc = bind();
    if (dir > 0 || !sc) chunksEl.append(sec);
    else {
      // Keep what is being read exactly where it was, whatever the new chapter's height.
      const was = edge.getBoundingClientRect().top;
      chunksEl.prepend(sec);
      sc.scrollTop += edge.getBoundingClientRect().top - was;
      lastTop = sc.scrollTop;
    }
    shown = versesShown();
    applyLines();
    paint();
    paintMarks(sec);
    drawn();
    return true;
  }

  // prune lets go of chapters far from the view, so a long stretch of reading does not pile up. Anything removed above the view
  // is made up for, so the text does not move.
  function prune(sc: HTMLElement) {
    const list = chunkList();
    if (list.length <= 4) return;
    const view = sc.getBoundingClientRect();
    const rects = list.map((e) => e.getBoundingClientRect());
    const at = readingAt(rects.map((r) => r.top), readingLine(sc));
    const drop = farFrom(rects, view, sc.clientHeight * 4, at);
    if (!drop.length) return;
    const keep = list[at];
    const was = keep.getBoundingClientRect().top;
    for (const i of drop) list[i].remove();
    if (drop.some((i) => i < at)) {
      sc.scrollTop += keep.getBoundingClientRect().top - was;
      lastTop = sc.scrollTop;
    }
    shown = versesShown();
  }

  function renderParallel(columns: Column[]) {
    scrolling = false;
    chunksEl = null;
    text.classList.remove("il");
    drawBar();
    const rows = alignColumns(columns);
    shown = rows.map((r) => r.base);
    const names = columns.map((c) => modules.find((x) => x.id === c.module)?.abbreviation || c.module);
    clear(text, h("table", { class: "parallel" },
      h("caption", { class: "sr-only" }, `Parallel reading of ${parsed?.display ?? ""}`),
      h("thead", {}, h("tr", {}, h("th", { scope: "col" }, h("span", { class: "sr-only" }, "Verse")), names.map((n) => h("th", { scope: "col" }, n)))),
      h("tbody", {}, rows.map((r) =>
        h("tr", { "data-base": r.base },
          h("th", { scope: "row" }, verseButton(r.base)),
          r.cells.map((v, i) => h("td", { lang: "" }, v ? verseText(r.base, columns[i].module, content(v)) : "")))))),
    chapterButton(),
    columns.some((c) => c.attribution)
      ? h("footer", { class: "attribution" }, columns.filter((c) => c.attribution).map((c) => h("p", {}, `${c.module}: ${c.attribution}`)))
      : null);
    paint();
    paintMarks();
    drawn();
  }

  // Read aloud ------------------------------------------------------------------------------------------------
  // The verses (or, side by side, the rows: the first Bible's text) and the chapter headings, as drawn. Verse numbers are
  // not read. At the end of the passage the whole chapter is shown if only some verses were, then the next chapter follows.
  let waiting: (() => boolean)[] = [];
  function drawn() {
    waiting = waiting.filter((done) => !done());
    speechRedrawn(speech);
  }
  // glossOf is the English line of an interlinear verse, as it is to be spoken.
  const glossOf = (vt: Element) => [...vt.querySelectorAll<HTMLElement>(".il-stack")].map((s) => spokenGloss(s.dataset.gloss ?? "")).filter(Boolean).join(" ");
  const speech: SpeechSource = {
    el,
    label: "this chapter",
    // In interlinear mode the English line is read, in English; the original words are not.
    lang: () => (ilInline() && ilKind() === "original" ? "en" : modules.find((m) => m.id === chosen()[0])?.language ?? ""),
    units() {
      const out: SpeechUnit[] = [];
      for (const e of text.querySelectorAll<HTMLElement>("h3.chapter, .verse, tr[data-base]")) {
        if (e.matches("h3.chapter")) {
          const t = textOfElement(e);
          if (t) out.push({ el: e, kind: "heading", text: t });
          continue;
        }
        const vt = e.querySelector(".vt");
        const t = vt ? (e.classList.contains("il-verse") && !e.classList.contains("il-rev") ? glossOf(vt) : textOfElement(vt)) : "";
        if (t) out.push({ el: e, key: Number(e.dataset.base), kind: "verse", text: t });
      }
      return out;
    },
    async more() {
      if (!parsed) return false;
      // Scrolling: the next chapter is added below and reading carries on into it.
      if (scrolling) {
        while (growP) await growP;
        const had = chunkList().length;
        const last = chunkList()[had - 1]?.dataset.end;
        await grow(1);
        const now = chunkList();
        return now[now.length - 1]?.dataset.end !== last;
      }
      const until = (cond: () => boolean) => new Promise<boolean>((res) => {
        const t = setTimeout(() => { waiting = waiting.filter((w) => w !== done); res(false); }, 10000);
        const done = () => { if (!cond()) return false; clearTimeout(t); res(true); return true; };
        waiting.push(done);
      });
      if (chapter && !expanded && parsed.end < chapter.end) {
        expanded = true;
        expandedFor = parsed.display;
        const w = until(() => expanded);
        void read(host.ref());
        return w;
      }
      if (!neighbours.next) return false;
      // The end of what the shown Bibles hold (a Bible without the next book) is the end of the book: reading stops there.
      const have = booksOf(chosen().map((id) => modules.find((m) => m.id === id)?.books ?? []));
      if (have && !have.has(neighbours.next.split(" ")[0])) return false;
      const was = parsed.display;
      const w = until(() => parsed?.display !== was);
      await go(neighbours.next);
      return w;
    },
  };

  function verseButton(base: number) {
    const label = `${verseParts(base).chapter}:${verseParts(base).verse}`;
    const b = h("button", { type: "button", class: "vnum", "aria-pressed": "false", "aria-label": `verse ${label}`,
      title: "Select this verse to highlight it, note it or add it to a list" }, label);
    b.addEventListener("click", () => pick(base));
    return b;
  }

  // verseText holds one verse's words in one Bible: highlights on exact words count characters in it.
  function verseText(base: number, module: string, kids: Node[] | string, sbl = false) {
    return h("span", { class: "vt", "data-tb": base, "data-module": module, "data-sbl": sbl ? "1" : null }, kids);
  }

  // paint marks the picked verses; it runs after the text is drawn and on every change.
  function paint() {
    for (const e of text.querySelectorAll<HTMLElement>("[data-base]")) {
      const on = selected.has(Number(e.dataset.base));
      e.classList.toggle("picked", on);
      e.querySelector(".vnum")?.setAttribute("aria-pressed", String(on));
    }
  }

  // paintMarks draws the highlights: on a whole verse (its cell, side by side), on exact words, or
  // faintly on the whole verse for words highlighted in another Bible. It runs when the text is
  // drawn and when the highlights change, never while text is being selected.
  function paintMarks(root: HTMLElement = text) {
    for (const m of [...root.querySelectorAll("mark[data-hl]")]) m.replaceWith(...m.childNodes);
    root.normalize();
    for (const e of root.querySelectorAll<HTMLElement>("[data-hl], .hl")) {
      e.classList.remove(...[...e.classList].filter((c) => c === "hl" || c.startsWith("hl-")));
      delete e.dataset.hl;
      if (e.classList.contains("vt")) e.removeAttribute("title");
    }
    for (const vt of root.querySelectorAll<HTMLElement>("[data-tb]")) {
      const module = vt.dataset.module ?? "";
      const p = paintFor(highlights, Number(vt.dataset.tb), cpLength(vt.textContent ?? ""), module);
      const host = vt.closest<HTMLElement>(".verse, td") ?? vt;
      if (p.whole) {
        host.classList.add(...hlClasses(p.whole.style));
        host.dataset.hl = p.whole.id;
      }
      if (p.faint) {
        vt.classList.add(...hlClasses(p.faint.style), "hl-faint");
        vt.dataset.hl = p.faint.id;
        const where = modules.find((m) => m.id === p.faint!.module)?.abbreviation || p.faint.module;
        vt.title = `Words highlighted in ${where}. In this Bible the whole verse is shown, faintly.`;
      }
      if (!vt.dataset.sbl) for (const s of p.segments) wrapWords(vt, s.start, s.end, hlClasses(s.hl.style), s.hl.id);
    }
    reachWords();
  }

  // wrapWords draws characters start..end of a verse's text as a highlight.
  function wrapWords(vt: HTMLElement, start: number, end: number, cls: string[], id: string) {
    const a = nodeAt(vt as unknown as NodeLike, start);
    const b = nodeAt(vt as unknown as NodeLike, end);
    if (!a || !b) return;
    const r = document.createRange();
    r.setStart(a.node as unknown as Text, a.offset);
    r.setEnd(b.node as unknown as Text, b.offset);
    if (r.collapsed) return;
    const parts: [Text, number, number][] = [];
    const w = document.createTreeWalker(vt, NodeFilter.SHOW_TEXT);
    for (let n = w.nextNode() as Text | null; n; n = w.nextNode() as Text | null) {
      if (!r.intersectsNode(n)) continue;
      const s = n === r.startContainer ? r.startOffset : 0;
      const e = n === r.endContainer ? r.endOffset : n.length;
      if (s < e) parts.push([n, s, e]);
    }
    for (const [t, s, e] of parts) {
      let mid = t;
      if (s > 0) mid = t.splitText(s);
      if (e - s < mid.length) mid.splitText(e - s);
      const m = h("mark", { class: cls.join(" "), "data-hl": id });
      mid.replaceWith(m);
      m.append(mid);
    }
  }

  // selectWhole selects all of a highlight's words, so a click on any part of it shows it whole.
  function selectWhole(id: string) {
    const els = [...text.querySelectorAll<HTMLElement>("[data-hl]")].filter((e) => e.dataset.hl === id)
      .map((e) => (e.matches("mark, .vt") ? e : e.querySelector<HTMLElement>(".vt") ?? e));
    const sel = document.getSelection();
    if (!els.length || !sel) return;
    const r = document.createRange();
    r.setStartBefore(els[0]);
    r.setEndAfter(els[els.length - 1]);
    sel.removeAllRanges();
    sel.addRange(r);
  }

  // loadHighlights reads the highlights of the passage (refs), or of every chapter loaded, and draws them.
  async function loadHighlights(refs?: string[]) {
    const of = refs ?? (scrolling ? chunkList().map((e) => e.dataset.osis ?? "").filter(Boolean) : parsed ? [parsed.osis] : []);
    const lists = await Promise.all(of.map((ref) => run<Highlight[]>("highlight.list", { ref, on: "verses" }).catch(() => [] as Highlight[])));
    highlights = lists.flat().filter((x, i, all) => all.findIndex((y) => y.id === x.id) === i);
    if (alive) paintMarks();
  }

  // changed reloads the highlights after a change here, and tells the Highlights tool.
  // This pane has just repainted, so it ignores its own announcement: a second repaint would replace
  // the marks (and drop a selection made on them) a moment after the first.
  let announcing = false;
  async function changed() {
    await loadHighlights();
    announcing = true;
    document.dispatchEvent(new Event("glossa:marks-changed"));
    announcing = false;
  }
  const onMarks = () => { if (alive && !announcing) void loadHighlights(); };
  document.addEventListener("glossa:marks-changed", onMarks);

  // colour highlights the given verse runs (the selection by default).
  async function colour(style: string, rs = selectionRuns(shown, selected)) {
    const ok = await msg.attempt(async () => {
      for (const [a, b] of rs) {
        // A highlight wholly inside the selection is replaced by the new colour.
        for (const hl of replaced(highlights, a, b)) await run("highlight.delete", { id: hl.id });
        await run("highlight.create", { verse_start: a, verse_end: b, style });
      }
      return true;
    });
    if (ok) {
      selected.clear();
      await changed();
      updateSelbar();
    }
  }

  // colourWords highlights exactly the selected words; a selection with no verse words in it (only
  // verse numbers, say) highlights the verses it touches.
  async function colourWords(style: string, r: Range) {
    const w = wordsIn(r);
    if (!w) return colour(style, selectionRuns(shown, versesIn(r)));
    const ok = await msg.attempt(() => run("highlight.create", { range: w.range, module: w.module, parts: w.parts, style }));
    if (ok === undefined) return;
    document.getSelection()?.removeAllRanges();
    await changed();
  }

  // wordsIn reads a text selection as a range of verse words in one Bible (the one it starts in).
  function wordsIn(r: Range): { range: VerseRange; module: string; parts: QuotePart[] } | null {
    const all = [...text.querySelectorAll<HTMLElement>("[data-tb]")].filter((vt) => r.intersectsNode(vt) && vt.textContent && !vt.dataset.sbl);
    if (!all.length) return null;
    const node = (n: Node) => n as unknown as NodeLike;
    const vtOf = (n: Node) => verseTextOf(node(n)) as unknown as HTMLElement | null;
    const startVt = vtOf(r.startContainer);
    const module = (startVt && all.includes(startVt) ? startVt : all[0]).dataset.module ?? "";
    const vts = all.filter((v) => (v.dataset.module ?? "") === module);
    const first = vts[0];
    const last = vts[vts.length - 1];
    const start = startVt && vts.includes(startVt) ? pointOf(node(r.startContainer), r.startOffset) : { verse: Number(first.dataset.tb), offset: 0 };
    const endVt = vtOf(r.endContainer);
    const end = endVt && vts.includes(endVt) ? pointOf(node(r.endContainer), r.endOffset)
      : { verse: Number(last.dataset.tb), offset: cpLength(last.textContent ?? "") };
    if (!start || !end) return null;
    const texts = vts.map((v) => ({ verse: Number(v.dataset.tb), text: v.textContent ?? "" }));
    const range = tidyRange({ start, end }, texts.map((t) => ({ verse: t.verse, length: cpLength(t.text) })));
    return range ? { range, module, parts: partsOf(range, texts) } : null;
  }

  // updateSelbar marks the picked verses and offers the marking toolbar over them.
  function updateSelbar() {
    paint();
    if (selected.size === 0) return marking.close();
    const rs = selectionRuns(shown, selected);
    const els = [...text.querySelectorAll<HTMLElement>("[data-base]")].filter((e) => selected.has(Number(e.dataset.base)));
    if (els.length === 0) return;
    const boxes = els.map((e) => e.getBoundingClientRect());
    const top = Math.min(...boxes.map((b) => b.top));
    const first = boxes.find((b) => b.top === top)!;
    marking.showFor(new DOMRect(first.left, top, first.width, first.height), {
      text: rs.map(([a, b]) => verseRangeText(a, b, books)).join("; "),
      highlight: (s) => colour(styleOf(s)),
      note: () => side.newNote(verseRangeText(rs[0][0], rs[0][1], books)),
      list: () => addToList("verses", "these verses", rs.map(([a, b]) => ({ verse_start: a, verse_end: b }))),
    });
  }

  // choose remembers the Bibles for this tab, and as the default for new Bible tabs.
  function choose(ids: string[]) {
    setModules(ids);
    // Interlinear belongs to the Hebrew and Greek texts: another Bible takes the tab out of it.
    const stale = host.tab().interlinear === true && whyNot(ids.map((id) => modules.find((m) => m.id === id)).filter((m): m is Module => !!m)) !== "";
    host.update({ modules: ids, ...(stale ? { interlinear: undefined, ilpane: undefined } : {}) });
    renderPicker();
    void read(host.ref());
  }

  // One row per installed Bible. A click on the name shows that Bible alone and closes the list; the
  // ＋ beside it adds the Bible next to the others (✓ when it is one of them, to take it out again).
  function renderPicker() {
    const ids = chosen();
    const on = new Set(ids);
    const had = picker.contains(document.activeElement) ? (document.activeElement as HTMLElement) : null;
    const keep = had ? `.${had.classList.contains("bible-add") ? "bible-add" : "bible-pick"}[data-m="${had.dataset.m}"]` : "";
    clear(picker, modules.length === 0 ? h("span", { class: "hint" }, "No Bibles installed.") : modules.map((m) => {
      const abbr = m.abbreviation || m.id;
      const shown = on.has(m.id);
      const pick = h("button", { type: "button", class: "bible-pick", "data-m": m.id, "aria-current": shown ? "true" : null, title: `Read ${m.name}` },
        h("span", { class: "bible-abbr" }, abbr), h("small", { class: "bible-name" }, m.name));
      pick.addEventListener("click", () => {
        if (!(shown && ids.length === 1)) choose(pickBible(ids, m.id));
        closePopover(true);
      });
      const add = h("button", { type: "button", class: "bible-add", "data-m": m.id, "aria-pressed": String(shown), disabled: shown && !canRemove(ids),
        "aria-label": shown ? `Stop showing ${abbr} side by side` : `Show ${abbr} side by side`,
        title: shown ? (canRemove(ids) ? `Take ${abbr} out of the side by side view` : "At least one Bible stays") : `Read ${abbr} beside the others` }, shown ? "✓" : "＋");
      add.addEventListener("click", () => choose(toggleBible(ids, m.id, modules.map((x) => x.id))));
      return h("div", { class: "bible-row" }, pick, add);
    }));
    if (keep) picker.querySelector<HTMLElement>(keep)?.focus();
  }

  function step(dir: "prev" | "next") {
    const ref = neighbours[dir];
    if (!ref) return;
    void run<Ref>("verse.parse", { ref }).then((p) => { noTrail = p.display; return go(p.display); }).catch((e) => msg.error(e));
  }

  el.addEventListener("keydown", (e) => {
    if (e.altKey && (e.key === "ArrowLeft" || e.key === "ArrowRight")) {
      e.preventDefault();
      step(e.key === "ArrowLeft" ? "prev" : "next");
    }
  });

  // Selected text: the right-click menu, and copying within each Bible's licence ----------------

  // versesIn finds the verses a text selection touches.
  function versesIn(r: Range): Set<number> {
    const out = new Set<number>();
    for (const e of text.querySelectorAll<HTMLElement>("[data-base]")) if (r.intersectsNode(e)) out.add(Number(e.dataset.base));
    const at = (r.startContainer.parentElement?.closest("[data-base]") as HTMLElement | null);
    if (at) out.add(Number(at.dataset.base));
    return out;
  }

  async function copy(t: string) {
    const ids = chosen();
    const decisions = await msg.attempt(() => Promise.all(ids.map((id) => {
      const m = modules.find((x) => x.id === id);
      return run<{ allowed: boolean; attribution?: string; reason?: string }>("licence.check", { licence: m?.licence ?? {}, request: { action: "share" } });
    })));
    if (!decisions) return;
    const refused = decisions.find((d) => !d.allowed);
    if (refused) return msg.info(`This Bible's licence does not allow copying${refused.reason ? `: ${refused.reason}` : "."}`);
    const credit = [...new Set(decisions.map((d) => d.attribution).filter(Boolean))].join("\n");
    const out = credit ? `${t}\n\n${credit}` : t;
    try {
      await navigator.clipboard.writeText(out);
      msg.ok(credit ? "Copied, with the Bible's credit line." : "Copied.");
    } catch {
      msg.info("The clipboard is not available here.");
    }
  }

  text.addEventListener("copy", (e) => {
    const r = selectedIn(text);
    if (!r) return;
    e.preventDefault(); // nothing reaches the clipboard unless the licence allows it
    void copy(r.toString());
  });

  attachContextMenu(text, {
    highlight: (style) => {
      const r = selectedIn(text);
      if (r) return colourWords(style, r);
    },
    list: () => {
      const r = selectedIn(text);
      const rs = r ? selectionRuns(shown, versesIn(r)) : [];
      if (rs.length) addToList("verses", "these verses", rs.map(([a, b]) => ({ verse_start: a, verse_end: b })));
    },
    showWord: side.showWord,
    note: () => {
      const r = selectedIn(text);
      const rs = r ? selectionRuns(shown, versesIn(r)) : [];
      side.newNote(rs.length ? verseRangeText(rs[0][0], rs[0][1], books) : parsed?.display ?? "");
    },
    copy: (t) => copy(t),
    go: (ref) => void go(ref),
  });

  // The ⋯ menu ---------------------------------------------------------------------------------------

  async function find(q: string, anchor: HTMLElement) {
    if (!q) return;
    const ids = chosen();
    const hits = await msg.attempt(() => run<Hit[]>("bible.search", { query: q, mode: "all", limit: FIND_LIMIT, ...(ids.length ? { modules: ids } : {}) }));
    if (hits) showHits(hits, ids, anchor, q);
  }

  // showHits lists the verses a search found in a popover: for words (q) or for a Strong's number.
  function showHits(hits: Hit[], ids: string[], anchor: HTMLElement, q?: string, strong?: string) {
    const names = ids.map((id) => modules.find((m) => m.id === id)?.abbreviation || id).join(", ") || "your Bibles";
    closePopover();
    togglePopover(anchor, () => h("div", { class: "pop-body find-results" },
      h("p", { class: "hint", role: "status" }, hits.length === 0 ? `No matches${strong ? ` for ${strong}` : ""} in ${names}.`
        : `${hits.length === FIND_LIMIT ? `The first ${FIND_LIMIT} matches` : `${hits.length} ${hits.length === 1 ? "match" : "matches"}`}${strong ? ` for ${strong}` : ""} in ${names}`),
      h("ol", { class: "results" }, hits.map((hit) => h("li", {},
        button(hit.ref, () => { closePopover(); void go(hit.ref); }, { class: "link" }),
        h("p", {}, markSegments(hit.snippet || hit.text).map((s) => (s.mark ? h("mark", {}, s.text) : s.text)))))),
      q ? button("Search with more options…", () => { closePopover(); searchFor(q); }, { class: "link" }) : null),
    { label: "Matches", side: "below" });
  }

  // The book and chapter chooser, opened from the passage part of this pane's tab: a box for a reference,
  // the books of the shown Bibles, and a book's chapters. Esc goes back from chapters to books, then closes.
  function openPassage(anchor: HTMLElement) {
    // A tab that has only just been shown is still loading its Bibles and books: wait for them.
    if (!loaded) return void loading.then(() => { if (alive) openPassage(anchor); });
    togglePopover(anchor, () => {
      const have = booksOf(chosen().map((id) => modules.find((m) => m.id === id)?.books ?? []));
      const at = parsed ? verseParts(parsed.start) : null;
      const input = h("input", { type: "text", placeholder: "Type a passage, e.g. John 3:16", autocomplete: "off", spellcheck: "false", "aria-label": "Type a passage" });
      const note = h("p", { class: "ref-note bad", "aria-live": "polite" });
      const form = h("form", { class: "contents-form" }, input);
      const body = h("div", { class: "passage-body" });
      const root = h("div", { class: "pop-body contents-pop passage-pop" }, form, note, body);
      let picked: Book | null = null;
      const bookBtn = (b: Book) => button(b.name, () => showChapters(b),
        { class: `book-btn${at && b.number === at.book ? " on" : ""}`, "aria-current": at && b.number === at.book ? "true" : null, "data-osis": b.osis });
      const showBooks = (typed = "") => {
        picked = null;
        const match = matchBooks(books, typed).filter((b) => !have || have.has(b.osis));
        if (match.length) return void clear(body, h("div", { class: "book-matches" }, match.map(bookBtn)));
        const g = groupBooks(books, have);
        const group = (title: string, list: Book[]) => (list.length ? h("section", { class: "book-group", "aria-label": title },
          h("p", { class: "contents-title" }, title), h("div", { class: "book-list" }, list.map(bookBtn))) : null);
        clear(body, [group("Old Testament", g.old), group("New Testament", g.new), group("Deuterocanon", g.extra),
          g.old.length + g.new.length + g.extra.length ? null : h("p", { class: "hint" }, "The Bible shown has no books to choose from.")]);
      };
      const showChapters = (b: Book) => {
        picked = b;
        const back = button("‹ Books", () => { showBooks(input.value.trim()); body.querySelector<HTMLElement>(`[data-osis="${b.osis}"]`)?.focus(); }, { class: "link" });
        clear(body, [back, chapterGrid(b.name, b.chapters, at && at.book === b.number ? at.chapter : 0, (c) => void go(chapterRef(b.name, c, b.chapters)))]);
        body.querySelector<HTMLElement>(".chapter-btn.on, .chapter-btn")?.focus();
      };
      form.addEventListener("submit", async (e) => {
        e.preventDefault();
        const v = input.value.trim();
        if (!v) return;
        const p = await run<Ref>("verse.parse", { ref: v }).catch(() => null);
        if (!p) return void (note.textContent = "Nothing by that name here.");
        closePopover(true);
        void go(p.display);
      });
      input.addEventListener("input", () => { note.textContent = ""; showBooks(input.value.trim()); });
      root.addEventListener("keydown", (e) => {
        if (e.key !== "Escape" || !picked) return;
        e.preventDefault();
        e.stopPropagation();
        const back = picked;
        showBooks(input.value.trim());
        (body.querySelector<HTMLElement>(`[data-osis="${back.osis}"]`) ?? input).focus();
      });
      showBooks();
      return root;
    }, { label: "Choose the passage", side: "below", className: "doc-pop" });
  }

  const menu = {
    find,
    bibles: openBibles,
    passage: openPassage,
    search(anchor: HTMLElement) {
      const q = h("input", { type: "search", "aria-label": "Search in these Bibles", placeholder: "Words to find", autocomplete: "off" });
      const form = h("form", { class: "pop-body", role: "search" }, h("h2", { class: "pop-title" }, "Search in this"), q);
      form.addEventListener("submit", (e) => { e.preventDefault(); void find(q.value.trim(), anchor); });
      togglePopover(anchor, () => form, { label: "Search in this", side: "below" });
    },
    // ☰ Contents: go to a book or chapter, the chapters of this book, and recent passages.
    contents(anchor: HTMLElement) {
      const at = parsed ? verseParts(parsed.start) : null;
      const here = at ? books.find((b) => b.number === at.book) : undefined;
      contentsPopover(anchor, {
        placeholder: "Go to a book or chapter…",
        go: async (t) => {
          const p = await run<Ref>("verse.parse", { ref: t }).catch(() => null);
          if (!p) return false;
          void go(p.display);
          return true;
        },
        body: (q) => {
          const want = q.toLowerCase();
          const match = q && !/\d\s*$/.test(q) ? books.filter((b) => b.name.toLowerCase().startsWith(want) || b.osis.toLowerCase().startsWith(want)).slice(0, 8) : [];
          if (match.length) {
            return h("div", { class: "book-matches" }, match.map((b) => button(b.name, () => { closePopover(true); void go(chapterRef(b.name, 1, b.chapters)); }, { class: "doc-chip chip-plain" })));
          }
          return here ? chapterGrid(here.name, here.chapters, at!.chapter, (c) => void go(chapterRef(here.name, c, here.chapters))) : h("p", { class: "hint" }, "Type a book of the Bible.");
        },
        recent: history.map((r) => ({ label: r, go: () => void go(r) })),
      });
    },
    // Interlinear: a mode of this tab, for a Bible whose words carry the original (the STEPBible Hebrew and Greek texts).
    interlinear: () => ({ on: host.tab().interlinear === true && ilWhyNot() === "", why: ilWhyNot(), toggle: () => setInterlinear(host.tab().interlinear !== true) }),
    interlinearButton: askInterlinear,
    interlinearModes: () => ({ mode: ilMode(), can: ilWhyNot() === "", set: setMode }),
    link: () => (parsed ? `#passage/${parsed.osis}` : null),
    print() {
      const ids = chosen();
      if (!parsed || ids.length === 0) return msg.info("Choose a passage and at least one Bible to print.");
      openExport({ title: parsed.display, sources: [{ kind: "passage", ref: parsed.osis, modules: ids }] });
    },
  };

  // A Bible installed or removed while this pane is open shows at once.
  const stopBibles = onBibles((list) => {
    if (!alive) return;
    modules = list;
    renderPicker();
    drawBar();
    void read(host.ref());
  });

  void (async () => {
    [modules, books] = await Promise.all([bibleModules(), bibleBooks()]);
    loaded = true;
    markLoaded();
    if (!alive) return;
    renderPicker();
    await read(host.ref());
  })();

  return {
    el,
    placeBox,
    menu,
    speech,
    refChanged(ref) {
      if (ref !== wanted) void read(ref);
    },
    markScope: () => {
      const b = parsed ? books.find((x) => x.number === verseParts(parsed!.start).book) : undefined;
      return b ? { kind: "bible", book: b.name } : null;
    },
    focus: () => input.select(),
    destroy() {
      alive = false;
      seq++;
      unbind();
      bindPane(false);
      cancelAnimationFrame(paneFrame);
      stopIf(speech);
      stopBibles();
      marking.close();
      document.removeEventListener("glossa:marks-changed", onMarks);
      document.removeEventListener(LINES_EVENT, onLines);
      offWordPrefs();
      offLinePrefs();
    },
  };
}
