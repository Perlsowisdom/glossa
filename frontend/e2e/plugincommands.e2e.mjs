// T67b, commands a plugin adds, in the real app. A small plugin made in a temporary folder declares three commands. It is installed through
// the real install screen (which says what commands it adds), turned on (its card lists them and Settings → Advanced → Commands shows them
// under its name, and one runs from there), and turned off (they are gone). Nothing reaches the network.
// Screenshots t67b-<screen>-<light|dark>.png at 1536 x 816.

import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { removeAllPlugins } from "./helpers.mjs";

const ID = "cmd-demo";

function makePlugin() {
  const dir = mkdtempSync(join(tmpdir(), "glossa-t67b-"));
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "plugin.json"), JSON.stringify({
    id: ID, name: "Command demo", version: "1.0.0", author: "Test", licence: "MIT", minGlossa: "0.7.0", apiVersion: 1, kind: "tool", main: "main.js",
    description: "Adds a few commands for other apps.", permissions: ["items.read"],
    commands: [
      { id: "echo", description: "Say the words back.", args: { words: { type: "string", description: "What to say", required: true } } },
      { id: "count_notes", description: "Count the notes in the library.", writes: false },
      { id: "plain", description: "Return one sentence." },
    ],
  }, null, 2));
  writeFileSync(join(dir, "main.js"), `glossa.register({ async command(id, args) {
  if (id === "echo") return { text: "Said " + args.words, data: { words: args.words } };
  if (id === "count_notes") return { text: "Counted", data: { n: (await glossa.items.list("note", { limit: 500 })).length } };
  return "One sentence.";
} });`);
  return dir;
}

async function themed(t, name) {
  await t.app.resize(1536, 816);
  for (const theme of ["light", "dark"]) {
    await t.page.emulateMedia({ colorScheme: theme });
    await t.settled();
    await t.app.shot(`t67b-${name}-${theme}.png`);
  }
  await t.app.resize(1480, 950);
  await t.page.emulateMedia({ colorScheme: null });
}

const go = async (t, hash) => {
  await t.page.evaluate((h) => { location.hash = h; }, hash);
  await t.page.locator(".settings-section:visible").first().waitFor();
};

export default [
  {
    row: "Plugins: a plugin's commands are named on the install screen, listed on its card and under its name in Commands only while it is on, and run",
    shot: "t67b-install-light.png",
    timeout: 240000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await removeAllPlugins(app);
      const dir = makePlugin();
      await go(t, "#settings/plugins");
      await page.evaluate((x) => { window.go.main.App.PickFolder = async () => x; }, dir);
      await page.getByRole("button", { name: "Choose a folder…" }).click();
      const dlg = page.locator("dialog.plugin-install");
      await dlg.waitFor();
      const text = await dlg.innerText();
      t.assert.ok(text.includes("Adds commands other apps can run: echo, count_notes, plain."), text);
      t.assert.ok(text.includes("Not reviewed"), text);
      await themed(t, "install");
      await dlg.getByRole("button", { name: "Install", exact: true }).click();
      await page.locator(`[data-plugin-row=${ID}]`).waitFor({ timeout: 15000 });

      // Off: nothing is listed for other apps yet, and the card says so.
      await go(t, "#settings/commands");
      await page.locator("#cmd-filter").fill("echo");
      t.assert.equal(await page.locator(".cmd-list li", { hasText: "plugin.cmd-demo.echo" }).count(), 0, "a command of a plugin that is off is listed");
      await go(t, `#settings/plugin-${ID}`);
      const card = page.locator(`.plugin-card[data-plugin=${ID}]`);
      await card.waitFor();
      await card.locator("[data-plugin-commands]").waitFor();
      t.assert.ok((await card.innerText()).includes("once you turn the plugin on"), await card.innerText());

      // On: the card lists them, and Commands shows them under the plugin's name.
      await card.getByRole("switch", { name: /Use Command demo/ }).click();
      await card.getByText("while the plugin is on").waitFor({ timeout: 15000 });
      const cardText = await card.locator("[data-plugin-commands]").innerText();
      t.assert.ok(cardText.includes("echo") && cardText.includes("Count the notes in the library."), cardText);
      await themed(t, "card");
      await go(t, "#settings/commands");
      await page.locator("#cmd-filter").fill("demo");
      const group = page.locator(".cmd-group[data-plugin-commands=cmd-demo]");
      await group.waitFor();
      t.assert.ok((await group.innerText()).toLowerCase().includes("command demo"), await group.innerText());
      const row = page.locator(".cmd-list li", { hasText: "plugin.cmd-demo.echo" });
      await row.getByRole("button", { name: "Choose plugin.cmd-demo.echo" }).click();
      await page.locator("#cmd-params").fill('{"words":"hello"}');
      await page.getByRole("button", { name: "Run", exact: true }).click();
      await page.locator("pre.out").filter({ hasText: "Said hello" }).waitFor({ timeout: 15000 });
      await page.evaluate(() => document.querySelector(".cmd-group")?.scrollIntoView({ block: "center" }));
      await themed(t, "commands");

      // Off again: gone.
      await go(t, `#settings/plugin-${ID}`);
      await card.getByRole("switch", { name: /Use Command demo/ }).click();
      await card.getByText("once you turn the plugin on").waitFor({ timeout: 15000 });
      await go(t, "#settings/commands");
      await page.locator("#cmd-filter").fill("echo");
      // The page is kept from the visit before; opening it drops that list at once (T88), so the command is never shown,
      // not even before the fresh list comes back. Read at once, then again once the list has loaded.
      const stale = page.locator(".cmd-list li", { hasText: "plugin.cmd-demo.echo" });
      t.assert.equal(await stale.count(), 0, "the list from the last visit is still on screen");
      await page.locator(".cmd-list:not([aria-busy])").waitFor({ timeout: 15000 });
      t.assert.equal(await stale.count(), 0, "still listed after turning it off");
      await app.run("plugin.remove", { id: ID, keep_links: false }).catch(() => {});
    },
  },
];
