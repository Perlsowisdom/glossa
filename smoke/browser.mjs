import { spawn, execSync } from "node:child_process";
import { mkdirSync, writeFileSync, mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
const { chromium } = createRequire(path.resolve("frontend/package.json"))("playwright-core");

const data = mkdtempSync(path.join(tmpdir(), "glossa-web-"));
mkdirSync(path.join(data, "window"));
const beat = () => writeFileSync(path.join(data, "window", "main.alive"), String(Date.now()));
beat();
const timer = setInterval(beat, 1000);
let exited = false;
const app = spawn(path.resolve("glossa-smoke.exe"), ["--window", "browser"], {
  stdio: "inherit",
  env: { ...process.env, GLOSSA_LIBRARY: path.join(data, "library.db"), SMOKE_ARGS: "--remote-debugging-port=9333 --remote-allow-origins=*" },
});
app.on("exit", (c) => { exited = true; console.log("browser exited", c); });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let cdp;
for (let i = 0; i < 60 && !cdp; i++) { await sleep(1000); cdp = await chromium.connectOverCDP("http://127.0.0.1:9333").catch(() => null); }
assert.ok(cdp, "the web views did not start");
const find = async (title) => {
  for (let i = 0; i < 40; i++) {
    for (const p of cdp.contexts().flatMap((c) => c.pages())) if ((await p.title().catch(() => "")) === title) return p;
    await sleep(500);
  }
  throw new Error("no page " + title);
};
const toolbar = await find("Web browser toolbar");
const page = await find("Start");
const shot = (name) => execSync(`powershell -NoProfile -Command "Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[System.Windows.Forms.Screen]::PrimaryScreen.Bounds; $i=New-Object System.Drawing.Bitmap $b.Width,$b.Height; [System.Drawing.Graphics]::FromImage($i).CopyFromScreen(0,0,0,0,$i.Size); $i.Save('smoke\\${name}.png')"`);
const address = () => toolbar.locator("#address").inputValue();
const waitAddress = async (re) => { for (let i = 0; i < 60; i++) { if (re.test(await address())) return; await sleep(500); } throw new Error(`address is ${await address()}, wanted ${re}`); };
await sleep(2000);
shot("start");
await page.locator("a", { hasText: "faith.tools" }).click();
await waitAddress(/faith\.tools/);
await sleep(6000);
shot("site");
await toolbar.locator("#address").fill("example.com");
await toolbar.locator("#address").press("Enter");
await waitAddress(/^https:\/\/example\.com\/$/);
await page.waitForLoadState();
// A page's message must not reach the program or end it.
await page.evaluate(() => window.chrome?.webview?.postMessage({ not: "text" }));
await page.evaluate(() => window.chrome?.webview?.postMessage("go:https://www.iana.org/"));
await page.evaluate(() => history.pushState({}, "", "/pushed"));
await waitAddress(/\/pushed$/);
assert.equal(exited, false, "a page message ended the browser");
await toolbar.locator("[data-do=back]").click();
await waitAddress(/^https:\/\/example\.com\/$/);
await toolbar.locator("[data-do=back]").click();
await waitAddress(/faith\.tools/);
await toolbar.locator("[data-do=home]").click();
await waitAddress(/^$/);
clearInterval(timer); // the main window "closes"
for (let i = 0; i < 30 && !exited; i++) await sleep(1000);
assert.ok(exited, "the browser stayed open after the main window went");
console.log("OK");
process.exit(0);
