// T102 (for T95): sending a personal copy of a book to a plugin, in the real app. A small plugin (fixture-plugins/file-send) asks
// Glossa for a book's file when its button is pressed. The book is a personal copy whose licence lets a copy be kept and sets no
// limit, so Glossa draws its own question: the book's title, the plugin's name, the hosts it declared and the personal-copy
// warning. Escape means "Don't send" (the plugin gets declined); "Send this time" sends and asks again next time; "Always for this
// book" sends and stops asking; "Forget books you allowed" on the plugin's card makes it ask again. Nothing reaches the network:
// the plugin only asks for the file, and the host it names is not a real one.
// Screenshot t102-personal-copy-1536x816.png.

import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { repo } from "./app.mjs";
import { epub } from "./fixtures.mjs";
import { removeAllPlugins } from "./helpers.mjs";

const FIXTURE = join(repo, "frontend", "e2e", "fixture-plugins", "file-send");
const ID = "file-send";
const TITLE = "T102 Bought Book";
const pause = (ms) => new Promise((r) => setTimeout(r, ms));

const open = async (t, hash) => {
  await t.page.evaluate((h) => { location.hash = h; }, hash);
  await t.page.locator(".settings-section:visible").first().waitFor();
};

// addBook puts a personal copy in the library that may be kept and has no limit, so Glossa asks about it.
async function addBook(t) {
  const { app } = t;
  const dir = join(dirname(app.library), "t102-books");
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "t102-bought.epub"), epub(TITLE));
  await app.run("library.add", { paths: [dir] });
  let item;
  for (let i = 0; i < 40 && !item; i++) {
    item = (await app.run("library.items", { text: TITLE, limit: 5 })).items.find((x) => x.status === "online");
    if (!item) await pause(250);
  }
  if (!item) throw new Error(`${TITLE} is not in the library`);
  await app.run("library.set_licence", { item_ids: [item.id], type: "personal_purchase", no_limits: true });
  return item;
}

export default [
  {
    row: "Plugins: a plugin asking for a personal copy of a book gets Glossa's own question (Escape = Don't send, Send this time, Always, Forget books you allowed)",
    shot: "t102-personal-copy-1536x816.png",
    timeout: 240000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await removeAllPlugins(app);
      const book = await addBook(t);

      // Install it through the real install screen; the screen says personal copies go only after Glossa asks.
      await open(t, "#settings/plugins");
      await page.evaluate((x) => { window.go.main.App.PickFolder = async () => x; }, FIXTURE);
      await page.getByRole("button", { name: "Choose a folder…" }).click();
      const install = page.locator("dialog.plugin-install");
      await install.waitFor();
      const text = await install.innerText();
      t.assert.ok(text.includes("Install File sender?") && /personal copy goes only after Glossa asks/i.test(text), text);
      await install.getByRole("button", { name: "Install", exact: true }).click();
      await page.locator(`[data-plugin-row=${ID}]`).waitFor({ timeout: 15000 });

      // On, with the book chosen.
      await open(t, `#settings/plugin-${ID}`);
      const card = page.locator(`.plugin-card[data-plugin=${ID}]`);
      await card.waitFor({ timeout: 15000 });
      await card.getByRole("switch", { name: /Use File sender/ }).click();
      await card.locator("[data-plugin-button=send]").waitFor({ timeout: 15000 });
      await app.run("plugin.set_setting", { id: ID, key: "bookId", value: book.id });
      await open(t, `#settings/plugin-${ID}`);
      await card.locator("[data-plugin-button=send]").waitFor({ timeout: 15000 });
      t.assert.equal(await card.locator("[data-plugin-forget-files]").count(), 0, "nothing allowed yet, so nothing to forget");

      const dlg = page.locator("dialog.file-confirm");
      const ask = () => card.locator("[data-plugin-button=send]").click();
      const answer = async (n, want) => { await card.locator(".plugin-status", { hasText: `Last answer: #${n} ${want}` }).waitFor({ timeout: 15000 }); };

      // 1. Escape is Don't send: the plugin gets declined.
      await ask();
      await dlg.waitFor({ timeout: 15000 });
      const words = await dlg.innerText();
      t.assert.ok(words.includes(`Send “${TITLE}” to File sender?`), words);
      t.assert.ok(words.includes("File sender") && words.includes("drive.example.test"), words);
      t.assert.ok(words.includes("This is your personal copy. Send it only to your own account."), words);
      for (const b of ["Send this time", "Always for this book with File sender", "Don’t send"]) {
        t.assert.equal(await dlg.getByRole("button", { name: b, exact: true }).count(), 1, `the button ${b}`);
      }
      t.assert.equal(await page.evaluate(() => document.activeElement?.getAttribute("data-file-confirm")), "no", "Don't send has the focus");
      await t.shot();
      await page.keyboard.press("Escape");
      await dlg.waitFor({ state: "detached" });
      await answer(1, "no file: declined");

      // 2. Send this time sends, and the next call asks again.
      await ask();
      await dlg.waitFor({ timeout: 15000 });
      await dlg.getByRole("button", { name: "Send this time", exact: true }).click();
      await answer(2, "got t102-bought.epub");
      t.assert.equal(await card.locator("[data-plugin-forget-files]").count(), 0, "Send this time is not remembered");
      await ask();
      await dlg.waitFor({ timeout: 15000 });

      // 3. Always for this book sends, and then nothing is asked.
      await dlg.getByRole("button", { name: "Always for this book with File sender", exact: true }).click();
      await answer(3, "got t102-bought.epub");
      await card.locator("[data-plugin-forget-files]").waitFor({ timeout: 15000 });
      await ask();
      await answer(4, "got t102-bought.epub");
      t.assert.equal(await dlg.count(), 0, "asked again after Always");

      // 4. Forget books you allowed: it asks again, and Don't send is declined.
      await card.locator("[data-plugin-forget-files]").click();
      await card.getByText("Forgotten. It will ask before sending those books again.").waitFor({ timeout: 15000 });
      t.assert.equal(await card.locator("[data-plugin-forget-files]").count(), 0, "the Forget button goes once nothing is allowed");
      await ask();
      await dlg.waitFor({ timeout: 15000 });
      await dlg.getByRole("button", { name: "Don’t send", exact: true }).click();
      await answer(5, "no file: declined");

      await removeAllPlugins(app);
    },
  },
];
