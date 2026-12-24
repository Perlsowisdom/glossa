// Starts the real desktop app (Wails on WebView2) for the interface tests and connects to it over
// the Chrome DevTools Protocol. The app runs on a temporary copy of the scratch library, with its
// own WebView2 profile, so the user's library and settings are never touched. restart() quits the
// app and opens it again on the same copy; stop() closes the app and every process it started.
//
//   const app = await startApp({ build: true });
//   await app.page.keyboard.type("## Hello");
//   await app.stop();
//
// Nothing here waits without a limit: the app has GLOSSA_E2E_START_MS (60 s) to start, or the run
// stops with the app's output; each request to it is limited too. A run that was killed leaves its
// app, WebView2 processes and run folder behind; the next run closes and removes them first.

import { execFileSync, spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { chmodSync, cpSync, existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer as createHttpServer } from "node:http";
import { connect, createServer } from "node:net";
import { DatabaseSync } from "node:sqlite";
import { homedir, tmpdir } from "node:os";
import { delimiter, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright-core";
import { startFakeStyles } from "./fake-styles.mjs";
import { startFakeZotero } from "./fake-zotero.mjs";
import { startFakeAny } from "./fake-any.mjs";
import { startFakeReadwise } from "./fake-readwise.mjs";
import { startFakeCalibre } from "./fake-calibre.mjs";
import { startFakeBookFusion } from "./fake-bookfusion.mjs";
import { startFakeReleases } from "./fake-releases.mjs";
import { startFakeStore } from "./fake-store.mjs";

const here = dirname(fileURLToPath(import.meta.url));
export const repo = resolve(here, "..", "..");
export const shots = join(here, "shots");
// Holds fake claude and codex commands (canned output), put first on the app's PATH.
export const fakeCli = join(here, "fake-cli");
const pathKey = Object.keys(process.env).find((k) => k.toLowerCase() === "path") ?? "PATH";

// The library the tests copy: a scratch library with the test Bibles, never your own. Set GLOSSA_E2E_SOURCE
// to its folder; the default is Documents/Xegesis-scratch3 in your user profile.
const SOURCE = process.env.GLOSSA_E2E_SOURCE ?? process.env.XEGESIS_E2E_SOURCE ?? join(homedir(), "Documents", "Xegesis-scratch3");
// One folder per checkout: two worktrees running the tests at once must not build into, or run,
// each other's executable (a running app also locks it, so the other's build fails).
const WORK = join(tmpdir(), "glossa-e2e", createHash("sha1").update(repo.toLowerCase()).digest("hex").slice(0, 10));
export const EXE = join(WORK, "glossa-e2e.exe");
// The keychain service name the app files keys under while tested (secrets.ServiceEnv).
export const KEYRING_SERVICE = "glossa-e2e";
// How long the app may take to start before the run stops with an error.
const START_MS = Number(process.env.GLOSSA_E2E_START_MS ?? process.env.XEGESIS_E2E_START_MS ?? 60000);

function sh(cmd, args, cwd) {
  execFileSync(`${cmd} ${args.map((a) => (/[\s"]/.test(a) ? `"${a}"` : a)).join(" ")}`, { cwd, stdio: "inherit", shell: true });
}

// Wails's WebView2 loader clears the WEBVIEW2_* environment variables as it starts, so the
// debugging port could not be asked for. The test build (only) uses a copy of the loader package
// that reads them first, through a go.work file in the temporary folder. go.mod and the shipped
// app are unchanged.
function workspace() {
  const mod = "github.com/wailsapp/go-webview2";
  const info = JSON.parse(execFileSync("go", ["list", "-m", "-json", mod], { cwd: repo, encoding: "utf8" }));
  const copy = join(WORK, "go-webview2");
  rmSync(copy, { recursive: true, force: true });
  cpSync(info.Dir, copy, { recursive: true });
  const file = join(copy, "webviewloader", "env_create_options.go");
  const src = readFileSync(file, "utf8");
  const patched = src
    .replace("return o.additionalBrowserArguments", 'if e2eArgs == "" {\n\t\treturn o.additionalBrowserArguments\n\t}\n\treturn o.additionalBrowserArguments + " " + e2eArgs')
    .replace("wvep.userDataFolder = folder", 'wvep.userDataFolder = folder\n\t\tif e2eData != "" {\n\t\t\twvep.userDataFolder = e2eData\n\t\t}');
  if (!patched.includes("e2eArgs") || !patched.includes("e2eData")) throw new Error("The WebView2 loader has changed; update workspace() in e2e/app.mjs.");
  chmodSync(file, 0o644);
  writeFileSync(file, patched);
  writeFileSync(join(copy, "webviewloader", "e2e_env.go"), [
    "//go:build windows", "", "package webviewloader", "", 'import "os"', "",
    "// Read before the package's init clears them.",
    'var e2eArgs = os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS")',
    'var e2eData = os.Getenv("WEBVIEW2_USER_DATA_FOLDER")', "",
  ].join("\n"));
  const goVersion = /^go (\S+)/m.exec(readFileSync(join(repo, "go.mod"), "utf8"))[1];
  const work = join(WORK, "go.work");
  const slash = (p) => JSON.stringify(p);
  writeFileSync(work, `go ${goVersion}\n\nuse ${slash(repo)}\n\nreplace ${mod} ${info.Version} => ${slash(copy)}\n`);
  return work;
}

// build makes frontend/dist and the test executable that embeds it.
export function build() {
  mkdirSync(WORK, { recursive: true });
  sh("npm", ["run", "build"], join(repo, "frontend"));
  execFileSync("go", ["build", "-tags", "desktop,production", "-o", EXE, "./app"], {
    cwd: repo, stdio: "inherit", env: { ...process.env, GOWORK: workspace() },
  });
}

// within gives up on a promise after ms, so nothing the tests wait for can stall the run.
export function within(p, ms, what) {
  let timer;
  return Promise.race([
    Promise.resolve(p).finally(() => clearTimeout(timer)),
    new Promise((_, reject) => { timer = setTimeout(() => reject(new Error(`Timed out after ${ms} ms: ${what}`)), ms); }),
  ]);
}

// waitFor retries fn until it gives a value. Each try is limited too, so a request that never
// answers (a port another program holds, a half-started WebView2) cannot hang it.
async function waitFor(fn, ms, what) {
  const until = Date.now() + ms;
  let last;
  while (Date.now() < until) {
    try {
      const v = await within(fn(), Math.max(500, Math.min(5000, until - Date.now())), what);
      if (v) return v;
    } catch (e) {
      if (e.fatal) throw e;
      last = e;
    }
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error(`Timed out waiting for ${what}${last ? `: ${last.message}` : ""}`);
}

// freePort asks the system for a port nothing listens on.
function freePort() {
  return new Promise((ok, fail) => {
    const srv = createServer();
    srv.unref();
    srv.on("error", fail);
    srv.listen(0, "127.0.0.1", () => {
      const { port } = srv.address();
      srv.close(() => ok(port));
    });
  });
}

// startNetGate is a proxy that lets the app reach only the hosts named, for a run that downloads real, openly licensed
// texts (the student journey). Everything else is refused, and noted in refused.
async function startNetGate(hosts) {
  const refused = [];
  const open = new Set();
  const srv = createHttpServer((req, res) => { refused.push(req.url); res.writeHead(403).end(); });
  srv.on("connect", (req, socket, head) => {
    const [host, port] = req.url.split(":");
    socket.on("error", () => {});
    if (!hosts.includes(host) || port !== "443") { refused.push(host); socket.end("HTTP/1.1 403 Forbidden\r\n\r\n"); return; }
    const up = connect(443, host, () => { socket.write("HTTP/1.1 200 Connection Established\r\n\r\n"); up.write(head); up.pipe(socket); socket.pipe(up); });
    for (const s of [socket, up]) { open.add(s); s.on("close", () => { open.delete(s); socket.destroy(); up.destroy(); }); }
    up.on("error", () => socket.destroy());
  });
  await new Promise((ok, fail) => { srv.on("error", fail); srv.listen(0, "127.0.0.1", ok); });
  return { url: `http://127.0.0.1:${srv.address().port}`, refused, close: () => new Promise((ok) => { for (const s of open) s.destroy(); srv.close(ok); }) };
}

function killTree(pid) {
  if (!pid) return;
  try {
    if (process.platform === "win32") execFileSync("taskkill", ["/PID", String(pid), "/T", "/F"], { stdio: "ignore", timeout: 15000 });
    else process.kill(pid, "SIGKILL");
  } catch {
    // already gone
  }
}

// ps lists the processes whose path or command line mentions text (WebView2's processes name
// the profile folder they use), as [pid, name].
function ps(text) {
  const q = text.replaceAll("'", "''");
  try {
    const out = execFileSync("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command",
      `Get-CimInstance Win32_Process | Where-Object { ($_.CommandLine -and $_.CommandLine.Contains('${q}')) -or ($_.ExecutablePath -and $_.ExecutablePath.Contains('${q}')) } | ForEach-Object { "$($_.ProcessId) $($_.Name)" }`],
    { encoding: "utf8", timeout: 30000, stdio: ["ignore", "pipe", "ignore"] });
    return out.split(/\r?\n/).filter(Boolean).map((l) => {
      const [pid, ...name] = l.trim().split(" ");
      return [Number(pid), name.join(" ")];
    }).filter(([pid, name]) => pid !== process.pid && !/^(node|powershell)/i.test(name));
  } catch {
    return [];
  }
}

// showBehind brings the app's window back when someone has minimised it, without taking the keyboard from what they are
// doing: it is shown inactive and put under the other windows.
export function showBehind(pid) {
  const script = [
    "Add-Type -Namespace W -Name U -MemberDefinition '[DllImport(\"user32.dll\")] public static extern bool IsIconic(IntPtr h); [DllImport(\"user32.dll\")] public static extern bool ShowWindow(IntPtr h, int n); [DllImport(\"user32.dll\")] public static extern bool SetWindowPos(IntPtr h, IntPtr after, int x, int y, int w, int t, uint f);'",
    `$h = (Get-Process -Id ${pid}).MainWindowHandle`,
    "if ([W.U]::IsIconic($h)) { [void][W.U]::ShowWindow($h, 4); [void][W.U]::SetWindowPos($h, [IntPtr]1, 0, 0, 0, 0, 0x13) }",
  ].join("; ");
  // Encoded, so the quotes of the C# reach PowerShell as they are.
  execFileSync("powershell.exe", ["-NoProfile", "-NonInteractive", "-EncodedCommand", Buffer.from(script, "utf16le").toString("base64")], { stdio: "ignore", timeout: 20000 });
}

const pause = (ms) => new Promise((r) => setTimeout(r, ms));

// removeRun deletes a run folder, retrying while WebView2 lets go of its files. A folder still
// locked after that is left for the next run's sweep, with a warning, instead of failing this one.
async function removeRun(dir, ms = 10000) {
  const until = Date.now() + ms;
  for (;;) {
    try {
      rmSync(dir, { recursive: true, force: true, maxRetries: 2, retryDelay: 200 });
      return true;
    } catch (e) {
      if (Date.now() > until) {
        console.warn(`e2e: could not remove ${dir} yet (${e.code ?? e.message}); the next run removes it.`);
        return false;
      }
      await pause(400);
    }
  }
}

// sweep closes what an earlier, interrupted run left behind (its app and WebView2 processes)
// and removes its run folders.
async function sweep() {
  if (!existsSync(WORK)) return;
  for (const [pid] of [...ps(EXE), ...ps(join(WORK, "run-"))]) killTree(pid);
  for (const f of readdirSync(WORK)) if (f.startsWith("run-")) await removeRun(join(WORK, f), 3000);
}

// Updates are on unless the person says no (ADR 0016), and the notice of a newer version would sit
// over every test, so the copy starts with them answered "no". updates.e2e.mjs starts the app as a
// fresh install (no answer at all) and as an old install that said no, to test both. row is the
// update.settings value, or null for no row. This writes the copy, never the user's library.
const UPDATES_OFF = '{"enabled":false,"asked":true}';
function setUpdateSettings(db, row = UPDATES_OFF) {
  const d = new DatabaseSync(db);
  try {
    if (row === null) d.prepare("DELETE FROM settings WHERE key = 'update.settings'").run();
    else d.prepare("INSERT OR REPLACE INTO settings (key, value_json) VALUES ('update.settings', ?)").run(row);
  } finally {
    d.close();
  }
}

// forgetOldAny takes what the Go connections to Any, Readwise and Obsidian kept out of the library copy, so the first start does not
// carry it into the plugin and turn it on: a check that tests that move writes its own rows (any.e2e.mjs).
function forgetOldAny(db) {
  const d = new DatabaseSync(db);
  try {
    d.prepare("DELETE FROM settings WHERE key LIKE 'connect.any%' OR key LIKE 'connect.readwise%' OR key LIKE 'connect.obsidian%' OR key = 'plugin.device.migrations'").run();
    for (const t of ["readwise_highlights", "readwise_sources", "obsidian_links"]) {
      try { d.prepare(`DELETE FROM ${t}`).run(); } catch { /* a library that is not migrated yet has no such table */ }
    }
  } finally {
    d.close();
  }
}

// newDevice makes the copy start as a new device: the app gives it an ID of its own at start.
function newDevice(db) {
  const d = new DatabaseSync(db);
  try {
    d.prepare("DELETE FROM settings WHERE key = 'device_id'").run();
  } finally {
    d.close();
  }
}

// More than one app can run at once (the sync checks start two, each on its own library copy):
// pass sweep: false so starting the second does not close the first, keyring: a name of its own
// so their saved keys do not meet, and name: a label for its run folder. lite: true copies only
// library.db (not the Bible modules) and gives the copy a device of its own, as a second computer has.
// fresh: true copies nothing: the app starts as it does the first time, and makes its own empty library. net names the
// hosts the app may really reach (none by default).
export async function startApp({ build: doBuild = true, port, sweep: doSweep = true, keyring = KEYRING_SERVICE, name = "", lite = false, fresh = false, net = [] } = {}) {
  if (process.platform !== "win32") throw new Error("The interface tests drive WebView2 and run on Windows.");
  if (!fresh && !existsSync(join(SOURCE, "library.db"))) throw new Error(`No library to copy at ${SOURCE}`);
  if (doSweep) await sweep();
  if (doBuild || !existsSync(EXE)) build();
  mkdirSync(shots, { recursive: true });
  port ??= await freePort();

  const run = join(WORK, `run-${Date.now()}${name ? `-${name}` : ""}`);
  const lib = join(run, "library");
  if (fresh) {
    mkdirSync(lib, { recursive: true });
  } else if (lite) {
    mkdirSync(lib, { recursive: true });
    cpSync(join(SOURCE, "library.db"), join(lib, "library.db"));
    newDevice(join(lib, "library.db"));
  } else {
    cpSync(SOURCE, lib, { recursive: true });
  }
  if (!fresh) {
    setUpdateSettings(join(lib, "library.db"));
    forgetOldAny(join(lib, "library.db"));
  }
  const gate = net.length ? await startNetGate(net) : null;
  // The app talks to this fake Zotero, never to the real one on this computer or on zotero.org.
  const zotero = await startFakeZotero();
  // ... and this fake Any, never the Any app on port 31310 or 31009. The Any plugin reaches only those usual ports
  // or an address typed in its card: a check types the fake's address, and every reset sets the plugin's usual
  // addresses to none (restoreSettings), so a real Any on this computer is never asked.
  const anyApp = await startFakeAny();
  // ... and this fake Readwise, never readwise.io: the host sends the Readwise plugin's one declared host here.
  const readwise = await startFakeReadwise();
  // ... and this fake Calibre content server, never the Calibre on this computer (port 8080): a check types its address in the
  // Calibre plugin's card before turning it on. Books the plugin adds are copied into a folder of this run, not into Documents.
  const calibre = await startFakeCalibre();
  const calibreBooks = join(run, "calibre-books");
  const booksDir = join(run, "Glossa Library");
  mkdirSync(calibreBooks, { recursive: true });
  // ... and this fake BookFusion, never bookfusion.com: the host sends the BookFusion plugin's one declared host here.
  const bookfusion = await startFakeBookFusion();
  // Downloaded citation styles come from this fake, never from GitHub.
  const styles = await startFakeStyles();
  // Updates come from this fake GitHub, never from the real one.
  const releases = await startFakeReleases();
  // The plugin store's list and downloads come from this fake, never from GitHub: one plugin, the example the
  // assistant's authoring guide ships.
  const store = await startFakeStore([join(repo, "internal", "assistant", "authoring", "example-tool")]);
  const opened = join(run, "opened.txt");
  const profile = join(run, "webview");
  mkdirSync(profile, { recursive: true });

  // launch starts the app on the run folder's library and connects to it. Each launch uses the same
  // library and WebView2 profile, so a restart shows what a person who quits and reopens sees.
  let log = "";
  const seen = [];
  // noKey makes the app behave as a build without its update key (GLOSSA_UPDATE_NO_KEY; see restart).
  let noKey = false;
  const remember = (m) => { seen.push(m.slice(0, 300)); if (seen.length > 50) seen.shift(); };
  const launch = async (port) => {
    const child = spawn(EXE, [], {
      cwd: run,
      env: {
        ...process.env,
        // Fake claude and codex commands go first on PATH, so the real ones are never run.
        [pathKey]: `${fakeCli}${delimiter}${process.env[pathKey] ?? ""}`,
        GLOSSA_LIBRARY: join(lib, "library.db"),
        WEBVIEW2_USER_DATA_FOLDER: profile,
        // Keys the tests save go to their own keychain entries, never the person's.
        GLOSSA_KEYRING_SERVICE: keyring,
        GLOSSA_PLUGIN_HOSTS: `www.bookfusion.com=${bookfusion.host},readwise.io=${new URL(readwise.url).host},api.zotero.org=${new URL(zotero.webUrl).host},localhost:23119=${new URL(zotero.localUrl).host}`,
        GLOSSA_PLUGIN_BOOKS_INTO: calibreBooks,
        // Books added from a file are copied here, never into the person's own Documents.
        GLOSSA_BOOKS_DIR: booksDir,
        GLOSSA_CSL_LIST_URL: styles.listUrl,
        GLOSSA_CSL_RAW_URL: styles.rawUrl,
        GLOSSA_UPDATE_ENDPOINT: releases.endpointUrl,
        GLOSSA_UPDATE_RELEASES_URL: releases.releasesUrl,
        GLOSSA_STORE_INDEX_URL: store.indexUrl,
        ...(noKey ? { GLOSSA_UPDATE_NO_KEY: "1" } : {}),
        // "Open as GitHub issue" and "Open the log folder" write what they would open to this file instead
        // of starting a browser or a file manager (app/problems.go).
        GLOSSA_BROWSER_LOG: opened,
        // A net the app should never reach (GitHub, anything else) goes to a proxy that is not there, so
        // a check that forgot its fake fails at once instead of going out. This computer's own fakes are exempt.
        HTTPS_PROXY: gate?.url ?? "http://127.0.0.1:9", HTTP_PROXY: "http://127.0.0.1:9", NO_PROXY: "127.0.0.1,localhost",
        // The occlusion and background flags keep the page painting and its timers running when another
        // window covers the app or the screen dims: a hidden page never finishes document.fonts.ready,
        // and every screenshot then waits "for fonts to load" until it times out.
        WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS: `--remote-debugging-port=${port} --remote-allow-origins=* --disable-features=CalculateNativeWinOcclusion --disable-backgrounding-occluded-windows --disable-renderer-backgrounding --disable-background-timer-throttling`,
      },
      stdio: ["ignore", "pipe", "pipe"],
      windowsHide: false,
    });
    const s = { child, exited: false, browser: null, page: null };
    child.stdout.on("data", (d) => (log += d));
    child.stderr.on("data", (d) => (log += d));
    child.on("exit", () => (s.exited = true));
    cur = s;
    const started = Date.now();
    const left = () => Math.max(1000, START_MS - (Date.now() - started));
    await waitFor(async () => {
      if (s.exited) throw Object.assign(new Error("the app quit"), { fatal: true });
      const r = await fetch(`http://127.0.0.1:${port}/json/version`, { signal: AbortSignal.timeout(2000) });
      return r.ok;
    }, left(), `the debugging port ${port}`);
    s.browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`, { timeout: left() });
    s.page = await waitFor(() => s.browser.contexts().flatMap((c) => c.pages()).find((p) => p.url().startsWith("http")), left(), "the app page");
    s.page.setDefaultTimeout(30000);
    // What the page says on the way (console errors, uncaught exceptions), for the state dump of a failed check.
    s.page.on("console", (m) => { if (m.type() === "error" || m.type() === "warning") remember(`console.${m.type()}: ${m.text()}`); });
    s.page.on("pageerror", (e) => remember(`pageerror: ${e.message}`));
    // Count the page as focused and visible whatever is in front of it.
    s.cdp = await s.page.context().newCDPSession(s.page);
    await s.cdp.send("Emulation.setFocusEmulationEnabled", { enabled: true }).catch(() => {});
    // The checks were written for a 1480 x 950 page. Pin that size, so a smaller screen (a laptop
    // at 125 % scaling gives about 1230 x 650) does not push toolbar buttons into "More" and fail
    // checks that have nothing to do with screen size. GLOSSA_E2E_SIZE=native keeps the window's
    // own size; WxH sets another.
    const size = process.env.GLOSSA_E2E_SIZE ?? process.env.XEGESIS_E2E_SIZE ?? "1480x950";
    if (size !== "native") {
      const [width, height] = size.split("x").map(Number);
      await s.cdp.send("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
    }
    await s.page.waitForFunction(() => !!(window.go && window.go.main && window.go.main.App), null, { timeout: left() });
    await s.page.waitForSelector("#app, body", { timeout: left() });
    return s;
  };
  // quit asks the app to quit, then closes whatever of it is left, its WebView2 processes too.
  const quit = async (s) => {
    if (!s) return;
    try {
      if (s.page) {
        // Quit in a moment, so the call returns before the page goes.
        await within(s.page.evaluate(() => { setTimeout(() => window.runtime?.Quit?.(), 0); }), 3000, "asking the app to quit").catch(() => {});
        await waitFor(() => s.exited, 5000, "the app to quit").catch(() => {});
      }
    } finally {
      await within(s.browser?.close(), 5000, "closing the connection").catch(() => {});
      killTree(s.child.pid);
      for (const [pid] of ps(run)) killTree(pid);
      await pause(500);
    }
  };
  let cur = null;
  const start = async (port) => {
    try {
      return await launch(port);
    } catch (e) {
      await quit(cur);
      await removeRun(run);
      throw new Error(`The app did not start within ${Math.round(START_MS / 1000)} s: ${e.message}\nApp output:\n${log.slice(-2000) || "(none)"}`);
    }
  };

  await start(port);
  const app = {
    page: cur.page,
    browser: cur.browser,
    library: lib,
    refused: () => gate?.refused ?? [],
    zotero,
    any: anyApp,
    readwise,
    calibre,
    bookfusion,
    styles,
    releases,
    store,
    log: () => log,
    // opened lists what the app was asked to open ("url <address>" or "folder <path>") since the last clearOpened.
    opened: () => (existsSync(opened) ? readFileSync(opened, "utf8").split("\n").map((l) => l.trim()).filter(Boolean) : []),
    clearOpened: () => rmSync(opened, { force: true }),
    forget: () => { seen.length = 0; },
    // showBehind undoes a minimised window, which cannot be resized or captured.
    showBehind: () => showBehind(cur.child.pid),
    // resize pins the page to w x h (the harness default is 1480 x 950).
    resize: (w, h) => cur.cdp.send("Emulation.setDeviceMetricsOverride", { width: w, height: h, deviceScaleFactor: 1, mobile: false }),
    // The settings that checks change through commands, as the run found them (see rememberSettings).
    baseline: null,
    // rememberSettings notes the settings the checks may change, so restoreSettings can put them back.
    async rememberSettings() {
      const get = (id, p = {}) => app.run(id, p).catch(() => null);
      app.baseline = {
        update: await get("update.settings.get"), ccel: await get("ccel.settings"), gutenberg: await get("gutenberg.settings"),
        assistant: await get("assistant.config.get"), sources: await get("bible.sources"),
        cite: await get("cite.style"), citeOnline: await get("cite.styles.online"),
      };
    },
    // restoreSettings puts them back where a check left them different. A restart, or a command that fails, never stops it.
    async restoreSettings() {
      const b = app.baseline;
      if (!b) return;
      const same = (a, c) => JSON.stringify(a) === JSON.stringify(c);
      const put = async (id, p) => { await app.run(id, p).catch((e) => remember(`restore ${id}: ${e.message}`)); };
      const u = await app.run("update.settings.get").catch(() => null);
      if (b.update && u && (u.enabled !== b.update.enabled || u.channel !== b.update.channel)) await put("update.settings.set", { enabled: b.update.enabled, channel: b.update.channel });
      app.releases.reset();
      const c = await app.run("ccel.settings").catch(() => null);
      if (b.ccel && c && c.enabled !== b.ccel.enabled) await put("ccel.settings", { enable: b.ccel.enabled });
      const g = await app.run("gutenberg.settings").catch(() => null);
      if (b.gutenberg && g && g.enabled !== b.gutenberg.enabled) await put("gutenberg.settings", { enable: b.gutenberg.enabled });
      const a = await app.run("assistant.config.get").catch(() => null);
      if (b.assistant && a && !same(a.provider, b.assistant.provider)) await put("assistant.config.set", { provider: b.assistant.provider });
      const s = await app.run("bible.sources").catch(() => null);
      if (b.sources && s && s.enabled !== b.sources.enabled) await put("bible.sources", { enable: b.sources.enabled });
      // The fake Zotero answers again (the Zotero plugin reaches it).
      app.zotero.mode = "ok";
      app.any.reset();
      app.readwise.reset();
      app.calibre.reset();
      app.bookfusion.reset();
      // BookFusion is a plugin too: put it back as it ships (off, signed out, no links).
      await app.run("plugin.remove", { id: "bookfusion", keep_links: false }).catch(() => {});
      await app.run("plugin.add_back", { id: "bookfusion" }).catch((e) => remember(`restore BookFusion: ${e.message}`));
      // Readwise is a plugin too: put it back as it ships (off, no token, no links).
      await app.run("plugin.remove", { id: "readwise", keep_links: false }).catch(() => {});
      await app.run("plugin.add_back", { id: "readwise" }).catch((e) => remember(`restore Readwise: ${e.message}`));
      // Calibre is a plugin too: put it back as it ships (off, no address, no links).
      await app.run("plugin.remove", { id: "calibre", keep_links: false }).catch(() => {});
      await app.run("plugin.add_back", { id: "calibre" }).catch((e) => remember(`restore Calibre: ${e.message}`));
      // Zotero is a plugin: put it back as it ships (off, no key, no kept copies are touched).
      await app.run("plugin.remove", { id: "zotero", keep_links: false }).catch(() => {});
      await app.run("plugin.add_back", { id: "zotero" }).catch((e) => remember(`restore Zotero: ${e.message}`));
      // Any is a plugin: put it back as it ships (off, no pairing, no address, no links), looking at no usual address.
      await app.run("plugin.remove", { id: "any", keep_links: false }).catch(() => {});
      await app.run("plugin.add_back", { id: "any" }).catch((e) => remember(`restore Any: ${e.message}`));
      await app.run("plugin.set_setting", { id: "any", key: "candidates", value: [] }).catch((e) => remember(`restore Any: ${e.message}`));
      // Citations: the default style and the switch for downloading styles, as found.
      const cs = await app.run("cite.style").catch(() => null);
      if (b.cite && cs && cs.default !== b.cite.default) await put("cite.set_style", { style: b.cite.default });
      const co = await app.run("cite.styles.online").catch(() => null);
      if (b.citeOnline && co && co.enabled !== b.citeOnline.enabled) await put(b.citeOnline.enabled ? "cite.styles.enable" : "cite.styles.disable", {});
    },
    // run calls a command the way the interface does.
    run: (id, params = {}) => within(app.page.evaluate(async ([id, p]) => JSON.parse((await window.go.main.App.Run(id, JSON.stringify(p))) || "null"), [id, params]), 30000, `the command ${id}`),
    // shot saves a screenshot straight through DevTools. Playwright's own screenshot first waits for
    // document.fonts.ready, which in this app can stay pending for a long time (8 s and more on some runs,
    // see the unfinished faces noted below) and made every screenshot wait or time out; the DevTools
    // capture draws what is on screen and does not wait. Playwright's is the fallback.
    async shot(name) {
      const path = join(shots, name);
      try {
        // The capture never answers while the window is minimised: bring it back, behind the others, and try once more.
        const take = (ms) => within(cur.cdp.send("Page.captureScreenshot", { format: "png" }), ms, "a screenshot through DevTools");
        const { data } = await take(4000).catch(() => { showBehind(cur.child.pid); return take(10000); });
        writeFileSync(path, Buffer.from(data, "base64"));
      } catch (e) {
        remember(`screenshot ${name}: DevTools capture failed (${String(e.message).split("\n")[0]}); using Playwright`);
        await app.page.screenshot({ path, timeout: 15000, animations: "disabled", caret: "hide" });
      }
    },
    // dump says what the page is in, as a few lines for a failed check: the view, visibility, open
    // dialogs and popovers, and what the console reported.
    async dump() {
      const state = await within(app.page.evaluate(() => {
        const vis = (e) => e.offsetParent !== null || getComputedStyle(e).position === "fixed";
        const text = (e) => (e.getAttribute("aria-label") || e.className || e.tagName).toString().slice(0, 60);
        return {
          hash: location.hash, visibility: document.visibilityState, focused: document.hasFocus(), fonts: document.fonts.status,
          dialogs: [...document.querySelectorAll("[role=dialog], dialog[open]")].filter(vis).map(text),
          popovers: [...document.querySelectorAll(".popover, [role=menu], [role=listbox]")].filter(vis).map(text),
          rightbar: !!document.querySelector("#rightbar") && vis(document.querySelector("#rightbar")),
          panes: document.querySelectorAll(".grid-pane").length, tabs: document.querySelectorAll(".grid-tab").length,
          busy: [...document.querySelectorAll("[aria-busy=true], .spinner, .loading")].filter(vis).length,
        };
      }), 3000, "the state dump").catch((e) => ({ unreachable: String(e.message) }));
      return `state ${JSON.stringify(state)}${seen.length ? `\n      console: ${seen.slice(-6).join(" | ")}` : ""}`;
    },
    // restart quits the app and opens it again on the same library copy; app.page is then the
    // new window's page. updates: null starts it as a fresh install (no update answer at all), a string
    // is the update.settings row an older version left (see setUpdateSettings). noKey: true starts it as a
    // build without its update key, false as the build it is; left out, it stays as it was.
    async restart({ updates, noKey: nk, between } = {}) {
      await quit(cur);
      await between?.(); // runs while the app is closed, for a check that prepares files it reads at start
      if (nk !== undefined) noKey = nk;
      if (updates !== undefined) setUpdateSettings(join(lib, "library.db"), updates);
      await start(await freePort());
      app.page = cur.page;
      app.browser = cur.browser;
    },
    async stop() {
      try {
        await quit(cur);
      } finally {
        await zotero.close().catch(() => {});
        await anyApp.close().catch(() => {});
        await readwise.close().catch(() => {});
        await calibre.close().catch(() => {});
        await bookfusion.close().catch(() => {});
        await styles.close().catch(() => {});
        await releases.close().catch(() => {});
        await store.close().catch(() => {});
        await gate?.close();
        await removeRun(run);
      }
    },
  };
  return app;
}
