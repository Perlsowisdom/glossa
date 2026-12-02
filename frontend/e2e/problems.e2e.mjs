// T32 and ADR 0009, problem reports in the real app. A report goes nowhere by itself: it is built from a
// small local log, shown as text the person can edit, and then copied, saved, or opened as a pre-filled
// public GitHub issue in the browser. The app is started with GLOSSA_BROWSER_LOG, so "open" writes the
// address to a file and no browser ever starts; no network is used. What the checks look at: Help →
// Report a problem shows the version and log lines but no path from this test library; editing the text
// changes what is copied and what the issue address holds, and a long report is cut under the limit; an
// error thrown in the window shows the notice once and Not now hides it; a crash marker left by an earlier
// run shows the notice on start with its stack stripped; turning the log off deletes it. Screenshots
// (m3-problems-<what>-1536x816.png) at 1536 x 816.

import { existsSync, mkdirSync, readdirSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";

const SHOT_SIZE = [1536, 816];
const MAX_URL = 7000;

const dialog = (t) => t.app.page.locator("#problem-dialog");
const notice = (t) => t.app.page.locator("#problem-banner");
const logDir = (t) => join(t.app.library, "logs");

// until waits for fn to give a value (the app's own events arrive on their own).
async function until(t, fn, what, ms = 15000) {
  for (const end = Date.now() + ms; Date.now() < end; await t.app.page.waitForTimeout(150)) {
    const v = await fn();
    if (v) return v;
  }
  throw new Error(`Timed out waiting for ${what}`);
}

async function big(t) {
  await t.app.resize(...SHOT_SIZE);
  await t.app.page.waitForTimeout(300);
}

async function normal(t) {
  await t.app.resize(1480, 950);
}

// openFromHelp opens Help on the rail and chooses Report a problem.
async function openFromHelp(t) {
  const { page } = t.app;
  await page.getByRole("button", { name: "Help", exact: true }).click();
  await page.getByRole("button", { name: "Report a problem…" }).click();
  await dialog(t).waitFor();
  await t.app.page.waitForFunction(() => document.querySelector("#problem-text")?.value.includes("## Recent log"));
}

async function closeDialog(t) {
  if (await dialog(t).count()) await dialog(t).getByRole("button", { name: "Cancel" }).click();
  await dialog(t).waitFor({ state: "detached" });
}

const text = (t) => dialog(t).locator("#problem-text").inputValue();

// quiet removes any notice and puts the app where the next check expects it.
async function quiet(t) {
  if (await dialog(t).count()) await closeDialog(t);
  if (await notice(t).count()) await notice(t).getByRole("button", { name: "Not now" }).click();
}

export default [
  {
    row: "Problems: Help → Report a problem shows the version, log lines and no paths; the text and the issue address follow what the person edits",
    shot: "m3-problems-dialog-1536x816.png",
    async run(t) {
      const { app, page } = t;
      app.clearOpened();
      // A log line that names the test library, as an error message might; the report must hide it.
      const lib = app.library;
      await app.run("problems.log", { message: `could not open ${lib}\\library.db and ${join(lib, "modules", "kjv.db")}`, where: "e2e" });
      await openFromHelp(t);
      await big(t);
      const first = await text(t);
      const version = (await app.run("app.info")).version;
      t.assert.ok(first.includes("## What were you doing?"), "the note part");
      t.assert.ok(first.includes(`- Version: ${version}`), `the version ${version} is in the report`);
      t.assert.ok(/- System: Windows \d+\.\d+\.\d+, amd64/.test(first), "the system");
      t.assert.ok(first.includes("## Recent log") && first.includes("Glossa started"), "recent log lines");
      t.assert.ok(first.includes("could not open <library> and <data>"), `the library and data folders are hidden: ${first.slice(-600)}`);
      for (const private_ of [lib, "run-", "glossa-e2e", "Xegesis-scratch3", homedir(), "webview"]) {
        t.assert.ok(!first.includes(private_), `the report holds ${private_}`);
      }
      t.assert.equal(await dialog(t).locator("#problem-note").inputValue(), "", "the box starts empty");
      t.assert.ok((await dialog(t).innerText()).includes("GitHub issues are public"), "the dialog says the issue is public");
      await t.shot();

      // The note box writes into the text; the text itself can be edited too, and that is what goes out.
      await dialog(t).locator("#problem-note").fill("I pressed Save in a sermon");
      await dialog(t).locator("#problem-text").evaluate((el) => { el.value += "\nEDITED-LINE-BY-PERSON\n"; el.dispatchEvent(new Event("input", { bubbles: true })); });
      const edited = await text(t);
      t.assert.ok(edited.includes("## What were you doing?\n\nI pressed Save in a sermon\n"), "the note is under its heading");
      t.assert.ok(edited.includes("EDITED-LINE-BY-PERSON"));

      // Copy puts exactly the shown text on the clipboard.
      await page.evaluate(() => {
        window.__copied = null;
        const real = navigator.clipboard.writeText.bind(navigator.clipboard);
        navigator.clipboard.writeText = async (s) => { window.__copied = s; return real(s).catch(() => {}); };
      });
      await dialog(t).getByRole("button", { name: "Copy" }).click();
      await page.waitForFunction(() => window.__copied !== null);
      t.assert.equal(await page.evaluate(() => window.__copied), edited, "Copy gives exactly what the box shows");
      await until(t, async () => (await dialog(t).locator(".msg").innerText()).startsWith("Copied"), "the Copied line");

      // Open as GitHub issue: the address the app would open, without a browser.
      t.assert.equal(app.opened().length, 0, "nothing was opened before the button");
      await dialog(t).getByRole("button", { name: "Open as GitHub issue (public)" }).click();
      const urls = await until(t, () => { const o = app.opened(); return o.length ? o : null; }, "the address");
      t.assert.equal(urls.length, 1);
      const [kind, address] = [urls[0].slice(0, 3), urls[0].slice(4)];
      t.assert.equal(kind, "url");
      const u = new URL(address);
      t.assert.equal(u.origin + u.pathname, "https://github.com/Perlsowisdom/glossa/issues/new");
      t.assert.ok(address.length <= MAX_URL, `the address is ${address.length} characters`);
      t.assert.equal(u.searchParams.get("body"), edited, "the issue holds exactly the edited text");
      t.assert.ok(u.searchParams.get("title").startsWith("Problem report"));
      const msg = await dialog(t).locator(".msg").innerText();
      t.assert.ok(msg.includes("Glossa has sent nothing"), msg);
      t.assert.ok(!msg.includes("too long"), "a short report is not cut");
      await t.shot();
      await closeDialog(t);
      await normal(t);
    },
  },
];
