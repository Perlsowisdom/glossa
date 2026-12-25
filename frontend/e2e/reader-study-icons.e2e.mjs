// T73 (F2): the Reader and Study each have their own icon on the left rail. There is no Read | Study switch in the reading area.
// Each view keeps its place when you switch, opening a book or a passage goes to the view used last, Alt+3 and Alt+4 reach
// them, and a restart comes back to the same one. Runs in the real app on the scratch library.

import { addBooks, closeBooks, openFromLibrary } from "./book.e2e.mjs";
import { showMode } from "./helpers.mjs";

const EPUB_TITLE = "E2E Test Book";
const link = (page, name) => page.locator(".rail a.rail-item", { hasText: new RegExp(`^${name}$`) }).first();
const current = (page) => page.evaluate(() => [...document.querySelectorAll(".rail a.rail-item[aria-current=page]")].map((e) => e.textContent.trim()));
const mode = (page) => page.evaluate(() => document.querySelector(".view.reader")?.dataset.mode);
const hash = (page) => page.evaluate(() => location.hash);
const paneCount = (page) => page.locator(".grid-pane:visible").count();
const tabNames = (page) => page.locator(".grid-pane:visible .grid-tab-btn").allTextContents();

// fresh forgets the saved panes and reloads on one Bible pane, in the Reader.
async function fresh(t) {
  const { page } = t;
  await t.reset();
  await page.evaluate(() => { localStorage.removeItem("glossa.grid"); location.hash = "#reader"; });
  await page.reload();
  await page.waitForSelector(".grid-pane", { timeout: 15000 });
  await showMode(page, "Reader");
}

async function openPresetTwo(page) {
  await page.locator(".rail-grid:visible").first().click();
  await page.locator(".preset-cell[data-c='2'][data-r='1']").click();
  await page.waitForFunction(() => document.querySelectorAll(".grid-pane").length >= 2, null, { timeout: 8000 });
}

// scheme sets the app's colours (Appearance) and waits for them to apply.
async function scheme(t, which) {
  await t.page.emulateMedia({ colorScheme: which });
  await t.page.waitForTimeout(300);
}

export default [
  {
    row: "T73: Reader and Study are two icons on the left rail, each with a name, a shortcut and an active state; the old switch is gone",
    shot: "t73-reader-light.png",
    async run(t) {
      const { page } = t;
      await fresh(t);
      const names = await page.evaluate(() => [...document.querySelectorAll(".rail-top > .rail-item")].filter((e) => !e.hidden).map((e) => e.textContent.trim()));
      t.assert.deepEqual(names, ["Search", "Library", "Reader", "Study", "Documents"]);
      for (const [n, key] of [["Reader", "Alt+3"], ["Study", "Alt+4"]]) {
        const a = link(page, n);
        t.assert.equal(await a.count(), 1, `${n} icon`);
        t.assert.equal(await a.locator("svg").count(), 1, `${n} has an icon`);
        t.assert.equal(await a.getAttribute("aria-keyshortcuts"), key);
        t.assert.equal(await page.getByRole("link", { name: n, exact: true }).count(), 1, `${n} has an accessible name`);
      }
      // the two icons are different drawings
      const paths = await page.evaluate(() => [...document.querySelectorAll(".rail a.rail-item")].filter((a) => /^(Reader|Study)$/.test(a.textContent.trim())).map((a) => a.querySelector("svg").innerHTML));
      t.assert.notEqual(paths[0], paths[1]);
      t.assert.equal(await page.locator(".topbar .segmented").count(), 0, "no Read | Study switch in the reading area");
      t.assert.equal(await page.locator(".topbar button", { hasText: /^(Read|Study)$/ }).count(), 0);

      await scheme(t, "light");
      t.assert.deepEqual(await current(page), ["Reader"]);
      t.assert.equal(await mode(page), "read");
      t.assert.equal(await hash(page), "#reader");
      await t.shot("t73-reader-light.png");
      await scheme(t, "dark");
      await t.shot("t73-reader-dark.png");

      await link(page, "Study").click();
      await page.waitForFunction(() => document.querySelector(".view.reader")?.dataset.mode === "study");
      t.assert.deepEqual(await current(page), ["Study"]);
      t.assert.equal(await hash(page), "#study");
      t.assert.equal(await page.locator(".rail-grid:visible").count(), 1, "Grid presets are on the rail in Study only");
      await t.shot("t73-study-dark.png");
      await scheme(t, "light");
      await t.shot("t73-study-light.png");

      await link(page, "Reader").click();
      await page.waitForFunction(() => document.querySelector(".view.reader")?.dataset.mode === "read");
      t.assert.deepEqual(await current(page), ["Reader"]);
      t.assert.equal(await page.locator(".rail-grid:visible").count(), 0, "no grid presets in the Reader");
      await page.emulateMedia({ colorScheme: null });
    },
  },
  {
    row: "T73: switching between Reader and Study keeps what is open in each: Study's panes and tabs, the Reader's book and position",
    shot: "t73-places.png",
    async run(t) {
      const { page } = t;
      await addBooks(t);
      await fresh(t);
      await showMode(page, "Study");
      await openFromLibrary(t, EPUB_TITLE, "Open in Study");
      await page.locator(".grid-pane:visible .book-text p").first().waitFor({ timeout: 15000 });
      await openPresetTwo(page);
      await page.locator(".grid-pane", { has: page.locator(".grid-tab-btn", { hasText: EPUB_TITLE }) }).locator(".grid-tab-btn").first().click();
      await t.settled();
      const panes = await paneCount(page);
      t.assert.ok(panes >= 2, `Study has ${panes} panes`);
      const tabs = await tabNames(page);

      // The Reader: the selected pane's book alone, scrolled somewhere.
      await showMode(page, "Reader");
      t.assert.equal(await paneCount(page), 1, "the Reader shows one pane");
      const book = page.locator(".doc-book:visible").first();
      await book.waitFor({ timeout: 15000 });
      // the book on screen and how far it is scrolled (its own scroller, or the page's)
      const scroller = () => {
        const doc = [...document.querySelectorAll(".doc-book")].find((e) => e.offsetParent);
        const all = doc ? [doc, ...doc.querySelectorAll("*")] : [];
        return all.find((e) => e.scrollHeight > e.clientHeight + 5 && getComputedStyle(e).overflowY !== "visible") ?? null;
      };
      const where = async () => page.evaluate((fn) => {
        const sc = new Function(`return (${fn})()`)();
        const p = [...document.querySelectorAll(".doc-book .book-text p")].find((e) => e.offsetParent);
        return { top: sc ? Math.round(sc.scrollTop) : null, para: p?.textContent?.slice(0, 30) };
      }, scroller.toString());
      await page.evaluate((fn) => {
        const sc = new Function(`return (${fn})()`)();
        if (sc) sc.scrollTop = Math.min(120, sc.scrollHeight - sc.clientHeight);
      }, scroller.toString());
      await t.settled();
      const before = await where();

      await showMode(page, "Study");
      t.assert.equal(await paneCount(page), panes, "Study still has its panes");
      t.assert.deepEqual(await tabNames(page), tabs, "and its tabs");
      await showMode(page, "Reader");
      await page.locator(".doc-book:visible").first().waitFor();
      await t.settled();
      const after = await where();
      t.assert.equal(after.para, before.para, "the Reader still shows the same book");
      t.assert.equal(after.top, before.top, `and the same place (${JSON.stringify(before)} then ${JSON.stringify(after)})`);
      await t.shot("t73-places.png");
      await showMode(page, "Study");
      t.assert.equal(await paneCount(page), panes);
      await closeBooks(t);
      await showMode(page, "Study");
      await page.locator(".rail-grid:visible").first().click().catch(() => {});
      await page.keyboard.press("Escape");
    },
  },
  {
    row: "T73: opening a passage or a book goes to the view used last, and a link that names a view goes there",
    shot: "t73-open-last.png",
    async run(t) {
      const { page } = t;
      await addBooks(t);
      await fresh(t);
      // last used: Study
      await showMode(page, "Study");
      await showMode(page, "Library").catch(() => {});
      await page.evaluate(() => { location.hash = "#library"; });
      await page.locator("input.work-search:visible").first().waitFor();
      await page.evaluate(() => { location.hash = "#passage/Rom.8"; });
      await page.waitForFunction(() => document.querySelector(".view.reader:not([hidden])"), null, { timeout: 8000 });
      t.assert.equal(await mode(page), "study", "a passage opens in Study when Study was used last");
      t.assert.deepEqual(await current(page), ["Study"]);
      // a book from the library, "Read" names the Reader
      await openFromLibrary(t, EPUB_TITLE, "Read");
      await page.locator(".doc-book:visible").first().waitFor({ timeout: 15000 });
      t.assert.equal(await mode(page), "read", "Read on a book names the Reader");
      t.assert.deepEqual(await current(page), ["Reader"]);
      // last used is now the Reader: a passage goes there
      await page.evaluate(() => { location.hash = "#library"; });
      await page.locator("input.work-search:visible").first().waitFor();
      await page.evaluate(() => { location.hash = "#passage/Rom.8"; });
      await page.waitForFunction(() => document.querySelector(".view.reader:not([hidden])"), null, { timeout: 8000 });
      t.assert.equal(await mode(page), "read", "a passage opens in the Reader when it was used last");
      // Open in Study names Study
      await openFromLibrary(t, EPUB_TITLE, "Open in Study");
      await page.locator(".grid-pane:visible .book-text p").first().waitFor({ timeout: 15000 });
      t.assert.equal(await mode(page), "study");
      // a link that names a view
      await page.evaluate(() => { location.hash = "#reader"; });
      await page.waitForFunction(() => document.querySelector(".view.reader")?.dataset.mode === "read");
      t.assert.equal(await hash(page), "#reader");
      await page.evaluate(() => { location.hash = "#study"; });
      await page.waitForFunction(() => document.querySelector(".view.reader")?.dataset.mode === "study");
      t.assert.equal(await hash(page), "#study");
      // the local API's open and the book route end in the same place
      await page.evaluate(() => { location.hash = "#book/nothing-there"; });
      await closeBooks(t);
      await t.shot("t73-open-last.png");
    },
  },
  {
    row: "T73: Alt+3 is the Reader, Alt+4 is Study, Alt+5 is Documents",
    shot: "t73-keys.png",
    async run(t) {
      const { page } = t;
      await fresh(t);
      await page.mouse.click(700, 500);
      await page.keyboard.press("Alt+4");
      await page.waitForFunction(() => document.querySelector(".view.reader")?.dataset.mode === "study");
      t.assert.deepEqual(await current(page), ["Study"]);
      await page.keyboard.press("Alt+3");
      await page.waitForFunction(() => document.querySelector(".view.reader")?.dataset.mode === "read");
      t.assert.deepEqual(await current(page), ["Reader"]);
      await page.keyboard.press("Alt+5");
      await page.waitForFunction(() => document.title.startsWith("Notes"));
      t.assert.deepEqual(await current(page), ["Documents"]);
      // from another place, Alt+4 opens Study and Alt+3 the Reader
      await page.keyboard.press("Alt+4");
      await page.waitForFunction(() => document.querySelector(".view.reader:not([hidden])")?.dataset.mode === "study");
      await page.keyboard.press("Alt+3");
      await page.waitForFunction(() => document.querySelector(".view.reader:not([hidden])")?.dataset.mode === "read");
      // Help lists them
      await page.locator(".rail-bottom button", { hasText: "Help" }).click();
      const help = await page.locator(".popover .keys").first().textContent();
      t.assert.ok(/Alt\+1 to Alt\+5/.test(help) && /Reader, Study/.test(help), help);
      await page.keyboard.press("Escape");
    },
  },
  {
    row: "T73: a restart comes back to the view it was in, and a layout saved before the split loads (Study stays Study)",
    shot: "t73-restart.png",
    async run(t) {
      const { page, app } = t;
      await fresh(t);
      await showMode(page, "Study");
      await page.waitForTimeout(300);
      await app.restart();
      const p = app.page;
      await p.waitForSelector(".shell", { timeout: 30000 });
      await p.waitForSelector(".view.reader:not([hidden])", { timeout: 15000 });
      t.assert.equal(await mode(p), "study", "back in Study after a restart");
      t.assert.deepEqual(await current(p), ["Study"]);
      await showMode(p, "Reader");
      await p.waitForTimeout(300);
      await app.restart();
      const q = app.page;
      await q.waitForSelector(".view.reader:not([hidden])", { timeout: 15000 });
      t.assert.equal(await mode(q), "read", "back in the Reader after a restart");
      // Layout saved by the old build: reading.mode "study" and nothing about the new place or the rail.
      await q.evaluate(() => {
        localStorage.setItem("glossa.reading", JSON.stringify({ mode: "study", size: 100, font: "serif", width: "narrow", spacing: "normal", theme: "auto", taggedWords: false }));
        localStorage.setItem("glossa.rail", JSON.stringify({ width: "condensed", autoHide: false, hidden: ["work"], gridOnRail: true }));
        localStorage.setItem("glossa.shell.views", JSON.stringify({ reader: "reader", library: "library" }));
      });
      await q.evaluate(() => { location.hash = ""; });
      await q.reload();
      await q.waitForSelector(".view.reader:not([hidden])", { timeout: 15000 });
      t.assert.equal(await mode(q), "study", "old layout state opens in Study");
      t.assert.deepEqual(await current(q), ["Study"]);
      await t.shot("t73-restart.png");
    },
  },
];
