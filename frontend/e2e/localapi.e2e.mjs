// T66a and ADR 0019, the local API in the real app. A fake app on this computer (this script, talking to
// 127.0.0.1) asks to connect: nothing listens until Settings → Advanced → Other apps has the switch on; the
// window then asks "<App> wants to: …" and the app gets a token only on Allow; the token opens a search in
// the running window; the app is listed in Settings with what it may do and Remove ends its token; turning
// the switch off stops the listener and removes the port file. The rest (levels, Host, limits, hashes) is
// Go tests in internal/localapi. Screenshots (t66a-*.png) at 1536 x 816, light and dark.

import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

const SHOT_SIZE = [1536, 816];

async function until(t, fn, what, ms = 15000) {
  for (const end = Date.now() + ms; Date.now() < end; await t.app.page.waitForTimeout(150)) {
    const v = await fn();
    if (v) return v;
  }
  throw new Error(`Timed out waiting for ${what}`);
}

export default [
  {
    row: "Other apps: the switch starts the local API; a fake app asks, the window asks, Allow gives a token that opens a search; Settings lists the app; Remove ends the token; off removes the port file",
    shot: "t66a-settings-light.png",
    async run(t) {
      const { app, page } = t;
      const portFile = join(app.library, "localapi-port.json");
      await app.resize(...SHOT_SIZE);
      await page.evaluate(() => { location.hash = "#settings/apps"; });
      const sw = page.getByRole("switch", { name: "Let other apps on this computer use Glossa" });
      await sw.waitFor();
      t.assert.ok(!(await sw.isChecked()), "off by default");
      t.assert.ok(!existsSync(portFile), "nothing listens while the switch is off");

      await sw.check();
      await page.locator("#localapi-address").waitFor();
      const { port } = JSON.parse(readFileSync(portFile, "utf8"));
      const base = `http://127.0.0.1:${port}`;
      t.assert.ok((await page.locator("#localapi-address").innerText()).endsWith(`:${port}`), "the page shows the address in use");

      // The fake app asks; its request waits for the person.
      const ask = fetch(`${base}/v1/connect`, {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: "Reading Helper", levels: ["open", "read", "write"] }),
      }).then((r) => r.json());
      const dlg = page.locator("dialog.localapi-dialog");
      await dlg.waitFor();
      const words = await dlg.innerText();
      t.assert.ok(words.includes("Reading Helper wants to:"), words);
      for (const w of ["open passages and books in Glossa", "read your library", "add and change notes, highlights and lists"]) t.assert.ok(words.includes(w), `the window says "${w}"`);
      await t.shot("t66a-approval-light.png");
      await page.emulateMedia({ colorScheme: "dark" });
      await page.waitForTimeout(300);
      await t.shot("t66a-approval-dark.png");
      await page.emulateMedia({ colorScheme: "light" });
      await dlg.getByRole("button", { name: "Allow" }).click();
      const got = await ask;
      t.assert.ok(typeof got.token === "string" && got.token.length > 20, "Allow gives a token");
      const auth = { Authorization: `Bearer ${got.token}`, "Content-Type": "application/json" };

      // The token opens a search in the running window.
      const opened = await fetch(`${base}/v1/open`, { method: "POST", headers: auth, body: JSON.stringify({ kind: "search", query: "grace" }) });
      t.assert.equal(opened.status, 200);
      await until(t, () => page.evaluate(() => location.hash.startsWith("#search")), "the window showing the search");

      // Settings lists the app and what it may do.
      await page.evaluate(() => { location.hash = "#settings/apps"; });
      const row = page.locator(".setting", { hasText: "Reading Helper" });
      await row.waitFor();
      const line = await row.innerText();
      t.assert.ok(line.includes("read your library") && line.includes("Connected"), line);
      await t.shot("t66a-settings-light.png");
      await page.emulateMedia({ colorScheme: "dark" });
      await page.waitForTimeout(300);
      await t.shot("t66a-settings-dark.png");
      await page.emulateMedia({ colorScheme: "light" });

      // Remove ends the token at once.
      await row.getByRole("button", { name: "Remove Reading Helper" }).click();
      await page.locator(".setting", { hasText: "Reading Helper" }).waitFor({ state: "detached" });
      const after = await fetch(`${base}/v1/me`, { headers: auth });
      t.assert.equal(after.status, 401, "a removed app's token no longer works");

      // Off stops the listener at once and removes the port file.
      await sw.uncheck();
      await until(t, () => !existsSync(portFile), "the port file to go");
      const down = await fetch(`${base}/v1/me`, { headers: auth }).then(() => false, () => true);
      t.assert.ok(down, "nothing answers after the switch is turned off");
      await page.emulateMedia({ colorScheme: null });
      await app.resize(1480, 950);
    },
  },
];
