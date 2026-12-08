// T51a, Obsidian as a plugin in the real app, against a temporary vault folder (never a real vault). One check, as a person sees it:
// Obsidian is in Settings → Plugins and no longer under Connections; turn it on and choose the vault; "Send to Obsidian" writes a
// note as a Markdown file; the file is edited in Obsidian and Glossa's note edited too; "Sync with Obsidian now" says so in the shared
// summary, lists the note that needs you, with Obsidian's own words for the choices, and "Keep Glossa’s text" settles it.
// Screenshot (t51a-obsidian-1536x816.png) at 1536 x 816 of the card with a summary and a conflict.

import { mkdtempSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const ID = "obsidian";
const card = (page) => page.locator(`.plugin-card[data-plugin=${ID}]`);

export default [
  {
    row: "Obsidian plugin: in Plugins and not Connections; Send to Obsidian writes a note; a note changed in both places goes to the list that needs you and is settled",
    shot: "t51a-obsidian-1536x816.png",
    timeout: 300000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      const vault = mkdtempSync(join(tmpdir(), "glossa-e2e-vault-"));
      await app.run("plugin.remove", { id: ID, keep_links: false }).catch(() => {});
      await app.run("plugin.add_back", { id: ID });

      // Not under Connections any more.
      await page.evaluate(() => { location.hash = "#settings/connections"; });
      await page.locator(".settings-section:visible [data-plugin-master]").first().waitFor({ timeout: 15000 });
      t.assert.equal(await page.locator(".connection[data-connection=obsidian]").count(), 0, "Obsidian is listed under Connections");

      // Settings → Plugins: included, off, and nothing is offered in a note's menu until a vault is chosen.
      await page.evaluate(() => { location.hash = "#settings/plugin-obsidian"; });
      const c = card(page);
      await c.waitFor({ timeout: 15000 });
      t.assert.ok((await c.innerText()).includes("Included"), "shipped with Glossa");
      await c.getByRole("switch", { name: /Use Obsidian/ }).click();
      await c.locator(".plugin-status", { hasText: "Choose your Obsidian vault folder" }).waitFor({ timeout: 15000 });
      const note = await app.run("note.create", { title: "Love in John 3", body: "God so loved the world.", ref: "John 3:16", tags: ["gospel"] });
      t.assert.equal((await app.run("plugin.menu", { where: "note", item_id: note.id })).entries.length, 0, "an entry before a vault is chosen");

      // Choose the vault (the folder dialog is a native window, so the setting is saved as the dialog would save it).
      await app.run("plugin.set_setting", { id: ID, key: "vault", value: vault });
      await page.evaluate(() => { location.hash = "#settings/connections"; });
      await page.locator(".settings-section:visible [data-plugin-master]").first().waitFor({ timeout: 15000 });
      await page.evaluate(() => { location.hash = "#settings/plugin-obsidian"; });
      await card(page).locator(".plugin-status", { hasText: "Notes and sermons go to the “Glossa” folder" }).waitFor({ timeout: 15000 });
      const label = async () => (await app.run("plugin.menu", { where: "note", item_id: note.id })).entries.map((e) => e.label).join("|");
      t.assert.equal(await label(), "Send to Obsidian");

      // Send to Obsidian: one Markdown file, with the front matter; the menu then says Update.
      const sent = await app.run("plugin.invoke", { id: ID, handler: "menu", arg: { id: "send", where: "note", itemId: note.id } });
      t.assert.ok(sent.done && sent.notices.join(" ").includes("Sent to Obsidian as Glossa/Love in John 3.md"), `sent: ${JSON.stringify(sent.notices)}`);
      const file = join(vault, "Glossa", "Love in John 3.md");
      const text = readFileSync(file, "utf8");
      t.assert.ok(text.includes(`glossa_id: ${note.id}`) && text.includes("passages:\n  - John 3:16") && text.includes("tags:\n  - gospel"), "the file has the front matter");
      t.assert.equal(await label(), "Update in Obsidian");
      t.assert.equal(readdirSync(join(vault, "Glossa")).length, 1, "one file");

      // Both sides change: the file in Obsidian, the note in Glossa.
      writeFileSync(file, text.replace("God so loved the world.", "God so loved the world, said Obsidian."));
      await app.run("note.update", { id: note.id, body: "God so loved the world, said Glossa." });
      await page.evaluate(() => { location.hash = "#settings/plugin-obsidian"; });
      await card(page).locator(`[data-plugin-sync=${ID}]`).click();
      await page.locator(`[data-plugin-said=${ID}]`, { hasText: "1 needs you" }).waitFor({ timeout: 60000 });
      const item = page.locator(`.plugin-conflict[data-item="${note.id}"]:visible`);
      await item.waitFor({ timeout: 15000 });
      t.assert.equal(await item.getByRole("button", { name: "Use Obsidian’s text" }).count(), 1);
      t.assert.equal(await item.getByRole("button", { name: "Keep Glossa’s text" }).count(), 1);
      t.assert.equal(await item.getByRole("button", { name: "Keep both" }).count(), 1);
      t.assert.ok((await item.innerText()).includes("said Obsidian"), "shows what the file says");
      t.assert.equal((await app.run("note.get", { id: note.id })).body, "God so loved the world, said Glossa.", "the note was changed before the choice");
      t.assert.ok(readFileSync(file, "utf8").includes("said Obsidian"), "the file was changed before the choice");
      await t.app.resize(1536, 816);
      await page.emulateMedia({ colorScheme: "light" });
      await item.scrollIntoViewIfNeeded(); // the conflict list is in frame
      await t.settled();
      await t.shot();
      await t.app.resize(1480, 950);
      await page.emulateMedia({ colorScheme: null });

      await item.getByRole("button", { name: "Keep Glossa’s text" }).click();
      await page.locator(".plugin-conflicts:visible").waitFor({ state: "detached", timeout: 15000 });
      const after = readFileSync(file, "utf8");
      t.assert.ok(after.includes("said Glossa") && !after.includes("said Obsidian"), "the file has Glossa's text");
      t.assert.equal(readdirSync(join(vault, "Glossa")).length, 1, "nothing else was written or deleted");

      // Leave nothing behind: the plugin removed with its links; the vault is a temporary folder.
      await app.run("plugin.remove", { id: ID, keep_links: false });
      await app.run("plugin.add_back", { id: ID });
    },
  },
];
