// What the window shows while it is docked to a screen edge (app/dock.go makes the window narrow): a header (Glossa
// notes, move to the other edge, keep on top, back to the full window), a note picker, the note itself (the same page
// as a note in the sidebar, notepage.ts) and a verse box with "Insert verse". The rail, sidebar and grid are hidden
// by main.ts while this is on screen.

import { Note, run } from "../api";
import { clear, h } from "../dom";
import { verseQuoteFor } from "../docpage";
import { icon } from "../icons";
import { currentBible } from "../insertpop";
import { NotePage, notePage } from "../notepage";
import { DockSide, STRIP_TITLE, onTopLabel, pickerNotes, swapLabel, untitled } from "./dockwords";

export interface DockStripOptions {
  side: DockSide;
  openId?: string | null; // the note that was open: shown first
  onSwap(): void;
  onUndock(): void;
  onTop: { get(): boolean; set(on: boolean): void };
}

export interface DockStrip {
  el: HTMLElement;
  setSide(side: DockSide): void;
  paintOnTop(): void;
  // destroy saves and closes the note; it gives back the ids of the notes that were open, so the full window can reload them.
  destroy(): Promise<string[]>;
}

const NEW = "";

export function dockStrip(o: DockStripOptions): DockStrip {
  let side = o.side;
  let page: NotePage | null = null;
  let current = o.openId ?? NEW; // the note on the page ("" for a new one)
  const touched = new Set<string>();
  let list: Note[] = [];
  let seq = 0;

  const swap = h("button", { type: "button", class: "icon-btn", onclick: () => o.onSwap() }, icon("swap"));
  const pin = h("button", { type: "button", class: "icon-btn dock-pin", onclick: () => { o.onTop.set(!o.onTop.get()); paintPin(); } }, icon("pin"));
  const undock = h("button", { type: "button", class: "icon-btn", "aria-label": "Back to the full window", title: "Back to the full window", onclick: () => o.onUndock() }, icon("undock"));
  const paintSwap = () => {
    swap.setAttribute("aria-label", swapLabel(side));
    swap.title = swapLabel(side);
  };
  const paintPin = () => {
    const on = o.onTop.get();
    pin.setAttribute("aria-pressed", String(on));
    pin.setAttribute("aria-label", "Keep on top");
    pin.title = onTopLabel(on);
  };
  paintSwap();
  paintPin();

  const pick = h("select", { "aria-label": "Note", class: "dock-pick" });
  const newBtn = h("button", { type: "button", class: "icon-btn", "aria-label": "New note", title: "New note", onclick: () => void showNote(NEW) }, icon("plus"));
  const host = h("div", { class: "dock-note" });
  const verse = h("input", { type: "text", class: "dock-verse", placeholder: "e.g. John 1:14", "aria-label": "Verse to insert", autocomplete: "off", spellcheck: "false" });
  const why = h("p", { class: "dock-why hint", role: "status" });
  const insert = h("button", { type: "submit" }, "Insert verse");
  const form = h("form", { class: "dock-foot" }, h("div", { class: "dock-verse-row" }, verse, insert), why);

  const el = h("section", { class: "dock-strip", "aria-label": STRIP_TITLE, "data-side": side },
    h("header", { class: "dock-head" }, h("span", { class: "dock-title" }, icon("notes"), STRIP_TITLE), swap, pin, undock),
    h("div", { class: "dock-picker" }, pick, newBtn),
    host, form);

  pick.addEventListener("change", () => void showNote(pick.value));

  function paintPicker() {
    const open = current ? { id: current, title: list.find((n) => n.id === current)?.title ?? page?.note()?.title ?? "" } : null;
    const rows = pickerNotes(list, open);
    clear(pick, rows.map((n) => h("option", { value: n.id, selected: n.id === current }, untitled(n))),
      h("option", { value: NEW, selected: current === NEW }, "New note…"));
  }

  async function loadList() {
    list = await run<Note[]>("note.list", { limit: 30 }).catch(() => [] as Note[]);
    paintPicker();
  }

  async function closePage() {
    const p = page;
    page = null;
    if (!p) return;
    await p.flush();
    const id = p.note()?.id;
    if (id) touched.add(id);
    p.destroy();
  }

  async function showNote(id: string) {
    const mine = ++seq;
    await closePage();
    if (mine !== seq) return;
    current = id;
    why.textContent = "";
    const p = notePage({
      id: id || undefined, variant: "compact", home: h("span", { class: "crumb" }, "Notes"),
      onSaved: (n) => {
        // A new note is made by its first change; it is the one on the page from then on.
        current = n.id;
        const i = list.findIndex((x) => x.id === n.id);
        if (i >= 0) list[i] = n;
        else list.unshift(n);
        paintPicker();
      },
      onDeleted: () => void showNote(pickerNotes(list.filter((x) => x.id !== current), null)[0]?.id ?? NEW),
    });
    page = p;
    clear(host, p.el);
    paintPicker();
    if (id) p.focus();
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const ref = verse.value.trim();
    if (!ref) {
      why.textContent = "Type the verse first, for example John 1:14.";
      return;
    }
    if (!page) return;
    insert.disabled = true;
    try {
      const module = await currentBible();
      if (!module) {
        why.textContent = "Install a Bible first, from Library, Get Bibles.";
        return;
      }
      const got = await verseQuoteFor(ref, module, "", true);
      if ("reason" in got) {
        why.textContent = `Not quoted: ${got.reason}.`;
        return;
      }
      page.insert(got.md);
      why.textContent = "";
      verse.value = "";
    } finally {
      insert.disabled = false;
    }
  });

  void loadList().then(() => showNote(current));

  return {
    el,
    setSide(s) {
      side = s;
      el.dataset.side = s;
      paintSwap();
    },
    paintOnTop: paintPin,
    async destroy() {
      seq++;
      await closePage();
      return [...touched];
    },
  };
}
