// T38a item 1 (kept: the version and passage buttons on a Bible tab). Both checks start from Study mode.

export default [

  // T47: the version is chosen from the Bible's tab.
  {
    row: "T47: one click on a Bible in the list swaps the version, and the text and the tab label change",
    shot: "t47-02-swapped.png",
    async run(t) {
      const { page } = t;
      await t.reset();
      await page.evaluate(() => { location.hash = "#passage/John.3"; });
      const study = page.locator(".topbar button", { hasText: /^Study$/ }).first();
      if ((await study.getAttribute("aria-pressed")) !== "true") await study.click();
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
];
