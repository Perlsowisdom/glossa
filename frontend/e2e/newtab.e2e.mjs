// T77: Ctrl+T opens a "New tab" page listing what the pane's + menu offers. Choosing an item turns that tab into it, so no
// extra tab opens. Tab and the arrows move between the links, Enter runs one, Esc or Ctrl+W closes the tab, Ctrl+Shift+T brings it
// back and a restart keeps it. Runs in the real app on the scratch library.

import { showMode } from "./helpers.mjs";

const tabNames = (page) => page.locator(".grid-pane:visible .grid-tab-btn").allTextContents();
const pageLinks = (page) => page.locator(".doc-newtab:visible .newtab-link").allTextContents();
const newPage = (page) => page.locator(".grid-pane:visible .doc-newtab");

// fresh forgets the saved panes and reloads on one Bible pane, in Study.
async function fresh(t) {
  const { page } = t;
  await t.reset();
  await page.evaluate(() => { localStorage.removeItem("glossa.grid"); location.hash = "#study"; });
  await page.reload();
  await page.waitForSelector(".grid-pane", { timeout: 15000 });
  await showMode(page, "Study");
  await page.waitForTimeout(300);
}

// ctrlT opens the page and waits for it and for the keyboard to be on its first link.
async function ctrlT(t) {
  const { page } = t;
  await page.keyboard.press("Control+T");
  await newPage(page).waitFor({ timeout: 8000 });
  await page.waitForFunction(() => document.activeElement?.classList.contains("newtab-link"), null, { timeout: 5000 });
}

const both = async (t, name, fn) => {
  for (const scheme of ["light", "dark"]) {
    await t.page.emulateMedia({ colorScheme: scheme });
    await t.page.waitForTimeout(250);
    await fn(scheme);
    await t.app.shot(`t77-${name}-${scheme}.png`);
  }
  await t.page.emulateMedia({ colorScheme: null });
};

export default [
  {
    row: "T77: Ctrl+T opens a New tab page in the focused pane, listing every + menu item in the menu's order",
    shot: "t77-page.png",
    async run(t) {
      const { page } = t;
      await fresh(t);
      const before = await tabNames(page);
      await ctrlT(t);
      const after = await tabNames(page);
      t.assert.equal(after.length, before.length + 1, "one tab was added");
      t.assert.equal(after[after.length - 1], "New tab");
      t.assert.equal(await page.locator(".grid-pane:visible").count(), 1);
      t.assert.equal(await page.locator(".grid-pane:visible .grid-tab.on .grid-tab-btn").textContent(), "New tab");
      t.assert.equal(await newPage(page).locator("h1").textContent(), "New tab");
      // the + menu itself, then the page: the same items in the same order
      await page.locator(".grid-pane:visible .grid-plus").click();
      const menu = page.locator(".popover[aria-label='New tab']");
      await menu.waitFor({ timeout: 5000 });
      const fromMenu = await menu.locator("button").allTextContents();
      t.assert.equal(fromMenu.length, 5);
      const iconsInMenu = await menu.locator("button svg").count();
      t.assert.equal(iconsInMenu, 5, "each menu item has an icon");
      await page.keyboard.press("Escape");
      await menu.waitFor({ state: "detached", timeout: 5000 });
      t.assert.deepEqual(await pageLinks(page), fromMenu, "the page lists the + menu's items in order");
      t.assert.equal(await newPage(page).locator(".newtab-link svg").count(), 5, "each link has an icon");
      await both(t, "newtab", async () => {});
      await t.shot("t77-page.png");
    },
  },
  {
    row: "T77: choosing an item replaces the page in the same tab (no extra tab); a picker or browser lands in that tab",
    shot: "t77-chosen.png",
    async run(t) {
      const { page } = t;
      await fresh(t);
      await ctrlT(t);
      const n = (await tabNames(page)).length;
      await newPage(page).locator(".newtab-link", { hasText: "Library browser" }).click();
      await page.locator(".grid-pane:visible .doc-browse").waitFor({ timeout: 8000 });
      t.assert.equal(await newPage(page).count(), 0, "the page is gone");
      t.assert.equal((await tabNames(page)).length, n, "no extra tab");
      t.assert.equal(await page.locator(".grid-pane:visible .grid-tab.on .grid-tab-btn").textContent(), "Library");
      await t.shot("t77-chosen.png");
      // a book picker lands in this tab too
      await ctrlT(t);
      const m = (await tabNames(page)).length;
      await newPage(page).locator(".newtab-link", { hasText: "Book from your library" }).click();
      await page.waitForFunction(() => !document.querySelector(".grid-pane .doc-newtab"), null, { timeout: 8000 });
      t.assert.equal((await tabNames(page)).length, m, "no extra tab for a book either");
      t.assert.notEqual(await page.locator(".grid-pane:visible .grid-tab.on .grid-tab-btn").textContent(), "New tab");
      // a new note
      await ctrlT(t);
      const k = (await tabNames(page)).length;
      await newPage(page).locator(".newtab-link", { hasText: "New note" }).click();
      await page.locator(".grid-pane:visible .doc-note").waitFor({ timeout: 8000 });
      t.assert.equal((await tabNames(page)).length, k, "no extra tab for a note");
    },
  },
  {
    row: "T77: Tab and the arrow keys move between the links, Enter runs one, Esc and Ctrl+W close the tab, Ctrl+Shift+T reopens it",
    shot: "t77-keys.png",
    async run(t) {
      const { page } = t;
      await fresh(t);
      await ctrlT(t);
      const focused = () => page.evaluate(() => document.activeElement?.textContent);
      const links = await pageLinks(page);
      t.assert.equal(await focused(), links[0], "the first link has the keyboard");
      await page.keyboard.press("ArrowDown");
      t.assert.equal(await focused(), links[1]);
      await page.keyboard.press("ArrowDown");
      await page.keyboard.press("ArrowUp");
      t.assert.equal(await focused(), links[1]);
      await page.keyboard.press("End");
      t.assert.equal(await focused(), links[links.length - 1]);
      await page.keyboard.press("Home");
      await page.keyboard.press("Tab");
      t.assert.equal(await focused(), links[1], "Tab moves on too");
      await t.shot("t77-keys.png");
      // Enter on "Library browser"
      await page.keyboard.press("ArrowDown");
      t.assert.equal(await focused(), links[2]);
      const n = (await tabNames(page)).length;
      await page.keyboard.press("Enter");
      await page.locator(".grid-pane:visible .doc-browse").waitFor({ timeout: 8000 });
      t.assert.equal((await tabNames(page)).length, n);
      // Esc closes
      await ctrlT(t);
      t.assert.equal((await tabNames(page)).length, n + 1);
      await page.keyboard.press("Escape");
      await newPage(page).waitFor({ state: "detached", timeout: 5000 });
      t.assert.equal((await tabNames(page)).length, n, "Esc closed the tab");
      // Ctrl+Shift+T brings it back, as a New tab page
      await page.keyboard.press("Control+Shift+T");
      await newPage(page).waitFor({ timeout: 5000 });
      t.assert.equal((await tabNames(page)).length, n + 1);
      // Ctrl+W closes the tab, not the pane
      await page.keyboard.press("Control+W");
      await newPage(page).waitFor({ state: "detached", timeout: 5000 });
      t.assert.equal((await tabNames(page)).length, n);
      t.assert.equal(await page.locator(".grid-pane:visible").count(), 1, "the pane stays");
      // the x button closes it too
      await ctrlT(t);
      const tab = page.locator(".grid-pane:visible .grid-tab", { hasText: "New tab" });
      await tab.hover();
      await tab.locator(".grid-tab-close").click();
      await newPage(page).waitFor({ state: "detached", timeout: 5000 });
      t.assert.equal((await tabNames(page)).length, n);
    },
  },
  {
    row: "T77: a restart brings the New tab page back; in the Reader Ctrl+T goes to Study; it works in a second pane",
    shot: "t77-restart.png",
    async run(t) {
      const { page, app } = t;
      await fresh(t);
      // the Reader draws no tabs: Ctrl+T goes to Study and opens the page there
      await showMode(page, "Reader");
      await page.waitForTimeout(300);
      await page.keyboard.press("Control+T");
      await page.waitForFunction(() => document.querySelector(".view.reader")?.dataset.mode === "study", null, { timeout: 8000 });
      await newPage(page).waitFor({ timeout: 8000 });
      await page.keyboard.press("Escape");
      await newPage(page).waitFor({ state: "detached", timeout: 5000 });
      // a second pane: the page opens in the focused one
      await page.locator(".rail-grid:visible").first().click();
      await page.locator(".preset-cell[data-c='2'][data-r='1']").click();
      await page.waitForFunction(() => document.querySelectorAll(".grid-pane").length >= 2, null, { timeout: 8000 });
      const second = page.locator(".grid-pane").nth(1);
      await second.locator(".grid-tab-btn").first().click();
      await ctrlT(t);
      t.assert.equal(await second.locator(".doc-newtab").count(), 1, "in the focused pane");
      t.assert.equal(await page.locator(".grid-pane").first().locator(".doc-newtab").count(), 0);
      const names = await page.locator(".grid-pane .grid-tab-btn").allTextContents();
      await page.waitForTimeout(400);
      await app.restart();
      const p = app.page;
      await p.waitForSelector(".grid-pane", { timeout: 30000 });
      await p.locator(".doc-newtab:visible").waitFor({ timeout: 15000 });
      t.assert.deepEqual(await p.locator(".grid-pane .grid-tab-btn").allTextContents(), names, "the same tabs after a restart");
      t.assert.equal(await p.locator(".grid-pane").nth(1).locator(".doc-newtab").count(), 1);
      await t.shot("t77-restart.png");
    },
  },
  {
    row: "T98: Ctrl+Shift+D duplicates the current tab next to it, and a New tab page cannot be duplicated",
    shot: "t98-duplicate.png",
    async run(t) {
      const { page } = t;
      await fresh(t);
      const before = await tabNames(page);
      await page.keyboard.press("Control+Shift+D");
      await page.waitForFunction((n) => document.querySelectorAll(".grid-pane .grid-tab-btn").length === n + 1, before.length, { timeout: 5000 });
      const after = await tabNames(page);
      t.assert.equal(after.length, before.length + 1, "one more tab");
      t.assert.equal(after[1], after[0], "the copy is next to the tab and shows the same thing");
      // a New tab page has nothing to copy: the shortcut leaves the tabs alone
      await ctrlT(t);
      const n = (await tabNames(page)).length;
      await page.keyboard.press("Control+Shift+D");
      await page.waitForTimeout(400);
      t.assert.equal((await tabNames(page)).length, n, "no copy of a New tab page");
      await t.shot("t98-duplicate.png");
    },
  },
];
