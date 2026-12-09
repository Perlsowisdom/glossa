// T68b, BookFusion as a plugin in the real app, against a fake BookFusion (e2e/fake-bookfusion.mjs; the real bookfusion.com is never
// reached: the app is started with GLOSSA_PLUGIN_HOSTS sending that one name to the fake). One check, as a person sees it: turn the plugin
// on, press "Sign in to BookFusion" (the dialog shows BookFusion's address and the code), check, and the card says who is signed in with the
// reading-time switch off; then "Add a book from BookFusion…" lists the library, and adding the EPUB puts the book in Glossa, linked.
// Screenshots, light and dark, at 1536 x 816: t68b-card-*.png, t68b-signin-*.png, t68b-add-*.png.

import { basename } from "node:path";

const ID = "bookfusion";
const TITLE = "Lectures on Romans";

async function both(t, name) {
  await t.app.resize(1536, 816);
  for (const scheme of ["light", "dark"]) {
    await t.page.emulateMedia({ colorScheme: scheme });
    await t.settled();
    await t.shot(`t68b-${name}-${scheme}.png`);
  }
  await t.app.resize(1480, 950);
  await t.page.emulateMedia({ colorScheme: null });
}

export default [
  {
    row: "BookFusion plugin: sign in with a code, the card says who and keeps reading time off; Add a book from BookFusion lists the library and adds the EPUB, linked",
    shot: "t68b-card-light.png",
    timeout: 300000,
    async run(t) {
      const { app, page } = t;
      const fake = app.bookfusion;
      await t.reset();
      fake.reset();
      await app.run("plugin.remove", { id: ID, keep_links: false }).catch(() => {});
      await app.run("plugin.add_back", { id: ID });
      await app.run("plugin.enable", { id: ID });

      await page.evaluate((h) => { location.hash = h; }, `#settings/plugin-${ID}`);
      const card = page.locator(`.plugin-card[data-plugin=${ID}]`);
      await card.waitFor({ timeout: 15000 });
      t.assert.ok((await card.innerText()).includes("Not signed in"), "the card does not say it is not signed in");

      // The sign-in dialog shows BookFusion's address and the code.
      await card.locator("[data-plugin-button=signin]").click();
      const dlg = page.locator("dialog.plugin-dialog");
      await dlg.waitFor({ timeout: 15000 });
      const intro = await dlg.innerText();
      t.assert.ok(intro.includes("https://www.bookfusion.com/device") && intro.includes("ABCD-EFGH"), intro);
      await both(t, "signin");
      await dlg.locator("[data-plugin-ok]").click();
      await page.locator("#flash.show", { hasText: "Signed in to BookFusion" }).waitFor({ timeout: 30000 });

      await page.evaluate((h) => { location.hash = h; }, `#settings/plugin-${ID}`);
      await card.locator("text=Signed in to BookFusion as reader@example.com").waitFor({ timeout: 15000 });
      const text = await card.innerText();
      t.assert.ok(text.includes("Your reading time is not sent to BookFusion.") && text.includes("Send reading time to BookFusion"), text);
      t.assert.equal(await card.locator("[data-plugin-button=signout]").count(), 1, "no Sign out");
      await both(t, "card");
      t.assert.deepEqual(fake.clients(), ["glossa"], "the plugin used a client id that is not Glossa's");

      // Add a book from BookFusion.
      await page.evaluate(() => { location.hash = "#notes"; });
      await page.locator(".new-btn:visible").first().waitFor({ timeout: 15000 });
      await page.locator(".new-btn:visible").first().click();
      await page.getByRole("menuitem", { name: "Add a book from BookFusion…" }).click();
      await dlg.waitFor({ timeout: 15000 });
      await dlg.locator("[data-plugin-ok]").click();
      await dlg.locator("select[data-row='7']").waitFor({ timeout: 30000 });
      const list = await dlg.innerText();
      t.assert.ok(list.includes("Lectures on Romans by Martin Luther"), list);
      t.assert.equal(await dlg.locator("select[data-row='8'] option", { hasText: "No EPUB or PDF, so it can’t be added" }).count(), 1, "the book with no EPUB or PDF does not say so");
      await both(t, "add");
      await dlg.locator("select[data-row='7']").selectOption("epub");
      await dlg.locator("[data-plugin-ok]").click();
      await page.locator("#flash.show", { hasText: "1 book was added to Glossa" }).waitFor({ timeout: 60000 });
      let book;
      for (let i = 0; i < 40 && !book; i++) {
        book = (await app.run("library.items", { text: TITLE, limit: 5 })).items.find((x) => x.title === TITLE);
        if (!book) await page.waitForTimeout(250);
      }
      t.assert.ok(book, "the book is not in the library");
      t.assert.equal(fake.requests().filter((r) => r.startsWith("POST /api/user/reading/track")).length, 0, "reading time was sent while the switch is off");

      await app.run("plugin.remove", { id: ID, keep_links: false });
      await app.run("plugin.add_back", { id: ID });
      for (const fo of await app.run("library.folders", {})) {
        if (basename(fo.path) === "calibre-books") await app.run("library.remove_folder", { id: fo.id });
      }
    },
  },
];
