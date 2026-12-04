// T57a: a book's highlights go out to one .annotation file and come back. The check exports them, removes one, imports
// the file (reading the summary and answering yes once) and the removed highlight is there again, in the same place.
// The file dialogs are the system's own, so the check answers them with paths in the copied library's folder.

import { existsSync, readFileSync, rmSync } from "node:fs";
import { dirname, join } from "node:path";
import { addBooks, closeBooks, openFromLibrary } from "./book.e2e.mjs";

const EPUB_TITLE = "E2E Test Book";
const FIRST = "The first words of chapter 1: all things work together for good.";
const WORDS_1 = "all things work together for good";
const PARA_4 = "Paragraph 1 of this chapter speaks of grace and mercy, and of the hope that does not disappoint (Romans 5:5).";
const WORDS_2 = "grace and mercy";

const dialogs = (t, save, open) => t.page.evaluate(([s, o]) => {
  window.go.main.App.SaveFile = async () => s;
  window.go.main.App.PickFile = async () => o;
}, [save, open]);

export default [
  {
    row: "Highlights: export a book's highlights, remove one, import the file and it comes back",
    shot: "t57a-01-import-summary.png",
    async run(t) {
      const { page, app } = t;
      const books = await addBooks(t);
      const id = books.epub.id;
      const file = join(dirname(app.library), "hl-exchange.annotation");
      rmSync(file, { force: true });
      for (const h of await app.run("highlight.list", { item_id: id })) await app.run("highlight.delete", { id: h.id });
      const mark = (para, text, style, within) => app.run("highlight.create", { item_id: id, style,
        locator: { section: 1, para, offset: within.indexOf(text), end_para: para, end_offset: within.indexOf(text) + text.length, text } });
      await mark(2, WORDS_1, "green-underline", FIRST);
      await mark(4, WORDS_2, "orange-outline", PARA_4);
      const before = (await app.run("highlight.list", { item_id: id })).map((h) => [h.style, h.text, h.locator.para, h.locator.offset, h.locator.end_offset]);
      t.assert.equal(before.length, 2);

      await openFromLibrary(t, EPUB_TITLE, "Read");
      await page.locator(".doc-book:visible .book-text p", { hasText: "The first words of chapter 1" }).first().waitFor({ timeout: 15000 });
      await t.settled();
      if (!(await page.locator("#rightbar").isVisible().catch(() => false))) await page.keyboard.press("Control+.");
      await page.locator("#rightbar [role=tab]", { hasText: "Highlights" }).click();
      await page.locator("#rightbar .hl-row", { hasText: WORDS_2 }).first().waitFor({ timeout: 10000 });

      // Export: one file, with both highlights, each with its words, place, colour and look.
      await dialogs(t, file, "");
      await page.locator("#rightbar button", { hasText: "Export highlights" }).click();
      await page.locator("#rightbar .msg.ok").waitFor({ timeout: 10000 });
      t.assert.ok(existsSync(file), "the file was written");
      const set = JSON.parse(readFileSync(file, "utf8"));
      t.assert.equal(set.type, "AnnotationSet");
      t.assert.equal(set.items.length, 2);
      t.assert.deepEqual(set.items.map((a) => a.target.selector.find((s) => s.type === "TextQuoteSelector").exact).sort(), [WORDS_2, WORDS_1].sort());
      t.assert.ok(set.items.every((a) => a.target.selector.some((s) => s.type === "EPUBCFISelector")), "each has a CFI");

      // Remove one, from the list, and see it go.
      const gone = (await app.run("highlight.list", { item_id: id })).find((h) => h.text === WORDS_2);
      await app.run("highlight.delete", { id: gone.id });
      t.assert.equal((await app.run("highlight.list", { item_id: id })).length, 1);

      // Import: the summary says what will be added, and asks once.
      await dialogs(t, "", file);
      await page.locator("#rightbar button", { hasText: "Import highlights" }).click();
      const dlg = page.locator("dialog.confirm");
      await dlg.waitFor({ timeout: 10000 });
      t.assert.ok((await dlg.innerText()).includes("1 highlight would be added"), await dlg.innerText());
      await t.shot("t57a-01-import-summary.png");
      await dlg.locator("button", { hasText: /^Import$/ }).click();
      await page.locator("#rightbar .msg.ok").filter({ hasText: "added" }).waitFor({ timeout: 10000 });

      const after = (await app.run("highlight.list", { item_id: id })).map((h) => [h.style, h.text, h.locator.para, h.locator.offset, h.locator.end_offset]);
      t.assert.deepEqual(after.sort(), before.sort());
      await page.locator("#rightbar .hl-row", { hasText: WORDS_2 }).first().waitFor({ timeout: 10000 });

      // The marking toolbar with the new colour and looks, for the screenshot (not part of what is checked).
      try {
        await page.locator(".doc-book:visible .book-text p", { hasText: "Paragraph 3 of this chapter" }).first().click({ clickCount: 3 });
        await page.locator(".mark-bar").waitFor({ timeout: 5000 });
        await t.shot("t57a-02-marking-toolbar.png");
        await page.keyboard.press("Escape");
      } catch (e) {
        t.note = `no toolbar screenshot: ${String(e.message).split("\n")[0]}`;
      }
      rmSync(file, { force: true });
      await closeBooks(t);
    },
  },
];
