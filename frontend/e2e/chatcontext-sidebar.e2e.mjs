// T71, the AI chat's + button and the sidebar's notes, in the real app on a copy of the scratch library, against a stand-in
// model this file starts on 127.0.0.1 (a local model in Settings, so no key is saved and nothing leaves the computer; it
// records every request, so the checks read what a provider would have received).
//
//   1. A new chat has no attachment and ties itself to no note (the request holds the question and nothing else).
//   2. + attaches a note, a passage and a file as chips; they are sent with each message and until removed; Insert into
//      note puts a draft in the one note on screen, and asks which when none is.
//   3. A licence-limited book is shortened (the chip says so), and a file over the limits is refused with the limit named.
//   4. The sidebar's Notes tool lists only the notes related to what is open: a passage, a book, a note; and says so in a
//      line when nothing is, with a search box.
//   5. Search finds a note and shows it; a pin keeps it at the top whatever is open, can be reordered, and survives a restart.
// Screenshots (t71-*.png), light and dark.

import { createServer } from "node:http";
import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { openFromLibrary } from "./book.e2e.mjs";
import { longEpub } from "./fixtures.mjs";

const fake = { server: null, url: "", reqs: [] };
const pause = (ms) => new Promise((r) => setTimeout(r, ms));

// The stand-in model: it answers every message with a sentence, or with a draft when the message asks for one.
async function handle(req, res) {
  if (req.method === "GET" && req.url === "/v1/models") {
    res.writeHead(200, { "Content-Type": "application/json" });
    return res.end(JSON.stringify({ data: [{ id: "stand-in" }] }));
  }
  if (req.method !== "POST" || req.url !== "/v1/chat/completions") {
    res.writeHead(404);
    return res.end();
  }
  let raw = "";
  for await (const c of req) raw += c;
  const body = JSON.parse(raw);
  fake.reqs.push(body);
  const ask = body.messages.at(-1).content ?? "";
  const pieces = ask.includes("draft") ? ["Here is a draft:\n\n", "```draft\n", "T71-DRAFT-WORDS: grace alone.\n", "```\n"] : ["Noted. ", "I read what you attached."];
  res.writeHead(200, { "Content-Type": "text/event-stream" });
  for (const t of pieces) {
    res.write(`data: ${JSON.stringify({ choices: [{ delta: { content: t } }] })}\n\n`);
    await pause(20);
  }
  res.end("data: [DONE]\n\n");
}

async function startFake() {
  fake.reqs = [];
  fake.server = createServer((req, res) => void handle(req, res).catch(() => res.destroy()));
  await new Promise((ok) => fake.server.listen(0, "127.0.0.1", ok));
  fake.url = `http://127.0.0.1:${fake.server.address().port}/v1`;
}

async function stopFake() {
  if (!fake.server) return;
  fake.server.closeAllConnections?.();
  await new Promise((ok) => fake.server.close(() => ok()));
  fake.server = null;
}

// what the stand-in last received: the system message, and the last message of the person.
const lastSystem = () => fake.reqs.at(-1).messages[0].content;
const lastUser = () => fake.reqs.at(-1).messages.at(-1).content;

async function openSidebar(page, tab) {
  if (!(await page.locator("#rightbar").isVisible().catch(() => false))) await page.keyboard.press("Control+Period");
  await page.locator("#rightbar [role=tab]", { hasText: tab }).first().click();
}

async function ask(page, text) {
  const before = await page.locator("#rightbar .chat-a").count();
  const input = page.locator("#rightbar .chat-input");
  await input.click();
  await page.keyboard.type(text, { delay: 3 });
  await page.keyboard.press("Enter");
  await page.waitForFunction((n) => {
    const a = [...document.querySelectorAll("#rightbar .chat-a")];
    return a.length > n && a.at(-1).dataset.state === "done";
  }, before, { timeout: 30000 });
}

// plusItem opens the + menu and chooses an item.
async function plusItem(page, name) {
  await page.locator("#rightbar .chat-plus").click();
  await page.locator(".popover .chat-plus-item", { hasText: name }).click();
}

async function pickFrom(page, typed) {
  const input = page.locator(".popover input[type=search]");
  await input.waitFor();
  await input.fill(typed);
  // The list is drawn again for what was typed a moment later; wait for that, so Enter takes the right row.
  await page.waitForFunction((w) => document.querySelector(".popover .pick-row")?.textContent.toLowerCase().includes(w.toLowerCase()), typed, { timeout: 10000 });
}

const chipTexts = (page) => page.locator("#rightbar .chat-chip").evaluateAll((els) => els.map((e) => e.querySelector(".chat-chip-name").textContent));

// shotBoth takes the screenshot in the light and in the dark scheme.
async function shotBoth(t, light, dark) {
  await t.page.emulateMedia({ colorScheme: "light" });
  await t.settled();
  await t.shot(light);
  await t.page.emulateMedia({ colorScheme: "dark" });
  await t.settled();
  await t.app.shot(dark);
  await t.page.emulateMedia({ colorScheme: null });
}

async function useStandIn(app) {
  await app.run("assistant.config.set", { provider: "local", base_url: fake.url, model: "stand-in", confirm: true });
}

// addLongBook puts a book with a lot of text in the scratch library, as a personal copy (a quoting limit of 2,000 characters).
async function addLongBook(t, title) {
  const { app } = t;
  const dir = join(dirname(app.library), "t71-books");
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "t71-limited.epub"), longEpub(title, 4, 30));
  await app.run("library.add", { paths: [dir] });
  let item;
  for (let i = 0; i < 40 && !item; i++) {
    item = (await app.run("library.items", { text: title, limit: 5 })).items.find((x) => x.status === "online");
    if (!item) await pause(250);
  }
  if (!item) throw new Error(`${title} is not in the library`);
  await app.run("library.set_licence", { item_ids: [item.id], type: "personal_purchase" });
  return item;
}

const BOOK = "T71 Limited Book";

export default [
  {
    row: "AI chat: a new chat has no attachment; + attaches a note, a passage and a file, sent until removed; Insert into note asks which when none is open",
    shot: "t71-chat-light.png",
    timeout: 180000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await startFake();
      try {
        await useStandIn(app);
        const grace = await app.run("note.create", { title: "T71 Grace note", body: "Saved by grace alone, T71-NOTE-MARKER." });
        const target = await app.run("note.create", { title: "T71 Target note", body: "Original words." });
        const file = join(dirname(app.library), "t71-file.md");
        writeFileSync(file, "# T71 file\n\nT71-FILE-MARKER, words from a file on this computer.\n");
        await page.evaluate((f) => { window.go.main.App.PickDocument = async () => f; }, file);

        // A note is open on screen, but the chat is tied to nothing: no chip, and the request holds only the question.
        await t.openNote("Open note body.", "T71 Open note");
        await openSidebar(page, "AI chat");
        t.assert.equal(await page.locator("#rightbar .chat-chip").count(), 0, "a new chat has no attachment");
        await ask(page, "Hello T71");
        t.assert.equal(lastUser(), "Hello T71", "the question is sent as typed, with nothing about the open note");
        t.assert.ok(!/Attached|T71 Open note|Open in Glossa now/.test(lastSystem() + lastUser()), "nothing tied to the open note");

        // + attaches a note, a passage and a file.
        await plusItem(page, "A note or sermon");
        await pickFrom(page, "T71 Grace");
        await page.keyboard.press("Enter");
        await page.locator("#rightbar .chat-chip", { hasText: "T71 Grace note" }).waitFor();
        await plusItem(page, "A book or Bible passage");
        await pickFrom(page, "Romans 8:28");
        await page.keyboard.press("Enter");
        await page.locator("#rightbar .chat-chip", { hasText: "Romans 8:28" }).waitFor();
        await plusItem(page, "A file from this computer");
        await page.locator("#rightbar .chat-chip", { hasText: "t71-file.md" }).waitFor();
        t.assert.equal((await chipTexts(page)).length, 3);

        // They are sent with the next message, and again with the one after.
        const mods = await app.run("bible.modules", { kind: "bible" });
        const verse = (await app.run("bible.read", { module: mods[0].id, ref: "Romans 8:28" })).verses[0].text.trim().split(/\s+/).slice(0, 3).join(" ");
        await ask(page, "What do these say?");
        for (const want of ["Attached note: T71 Grace note", "T71-NOTE-MARKER", "Attached passage: Romans 8:28", verse, "Attached file: t71-file.md", "T71-FILE-MARKER"]) {
          t.assert.ok(lastSystem().includes(want), `the provider did not receive "${want}"`);
        }
        t.assert.equal(lastUser(), "What do these say?");
        t.assert.equal((await chipTexts(page)).length, 3, "the chips stay after sending");
        await ask(page, "And again?");
        t.assert.ok(lastSystem().includes("T71-NOTE-MARKER"), "still attached for the next message");
        await page.locator("#rightbar .chat-chip", { hasText: "t71-file.md" }).hover();
        t.assert.ok((await page.locator("#rightbar .chat-chip", { hasText: "t71-file.md" }).getAttribute("title")).includes("Sent in full"), "the tooltip says how much was sent");

        // The + menu with its chips, light and dark.
        await page.locator("#rightbar .chat-plus").click();
        await page.locator(".popover .chat-plus-item").first().waitFor();
        await shotBoth(t, "t71-chat-light.png", "t71-chat-dark.png");
        await page.keyboard.press("Escape");

        // Removing a chip stops it being sent.
        await page.locator("#rightbar .chat-chip", { hasText: "t71-file.md" }).locator(".chat-chip-x").click();
        await ask(page, "Without the file?");
        t.assert.ok(!lastSystem().includes("T71-FILE-MARKER") && lastSystem().includes("T71-NOTE-MARKER"), "a removed chip is not sent");

        // Insert into note: with exactly one note on screen it goes there.
        await ask(page, "Please write a draft");
        await page.locator("#rightbar .draft-card").last().getByRole("button", { name: "Insert into note" }).click();
        await page.locator("#rightbar .draft-card .msg.ok").last().waitFor({ timeout: 10000 });
        t.assert.ok((await t.saved()).includes("T71-DRAFT-WORDS"), "the draft went into the open note");

        // ... and with none on screen it asks which, and the open note is not assumed.
        await page.evaluate(() => { location.hash = "#reader"; });
        await page.locator(".study-grid").first().waitFor();
        await page.locator("#rightbar .draft-card").last().getByRole("button", { name: "Insert into note" }).click();
        await pickFrom(page, "T71 Target");
        await page.keyboard.press("Enter");
        await page.waitForFunction(async (id) => JSON.parse(await window.go.main.App.Run("note.get", JSON.stringify({ id }))).body.includes("T71-DRAFT-WORDS"), target.id, { timeout: 10000 });
        t.assert.ok(!(await app.run("note.get", { id: grace.id })).body.includes("T71-DRAFT-WORDS"), "the other note was left alone");

        // New chat starts with nothing attached.
        await page.locator("#rightbar").getByRole("button", { name: "New chat" }).click();
        t.assert.equal(await page.locator("#rightbar .chat-chip").count(), 0, "New chat removes the chips");
        t.shotTaken = true;
      } finally {
        await stopFake();
      }
    },
  },
  {
    row: "AI chat: a licence-limited book is shortened (the chip says so), and a file over the limits is refused with the limit named",
    shot: "t71-chat-limits.png",
    timeout: 180000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await startFake();
      try {
        await useStandIn(app);
        await addLongBook(t, BOOK);
        await openSidebar(page, "AI chat");

        await plusItem(page, "A book or Bible passage");
        await pickFrom(page, BOOK);
        await page.locator(".popover .pick-row", { hasText: BOOK }).first().click();
        await page.locator(".popover .chat-section-pop").getByRole("button", { name: "Attach" }).click();
        const chip = page.locator("#rightbar .chat-chip", { hasText: BOOK });
        await chip.waitFor();
        t.assert.equal(await chip.getAttribute("data-state"), "shortened");
        t.assert.ok((await chip.getAttribute("title")).includes("quoting limit"), await chip.getAttribute("title"));
        await ask(page, "What is in the book?");
        const sent = lastSystem().split("=== Attached book:")[1].split("=== End of attachment ===")[0];
        t.assert.ok(sent.includes("Opening words of chapter 1") && sent.length < 2400, `the book was shortened to the licence limit (${sent.length} characters)`);
        t.assert.ok(sent.includes("Shortened to about"), "the provider is told the text was shortened");
        await t.shot("t71-chat-limits.png");

        // A file over the byte limit, and one with too much text, are refused and say why.
        const dir = dirname(app.library);
        writeFileSync(join(dir, "t71-big.txt"), Buffer.alloc(5 * 1024 * 1024 + 10, "a"));
        writeFileSync(join(dir, "t71-long.txt"), "word ".repeat(30000));
        for (const [name, say] of [["t71-big.txt", "5 MB"], ["t71-long.txt", "100,000"]]) {
          await page.evaluate((f) => { window.go.main.App.PickDocument = async () => f; }, join(dir, name));
          await plusItem(page, "A file from this computer");
          await page.locator("#rightbar .msg.error", { hasText: say }).waitFor({ timeout: 10000 });
        }
        t.assert.equal(await page.locator("#rightbar .chat-chip", { hasText: "t71-" }).count(), 0, "a refused file is not attached");
        t.shotTaken = true;
      } finally {
        await stopFake();
      }
    },
  },
  {
    row: "Sidebar notes: only the notes related to what is open; a search finds any note; a pin stays on top, reorders and survives a restart",
    shot: "t71-sidebar-light.png",
    timeout: 300000,
    async run(t) {
      const { app } = t;
      let page = t.page;
      await t.reset();
      const book = await addLongBook(t, BOOK);
      const mk = (title, extra = {}) => app.run("note.create", { title, body: "", ...extra });
      const hope = await mk("T71 Hope");
      const grace = await mk("T71 Grace", { tags: ["t71tag"] });
      await app.run("note.update", { id: grace.id, body: `Read [Hope](#notes/note/${hope.id}).` });
      await mk("T71 Faith", { body: `See [Grace](#notes/note/${grace.id}).`, tags: ["other"] });
      await mk("T71 Works", { body: `Back to [Grace](#notes/note/${grace.id}).` });
      await mk("T71 Tagged", { tags: ["t71tag"] });
      await mk("T71 Unrelated", { ref: "John 1:1", tags: ["zzz"] });
      await mk("T71 On Romans", { ref: "Romans 8:28" });
      await mk("T71 In the book", { item_id: book.id, locator: { section: 1, para: 1, offset: 0, end_para: 1, end_offset: 5, text: "Chapt" } });
      const cards = () => page.locator("#rightbar .notes-panel .side-card").evaluateAll((els) => els.map((e) => e.querySelector(".side-note-title").textContent));
      const shown = async () => (await cards()).filter((x) => x.startsWith("T71 "));
      const settle = async (want) => {
        await page.waitForFunction((w) => {
          const got = [...document.querySelectorAll("#rightbar .notes-panel .side-card .side-note-title")].map((e) => e.textContent).filter((x) => x.startsWith("T71 "));
          return got.length === w.length && w.every((x) => got.includes(x));
        }, want, { timeout: 15000 }).catch(async () => { throw new Error(`the panel shows ${JSON.stringify(await shown())}, not ${JSON.stringify(want)}`); });
      };

      await openSidebar(page, "Notes");

      // A note: the notes it links to, those that link to it, and those sharing its tags, and no others.
      await page.evaluate((id) => { location.hash = `#notes/note/${id}`; }, grace.id);
      await settle(["T71 Hope", "T71 Faith", "T71 Works", "T71 Tagged"]);

      // A passage: the notes on its verses.
      await page.evaluate(() => { location.hash = "#passage/Rom.8"; });
      await settle(["T71 On Romans"]);

      // A book: the notes made in it.
      await openFromLibrary(t, BOOK, "Read");
      await openSidebar(page, "Notes");
      await settle(["T71 In the book"]);

      // Nothing related: one line, and the search box.
      await page.evaluate(() => { location.hash = "#library"; });
      await page.locator("#rightbar .notes-panel .side-empty").waitFor({ timeout: 10000 });
      t.assert.deepEqual(await shown(), []);
      t.assert.ok(await page.locator("#rightbar .notes-panel .side-search").isVisible(), "the search box is there");

      // Search finds any note, by title or text, and shows it in the panel.
      const search = page.locator("#rightbar .notes-panel .side-search");
      await search.fill("T71 Unrelated");
      await settle(["T71 Unrelated"]);
      await page.locator("#rightbar .side-card", { hasText: "T71 Unrelated" }).locator(".side-note").click();
      await page.locator("#rightbar .side-page").waitFor({ state: "visible" });
      await page.locator("#rightbar .side-page .crumb-back").click();
      await page.locator("#rightbar .notes-panel .side-search").waitFor({ state: "visible" });

      // Pin two notes from the search results; they stay at the top whatever is open.
      const pin = (title) => page.locator("#rightbar .side-card", { hasText: title }).locator(".side-pin");
      await pin("T71 Unrelated").click();
      await search.fill("T71 Faith");
      await settle(["T71 Unrelated", "T71 Faith"]);
      await pin("T71 Faith").click();
      await search.fill("");
      const pinned = () => page.locator("#rightbar .side-group.pinned .side-card .side-note-title").allTextContents();
      t.assert.deepEqual(await pinned(), ["T71 Unrelated", "T71 Faith"]);
      await page.evaluate((id) => { location.hash = `#notes/note/${id}`; }, grace.id);
      await settle(["T71 Hope", "T71 Works", "T71 Tagged", "T71 Unrelated", "T71 Faith"]);
      t.assert.deepEqual(await pinned(), ["T71 Unrelated", "T71 Faith"], "the pins stay on top, and are not listed twice");

      // Reorder with the keyboard (dragging works the same way).
      await page.locator("#rightbar .side-group.pinned .side-card", { hasText: "T71 Faith" }).locator(".side-note").focus();
      await page.keyboard.press("Alt+ArrowUp");
      await page.waitForFunction(() => document.querySelector("#rightbar .side-group.pinned .side-note-title")?.textContent === "T71 Faith");
      t.assert.deepEqual(await pinned(), ["T71 Faith", "T71 Unrelated"]);
      await shotBoth(t, "t71-sidebar-light.png", "t71-sidebar-dark.png");

      // Unpin removes it; pin it again from a search so the restart has two pins.
      await pin("T71 Unrelated").click();
      t.assert.deepEqual(await pinned(), ["T71 Faith"]);
      await search.fill("T71 Unrelated");
      await settle(["T71 Faith", "T71 Unrelated"]);
      await page.locator("#rightbar .side-group.related .side-card", { hasText: "T71 Unrelated" }).locator(".side-pin").click();
      await search.fill("");
      t.assert.deepEqual(await pinned(), ["T71 Faith", "T71 Unrelated"]);

      // A pin survives a restart.
      await app.restart();
      page = app.page;
      await page.waitForSelector(".shell", { timeout: 30000 });
      await page.evaluate(() => { location.hash = "#library"; });
      await openSidebar(page, "Notes");
      await page.locator("#rightbar .side-group.pinned .side-card").first().waitFor({ timeout: 15000 });
      t.assert.deepEqual(await pinned(), ["T71 Faith", "T71 Unrelated"], "the pins and their order are still there after a restart");
      t.shotTaken = true;
    },
  },
];
