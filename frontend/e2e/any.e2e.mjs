// T49, Any as a plugin in the real app, against a fake Any (e2e/fake-any.mjs; the real Any app on this computer is
// never reached: the plugin is given the fake's address, typed in its card, and no usual address). It checks, as a
// person sees it: Any ships off in Settings → Plugins and is not under Connections, its card finds Any and pairs
// with one press; menus offer Send to Any only while it is usable, changing without reopening the note; the send
// dialog with its supertag and properties; the saved choice used next time; update, import and the question when
// both sides changed; "Sync with Any now" with its summary and the list that needs you; the sync when Glossa
// opens and its switch; Remove and Add back keeping the links; and moving over from the Go connection.
// Screenshots (t49-*.png) at 1536 x 816, and one of the send dialog at 800 px.

import { createHash } from "node:crypto";
import { DatabaseSync } from "node:sqlite";
import { join } from "node:path";
import { SERMON_TYPE, TASK_TYPE } from "./fake-any.mjs";
import { answerWith, callPlugin, pagesNamed, pairAny, putAnyInState } from "./anyplugin.mjs";

const openOn = async (page, hash = "#settings/plugins") => {
  await page.evaluate((h) => { location.hash = h; }, hash);
  await page.locator(".settings-section:visible").first().waitFor();
};
const open = (t, hash) => openOn(t.page, hash);

const card = (page) => page.locator(".plugin-card[data-plugin=any]");

// shot1536 takes one screenshot at 1536 x 816 (light), then puts the window back.
async function shot1536(t, name) {
  await t.app.resize(1536, 816);
  await t.page.emulateMedia({ colorScheme: "light" });
  await t.settled();
  await t.app.shot(name);
  await t.app.resize(1480, 950);
  await t.page.emulateMedia({ colorScheme: null });
}

const openMenu = async (t, label = "Note actions") => {
  await t.page.locator(`${t.root} button[aria-label='${label}']`).click();
  await t.page.locator(".popover [role=menuitem]").first().waitFor();
};
const menuLabels = async (t, label) => { await openMenu(t, label); const l = await t.page.locator(".popover [role=menuitem]").allInnerTexts(); await t.page.keyboard.press("Escape"); return l; };
const flash = (t, text) => t.page.locator("#flash.show", { hasText: text });
const dialog = (t) => t.page.locator("dialog.plugin-dialog");
// toMyWork shows My work's list of notes (with its New menu), coming from somewhere else.
const toMyWork = async (t) => {
  await t.page.evaluate(() => { location.hash = "#settings/plugins"; });
  await t.settled();
  await t.page.evaluate(() => { location.hash = "#notes"; });
  await t.page.locator(".new-btn:visible").first().waitFor({ timeout: 15000 });
};
const openNoteById = async (t, id) => {
  await t.settled();
  await t.page.evaluate((x) => { location.hash = `#notes/note/${x}`; }, id);
  await t.current(".note-page");
  t.id = id;
};

// What the Go connection to Any kept is written into the library while the app is closed, as the first start after
// the update finds it. The Go connection hashed with SHA-256 over each part and a zero byte.
const sha = (...parts) => { const h = createHash("sha256"); for (const p of parts) { h.update(p); h.update(Buffer.from([0])); } return h.digest("hex"); };

const checks = [
  {
    row: "Any: ships off in Settings → Plugins, not under Connections; says what it asks for; found at a typed address, pairs with one press, and shows the space",
    shot: "t49-card-1536x816.png",
    timeout: 300000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      app.any.forget();
      await open(t);
      const c = card(page);
      await c.waitFor();
      t.assert.equal(await c.getByRole("switch", { name: "Use Any" }).isChecked(), false, "Any is off at first");
      t.assert.ok((await c.innerText()).includes("Off until you turn it on."), "the switch says it is off while off");
      t.assert.ok((await c.innerText()).includes("Included"), "it is marked as one that comes with Glossa");
      await c.locator("details.plugin-perms summary").click();
      const perms = await c.locator("details.plugin-perms").innerText();
      for (const want of ["Read and change your notes and sermons. It can't delete anything.", "Remember which of your items match which items outside Glossa.", "Keep one key or password in your computer's password store.",
        "Talk to a program on this computer (port 31310).", "Talk to a program on this computer (port 31009).", "Talk to one program on this computer, at an address you type in its settings."]) {
        t.assert.ok(perms.includes(want), `missing "${want}" in ${perms}`);
      }
      t.assert.ok(!/net:|items\.|[a-z]+_[a-z]+/.test(perms), `jargon in: ${perms}`);
      // Not under Connections any more; the Privacy page says what it sends.
      await open(t, "#settings/connections");
      t.assert.equal(await page.locator(".connection[data-connection=any]").count(), 0, "Any is still listed under Connections");
      await open(t, "#settings/privacy");
      const dt = page.locator(".settings-section:visible dt", { hasText: /^Any$/ });
      await dt.waitFor();
      const dd = await dt.locator("xpath=following-sibling::dd[1]").innerText();
      t.assert.ok(dd.includes("nothing leaves this computer") && dd.includes("Off"), dd);
      await page.waitForTimeout(400);
      t.assert.equal(app.any.requests().length, 0, "nothing is asked of Any while it is off");

      // On: nothing answers at the usual addresses (the check set none), so the card says so, in plain words.
      await open(t);
      await c.getByRole("switch", { name: "Use Any" }).click();
      await c.locator(".plugin-status", { hasText: "couldn’t find the Any app" }).waitFor({ timeout: 20000 });
      // Pairing before Any is found says so in plain words, and pairs nothing.
      await c.locator("[data-plugin-button=pair]").click();
      await page.locator(".msg.error", { hasText: "couldn’t find the Any app" }).waitFor({ timeout: 15000 });
      t.assert.equal((await app.run("plugin.card", { id: "any" })).buttons.some((b) => b.id === "unpair"), false, "it paired though Any was not found");
      // An address that is not on this computer is refused in plain words, and nothing is allowed.
      const input = c.locator("input[data-field=address]");
      await input.fill("example.com:31310");
      await c.locator("[data-field-save=address]").click();
      await page.locator(".msg.error", { hasText: "not on this computer" }).waitFor({ timeout: 10000 });
      t.assert.equal(app.any.requests().length, 0, "an address off this computer was asked");
      // The fake's own address, typed: found, not paired yet.
      await input.fill(app.any.address);
      await c.locator("[data-field-save=address]").click();
      await c.locator(".plugin-status", { hasText: "Any is running (2 spaces are available), but Glossa is not paired with it yet." }).waitFor({ timeout: 20000 });
      t.assert.ok(!(await c.innerText()).includes("Off until you turn it on."), "the switch says nothing about being off while it is on");
      t.assert.ok((await c.innerText()).includes("other programs on this computer can reach it too"), "says Any does not check which apps connect");
      for (const q of app.any.requests()) t.assert.ok(q === "GET /v1/spaces" || q === "GET /v1/health", `asked before pairing: ${q}`);
      t.assert.equal(await c.locator("[data-plugin-button=unpair]").count(), 0);
      await shot1536(t, "t49-pair-1536x816.png");

      // Pair: one press, then the space.
      await c.locator("[data-plugin-button=pair]").click();
      const dlg = dialog(t);
      await dlg.waitFor({ timeout: 20000 });
      t.assert.ok((await dlg.innerText()).includes("New notes and sermons go here."), await dlg.innerText());
      await dlg.locator("select").selectOption({ label: "Study" });
      await dlg.locator("[data-plugin-ok]").click();
      await c.locator(".plugin-status", { hasText: "Connected to Any. 2 spaces are available." }).waitFor({ timeout: 20000 });
      await c.locator(".plugin-status", { hasText: "go to the space Study" }).waitFor();
      t.assert.equal(await c.locator("[data-plugin-button=pair]").count(), 0, "Pair is still offered once paired");
      await c.locator("[data-plugin-button=unpair]").waitFor();
      await c.locator("[data-plugin-button=space]").waitFor();
      t.assert.equal((await app.run("plugin.card", { id: "any" })).problem ?? "", "");
      t.assert.deepEqual(app.any.forbidden(), []);
      await t.shot("t49-card-1536x816.png");
      await shot1536(t, "t49-card-1536x816.png");

      // Unpair: Pair is back.
      await c.locator("[data-plugin-button=unpair]").click();
      await c.locator("[data-plugin-button=pair]").waitFor({ timeout: 15000 });
      await app.run("plugin.disable", { id: "any" });
    },
  },
  {
    row: "Any: Send to Any is absent while it is off or not paired, appears without reopening the note, and goes again when it is turned off",
    shot: "t49-usable-1536x816.png",
    timeout: 300000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await putAnyInState(app);
      const n = await t.openNote("Words to send.", "Usable note");
      let l = await menuLabels(t);
      t.assert.ok(!l.includes("Send to Any") && !l.includes("Change supertag and properties…"), `offered while off: ${l.join(" | ")}`);
      await app.run("plugin.enable", { id: "any" });
      await page.evaluate(() => window.dispatchEvent(new Event("focus")));
      await page.waitForTimeout(800);
      l = await menuLabels(t);
      t.assert.ok(!l.includes("Send to Any"), `offered before pairing: ${l.join(" | ")}`);
      // The pairing happens while the menu is open: the entry is added to it.
      await openMenu(t);
      t.assert.ok(!(await page.locator(".popover [role=menuitem]").allInnerTexts()).includes("Send to Any"));
      await pairAny(app);
      await page.getByRole("menuitem", { name: "Send to Any" }).waitFor({ timeout: 15000 });
      t.assert.ok((await page.locator(".popover [role=menuitem]").allInnerTexts()).includes("Change supertag and properties…"));
      await t.shot("t49-usable-1536x816.png");
      await page.keyboard.press("Escape");
      // My work: Import from Any and Sync with Any now are offered beside it.
      await toMyWork(t);
      await page.locator(".new-btn:visible").first().click();
      const work = await page.locator(".popover [role=menuitem]").allInnerTexts();
      t.assert.ok(work.includes("Import from Any…") && work.includes("Sync with Any now"), work.join(" | "));
      await page.keyboard.press("Escape");
      // Turned off: gone from the note again, and from My work.
      await app.run("plugin.disable", { id: "any" });
      await page.evaluate(() => window.dispatchEvent(new Event("focus")));
      await page.waitForTimeout(800);
      await toMyWork(t);
      await page.locator(".new-btn:visible").first().click();
      const gone = await page.locator(".popover [role=menuitem]").allInnerTexts();
      t.assert.ok(!gone.includes("Import from Any…") && !gone.includes("Sync with Any now"), gone.join(" | "));
      await page.keyboard.press("Escape");
      await openNoteById(t, n.id);
      l = await menuLabels(t);
      t.assert.ok(!l.includes("Send to Any"), `still offered after turning it off: ${l.join(" | ")}`);
    },
  },
  {
    row: "Any: Send to Any asks for the supertag and which Glossa field fills each property, sends them, remembers the choice, and updates the same page",
    shot: "t49-send-1536x816.png",
    timeout: 360000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await putAnyInState(app, { on: true });
      await pairAny(app);
      app.any.forget();
      const n = await app.run("note.create", { title: "Romans note", body: "Grace is **free** to all.", ref: "Rom 8:1", tags: ["faith", "despair"] });
      await openNoteById(t, n.id);

      // The first send asks for the supertag: Plain page first, then the space's own types (not Any's built-in ones).
      await openMenu(t);
      await page.getByRole("menuitem", { name: "Send to Any" }).click();
      const dlg = dialog(t);
      await dlg.waitFor({ timeout: 20000 });
      t.assert.deepEqual(await dlg.locator("select option").allInnerTexts(), ["Plain page", "Sermon notes", "Task"]);
      t.assert.ok((await dlg.innerText()).includes("A supertag gives a page its own properties in Any."));
      await dlg.locator("select").selectOption({ label: "Sermon notes" });
      await dlg.locator("[data-plugin-ok]").click();

      // Then each of its properties with the Glossa fields that fit, or Leave empty. A yes/no property is not offered.
      const props = dialog(t);
      await props.locator(".plugin-mapping").waitFor({ timeout: 20000 });
      t.assert.deepEqual(await props.locator(".plugin-mapping th").allInnerTexts(), ["Passages", "Topics", "Preached", "Words"]);
      const offered = (row) => props.locator(`select[data-row=${row}] option`).allInnerTexts();
      t.assert.deepEqual(await offered("p-passages"), ["Leave empty", "Title", "Passages", "Theme (sermons)", "Kind of document (sermons)"]);
      t.assert.deepEqual(await offered("p-topics"), ["Leave empty", "Tags"]);
      t.assert.deepEqual(await offered("p-preached"), ["Leave empty", "Date created", "Date changed", "Preached on (sermons)"]);
      t.assert.deepEqual(await offered("p-words"), ["Leave empty", "Word count"]);
      t.assert.equal(await props.locator("select[data-row=p-passages]").inputValue(), "passages", "a property called Passages is suggested the passages");
      await props.locator("select[data-row=p-topics]").selectOption({ label: "Tags" });
      await props.locator("select[data-row=p-preached]").selectOption({ label: "Date created" });
      await props.locator("select[data-row=p-words]").selectOption({ label: "Leave empty" });
      await t.shot("t49-send-1536x816.png");
      await shot1536(t, "t49-send-1536x816.png");
      // The dialog at about 800 px wide.
      await app.resize(800, 800);
      await t.settled();
      const sideways = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      t.assert.ok(sideways <= 1, `the send dialog scrolls sideways by ${sideways}px at 800 px`);
      await app.shot("t49-send-800px.png");
      await app.resize(1480, 950);
      await props.locator("[data-plugin-ok]").click();
      await flash(t, "Sent to Any.").waitFor({ timeout: 20000 });
      await flash(t, "Any has no option called “despair” in Topics").waitFor({ timeout: 15000 });

      const sent = pagesNamed(app, "Romans note");
      t.assert.equal(sent.length, 1);
      t.assert.equal(sent[0].type, SERMON_TYPE);
      t.assert.equal(sent[0].space, "space-study");
      t.assert.equal(sent[0].vals[SERMON_TYPE]["p-passages"], "Romans 8:1");
      t.assert.deepEqual(sent[0].vals[SERMON_TYPE]["p-topics"], ["o-faith"]);
      t.assert.ok(sent[0].vals[SERMON_TYPE]["p-preached"].$date.startsWith("20"), JSON.stringify(sent[0].vals));
      t.assert.equal(sent[0].vals[SERMON_TYPE]["p-words"], undefined, "a property left empty was filled");
      t.assert.ok(sent[0].markdown.includes("Grace is **free** to all."), sent[0].markdown);
      t.assert.deepEqual(app.any.forbidden(), [], "Glossa made a request it must never make");

      // Edit and send again: no question, the same page changes, and its properties are sent again.
      await t.focusEnd();
      await t.type(" And more.");
      await t.saved();
      await openMenu(t);
      await page.getByRole("menuitem", { name: "Send to Any" }).click();
      await flash(t, "Updated in Any.").waitFor({ timeout: 20000 });
      t.assert.equal(await page.locator("dialog[open]").count(), 0, "the saved choice should need no question");
      const after = pagesNamed(app, "Romans note");
      t.assert.equal(after.length, 1, "re-sending made a duplicate");
      t.assert.ok(after[0].markdown.includes("And more."), after[0].markdown);

      // A second note goes with the saved choice at once.
      const m = await app.run("note.create", { title: "Second note", body: "More words.", ref: "John 3:16", tags: ["hope"] });
      await openNoteById(t, m.id);
      await openMenu(t);
      await page.getByRole("menuitem", { name: "Send to Any" }).click();
      await flash(t, "Sent to Any.").waitFor({ timeout: 20000 });
      t.assert.equal(await page.locator("dialog[open]").count(), 0, "the saved choice was not used for the next note");
      const second = pagesNamed(app, "Second note")[0];
      t.assert.equal(second.type, SERMON_TYPE);
      t.assert.deepEqual(second.vals[SERMON_TYPE]["p-topics"], ["o-hope"]);

      // Change supertag and properties…: the dialog again; the page keeps its text and takes the new type.
      await openMenu(t);
      await page.getByRole("menuitem", { name: "Change supertag and properties…" }).click();
      const again = dialog(t);
      await again.locator("select").waitFor({ timeout: 20000 });
      await again.locator("select").selectOption({ label: "Task" });
      await again.locator("[data-plugin-ok]").click();
      const tp = dialog(t);
      await tp.locator(".plugin-mapping").waitFor({ timeout: 20000 });
      await tp.locator("select[data-row=t-title]").selectOption({ label: "Title" });
      await tp.locator("select[data-row=t-free]").selectOption({ label: "Tags" });
      await tp.locator("[data-plugin-ok]").click();
      await flash(t, "Updated in Any.").waitFor({ timeout: 20000 });
      const retyped = pagesNamed(app, "Second note")[0];
      t.assert.equal(retyped.type, TASK_TYPE);
      t.assert.equal(retyped.vals[TASK_TYPE]["t-title"], "Second note");
      t.assert.deepEqual(retyped.vals[TASK_TYPE]["t-free"], ["hope"]);
      t.assert.deepEqual(app.any.forbidden(), []);

      // Any refuses a property: said in plain words, and the text still goes.
      app.any.rejectProps = "that value is not allowed";
      await t.focusEnd();
      await t.type(" Again.");
      await t.saved();
      await openMenu(t);
      await page.getByRole("menuitem", { name: "Send to Any" }).click();
      await flash(t, "Updated in Any.").waitFor({ timeout: 20000 });
      await flash(t, "Any didn’t accept").waitFor({ timeout: 15000 });
      t.assert.ok(pagesNamed(app, "Second note")[0].markdown.includes("Again."), "the text was not sent because a property was refused");
      app.any.rejectProps = "";
    },
  },
  {
    row: "Any: a page is imported as a note; when both sides changed Glossa asks and changes nothing until told; Keep both saves a copy",
    shot: "t49-conflict-1536x816.png",
    timeout: 360000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await putAnyInState(app, { on: true });
      await pairAny(app);
      app.any.forget();
      // Import: the picker in My work. A page of a supertag is in the list too, with its supertag after its title.
      app.any.seed("space-study", "Mercy sermon", "A sermon on mercy.", "bafy-sermon-type");
      app.any.seed("space-study", "Sermon seed", "A thought on **mercy**.");
      app.any.seed("space-study", "Other page", "nothing to do with it");
      await toMyWork(t);
      await page.locator(".new-btn:visible").first().click();
      await page.getByRole("menuitem", { name: "Import from Any…" }).click();
      const find = dialog(t);
      await find.waitFor({ timeout: 20000 });
      await find.locator("input[type=text]").fill("mercy");
      await find.locator("[data-plugin-ok]").click();
      const pick = dialog(t);
      await pick.locator("select").waitFor({ timeout: 20000 });
      t.assert.deepEqual((await pick.locator("select option").allInnerTexts()).sort(), ["Mercy sermon · Sermon notes", "Sermon seed"]);
      await shot1536(t, "t49a-import-1536x816.png");
      await pick.locator("select").selectOption({ label: "Sermon seed" });
      await pick.locator("[data-plugin-ok]").click();
      await flash(t, "Brought in from Any as a new note.").waitFor({ timeout: 20000 });
      const got = (await app.run("note.list")).find((x) => x.title === "Sermon seed");
      t.assert.ok(got && got.body === "A thought on **mercy**.", JSON.stringify(got));
      t.assert.deepEqual(app.any.forbidden(), []);

      // Both sides change: sending asks, and nothing changes until the person answers.
      const n = await app.run("note.create", { title: "Two edits", body: "first" });
      await openNoteById(t, n.id);
      await openMenu(t);
      await page.getByRole("menuitem", { name: "Send to Any" }).click();
      const first = dialog(t);
      await first.locator("select").waitFor({ timeout: 20000 });
      await first.locator("[data-plugin-ok]").click();
      await flash(t, "Sent to Any.").waitFor({ timeout: 20000 });
      // Once linked, the same entry says Update in Any.
      await openMenu(t);
      await page.getByRole("menuitem", { name: "Update in Any" }).waitFor({ timeout: 15000 });
      await page.keyboard.press("Escape");
      const pageId = pagesNamed(app, "Two edits")[0].id;
      await app.run("note.update", { id: n.id, body: "glossa edit" });
      app.any.edit(pageId, "Two edits", "any edit");
      await page.reload();
      await page.waitForSelector(".shell", { timeout: 30000 });
      await openNoteById(t, n.id);
      const ask = async () => {
        await openMenu(t);
        await page.getByRole("menuitem", { name: "Send to Any" }).click();
        await dialog(t).waitFor({ timeout: 20000 });
      };
      await ask();
      const dlg = dialog(t);
      const text = await dlg.innerText();
      t.assert.ok(text.includes("This note changed in both Glossa and Any") && text.includes("glossa edit") && text.includes("any edit"), text);
      t.assert.deepEqual(await dlg.locator("select option").allInnerTexts(), ["Keep Glossa’s version", "Keep Any’s version", "Keep both"]);
      t.assert.equal(app.any.pages().find((p) => p.id === pageId).markdown, "any edit", "nothing was sent while asking");
      t.assert.equal((await app.run("note.get", { id: n.id })).body, "glossa edit", "nothing was changed in Glossa while asking");
      await t.shot("t49-conflict-1536x816.png");
      await shot1536(t, "t49-conflict-1536x816.png");
      await dlg.getByRole("button", { name: "Not now" }).click();
      await page.waitForTimeout(500);
      t.assert.equal(app.any.pages().find((p) => p.id === pageId).markdown, "any edit", "closing the question changed something");
      await ask();
      await dialog(t).locator("select").selectOption({ label: "Keep both" });
      await dialog(t).locator("[data-plugin-ok]").click();
      await flash(t, "Updated in Any.").waitFor({ timeout: 20000 });
      t.assert.equal(app.any.pages().find((p) => p.id === pageId).markdown, "glossa edit", "Glossa's version went to Any");
      const copy = (await app.run("note.list")).find((x) => x.title === "Two edits (from Any)");
      t.assert.ok(copy && copy.body === "any edit", "Any's version was kept as a new note");
      t.assert.equal(pagesNamed(app, "Two edits").length, 1, "still one page in Any");
      t.assert.deepEqual(app.any.forbidden(), []);
    },
  },
  {
    row: "Any: Sync with Any now shows one summary and Last synced, lists what needs you (and a page removed in Any), and the choices settle it; an open note reloads",
    shot: "t49-sync-1536x816.png",
    timeout: 420000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await putAnyInState(app, { on: true });
      await pairAny(app);
      const mk = async (title) => {
        const n = await app.run("note.create", { title, body: `first ${title}` });
        await callPlugin(app, "any", "menu", { id: "send", where: "note", itemId: n.id }, answerWith());
        return { n, page: pagesNamed(app, title)[0].id };
      };
      const a = await mk("Only glossa");
      const b = await mk("Only any");
      const c = await mk("Both");
      const d = await mk("Neither");
      const e = await mk("Gone from Any");
      app.any.forget();
      await app.run("note.update", { id: a.n.id, body: "glossa changed" });
      app.any.edit(b.page, "Only any", "any changed");
      await app.run("note.update", { id: c.n.id, body: "glossa both" });
      app.any.edit(c.page, "Both", "any both");
      app.any.bin(e.page);

      // The card: nothing has synced yet; press the button.
      await open(t);
      const cd = card(page);
      await cd.locator("[data-plugin-sync=any]").waitFor({ timeout: 20000 });
      t.assert.equal(await cd.locator("[data-plugin-sync=any]").innerText(), "Sync with Any now");
      t.assert.equal(await cd.locator("[data-plugin-last=any]").innerText(), "Not synced yet.");
      await cd.locator("[data-plugin-sync=any]").click();
      await flash(t, "Synced 5 with Any: 1 updated there, 1 updated here, 2 need you").waitFor({ timeout: 30000 });
      await cd.locator("[data-plugin-last=any]", { hasText: "Last synced: just now" }).waitFor({ timeout: 10000 });
      t.assert.equal(app.any.pages().find((p) => p.id === a.page).markdown, "glossa changed", "only Glossa changed: the page was not updated");
      t.assert.equal((await app.run("note.get", { id: b.n.id })).body, "any changed", "only Any changed: the note was not updated");
      t.assert.equal((await app.run("note.get", { id: c.n.id })).body, "glossa both", "a conflict was changed");
      t.assert.equal(app.any.pages().find((p) => p.id === c.page).markdown, "any both", "a conflict was changed");
      // The one list: both-changed with its two sides, and the removed page with Send again and Unlink.
      const list = page.locator(".plugin-conflicts");
      await list.waitFor({ timeout: 15000 });
      t.assert.ok((await list.innerText()).startsWith("Needs you (2)"), await list.innerText());
      const both = list.locator(`.plugin-conflict[data-item='${c.n.id}']`);
      t.assert.ok((await both.innerText()).includes("glossa both") && (await both.innerText()).includes("any both"));
      for (const choice of ["glossa", "theirs", "both"]) await both.locator(`[data-choice=${choice}]`).waitFor();
      t.assert.deepEqual(await both.locator("button").allInnerTexts(), ["Keep Glossa’s", "Keep Any’s", "Keep both"]);
      const gone = list.locator(`.plugin-conflict[data-item='${e.n.id}']`);
      t.assert.ok((await gone.innerText()).includes("Page removed in Any"), await gone.innerText());
      t.assert.deepEqual(await gone.locator("button").allInnerTexts(), ["Send again", "Unlink"]);
      t.assert.equal((await app.run("note.get", { id: e.n.id })).body, "first Gone from Any", "the note of a removed page was touched");
      await t.shot("t49-sync-1536x816.png");
      await shot1536(t, "t49-sync-1536x816.png");
      // Unlink the removed page: the note stays, the link goes. Keep both for the conflict.
      await gone.locator("[data-choice=theirs]").click();
      await page.locator(`.plugin-conflict[data-item='${e.n.id}']`).waitFor({ state: "detached", timeout: 15000 });
      t.assert.equal((await app.run("note.get", { id: e.n.id })).title, "Gone from Any");
      await page.locator(`.plugin-conflict[data-item='${c.n.id}'] [data-choice=both]`).click();
      await page.locator(".plugin-conflicts").waitFor({ state: "detached", timeout: 15000 });
      t.assert.equal(app.any.pages().find((p) => p.id === c.page).markdown, "glossa both");
      t.assert.ok((await app.run("note.list")).some((x) => x.title === "Both (from Any)" && x.body === "any both"), "Any's version was not kept");
      // A second sync finds nothing to do, and reads no page whose change time had not moved.
      app.any.forget();
      await cd.locator("[data-plugin-sync=any]").click();
      await flash(t, "nothing had changed").waitFor({ timeout: 30000 });
      t.assert.equal(app.any.requests().filter((r) => r.startsWith("PUT") || r.startsWith("POST")).length, 0, "a quiet sync wrote something");
      t.assert.equal(app.any.requests().filter((r) => r.includes("/editor/")).length, 0, "the text of a page that had not changed was read");
      t.assert.deepEqual(app.any.forbidden(), []);

      // My work: Sync with Any now, with a note that was just open and that Any changed.
      await openNoteById(t, d.n.id);
      app.any.edit(d.page, "Neither", "changed in any while open");
      app.any.edit(c.page, "Both", "any again");
      await app.run("note.update", { id: c.n.id, body: "glossa again" });
      await toMyWork(t);
      await page.locator(".new-btn:visible").first().click();
      await page.getByRole("menuitem", { name: "Sync with Any now" }).click();
      const toast = page.locator(".sync-toast");
      await toast.waitFor({ timeout: 30000 });
      t.assert.ok((await toast.innerText()).includes("Synced 4 with Any: 1 updated here, 1 needs you"), await toast.innerText());
      t.assert.equal((await app.run("note.get", { id: d.n.id })).body, "changed in any while open");
      // The summary, with its way in to the list.
      await shot1536(t, "t49-summary-1536x816.png");
      t.assert.equal(await page.locator(".sync-toast").count(), 1, "the summary went away before it was looked at");
      await toast.locator("[data-review]").click();
      const dlg = page.locator("dialog.sync-conflicts");
      await dlg.waitFor();
      t.assert.ok((await dlg.innerText()).includes("Both"), await dlg.innerText());
      await dlg.locator("[data-choice=glossa]").click();
      await dlg.getByText("Everything is settled.").waitFor({ timeout: 15000 });
      t.assert.equal(app.any.pages().find((p) => p.id === c.page).markdown, "glossa again");
      await dlg.getByRole("button", { name: "Close" }).click();
      // The note that Any changed shows the new text when it is opened again.
      await openNoteById(t, d.n.id);
      await page.waitForFunction(() => document.querySelector("[data-e2e=current] .rich-text")?.textContent.includes("changed in any while open"), null, { timeout: 15000 });
    },
  },
  {
    row: "Any: the sync when Glossa opens runs with one summary and no dialog, stays quiet when Any is not open, and stays away when its switch is off",
    shot: "t49-start-1536x816.png",
    timeout: 420000,
    async run(t) {
      const { app } = t;
      await t.reset();
      await putAnyInState(app, { on: true });
      await pairAny(app);
      const n = await app.run("note.create", { title: "Changed while closed", body: "first" });
      await callPlugin(app, "any", "menu", { id: "send", where: "note", itemId: n.id }, answerWith());
      await app.run("note.update", { id: n.id, body: "second" });
      // Opening the app again: one summary, no dialog, and the page is updated.
      await app.restart();
      let page = app.page;
      await page.waitForSelector(".shell", { timeout: 30000 });
      await page.locator("#flash.show", { hasText: "Synced 1 with Any: 1 updated there" }).waitFor({ timeout: 30000 });
      t.assert.equal(await page.locator("dialog[open]").count(), 0, "a dialog opened for the sync");
      t.assert.equal(pagesNamed(app, "Changed while closed")[0].markdown, "second");
      await app.resize(1536, 816);
      await app.shot("t49-start-1536x816.png");
      await app.resize(1480, 950);
      // Any is not open when Glossa starts: nothing is shown, and the card keeps the sentence.
      await app.any.pause();
      await app.run("note.update", { id: n.id, body: "third" });
      await app.restart();
      page = app.page;
      await page.waitForSelector(".shell", { timeout: 30000 });
      await page.waitForTimeout(4000);
      t.assert.equal(await page.locator("#flash.show", { hasText: "Synced" }).count(), 0, "a summary was shown while Any was not open");
      t.assert.equal(await page.locator(".sync-toast").count(), 0);
      await app.any.resume();
      t.assert.equal((await app.run("connect.sync_list")).find((s) => s.id === "any").last, "Any wasn’t open when Glossa started.");
      await openOn(page);
      await page.locator(".plugin-said", { hasText: "Any wasn’t open when Glossa started." }).waitFor({ timeout: 20000 });
      // Its switch off: the next start does not sync with it.
      const cd = card(page);
      await cd.getByRole("switch", { name: "Sync with Any when Glossa opens" }).click();
      await page.waitForFunction(async () => JSON.parse(await window.go.main.App.Run("connect.sync_list", "{}")).find((s) => s.id === "any")?.on_open === false);
      app.any.forget();
      await app.restart();
      page = app.page;
      await page.waitForSelector(".shell", { timeout: 30000 });
      await page.waitForTimeout(5000);
      t.assert.equal(await page.locator("#flash.show", { hasText: "Synced" }).count(), 0, "it synced with its switch off");
      t.assert.equal(app.any.requests().filter((r) => r.includes("/objects/")).length, 0, "Any was asked for a page with the sync switched off");
      t.assert.equal(pagesNamed(app, "Changed while closed")[0].markdown, "second", "it synced with its switch off");
      await app.run("connect.sync_set_on_open", { id: "any", on: true });
    },
  },
  {
    row: "Any: Remove asks about the links and keeps them; Add back finds the same pages",
    shot: "t49-remove-1536x816.png",
    timeout: 360000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await putAnyInState(app, { on: true });
      await pairAny(app);
      const n = await app.run("note.create", { title: "Kept link", body: "text" });
      await callPlugin(app, "any", "menu", { id: "send", where: "note", itemId: n.id }, answerWith());
      const pageId = pagesNamed(app, "Kept link")[0].id;
      await open(t);
      await card(page).locator("[data-plugin-remove=any]").click();
      const dlg = page.locator("dialog.plugin-remove");
      await dlg.waitFor();
      t.assert.ok((await dlg.innerText()).includes("Keep its 1 link to items outside Glossa, so adding it back finds the same items"), await dlg.innerText());
      t.assert.equal(await dlg.locator("#plugin-keep-links").isChecked(), true, "links are kept by default");
      await t.app.resize(1536, 816);
      await t.settled();
      await t.app.shot("t49-remove-1536x816.png");
      await t.app.resize(1480, 950);
      await dlg.locator("[data-plugin-confirm-remove]").click();
      await page.locator(".plugin-included [data-included=any]").waitFor({ timeout: 15000 });
      t.assert.equal((await app.run("note.get", { id: n.id })).title, "Kept link", "the note went with the plugin");
      // Included offers Add back with no download, and it comes back off with its links.
      await page.locator(".plugin-included [data-included=any]").getByRole("button", { name: "Add back Any" }).click();
      await card(page).waitFor({ timeout: 15000 });
      t.assert.equal(await card(page).getByRole("switch", { name: "Use Any" }).isChecked(), false, "it came back turned on");
      t.assert.equal((await app.run("plugin.list")).installed.find((p) => p.id === "any").links, 1, "the link was lost");
      await app.run("plugin.set_setting", { id: "any", key: "candidates", value: [] });
      await app.run("plugin.set_setting", { id: "any", key: "address", value: app.any.address });
      await app.run("plugin.enable", { id: "any" });
      await pairAny(app);
      await app.run("note.update", { id: n.id, body: "after adding it back" });
      await callPlugin(app, "any", "menu", { id: "send", where: "note", itemId: n.id }, answerWith());
      t.assert.equal(pagesNamed(app, "Kept link").length, 1, "adding it back made a second page");
      t.assert.equal(pagesNamed(app, "Kept link")[0].id, pageId);
      t.assert.equal(pagesNamed(app, "Kept link")[0].markdown, "after adding it back");
      t.assert.deepEqual(app.any.forbidden(), []);
    },
  },
  {
    row: "Any: the first start after the update carries the old connection over (address, space, pairing, links), turns Any on, and the first sync sees no false change",
    shot: "t49-moved-1536x816.png",
    timeout: 420000,
    async run(t) {
      const { app } = t;
      await t.reset();
      await putAnyInState(app, { on: false, address: false });
      // What the Go connection kept, for two notes that were sent.
      const n1 = await app.run("note.create", { title: "Moved note", body: "Grace is **free**.", ref: "Rom 8:1" });
      const n2 = await app.run("note.create", { title: "Quiet note", body: "No change here." });
      const p1 = app.any.seed("space-study", "Moved note", "Grace is **free**.");
      const p2 = app.any.seed("space-study", "Quiet note", "No change here.");
      const modified = (id) => new Date(1700000000000 + app.any.pages().find((p) => p.id === id).rev).toISOString();
      const display1 = (await app.run("note.get", { id: n1.id })).ref.display;
      const lib = join(app.library, "library.db");
      app.any.forget();
      await app.restart({
        between: () => {
          const d = new DatabaseSync(lib);
          try {
            const put = (key, v) => d.prepare("INSERT OR REPLACE INTO settings (key, value_json) VALUES (?, ?)").run(key, JSON.stringify(v));
            put("connect.any", { enabled: true });
            put("connect.any.address", { address: app.any.url, manual: true });
            put("connect.any.pairing", { paired: true, account: "e2e-account-1" });
            put("connect.any.space", { space_id: "space-study", name: "Study" });
            d.prepare("DELETE FROM settings WHERE key = 'plugin.device.migrations'").run();
            const link = d.prepare("INSERT OR REPLACE INTO any_links (kind, item_id, space_id, object_id, glossa_hash, any_hash, any_modified, synced_at) VALUES ('note', ?, 'space-study', ?, ?, ?, ?, 1700000000000)");
            link.run(n1.id, p1, sha("Moved note", "Grace is **free**.", display1), sha("Moved note", "Grace is **free**."), modified(p1));
            link.run(n2.id, p2, sha("Quiet note", "No change here.", ""), sha("Quiet note", "No change here."), modified(p2));
          } finally {
            d.close();
          }
        },
      });
      const page = app.page;
      await page.waitForSelector(".shell", { timeout: 30000 });
      // Any is on, paired, at the address that was typed, with both links: the first sync wrote nothing.
      await page.locator("#flash.show", { hasText: "Synced 2 with Any: nothing had changed" }).waitFor({ timeout: 40000 });
      t.assert.equal(app.any.requests().filter((r) => r.startsWith("PUT") || r.startsWith("POST")).length, 0, "the first sync after moving over wrote something");
      const info = (await app.run("plugin.list")).installed.find((p) => p.id === "any");
      t.assert.ok(info.enabled && info.links === 2, JSON.stringify(info));
      t.assert.equal((await app.run("plugin.card", { id: "any" })).fields.find((f) => f.id === "address").value, app.any.address);
      await openOn(page);
      await card(page).locator(".plugin-status", { hasText: "go to the space Study" }).waitFor({ timeout: 20000 });
      await app.resize(1536, 816);
      await page.emulateMedia({ colorScheme: "light" });
      await app.shot("t49-moved-1536x816.png");
      await app.resize(1480, 950);
      await page.emulateMedia({ colorScheme: null });
      // The carried links work: a change in Any comes into the note.
      app.any.edit(p2, "Quiet note", "Changed in Any after moving over.");
      await app.run("connect.sync_now", { id: "any" });
      t.assert.equal((await app.run("note.get", { id: n2.id })).body, "Changed in Any after moving over.");
      t.assert.deepEqual(app.any.forbidden(), []);
      t.assert.equal(app.any.pages().length, 2, "something else was made");
    },
  },
];

// A check that fails says what the app itself printed last, so a crash of the app shows its cause.
export default checks.map((c) => ({ ...c, async run(t) {
  try {
    await c.run(t);
  } catch (e) {
    console.log(`      app output: ${t.app.log().slice(-1500).split("\n").join("\n      ")}`);
    throw e;
  }
} }));
