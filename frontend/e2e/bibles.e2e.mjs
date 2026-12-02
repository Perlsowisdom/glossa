// T38a item 1: a SWORD module .zip installs from the Bibles page's "Install from file" tab, a
// locked module in the same zip is refused, and the installed Bible opens at a passage.

import { execFileSync } from "node:child_process";
import { dirname, join, resolve } from "node:path";

// What one T47 check hands the next (each check gets its own helper object).
const shared = {};

export default [
  {
    row: "Install a SWORD module .zip from the Bibles page, refuse its locked twin, then read a passage in it",
    shot: "bb-01-sword-install.png",
    async run(t) {
      const { page } = t;
      const zip = join(dirname(t.app.library), "sword-e2e.zip");
      execFileSync("go", ["run", "./internal/bible/sword/swordtest/gen", zip], { cwd: resolve(import.meta.dirname, "../.."), stdio: "pipe", timeout: 120000 });

      await page.evaluate(() => { location.hash = "#bibles"; });
      await page.getByRole("button", { name: "Install from file" }).click();
      const hint = await page.locator("form.card .hint").first().textContent();
      t.assert.match(hint, /SWORD/, "the dialog says SWORD zips are accepted");
      await page.locator("#install-path").fill(zip);
      await page.getByRole("button", { name: "Install", exact: true }).click();
      await page.locator(".msg.ok", { hasText: "Installed" }).waitFor({ timeout: 30000 });
      await page.getByText("Not installed", { exact: false }).first().waitFor({ timeout: 5000 }).catch(() => {});
      await page.locator("form.card summary", { hasText: "warning" }).click();
      t.assert.match(await page.locator("form.card details[open] li").first().textContent(), /locked/);
      await t.shot();

      const mods = await t.app.run("bible.modules", { kind: "all" });
      const m = mods.find((x) => x.id === "sworde2e");
      t.assert.ok(m, `installed modules: ${mods.map((x) => x.id)}`);
      t.assert.equal(m.licence.type, "personal_purchase", "a copyrighted module is a personal copy");
      t.assert.ok(!mods.some((x) => x.id === "lockede2e"), "the locked module is not installed");

      await page.evaluate(() => { location.hash = "#passage/John.3"; });
      await page.locator(".grid-tab-ver:visible").first().click();
      await page.locator(`.popover .bible-add[data-m="sworde2e"]`).click();
      await page.keyboard.press("Escape");
      const vt = page.locator(`.doc-bible .vt[data-tb="43003016"][data-module="sworde2e"]:visible`).first();
      await vt.waitFor({ timeout: 10000 });
      t.assert.match(await vt.textContent(), /gave his one and only Son/);
      await t.shot("bb-02-sword-passage.png");
      // Leave the library as found: the other checks read the Bibles they started with.
      await page.locator(".grid-tab-ver:visible").first().click();
      await page.locator(`.popover .bible-add[data-m="sworde2e"]`).click();
      await page.keyboard.press("Escape");
      await t.app.run("bible.remove", { module: "sworde2e" });
    },
  },

  // T47: the version is chosen from the Bible's tab.
  {
    row: "T47: a Bible tab has its own version button, the top bar has none, and it opens the list under the tab",
    shot: "t47-01-tab-version-1536x816.png",
    async run(t) {
      const { page } = t;
      await t.reset();
      await page.evaluate(() => { location.hash = "#passage/John.3"; });
      const study = page.locator(".topbar button", { hasText: /^Study$/ }).first();
      if ((await study.getAttribute("aria-pressed")) !== "true") await study.click();
      const ver = page.locator(".grid-tab.on .grid-tab-ver:visible").first();
      await ver.waitFor({ timeout: 15000 });
      t.assert.equal(await page.locator(".bibles-btn").count(), 0, "no Bibles button in the top bar");
      t.assert.equal(await page.locator(".grid-tools .grid-tab-ver").count(), 0, "the top bar holds no version button beside the tabs");
      t.assert.equal(await page.locator(".grid-tab button button").count(), 0, "no button inside a button");
      t.assert.equal(await ver.getAttribute("aria-haspopup"), "dialog");
      t.assert.equal(await ver.getAttribute("aria-expanded"), "false");
      t.assert.match(await ver.getAttribute("aria-label"), /^Change Bible \(.+\)$/);
      const abbr = (await ver.locator(".grid-tab-ver-text").textContent()).trim();
      const tabBtn = page.locator(".grid-tab.on .grid-tab-btn").first();
      t.assert.match(await tabBtn.getAttribute("aria-label"), new RegExp(`^${abbr} · John 3`), "the tab still reads as one label");
      t.assert.match(await tabBtn.getAttribute("title"), /Alt\+↓/, "the tab's hint names the key");
      await t.app.resize(1536, 816);
      await t.settled();
      await ver.click();
      const pop = page.locator(".popover");
      await pop.waitFor({ timeout: 5000 });
      t.assert.equal(await ver.getAttribute("aria-expanded"), "true");
      t.assert.ok((await pop.locator(".bible-row").count()) >= 2, "installed Bibles are listed");
      const v = await ver.boundingBox();
      const b = await pop.boundingBox();
      t.assert.ok(b.y >= v.y + v.height - 1 && b.y < v.y + v.height + 20, `under the tab: ${b.y} vs ${v.y + v.height}`);
      t.assert.ok(Math.abs(b.x - v.x) < 40, `at the tab: ${b.x} vs ${v.x}`);
      t.assert.match(await pop.locator(".hint").first().textContent(), /＋/, "the hint explains the ＋");
      await t.shot();
      await ver.click(); // the same control closes it again
      await pop.waitFor({ state: "detached", timeout: 5000 });
      await t.app.resize(1480, 950);
    },
  },
  {
    row: "T47: one click on a Bible in the list swaps the version, and the text and the tab label change",
    shot: "t47-02-swapped.png",
    async run(t) {
      const { page } = t;
      const ver = page.locator(".grid-tab.on .grid-tab-ver:visible").first();
      await ver.click();
      const cur = page.locator(".popover .bible-pick[aria-current=true]");
      t.assert.equal(await cur.count(), 1, "one Bible is shown");
      const from = await cur.getAttribute("data-m");
      const other = page.locator(".popover .bible-pick:not([aria-current])").first();
      const to = await other.getAttribute("data-m");
      const toAbbr = (await other.locator(".bible-abbr").textContent()).trim();
      await other.click();
      await page.locator(".popover").waitFor({ state: "detached", timeout: 5000 });
      await page.locator(`.doc-bible .vt[data-module="${to}"]:visible`).first().waitFor({ timeout: 10000 });
      t.assert.equal(await page.locator(`.doc-bible .vt[data-module="${from}"]:visible`).count(), 0, "the first Bible is gone, not added beside");
      await page.waitForFunction((a) => document.querySelector(".grid-tab.on .grid-tab-ver-text")?.textContent === a, toAbbr, { timeout: 5000 });
      t.assert.match(await page.locator(".grid-tab.on .grid-tab-btn").first().getAttribute("aria-label"), new RegExp(`^${toAbbr} · John 3`));
      t.assert.ok(await page.evaluate(() => document.activeElement?.classList.contains("grid-tab-ver")), "the keyboard stays on the version button");
      shared.ids = { from, to };
      await t.shot();
    },
  },
  {
    row: "T47: ＋ reads another Bible beside it (a second column), and ✓ takes it out; one Bible always stays",
    shot: "t47-03-side-by-side.png",
    async run(t) {
      const { page } = t;
      const { from, to } = shared.ids;
      const ver = page.locator(".grid-tab.on .grid-tab-ver:visible").first();
      await ver.click();
      const only = page.locator(`.popover .bible-add[data-m="${to}"]`);
      t.assert.ok(await only.isDisabled(), "the last Bible cannot be taken away");
      await page.locator(`.popover .bible-add[data-m="${from}"]`).click();
      t.assert.equal(await page.locator(".popover").count(), 1, "the list stays open for more");
      for (const m of [from, to]) await page.locator(`.doc-bible .vt[data-tb="43003016"][data-module="${m}"]:visible`).first().waitFor({ timeout: 10000 });
      t.assert.match((await ver.locator(".grid-tab-ver-text").textContent()), /, /, "the tab names both");
      t.assert.equal(await page.locator(`.popover .bible-add[data-m="${from}"]`).getAttribute("aria-pressed"), "true");
      await t.shot();
      await page.locator(`.popover .bible-add[data-m="${from}"]`).click();
      await page.waitForFunction((m) => document.querySelectorAll(`.doc-bible .vt[data-module="${m}"]`).length === 0, from, { timeout: 10000 });
      await page.keyboard.press("Escape");
      await page.locator(".popover").waitFor({ state: "detached", timeout: 5000 });
    },
  },
  {
    row: "T47: Read mode draws no tabs, so the same version button is in the top bar there",
    shot: "t47-04-read-mode.png",
    async run(t) {
      const { page } = t;
      const mode = async (w) => {
        const b = page.locator(".topbar button", { hasText: new RegExp("^" + w + "$") }).first();
        if ((await b.getAttribute("aria-pressed")) !== "true") await b.click();
        await page.waitForFunction((x) => [...document.querySelectorAll(".topbar button")].some((e) => e.textContent.trim() === x && e.getAttribute("aria-pressed") === "true"), w, { timeout: 8000 });
        await t.settled();
      };
      await mode("Read");
      t.assert.equal(await page.locator(".grid-tab:visible").count(), 0, "no tabs in Read mode");
      const ver = page.locator(".grid-tools .grid-tab-ver:visible").first();
      await ver.waitFor({ timeout: 5000 });
      await ver.click();
      await page.locator(".popover .bible-row").first().waitFor({ timeout: 5000 });
      await t.shot();
      await page.keyboard.press("Escape");
      await page.locator(".popover").waitFor({ state: "detached", timeout: 5000 });
      await mode("Study");
    },
  },
  {
    row: "T47: the rest of a tab only selects it; an inactive tab's version part selects it and opens the list; Alt+Down opens the list",
    shot: "t47-05-inactive-tab.png",
    async run(t) {
      const { page } = t;
      const { to } = shared.ids;
      const study = page.locator(".topbar button", { hasText: /^Study$/ }).first();
      if ((await study.getAttribute("aria-pressed")) !== "true") await study.click();
      await page.locator(".grid-plus:visible").first().click();
      await page.locator(".popover .menu-list button", { hasText: /^Bible$/ }).click();
      await page.waitForFunction(() => document.querySelectorAll(".grid-tab.has-ver").length >= 2, null, { timeout: 10000 });
      const tabs = page.locator(".grid-tab.has-ver");
      t.assert.equal(await tabs.count(), 2);
      // The new tab is on; make the two tabs differ so the right one can be told.
      await page.locator(".grid-tab.on .grid-tab-ver").click();
      const other = page.locator(`.popover .bible-pick:not([data-m="${to}"])`).first();
      const otherAbbr = (await other.locator(".bible-abbr").textContent()).trim();
      await other.click();
      await page.waitForFunction((a) => document.querySelector(".grid-tab.on .grid-tab-ver-text")?.textContent === a, otherAbbr, { timeout: 5000 });
      const first = tabs.nth(0);
      t.assert.ok(!(await first.evaluate((e) => e.classList.contains("on"))), "the first tab is not on");
      // The rest of the inactive tab: selects, no list.
      await first.locator(".grid-tab-btn").click();
      await page.waitForFunction(() => document.querySelectorAll(".grid-tab.has-ver")[0]?.classList.contains("on"), null, { timeout: 5000 });
      t.assert.equal(await page.locator(".popover").count(), 0, "only selected");
      // The version part of the inactive tab: selects it and opens the list.
      await tabs.nth(1).locator(".grid-tab-btn").click();
      await tabs.nth(0).locator(".grid-tab-ver").click();
      await page.locator(".popover .bible-row").first().waitFor({ timeout: 5000 });
      t.assert.ok(await tabs.nth(0).evaluate((e) => e.classList.contains("on")), "the tab is on");
      t.assert.equal(await tabs.nth(0).locator(".grid-tab-ver").getAttribute("aria-expanded"), "true");
      await page.keyboard.press("Escape");
      await page.locator(".popover").waitFor({ state: "detached", timeout: 5000 });
      // Alt+Down on a focused tab.
      await page.locator(".grid-tab.on .grid-tab-btn").focus();
      await page.keyboard.press("Alt+ArrowDown");
      await page.locator(".popover .bible-row").first().waitFor({ timeout: 5000 });
      await page.keyboard.press("Escape");
      await page.locator(".popover").waitFor({ state: "detached", timeout: 5000 });
      // The arrow keys still move between tabs.
      await page.locator(".grid-tab.on .grid-tab-btn").focus();
      await page.keyboard.press("ArrowRight");
      await page.waitForFunction(() => document.querySelectorAll(".grid-tab.has-ver")[1]?.classList.contains("on"), null, { timeout: 5000 });
      await t.shot();
    },
  },
  // T59: the book and chapter are chosen from the Bible's tab, beside the version.
  {
    row: "T59: a Bible tab has a passage button that opens the books under the tab; a book then a chapter opens it and the tab label changes",
    shot: "t59-01-passage-chooser-1536x816.png",
    async run(t) {
      const { page } = t;
      await t.app.resize(1536, 816);
      await t.settled();
      const pass = page.locator(".grid-tab.on .grid-tab-pass:visible").first();
      await pass.waitFor({ timeout: 10000 });
      t.assert.equal(await page.locator(".grid-tab button button").count(), 0, "no button inside a button");
      t.assert.equal(await pass.getAttribute("aria-haspopup"), "dialog");
      t.assert.equal(await pass.getAttribute("aria-expanded"), "false");
      t.assert.equal(await pass.getAttribute("aria-label"), "Change passage (John 3)");
      t.assert.match(await pass.getAttribute("title"), /Alt\+↑/, "the button's hint names the key");
      t.assert.ok((await page.locator(".place-input:visible").count()) >= 1, "the place box stays in the pane");
      await pass.click();
      const pop = page.locator(".popover");
      await pop.waitFor({ timeout: 5000 });
      t.assert.equal(await pass.getAttribute("aria-expanded"), "true");
      t.assert.ok(await page.evaluate(() => document.activeElement?.getAttribute("aria-label") === "Type a passage"), "the reference box has the keyboard");
      const p = await pass.boundingBox();
      const b = await pop.boundingBox();
      t.assert.ok(b.y >= p.y + p.height - 1 && b.y < p.y + p.height + 20, `under the tab: ${b.y} vs ${p.y + p.height}`);
      t.assert.ok(Math.abs(b.x - p.x) < 40, `at the tab: ${b.x} vs ${p.x}`);
      t.assert.ok((await pop.locator(".book-group").count()) >= 2, "an Old and a New Testament group");
      t.assert.match(await pop.locator(".book-group").first().getAttribute("aria-label"), /Old Testament/);
      t.assert.equal((await pop.locator(".book-btn.on").textContent()).trim(), "John", "the current book is marked");
      // Only books the shown Bible has.
      const shown = await page.locator(".doc-bible .vt:visible").first().getAttribute("data-module");
      const mods = await t.app.run("bible.modules", { kind: "all" });
      const have = mods.find((m) => m.id === shown)?.books ?? [];
      const osis = await pop.locator(".book-btn").evaluateAll((els) => els.map((e) => e.getAttribute("data-osis")));
      t.assert.ok(osis.length > 0, "books are offered");
      if (have.length) t.assert.deepEqual([...osis].sort(), [...have].sort(), "exactly the books this Bible has");
      await t.shot();
      // A book, then a chapter.
      const other = pop.locator(".book-btn:not(.on)").first();
      const name = (await other.textContent()).trim();
      await other.click();
      t.assert.ok((await pop.locator(".chapter-btn").count()) >= 1, "the chapters are shown");
      await pop.locator(".chapter-btn").first().click();
      await pop.waitFor({ state: "detached", timeout: 5000 });
      await page.waitForFunction((n) => document.querySelector(".grid-tab.on .grid-tab-pass-text")?.textContent === n + " 1", name, { timeout: 10000 });
      t.assert.match(await page.locator(".grid-tab.on .grid-tab-btn").first().getAttribute("aria-label"), new RegExp(` · ${name} 1$`));
      t.assert.ok(await page.evaluate(() => document.activeElement?.classList.contains("grid-tab-pass")), "the keyboard goes back to the passage button");
    },
  },
  {
    row: "T59: Esc goes back from chapters to books, then closes; a typed reference works; the version button still works",
    shot: "t59-02-chapters.png",
    async run(t) {
      const { page } = t;
      const pass = page.locator(".grid-tab.on .grid-tab-pass:visible").first();
      const pop = page.locator(".popover");
      await pass.click();
      await pop.locator(".book-btn").first().click();
      await pop.locator(".chapter-btn").first().waitFor({ timeout: 5000 });
      await t.shot();
      await page.keyboard.press("Escape");
      await pop.locator(".book-btn").first().waitFor({ timeout: 5000 });
      t.assert.equal(await pop.locator(".chapter-btn").count(), 0, "back at the books");
      await page.keyboard.press("Escape");
      await pop.waitFor({ state: "detached", timeout: 5000 });
      // Typing a reference.
      await pass.click();
      await page.keyboard.type("John 3:16");
      await page.keyboard.press("Enter");
      await pop.waitFor({ state: "detached", timeout: 5000 });
      await page.waitForFunction(() => document.querySelector(".grid-tab.on .grid-tab-pass-text")?.textContent === "John 3:16", null, { timeout: 10000 });
      // A book name typed narrows the books.
      await pass.click();
      await page.keyboard.type("Jo");
      t.assert.ok((await pop.locator(".book-matches .book-btn").count()) >= 1, "typing a name finds the book");
      await page.keyboard.press("Escape");
      await pop.waitFor({ state: "detached", timeout: 5000 });
      // The version button is unchanged.
      await page.locator(".grid-tab.on .grid-tab-ver").click();
      await page.locator(".popover .bible-row").first().waitFor({ timeout: 5000 });
      await page.keyboard.press("Escape");
      await pop.waitFor({ state: "detached", timeout: 5000 });
    },
  },
  {
    row: "T59: an inactive tab's passage button selects the tab and opens the chooser; Alt+Up opens it; the arrow keys still move between tabs",
    shot: "t59-03-inactive-tab.png",
    async run(t) {
      const { page } = t;
      const tabs = page.locator(".grid-tab.has-ver");
      const pop = page.locator(".popover");
      t.assert.ok((await tabs.count()) >= 2, "two Bible tabs");
      const on = await page.evaluate(() => [...document.querySelectorAll(".grid-tab.has-ver")].findIndex((e) => e.classList.contains("on")));
      const off = on === 0 ? 1 : 0;
      await tabs.nth(off).locator(".grid-tab-pass").click();
      await pop.locator(".book-btn").first().waitFor({ timeout: 5000 });
      t.assert.ok(await tabs.nth(off).evaluate((e) => e.classList.contains("on")), "the tab is on");
      t.assert.equal(await tabs.nth(off).locator(".grid-tab-pass").getAttribute("aria-expanded"), "true");
      await t.shot();
      await page.keyboard.press("Escape");
      await pop.waitFor({ state: "detached", timeout: 5000 });
      // The rest of an inactive tab only selects it.
      await tabs.nth(on).locator(".grid-tab-btn").click();
      await page.waitForFunction((i) => document.querySelectorAll(".grid-tab.has-ver")[i]?.classList.contains("on"), on, { timeout: 5000 });
      t.assert.equal(await pop.count(), 0, "only selected");
      // Alt+Up on a focused tab; Alt+Down still opens the Bibles.
      await page.locator(".grid-tab.on .grid-tab-btn").focus();
      await page.keyboard.press("Alt+ArrowUp");
      await pop.locator(".book-btn").first().waitFor({ timeout: 5000 });
      await page.keyboard.press("Escape");
      await pop.waitFor({ state: "detached", timeout: 5000 });
      await page.locator(".grid-tab.on .grid-tab-btn").focus();
      await page.keyboard.press("Alt+ArrowDown");
      await pop.locator(".bible-row").first().waitFor({ timeout: 5000 });
      await page.keyboard.press("Escape");
      await pop.waitFor({ state: "detached", timeout: 5000 });
      await page.locator(".grid-tab.on .grid-tab-btn").focus();
      await page.keyboard.press("ArrowRight");
      await page.waitForFunction((i) => !document.querySelectorAll(".grid-tab.has-ver")[i]?.classList.contains("on"), on, { timeout: 5000 });
      // Back to John 3 for the next check.
      await page.locator(".grid-tab.on .grid-tab-pass").click();
      await page.keyboard.type("John 3");
      await page.keyboard.press("Enter");
      await page.waitForFunction(() => document.querySelector(".grid-tab.on .grid-tab-pass-text")?.textContent === "John 3", null, { timeout: 10000 });
    },
  },
  {
    row: "T47 and T59: a narrow window keeps the passage on the tab with tappable version and passage buttons; dragging a tab still splits the pane",
    shot: "t47-06-narrow-800.png",
    async run(t) {
      const { page } = t;
      await t.app.resize(800, 700);
      await t.settled();
      const m = await page.evaluate(() => {
        const on = document.querySelector(".grid-tab.on");
        const r = (sel) => on.querySelector(sel).getBoundingClientRect();
        return { ver: r(".grid-tab-ver").height, verW: r(".grid-tab-ver").width, pass: r(".grid-tab-pass").height, passW: r(".grid-tab-pass").width, text: on.querySelector(".grid-tab-pass-text").textContent, tabW: on.getBoundingClientRect().width };
      });
      t.assert.ok(m.ver >= 28 && m.verW >= 28, JSON.stringify(m));
      t.assert.ok(m.pass >= 28 && m.passW >= 28 && /John 3/.test(m.text), `the passage stays on the tab: ${JSON.stringify(m)}`);
      t.assert.ok(m.tabW <= 12 * 16 + 2, `the tab does not grow: ${JSON.stringify(m)}`);
      await t.shot();
      await t.app.resize(1480, 950);
      await t.settled();
      const pane = page.locator(".grid-pane:visible").first();
      const b = await pane.boundingBox();
      await page.locator(".grid-tab.on .grid-tab-btn").dragTo(pane, { targetPosition: { x: b.width - 12, y: b.height / 2 } });
      await page.waitForFunction(() => document.querySelectorAll(".grid-pane").length >= 2, null, { timeout: 8000 });
      t.assert.equal(await page.locator(".grid-pane").count(), 2, "the dragged tab made a pane");
    },
  },
];
