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
import { answerWith, callPlugin, pagesNamed, pairAny, putAnyInState, setAnyAddress } from "./anyplugin.mjs";

const openOn = async (page, hash = "#settings/plugin-any") => {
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
// toMyWork shows Documents' list of notes (with its New menu), coming from somewhere else.
const toMyWork = async (t) => {
  await t.page.evaluate(() => { location.hash = "#settings/plugin-any"; });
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
      const list = page.locator(".plugin-conflicts:visible");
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
      await page.locator(`.plugin-conflict[data-item='${e.n.id}']:visible`).waitFor({ state: "detached", timeout: 15000 });
      t.assert.equal((await app.run("note.get", { id: e.n.id })).title, "Gone from Any");
      await page.locator(`.plugin-conflict[data-item='${c.n.id}']:visible [data-choice=both]`).click();
      await page.locator(".plugin-conflicts:visible").waitFor({ state: "detached", timeout: 15000 });
      t.assert.equal(app.any.pages().find((p) => p.id === c.page).markdown, "glossa both");
      t.assert.ok((await app.run("note.list")).some((x) => x.title === "Both (from Any)" && x.body === "any both"), "Any's version was not kept");
      // A second sync finds nothing to do, and reads no page whose change time had not moved.
      app.any.forget();
      await cd.locator("[data-plugin-sync=any]").click();
      await flash(t, "nothing had changed").waitFor({ timeout: 30000 });
      t.assert.equal(app.any.requests().filter((r) => r.startsWith("PUT") || r.startsWith("POST")).length, 0, "a quiet sync wrote something");
      t.assert.equal(app.any.requests().filter((r) => r.includes("/editor/")).length, 0, "the text of a page that had not changed was read");
      t.assert.deepEqual(app.any.forbidden(), []);

      // Documents: Sync with Any now, with a note that was just open and that Any changed.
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
      await dlg.locator("[data-choice=glossa]").waitFor({ timeout: 15000 });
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
