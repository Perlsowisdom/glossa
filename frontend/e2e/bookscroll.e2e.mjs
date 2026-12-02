// T60: continuous scrolling in books. A long EPUB is read from its first chapter to its last with no click, far
// chapters are unloaded, the place and highlights carry over, the layout is switched from the ⋯ menu and from Settings,
// and a PDF is scrolled across pages.

import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { longEpub } from "./fixtures.mjs";
import { addBooks } from "./book.e2e.mjs";

const TITLE = "E2E Long Scroll Book";
const CHAPTERS = 8;

async function addLong(t) {
  if (t.app.longBook) return t.app.longBook;
  const dir = join(dirname(t.app.library), "scrollbooks");
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "e2e-long-scroll-book.epub"), longEpub(TITLE, CHAPTERS, 30));
  await t.app.run("library.add", { paths: [dir] });
  for (let i = 0; i < 40; i++) {
    const r = await t.app.run("library.items", { text: TITLE, limit: 5 });
    const it = r.items.find((x) => x.status === "online");
    if (it) return (t.app.longBook = it);
    await t.page.waitForTimeout(250);
  }
  throw new Error(`"${TITLE}" is not in the library`);
}

const setLayoutStore = (t, v) => t.page.evaluate((v) => {
  if (v) localStorage.setItem("glossa.book.layout", v); else localStorage.removeItem("glossa.book.layout");
  document.dispatchEvent(new Event("glossa:book-layout"));
}, v);

async function openRead(t, title, section = 1) {
  const { page } = t;
  const found = await t.app.run("library.items", { text: title, limit: 5 });
  const it = found.items.find((x) => x.status === "online");
  if (it && section) await t.app.run("book.set_position", { item_id: it.id, section, para: 0 });
  await page.evaluate(() => { location.hash = "#library"; });
  const q = page.locator("input.work-search:visible").first();
  await q.waitFor();
  await q.fill(title);
  const row = page.locator(".book-tile:visible, .lib-table tbody tr:visible").filter({ hasText: title }).first();
  await row.waitFor({ timeout: 15000 });
  await row.click();
  await page.locator("button:visible", { hasText: "Read" }).first().click();
  return page.locator(".doc-book:visible").first();
}

async function closeTabs(t) {
  const { page } = t;
  await page.evaluate(() => { location.hash = "#reader"; localStorage.removeItem("glossa.book.layout"); });
  await page.waitForTimeout(200);
  for (let i = 0; i < 12; i++) {
    const tab = page.locator(".grid-tab-btn").filter({ hasText: /E2E Long Scroll Book|e2e-scroll-pages/ }).first();
    if (!(await tab.count())) break;
    await tab.dispatchEvent("auxclick", { button: 1 });
    await page.waitForTimeout(100);
  }
  const study = page.locator("button", { hasText: /^Study$/ }).first();
  if (await study.count()) await study.click().catch(() => {});
  await t.app.resize(1480, 950).catch(() => {});
}

const place = (t) => t.page.evaluate(() => [...document.querySelectorAll(".book-where")].filter((e) => e.offsetParent).map((e) => `${e.querySelector(".book-unit").textContent} ${e.querySelector("input").value} ${e.querySelector(".book-of").textContent}`).join(" | "));
const loaded = (book) => book.locator(".book-sec").evaluateAll((els) => els.map((e) => Number(e.dataset.sec)));

// readOn scrolls most of a screen at a time, like a reader, until `until` says stop; it never clicks.
async function readOn(t, book, until, { max = 600 } = {}) {
  const body = book.locator(".book-body");
  const seen = new Set();
  let most = 0;
  for (let i = 0; i < max; i++) {
    const secs = await loaded(book);
    secs.forEach((s) => seen.add(s));
    most = Math.max(most, secs.length);
    if (await until(secs)) return { seen, most };
    await body.evaluate((e) => e.scrollBy(0, e.clientHeight * 0.7));
    await t.page.waitForTimeout(80);
  }
  throw new Error(`reading did not get there; sections shown ${[...seen]}`);
}

const checks = [
  {
    row: "Scroll: a book with several chapters reads from the first to the last with no click, and far chapters are unloaded",
    shot: "t60-scroll-boundary.png",
    timeout: 180000,
    async run(t) {
      const { page } = t;
      await addLong(t);
      await setLayoutStore(t, "scroll");
      const book = await openRead(t, TITLE);
      await book.locator(".book-text p", { hasText: "Opening words of chapter 1." }).waitFor({ timeout: 15000 });
      const body = book.locator(".book-body");
      const atEnd = () => body.evaluate((e) => e.scrollHeight - e.scrollTop - e.clientHeight < 5);
      const { seen, most } = await readOn(t, book, async (s) => s.includes(CHAPTERS) && await atEnd());
      t.assert.deepEqual([...seen].sort((a, b) => a - b), Array.from({ length: CHAPTERS }, (_, i) => i + 1), "every chapter was shown on the way");
      t.assert.ok(most <= 6, `at most ${most} chapters were loaded together`);
      t.assert.equal(await book.locator(`.book-sec[data-sec="1"]`).count(), 0, "the first chapter was unloaded");
      t.assert.ok(/Section 8 of 8/.test(await place(t)), `the place follows: ${await place(t)}`);
      // Scrolling back up loads the earlier chapter, and what is being read does not move.
      await body.evaluate((e) => { e.scrollTop = 40; });
      await page.waitForTimeout(100);
      const before = await body.evaluate((e) => {
        const bt = e.getBoundingClientRect().top;
        const p = [...e.querySelectorAll(".book-text p")].find((x) => x.getBoundingClientRect().top > bt + 20);
        window.__keep = p;
        return p.getBoundingClientRect().top - bt;
      });
      await page.waitForTimeout(1200);
      const after = await body.evaluate((e) => {
        const p = window.__keep;
        return p.isConnected ? p.getBoundingClientRect().top - e.getBoundingClientRect().top : null;
      });
      t.assert.ok(after !== null && Math.abs(after - before) < 4, `the text stayed put when a chapter loaded above (${before} -> ${after})`);
      // A chapter boundary at the size of the screen the app is checked on.
      await body.evaluate((e) => {
        const secs = [...e.querySelectorAll(".book-sec")];
        const s = secs[Math.min(2, secs.length - 1)];
        e.scrollTop += s.getBoundingClientRect().top - e.getBoundingClientRect().top - e.clientHeight * 0.45;
      });
      await t.app.resize(1536, 816);
      await page.waitForTimeout(600);
      await t.shot();
      await t.app.resize(1480, 950);
    },
  },
];

export default checks.map((c) => ({ ...c, async run(t) {
  try {
    await c.run(t);
  } finally {
    await closeTabs(t);
  }
} }));
