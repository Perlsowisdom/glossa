// T54a, the store in the real app, against a fake store this run serves on 127.0.0.1 (GLOSSA_STORE_INDEX_URL; nothing
// reaches GitHub). Opening Settings → Plugins fetches nothing; Browse fetches the list and shows the plugin; Install
// downloads it, shows the install screen with what it asks for and without "Not reviewed", and approving installs it
// turned off. Screenshot (t54a-browse-1536x816.png) at 1536 x 816.

const ID = "word-count";

async function shot1536(t, name) {
  await t.app.resize(1536, 816);
  await t.page.emulateMedia({ colorScheme: "light" });
  await t.settled();
  await t.app.shot(name);
  t.shotTaken = true;
  await t.app.resize(1480, 950);
  await t.page.emulateMedia({ colorScheme: null });
}

export default [
  {
    row: "Store: Browse lists a fake store's plugin; Install shows the install screen without Not reviewed, and approving installs it turned off",
    shot: "t54a-browse-1536x816.png",
    timeout: 120000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      for (const p of (await app.run("plugin.list")).installed) await app.run("plugin.remove", { id: p.id, keep_links: false }).catch(() => {});
      app.store.reset();
      try {
        await page.evaluate(() => { location.hash = "#settings/plugins"; });
        await page.locator(".settings-section:visible").first().waitFor();
        await page.locator("[data-plugin=none]").waitFor();
        t.assert.equal(app.store.asked("/"), 0, "the store was asked before Browse was opened");

        await page.getByRole("button", { name: "Browse plugins and themes" }).click();
        const row = page.locator(`[data-store-item=${ID}]`);
        await row.waitFor({ timeout: 15000 });
        t.assert.equal(app.store.asked("/index.json"), 1);
        t.assert.equal(app.store.asked("/dl/"), 0, "a file was downloaded before Install was pressed");
        t.assert.ok((await row.innerText()).toLowerCase().includes("word count"));
        await page.getByRole("heading", { name: "Browse plugins and themes", level: 3 }).evaluate((h) => h.scrollIntoView({ block: "start" }));
        await shot1536(t, "t54a-browse-1536x816.png");

        // Install downloads the file, then shows the install screen: what it asks for, and no "Not reviewed".
        await row.getByRole("button", { name: /^Install/ }).click();
        const dlg = page.locator("dialog.plugin-install");
        await dlg.waitFor({ timeout: 15000 });
        const screen = await dlg.innerText();
        t.assert.ok(screen.includes("Install Word count?") && screen.includes("Read your notes, sermons, documents and book highlights"), screen);
        t.assert.ok(!screen.includes("Not reviewed"), screen);
        t.assert.equal((await app.run("plugin.list")).installed.length, 0, "nothing is installed on the install screen");

        // Approving installs it, turned off.
        await dlg.getByRole("button", { name: "Install", exact: true }).click();
        await row.getByText("Installed", { exact: true }).waitFor({ timeout: 15000 });
        const list = (await app.run("plugin.list")).installed;
        t.assert.equal(list.length, 1);
        t.assert.ok(list[0].id === ID && list[0].enabled === false && list[0].not_reviewed === false, JSON.stringify(list[0]));
      } finally {
        await app.run("plugin.remove", { id: ID, keep_links: false }).catch(() => {});
      }
    },
  },
];
