// T70, from the user's bug list of 9 December 2026: N1 to N3 (notes and folders), S1 and S2 (Study shortcuts),
// R1 (Focus for a note) and R2 (the title on the path line). Each check types into the real app on the scratch library.

import { openNoteInStudy } from "./layout.e2e.mjs";

const goNotes = async (t, hash = "#notes") => {
  await t.page.evaluate((h) => { location.hash = h; }, hash);
  await t.page.waitForSelector(".work-view:visible .work-cards", { timeout: 10000 });
  await t.settled();
};
const cardTitles = (page) => page.locator(".work-view:visible .work-card .card-title").allTextContents();
const folderChip = (t) => t.page.locator(`${t.root} .chip-folder`);
const both = async (t, name, fn) => {
  for (const scheme of ["light", "dark"]) {
    await t.page.emulateMedia({ colorScheme: scheme });
    await t.page.waitForTimeout(250);
    await fn(scheme);
    await t.app.shot(`t70-${name}-${scheme}.png`);
  }
  await t.page.emulateMedia({ colorScheme: null });
};
// study makes sure the Reader is in Study mode and shows the grid.
async function study(t) {
  const { page } = t;
  await page.evaluate(() => { location.hash = "#study"; });
  await t.showMode("Study");
  await page.waitForSelector(".grid-pane", { timeout: 10000 });
}
const tabNames = (page) => page.locator(".grid-pane:visible .grid-tab-btn").allTextContents();

export default [
  {
    row: "T70 N1 to N3: a folder can be made from a note and files it, All notes shows every note each time, and a note taken out of a folder leaves it in every open page and after a restart",
    shot: "t70-notes.png",
    async run(t) {
      const { page, app } = t;

      // N1: from inside the note, the folder control offers New folder…, which makes the folder and files the note in it.
      const n1 = await t.openNote("Body of the first note.", "N1 note");
      await folderChip(t).click();
      await page.locator(".move-pop button", { hasText: "New folder" }).click();
      const name = page.locator(".new-folder-name");
      await name.waitFor();
      await both(t, "newfolder", async () => {});
      await name.fill("N1 folder");
      await page.keyboard.press("Enter");
      await page.waitForFunction((root) => document.querySelector(`${root} .chip-folder`)?.textContent?.includes("N1 folder"), t.root, { timeout: 8000 });
      const made = (await app.run("folder.list", {})).find((f) => f.name === "N1 folder");
      t.assert.ok(made, "the folder exists");
      t.assert.equal((await app.run("note.get", { id: n1.id })).folder_id, made.id);
      t.assert.ok((await page.locator(".work-side .folder-row", { hasText: "N1 folder" }).count()) === 1, "the folders column lists it");

      // N2: with a folder open, All notes shows all of them again, every time.
      const outside = await app.run("note.create", { title: "N2 outside", body: "x" });
      await goNotes(t, `#notes/folder/${made.id}`);
      t.assert.deepEqual(await cardTitles(page), ["N1 note"]);
      for (let i = 0; i < 3; i++) {
        await page.locator(".work-side .work-link", { hasText: "All notes" }).click();
        await page.waitForFunction(() => document.querySelectorAll(".work-view:not([hidden]) .work-card").length > 1, null, { timeout: 8000 });
        t.assert.ok((await cardTitles(page)).includes("N2 outside"), `All notes shows every note (round ${i + 1})`);
        await page.locator(".work-side .folder-row", { hasText: "N1 folder" }).locator(".work-link").click();
        await page.waitForFunction(() => document.querySelectorAll(".work-view:not([hidden]) .work-card").length === 1, null, { timeout: 8000 });
      }
      await app.run("note.delete", { id: outside.id });

      // N3: the note is open in a Study tab and on its page in Documents; taking it out of its folder updates both at once.
      await openNoteInStudy(t, n1.id, "N1 note");
      const studyChip = page.locator(".reader .note-page .chip-folder");
      t.assert.ok((await studyChip.first().textContent()).includes("N1 folder"));
      await page.evaluate((id) => { location.hash = `#notes/note/${id}`; }, n1.id);
      await t.current(".work-page .note-page");
      await folderChip(t).click();
      await page.locator(".move-pop .move-target", { hasText: "No folder" }).click();
      await page.waitForFunction((root) => document.querySelector(`${root} .chip-folder`)?.textContent?.includes("No folder"), t.root, { timeout: 8000 });
      t.assert.ok(!(await page.locator(`${t.root} .crumb-path`).textContent()).includes("N1 folder"), "the crumbs on its page follow");
      await page.waitForFunction(() => document.querySelector(".reader .note-page .chip-folder")?.textContent?.includes("No folder"), null, { timeout: 8000 });
      t.assert.ok(!(await page.locator(".reader .note-page .crumb-path").first().textContent()).includes("N1 folder"), "the Study tab follows too");
      // the menu now starts from where the note is: filing it back in the folder is offered
      await folderChip(t).click();
      t.assert.equal(await page.locator(".move-pop .move-target", { hasText: "N1 folder" }).isDisabled(), false);
      await page.keyboard.press("Escape");
      await page.locator(`${t.root} .crumb-back`).click();
      await goNotes(t, `#notes/folder/${made.id}`);
      t.assert.deepEqual(await cardTitles(page), []);
      t.assert.equal((await page.locator(".work-side .folder-row", { hasText: "N1 folder" }).locator(".count").first().textContent()).trim(), "0");
      // and after a restart
      t.assert.equal((await app.run("note.get", { id: n1.id })).folder_id ?? "", "");
      await app.restart();
      await app.page.waitForSelector(".shell", { timeout: 30000 });
      await app.page.evaluate((h) => { location.hash = h; }, `#notes/folder/${made.id}`);
      await app.page.waitForSelector(".work-view:visible .work-empty, .work-view:visible .work-card", { timeout: 15000 });
      t.assert.equal(await app.page.locator(".work-view:visible .work-card").count(), 0, "the note is not in the folder after a restart");
      await app.page.evaluate(() => { location.hash = "#notes"; });
      await app.page.waitForFunction((title) => [...document.querySelectorAll(".work-view:not([hidden]) .card-title")].some((e) => e.textContent === title), "N1 note", { timeout: 10000 });
    },
  },
  {
    row: "T70 S1 and S2: Ctrl+Shift+T brings back the last closed tab to its pane and place, Ctrl+T opens the New tab page",
    shot: "t70-tabs.png",
    async run(t) {
      const { page, app } = t;
      await t.reset();
      const ids = [];
      for (const title of ["Tab alpha", "Tab beta", "Tab gamma"]) {
        const n = await app.run("note.create", { title, body: "x" });
        ids.push(n.id);
        await openNoteInStudy(t, n.id, title);
      }
      await study(t);
      const before = await tabNames(page);
      t.assert.deepEqual(before.filter((x) => x.startsWith("Tab ")), ["Tab alpha", "Tab beta", "Tab gamma"]);
      const beta = page.locator(".grid-pane:visible .grid-tab", { hasText: "Tab beta" });
      await beta.hover();
      await beta.locator(".grid-tab-close").click();
      t.assert.ok(!(await tabNames(page)).includes("Tab beta"));
      await page.keyboard.press("Control+Shift+T");
      await page.waitForFunction(() => [...document.querySelectorAll(".grid-pane .grid-tab-btn")].some((b) => b.textContent === "Tab beta"), null, { timeout: 5000 });
      t.assert.deepEqual(await tabNames(page), before, "back at the same place");
      t.assert.equal(await page.locator(".grid-pane:visible .grid-tab.on").textContent(), "Tab beta");
      // nothing left to reopen: nothing happens
      await page.keyboard.press("Control+Shift+T");
      t.assert.deepEqual(await tabNames(page), before);
      // Ctrl+T opens a New tab page (T77) in the pane, listing what the + menu offers
      await page.keyboard.press("Control+T");
      await page.locator(".grid-pane:visible .doc-newtab").waitFor({ timeout: 5000 });
      t.assert.deepEqual(await page.locator(".doc-newtab:visible .newtab-link").allTextContents(), ["Bible", "Book from your library…", "Library browser", "Documents browser", "New note"]);
      await page.locator(".doc-newtab:visible .newtab-link", { hasText: "New note" }).click();
      await page.locator(".grid-pane:visible .doc-note").waitFor({ timeout: 5000 });
      t.assert.equal((await tabNames(page)).length, before.length + 1, "the page became the note, in the same tab");
      for (const id of ids) await app.run("note.delete", { id });
    },
  },
  {
    row: "T70 R1 / T103: for a note the Reader is Focus: only the note shows, still editable, the rail slides in from the left edge or Alt+0 and Esc puts it away, Esc then leaves; a Bible keeps Read",
    shot: "t70-focus.png",
    async run(t) {
      const { page, app } = t;
      await t.reset();
      const n = await app.run("note.create", { title: "Focus note", body: "Some words.", tags: [] });
      await openNoteInStudy(t, n.id, "Focus note");
      await study(t);
      const railRight = () => page.evaluate(() => document.querySelector(".rail").getBoundingClientRect().right);
      t.assert.equal(await page.locator(".leave-focus").count(), 0, "there is no Leave Focus button");
      t.assert.equal(await page.locator(".shell[data-focus]").count(), 0, "Study never focuses");
      // a Bible in the Reader is Read: no Focus
      await page.locator(".grid-pane:visible .grid-tab-btn", { hasText: /^(?!Focus note)/ }).first().click();
      await t.showMode("Reader");
      t.assert.equal(await page.locator(".shell[data-focus]").count(), 0, "a Bible keeps Read");
      await t.showMode("Study");
      // a note in the Reader is Focus
      await page.locator(".grid-pane:visible .grid-tab-btn", { hasText: "Focus note" }).click();
      await t.showMode("Reader");
      await page.waitForSelector(".shell[data-focus]");
      t.assert.equal(await page.locator(".leave-focus").count(), 0, "no Leave Focus button in Focus");
      for (const sel of [".rightbar", ".right-rail"]) t.assert.equal(await page.locator(sel).first().isVisible(), false, `${sel} is hidden`);
      await page.waitForFunction(() => document.querySelector(".rail").getBoundingClientRect().right <= 0, null, { timeout: 3000 }).catch(() => {});
      t.assert.ok((await railRight()) <= 0, "the rail is hidden, off the left edge");
      t.assert.equal(await page.evaluate(() => document.querySelector("main").getBoundingClientRect().left), 0, "the text uses the full width");
      t.assert.equal(await page.locator(".grid-pane:visible").count(), 1);
      t.assert.equal(await page.locator(".grid-bar:visible").count(), 0);
      await t.current(".note-page");
      await t.focusEnd();
      await t.type(" More typed in Focus.");
      t.assert.ok((await t.blocks())[0].text.endsWith("More typed in Focus."), "the note is still editable");
      await both(t, "focus", async () => {});
      // the pointer at the left edge slides the rail in over the text; Esc puts it away and stays in Focus
      await page.mouse.move(400, 300);
      await page.mouse.move(2, 300);
      await page.waitForSelector(".shell.peek");
      await page.waitForFunction(() => document.querySelector(".rail").getBoundingClientRect().right > 40);
      await page.keyboard.press("Escape");
      await page.waitForFunction(() => !document.querySelector(".shell.peek"));
      t.assert.equal(await page.locator(".shell[data-focus]").count(), 1, "Esc with the rail showing only hides it");
      // Alt+0 brings it in too, and Esc with the keyboard on the rail hides it again
      await page.keyboard.press("Alt+0");
      await page.waitForSelector(".shell.peek");
      await page.keyboard.press("Escape");
      await page.waitForFunction(() => !document.querySelector(".shell.peek"));
      t.assert.equal(await page.locator(".shell[data-focus]").count(), 1);
      // Esc with the rail hidden leaves Focus, to Study
      await page.mouse.move(400, 300);
      await page.keyboard.press("Escape");
      await page.waitForFunction(() => !document.querySelector(".shell[data-focus]"));
      t.assert.equal(await page.locator(".rail").first().isVisible(), true);
      t.assert.ok((await railRight()) > 0, "the rail is back in the layout");
      // F6 and the rail's own Study icon work from Focus too
      await t.showMode("Reader");
      await page.waitForSelector(".shell[data-focus]");
      await page.keyboard.press("F6");
      await page.waitForSelector(".shell.peek");
      await page.locator(".rail a.rail-item", { hasText: /^Study$/ }).click();
      await page.waitForFunction(() => !document.querySelector(".shell[data-focus]"));
      t.assert.equal(await page.evaluate(() => location.hash), "#study");
      await app.run("note.delete", { id: n.id });
    },
  },
  {
    row: "T70 R2: the note's title is bold on the path line, cut short with an ellipsis, whole on hover and while it is edited, and a click renames it",
    shot: "t70-title.png",
    async run(t) {
      const { page, app } = t;
      const long = "A very long title that goes on and on about the whole counsel of God, and then some more words to be sure it cannot fit";
      const n = await t.openNote("Text.", long);
      const head = page.locator(`${t.root} .page-head`);
      const title = page.locator(`${t.root} .page-title`);
      const box = async (loc) => loc.evaluate((e) => { const r = e.getBoundingClientRect(); return { top: r.top, bottom: r.bottom, w: r.width, h: r.height }; });
      const where = await page.locator(`${t.root} .crumb-path`).evaluate((e) => { const r = e.parentElement.getBoundingClientRect(); return { top: r.top, bottom: r.bottom }; });
      const tb = await box(title);
      t.assert.ok(tb.top < where.bottom && tb.bottom > where.top, "the title is on the same line as the path");
      t.assert.ok((await box(head)).h < 48, "the header is one line");
      t.assert.equal(await title.evaluate((e) => e.parentElement.classList.contains("page-head")), true);
      const style = await title.evaluate((e) => { const s = getComputedStyle(e); return { weight: Number(s.fontWeight), overflow: s.textOverflow, clipped: e.scrollWidth > e.clientWidth }; });
      t.assert.ok(style.weight >= 600, "bold");
      t.assert.equal(style.overflow, "ellipsis");
      t.assert.ok(style.clipped, "a long title is cut off");
      t.assert.equal(await title.getAttribute("title"), long, "the whole title shows on hover");
      await both(t, "header", async () => {});
      // editing shows all of it, and typing renames
      await title.click();
      t.assert.equal(await title.evaluate((e) => e.scrollWidth <= e.clientWidth), true, "all of it shows while editing");
      await page.keyboard.press("Control+a");
      await page.keyboard.type("Renamed on the path line", { delay: 10 });
      await page.keyboard.press("Control+s");
      await page.waitForFunction((root) => document.querySelector(`${root} .save-state`)?.getAttribute("data-state") === "saved", t.root, { timeout: 10000 });
      t.assert.equal((await app.run("note.get", { id: n.id })).title, "Renamed on the path line");
      // a short title is not cut
      t.assert.equal(await title.evaluate((e) => e.scrollWidth <= e.clientWidth), true);
    },
  },
];
