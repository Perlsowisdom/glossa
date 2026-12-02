// T58: spell checking in writing fields, and the "Check spelling" setting that turns it off.
const spell = (t, sel) => t.page.locator(sel).first().getAttribute("spellcheck");

export default [
  {
    row: "Spell check: note and sermon text and titles carry spellcheck, Settings -> Writing turns it off and on",
    shot: "sp-01-spellcheck.png",
    async run(t) {
      const { page, assert } = t;
      await t.openNote("Teh quick fox.");
      assert.equal(await spell(t, ".note-page .rich-text[contenteditable=true]"), "true");
      assert.equal(await spell(t, ".note-page .page-title"), "true");
      await t.openSermon("Teh quick fox.");
      assert.equal(await spell(t, ".sermon-layout .rich-text[contenteditable=true]"), "true");
      await page.evaluate(() => { location.hash = "#settings/writing"; });
      const sw = page.getByRole("switch", { name: "Check spelling" });
      await sw.waitFor();
      assert.equal(await sw.isChecked(), true);
      await t.shot();
      await sw.click();
      assert.equal(await page.evaluate(() => localStorage.getItem("glossa.spellcheck")), "0");
      await t.openNote("Teh quick fox.");
      assert.equal(await spell(t, ".note-page .rich-text[contenteditable=true]"), "false");
      assert.equal(await spell(t, ".note-page .page-title"), "false");
      // Turning it back on reaches a page that is already open.
      await page.evaluate(() => { location.hash = "#settings/writing"; });
      await page.getByRole("switch", { name: "Check spelling" }).click();
      assert.equal(await page.evaluate(() => localStorage.getItem("glossa.spellcheck")), null);
      assert.equal(await page.evaluate(() => [...document.querySelectorAll("[data-prose]")].every((e) => e.getAttribute("spellcheck") === "true")), true);
    },
  },
];
