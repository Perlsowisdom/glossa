// T103: Study has no top bar (the rail holds Find, Aa, Grid presets and More); Read keeps the selected pane's reader controls
// in a slim bar, which overflows in steps when it is narrow.

import { addBooks, closeBooks, openFromLibrary } from "./book.e2e.mjs";
import { openNoteInStudy } from "./layout.e2e.mjs";

const EPUB_TITLE = "E2E Test Book";
const BAR = ".topbar";
const CONTROLS = ".topbar .reader-controls";

// size pins the page to w x h through the DevTools protocol (the harness default is 1480 x 950).
async function size(t, w, h) {
  const cdp = await t.page.context().newCDPSession(t.page);
  await cdp.send("Emulation.setDeviceMetricsOverride", { width: w, height: h, deviceScaleFactor: 1, mobile: false });
  await t.page.waitForTimeout(300);
}
const restore = (t) => size(t, 1480, 950);

// twoPanes leaves a Bible in the left pane and, in the right pane, an EPUB tab beside a PDF tab (the PDF shown).
async function twoPanes(t) {
  const { page } = t;
  await addBooks(t);
  // Start from one fresh pane: earlier checks leave the grid as they like.
  await page.evaluate(() => { localStorage.removeItem("glossa.grid"); location.hash = "#reader"; });
  await page.reload();
  await page.waitForSelector(".grid-pane", { timeout: 15000 });
  await t.showMode("Study");
  await openFromLibrary(t, EPUB_TITLE, "Open in Study");
  await page.locator(".grid-pane:visible .book-text p").first().waitFor({ timeout: 15000 });
  await page.locator(".rail-grid:visible, .topbar [aria-label='Grid presets']:visible").first().click();
  await page.locator(".preset-cell[data-c='2'][data-r='1']").click();
  await page.waitForFunction(() => document.querySelectorAll(".grid-pane").length >= 2, null, { timeout: 8000 });
  await page.locator(".grid-pane", { has: page.locator(".grid-tab-btn", { hasText: EPUB_TITLE }) }).locator(".grid-tab-btn").first().click();
  await openFromLibrary(t, "e2e-test-pages", "Open in Study");
  await page.locator(".grid-pane:visible .pdf-box").first().waitFor({ timeout: 15000 });
  await t.settled();
}

// clean closes the test books and any extra panes, and goes back to the default size.
async function clean(t) {
  await restore(t).catch(() => {});
  await t.page.emulateMedia({ colorScheme: "light" }).catch(() => {});
  await closeBooks(t);
  // Back to one pane, so later checks start from the usual grid.
  await t.page.evaluate(() => { location.hash = "#reader"; });
  const note = tab(t, "Topbar note");
  if (await note.count()) await note.dispatchEvent("auxclick", { button: 1 });
  await t.page.locator(".rail-grid:visible, .topbar [aria-label='Grid presets']:visible").first().click().catch(() => {});
  await t.page.locator(".preset-cell[data-c='1'][data-r='1']").click({ timeout: 3000 }).catch(() => {});
  await t.page.waitForTimeout(300);
}

const tab = (t, name) => t.page.locator(".grid-pane .grid-tab-btn", { hasText: name }).first();
// show selects a tab and waits for its place field to hold a number (a tab is mounted when it is shown).
async function show(t, name, unit) {
  await tab(t, name).click();
  await t.page.waitForFunction((unit) => /^[0-9]+$/.test(document.querySelector(".reader-controls .book-where-input")?.value ?? "") && document.querySelector(".reader-controls .book-unit")?.textContent === unit, unit, { timeout: 15000 }).catch(async (e) => {
    throw new Error(`${e.message}
${await t.page.evaluate(() => JSON.stringify({ c: document.querySelector(".reader-controls")?.outerHTML.slice(0, 900), sel: [...document.querySelectorAll(".grid-pane")].map((p) => [p.className, p.textContent.slice(0, 60)]) }))}`);
  });
  await t.settled();
}
const barState = (t) => t.page.evaluate(({ BAR, CONTROLS }) => {
  const bar = document.querySelector(BAR);
  const c = document.querySelector(CONTROLS);
  const kids = [...bar.children].filter((e) => e.offsetParent && !e.hidden);
  const rects = kids.map((e) => e.getBoundingClientRect());
  const overlap = rects.some((a, i) => rects.some((b, j) => j > i && a.width && b.width && a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1));
  const input = c?.querySelector(".book-where-input");
  return {
    fit: bar.dataset.fit ?? "",
    scrolls: bar.scrollWidth > bar.clientWidth + 1,
    overlap,
    wraps: new Set(rects.map((r) => Math.round((r.top + r.bottom) / 2 / 8))).size > 1,
    controlsShown: !!c && !c.hidden && !!c.offsetParent,
    fieldValue: input?.value ?? null,
    fieldW: input?.offsetWidth ?? 0,
    fieldHidden: !input || !input.offsetParent,
    unit: c?.querySelector(".book-unit")?.offsetParent ? c.querySelector(".book-unit").textContent : "",
    ofShown: c?.querySelector(".book-of")?.textContent ?? "",
    has: (c ? [...c.querySelectorAll("button, input")].filter((e) => e.offsetParent).map((e) => e.getAttribute("aria-label") || e.className) : []),
  };
}, { BAR, CONTROLS });

export default [
  {
    row: "T103: Study has no top bar (only pane tabs; Find, Aa, Grid presets and More are on the rail); Read keeps the selected pane's place controls in a slim bar",
    shot: "topbar-01-two-panes.png",
    timeout: 180000,
    async run(t) {
      const { page } = t;
      try {
        await size(t, 1536, 816);
        await twoPanes(t);
        await tab(t, EPUB_TITLE).click();
        await t.settled();
        t.assert.equal(await page.locator(BAR).isVisible(), false, "no top bar in Study");
        const tools = await page.locator(".rail .rail-tool:visible").evaluateAll((els) => els.map((e) => e.dataset.tool));
        for (const id of ["find", "aa", "grid", "more"]) t.assert.ok(tools.includes(id), `${id} is on the rail: ${tools}`);
        t.assert.equal(tools.filter((x) => /contents|passage|chapter/.test(x)).length, 0, "no Contents, Go to passage or Chapter on the rail");
        const header = await page.evaluate(() => [...document.querySelectorAll(".grid-pane .grid-bar")].map((b) => ({
          nav: !!b.querySelector(".book-nav, .passage-box, .bibles-btn, .grid-contents"),
          plus: !!b.querySelector(".grid-plus"), link: !!b.querySelector(".grid-link"), tabs: b.querySelectorAll(".grid-tab").length,
        })));
        t.assert.ok(header.length >= 2 && header.every((x) => !x.nav && x.plus && x.tabs >= 1), JSON.stringify(header));
        t.assert.ok(await page.locator(".grid-pane.selected .grid-bar [aria-label='Pane menu']").isVisible(), "pane menu at the end of the pane's tab bar");
        await page.locator(".grid-pane.selected .grid-bar [aria-label='Pane menu']").click();
        t.assert.ok(await page.locator(".menu-item:visible", { hasText: "Contents" }).count() >= 1, "Contents is in the pane menu");
        await page.keyboard.press("Escape");
        t.assert.equal(await page.locator(".grid-pane.selected").count(), 1, "one pane is visibly selected");
        await t.shot("topbar-01-two-panes.png");
        await page.emulateMedia({ colorScheme: "dark" });
        await page.waitForTimeout(300);
        await t.shot("topbar-01-two-panes-dark.png");
        // Read: the slim bar holds the selected pane's place controls
        await t.showMode("Reader");
        await page.waitForFunction(() => /^[0-9]+$/.test(document.querySelector(".reader-controls .book-where-input")?.value ?? ""), null, { timeout: 15000 });
        const s = await barState(t);
        t.assert.ok(s.controlsShown, "controls in the Read top bar");
        t.assert.ok(!s.scrolls && !s.overlap && !s.wraps, `top bar fits: ${JSON.stringify(s)}`);
        t.assert.ok(await page.locator(`${CONTROLS} [aria-label='Pane menu']`).isVisible(), "pane menu in the Read bar");
      } finally {
        await clean(t);
      }
    },
  },
];
