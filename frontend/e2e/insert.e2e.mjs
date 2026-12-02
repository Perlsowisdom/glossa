// docs/editor-behaviour.md, "Inserting Bible text, references and highlights", in the real app.

async function insertMenu(t, label) {
  await t.page.click(`${t.root} [data-tool=insert]`);
  const menu = t.page.locator(".popover .insert-menu");
  await menu.waitFor();
  await menu.locator("button", { hasText: label }).click();
}

// typeInPopover types into the popover that has just opened and waits for it to settle.
async function inPopover(t, text) {
  const input = t.page.locator(".popover input").first();
  await input.waitFor();
  await t.page.keyboard.type(text, { delay: 15 });
}

const chips = (t) => t.editor().locator(".ref-chip");

// drag drags with the mouse, as a person does: press on the source, move over the target, let go.
// readMode shows the Reader in Read mode (an earlier check may have left the Study grid on a note).
async function readMode(page, hash) {
  await page.evaluate((h) => { location.hash = h; }, hash);
  await page.locator(".shell button, header button", { hasText: /^Read$/ }).first().click();
  await page.waitForSelector(".verse .vnum", { timeout: 10000 });
}

async function drag(page, from, to) {
  await from.scrollIntoViewIfNeeded().catch(() => {});
  // Lists redraw as they load; wait until the source stays put.
  let a = null;
  for (let i = 0; i < 20 && !a; i++) {
    await page.waitForTimeout(250);
    a = await from.boundingBox().catch(() => null);
  }
  const b = await to.boundingBox();
  await page.mouse.move(a.x + a.width / 2, a.y + Math.min(a.height / 2, 12));
  await page.mouse.down();
  await page.mouse.move(a.x + a.width / 2 + 8, a.y + 8, { steps: 3 });
  await page.mouse.move(b.x + 30, b.y + 15, { steps: 8 });
  await page.mouse.up();
}

export default [
  {
    row: "Verse reference: a linked chip that opens the passage in the Study grid",
    shot: "in-02-verse-ref.png",
    async run(t) {
      const n = await t.openNote("", "Verse chip");
      await t.focusEnd();
      await t.type("Read ");
      await insertMenu(t, "Verse reference");
      await inPopover(t, "Rom 8:28");
      await t.page.waitForSelector(".popover .ref-note.ok");
      await t.press("Enter");
      await chips(t).first().waitFor();
      t.assert.equal(await chips(t).first().getAttribute("data-href"), "#passage/Rom.8.28");
      t.assert.ok((await chips(t).first().textContent()).includes("Romans 8:28"));
      t.assert.ok((await t.editor().getAttribute("class")).includes("rich-text"));
      t.assert.equal(await t.saved(), "Read [Romans 8:28](#passage/Rom.8.28) ");
      await t.shot();
      // Reopened, it is still a chip.
      await t.page.evaluate(() => { location.hash = "#reader"; });
      await t.page.waitForTimeout(300);
      await t.page.evaluate((id) => { location.hash = `#notes/note/${id}`; }, n.id);
      await t.current(".note-page");
      await t.page.locator("[data-e2e=current] .rich-text .ref-chip").click();
      await t.page.waitForFunction(() => location.hash.startsWith("#reader") && !!document.querySelector(".study-grid, .grid-body"), null, { timeout: 8000 });
      await t.page.waitForTimeout(800);
      const places = await t.page.locator("input").evaluateAll((els) => els.filter((e) => e.offsetParent).map((e) => e.value));
      t.assert.ok(places.some((v) => /Romans 8/.test(v)), `the Study grid shows Romans 8 (place boxes: ${places})`);
      await t.shot("in-02b-verse-ref-opened.png");
    },
  },
];
