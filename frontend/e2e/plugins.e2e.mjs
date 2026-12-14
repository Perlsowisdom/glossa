// T48, the plugin host in the real app. A fixture plugin (internal/plugin/testdata/fixture-connection) is installed
// from a folder, turned on, given a key, used from a menu, asked a question with a field-mapping list, synced when
// the app opens, and removed. A fixture theme changes the window's colours. Nothing here reaches the network:
// the fixture plugin asks for no net permission, and Any and Obsidian run against the usual fakes.
// Screenshots (t48-*.png) at 1536 x 816, and one narrow (800 px wide) of Settings → Plugins.

import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { repo } from "./app.mjs";
import { pairAny, putAnyInState } from "./anyplugin.mjs";
import { removeAllPlugins } from "./helpers.mjs";

const FIXTURE = join(repo, "internal", "plugin", "testdata", "fixture-connection");
const ID = "fixture-connection";

const open = async (t, hash = "#settings/plugins") => {
  await t.page.evaluate((h) => { location.hash = h; }, hash);
  await t.page.locator(".settings-section:visible").first().waitFor();
};

const pickFolder = (t, p) => t.page.evaluate((x) => { window.go.main.App.PickFolder = async () => x; }, p);

const linkCount = (app) => {
  const d = new DatabaseSync(join(app.library, "library.db"), { readOnly: true });
  try { return d.prepare("SELECT COUNT(*) AS n FROM plugin_links WHERE plugin_id = ?").get(ID).n; } finally { d.close(); }
};

// cleanup leaves no plugin, link or key behind. The key of an earlier run may still be in the test keychain, so
// the fixture is installed once to clear it.
// The three reset calls that may fail are best-effort: each may legitimately find nothing to reset (T82).
// Removal and the list are not: a failure there is reported by removeAllPlugins.
async function cleanup(app) {
  // Best-effort: the fixture may already be installed, or its folder may be gone; installing it clears a key left by an earlier run.
  await app.run("plugin.install", { path: FIXTURE, approved: true }).catch(() => {});
  // Best-effort: there may be no key in the test keychain to clear.
  await app.run("plugin.clear_secret", { id: ID }).catch(() => {});
  await removeAllPlugins(app);
  // Best-effort: the setting may not exist yet, so there is nothing to put back.
  await app.run("connect.sync.set_on_open", { id: ID, on: true }).catch(() => {});
}

async function shot1536(t, name) {
  await t.app.resize(1536, 816);
  await t.page.emulateMedia({ colorScheme: "light" });
  await t.settled();
  await t.app.shot(name);
  await t.app.resize(1480, 950);
  await t.page.emulateMedia({ colorScheme: null });
}

// installFixture goes through the real screens: choose the folder, read the install screen, install.
async function installFixture(t) {
  await open(t);
  await pickFolder(t, FIXTURE);
  await t.page.getByRole("button", { name: "Choose a folder…" }).click();
  const dlg = t.page.locator("dialog.plugin-install");
  await dlg.waitFor();
  await dlg.getByRole("button", { name: "Install", exact: true }).click();
  await t.page.locator(`[data-plugin-row=${ID}]`).waitFor({ timeout: 15000 });
  // Its own page (T63a): the same card, under "Plugins" in the Settings list.
  await open(t, `#settings/plugin-${ID}`);
  await t.page.locator(`.plugin-card[data-plugin=${ID}]`).waitFor({ timeout: 15000 });
  return t.page.locator(`.plugin-card[data-plugin=${ID}]`);
}

async function turnOn(t, card) {
  await card.getByRole("switch", { name: /Use Fixture connection/ }).click();
  await card.locator(".plugin-settings [data-plugin-button=check]").waitFor({ timeout: 15000 });
}

const flashText = (t) => t.page.locator("#flash.show");

async function openNoteMenu(t) {
  await t.page.locator(`${t.root} button[aria-label='Note actions']`).click();
  await t.page.locator(".popover [role=menuitem]").first().waitFor();
}

export default [
  {
    row: "Plugins: a plugin from a folder shows what it asks for and Not reviewed, asks once, and starts off; its settings card, key and button work",
    shot: "t48-install-1536x816.png",
    timeout: 240000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await cleanup(app);
      await open(t);
      await t.page.getByText("Nothing is installed yet.").waitFor();
      await pickFolder(t, FIXTURE);
      await page.getByRole("button", { name: "Choose a folder…" }).click();
      const dlg = page.locator("dialog.plugin-install");
      await dlg.waitFor();
      const text = await dlg.innerText();
      t.assert.ok(text.includes("Install Fixture connection?") && text.includes("Not reviewed"), text);
      for (const want of ["Read and change your notes and sermons. It can't delete anything.", "Keep one key or password in your computer's password store.", "Join \"Sync now\" and the sync when Glossa opens."]) {
        t.assert.ok(text.includes(want), `missing "${want}" in ${text}`);
      }
      t.assert.ok(!/items\.|net:|[a-z]+_[a-z]+/.test(text), `jargon in: ${text}`);
      await shot1536(t, "t48-install-1536x816.png");
      // Cancelling installs nothing.
      await dlg.getByRole("button", { name: "Cancel" }).click();
      t.assert.equal((await app.run("plugin.list")).installed.length, 0, "cancelling the install screen installs nothing");
      const card = await installFixture(t);
      t.assert.ok((await card.innerText()).includes("Not reviewed"), "the card says Not reviewed");
      t.assert.equal(await card.getByRole("switch", { name: /Use Fixture connection/ }).isChecked(), false, "off after install");
      t.assert.equal((await app.run("plugin.list")).installed[0]?.enabled, false, "plugin.list says the fixture is installed and off");
      t.assert.equal(await card.locator(".plugin-settings").count(), 0, "no settings card while it is off");
      await t.shot("t48-install-1536x816.png");
      await t.app.resize(800, 800);
      await t.settled();
      const sideways = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      t.assert.ok(sideways <= 1, `Settings → Plugins scrolls sideways by ${sideways}px at 800 px`);
      await t.app.shot("t48-plugins-800px.png");
      await t.app.resize(1480, 950);

      // On: the declared card is drawn, the status line and the button work.
      await turnOn(t, card);
      const settings = card.locator(".plugin-settings");
      await settings.getByText("No key yet.").waitFor();
      await settings.locator("[data-plugin-button=check]").click();
      await flashText(t).filter({ hasText: "Fixture checked" }).waitFor({ timeout: 10000 });
      await settings.locator("input[type=password]").fill("fixture-secret-key");
      await settings.locator("[data-field-save=apiKey]").click();
      await settings.getByText("A key is saved.").waitFor({ timeout: 10000 });
      t.assert.ok(!(await page.content()).includes("fixture-secret-key"), "the key is shown back");
      t.assert.ok(!(await app.log()).includes("fixture-secret-key"), "the key is in the app's output");
      await settings.locator("select[data-field=mode]").selectOption("full");
      await page.waitForFunction(() => document.querySelector("select[data-field=mode]")?.value === "full");
      // The select shows "full" the moment it is chosen; the app saves it a moment later, so wait for the saved value.
      let saved;
      for (const deadline = Date.now() + 10000; Date.now() < deadline;) {
        saved = (await app.run("plugin.card", { id: ID })).fields.find((f) => f.id === "mode")?.value;
        if (saved === "full") break;
        await page.waitForTimeout(100);
      }
      t.assert.equal(saved, "full", "plugin.card reports the mode field as full after choosing it");
      await shot1536(t, "t48-card-1536x816.png");
    },
  },
];
