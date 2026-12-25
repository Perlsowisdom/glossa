// What the checks share: opening a fresh note or sermon in the real app, typing into it, and
// reading what the editor shows.

import assert from "node:assert/strict";

// showMode presses the Reader or Study icon on the left rail (T73) and waits until it shows as the current place.
// "Read" is accepted for "Reader". It does nothing when that place is already showing.
export async function showMode(page, which) {
  const name = which === "Read" ? "Reader" : which;
  const link = page.locator(".rail a.rail-item", { hasText: new RegExp(`^${name}$`) }).first();
  await link.waitFor({ timeout: 10000 });
  if ((await link.getAttribute("aria-current")) !== "page") await link.click();
  await page.waitForFunction((n) => [...document.querySelectorAll(".rail a.rail-item[aria-current=page]")].some((e) => e.textContent.trim() === n), name, { timeout: 8000 });
}

// removeAllPlugins removes every installed plugin before a check counts them. A removal that fails throws, naming the
// plugin, and the list must be empty afterwards; a plugin.list error is not swallowed. (T82)
export async function removeAllPlugins(app) {
  for (const p of (await app.run("plugin.list")).installed) {
    await app.run("plugin.remove", { id: p.id, keep_links: false }).catch((e) => { throw new Error(`could not remove ${p.id} before the check: ${e.message}`); });
  }
  const left = (await app.run("plugin.list")).installed.map((p) => p.id);
  assert.deepEqual(left, [], `plugins still installed before the check: ${left.join(", ")}`);
}

export function helpers(app, shotName) {
  const { page } = app;
  const t = {
    app,
    page,
    assert,
    shotTaken: false,
    // showMode("Reader" | "Study") presses that icon on the left rail.
    showMode: (which) => showMode(page, which),
    // shot saves this check's screenshot (once the check has set the screen up).
    async shot(name = shotName) {
      t.shotTaken = true;
      await app.shot(name);
    },
    // reset puts the app in a known state: the settings a check may have changed are put back to what the run
    // started with, the page forgets its saved layout (panes, tabs, sidebar, sort orders), reloads on the Bible
    // reader and stops changing. run.mjs calls it before each file; a check that needs a clean screen can too.
    async reset() {
      await app.restoreSettings();
      await page.evaluate(() => {
        for (const k of Object.keys(localStorage)) if (k.startsWith("glossa.") && k !== "glossa.storageMigrated") localStorage.removeItem(k);
        sessionStorage.clear();
        location.hash = "#reader";
      });
      await page.reload();
      await page.waitForSelector(".shell", { timeout: 30000 });
      await page.waitForFunction(() => location.hash.startsWith("#reader"), null, { timeout: 10000 });
      await page.mouse.move(0, 0);
      await t.settled();
      app.forget();
    },
    // openNote makes a note through note.create and opens its page in Documents.
    async openNote(body = "", title = "E2E note") {
      const n = await app.run("note.create", { title, body });
      // A navigation the check before started (a link click, a view change) may still be drawing; a hash set over it can be undone by it.
      await t.settled();
      await page.evaluate((id) => { location.hash = `#notes/note/${id}`; }, n.id);
      await t.current(".note-page");
      t.id = n.id;
      return n;
    },
    async openSermon(body = "", title = "E2E sermon") {
      const d = await app.run("document.create", { kind: "sermon" });
      if (body || title) await app.run("document.update", { id: d.id, title, kind: "sermon", body });
      await t.settled();
      await page.evaluate((id) => { location.hash = `#sermons/${id}`; }, d.id);
      await t.current(".sermon-layout");
      t.id = d.id;
      return d;
    },
    // current marks the page now on screen (a Study tab may hold another, hidden, page) as the
    // one the check works in, and waits for its editor.
    async current(sel) {
      await page.waitForFunction((sel) => {
        const el = [...document.querySelectorAll(sel)].find((e) => e.offsetParent && !e.closest("#rightbar") && e.querySelector(".rich-text[contenteditable=true]"));
        if (!el) return false;
        document.querySelectorAll("[data-e2e]").forEach((e) => e.removeAttribute("data-e2e"));
        el.setAttribute("data-e2e", "current");
        return true;
      }, sel, { timeout: 15000 });
      await page.waitForTimeout(150);
      t.root = "[data-e2e=current]";
    },
    // settled waits until the page has stopped changing: no change in the Bible or book text for 500 ms
    // and every scrollable element holds its scrollTop. Highlights are reloaded and repainted by every
    // open Bible after a change (more of them as checks pile up), and that repaint shifts the scroll;
    // the marking toolbar closes on any scroll, so selecting during it loses the toolbar.
    async settled() {
      await page.evaluate(() => new Promise((done) => {
        let changed = performance.now();
        new MutationObserver(() => { changed = performance.now(); }).observe(document.body, { subtree: true, childList: true, characterData: true, attributeFilter: ["class"] });
        const tops = () => [...document.querySelectorAll("*")].filter((e) => e.scrollTop > 0).map((e) => e.scrollTop).join();
        let last = "", same = 0;
        const tick = () => {
          const now = tops() + "|" + scrollY;
          if (now !== last) { same = 0; last = now; } else same++;
          if (same >= 15 && performance.now() - changed > 500) done(); else requestAnimationFrame(tick);
        };
        tick();
      }));
    },
    // still waits until a locator's element has stayed where it is for several frames. Pointing at
    // something that is still moving (the page settling, a redraw) loses the hover when it moves on.
    async still(loc) {
      const h = await loc.elementHandle();
      await h.evaluate((el) => new Promise((done) => {
        let last = "", same = 0;
        const tick = () => {
          const r = el.getBoundingClientRect();
          const now = [r.x, r.y, r.width, r.height].join();
          same = now === last ? same + 1 : 0;
          last = now;
          if (same >= 10) done(); else requestAnimationFrame(tick);
        };
        tick();
      }));
    },
    editor: () => page.locator(`${t.root} .rich-text`).first(),
    // focusEnd puts the caret at the end of the text, by clicking it and pressing Ctrl+End.
    async focusEnd() {
      await t.editor().click();
      await page.keyboard.press("Control+End");
    },
    async type(text) {
      await page.keyboard.type(text, { delay: 15 });
    },
    press: (k) => page.keyboard.press(k),
    html: () => t.editor().evaluate((e) => e.innerHTML),
    // blocks lists the editor's top-level blocks as tag names with their text.
    blocks: () => t.editor().evaluate((e) => [...e.children].map((c) => ({ tag: c.tagName.toLowerCase(), cls: c.className, text: c.textContent }))),
    // saved waits for the page to save and gives back the stored Markdown.
    async saved() {
      await page.keyboard.press("Control+s");
      await page.waitForFunction((root) => document.querySelector(`${root} .save-state`)?.getAttribute("data-state") === "saved", t.root, { timeout: 10000 });
      if (await page.locator(`${t.root}.note-page`).count()) return (await app.run("note.get", { id: t.id })).body;
      return (await app.run("document.get", { id: t.id })).body;
    },
  };
  return t;
}
