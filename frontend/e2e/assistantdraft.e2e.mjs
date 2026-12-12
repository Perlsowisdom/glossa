// T53a, the assistant writes a plugin, in the real app against a fake OpenAI-compatible model this file starts on
// 127.0.0.1 (a local model in Settings → Assistant, so no key is saved and nothing reaches the internet). The fake
// asks the check tool to look at a small plugin, then writes it as a ```plugin block. The card shows the plugin, what
// it asks for and what the check found; Install draft opens the same install screen as Install from file, with
// "Not reviewed" and the permission list, and approving installs the plugin turned off. Nothing is installed before.
// Screenshots (t53a-*.png) at 1536 x 816.

import { readFileSync, readdirSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { repo } from "./app.mjs";

const EXAMPLE = join(repo, "internal", "assistant", "authoring", "example-tool");
const files = ["plugin.json", "main.js"].map((path) => ({ path, content: readFileSync(join(EXAMPLE, path), "utf8") }));
const ID = "word-count";
const fake = { server: null, url: "", reqs: [] };

const pause = (ms) => new Promise((r) => setTimeout(r, ms));
const installedIds = async (app) => (await app.run("plugin.list")).installed.map((p) => p.id).sort();
const stagedFolders = () => readdirSync(tmpdir()).filter((n) => n.startsWith("glossa-draft-"));

// reply: a tool call first (the check), then the plugin as a fenced block that uses the tool's result.
function reply(body) {
  const last = body.messages.at(-1) ?? {};
  if (last.role === "tool") {
    const block = files.map((f) => `=== ${f.path} ===\n${f.content.trimEnd()}`).join("\n");
    return { text: ["It checks out. Here is the plugin:\n\n", "```plugin\n", block + "\n", "```\n"] };
  }
  return { calls: [["check_plugin_draft", JSON.stringify({ files })]] };
}

async function handle(req, res) {
  if (req.method === "GET" && req.url === "/v1/models") {
    res.writeHead(200, { "Content-Type": "application/json" });
    return res.end(JSON.stringify({ data: [{ id: "fake-tools" }] }));
  }
  if (req.method !== "POST" || req.url !== "/v1/chat/completions") {
    res.writeHead(404);
    return res.end();
  }
  let raw = "";
  for await (const c of req) raw += c;
  const body = JSON.parse(raw);
  fake.reqs.push(body);
  const r = reply(body);
  res.writeHead(200, { "Content-Type": "text/event-stream" });
  const send = (v) => res.write(`data: ${JSON.stringify(v)}\n\n`);
  for (const t of r.text ?? []) {
    send({ choices: [{ delta: { content: t } }] });
    await pause(40);
  }
  (r.calls ?? []).forEach(([name, args], i) => send({ choices: [{ delta: { tool_calls: [{ index: i, id: `call_${fake.reqs.length}_${i}`, type: "function", function: { name, arguments: args } }] } }] }));
  res.end("data: [DONE]\n\n");
}

async function startFake() {
  fake.server = createServer((req, res) => void handle(req, res).catch(() => res.destroy()));
  await new Promise((ok) => fake.server.listen(0, "127.0.0.1", ok));
  fake.url = `http://127.0.0.1:${fake.server.address().port}/v1`;
}

async function stopFake() {
  if (!fake.server) return;
  fake.server.closeAllConnections?.();
  await new Promise((ok) => fake.server.close(() => ok()));
  fake.server = null;
}

async function shot1536(t, name) {
  await t.app.resize(1536, 816);
  await t.page.emulateMedia({ colorScheme: "light" });
  await t.settled();
  await t.app.shot(name);
  t.shotTaken = true;
  await t.app.resize(1480, 950);
  await t.page.emulateMedia({ colorScheme: null });
}

export default [
  {
    row: "Assistant: a plugin it wrote shows as a draft card; Install draft opens the install screen (Not reviewed, what it asks for) and approving installs it turned off",
    shot: "t53a-draft-card-1536x816.png",
    timeout: 180000,
    async run(t) {
      const { app, page } = t;
      await t.reset();
      await startFake();
      try {
        // Start with no plugin installed. A removal that fails is reported here, by name, not later as a wrong count.
        for (const p of (await app.run("plugin.list")).installed) {
          await app.run("plugin.remove", { id: p.id, keep_links: false }).catch((e) => { throw new Error(`could not remove ${p.id} before the check: ${e.message}`); });
        }
        const before = await installedIds(app);
        t.assert.deepEqual(before, [], "the check starts with nothing installed");
        // The rule: the draft is not installed, enabled or runnable, and nothing else changed, until Install is approved.
        const notInstalled = async (why) => {
          t.assert.deepEqual(await installedIds(app), before, why);
          t.assert.ok(!(await app.run("plugin.list")).installed.some((p) => p.id === ID || p.enabled), `${why}: the draft or a plugin that is on was found`);
        };
        await app.run("assistant.config.set", { provider: "local", base_url: fake.url, model: "fake-tools", confirm: true });
        if (!(await page.locator("#rightbar").isVisible().catch(() => false))) await page.keyboard.press("Control+Period");
        await page.locator("#rightbar [role=tab]", { hasText: "AI chat" }).click();
        const input = page.locator("#rightbar .chat-input");
        await input.waitFor({ timeout: 10000 });
        await input.click();
        await page.keyboard.type("Write me a plugin that counts the words in a note", { delay: 5 });
        await page.keyboard.press("Enter");
        await page.waitForFunction(() => [...document.querySelectorAll("#rightbar .chat-a")].at(-1)?.dataset.state === "done", null, { timeout: 30000 });

        // The check ran as a tool line, and the reply became a card with the plugin's words, not code.
        const card = page.locator("#rightbar .draft-card.plugin-draft");
        await card.waitFor();
        await card.getByText("The check found no problems.").waitFor({ timeout: 10000 });
        const text = await card.innerText();
        for (const want of ["plugin draft", "Word count", "Read your notes, sermons, documents and book highlights", "Install draft", "Save as…", "Copy"]) {
          t.assert.ok(text.toLowerCase().includes(want.toLowerCase()), `missing "${want}" in ${text}`);
        }
        t.assert.ok(await page.locator("#rightbar .tool-line").first().innerText().then((s) => s.includes("Checked Word count: no problems")), "the check shows as a tool line");
        await notInstalled("nothing is installed before the person presses Install draft");
        await shot1536(t, "t53a-draft-card-1536x816.png");

        // Install draft is Install from file: the install screen says Not reviewed and what it asks for.
        await card.getByRole("button", { name: "Install draft" }).click();
        const dlg = page.locator("dialog.plugin-install");
        await dlg.waitFor();
        const screen = await dlg.innerText();
        t.assert.ok(screen.includes("Install Word count?") && screen.includes("Not reviewed") && screen.includes("Read your notes, sermons, documents and book highlights"), screen);
        await notInstalled("still nothing installed on the install screen");
        await shot1536(t, "t53a-draft-install-1536x816.png");

        // Cancelling installs nothing and leaves no staged folder; approving installs it turned off.
        await dlg.getByRole("button", { name: "Cancel" }).click();
        await notInstalled("cancelling installed something");
        await card.getByRole("button", { name: "Install draft" }).click();
        await dlg.waitFor();
        await dlg.getByRole("button", { name: "Install", exact: true }).click();
        await card.getByText("is installed and turned off").waitFor({ timeout: 15000 });
        const list = (await app.run("plugin.list")).installed;
        t.assert.equal(list.length, 1);
        t.assert.ok(list[0].id === ID && list[0].enabled === false && list[0].not_reviewed === true, JSON.stringify(list[0]));
        t.assert.deepEqual(stagedFolders(), [], "a staged draft folder was left behind");
      } finally {
        await app.run("plugin.remove", { id: ID, keep_links: false }).catch(() => {});
        await app.run("assistant.config.set", { provider: "off" }).catch(() => {});
        await stopFake();
      }
    },
  },
];
