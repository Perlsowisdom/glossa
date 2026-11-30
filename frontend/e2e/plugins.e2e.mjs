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
async function cleanup(app) {
  await app.run("plugin.install", { path: FIXTURE, approved: true }).catch(() => {});
  await app.run("plugin.clear_secret", { id: ID }).catch(() => {});
  const list = await app.run("plugin.list").catch(() => ({ installed: [] }));
  for (const p of list.installed) await app.run("plugin.remove", { id: p.id, keep_links: false }).catch(() => {});
  await app.run("connect.sync_set_on_open", { id: ID, on: true }).catch(() => {});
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
      t.assert.equal((await app.run("plugin.list")).installed.length, 0);
      const card = await installFixture(t);
      t.assert.ok((await card.innerText()).includes("Not reviewed"), "the card says Not reviewed");
      t.assert.equal(await card.getByRole("switch", { name: /Use Fixture connection/ }).isChecked(), false, "off after install");
      t.assert.equal((await app.run("plugin.list")).installed[0].enabled, false);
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
      t.assert.equal((await app.run("plugin.card", { id: ID })).fields.find((f) => f.id === "mode").value, "full");
      await shot1536(t, "t48-card-1536x816.png");
    },
  },
  {
    row: "Plugins: the menu entry appears only when ready() says so, without reopening the note; a dialog with a field-mapping list; a notice; Remove asks about the links",
    shot: "t48-menu-1536x816.png",
    timeout: 300000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await cleanup(app);
      await app.run("plugin.install", { path: FIXTURE, approved: true });
      await app.run("plugin.enable", { id: ID });
      const n = await t.openNote("Grace is **free**.", "Fixture note");
      // No key yet: not ready, so the entry is not offered.
      await openNoteMenu(t);
      let labels = await page.locator(".popover [role=menuitem]").allInnerTexts();
      t.assert.ok(!labels.includes("Send to Fixture"), labels.join(" | "));
      // The key arrives while the menu is open: the entry is added to it, without reopening the note.
      await app.run("plugin.set_secret", { id: ID, value: "k-1" });
      await page.getByRole("menuitem", { name: "Send to Fixture" }).waitFor({ timeout: 15000 });
      await t.shot("t48-menu-1536x816.png");
      await shot1536(t, "t48-menu-1536x816.png");
      await openNoteMenu(t).catch(() => {});
      await page.getByRole("menuitem", { name: "Send to Fixture" }).click();
      await flashText(t).filter({ hasText: "Sent Fixture note to Fixture" }).waitFor({ timeout: 15000 });
      t.assert.equal(linkCount(app), 1, "the link was made");
      // Turning the plugin off removes the entry at once; the link stays.
      await app.run("plugin.disable", { id: ID });
      await page.keyboard.press("Escape");
      await page.waitForTimeout(500);
      await openNoteMenu(t);
      t.assert.ok(!(await page.locator(".popover [role=menuitem]").allInnerTexts()).includes("Send to Fixture"), "still offered while off");
      await page.keyboard.press("Escape");
      await app.run("plugin.enable", { id: ID });

      // My work: the entry with a form that has a field-mapping list.
      await page.evaluate(() => { location.hash = "#sermons"; });
      await page.locator(".view:visible button.new-btn").first().click();
      await page.getByRole("menuitem", { name: "Map fields…" }).click();
      const form = page.locator("dialog.plugin-dialog");
      await form.waitFor();
      t.assert.ok((await form.innerText()).includes("Choose where each Fixture field goes."), "the form's words");
      const rows = await form.locator(".plugin-mapping tr").count();
      t.assert.equal(rows, 2, "two rows to map");
      await form.locator("select[data-row=notes]").selectOption("body");
      await shot1536(t, "t48-dialog-1536x816.png");
      await form.getByRole("button", { name: "Save mapping" }).click();
      await flashText(t).filter({ hasText: "Mapping saved: title and body" }).waitFor({ timeout: 15000 });
      // Closing it without an answer is fine too.
      await page.locator(".view:visible button.new-btn").first().click();
      await page.getByRole("menuitem", { name: "Map fields…" }).click();
      await page.locator("dialog.plugin-dialog").getByRole("button", { name: "Not now" }).click();
      await page.locator("dialog.plugin-dialog").waitFor({ state: "detached" });

      // Remove asks one question: keep its links (the default) or remove them. The note stays.
      await open(t);
      const card = page.locator(`.plugin-card[data-plugin=${ID}]`);
      await card.getByRole("button", { name: "Remove Fixture connection" }).click();
      const q = page.locator("dialog.plugin-remove");
      await q.waitFor();
      t.assert.ok((await q.innerText()).includes("Keep its 1 link"), await q.innerText());
      t.assert.equal(await q.locator("input[type=checkbox]").isChecked(), true, "keep is the default");
      await shot1536(t, "t48-remove-1536x816.png");
      await q.getByRole("button", { name: "Remove", exact: true }).click();
      await page.getByText("Nothing is installed yet.").waitFor({ timeout: 15000 });
      t.assert.equal(linkCount(app), 1, "its link was kept");
      t.assert.equal((await app.run("note.get", { id: n.id })).title, "Fixture note", "the note stays");
      // Again, this time dropping the links.
      await installFixture(t);
      await app.run("plugin.enable", { id: ID });
      await app.run("plugin.remove", { id: ID, keep_links: false });
      t.assert.equal(linkCount(app), 0, "the links were removed");
    },
  },
  {
    row: "Plugins: a theme changes the window's colours, is chosen in Appearance and saved on this device; a theme with a url() or foreign rules shows what was dropped",
    shot: "t48-theme-1536x816.png",
    timeout: 240000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await cleanup(app);
      const dir = join(app.library, "..", "theme-fixture");
      mkdirSync(dir, { recursive: true });
      writeFileSync(join(dir, "plugin.json"), JSON.stringify({ id: "midnight-blue", name: "Midnight blue", version: "1.0.0", author: "Glossa tests", licence: "MIT",
        minGlossa: "0.7.0", apiVersion: 1, kind: "theme", theme: "theme.css", description: "Dark blue colours." }));
      writeFileSync(join(dir, "theme.css"), [
        "@import url('https://example.com/other.css');",
        ":root { --bg: #112233; --panel: #1a2d44; --fg: #eaf1f8; --muted: #9fb3c8; --line: #2c4560; --accent: #7cc0ff; --panel-bg: url(https://example.com/x.png); background: red; }",
        ":root[data-theme='dark'] { --bg: #112233; --fg: #eaf1f8; }",
        "@media (prefers-color-scheme: dark) { :root:not([data-theme='light']) { --bg: #112233; --fg: #eaf1f8; } }",
        "body, .evil { display: none; }",
      ].join("\n"));
      await open(t);
      await pickFolder(t, dir);
      await page.getByRole("button", { name: "Choose a folder…" }).click();
      const dlg = page.locator("dialog.plugin-install");
      await dlg.waitFor();
      const dropped = await dlg.locator(".plugin-dropped").innerText();
      for (const want of ["@import", "background", "--panel-bg", ".evil"]) t.assert.ok(dropped.includes(want), `not said as dropped: ${want}\n${dropped}`);
      t.assert.ok(!(await dlg.innerText()).includes("It asks to"), "a theme asks for nothing");
      await shot1536(t, "t48-theme-dropped-1536x816.png");
      await dlg.getByRole("button", { name: "Install", exact: true }).click();
      await page.locator(".plugin-card[data-plugin=midnight-blue]").waitFor({ timeout: 15000 });

      // Appearance: Glossa default first, then the theme; choosing it applies at once.
      await open(t, "#settings/appearance");
      const choices = page.locator("[data-appearance=themes] .theme-choice");
      await choices.nth(1).waitFor({ timeout: 15000 });
      t.assert.ok((await choices.first().innerText()).includes("Glossa default"), "default first");
      const bg = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
      const before = await bg();
      await choices.nth(1).locator("input").check();
      await page.waitForFunction((b) => getComputedStyle(document.body).backgroundColor !== b, before);
      t.assert.equal(await bg(), "rgb(17, 34, 51)");
      t.assert.equal(await page.evaluate(() => getComputedStyle(document.body).display), "block", "a rule outside the tokens was kept");
      await shot1536(t, "t48-theme-1536x816.png");
      // Kept on this device: it is still applied after a reload.
      await page.reload();
      await page.waitForSelector(".shell", { timeout: 30000 });
      await page.waitForFunction(() => getComputedStyle(document.body).backgroundColor === "rgb(17, 34, 51)", null, { timeout: 15000 });
      await open(t, "#settings/appearance");
      await page.locator("[data-appearance=themes] input[data-theme-id=default]").check();
      await page.waitForFunction(() => getComputedStyle(document.body).backgroundColor !== "rgb(17, 34, 51)");
      await cleanup(app);
      await page.evaluate(() => localStorage.removeItem("glossa.plugintheme"));
    },
  },
  {
    row: "Plugins: Send to Any and Send to Obsidian are absent until Any is paired and Obsidian has a vault, and appear without reopening the note",
    shot: "t48-usable-1536x816.png",
    timeout: 300000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await cleanup(app);
      await putAnyInState(app); // the cleanup took every plugin out, Any too: it comes back off, looking only at the fake
      app.any.forget();
      await app.run("connect.disable", { id: "obsidian" });
      await t.openNote("Words to send.", "Usable note");
      const names = async () => { await openNoteMenu(t); const l = await page.locator(".popover [role=menuitem]").allInnerTexts(); await page.keyboard.press("Escape"); return l; };
      let l = await names();
      t.assert.ok(!l.includes("Send to Any") && !l.includes("Send to Obsidian"), `offered while off: ${l.join(" | ")}`);
      // On but not paired: still not offered.
      await app.run("plugin.enable", { id: "any" });
      await page.evaluate(() => window.dispatchEvent(new Event("focus")));
      await page.waitForTimeout(800);
      l = await names();
      t.assert.ok(!l.includes("Send to Any"), `offered before pairing: ${l.join(" | ")}`);
      // Paired: the entry appears in a menu that is already open.
      await openNoteMenu(t);
      t.assert.ok(!(await page.locator(".popover [role=menuitem]").allInnerTexts()).includes("Send to Any"));
      await pairAny(app);
      await page.evaluate(() => window.dispatchEvent(new Event("focus")));
      await page.getByRole("menuitem", { name: "Send to Any" }).waitFor({ timeout: 15000 });
      await t.shot("t48-usable-1536x816.png");
      await page.keyboard.press("Escape");
      // Obsidian: on without a vault is not offered; with a vault it is.
      await app.run("connect.enable", { id: "obsidian" });
      await page.evaluate(() => window.dispatchEvent(new Event("focus")));
      await page.waitForTimeout(800);
      l = await names();
      t.assert.ok(!l.includes("Send to Obsidian") && l.includes("Send to Any"), l.join(" | "));
      const vault = join(app.library, "..", "vault");
      mkdirSync(vault, { recursive: true });
      await app.run("obsidian.set_vault", { path: vault });
      await page.evaluate(() => window.dispatchEvent(new Event("focus")));
      await page.waitForTimeout(800);
      l = await names();
      t.assert.ok(l.includes("Send to Obsidian"), l.join(" | "));
      // Off again: gone from the same open note.
      await app.run("connect.disable", { id: "obsidian" });
      await app.run("plugin.disable", { id: "any" });
      await page.evaluate(() => window.dispatchEvent(new Event("focus")));
      await page.waitForTimeout(800);
      l = await names();
      t.assert.ok(!l.includes("Send to Any") && !l.includes("Send to Obsidian"), l.join(" | "));
    },
  },
  {
    row: "Plugins: the sync when Glossa opens runs for a ready connection with one summary notice, lists what needs you, and stays away when its switch is off",
    shot: "t48-sync-1536x816.png",
    timeout: 360000,
    async run(t) {
      const { app } = t;
      await t.reset();
      await cleanup(app);
      await app.run("plugin.install", { path: FIXTURE, approved: true });
      await app.run("plugin.enable", { id: ID });
      await app.run("plugin.set_secret", { id: ID, value: "k-2" });
      // Opening the app again: one notice, no dialog.
      await app.restart();
      let page = app.page;
      await page.waitForSelector(".shell", { timeout: 30000 });
      // One summary, as a small notice with a way in to the list (it never blocks and opens no dialog).
      await page.locator(".sync-toast", { hasText: "Synced 12 with Fixture connection: 3 updated there, 2 updated here, 1 needs you" }).waitFor({ timeout: 30000 });
      t.assert.equal(await page.locator("dialog[open]").count(), 0, "a dialog opened for the sync");
      // The one list of conflicts, with the three choices.
      await page.evaluate(() => { location.hash = "#settings/plugins"; });
      const list = page.locator(".plugin-conflicts");
      await list.waitFor({ timeout: 15000 });
      t.assert.ok((await list.innerText()).includes("A note that changed twice"), await list.innerText());
      for (const c of ["glossa", "theirs", "both"]) await list.locator(`[data-choice=${c}]`).waitFor();
      await app.resize(1536, 816);
      await app.shot("t48-sync-1536x816.png");
      await app.resize(1480, 950);
      await list.locator("[data-choice=both]").click();
      await list.waitFor({ state: "detached", timeout: 15000 });
      // Sync now on the card says the same line, and it comes back to the list.
      const card = page.locator(`.plugin-card[data-plugin=${ID}]`);
      await card.locator("[data-plugin-sync]").click();
      await page.locator("#flash.show", { hasText: "Synced 12 with Fixture connection" }).waitFor({ timeout: 15000 });
      // Its switch off: the next start does not sync with it.
      await card.getByRole("switch", { name: "Sync with Fixture connection when Glossa opens" }).click();
      await page.waitForFunction(async () => JSON.parse(await window.go.main.App.Run("connect.sync_list", "{}")).find((s) => s.id === "fixture-connection")?.on_open === false);
      await app.restart();
      page = app.page;
      await page.waitForSelector(".shell", { timeout: 30000 });
      await page.waitForTimeout(5000);
      t.assert.equal(await page.locator("#flash.show", { hasText: "Synced" }).count(), 0, "it synced with its switch off");
      t.assert.equal((await app.run("connect.sync_list")).find((s) => s.id === ID).last ?? "", "", "nothing ran this session");
      await cleanup(app);
    },
  },
];
