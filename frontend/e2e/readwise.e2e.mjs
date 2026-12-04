// T50a, Readwise as a plugin in the real app, against a fake Readwise (e2e/fake-readwise.mjs; the app is started with
// GLOSSA_PLUGIN_HOSTS pointing the plugin's one host, readwise.io, at the fake on this computer, so the real Readwise is
// never reached). One check, as a person sees it: Readwise is in Settings → Plugins and no longer under Connections; turn it
// on, paste a token (shown nowhere), check it; Preview says what an import would do and changes nothing; "Import from
// Readwise now" makes the notes and says so in the shared summary; a note edited in Glossa is not overwritten, goes to the list
// that needs you, and "Use Readwise's text" settles it.
// Screenshot (t50a-readwise-1536x816.png) at 1536 x 816 of the card with a summary and a conflict.

import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { epub } from "./fixtures.mjs";

const ID = "readwise";
const card = (page) => page.locator(`.plugin-card[data-plugin=${ID}]`);

// addBook puts a book called Mere Christianity by C. S. Lewis in the library, for Readwise's source to match.
async function addBook(t) {
  const dir = join(dirname(t.app.library), "readwise-books");
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "mere-christianity.epub"), epub("Mere Christianity", { author: "C. S. Lewis" }));
  await t.app.run("library.add", { paths: [dir] });
  for (let i = 0; i < 40; i++) {
    const r = await t.app.run("library.items", { text: "Mere Christianity", limit: 5 });
    const it = r.items.find((x) => x.title === "Mere Christianity");
    if (it) return it;
    await t.page.waitForTimeout(250);
  }
  throw new Error("Mere Christianity is not in the library");
}

export default [
  {
    row: "Readwise plugin: in Plugins and not Connections; token checked; Preview changes nothing; Import from Readwise now makes the notes; an edited note goes to the list that needs you and is settled",
    shot: "t50a-readwise-1536x816.png",
    timeout: 300000,
    async run(t) {
      const { app, page } = t;
      const fake = app.readwise;
      await t.reset();
      fake.reset();
      await app.run("plugin.remove", { id: ID, keep_links: false }).catch(() => {});
      await app.run("plugin.add_back", { id: ID });

      // Not under Connections any more.
      await page.evaluate(() => { location.hash = "#settings/connections"; });
      await page.locator(".settings-section:visible .connections-plugins").first().waitFor({ timeout: 15000 });
      t.assert.equal(await page.locator(".connection[data-connection=readwise]").count(), 0, "Readwise is listed under Connections");

      // Settings → Plugins: included, off, says what it sends; nothing is asked of Readwise while it is off.
      await page.evaluate(() => { location.hash = "#settings/plugin-readwise"; });
      const c = card(page);
      await c.waitFor({ timeout: 15000 });
      t.assert.ok((await c.innerText()).includes("Included"), "shipped with Glossa");
      await page.waitForTimeout(400);
      t.assert.equal(fake.requests().length, 0, "nothing is asked of Readwise while it is off");

      // On: it asks for a token, and shows no import until one is saved.
      await c.getByRole("switch", { name: /Use Readwise/ }).click();
      await c.locator("[data-field=token]").waitFor({ timeout: 15000 });
      t.assert.ok((await c.locator(".plugin-status").first().innerText()).includes("Paste your Readwise token"), "says to paste a token");
      t.assert.equal(await c.locator("[data-plugin-button=preview]").count(), 0, "no preview without a token");
      await c.locator("[data-field=token]").fill(fake.token);
      await c.locator("[data-field-save=token]").click();
      await c.locator("[data-plugin-button=preview]").waitFor({ timeout: 15000 });
      const everything = await page.evaluate(() => document.body.innerText + [...document.querySelectorAll("input")].map((i) => i.value).join(" "));
      t.assert.ok(!everything.includes(fake.token), "the token is shown nowhere");
      await c.locator("[data-plugin-button=test]").click();
      await page.locator("#flash.show", { hasText: "Connected to Readwise." }).waitFor({ timeout: 15000 });
      t.assert.ok(fake.requests().some((r) => r.startsWith("GET /api/v2/auth/")), "asked Readwise to check the token");

      // Preview: says what would happen, writes nothing.
      const book = await addBook(t);
      const before = (await app.run("note.list", { limit: 500 })).length;
      fake.forget();
      await c.locator("[data-plugin-button=preview]").click();
      await c.locator(".plugin-status", { hasText: "Importing would make 4 notes." }).waitFor({ timeout: 30000 });
      t.assert.ok((await c.innerText()).includes("1 source matches a book"), "one source matches the library book");
      t.assert.equal((await app.run("note.list", { limit: 500 })).length, before, "a preview made notes");

      // Import from Readwise now: the shared summary, and the notes.
      await c.locator(`[data-plugin-sync=${ID}]`).click();
      await page.locator(`[data-plugin-said=${ID}]`, { hasText: "Synced 4 with Readwise: 4 updated here" }).waitFor({ timeout: 60000 });
      const notes = (await app.run("note.list", { limit: 500 })).filter((n) => (n.tags ?? []).includes("readwise"));
      t.assert.equal(notes.length, 4, "one note per source");
      const mc = notes.find((n) => n.title.startsWith("Mere Christianity"));
      t.assert.equal(mc.item_id, book.id, "the matched source's note is on the library book");
      t.assert.ok(fake.requests().every((r) => r.startsWith("GET ")), "Glossa only reads from Readwise");

      // A note edited in Glossa is never overwritten: it goes to the list, with Readwise's own words for the choices.
      const mine = `${mc.body}\n\nMy own thought.`;
      await app.run("note.update", { id: mc.id, body: mine });
      fake.add(101, 1013, "A new highlight from Readwise.", 300);
      await page.evaluate(() => { location.hash = "#settings/plugin-readwise"; });
      await card(page).locator(`[data-plugin-sync=${ID}]`).click();
      await page.locator(`[data-plugin-said=${ID}]`, { hasText: "1 needs you" }).waitFor({ timeout: 60000 });
      const item = page.locator(`.plugin-conflict[data-item="${mc.id}"]:visible`);
      await item.waitFor({ timeout: 15000 });
      t.assert.equal(await item.getByRole("button", { name: "Keep mine" }).count(), 1);
      t.assert.equal(await item.getByRole("button", { name: "Keep both" }).count(), 1);
      t.assert.ok((await item.innerText()).includes("A new highlight from Readwise."), "shows what Readwise has");
      t.assert.equal((await app.run("note.get", { id: mc.id })).body, mine, "the edited note was changed");
      await t.app.resize(1536, 816);
      await page.emulateMedia({ colorScheme: "light" });
      await t.settled();
      await t.shot();
      await t.app.resize(1480, 950);
      await page.emulateMedia({ colorScheme: null });

      await item.getByRole("button", { name: "Use Readwise’s text" }).click();
      await page.locator(".plugin-conflicts:visible").waitFor({ state: "detached", timeout: 15000 });
      const settled = await app.run("note.get", { id: mc.id });
      t.assert.ok(settled.body.includes("A new highlight from Readwise.") && !settled.body.includes("My own thought."), "the note has Readwise's text");

      // Leave nothing behind: the plugin removed with its links and token, the notes it made stay as ordinary notes.
      await app.run("plugin.remove", { id: ID, keep_links: false });
      await app.run("plugin.add_back", { id: ID });
    },
  },
];
