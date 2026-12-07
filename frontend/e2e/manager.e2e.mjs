// T63a, the plugin manager in the real app. A fixture plugin (internal/plugin/testdata/fixture-connection) is installed, then
// turned on from the Installed list; it gets its own page under "Plugins" in the Settings list, with its fields. One switch at
// the top turns every plugin off (nothing of theirs runs; their own switches stay) and back on as they were. Nothing here
// reaches the network. Screenshots at 1536 x 816 and 800 px wide: Installed (t63a-installed-*) and a plugin's page
// (t63a-plugin-page-*); Find new plugins and its details view are in store.e2e.mjs.

import { join } from "node:path";
import { repo } from "./app.mjs";

const FIXTURE = join(repo, "internal", "plugin", "testdata", "fixture-connection");
const ID = "fixture-connection";

async function shots(t, base) {
  await t.app.resize(1536, 816);
  await t.page.emulateMedia({ colorScheme: "light" });
  await t.page.waitForFunction(() => innerWidth === 1536 && matchMedia("(prefers-color-scheme: light)").matches, null, { timeout: 10000 });
  await t.settled();
  await t.app.shot(`${base}-1536x816.png`);
  await t.app.resize(800, 800);
  await t.settled();
  const sideways = await t.page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  t.assert.ok(sideways <= 1, `${base} scrolls sideways by ${sideways}px at 800 px`);
  await t.app.shot(`${base}-800px.png`);
  await t.app.resize(1480, 950);
  await t.page.emulateMedia({ colorScheme: null });
  t.shotTaken = true;
}

export default [
  {
    row: "Plugin manager: turn a plugin on from Installed and open its own page; one switch turns every plugin off and back on",
    shot: "t63a-installed-1536x816.png",
    timeout: 180000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await app.run("plugin.install", { path: FIXTURE, approved: true }).catch(() => {});
      await app.run("plugin.disable", { id: ID });
      await app.run("plugin.all_off", { off: false });
      for (const b of (await app.run("plugin.list")).included) await app.run("plugin.add_back", { id: b.id }).catch(() => {});
      try {
        await page.evaluate(() => { location.hash = "#settings/plugins"; });
        const row = page.locator(`[data-plugin-row=${ID}]`);
        await row.waitFor({ timeout: 15000 });
        t.assert.ok((await row.innerText()).includes("Not reviewed"), "a plugin from a file says Not reviewed");
        // It has a page already, in the Settings list under Plugins, and the page says it is off.
        const navLink = page.locator(`nav.settings-nav a[href="#settings/plugin-${ID}"]`);
        await navLink.waitFor();
        t.assert.ok(await page.locator("nav.settings-nav [data-settings-group=plugins]").isVisible());

        // Search keeps what matches.
        await page.getByRole("searchbox", { name: "Search installed plugins and themes" }).fill("zzzz");
        await page.locator("[data-plugin=none]").waitFor();
        await page.getByRole("searchbox", { name: "Search installed plugins and themes" }).fill("");
        await row.waitFor();
        await shots(t, "t63a-installed");

        // Turn it on from the list, then open its own page.
        await row.getByRole("switch", { name: "Use Fixture connection" }).click();
        for (let i = 0; !(await app.run("plugin.list")).installed.find((p) => p.id === ID).enabled; i++) {
          if (i > 50) throw new Error("the switch did not turn the plugin on");
          await page.waitForTimeout(100);
        }
        await row.getByRole("link", { name: "Options for Fixture connection" }).click();
        const own = page.locator(`[data-plugin-page=${ID}]`);
        await own.waitFor({ state: "visible" });
        t.assert.ok((await page.evaluate(() => location.hash)).endsWith(`plugin-${ID}`));
        await own.locator("[data-plugin-button=check]").waitFor({ timeout: 15000 });
        t.assert.ok((await own.innerText()).includes("Fixture connection"), "the page has the plugin's name");
        await shots(t, "t63a-plugin-page");

        // The one switch: nothing runs while it is off, each plugin's own switch is kept, and it all comes back.
        t.assert.ok((await app.run("plugin.menu", { where: "work" })).entries.length > 0, "the plugin offers a menu entry while on");
        await page.evaluate(() => { location.hash = "#settings/plugins"; });
        await page.locator("[data-plugin-master]").getByRole("switch", { name: "Use plugins and themes" }).click();
        await page.locator("[data-plugin-paused]").waitFor();
        t.assert.equal((await app.run("plugin.menu", { where: "work" })).entries.length, 0, "a plugin still offers a menu entry with all plugins off");
        t.assert.equal((await app.run("plugin.list")).installed.find((p) => p.id === ID).enabled, true, "its own switch was changed");
        t.assert.equal(await row.getByRole("switch", { name: "Use Fixture connection" }).isChecked(), true);
        await row.getByRole("link", { name: "Options for Fixture connection" }).click();
        await own.locator("[data-plugin-off=all]").waitFor();
        await page.evaluate(() => { location.hash = "#settings/plugins"; });
        await page.locator("[data-plugin-master]").getByRole("switch", { name: "Use plugins and themes" }).click();
        await page.locator("[data-plugin-paused]").waitFor({ state: "detached" });
        t.assert.ok((await app.run("plugin.menu", { where: "work" })).entries.length > 0, "the plugin did not come back");

        // Folding a group in the Settings list is remembered; a link to a page inside a folded group opens that group.
        const head = (g) => page.locator(`nav.settings-nav [data-group=${g}]`);
        await page.evaluate(() => { location.hash = "#settings/appearance"; });
        await head("books").waitFor();
        t.assert.equal(await head("books").getAttribute("aria-expanded"), "true", "Books starts open");
        await head("plugins").click(); // it was kept open when its pages were visited above
        t.assert.equal(await head("plugins").getAttribute("aria-expanded"), "false");
        await head("books").click();
        t.assert.equal(await head("books").getAttribute("aria-expanded"), "false");
        await page.reload();
        await head("books").waitFor();
        t.assert.equal(await head("books").getAttribute("aria-expanded"), "false", "the fold was not kept after a reload");
        await page.evaluate((h) => { location.hash = h; }, `#settings/plugin-${ID}`);
        await page.locator(`nav.settings-nav a[href="#settings/plugin-${ID}"]`).waitFor({ state: "visible" });
        t.assert.equal(await head("plugins").getAttribute("aria-expanded"), "true", "a link to a plugin page did not open Plugins");
        await head("books").click();
      } finally {
        await app.run("plugin.all_off", { off: false }).catch(() => {});
        await app.run("plugin.remove", { id: ID, keep_links: false }).catch(() => {});
      }
    },
  },
];
