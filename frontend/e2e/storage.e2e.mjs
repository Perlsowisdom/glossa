// Settings → Storage, between two real apps on their own empty libraries, with a temporary folder standing in for the synced one.
// A book one app downloaded can have its space freed and be kept again; a book with only one copy, and a file the person added,
// offer no removal and are refused. Screenshots: storage-before.png, storage-freed.png.

import { existsSync, mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { startApp } from "./app.mjs";

const PASSWORD = "correct horse battery staple";

export default [
  {
    row: "Storage: free up a downloaded book and get it back; an only copy cannot be removed",
    shot: "storage-freed.png",
    timeout: 420000,
    async run(t) {
      const work = mkdtempSync(join(tmpdir(), "glossa-e2e-storage-"));
      const [folder, into, sources] = ["folder", "books", "sources"].map((d) => join(work, d));
      for (const d of [folder, into, sources]) mkdirSync(d);
      const book = (name) => {
        const path = join(sources, `${name}.md`);
        writeFileSync(path, `# ${name}\n\nThe text of ${name}.\n`);
        return path;
      };
      let a = null;
      let b = null;
      try {
        a = await startApp({ build: false, sweep: false, keyring: "glossa-e2e-storage-a", name: "storage-a", fresh: true });
        b = await startApp({ build: false, sweep: false, keyring: "glossa-e2e-storage-b", name: "storage-b", fresh: true });
        await a.run("library.add", { paths: [book("Shared book")], into: join(into, "a") });
        await a.run("sync.setup", { folder, password: PASSWORD, device_name: "Laptop" });
        await a.run("sync.now");
        await b.run("sync.setup", { folder, password: PASSWORD, device_name: "Desktop" });
        await b.run("sync.now");
        // Added after the last sync, so this computer holds the only copy.
        await b.run("library.add", { paths: [book("Only copy")], into: join(into, "b") });

        const { page } = b;
        await page.evaluate(() => { location.hash = "#settings/storage"; });
        const row = (title) => page.locator(".storage-row", { has: page.locator("strong", { hasText: title }) });
        const free = (title) => row(title).getByRole("button", { name: "Free up space" });
        const freeable = () => free("Shared book").waitFor({ timeout: 30000 }).catch(async (e) => {
          const state = { overview: await b.run("storage.overview"), sync: await b.run("sync.status"), at: await page.evaluate(() => location.hash), page: await page.locator(".settings-page").innerText().catch(String) };
          throw new Error(`${e.message.split("\n")[0]} STATE ${JSON.stringify(state)}`);
        });
        await freeable();
        t.assert.match(await row("Only copy").innerText(), /Only one copy/);
        t.assert.equal(await free("Only copy").count(), 0, "an only copy must offer no removal");
        const seen = await b.run("storage.overview");
        const only = seen.books.find((x) => x.title === "Only copy");
        await t.assert.rejects(b.run("storage.free", { item_id: only.id }), "removing an only copy must be refused");
        t.assert.ok(readdirSync(join(into, "b")).some((f) => f.startsWith("Only copy")), "the only copy is gone");
        await b.shot("storage-before.png");

        const synced = seen.places.find((p) => p.name === "Downloaded from your other devices");
        t.assert.ok(synced?.path, `no downloads place: ${JSON.stringify(seen.places)}`);
        const downloaded = () => readdirSync(synced.path).filter((f) => f.startsWith("Shared book"));
        t.assert.equal(downloaded().length, 1);

        await free("Shared book").click();
        const keep = row("Shared book").getByRole("button", { name: "Keep on this device" });
        await keep.waitFor({ timeout: 30000 });
        t.assert.equal(downloaded().length, 0, "the file is still there");
        await b.run("sync.now");
        t.assert.equal(downloaded().length, 0, "a sync brought the freed book back");
        await b.shot("storage-freed.png");
        t.shotTaken = true;

        await keep.click();
        await freeable();
        t.assert.equal(downloaded().length, 1, "the book did not come back");

        // The app that added the file itself is never offered its removal.
        await a.run("sync.now");
        await a.page.evaluate(() => { location.hash = "#settings/storage"; });
        await a.page.locator(".storage-row strong", { hasText: "Shared book" }).waitFor({ timeout: 30000 });
        // (The other book reached this app by sync, so it may be freed here; the one it added may not.)
        const theirs = a.page.locator(".storage-row", { has: a.page.locator("strong", { hasText: "Shared book" }) });
        t.assert.equal(await theirs.getByRole("button", { name: "Free up space" }).count(), 0);
        t.assert.ok(existsSync(join(into, "a")) && readdirSync(join(into, "a")).some((f) => f.startsWith("Shared book")));
      } finally {
        for (const inst of [a, b]) await inst?.run("sync.stop").catch(() => {});
        for (const inst of [a, b]) await inst?.stop().catch(() => {});
        rmSync(work, { recursive: true, force: true });
      }
    },
  },
];
