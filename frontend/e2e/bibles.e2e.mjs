// T38a item 1 (kept: the version and passage buttons on a Bible tab). Both checks start from Study mode.
// T107: Bible reading: centred text, continuous scrolling through chapters.

const scheme = async (t, which) => { await t.page.emulateMedia({ colorScheme: which }); await t.page.waitForTimeout(250); };

// openBible starts from a clean page with the passage open in the mode asked for, and waits until it has stopped loading chapters.
async function openBible(t, hash, mode = "Study") {
  const { page } = t;
  await t.reset();
  await page.evaluate((h) => { localStorage.removeItem("glossa.grid"); location.hash = h; }, hash);
  await page.reload();
  await page.waitForSelector(".grid-pane", { timeout: 15000 });
  await t.showMode(mode);
  await page.locator(".doc-bible .verse .vt:visible").first().waitFor({ timeout: 15000 });
  await t.settled();
}

// The pane's scrolling body (the shown Bible's), and the chapters loaded in it.
const SCROLLER = (page) => page.evaluateHandle(() => [...document.querySelectorAll(".grid-body")].find((e) => e.offsetParent && e.querySelector(".doc-bible")));
const chapters = (page) => page.evaluate(() => [...document.querySelectorAll(".doc-bible .bible-chunk")].filter((e) => e.offsetParent).map((e) => e.dataset.display));
const tabPassage = (page) => page.evaluate(() => document.querySelector(".grid-tab.on .grid-tab-pass-text")?.textContent ?? "");
// Where a chapter's top is, from the top of the pane's body.
const chapterTop = (page, name) => page.evaluate((name) => {
  const sc = [...document.querySelectorAll(".grid-body")].find((e) => e.offsetParent && e.querySelector(".doc-bible"));
  const c = [...sc.querySelectorAll(".bible-chunk")].find((e) => e.dataset.display === name);
  return c ? Math.round(c.getBoundingClientRect().top - sc.getBoundingClientRect().top) : null;
}, name);
// scrollToChapter puts a loaded chapter's top a little under the top of the pane, as a reader's scrolling would.
const scrollToChapter = (page, name, under = 10) => page.evaluate(([name, under]) => {
  const sc = [...document.querySelectorAll(".grid-body")].find((e) => e.offsetParent && e.querySelector(".doc-bible"));
  const c = [...sc.querySelectorAll(".bible-chunk")].find((e) => e.dataset.display === name);
  sc.scrollTop += c.getBoundingClientRect().top - sc.getBoundingClientRect().top - under;
}, [name, under]);
const waitPassage = (page, name) => page.waitForFunction((n) => document.querySelector(".grid-tab.on .grid-tab-pass-text")?.textContent === n, name, { timeout: 8000 });

// scrollToEnd scrolls to the end of a loaded chapter, as a reader would on the way to the next one.
const scrollToEnd = (page, name) => page.evaluate((name) => {
  const sc = [...document.querySelectorAll(".grid-body")].find((e) => e.offsetParent && e.querySelector(".doc-bible"));
  const c = [...sc.querySelectorAll(".bible-chunk")].find((e) => e.dataset.display === name);
  sc.scrollTop += c.getBoundingClientRect().bottom - sc.getBoundingClientRect().bottom + sc.clientHeight * 0.4;
}, name);
const waitChapter = (page, name) => page.waitForFunction((n) => [...document.querySelectorAll(".doc-bible .bible-chunk")].some((e) => e.offsetParent && e.dataset.display === n), name, { timeout: 8000 });

// How far the Bible text is from each side of its pane's body, past the body's padding (and past the scrollbar).
const margins = (page) => page.evaluate(() => {
  const sc = [...document.querySelectorAll(".grid-body")].find((e) => e.offsetParent && e.querySelector(".doc-bible"));
  const cs = getComputedStyle(sc);
  const l0 = sc.getBoundingClientRect().left + parseFloat(cs.paddingLeft);
  const r0 = sc.getBoundingClientRect().left + sc.clientWidth - parseFloat(cs.paddingRight);
  const r = sc.querySelector(".bible-text").getBoundingClientRect();
  return { left: Math.round(r.left - l0), right: Math.round(r0 - r.right), width: Math.round(r.width), room: Math.round(r0 - l0) };
});

export default [

  // T47: the version is chosen from the Bible's tab.
  {
    row: "T47: one click on a Bible in the list swaps the version, and the text and the tab label change",
    shot: "t47-02-swapped.png",
    async run(t) {
      const { page } = t;
      await t.reset();
      await page.evaluate(() => { location.hash = "#passage/John.3"; });
      await t.showMode("Study");
      const ver = page.locator(".grid-tab.on .grid-tab-ver:visible").first();
      await ver.waitFor({ timeout: 15000 });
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
      await t.shot();
    },
  },
  // Bug list 2: a click anywhere on a Bible tab that is not showing used to open its list of Bibles or books.
  {
    row: "A click anywhere on another Bible tab, or on one in another pane, only switches to it; the tab being shown still offers its Bibles and passages",
    shot: "bible-tab-switch.png",
    async run(t) {
      const { page } = t;
      await openBible(t, "#passage/John.3", "Study");
      await page.locator(".grid-tab.on").first().click({ button: "right" });
      await page.locator(".popover button", { hasText: "Duplicate" }).click();
      await page.waitForFunction(() => document.querySelectorAll(".grid-tab").length === 2, null, { timeout: 8000 });
      await t.settled();
      const popovers = () => page.locator(".popover:visible").count();
      const shown = () => page.evaluate(() => [...document.querySelectorAll(".grid-tab")].findIndex((e) => e.classList.contains("on")));
      // The start, middle and end of the tab's words, each from the other tab, by a click and by a double click.
      for (const clickCount of [1, 2]) for (const at of [0.08, 0.5, 0.75]) {
        const to = 1 - await shown();
        const box = await page.locator(".grid-tab").nth(to).boundingBox();
        await page.mouse.click(box.x + box.width * at, box.y + box.height / 2, { clickCount });
        await page.waitForTimeout(300);
        t.assert.equal(await shown(), to, `it switched (at ${at}, ${clickCount} clicks)`);
        t.assert.equal(await popovers(), 0, `no list opened (at ${at}, ${clickCount} clicks)`);
        t.assert.equal(await page.getByRole("button", { name: "Not now" }).count(), 0, `interlinear was not asked for (at ${at}, ${clickCount} clicks)`);
      }
      await t.shot();
      // The tab in another pane: the first click only goes there, the next one opens the list.
      const body = await page.locator(".grid-pane").boundingBox();
      await page.locator(".grid-tab.on .grid-tab-btn").dragTo(page.locator(".grid-pane"), { targetPosition: { x: body.width - 12, y: body.height / 2 } });
      await page.waitForFunction(() => document.querySelectorAll(".grid-pane").length === 2, null, { timeout: 8000 });
      await t.settled();
      for (const control of [".grid-tab-ver", ".grid-tab-pass"]) {
        const pane = page.locator(".grid-pane:not(.selected)");
        const id = await pane.getAttribute("data-pane");
        const b = page.locator(`.grid-pane[data-pane="${id}"] .grid-tab.on ${control}`);
        await b.click();
        await page.waitForTimeout(300);
        t.assert.equal(await popovers(), 0, `${control} in the other pane only goes there`);
        await page.waitForTimeout(400); // past the double-click time
        await b.click();
        await page.locator(".popover").waitFor({ timeout: 5000 });
        await page.keyboard.press("Escape");
        await page.locator(".popover").waitFor({ state: "detached", timeout: 5000 });
      }
    },
  },
  // T59: the book and chapter are chosen from the Bible's tab, beside the version.
  {
    row: "T59: a Bible tab has a passage button that opens the books under the tab; a book then a chapter opens it and the tab label changes",
    shot: "t59-01-passage-chooser-1536x816.png",
    async run(t) {
      const { page } = t;
      await t.app.resize(1536, 816);
      // Its own start: John 3 in Study (the check before it, or a run that filters it out, must not matter).
      await openBible(t, "#passage/John.3", "Study");
      const pass = page.locator(".grid-tab.on .grid-tab-pass:visible").first();
      await pass.waitFor({ timeout: 10000 });
      t.assert.equal(await page.locator(".grid-tab button button").count(), 0, "no button inside a button");
      t.assert.equal(await pass.getAttribute("aria-haspopup"), "dialog");
      t.assert.equal(await pass.getAttribute("aria-expanded"), "false");
      t.assert.equal(await pass.getAttribute("aria-label"), "Change passage (John 3)");
      t.assert.match(await pass.getAttribute("title"), /Alt\+↑/, "the button's hint names the key");
      t.assert.equal(await page.locator(".place-input:visible").count(), 0, "Study has no place box: the tab chooses the passage");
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
  // T107: the text sat against the left edge of a Study pane; it is centred in every pane and mode.
  {
    row: "T107: the Bible text is centred in Study and in Read, at 1536x816 and 900x700, light and dark; a wide-text setting and notes keep their place",
    shot: "t107-centred-study-1536-light.png",
    async run(t) {
      const { page } = t;
      for (const [mode, w, h] of [["Study", 1536, 816], ["Reader", 1536, 816], ["Study", 900, 700], ["Reader", 900, 700]]) {
        await t.app.resize(w, h);
        await openBible(t, "#passage/John.3", mode);
        for (const sch of ["light", "dark"]) {
          await scheme(t, sch);
          const m = await margins(page);
          t.assert.ok(Math.abs(m.left - m.right) <= 2, `${mode} ${w}x${h} ${sch}: equal space each side (${m.left} | ${m.right})`);
          if (m.room > 760) t.assert.ok(m.left > 20 && m.width <= 46 * 16 + 1, `${mode} ${w}x${h}: a column in the middle (${JSON.stringify(m)})`);
          await t.shot(`t107-centred-${mode.toLowerCase()}-${w}-${sch}.png`);
        }
      }
      // The reading-width setting still lets the text fill the pane.
      await t.app.resize(1536, 816);
      await openBible(t, "#passage/John.3", "Study");
      await page.evaluate(() => { document.querySelector(".reader").dataset.width = "wide"; });
      const wide = await margins(page);
      t.assert.ok(wide.width > 46 * 16 + 40 && wide.left <= 2, `wide text fills the pane: ${JSON.stringify(wide)}`);
      await page.evaluate(() => { delete document.querySelector(".reader").dataset.width; });
      // Notes: a note in a pane is a page in the middle too.
      await page.locator(".grid-pane:visible .grid-plus").first().click();
      await page.locator(".popover .newtab-menu-item", { hasText: /^New note$/ }).first().click();
      await page.locator(".doc-note .doc-page").first().waitFor({ timeout: 10000 });
      await t.settled();
      const note = await page.evaluate(() => {
        const sc = [...document.querySelectorAll(".grid-body")].find((e) => e.offsetParent && e.querySelector(".doc-note"));
        const cs = getComputedStyle(sc);
        const l0 = sc.getBoundingClientRect().left + parseFloat(cs.paddingLeft);
        const r0 = sc.getBoundingClientRect().left + sc.clientWidth - parseFloat(cs.paddingRight);
        const r = sc.querySelector(".doc-page").getBoundingClientRect();
        return { left: Math.round(r.left - l0), right: Math.round(r0 - r.right) };
      });
      t.assert.ok(Math.abs(note.left - note.right) <= 2, `a note page is centred (${note.left} | ${note.right})`);
      await page.locator(".grid-tab.on .grid-tab-close:visible").first().click();
    },
  },
  // T107: a Bible pane reads on from chapter to chapter.
  {
    row: "T107: scrolling past the end of John 1 loads John 2 and back, the tab's passage follows, nothing jumps, Alt+arrows and the chooser still jump, far chapters are unloaded",
    shot: "t107-scroll-1536.png",
    timeout: 120000,
    async run(t) {
      const { page } = t;
      await t.app.resize(1536, 816);
      await openBible(t, "#passage/John.1", "Study");
      // The chapter before is loaded as the pane is opened, and John 1 stays where it was asked for.
      let have = await chapters(page);
      t.assert.ok(have.includes("John 1") && have.includes("Luke 24"), `the chapter before John 1 is loaded: ${have}`);
      t.assert.equal(await tabPassage(page), "John 1");
      const top = await chapterTop(page, "John 1");
      t.assert.ok(top >= -2 && top < 40, `John 1 is at the top of the pane though Luke 24 was added above it (${top})`);
      t.assert.equal(await page.locator(".doc-bible .bible-text h3.chapter:visible").first().textContent(), "Luke 24", "the chapters are in order, with a heading each");
      // Near the end of John 1 the next chapter is loaded; on into John 2 and the tab follows.
      await scrollToEnd(page, "John 1");
      await waitChapter(page, "John 2");
      await t.settled();
      await scrollToChapter(page, "John 2", 10);
      await waitPassage(page, "John 2");
      t.assert.equal(await page.locator(".grid-tab.on .grid-tab-btn").first().getAttribute("aria-label").then((x) => /John 2$/.test(x)), true, "the tab's label follows");
      await t.shot("t107-scroll-1536.png");
      // And back.
      await scrollToChapter(page, "John 1", 10);
      await waitPassage(page, "John 1");
      // Nothing moves when a chapter is added above what is being read.
      await t.settled();
      await scrollToChapter(page, "John 2", 10);
      await waitPassage(page, "John 2");
      await t.settled();
      const before = await page.evaluate(() => {
        const sc = [...document.querySelectorAll(".grid-body")].find((e) => e.offsetParent && e.querySelector(".doc-bible"));
        const v = [...sc.querySelectorAll(".verse")].find((e) => e.getBoundingClientRect().top > sc.getBoundingClientRect().top + 60);
        window.__keep = v;
        return v.getBoundingClientRect().top - sc.getBoundingClientRect().top;
      });
      await scrollToChapter(page, "John 2", 10);
      await page.waitForTimeout(400);
      const after = await page.evaluate(() => {
        const sc = [...document.querySelectorAll(".grid-body")].find((e) => e.offsetParent && e.querySelector(".doc-bible"));
        return window.__keep.isConnected ? window.__keep.getBoundingClientRect().top - sc.getBoundingClientRect().top : null;
      });
      t.assert.ok(after !== null && Math.abs(after - before) < 14, `the verse being read stayed (${before} -> ${after})`);
      // Alt+→ and the chooser still jump, to the top of the chapter.
      await scrollToChapter(page, "John 1", 10);
      await waitPassage(page, "John 1");
      await t.settled();
      await page.locator(".doc-bible .bible-text").first().focus();
      await page.keyboard.press("Alt+ArrowRight");
      await waitPassage(page, "John 2");
      await t.settled();
      let at = await chapterTop(page, "John 2");
      t.assert.ok(at >= -2 && at < 40, `Alt+→ went to the top of John 2 (${at})`);
      await page.keyboard.press("Alt+ArrowLeft");
      await waitPassage(page, "John 1");
      await t.settled();
      await page.locator(".grid-tab.on .grid-tab-pass:visible").click();
      const pop = page.locator(".popover");
      await pop.locator("input[aria-label='Type a passage']").fill("John 5");
      await page.keyboard.press("Enter");
      await waitPassage(page, "John 5");
      await t.settled();
      at = await chapterTop(page, "John 5");
      t.assert.ok(at >= -2 && at < 40, `the chooser went to the top of John 5 (${at})`);
      // Reading on from John 5 to John 9 by scrolling: chapters far behind are unloaded.
      const sc = await SCROLLER(page);
      let most = 0;
      for (let i = 0; i < 400 && (await tabPassage(page)) !== "John 9"; i++) {
        await sc.evaluate((e) => e.scrollBy(0, e.clientHeight * 0.7));
        await page.waitForTimeout(70);
        most = Math.max(most, (await chapters(page)).length);
      }
      t.assert.equal(await tabPassage(page), "John 9", "reading got to John 9");
      await t.settled();
      have = await chapters(page);
      t.assert.ok(most <= 14, `at most ${most} chapters were loaded together`);
      t.assert.ok(!have.includes("John 4") && !have.includes("John 5"), `chapters far behind were unloaded: ${have}`);
      t.assert.ok(have.includes("John 9") && have.includes("John 10"), `and the ones around the reading are there: ${have}`);
    },
  },
  {
    row: "T107: highlights, verse links and the place box work in the chapters added by scrolling; Read mode follows the chapter in its place box",
    shot: "t107-scroll-read-900.png",
    timeout: 90000,
    async run(t) {
      const { page, app } = t;
      const made = await app.run("highlight.create", { verse_start: 43002001, verse_end: 43002001, style: "green" });
      try {
        await t.app.resize(900, 700);
        await openBible(t, "#passage/John.1", "Reader");
        await scrollToEnd(page, "John 1");
        await waitChapter(page, "John 2");
        const mark = page.locator(`.doc-bible .verse[data-base="43002001"]`).first();
        await mark.waitFor({ timeout: 10000 });
        t.assert.ok(await mark.evaluate((e) => e.classList.contains("hl-green")), "the highlight on John 2:1 is drawn in the chapter that was added");
        // The place box follows the chapter at the top.
        await scrollToChapter(page, "John 2", 10);
        await page.waitForFunction(() => document.querySelector(".place-input")?.value === "John 2", null, { timeout: 8000 });
        await t.shot("t107-scroll-read-900.png");
        // A verse number selects a verse in the added chapter.
        await page.locator(`.doc-bible .verse[data-base="43002002"] .vnum`).first().click();
        t.assert.ok(await page.locator(`.doc-bible .verse[data-base="43002002"].picked`).count() === 1, "a verse in the added chapter can be picked");
        await page.keyboard.press("Escape");
      } finally {
        if (made?.id) await app.run("highlight.delete", { id: made.id }).catch(() => {});
        await t.app.resize(1480, 950).catch(() => {});
      }
    },
  },
];
