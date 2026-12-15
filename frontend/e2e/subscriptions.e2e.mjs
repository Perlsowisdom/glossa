// T102 (for T96): "Your subscriptions" on the Settings → Model page, in the real app, against the fake claude and codex in
// fake-cli (never the real tools: they stand first on the app's PATH). Claude starts signed out, Sign in runs the fake's login
// and shows "Signed in as" its fake account, Sign out puts it back. With the fake codex out of the way, ChatGPT says Codex
// isn't installed and offers the install link. The fakes keep "signed in" in a file in the temp folder (fake-cli/auth-state.mjs),
// so nothing real is signed in or out. Screenshot t102-subscriptions-1536x816.png.

import { existsSync, renameSync, rmSync } from "node:fs";
import { join } from "node:path";
import { fakeCli } from "./app.mjs";
import { FAKE_ACCOUNT, authStateFile } from "./fake-cli/auth-state.mjs";

const CODEX = join(fakeCli, "codex.cmd");
const CODEX_AWAY = join(fakeCli, "codex.cmd.away");

export default [
  {
    row: "Model: Your subscriptions shows Claude signed out, Sign in, Signed in as the account, Sign out; and Codex isn't installed with its install link",
    shot: "t102-subscriptions-1536x816.png",
    timeout: 180000,
    async run(t) {
      const { page, app } = t;
      // A copy of the fake codex left away by a run that was stopped comes back first.
      if (existsSync(CODEX_AWAY) && !existsSync(CODEX)) renameSync(CODEX_AWAY, CODEX);
      rmSync(authStateFile("claude-code"), { force: true });
      rmSync(authStateFile("codex"), { force: true });
      await t.reset();
      await page.evaluate(() => { location.hash = "#settings/model"; });
      const subs = page.locator(".subscriptions");
      await subs.waitFor({ timeout: 15000 });
      const panel = subs.locator(".subscription-panel");
      const who = panel.locator(".subscription-who");
      try {
        // Claude: signed out, then signed in as the fake's account, then signed out again.
        await subs.locator("[data-sub=claude-code]").click();
        await page.locator(".subscription-panel[data-state=out]").waitFor({ timeout: 15000 });
        t.assert.equal((await who.innerText()).trim(), "Signed out");
        t.assert.ok((await panel.innerText()).includes("Opens your browser"), "the Sign in note");
        await panel.getByRole("button", { name: "Sign in", exact: true }).click();
        await page.locator(".subscription-panel[data-state=in]").waitFor({ timeout: 20000 });
        const text = (await who.innerText()).trim();
        t.assert.ok(text.startsWith(`Signed in as ${FAKE_ACCOUNT}`), text);
        t.assert.equal(await panel.getByRole("button", { name: "Sign in", exact: true }).count(), 0, "no Sign in while signed in");
        await t.settled();
        await t.shot();
        // A reload of the status (Refresh) says the same.
        await panel.getByText("Refresh", { exact: true }).click();
        await page.locator(".subscription-panel[data-state=in]").waitFor({ timeout: 15000 });
        await panel.getByRole("button", { name: "Sign out", exact: true }).click();
        await page.locator(".subscription-panel[data-state=out]").waitFor({ timeout: 15000 });
        t.assert.equal((await who.innerText()).trim(), "Signed out");
        t.assert.ok(!existsSync(authStateFile("claude-code")), "the fake was signed out");

        // ChatGPT through Codex: the fake is out of the way, so it is not installed.
        renameSync(CODEX, CODEX_AWAY);
        await subs.locator("[data-sub=codex]").click();
        await page.locator(".subscription-panel[data-state=missing]").waitFor({ timeout: 15000 });
        t.assert.equal((await who.innerText()).trim(), "Codex isn't installed");
        const link = panel.getByRole("link", { name: "Install Codex" });
        await link.waitFor();
        t.assert.ok(((await link.getAttribute("href")) ?? "").startsWith("https://"), "the install link goes somewhere");
        t.assert.equal(await panel.getByRole("button", { name: /Sign in|Sign out/ }).count(), 0, "no sign-in for a tool that is missing");

        // Back in place, Refresh finds it, signed out.
        renameSync(CODEX_AWAY, CODEX);
        await panel.getByText("Refresh", { exact: true }).click();
        await page.locator(".subscription-panel[data-state=out]").waitFor({ timeout: 15000 });
        t.assert.equal((await who.innerText()).trim(), "Signed out");
      } finally {
        if (existsSync(CODEX_AWAY) && !existsSync(CODEX)) renameSync(CODEX_AWAY, CODEX);
        rmSync(authStateFile("claude-code"), { force: true });
        rmSync(authStateFile("codex"), { force: true });
        await app.restoreSettings();
      }
    },
  },
];
