// T52a: device sync through the built-in folder-sync plugin, between two real apps. Two copies of the app run at once, each on its
// own library copy (its own device), with one temporary folder standing in for the folder a sync service copies. The plugin is in
// Settings → Plugins and is on; a note made on one app appears on the other, and one made on the other comes back. Nothing here touches
// your own library or a real cloud folder. Settings → Sync then names the plugin that keeps the files (T52b).
// Screenshots: t52a-sync-plugin.png, t52b-settings-sync.png (run at 1536 x 816: GLOSSA_E2E_SIZE=1536x816)

import { existsSync, mkdtempSync, readdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { startApp } from "./app.mjs";

const PASSWORD = "correct horse battery staple";

export default [
  {
    row: "Folder sync is a plugin: two apps sync a note through it, both ways",
    shot: "t52a-sync-plugin.png",
    timeout: 420000,
    async run(t) {
      const folder = mkdtempSync(join(tmpdir(), "glossa-e2e-syncfolder-"));
      let a = null;
      let b = null;
      const errors = [];
      try {
        a = await startApp({ build: false, sweep: false, keyring: "glossa-e2e-sync-a", name: "sync-a", lite: true });
        b = await startApp({ build: false, sweep: false, keyring: "glossa-e2e-sync-b", name: "sync-b", lite: true });
        const sa = await a.run("sync.status");
        const sb = await b.run("sync.status");
        t.assert.equal(sa.configured, false);
        t.assert.notEqual(sa.device_id, sb.device_id, "the two apps must be two devices");

        // The plugin is installed with Glossa and shows in Settings → Plugins as a sync plugin.
        const listed = (await a.run("plugin.list")).installed.find((p) => p.id === "foldersync");
        t.assert.ok(listed && listed.kind === "sync" && listed.built_in, `the folder-sync plugin: ${JSON.stringify(listed)}`);

        // A makes a note and sets sync up on the folder (this turns the plugin on and points it at the folder), then syncs.
        const note = await a.run("note.create", { title: "Sync note", body: "Written on A." });
        await a.run("sync.setup", { folder, password: PASSWORD, remember: true });
        await a.run("sync.now");
        t.assert.ok(existsSync(join(folder, "Glossa Sync")), "the plugin made the Glossa Sync folder");
        const mine = (await a.run("plugin.list")).installed.find((p) => p.id === "foldersync");
        t.assert.ok(mine.enabled, "setting sync up turns the plugin on");

        // B joins the same folder with the password and the note appears.
        await b.run("sync.setup", { folder, password: PASSWORD, remember: true });
        await b.run("sync.now");
        t.assert.equal((await b.run("note.get", { id: note.id })).body.trim(), "Written on A.");

        // And back: a note made on B reaches A.
        const reply = await b.run("note.create", { title: "Reply", body: "Written on B." });
        await b.run("sync.now");
        await a.run("sync.now");
        t.assert.equal((await a.run("note.get", { id: reply.id })).body.trim(), "Written on B.");

        // Nothing in the folder is plain text.
        const names = readdirSync(join(folder, "Glossa Sync"), { recursive: true }).join(" ");
        t.assert.ok(!names.includes("Sync note") && !names.includes("Reply"), "a note's title is in a file name");

        // The plugin is in Settings → Plugins on A, turned on, with its folder.
        await a.page.evaluate(() => { location.hash = "#settings/plugin-foldersync"; });
        const card = a.page.locator(".plugin-card[data-plugin=foldersync]");
        await card.waitFor({ timeout: 30000 });
        t.assert.ok((await card.innerText()).includes("Folder sync"), "the plugin's card");
        await card.getByRole("switch", { name: /Use Folder sync/ }).waitFor();
        await a.shot("t52a-sync-plugin.png");
        t.shotTaken = true;

        // Settings → Sync on A says which sync plugin keeps the files, and the plugin's folder is one link away.
        await a.page.evaluate(() => { location.hash = "#settings/sync"; });
        const transport = a.page.locator("[data-sync-transport]");
        await transport.waitFor({ timeout: 30000 });
        t.assert.equal(await transport.getAttribute("data-sync-transport"), "foldersync", "the Sync page names the folder-sync plugin");
        await a.shot("t52b-settings-sync.png");
      } finally {
        for (const inst of [a, b]) await inst?.run("sync.stop").catch((e) => errors.push(String(e)));
        for (const inst of [a, b]) await inst?.stop().catch((e) => errors.push(String(e)));
        rmSync(folder, { recursive: true, force: true });
      }
      t.assert.deepEqual(errors, []);
    },
  },
];
