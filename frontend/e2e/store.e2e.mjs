// T54a, the store in the real app, against a fake store this run serves on 127.0.0.1 (GLOSSA_STORE_INDEX_URL; nothing
// reaches GitHub). Opening Settings → Plugins fetches nothing; Find new plugins fetches the list and shows the plugin; Install
// downloads it, shows the install screen with what it asks for and without "Not reviewed", and approving installs it
// turned off. T63a: it also searches and opens a details view. T64a: it is its own Settings page, and words typed in the Plugins search that match nothing carry over to its search. Screenshots at 1536 x 816
// (t54a-browse-1536x816.png, t63a-details-1536x816.png) and 800 px wide (t63a-browse-800px.png, t63a-details-800px.png).

import { removeAllPlugins } from "./helpers.mjs";

const ID = "word-count";

async function shot1536(t, name) {
  await t.app.resize(1536, 816);
  await t.page.emulateMedia({ colorScheme: "light" });
  await t.page.waitForFunction(() => innerWidth === 1536, null, { timeout: 10000 });
  await t.settled();
  await t.app.shot(name);
  t.shotTaken = true;
  await t.app.resize(1480, 950);
  await t.page.emulateMedia({ colorScheme: null });
}

async function shot800(t, name) {
  await t.app.resize(800, 800);
  await t.page.waitForFunction(() => innerWidth === 800, null, { timeout: 10000 });
  await t.settled();
  await t.app.shot(name);
  await t.app.resize(1480, 950);
}

export default [
  {
    row: "Store: Find new plugins lists a fake store's plugin; Install shows the install screen without Not reviewed, and approving installs it turned off",
    shot: "t54a-browse-1536x816.png",
    // A slow machine stretches every step: T90 saw this check pass in 7 s, and a run where the app was about 13 times slower
    // (the same run, Readwise 60 s instead of 5 s) hit the 120 s limit with the page already showing the plugin. The waits
    // below wait for a state, not a time; these limits only say how long a slow step may take before the check gives up.
    timeout: 300000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await removeAllPlugins(app);
      app.store.reset();
      try {
        await page.evaluate(() => { location.hash = "#settings/plugins"; });
        await page.locator(".settings-section:visible").first().waitFor();
        await page.locator("[data-plugin=none]").waitFor();
        t.assert.equal(app.store.asked("/"), 0, "the store was asked before Find new plugins was opened");

        // Nothing installed matches, so the Plugins page offers to search the store with the same words.
        await page.getByRole("searchbox", { name: "Search installed plugins and themes" }).fill("count");
        await page.locator("[data-plugin=store-search]").click();
        t.assert.equal(await page.getByRole("searchbox", { name: "Search the store" }).inputValue(), "count", "the words did not carry over");
        const row = page.locator(`[data-store-item=${ID}]`);
        await row.waitFor({ timeout: 45000 });
        t.assert.equal(app.store.asked("/index.json"), 1);
        t.assert.equal(app.store.asked("/dl/"), 0, "a file was downloaded before Install was pressed");
        t.assert.ok((await row.innerText()).toLowerCase().includes("word count"));
        await shot1536(t, "t54a-browse-1536x816.png");
        await shot800(t, "t63a-browse-800px.png");

        // Search keeps what matches; Details shows who made it, its licence, what it asks for and the Glossa it needs.
        await page.getByRole("searchbox", { name: "Search the store" }).fill("zzzz");
        await page.locator("[data-store=nomatch]").waitFor();
        await page.getByRole("searchbox", { name: "Search the store" }).fill("count");
        await row.waitFor();
        await row.getByRole("button", { name: /^Details/ }).click();
        const detail = page.locator(`[data-store-detail=${ID}]`);
        await detail.waitFor();
        const facts = await detail.innerText();
        t.assert.ok(facts.includes("Licence") && facts.includes("Needs Glossa") && facts.includes("Read your notes, sermons, documents and book highlights"), facts);
        await shot1536(t, "t63a-details-1536x816.png");
        await shot800(t, "t63a-details-800px.png");
        await detail.getByRole("button", { name: /^← All plugins/ }).click();
        await row.waitFor();

        // Install downloads the file, then shows the install screen: what it asks for, and no "Not reviewed".
        await row.getByRole("button", { name: /^Install/ }).click();
        const dlg = page.locator("dialog.plugin-install");
        await dlg.waitFor({ timeout: 45000 });
        const screen = await dlg.innerText();
        t.assert.ok(screen.includes("Install Word count?") && screen.includes("Read your notes, sermons, documents and book highlights"), screen);
        t.assert.ok(!screen.includes("Not reviewed"), screen);
        t.assert.equal((await app.run("plugin.list")).installed.length, 0, "nothing is installed on the install screen");

        // Approving installs it, turned off.
        await dlg.getByRole("button", { name: "Install", exact: true }).click();
        await row.getByText("Installed", { exact: true }).waitFor({ timeout: 45000 });
        const list = (await app.run("plugin.list")).installed;
        t.assert.equal(list.length, 1);
        t.assert.ok(list[0].id === ID && list[0].enabled === false && list[0].not_reviewed === false, JSON.stringify(list[0]));
      } finally {
        await app.run("plugin.remove", { id: ID, keep_links: false }).catch(() => {});
      }
    },
  },
];
