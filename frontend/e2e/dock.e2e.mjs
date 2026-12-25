// T105: a Menu button at the top of the rail, and Dock to side. Docking makes the window a narrow strip at a screen edge
// (about 360 px) with the notes strip inside; Back to the full window restores the size. Runs in the real app on the
// scratch library; only the window's size is looked at, never other windows.

const size = (page) => page.evaluate(async () => { const s = await window.runtime.WindowGetSize(); return { w: s.w, h: s.h }; });
const menuEntry = (page, name) => page.locator(".app-menu .menu-entry", { hasText: name }).first();

export default [
  {
    row: "T105: the Menu button opens Window, View and Document entries; arrows move, Esc closes and the focus goes back to the button",
    shot: "t105-menu.png",
    async run(t) {
      const { page } = t;
      await t.reset();
      await page.evaluate(() => { location.hash = "#reader"; });
      await page.reload();
      await page.waitForSelector(".rail-menu", { timeout: 15000 });
      const names = await page.evaluate(() => [...document.querySelectorAll(".rail-top > .rail-item")].filter((e) => !e.hidden).map((e) => e.textContent.trim()));
      t.assert.deepEqual(names, ["Search", "Library", "Reader", "Study", "Documents"], "the places list is unchanged");
      await page.locator(".rail-menu").click();
      await page.locator(".app-menu").waitFor();
      for (const name of ["Dock to side", "Keep on top", "Rail expanded", "Hide the rail automatically", "Print or save", "Passage report", "Settings", "Commands", "Help"]) {
        t.assert.equal(await menuEntry(page, name).count(), 1, `${name} is in the menu`);
      }
      await page.keyboard.press("ArrowDown");
      const focused = await page.evaluate(() => document.activeElement?.textContent ?? "");
      t.assert.ok(focused.includes("Keep on top"), "an arrow key moves from Dock to side to the next entry");
      await t.shot();
      await page.keyboard.press("Escape");
      t.assert.equal(await page.locator(".app-menu").count(), 0, "Esc closes the menu");
      t.assert.equal(await page.evaluate(() => document.activeElement?.classList.contains("rail-menu")), true, "focus is back on the Menu button");
    },
  },
  {
    row: "T105: Menu, Dock to side, Right edge makes a narrow strip with the notes in it; Back to the full window restores the size",
    shot: "t105-dock.png",
    async run(t) {
      const { page } = t;
      await t.reset();
      await page.evaluate(() => { location.hash = "#reader"; });
      await page.reload();
      await page.waitForSelector(".rail-menu", { timeout: 15000 });
      const before = await size(page);
      await page.locator(".rail-menu").click();
      await menuEntry(page, "Dock to side").click();
      await menuEntry(page, "Right edge").click();
      await page.locator(".dock-strip").waitFor({ timeout: 10000 });
      await page.waitForFunction(async () => (await window.runtime.WindowGetSize()).w < 500, null, { timeout: 10000 });
      const docked = await size(page);
      t.assert.ok(docked.w >= 300 && docked.w <= 420, `the window is narrow (${docked.w})`);
      t.assert.ok(docked.h > 400, `and tall (${docked.h})`);
      t.assert.equal(await page.evaluate(() => window.go.main.App.Docked()), "right");
      t.assert.equal(await page.locator(".rail").isVisible(), false, "the rail is hidden while docked");
      t.assert.equal(await page.locator(".dock-strip select.dock-pick").count(), 1, "the note picker is there");
      await t.shot();
      await page.locator(".dock-head button[aria-label='Back to the full window']").click();
      await page.waitForFunction(async (w) => (await window.runtime.WindowGetSize()).w >= w - 20, before.w, { timeout: 10000 });
      const after = await size(page);
      t.assert.ok(Math.abs(after.w - before.w) <= 20 && Math.abs(after.h - before.h) <= 20, `size is back (${before.w}x${before.h} -> ${after.w}x${after.h})`);
      t.assert.equal(await page.locator(".dock-strip").count(), 0, "the strip is gone");
      t.assert.equal(await page.locator(".rail").isVisible(), true, "the rail is back");
      t.assert.equal(await page.evaluate(() => window.go.main.App.Docked()), "");
    },
  },
];
