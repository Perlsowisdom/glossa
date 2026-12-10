// The AI chat tool of the right sidebar. Questions go to the provider chosen in Settings → Your data → Assistant model
// → Model with what is open now; the reply streams in, each tool call shows as a line that opens to
// exactly what was sent, references become verse chips and drafts become cards the person inserts.
// Before the first message to a provider, a panel shows what is sent and where (ADR 0009, 0011).
// A chat is tied to nothing: what the model sees besides the question is what the person attaches with the + button
// (a note or sermon, a book or Bible passage, a file from this computer), each a chip above the box (ADR 0020).

import { Message, Note, RunError, onEvent, pick, pickDocument, run, saveFile } from "../api";
import { proseField } from "../spellcheck";
import { shownDocs } from "../activedoc";
import { AttachSpec, Attachment, FILE_LIMIT_WORDS, InsertTarget, attachKey, chipNote, orderTargets } from "../chatwords";
import { icon } from "../icons";
import { closePopover, openPopover } from "../popover";
import { LinkItem, listNotesAndSermons, parseRef, pickerPopover } from "../insertpop";
import { AssistantConfig, AssistantEvent, DraftFile, FoundRef, ToolLine, draftFilesText, draftManifest, draftParts, linkRefs, pluginFiles, runningLabel, segments } from "../assistantwords";
import { button, clear, h } from "../dom";
import { actionsMenu } from "../docpage";
import { renderMarkdown } from "../editor/render";
import { navigate, state } from "../state";
import { FROM_ASSISTANT, installFromPath } from "./plugins";

interface Turn {
  el: HTMLElement; // the reply's container
  body: HTMLElement;
  text: string;
  frame: number;
}

let listeners: ((e: AssistantEvent) => void)[] = [];
let listening = false;
function listen(fn: (e: AssistantEvent) => void) {
  listeners.push(fn);
  if (listening) return;
  listening = true;
  onEvent("assistant:event", (e) => listeners.forEach((l) => l(e as AssistantEvent)));
}

export function chatPanel() {
  const msg = new Message();
  const el = h("div", { class: "chat" });
  let cfg: AssistantConfig | null = null;
  let conv = "";
  let busy = false;
  let confirming = false; // the privacy panel is waiting for an answer
  const attached: { a: Attachment; key: string }[] = []; // what is attached to this chat, until removed
  let turn: Turn | null = null;
  const tools = new Map<string, HTMLDetailsElement>();

  const log = h("div", { class: "chat-log", "aria-live": "polite", "aria-label": "Conversation" });
  const input = proseField(h("textarea", { class: "chat-input", rows: 2, placeholder: "Ask about the passage, your notes or your books…", "aria-label": "Your question" }));
  const send = h("button", { type: "button", class: "primary chat-send" }, "Send");
  const chips = h("div", { class: "chat-chips", role: "list", "aria-label": "Attached to this chat", hidden: true });
  const plus = h("button", { type: "button", class: "ghost-btn chat-plus", "aria-haspopup": "menu", "aria-label": "Add to the chat", title: "Add a note, a book or passage, or a file" }, icon("plus"));
  plus.addEventListener("click", () => plusMenu(plus));
  const saveBtn = button("Save as note", () => void saveChat(), { class: "ghost-btn text", disabled: true });
  const head = h("div", { class: "chat-head" },
    h("span", { class: "hint chat-provider" }),
    h("span", { class: "chat-head-actions" }, saveBtn, button("New chat", () => reset(), { class: "ghost-btn text" })));
  const composer = h("div", { class: "chat-compose" }, chips, h("div", { class: "row chat-row" }, plus, input, send));
  const on = h("div", { class: "chat-on" }, head, log, msg.el, composer);

  input.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      if (!busy) void ask();
    }
  });
  send.addEventListener("click", () => (busy ? void stop() : void ask()));

  listen((e) => {
    if (!busy) return;
    if (!conv && e.type === "start") conv = e.conversation_id;
    if (e.conversation_id !== conv || !turn) return;
    switch (e.type) {
      case "text":
        turn.text += e.text ?? "";
        draw(turn, false);
        break;
      case "tool":
        if (e.tool) toolLine(e.tool, true);
        break;
      case "tool_done":
        if (e.tool) toolLine(e.tool, false);
        break;
    }
  });

  function off() {
    clear(el, h("div", { class: "chat-off" },
      h("h3", {}, "The assistant is off"),
      h("p", {}, "Glossa can work with an AI assistant when you choose one. There are three ways to turn it on:"),
      h("ul", {},
        h("li", {}, h("strong", {}, "Your own key"), " for an online service such as Claude or OpenAI."),
        h("li", {}, h("strong", {}, "Claude Code or Codex"), " already set up on this computer."),
        h("li", {}, h("strong", {}, "A local model"), " that runs on this computer, so nothing leaves it.")),
      h("p", { class: "hint" }, "Nothing is sent anywhere until you choose, and each online option says what it sends first."),
      button("Choose in Settings…", () => navigate("settings/model"), { class: "primary" })));
  }

  async function refresh() {
    cfg = await run<AssistantConfig>("assistant.config.get").catch(() => null);
    if (!cfg || cfg.provider === "off") return off();
    if (!el.contains(on)) clear(el, on);
    const p = head.querySelector<HTMLElement>(".chat-provider")!;
    p.textContent = `${cfg.label}${cfg.model ? ` · ${cfg.model}` : ""}${cfg.local ? " · on this computer" : ""}${cfg.presets.find((x) => x.id === cfg!.provider)?.cli ? " · signed in on this computer" : ""}`;
  }

  // context is all the chat is told about what is open: the Bible the Reader shows, so a passage read with no Bible named
  // comes from it. No text, and no note or passage.
  function context() {
    return state.modules[0] ? { bible: state.modules[0] } : {};
  }

  // The + button ------------------------------------------------------------------------------------------------------

  function plusMenu(anchor: HTMLElement) {
    const item = (label: string, sub: string, go: () => void) => {
      const b = h("button", { type: "button", class: "chat-plus-item" }, h("span", {}, label), h("small", { class: "hint" }, sub));
      b.addEventListener("click", go);
      return b;
    };
    openPopover(anchor, h("div", { class: "pop-body chat-plus-menu" },
      item("A note or sermon in Glossa…", "Search your notes and sermons", () => pickNote(anchor)),
      item("A book or Bible passage…", "Search your books, or type a passage such as Romans 8:28", () => pickBook(anchor)),
      item("A file from this computer…", FILE_LIMIT_WORDS, () => void pickFileToAttach())),
    { label: "Add to the chat", menu: true, side: "below", className: "chat-plus-pop" });
  }

  function pickNote(anchor: HTMLElement) {
    let all: LinkItem[] | null = null;
    pickerPopover<LinkItem>(anchor, {
      title: "Attach a note or sermon", placeholder: "Search by title", className: "note-pick", empty: "Nothing with that title.",
      async load(query) {
        all ??= await listNotesAndSermons();
        const words = query.toLowerCase().split(/\s+/).filter(Boolean);
        return all.filter((x) => words.every((w) => x.title.toLowerCase().includes(w))).slice(0, 60);
      },
      row: (x) => [h("span", { class: "pick-kind", "aria-hidden": "true" }, x.kind === "sermon" ? "§" : "¶"),
        h("span", { class: "pick-main" }, h("span", { class: "pick-text" }, x.title), h("span", { class: "pick-where" }, x.kind === "sermon" ? "Sermon" : "Note"))],
      choose(x) {
        closePopover();
        void attach({ kind: x.kind, id: x.id });
      },
    });
  }

  type BookChoice = { kind: "passage"; display: string } | { kind: "book"; id: string; title: string; by: string };

  function pickBook(anchor: HTMLElement) {
    pickerPopover<BookChoice>(anchor, {
      title: "Attach a book or Bible passage", placeholder: "Search your books, or type a passage", className: "book-pick", empty: "No book or passage matches.",
      async load(query) {
        const out: BookChoice[] = [];
        const ref = query ? await parseRef(query) : null;
        if (ref) out.push({ kind: "passage", display: ref.display });
        const found = await run<{ items: { id: string; title: string; authors: string[]; status: string }[] }>("library.items", { text: query, limit: 30 }).catch(() => ({ items: [] }));
        for (const i of found.items) if (i.status === "online") out.push({ kind: "book", id: i.id, title: i.title, by: i.authors.join(", ") });
        return out;
      },
      row: (x) => x.kind === "passage"
        ? [h("span", { class: "pick-kind", "aria-hidden": "true" }, "✦"), h("span", { class: "pick-main" }, h("span", { class: "pick-text" }, x.display), h("span", { class: "pick-where" }, "Bible passage"))]
        : [h("span", { class: "pick-kind", "aria-hidden": "true" }, "▯"), h("span", { class: "pick-main" }, h("span", { class: "pick-text" }, x.title), h("span", { class: "pick-where" }, x.by || "Book"))],
      choose(x) {
        if (x.kind === "passage") {
          closePopover();
          return void attach({ kind: "passage", ref: x.display, ...(state.modules[0] ? { bible: state.modules[0] } : {}) });
        }
        pickSection(anchor, x);
      },
    });
  }

  // pickSection is the book's second step: all of it from the start, or one section (an EPUB chapter or a PDF page).
  function pickSection(anchor: HTMLElement, book: { id: string; title: string }) {
    const num = h("input", { type: "number", min: "1", step: "1", placeholder: "Whole book", "aria-label": "Section or page number, optional" });
    const go = () => {
      closePopover();
      void attach({ kind: "book", id: book.id, ...(num.value ? { section: Math.max(1, Math.floor(Number(num.value))) } : {}) });
    };
    num.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); go(); } });
    openPopover(anchor, h("div", { class: "pop-body chat-section-pop" },
      h("p", { class: "pop-title" }, book.title),
      h("p", { class: "hint" }, "Attach the book from its start, or only one section: an EPUB chapter or a PDF page."),
      h("label", { class: "chat-section-field" }, h("span", {}, "Section or page (optional)"), num),
      button("Attach", go, { class: "primary" })),
    { label: "Attach a book", className: "doc-pop" });
    num.focus();
  }

  async function pickFileToAttach() {
    closePopover();
    let path = "";
    try {
      path = await pickDocument("Choose a file to attach to the chat");
    } catch (e) {
      return msg.error(e);
    }
    if (path) await attach({ kind: "file", path });
  }

  // attach reads the thing now (assistant.attach), so the chip can say how much will be sent, and adds the chip. Attaching
  // what is already attached changes nothing. It is the one way anything reaches the chat besides the question.
  async function attach(spec: AttachSpec) {
    const key = attachKey(spec);
    if (attached.some((x) => x.key === key)) return msg.info("That is already attached.");
    const a = await msg.attempt(() => run<Attachment>("assistant.attach", spec));
    if (!a) return;
    attached.push({ a, key });
    drawChips();
    a.refused ? msg.info(a.summary) : msg.clear();
  }

  async function detach(id: string) {
    const i = attached.findIndex((x) => x.a.id === id);
    if (i < 0) return;
    attached.splice(i, 1);
    drawChips();
    await run("assistant.detach", { id }).catch(() => {});
  }

  function drawChips() {
    chips.hidden = attached.length === 0;
    clear(chips, attached.map(({ a }) => {
      const note = chipNote(a);
      const x = h("button", { type: "button", class: "chat-chip-x", "aria-label": `Remove ${a.name} from the chat`, title: "Remove" }, "×");
      x.addEventListener("click", () => void detach(a.id));
      return h("span", { class: "chat-chip", role: "listitem", title: a.summary, "data-kind": a.kind, "data-state": a.refused ? "refused" : a.shortened ? "shortened" : "full" },
        h("span", { class: "chat-chip-name" }, a.name), note ? h("span", { class: "chat-chip-note" }, note) : null, x);
    }));
  }

  async function detachAll() {
    const all = attached.splice(0);
    drawChips();
    await Promise.all(all.map((x) => run("assistant.detach", { id: x.a.id }).catch(() => {})));
  }

  function bubble(text: string) {
    log.append(h("div", { class: "chat-q" }, text));
  }

  function newTurn(): Turn {
    const body = h("div", { class: "chat-a-body" });
    const t: Turn = { el: h("div", { class: "chat-a", "data-state": "writing" }, body), body, text: "", frame: 0 };
    log.append(t.el);
    return t;
  }

  // draw shows the reply so far; at the end, references become verse chips.
  function draw(t: Turn, final: boolean, refs?: FoundRef[][]) {
    if (!final) {
      if (t.frame) return;
      t.frame = requestAnimationFrame(() => {
        t.frame = 0;
        render(t, false);
      });
      return;
    }
    cancelAnimationFrame(t.frame);
    t.frame = 0;
    render(t, true, refs);
  }

  function render(t: Turn, final: boolean, refs?: FoundRef[][]) {
    let i = 0;
    clear(t.body, segments(t.text).map((s) => {
      if (s.kind === "draft") return draftCard(s.text, !!s.open && !final);
      if (s.kind === "plugin") return pluginCard(s.text, !!s.open && !final);
      const md = refs ? linkRefs(s.text, refs[i++] ?? []) : s.text;
      const out = renderMarkdown(md);
      for (const a of out.querySelectorAll<HTMLAnchorElement>("a.md-link[href^='#passage/']")) {
        a.className = "ref-chip chip-verse";
        a.title = `Open ${a.textContent}`;
        a.prepend(h("span", { class: "ref-chip-mark", "aria-hidden": "true" }, "✦"));
      }
      return out;
    }));
    scroll();
  }

  // scroll keeps the newest part in view; the sidebar's panel is what scrolls.
  function scroll() {
    const box = el.closest<HTMLElement>(".tool-panels") ?? log;
    box.scrollTop = box.scrollHeight;
  }

  function toolLine(t: ToolLine, running: boolean) {
    let d = tools.get(t.id);
    if (!d) {
      d = h("details", { class: "tool-line" }) as HTMLDetailsElement;
      tools.set(t.id, d);
      turn!.el.insertBefore(d, turn!.body);
    }
    d.dataset.state = running ? "running" : "done";
    clear(d,
      h("summary", {}, running ? runningLabel(t.name) : t.label),
      running ? null : h("div", { class: "tool-sent" }, h("p", { class: "hint" }, "Sent to the model:"), h("pre", {}, t.content ?? "")));
    scroll();
  }

  function draftCard(md: string, open: boolean): HTMLElement {
    const note = new Message();
    const into = button("Insert into note", (e) => void insertInto(md, note, e.currentTarget as HTMLElement), { class: "primary" });
    const fresh = button("New note", async () => {
      const { title, body } = draftParts(md);
      const n = await note.attempt(() => run<{ id: string }>("note.create", { title, body }));
      if (n) {
        note.ok(`Saved as the note “${title}”.`);
        location.hash = `#notes/note/${n.id}`;
      }
    });
    const copy = button("Copy", async () => {
      try {
        await navigator.clipboard.writeText(md);
        note.ok("Copied.");
      } catch {
        note.info("Could not copy here; select the text instead.");
      }
    });
    return h("section", { class: "draft-card", "aria-label": "Draft" },
      h("p", { class: "draft-label" }, open ? "Draft (being written)…" : "Draft"),
      renderMarkdown(md),
      open ? null : h("div", { class: "row wrap draft-actions" }, into, fresh, copy),
      note.el);
  }

  // pluginCard is a plugin or theme the assistant wrote. It is only a draft: Install draft goes through the same
  // install screen as Install from file ("Not reviewed", what it asks for, the person's yes) and lands turned off.
  function pluginCard(body: string, open: boolean): HTMLElement {
    const files = pluginFiles(body);
    const man = draftManifest(files);
    const theme = man?.kind === "theme";
    const note = new Message();
    const findings = h("div", { class: "draft-findings" });
    const card = h("section", { class: "draft-card plugin-draft", "aria-label": theme ? "Theme draft" : "Plugin draft", "data-draft": "plugin" },
      h("p", { class: "draft-label" }, `${theme ? "Theme" : "Plugin"} draft${open ? " (being written)…" : ""}`),
      man?.name ? h("h4", { class: "draft-name" }, man.name) : null,
      man?.description ? h("p", {}, man.description) : null,
      findings,
      h("details", { class: "draft-files" }, h("summary", {}, `Files (${files.length})`),
        files.map((f) => h("div", { class: "draft-file" }, h("p", { class: "hint" }, h("code", {}, f.path)), h("pre", {}, f.content)))));
    if (open) return card;
    void checkFindings(files, findings, note);
    card.append(h("div", { class: "row wrap draft-actions" },
      button("Install draft", () => void installDraft(files, note), { class: "primary", "data-draft-install": "1" }),
      button("Save as…", (e) => saveMenu(e.currentTarget as HTMLElement, files, man?.id || "plugin-draft", note), { "aria-haspopup": "menu" }),
      button("Copy", async () => {
        try {
          await navigator.clipboard.writeText(draftFilesText(files));
          note.ok("Copied.");
        } catch {
          note.info("Could not copy here; open the files and select the text instead.");
        }
      })), note.el);
    return card;
  }

  async function checkFindings(files: DraftFile[], into: HTMLElement, note: Message) {
    const c = await note.attempt(() => run<{ kind: string; permissions: string[]; problems: string[] }>("assistant.draft.check", { files }));
    if (!c) return;
    clear(into,
      c.permissions.length ? h("div", { class: "plugin-permissions" }, h("h4", {}, "It asks to"), h("ul", {}, c.permissions.map((p) => h("li", {}, p))))
        : h("p", { class: "hint" }, c.kind === "theme" ? "A theme sets Glossa’s colours, sizes and fonts, and asks for nothing." : "It asks for nothing."),
      c.problems.length ? h("div", { class: "plugin-problems" }, h("h4", {}, "What the check found"), h("ul", {}, c.problems.map((p) => h("li", {}, p))))
        : h("p", { class: "hint" }, "The check found no problems."));
  }

  // installDraft hands the files to Install from file as a folder: Glossa checks them again, shows the install screen
  // and installs only if the person approves there. The folder is removed afterwards.
  async function installDraft(files: DraftFile[], note: Message) {
    const staged = await note.attempt(() => run<{ path: string }>("assistant.draft.stage", { files }));
    if (!staged) return;
    try {
      const done = await installFromPath(staged.path, note, FROM_ASSISTANT);
      if (done) note.ok(`${done.name} is installed${done.kind === "theme" ? "." : " and turned off. Turn it on in Settings → Plugins when you want it."}`);
    } finally {
      await run("assistant.draft.discard", { path: staged.path }).catch(() => {});
    }
  }

  function saveMenu(anchor: HTMLElement, files: DraftFile[], id: string, note: Message) {
    const save = async (format: "folder" | "zip") => {
      let to = "";
      try {
        to = format === "folder" ? await pick("folder", "Choose where to save the plugin’s folder") : await saveFile("Save the plugin as a .zip file", `${id}.zip`, "zip");
      } catch (e) {
        return note.error(e);
      }
      if (!to) return;
      const out = await note.attempt(() => run<{ path: string }>("assistant.draft.save", { files, format, to }));
      if (out) note.ok(`Saved to ${out.path}.`);
    };
    actionsMenu(anchor, "Save the draft as", [["A folder…", () => void save("folder")], ["A .zip file…", () => void save("zip")]]);
  }

  // privacy shows, before the first message to a provider, what is sent and where.
  async function privacy(question: string): Promise<boolean> {
    const pv = await msg.attempt(() => run<{ provider: string; endpoint: string; model: string; local: boolean; cli?: boolean; question: string; tools: string[]; body: string; attached?: string[] }>(
      "assistant.preview", { message: question, context: context(), attachments: attachedIds() }));
    if (!pv) return false;
    return new Promise((done) => {
      const finish = async (yes: boolean) => {
        panel.remove();
        if (yes && !(await msg.attempt(() => run("assistant.config.set", { confirm: true })))) return done(false);
        done(yes);
      };
      const panel = h("section", { class: "privacy-panel", role: "dialog", "aria-label": `What is sent to ${pv.provider}` },
        h("h3", {}, `Before your first message to ${pv.provider}`),
        h("p", {}, pv.cli ? `${pv.provider} runs on this computer, but it signs in and connects to its own online service itself. Your question and what it reads are sent there, under that service's terms; Glossa cannot see or change where.`
          : pv.local ? "This model runs on this computer. Nothing leaves it." : "This is sent over the internet. The service's own terms apply to it."),
        h("dl", { class: "info" },
          h("dt", {}, pv.cli ? "Runs" : "Sent to"), h("dd", {}, h("code", {}, pv.endpoint)),
          h("dt", {}, "Model"), h("dd", {}, pv.model || "The one set in the tool itself"),
          h("dt", {}, "Your question"), h("dd", {}, h("pre", { class: "privacy-question" }, pv.question)),
          pv.attached?.length ? [h("dt", {}, "Attached"), h("dd", {}, h("ul", { class: "privacy-attached" }, pv.attached.map((l) => h("li", {}, l))))] : null,
          h("dt", {}, "What it reads"), h("dd", {},
            "The assistant may read your library with ", String(pv.tools.length), " read-only tools. Their results are sent too: passage text, your notes, sermons and highlights, and book passages, within each work's quoting limit.",
            pv.local ? null : " Personal copies of books are never sent to an online service.",
            " Each one shows below as a line you can open to see exactly what was sent.")),
        h("details", {}, h("summary", {}, "Show the full request"), h("pre", { class: "privacy-body" }, pv.body)),
        h("p", { class: "hint" }, pv.cli ? "Glossa keeps no key for this tool. You are asked once for each tool." : "Your key is sent only to this address and is not shown here. You are asked once for each service."),
        h("div", { class: "row wrap" },
          button("Send", () => void finish(true), { class: "primary" }),
          button("Cancel", () => void finish(false))));
      log.append(panel);
      scroll();
      panel.querySelector<HTMLButtonElement>("button.primary")?.focus();
    });
  }

  async function ask() {
    const q = input.value.trim();
    if (!q || busy || confirming) return;
    msg.clear();
    await refresh();
    if (!cfg || cfg.provider === "off") return;
    if (!cfg.confirmed) {
      confirming = true;
      const yes = await privacy(q).finally(() => (confirming = false));
      if (!yes) return;
      cfg.confirmed = true;
    }
    input.value = "";
    bubble(q);
    busy = true;
    send.textContent = "Stop";
    send.classList.replace("primary", "danger");
    turn = newTurn();
    const t = turn;
    try {
      const res = await run<{ conversation_id: string; reply: string; stopped?: boolean }>("assistant.chat", { conversation_id: conv || undefined, message: q, context: context(), attachments: attachedIds() });
      conv = res.conversation_id;
      t.text = res.reply;
      const texts = segments(t.text).filter((s) => s.kind === "text").map((s) => s.text);
      const refs = texts.length ? await run<FoundRef[][]>("book.refs", { texts }).catch(() => undefined) : undefined;
      draw(t, true, refs);
      if (res.stopped) t.el.append(h("p", { class: "hint chat-stopped" }, "Stopped."));
      saveBtn.disabled = false;
    } catch (e) {
      draw(t, true);
      msg.error(e instanceof RunError ? e : e);
    } finally {
      t.el.dataset.state = "done";
      busy = false;
      send.textContent = "Send";
      send.classList.replace("danger", "primary");
      input.focus();
    }
  }

  async function stop() {
    if (conv) await run("assistant.cancel", { conversation_id: conv }).catch(() => {});
  }

  async function saveChat() {
    if (!conv) return;
    const n = await msg.attempt(() => run<{ id: string; title: string }>("assistant.save", { conversation_id: conv }));
    if (n) msg.ok(`Saved as the note “${n.title}”.`);
  }

  function reset() {
    if (busy) return;
    conv = "";
    tools.clear();
    clear(log);
    msg.clear();
    saveBtn.disabled = true;
    void detachAll(); // a new chat starts with nothing attached
    input.focus();
  }

  const attachedIds = () => attached.map((x) => x.a.id);

  // insertInto puts a draft into a note or sermon. With exactly one on screen that is the one; otherwise it asks which,
  // offering the ones on screen first and then any note or sermon by title. The chat never picks one by itself.
  async function insertInto(md: string, note: Message, anchor: HTMLElement) {
    const docs = shownDocs();
    if (docs.length === 1) {
      docs[0].insert(md);
      return note.ok(`Inserted into “${docs[0].title() || "Untitled"}”.`);
    }
    let saved: InsertTarget[] | null = null;
    pickerPopover<InsertTarget>(anchor, {
      title: "Insert into which note?", placeholder: "Search your notes and sermons", className: "note-pick", empty: "Nothing with that title. Use New note to keep the draft.",
      async load(query) {
        saved ??= (await listNotesAndSermons()).map((x) => ({ kind: x.kind, id: x.id, title: x.title, open: false }));
        const open = docs.map((d): InsertTarget => ({ kind: d.kind, id: d.id() ?? "", title: d.title() || "Untitled", open: true }));
        return orderTargets(open, saved, query).slice(0, 60);
      },
      row: (x) => [h("span", { class: "pick-kind", "aria-hidden": "true" }, x.kind === "sermon" ? "§" : "¶"),
        h("span", { class: "pick-main" }, h("span", { class: "pick-text" }, x.title), h("span", { class: "pick-where" }, `${x.kind === "sermon" ? "Sermon" : "Note"}${x.open ? " · open now" : ""}`))],
      async choose(x, say) {
        const live = docs.find((d) => d.id() === x.id && d.kind === x.kind);
        if (live) {
          closePopover();
          live.insert(md);
          return note.ok(`Inserted into “${x.title}”.`);
        }
        try {
          if (x.kind === "note") {
            const n = await run<Note>("note.get", { id: x.id });
            await run("note.update", { id: x.id, body: `${n.body.replace(/\s+$/, "")}\n\n${md}\n` });
          } else {
            const d = await run<{ body: string }>("document.get", { id: x.id });
            await run("document.update", { id: x.id, body: `${d.body.replace(/\s+$/, "")}\n\n${md}\n` });
          }
        } catch (e) {
          return say(e instanceof Error ? e.message : "Could not insert there.");
        }
        closePopover();
        note.ok(`Added to the end of “${x.title}”.`);
      },
    });
  }

  // attachTo is how the rest of the app attaches something to the chat ("Ask about this"): it becomes a chip, and nothing
  // ties the chat to it silently.
  const attachTo = (spec: AttachSpec) => attach(spec);

  off();
  return { el, refresh, attachTo };
}
