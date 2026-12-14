// T69, the user's editor bugs of 9 December (docs/tasks/user-bug-list-2026-12-09.md, E1 to E7), typed and pointed at in the real app's
// editor, in the scratch library the harness copies. Each row is one thing a person does:
//   E1 Tab from the title reaches the text; the toolbar is one stop; Tab inside a list still indents
//   E2 Bold in a heading: the button shows on, pressing it leaves the heading alone
//   E3 a list item takes a heading format: keeps its number, shows in the table of contents, survives save, reload and export
//   E4 to E7 the table of contents: only over itself, at the middle of the editor in view, two or more headings, a gap from the text
// Screenshots, light and dark, at 1536 x 816: t69-toc-shown, t69-toc-hidden, t69-heading-list, t69-bold-heading.

import { copyFileSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";

const BODY = "# One\n\nfirst text\n\n## Two\n\nsecond text\n\n## Three\n\n" + Array.from({ length: 40 }, (_, i) => `line ${i}`).join("\n\n");

async function both(t, name) {
  await t.app.resize(1536, 816);
  for (const scheme of ["light", "dark"]) {
    await t.page.emulateMedia({ colorScheme: scheme });
    await t.settled();
    await t.shot(`t69-${name}-${scheme}.png`);
  }
  await t.app.resize(1480, 950);
  await t.page.emulateMedia({ colorScheme: null });
  await t.settled();
}

const active = (page) => page.evaluate(() => {
  const a = document.activeElement;
  const sel = getSelection();
  return { cls: a?.className ?? "", tool: a?.dataset?.tool ?? "", inText: !!a?.closest?.(".rich-text") && !!sel?.anchorNode && !!a.contains(sel.anchorNode) };
});

// What is on screen of the table of contents and the editor it belongs to.
const geometry = (t) => t.page.evaluate((root) => {
  const rect = (el) => { const r = el.getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, height: r.height }; };
  const host = document.querySelector(`${root} .rich-editor`);
  const text = host.querySelector(".rich-text");
  const strip = host.querySelector(".rt-strip");
  let sc = host.parentElement;
  while (sc && !["auto", "scroll"].includes(getComputedStyle(sc).overflowY)) sc = sc.parentElement;
  const view = sc ? rect(sc) : { top: 0, bottom: innerHeight, right: innerWidth };
  const bar = rect(host.querySelector(".rich-toolbar"));
  const shown = !!strip && strip.offsetParent !== null && getComputedStyle(strip).display !== "none";
  return { shown, strip: shown ? rect(strip) : null, text: rect(text), host: rect(host), view, bar,
    names: shown ? getComputedStyle(strip.querySelector(".rt-strip-names")).display : "none" };
}, t.root);

const scrollTo = (t, y) => t.page.evaluate((y) => {
  let el = document.querySelector("[data-e2e=current] .rich-editor").parentElement;
  while (el && !["auto", "scroll"].includes(getComputedStyle(el).overflowY)) el = el.parentElement;
  (el ?? document.scrollingElement).scrollTop = y;
}, y);

export default [
  {
    row: "E1: Tab from the title puts the caret in the text; the toolbar is one Tab stop; Tab in a list item still indents",
    shot: "t69-tab.png",
    async run(t) {
      const { page } = t;
      await t.openNote("", "Tab note");
      await page.locator(`${t.root} .page-title`).click();
      await t.press("Tab");
      let a = await active(page);
      t.assert.ok(a.cls.includes("rich-text") && a.inText, `Tab from the title lands in the text with a caret: ${JSON.stringify(a)}`);
      await t.type("Typed after Tab");
      t.assert.equal((await t.blocks())[0].text, "Typed after Tab");

      // Shift+Tab goes back: to the toolbar's one stop.
      await t.press("Shift+Tab");
      a = await active(page);
      t.assert.ok(a.cls.includes("rich-btn"), `Shift+Tab from the text goes to the toolbar: ${JSON.stringify(a)}`);
      const stops = await page.locator(`${t.root} .rich-toolbar button[tabindex="0"]`).count();
      t.assert.equal(stops, 1, "the toolbar is one Tab stop");
      await page.keyboard.press("ArrowRight");
      t.assert.equal((await active(page)).tool, "italic", "the arrow keys move along the toolbar");
      // Tab from the toolbar reaches the text again.
      await t.press("Tab");
      a = await active(page);
      t.assert.ok(a.cls.includes("rich-text") && a.inText, `Tab from the toolbar lands in the text: ${JSON.stringify(a)}`);

      // Inside a list, Tab keeps its meaning: the second item moves in a level.
      await t.press("Control+End");
      await t.press("Enter");
      await t.type("- one");
      await t.press("Enter");
      await t.type("two");
      await t.press("Tab");
      t.assert.equal(await t.editor().locator("ul ul").count(), 1, "Tab in a list item indents it");
      t.assert.ok((await active(page)).cls.includes("rich-text"), "and the caret stays in the text");

      // The same in a sermon.
      await t.openSermon("", "Tab sermon");
      await page.locator(`${t.root} .page-title`).click();
      await t.press("Tab");
      a = await active(page);
      t.assert.ok(a.cls.includes("rich-text") && a.inText, `Tab from a sermon's title lands in the text: ${JSON.stringify(a)}`);
    },
  },
  {
    row: "E2: Bold shows on in a heading and leaves it alone; across a heading and plain text it changes only the plain text",
    shot: "t69-bold.png",
    async run(t) {
      const { page } = t;
      await t.openNote("# A heading\n\nplain words", "Bold note");
      const bold = page.locator(`${t.root} [data-tool=bold]`);
      await t.editor().locator("h1").click();
      t.assert.equal(await bold.getAttribute("aria-pressed"), "true", "Bold shows on in a heading");
      await bold.click();
      t.assert.equal(await bold.getAttribute("aria-pressed"), "true", "pressing it in a heading leaves it on");
      await t.press("Control+b");
      t.assert.equal(await t.editor().locator("h1 strong, h1 .rt-b").count(), 0, "the heading takes no bold mark");
      t.assert.equal(await t.saved(), "# A heading\n\nplain words", "and the text is as it was");

      // Plain text: off, then on with Ctrl+B.
      await t.editor().locator("p").click();
      t.assert.equal(await bold.getAttribute("aria-pressed"), "false", "Bold is off in plain text");
      await t.press("Control+a");
      await t.press("Control+b");
      t.assert.equal(await t.saved(), "# A heading\n\n**plain words**", "across a heading and plain text, only the plain text is made bold");
      t.assert.equal(await bold.getAttribute("aria-pressed"), "true", "and the button shows on for it all");
      await t.press("Control+b");
      t.assert.equal(await t.saved(), "# A heading\n\nplain words", "pressing it again takes the bold off the plain text only");

      await t.editor().locator("h1").click();
      await both(t, "bold-heading");
    },
  },
  {
    row: "E3: a list item takes a heading format, keeps its number, shows in the table of contents, and survives save, reload and export",
    shot: "t69-heading-list.png",
    timeout: 240000,
    async run(t) {
      const { app, page } = t;
      await t.openNote("", "Heading list");
      await t.focusEnd();
      await t.type("Intro words");
      await t.press("Enter");
      await t.type("1. First point");
      await page.locator(`${t.root} [data-tool=heading]`).click();
      await page.locator(".heading-menu .h-medium").click();
      const item = t.editor().locator("ol > li");
      t.assert.equal(await item.first().getAttribute("data-hl"), "2", "the numbered item is a medium heading");
      const size = await item.first().evaluate((li) => parseFloat(getComputedStyle(li).fontSize));
      const plain = await t.editor().locator("p").first().evaluate((p) => parseFloat(getComputedStyle(p).fontSize));
      t.assert.ok(size > plain * 1.2, `it is drawn larger than the text: ${size} against ${plain}`);

      // Enter goes on with another numbered heading; Ctrl+Alt+3 makes it a small one; the next, plain.
      await t.press("Enter");
      await t.type("Second point");
      await t.press("Control+Alt+3");
      await t.press("Enter");
      await t.type("Third point");
      await t.press("Control+Alt+0");
      t.assert.deepEqual(await t.editor().locator("ol > li").evaluateAll((l) => l.map((e) => e.dataset.hl ?? "")), ["2", "3", ""]);
      const body = "Intro words\n\n1. ## First point\n2. ### Second point\n3. Third point";
      t.assert.equal(await t.saved(), body);

      // The headings in the list are in the table of contents, which needs two.
      const names = await page.locator(`${t.root} .rt-strip-name`).allTextContents();
      t.assert.deepEqual(names, ["First point", "Second point"]);
      t.assert.ok((await geometry(t)).shown, "the table of contents shows for two list headings");

      // Saved, then opened again: the same.
      await page.evaluate(() => { location.hash = "#reader"; });
      await t.settled();
      await page.evaluate((id) => { location.hash = `#notes/note/${id}`; }, t.id);
      await t.current(".note-page");
      t.assert.deepEqual(await t.editor().locator("ol > li").evaluateAll((l) => l.map((e) => e.dataset.hl ?? "")), ["2", "3", ""], "after opening the note again");
      t.assert.equal((await app.run("note.get", { id: t.id })).body, body, "the stored text keeps the headings");

      // Exported as Markdown and HTML, the items are headings in a list that keeps its numbers.
      const out = async (format) => readFileSync((await app.run("export.make", { sources: [{ kind: "note", id: t.id }], format, replace: true,
        path: join(dirname(app.library), `t69-heading-list.${format}`) })).path, "utf8");
      const md = await out("md");
      t.assert.ok(/1\. #{3,4} First point\n2\. #{3,4} Second point\n3\. Third point/.test(md), md);
      const html = await out("html");
      t.assert.ok(html.includes('class="xd-lh"') && html.includes("First point") && html.includes("<ol>"), "the HTML export has heading items in an ordered list");
      const docx = await app.run("export.make", { sources: [{ kind: "note", id: t.id }], format: "docx", replace: true, path: join(dirname(app.library), "t69-heading-list.docx") });
      t.assert.ok(docx.path.endsWith(".docx"), "the Word export is made");

      // Normal text takes the heading off an item and leaves it in its list.
      await t.editor().locator("ol > li").nth(1).click();
      await t.press("Control+Alt+0");
      t.assert.equal(await t.editor().locator("ol > li[data-hl]").count(), 1, "Normal text takes the heading off an item");
      await t.press("Control+Alt+2");

      // T79: typing "## " at the start of a new numbered item makes it a heading; Backspace there makes it plain again.
      await t.editor().locator("ol > li").nth(2).click();
      await t.press("End");
      await t.press("Enter");
      await t.type("## Fourth point");
      t.assert.deepEqual(await t.editor().locator("ol > li").evaluateAll((l) => l.map((e) => e.dataset.hl ?? "")), ["2", "2", "", "2"], "## makes the new item a medium heading");
      t.assert.equal(await t.editor().locator("ol > li").nth(3).innerText(), "Fourth point", "the typed marks are gone");
      t.assert.equal(await t.editor().locator("ol").count(), 1, "the item stays in its numbered list");
      t.assert.deepEqual(await page.locator(`${t.root} .rt-strip-name`).allTextContents(), ["First point", "Second point", "Fourth point"], "the table of contents lists it");
      await t.press("Home");
      await t.press("Backspace");
      t.assert.deepEqual(await t.editor().locator("ol > li").evaluateAll((l) => l.map((e) => e.dataset.hl ?? "")), ["2", "2", "", ""], "Backspace at the start makes a heading item plain");
      t.assert.equal(await t.editor().locator("ol > li").count(), 4, "and keeps it in the list");
      await t.press("Control+Alt+2");
      await t.editor().locator("p").first().click();
      await both(t, "heading-list");
    },
  },
  {
    row: "E4 to E7: the table of contents needs two headings, reacts only over itself, sits at the middle of the editor in view, keeps a gap from the text, and gives way in a narrow window",
    shot: "t69-toc.png",
    timeout: 240000,
    async run(t) {
      const { app, page } = t;
      // E6: one heading is not a table of contents.
      await t.openNote("# Only one\n\nsome words\n\n" + Array.from({ length: 30 }, (_, i) => `line ${i}`).join("\n\n"), "One heading");
      t.assert.ok(!(await geometry(t)).shown, "a note with one heading has no table of contents");
      await both(t, "toc-hidden");
      await t.focusEnd();
      await t.press("Enter");
      await t.type("## A second heading");
      t.assert.ok((await geometry(t)).shown, "a second heading brings it");

      await t.openNote(BODY, "Contents note");
      await t.settled();
      let g = await geometry(t);
      t.assert.ok(g.shown, "two or more headings show it");
      // E7: a clear gap from the text column.
      t.assert.ok(g.strip.left - g.text.right >= 24, `gap from the text ${g.strip.left - g.text.right}px`);
      // E5: the middle of the editor in view, at the top of the page and after scrolling.
      const middle = (g) => (Math.max(g.view.top, g.bar.bottom) + Math.min(g.view.bottom, g.host.bottom)) / 2;
      const centre = (g) => (g.strip.top + g.strip.bottom) / 2;
      t.assert.ok(Math.abs(centre(g) - middle(g)) <= 3, `at the middle: strip ${centre(g)}, middle ${middle(g)}`);
      for (const by of [500, 1100]) {
        await scrollTo(t, by);
        await page.waitForTimeout(250);
        g = await geometry(t);
        t.assert.ok(Math.abs(centre(g) - middle(g)) <= 3, `still at the middle after scrolling to ${by}: strip ${centre(g)}, middle ${middle(g)}`);
      }
      await scrollTo(t, 0);
      await page.waitForTimeout(250);
      g = await geometry(t);

      // E4: the names open only over the marks, not anywhere near the edge of the editor.
      const sy = centre(g);
      const away = [[g.strip.left + 11, g.strip.top - 120], [g.strip.left + 11, g.strip.bottom + 150], [g.strip.right + 10, sy], [g.strip.left - 4, sy - 80], [g.text.left - 10, sy]];
      for (const [x, y] of away) {
        await page.mouse.move(x, y);
        await page.waitForTimeout(80);
        t.assert.equal((await geometry(t)).names, "none", `no names with the pointer at ${Math.round(x)},${Math.round(y)}`);
      }
      await page.mouse.move(g.strip.left + 11, sy);
      await page.waitForTimeout(120);
      t.assert.equal((await geometry(t)).names, "flex", "the names open over the marks");
      await t.shot("t69-toc-names.png");
      await page.mouse.move(g.text.left + 40, 300);
      await both(t, "toc-shown");

      // E7: dragging along a line from its start selects the line and does not meet the table of contents.
      g = await geometry(t);
      const box = await t.editor().locator("p", { hasText: "first text" }).boundingBox();
      await page.mouse.move(box.x + 1, box.y + box.height / 2);
      await page.mouse.down();
      await page.mouse.move(g.strip.left - 6, box.y + box.height / 2, { steps: 8 });
      await page.mouse.up();
      t.assert.equal(await page.evaluate(() => getSelection().toString().trim()), "first text", "dragging from the start of a line selects the line");

      // A narrow window: it moves out of the way instead of overlapping the text.
      await app.resize(900, 700);
      await t.settled();
      await page.waitForTimeout(300);
      g = await geometry(t);
      t.assert.ok(!g.shown || (g.strip.left - g.text.right >= 24 && g.strip.right <= g.view.right), `narrow window: shown ${g.shown}, ${JSON.stringify(g.strip)} against the text ${g.text.right}`);
      await app.resize(640, 700);
      await t.settled();
      await page.waitForTimeout(300);
      g = await geometry(t);
      t.assert.ok(!g.shown, "in a narrow window there is no table of contents on top of the text");
      await app.resize(1480, 950);
    },
  },
  {
    row: "T89: a list-item heading in a sermon is in the strip and the saved points, and dragging it in the strip moves its section out of the list",
    shot: "t89-list-heading-drag.png",
    timeout: 120000,
    async run(t) {
      const { page } = t;
      await t.openSermon("Intro words\n\n1. First item\n2. ## Second point\n3. Detail of the second\n4. ## Fourth point\n\n## Last heading\n\nclosing words", "List heading drag");
      const names = () => page.locator(`${t.root} .rt-strip-name`).allTextContents();
      t.assert.deepEqual(await names(), ["Second point", "Fourth point", "Last heading"], "the strip lists the list headings");
      // The Go side's points: saved by a small edit.
      await t.focusEnd();
      await t.type("!");
      await t.saved();
      const points = async () => (await t.app.run("document.get", { id: t.id })).points.map((x) => x.h);
      t.assert.deepEqual(await points(), ["Second point", "Fourth point", "Last heading"], "the saved points include the list headings");

      // Drag "Second point" (with its detail, up to the next heading) to the lower half of "Last heading": the end of the text.
      const g = await geometry(t);
      await page.mouse.move(g.strip.left + 11, (g.strip.top + g.strip.bottom) / 2, { steps: 5 });
      const last = page.locator(`${t.root} .rt-strip-name`).nth(2);
      await last.waitFor({ state: "visible" });
      const box = await last.boundingBox();
      await page.locator(`${t.root} .rt-strip-name`).nth(0).dragTo(last, { targetPosition: { x: 20, y: box.height - 3 } });
      await t.settled();
      t.assert.deepEqual(await names(), ["Fourth point", "Last heading", "Second point"], `the strip shows the new order: ${JSON.stringify(await names())}`);
      const body = await t.saved();
      t.assert.ok(body.indexOf("Fourth point") < body.indexOf("Last heading") && body.indexOf("Last heading") < body.indexOf("Second point"), `the text has the new order: ${JSON.stringify(body)}`);
      t.assert.ok(body.indexOf("Detail of the second") > body.indexOf("Second point"), "the detail went with its heading");
      t.assert.ok(body.indexOf("First item") < body.indexOf("Fourth point") && body.indexOf("closing words") < body.indexOf("Second point"), "the rest stayed in place");
      t.assert.deepEqual(await points(), ["Fourth point", "Last heading", "Second point"], "the saved points follow");
      t.assert.deepEqual(await t.editor().locator("li[data-hl]").allTextContents(), ["Fourth point", "Second point"], "both are still heading items in lists");
      t.assert.equal(await t.editor().locator("li").count(), 4, "no item was lost");
      await t.shot("t89-list-heading-drag.png");
      copyFileSync(join(t.shotDir ?? join(import.meta.dirname, "shots"), "t89-list-heading-drag.png"), join(tmpdir(), "t89-list-heading-drag.png"));
    },
  },
];
