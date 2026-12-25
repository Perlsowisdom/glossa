// T56a, Calibre as a plugin in the real app, against a fake Calibre content server (e2e/fake-calibre.mjs; a real Calibre on this
// computer is never reached: the plugin is given the fake's address, typed in its card, and books it adds are copied to a folder of
// this run, not to Documents). One check, as a person sees it: "Add books from Calibre..." in Documents' New menu lists the library
// and says plainly which book has no EPUB or PDF; adding the EPUB puts the book in the library, and the highlight Calibre has on it
// is on the book in Glossa.
// Screenshot (t56a-calibre-books-1536x816.png) at 1536 x 816 of the book list.

import { basename } from "node:path";

const ID = "calibre";
const TITLE = "Lectures on Romans";

export default [
  {
    row: "Calibre plugin: Add books from Calibre lists the library (a book with no EPUB or PDF says so); adding the EPUB puts the book in the library with Calibre's highlight on it",
    shot: "t56a-calibre-books-1536x816.png",
    timeout: 300000,
    async run(t) {
      const { app, page } = t;
      const fake = app.calibre;
      await t.reset();
      fake.reset();
      await app.run("plugin.remove", { id: ID, keep_links: false }).catch(() => {});
      await app.run("plugin.add_back", { id: ID });
      // The fake's address is typed before the plugin is turned on, so the usual address (8080) is never asked.
      await app.run("plugin.set_setting", { id: ID, key: "address", value: fake.address });
      const f = ((await app.run("plugin.card", { id: ID })).fields ?? []).find((x) => x.id === "address");
      t.assert.equal(f?.value, fake.address, "Glossa did not keep the fake Calibre's address");
      await app.run("plugin.enable", { id: ID });

      await page.evaluate(() => { location.hash = "#notes"; });
      await page.locator(".new-btn:visible").first().waitFor({ timeout: 15000 });
      await page.locator(".new-btn:visible").first().click();
      await page.getByRole("menuitem", { name: "Add books from Calibre…" }).click();

      // First the search (empty shows the newest books), then the list to choose from.
      const dlg = page.locator("dialog.plugin-dialog");
      await dlg.waitFor({ timeout: 15000 });
      await dlg.locator("[data-plugin-ok]").click();
      await dlg.locator("select[data-row='1']").waitFor({ timeout: 30000 });
      const text = await dlg.innerText();
      t.assert.ok(text.includes("Lectures on Romans by Martin Luther"), text);
      t.assert.equal(await dlg.locator("select[data-row='2'] option", { hasText: "No EPUB or PDF, so it can’t be added" }).count(), 1, "the book with no EPUB or PDF does not say so");

      await t.app.resize(1536, 816);
      await page.emulateMedia({ colorScheme: "light" });
      await t.settled();
      await t.shot();
      await t.app.resize(1480, 950);
      await page.emulateMedia({ colorScheme: null });

      await dlg.locator("select[data-row='1']").selectOption("EPUB");
      await dlg.locator("[data-plugin-ok]").click();
      await page.locator("#flash.show", { hasText: "1 book was added to Glossa" }).waitFor({ timeout: 60000 });

      // The book is in the library, and Calibre's highlight is on it with its note and colour.
      let book;
      for (let i = 0; i < 40 && !book; i++) {
        book = (await app.run("library.items", { text: TITLE, limit: 5 })).items.find((x) => x.title === TITLE);
        if (!book) await page.waitForTimeout(250);
      }
      t.assert.ok(book, "the book is not in the library");
      const marks = await app.run("highlight.list", { item_id: book.id });
      t.assert.equal(marks.length, 1, JSON.stringify(marks));
      t.assert.ok(marks[0].text.includes("all things work together for good"), marks[0].text);
      t.assert.equal(marks[0].style, "green");
      t.assert.equal(marks[0].note, "Calibre note: Luther's comfort");
      t.assert.deepEqual(fake.forbidden(), [], "Glossa asked Calibre for something it must never ask");
      t.assert.equal(fake.requests().filter((r) => r.startsWith("POST")).length, 0, "Glossa wrote to Calibre");

      // Leave nothing behind: the plugin removed with its links, the book and its folder out of this run's library.
      await app.run("plugin.remove", { id: ID, keep_links: false });
      await app.run("plugin.add_back", { id: ID });
      for (const fo of await app.run("library.folders", {})) {
        if (basename(fo.path) === "calibre-books") await app.run("library.remove_folder", { id: fo.id });
      }
    },
  },
];
