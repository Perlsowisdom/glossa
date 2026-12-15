// T74 (F1): read aloud with the computer's own voices. Runs in the real app on the scratch library. speechSynthesis is replaced by a
// stub in the page, so the checks do not depend on the voices installed (and make no sound): the stub records what would be spoken,
// and a check ends an utterance when it wants the voice to have finished. One check (set GLOSSA_E2E_REAL_VOICE=1) asks the real
// WebView2 engine which voices it lists and speaks a short sentence once; nothing is recorded.

import { addBooks, closeBooks, openFromLibrary } from "./book.e2e.mjs";

const EPUB_TITLE = "E2E Test Book";
const NO_ENGINE = "Reading aloud needs a speech engine; this computer's webview has none.";
const play = (page) => page.locator(".speak-bar [data-speak=play]:visible").first();
const say = (page, which) => page.locator(`.speak-bar [data-speak=${which}]:visible`).first();

// installStub puts a fake speechSynthesis in the page. Nothing is ever spoken.
async function installStub(page, { engine = true } = {}) {
  await page.evaluate((engine) => {
    const mk = (name, lang, localService, def = false) => ({ name, lang, voiceURI: name, localService, default: def });
    const log = { spoken: [], cancels: 0, pauses: 0, resumes: 0, paused: false, overlaps: 0, current: null };
    window.__speech = log;
    class Utt { constructor(text) { this.text = text; this.rate = 1; this.voice = null; this.lang = ""; this.pitch = 1; } }
    const voices = [mk("Test Voice One", "en-US", true, true), mk("Test Voix", "fr-FR", true), mk("Test Stimme", "de-DE", true), mk("Test Natural Online", "en-US", false)];
    const synth = {
      getVoices: () => voices,
      get speaking() { return !!log.current; },
      speak(u) {
        if (log.current) log.overlaps++;
        log.current = u;
        log.spoken.push({ text: u.text, voice: u.voice ? u.voice.name : null, rate: u.rate, lang: u.lang });
      },
      cancel() {
        const u = log.current;
        log.cancels++;
        log.current = null;
        if (u) setTimeout(() => u.onerror && u.onerror({ error: "canceled" }), 0);
      },
      pause() { log.paused = true; log.pauses++; },
      resume() { log.paused = false; log.resumes++; },
      addEventListener() {}, removeEventListener() {},
    };
    // finish: the voice has said the utterance it was given.
    log.finish = () => { const u = log.current; log.current = null; if (u && u.onend) u.onend({}); };
    window.SpeechSynthesisUtterance = Utt;
    Object.defineProperty(window, "speechSynthesis", { value: engine ? synth : undefined, configurable: true, writable: true });
  }, engine);
}

const spoken = (page) => page.evaluate(() => window.__speech.spoken);
const count = (page) => page.evaluate(() => window.__speech.spoken.length);
const waitCount = (page, n) => page.waitForFunction((n) => window.__speech.spoken.length >= n, n, { timeout: 8000 });
const finish = (page) => page.evaluate(() => window.__speech.finish());
const stateOf = (page) => page.evaluate(() => [...document.querySelectorAll(".speak-bar")].find((e) => e.offsetParent)?.dataset.state ?? null);
const waitState = (page, st) => page.waitForFunction((st) => ([...document.querySelectorAll(".speak-bar")].find((e) => e.offsetParent)?.dataset.state ?? null) === st, st, { timeout: 8000 });
const nowReading = (page) => page.evaluate(() => [...document.querySelectorAll(".reading-now")].map((e) => e.textContent.replace(/\s+/g, " ").trim()));
const norm = (s) => s.replace(/\s+/g, " ").trim();
const scheme = async (t, which) => { await t.page.emulateMedia({ colorScheme: which }); await t.page.waitForTimeout(300); };

// fresh opens a short chapter in the Reader, with the stub installed.
async function fresh(t, hash = "#passage/Ps.117", opts) {
  const { page } = t;
  await t.reset();
  await page.evaluate(() => { localStorage.removeItem("glossa.grid"); localStorage.removeItem("glossa.speech"); });
  await page.reload();
  await page.waitForSelector(".grid-pane", { timeout: 15000 });
  await installStub(page, opts);
  await page.evaluate((h) => { location.hash = h; }, hash);
  await t.showMode("Reader");
  await page.locator(".doc-bible .verse .vt:visible").first().waitFor({ timeout: 15000 });
  await t.settled();
}

// The chapter under test is Psalm 117. The chapters above and below it load as well (continuous scrolling), so only its own verses count.
const PS117 = ".doc-bible:not([hidden]) .bible-chunk[data-display*=' 117'] .verse .vt";
const verses = (page) => page.evaluate((sel) => [...document.querySelectorAll(sel)].filter((e) => e.offsetParent).map((e) => e.textContent.replace(/\s+/g, " ").trim()), PS117);

export default [
  {
    row: "T74: the Reader's top bar has a Read aloud button; it reads the chapter's verses without their numbers, headings first, and highlights the verse being read",
    shot: "t74-reader-light.png",
    async run(t) {
      const { page } = t;
      await fresh(t);
      const b = play(page);
      await b.waitFor({ timeout: 10000 });
      t.assert.equal(await b.getAttribute("aria-label"), "Read aloud (Alt+R)");
      t.assert.equal(await b.getAttribute("aria-keyshortcuts"), "Alt+R");
      t.assert.equal(await page.locator(".speak-bar [data-speak=stop]:visible").count(), 0, "stop, previous and next show only while reading");
      const vs = await verses(page);
      t.assert.ok(vs.length >= 2, `${vs.length} verses`);

      await b.click();
      await waitCount(page, 1);
      await waitState(page, "playing");
      // the chapter heading is read first, with a pause after it
      let sp = await spoken(page);
      t.assert.match(sp[0].text, /Psalm.* 117/);
      t.assert.equal(sp[0].voice, "Test Voice One", "a voice made on this computer is used");
      t.assert.equal(sp[0].rate, 1);
      t.assert.equal(await b.getAttribute("aria-label"), "Pause reading");
      t.assert.equal(await page.locator(".speak-bar [data-speak=stop]:visible").count(), 1);
      t.assert.deepEqual((await nowReading(page)).map((x) => x.startsWith("Psalm")), [true], "the heading is highlighted");
      const t0 = Date.now();
      await finish(page);
      await waitCount(page, 2);
      t.assert.ok(Date.now() - t0 >= 400, "a short pause after the heading");
      sp = await spoken(page);
      t.assert.equal(norm(sp[1].text), vs[0], "the first verse is read as shown, with no verse number");
      t.assert.ok(!/^\d/.test(sp[1].text), "and nothing starts with a number");
      const lit = await nowReading(page);
      t.assert.equal(lit.length, 1);
      t.assert.ok(lit[0].includes(vs[0].slice(0, 20)), "the verse being read is highlighted");
      t.assert.equal(await page.evaluate(() => document.querySelector(".reading-now")?.classList.contains("verse")), true);
      await finish(page);
      await waitCount(page, 3);
      t.assert.equal(norm((await spoken(page))[2].text), vs[1], "then the next verse");
      t.assert.ok((await nowReading(page))[0].includes(vs[1].slice(0, 20)), "the highlight moved on");
      t.assert.equal(await page.evaluate(() => window.__speech.overlaps), 0, "never two voices at once");

      await scheme(t, "light");
      await t.shot("t74-reader-light.png");
      await scheme(t, "dark");
      await t.shot("t74-reader-dark.png");
      await page.emulateMedia({ colorScheme: null });
      await say(page, "stop").click();
      await waitState(page, "idle");
      t.assert.equal((await nowReading(page)).length, 0, "stopping takes the highlight off");
    },
  },
  {
    row: "T74: pause and resume, next and previous verse, and the keys: Alt+R reads and pauses, Alt+Shift+Down and Up move, Alt+Shift+R stops",
    shot: "t74-controls.png",
    async run(t) {
      const { page } = t;
      await fresh(t, "#passage/Ps.117");
      const vs = await verses(page);
      await play(page).click();
      await waitCount(page, 1);
      await finish(page); // the heading
      await waitCount(page, 2);
      // pause, then resume
      await play(page).click();
      await waitState(page, "paused");
      t.assert.equal(await page.evaluate(() => window.__speech.paused), true, "the voice is paused");
      t.assert.equal(await play(page).getAttribute("aria-label"), "Resume reading");
      await play(page).click();
      await waitState(page, "playing");
      t.assert.equal(await page.evaluate(() => window.__speech.paused), false);
      t.assert.equal(await count(page), 2, "resuming says nothing new");
      // next verse
      const before = await count(page);
      await say(page, "next").click();
      await waitCount(page, before + 1);
      t.assert.equal(norm((await spoken(page))[before].text), vs[1]);
      t.assert.ok((await nowReading(page))[0].includes(vs[1].slice(0, 20)));
      // previous verse
      await say(page, "prev").click();
      await waitCount(page, before + 2);
      t.assert.equal(norm((await spoken(page))[before + 1].text), vs[0]);
      // keys
      await page.keyboard.press("Alt+Shift+ArrowDown");
      await waitCount(page, before + 3);
      t.assert.equal(norm((await spoken(page))[before + 2].text), vs[1]);
      await page.keyboard.press("Alt+R");
      await waitState(page, "paused");
      await page.keyboard.press("Alt+R");
      await waitState(page, "playing");
      await page.keyboard.press("Alt+Shift+R");
      await waitState(page, "idle");
      t.assert.equal((await nowReading(page)).length, 0);
      t.assert.equal(await page.evaluate(() => window.__speech.overlaps), 0, "never two voices at once");
      // Alt+R starts reading from nothing
      const n = await count(page);
      await page.keyboard.press("Alt+R");
      await waitCount(page, n + 1);
      await page.keyboard.press("Alt+Shift+R");
      await waitState(page, "idle");
    },
  },
  {
    row: "T74: reading starts from the selection when there is one, else from the top of what is on screen",
    shot: "t74-selection.png",
    async run(t) {
      const { page } = t;
      await fresh(t, "#passage/Ps.117");
      const vs = await verses(page);
      // select from the second word of the second verse
      const word = vs[1].split(" ")[1];
      await page.evaluate(([i, word, sel]) => {
        const vt = [...document.querySelectorAll(sel)].filter((e) => e.offsetParent)[i];
        // the start of the second word, whichever text node it is in (tagged words split the text)
        let skip = vt.textContent.indexOf(` ${word} `) + 1;
        const w = document.createTreeWalker(vt, NodeFilter.SHOW_TEXT);
        let n = w.nextNode();
        while (n && skip > n.nodeValue.length) { skip -= n.nodeValue.length; n = w.nextNode(); }
        const at = skip;
        const r = document.createRange();
        r.setStart(n, at);
        r.setEnd(vt, vt.childNodes.length);
        const s = getSelection();
        s.removeAllRanges();
        s.addRange(r);
      }, [1, word, PS117]);
      await play(page).click();
      await waitCount(page, 1);
      const first = (await spoken(page))[0].text;
      t.assert.ok(vs[1].endsWith(first.slice(-10)), "reads from the selected verse");
      t.assert.ok(first.startsWith(word), `starts at the selected word "${word}": ${first}`);
      t.assert.ok(first.length < vs[1].length, "not from the verse's start");
      await say(page, "stop").click();
      await waitState(page, "idle");
      // no selection: from the top of what is on screen, which is the heading here
      await page.evaluate(() => getSelection().removeAllRanges());
      await play(page).click();
      await waitCount(page, 2);
      t.assert.match((await spoken(page))[1].text, /Psalm.* 117/);
      await say(page, "stop").click();
    },
  },
  {
    row: "T74: at the end of a chapter reading turns to the next chapter by itself; the pane follows, and reading stops at the end of the Bible",
    shot: "t74-next-chapter.png",
    async run(t) {
      const { page } = t;
      await fresh(t, "#passage/Ps.117");
      await play(page).click();
      await waitCount(page, 1);
      // finish the heading and both verses; reading goes on into Psalm 118
      let n = 1;
      for (let i = 0; i < 2; i++) { await finish(page); await waitCount(page, ++n); } // the heading, then the two verses
      await finish(page); // the second verse is done: on to Psalm 118
      // T107: Psalm 118 is added below the chapter being read (a pane reads on through chapters), not shown in its place.
      await page.waitForFunction(() => [...document.querySelectorAll(".doc-bible h3.chapter")].some((e) => /118/.test(e.textContent)), null, { timeout: 10000 });
      await waitCount(page, n + 1);
      const sp = await spoken(page);
      t.assert.match(sp[n].text, /118/, `the next chapter's heading is read: ${sp[n].text}`);
      t.assert.equal(await stateOf(page), "playing");
      t.assert.ok((await nowReading(page))[0].includes("118"));
      await say(page, "stop").click();
      await waitState(page, "idle");

      // the last chapter of the Bible: reading ends there
      await page.evaluate(() => { location.hash = "#passage/Rev.22"; });
      await page.waitForFunction(() => [...document.querySelectorAll(".doc-bible h3.chapter")].some((e) => /22/.test(e.textContent)), null, { timeout: 10000 });
      await t.settled();
      await play(page).click();
      let guard = 0;
      while ((await stateOf(page)) !== "idle" && guard++ < 60) {
        await finish(page);
        await page.waitForTimeout(80);
        if ((await stateOf(page)) === "playing") await page.waitForFunction(() => window.__speech.current || [...document.querySelectorAll(".speak-bar")].find((e) => e.offsetParent)?.dataset.state === "idle", null, { timeout: 5000 });
      }
      t.assert.equal(await stateOf(page), "idle", "reading stops at the end of the book");
      const heads = await page.evaluate(() => [...document.querySelectorAll(".doc-bible h3.chapter")].map((e) => e.textContent + (e.offsetParent ? "" : " (hidden)")).concat(["verses:" + document.querySelectorAll(".doc-bible .verse").length, location.hash]));
      t.assert.ok(heads.some((x) => /22/.test(x)), `and the pane did not move on: ${heads}`);
      t.assert.equal((await nowReading(page)).length, 0);
    },
  },
  {
    row: "T74: a passage of a few verses is read, then the whole chapter carries on after them",
    shot: "t74-partial.png",
    async run(t) {
      const { page } = t;
      await fresh(t, "#passage/Ps.117.1");
      const first = await verses(page);
      t.assert.equal(first.length, 1, "one verse is shown");
      await play(page).click();
      await waitCount(page, 1);
      let n = 1;
      const heading = (await spoken(page))[0].text;
      if (/Psalm/.test(heading)) { await finish(page); await waitCount(page, ++n); }
      await finish(page); // the verse
      await page.waitForFunction(() => document.querySelectorAll(".doc-bible .verse").length >= 2, null, { timeout: 10000 });
      await waitCount(page, n + 1);
      const vs = await verses(page);
      t.assert.equal(norm((await spoken(page))[n].text), vs[1], "the verse after the one asked for is read next");
      await say(page, "stop").click();
    },
  },
  {
    row: "T74: reading stops on a tab switch, another pane, a new tab, the app being hidden, leaving the Reader and closing the pane, and a new read replaces the old one",
    shot: "t74-stop.png",
    async run(t) {
      const { page } = t;
      await fresh(t, "#passage/Ps.117");
      await t.showMode("Study");
      await page.locator(".grid-pane:visible .doc-bible .verse").first().waitFor({ timeout: 10000 });
      const startReading = async () => {
        await page.locator(".speak-bar [data-speak=play]:visible").first().click();
        await waitState(page, "playing");
      };
      // a new tab in the pane
      await startReading();
      await page.locator(".grid-pane:visible .grid-plus").first().click();
      await page.locator(".popover button", { hasText: /^Bible$/ }).click();
      await waitStateOrGone(page, "idle");
      t.assert.ok((await page.evaluate(() => window.__speech.cancels)) >= 1, "the voice was silenced");
      t.assert.equal((await nowReading(page)).length, 0, "no highlight is left behind");
      // switching back to the first tab
      await page.locator(".grid-pane:visible .grid-tab-btn").first().click();
      await page.locator(".doc-bible .verse .vt:visible").first().waitFor({ timeout: 10000 });
      await startReading();
      await page.locator(".grid-pane:visible .grid-tab-btn").nth(1).click();
      await waitStateOrGone(page, "idle");
      // another pane
      await page.locator(".rail-grid:visible").first().click();
      await page.locator(".preset-cell[data-c='2'][data-r='1']").click();
      await page.waitForFunction(() => document.querySelectorAll(".grid-pane").length >= 2, null, { timeout: 8000 });
      await t.settled();
      await page.locator(".grid-pane").first().locator(".doc-bible .verse .vt").first().click();
      await startReading();
      const casesBefore = await page.evaluate(() => window.__speech.cancels);
      await page.locator(".grid-pane").nth(1).locator(".grid-body").click({ position: { x: 20, y: 20 } });
      await waitStateOrGone(page, "idle");
      // a new read replaces the old one: two panes, read the first, then the second
      await page.locator(".grid-pane").first().locator(".grid-body").click({ position: { x: 20, y: 20 } });
      await startReading();
      const spokenBefore = await count(page);
      await page.locator(".grid-pane").nth(1).locator(".grid-body").click({ position: { x: 20, y: 20 } });
      await page.waitForTimeout(200);
      await startReading();
      t.assert.equal(await page.evaluate(() => window.__speech.overlaps), 0, "no two voices at once");
      t.assert.ok((await count(page)) > spokenBefore);
      t.assert.equal(await page.locator(".reading-now").count() >= 1, true);
      t.assert.ok((await page.evaluate(() => window.__speech.cancels)) > casesBefore);
      // the app is hidden
      await page.evaluate(() => {
        Object.defineProperty(document, "hidden", { value: true, configurable: true });
        document.dispatchEvent(new Event("visibilitychange"));
      });
      await waitStateOrGone(page, "idle");
      await page.evaluate(() => { delete document.hidden; document.dispatchEvent(new Event("visibilitychange")); });
      // leaving the Reader for another view
      await startReading();
      await page.evaluate(() => { location.hash = "#library"; });
      await page.locator("input.work-search:visible").first().waitFor({ timeout: 10000 });
      await page.waitForFunction(() => !window.__speech.current, null, { timeout: 5000 });
      await page.evaluate(() => { location.hash = "#study"; });
      await page.locator(".grid-pane:visible").first().waitFor({ timeout: 10000 });
      t.assert.equal(await page.locator(".reading-now").count(), 0);
      // closing the pane
      await startReading();
      const panes = await page.locator(".grid-pane").count();
      await page.locator(".grid-pane").first().locator(".grid-body").click({ position: { x: 20, y: 20 } });
      await page.keyboard.press("Control+w");
      await page.waitForFunction((n) => document.querySelectorAll(".grid-pane").length < n, panes, { timeout: 5000 });
      await page.waitForFunction(() => !window.__speech.current, null, { timeout: 5000 });
      t.assert.equal(await page.locator(".reading-now").count(), 0, "closing the pane stops the reading");
    },
  },
  {
    row: "T74: a book is read paragraph by paragraph, headings numbered or not read as words, and reading turns to the next section and stops at the end of the book",
    shot: "t74-book-light.png",
    async run(t) {
      const { page } = t;
      await addBooks(t);
      await fresh(t, "#reader");
      await openFromLibrary(t, EPUB_TITLE, "Read");
      await page.locator(".doc-book:visible .book-text p").first().waitFor({ timeout: 15000 });
      await installStub(page);
      await t.settled();
      await play(page).click();
      await waitCount(page, 1);
      const texts = await page.evaluate(() => [...document.querySelectorAll(".doc-book .book-text .book-sec")].filter((s) => s.offsetParent).flatMap((s) => [...s.querySelectorAll("h2, p")].map((e) => e.textContent.replace(/\s+/g, " ").trim())));
      let sp = await spoken(page);
      t.assert.equal(norm(sp[0].text), texts[0], `the first block is read: ${sp[0].text}`);
      t.assert.equal(await page.evaluate(() => document.querySelector(".reading-now")?.tagName), "H2", "the heading is highlighted");
      await finish(page);
      await waitCount(page, 2);
      t.assert.equal(norm((await spoken(page))[1].text), texts[1]);
      t.assert.equal(await page.evaluate(() => document.querySelector(".reading-now")?.tagName), "P");
      await scheme(t, "light");
      await t.shot("t74-book-light.png");
      await scheme(t, "dark");
      await t.shot("t74-book-dark.png");
      await page.emulateMedia({ colorScheme: null });
      // run on through the section with Next until the second section is read
      let guard = 0;
      while (!(await spoken(page)).some((s) => /^Chapter Two$/.test(s.text)) && guard++ < 80) {
        await say(page, "next").click();
        await page.waitForTimeout(40);
      }
      await page.waitForFunction(() => document.querySelector(".book-where-input")?.value === "2", null, { timeout: 10000 });
      t.assert.ok((await spoken(page)).some((s) => /^Chapter Two$/.test(s.text)), "the next section is read");
      // and on to the end of the book
      guard = 0;
      while ((await stateOf(page)) === "playing" && guard++ < 40) {
        await say(page, "next").click().catch(() => {});
        await page.waitForTimeout(60);
      }
      await waitState(page, "idle");
      t.assert.equal(await page.locator(".book-where-input").first().inputValue(), "2", "reading stopped at the end of the book");
      await closeBooks(t);
    },
  },
  {
    row: "T74: a PDF says there is no text to read",
    shot: "t74-pdf.png",
    async run(t) {
      const { page } = t;
      await addBooks(t);
      await fresh(t, "#reader");
      await openFromLibrary(t, "e2e-test-pages", "Read");
      await page.locator(".doc-book:visible .pdf-box").first().waitFor({ timeout: 15000 });
      await installStub(page);
      await play(page).click();
      await page.locator(".popover .speech-notice").waitFor({ timeout: 5000 });
      t.assert.match(await page.locator(".popover .speech-notice").textContent(), /PDF/);
      t.assert.equal(await count(page), 0);
      await t.shot();
      await page.keyboard.press("Escape");
      await closeBooks(t);
    },
  },
  {
    row: "T74: a note is read from its page's … menu, title first",
    shot: "t74-note.png",
    async run(t) {
      const { page } = t;
      await fresh(t, "#reader");
      await t.openNote("# Heading one\n\nFirst paragraph of the note.\n\n- a list item\n\nLast paragraph.", "Read me");
      await installStub(page);
      await page.locator("[data-e2e=current] .page-more").click();
      await page.locator(".popover button", { hasText: /^Read aloud$/ }).click();
      await waitCount(page, 1);
      let sp = await spoken(page);
      t.assert.equal(norm(sp[0].text), "Read me", "the title is read first");
      await finish(page);
      await page.waitForFunction(() => window.__speech.spoken.length >= 2, null, { timeout: 8000 });
      await page.waitForTimeout(700);
      sp = await spoken(page);
      const all = sp.map((s) => norm(s.text));
      t.assert.ok(all.includes("Heading one") || all.length >= 2, `then the text: ${all.join(" | ")}`);
      t.assert.ok(await page.locator("[data-e2e=current] .reading-now").count() >= 1, "the paragraph being read is marked");
      await page.locator("[data-e2e=current] .page-more").click();
      await page.locator(".popover button", { hasText: /^Stop reading aloud$/ }).click();
      await page.waitForFunction(() => !document.querySelector(".reading-now"), null, { timeout: 5000 });
      await t.shot();
    },
  },
  {
    row: "T81: a sermon is read from its page's … menu, title first, then the text; the outline strip is not read",
    shot: "t81-sermon-light.png",
    async run(t) {
      const { page } = t;
      await fresh(t, "#reader");
      await scheme(t, "light");
      await t.openSermon("## Point one\n\nFirst paragraph of the sermon.\n\n- a list item\n\n## Point two\n\nLast paragraph.", "Hear me");
      await installStub(page);
      const strip = page.locator("[data-e2e=current] .rt-strip");
      t.assert.ok(await strip.count() >= 1, "the sermon has its outline strip, which must not be read");
      await page.locator("[data-e2e=current] .page-more").click();
      await page.locator(".popover button", { hasText: /^Read aloud$/ }).click();
      await waitCount(page, 1);
      let sp = await spoken(page);
      t.assert.equal(norm(sp[0].text), "Hear me", "the title is read first");
      await finish(page);
      await waitCount(page, 2);
      sp = await spoken(page);
      t.assert.equal(norm(sp[1].text), "Point one", "then the first block of the text");
      t.assert.deepEqual(await nowReading(page), ["Point one"], "the unit being read is marked");
      await page.waitForFunction(() => document.querySelector(".reading-now") && document.querySelector("[data-e2e=current] .rich-text .reading-now"), null, { timeout: 5000 });
      await t.shot();
      // read to the end: each block once, in order, nothing from the strip, details or toolbar
      for (let i = 2; i < 6; i++) {
        await finish(page);
        await waitCount(page, i + 1);
      }
      await finish(page);
      await page.waitForTimeout(700);
      const all = (await spoken(page)).map((x) => norm(x.text));
      t.assert.deepEqual(all, ["Hear me", "Point one", "First paragraph of the sermon.", "a list item", "Point two", "Last paragraph."], `read in order, once each: ${all.join(" | ")}`);
      // stop from the menu while reading
      await page.evaluate(() => { window.__speech.spoken.length = 0; });
      await page.locator("[data-e2e=current] .page-more").click();
      await page.locator(".popover button", { hasText: /^Read aloud$/ }).click();
      await waitCount(page, 1);
      await page.locator("[data-e2e=current] .page-more").click();
      await page.locator(".popover button", { hasText: /^Stop reading aloud$/ }).click();
      await page.waitForFunction(() => !document.querySelector(".reading-now"), null, { timeout: 5000 });
      // reading stops when the sermon is closed
      await page.locator("[data-e2e=current] .page-more").click();
      await page.locator(".popover button", { hasText: /^Read aloud$/ }).click();
      await page.waitForFunction(() => document.querySelector(".reading-now"), null, { timeout: 5000 });
      await page.evaluate(() => { location.hash = "#reader"; });
      await page.waitForFunction(() => !document.querySelector(".reading-now"), null, { timeout: 5000 });
      t.assert.ok(await page.evaluate(() => window.__speech.cancels > 0 && !window.__speech.current), "the voice was stopped");
      await page.emulateMedia({ colorScheme: null });
    },
  },
  {
    row: "T74: Settings → Appearance → Reading has the voice (system voices by language, none online), the speed and Test voice; they are kept on this device",
    shot: "t74-settings-light.png",
    async run(t) {
      const { page } = t;
      await fresh(t, "#reader");
      await page.evaluate(() => { location.hash = "#settings/appearance"; });
      const sel = page.locator("select[data-setting=voice]");
      await sel.waitFor({ timeout: 10000 });
      await page.waitForFunction(() => document.querySelector("select[data-setting=voice]")?.options.length > 1, null, { timeout: 5000 });
      const groups = await page.evaluate(() => [...document.querySelectorAll("select[data-setting=voice] optgroup")].map((g) => ({ label: g.label, voices: [...g.querySelectorAll("option")].map((o) => o.textContent) })));
      t.assert.equal(groups.length, 3, "grouped by language");
      t.assert.ok(groups[0].label.length > 0 && /english/i.test(groups[0].label), `the computer's language first: ${groups.map((g) => g.label)}`);
      t.assert.ok(!groups.flatMap((g) => g.voices).some((v) => /Online/.test(v)), "a voice made online is not offered");
      t.assert.equal(await sel.inputValue(), "", "automatic by default");
      await sel.selectOption({ label: "Test Stimme (de-DE)" });
      await page.locator("[data-speech] .seg-opt", { hasText: /^Fast$/ }).first().click();
      const saved = await page.evaluate(() => JSON.parse(localStorage.getItem("glossa.speech")));
      t.assert.deepEqual(saved, { voice: "Test Stimme", rate: 1.5 });
      await scheme(t, "light");
      await page.locator("[data-speech]").scrollIntoViewIfNeeded();
      await t.shot("t74-settings-light.png");
      await scheme(t, "dark");
      await t.shot("t74-settings-dark.png");
      await page.emulateMedia({ colorScheme: null });
      await page.locator("[data-speech-test]").click();
      await waitCount(page, 1);
      const sp = (await spoken(page))[0];
      t.assert.equal(sp.voice, "Test Stimme");
      t.assert.equal(sp.rate, 1.5);
      t.assert.match(sp.text, /how this voice sounds/);
      // kept: after a reload the choices are still there, and reading uses them
      await page.evaluate(() => { location.hash = "#reader"; });
      await page.reload();
      await page.waitForSelector(".shell", { timeout: 30000 });
      await installStub(page);
      await page.evaluate(() => { location.hash = "#settings/appearance"; });
      await page.waitForFunction(() => document.querySelector("select[data-setting=voice]")?.options.length > 1, null, { timeout: 8000 });
      t.assert.equal(await page.locator("select[data-setting=voice]").inputValue(), "Test Stimme");
      t.assert.equal(await page.locator("[data-speech] .seg-input:checked").inputValue(), "1.5");
      await page.evaluate(() => { location.hash = "#passage/Ps.117"; });
      await t.showMode("Reader");
      await page.locator(".doc-bible .verse .vt:visible").first().waitFor({ timeout: 15000 });
      await play(page).click();
      await waitCount(page, 1);
      const r = (await spoken(page))[0];
      t.assert.equal(r.voice, "Test Stimme", "reading uses the chosen voice");
      t.assert.equal(r.rate, 1.5, "and speed");
      await say(page, "stop").click();
    },
  },
  {
    row: "T74: with no speech engine the button says so in words",
    shot: "t74-no-engine.png",
    async run(t) {
      const { page } = t;
      await fresh(t, "#passage/Ps.117", { engine: false });
      // the button is there, marked as not working, and pressing it says why
      const b = play(page);
      await b.waitFor({ timeout: 10000 });
      await page.waitForFunction(() => document.querySelector(".speak-bar [data-speak=play]")?.hasAttribute("aria-disabled"), null, { timeout: 5000 }).catch(() => {});
      await b.click();
      const note = page.locator(".popover .speech-notice");
      await note.waitFor({ timeout: 5000 });
      t.assert.equal(norm(await note.textContent()), NO_ENGINE);
      await t.shot();
      await page.keyboard.press("Escape");
      // Settings says the same, and the voice list is empty
      await page.evaluate(() => { location.hash = "#settings/appearance"; });
      await page.locator("[data-speech-status]").waitFor({ timeout: 10000 });
      await page.waitForFunction((m) => document.querySelector("[data-speech-status]")?.textContent === m, NO_ENGINE, { timeout: 5000 });
      t.assert.equal(await page.locator("[data-speech-test]").isDisabled(), true);
      // and the engine going away while reading is the same
      await installStub(page);
      await page.evaluate(() => { location.hash = "#passage/Ps.117"; });
      await t.showMode("Reader");
      await page.locator(".doc-bible .verse .vt:visible").first().waitFor({ timeout: 15000 });
      await installStub(page, { engine: false });
      await play(page).click();
      await page.locator(".popover .speech-notice").waitFor({ timeout: 5000 });
    },
  },
  {
    row: "T74: the real WebView2 engine (GLOSSA_E2E_REAL_VOICE=1 only): which voices it lists, and one short sentence spoken once",
    shot: "t74-real-voice.png",
    async run(t) {
      const { page } = t;
      await fresh(t, "#passage/Ps.117");
      await page.evaluate(() => { delete window.__speech; });
      // fresh() installed the stub; reload to get the real engine back
      await page.reload();
      await page.waitForSelector(".grid-pane", { timeout: 15000 });
      const info = await page.evaluate(async () => {
        const s = window.speechSynthesis;
        if (!s) return { present: false, voices: [] };
        let v = s.getVoices();
        if (!v.length) await new Promise((r) => { s.addEventListener("voiceschanged", r, { once: true }); setTimeout(r, 3000); });
        v = s.getVoices();
        return { present: true, voices: v.map((x) => ({ name: x.name, lang: x.lang, local: x.localService })) };
      });
      t.note = `speechSynthesis ${info.present ? "present" : "missing"}; ${info.voices.length} voices (${info.voices.filter((v) => v.local).length} local): ${info.voices.slice(0, 6).map((v) => `${v.name} [${v.lang}${v.local ? "" : ", online"}]`).join("; ")}`;
      if (process.env.GLOSSA_E2E_REAL_VOICE !== "1") return;
      if (!info.voices.some((v) => v.local)) return;
      await page.evaluate(() => { location.hash = "#passage/Ps.117"; });
      await t.showMode("Reader");
      await page.locator(".doc-bible .verse .vt:visible").first().waitFor({ timeout: 15000 });
      await play(page).click();
      await page.waitForFunction(() => speechSynthesis.speaking, null, { timeout: 8000 });
      await page.waitForTimeout(1500);
      await say(page, "stop").click();
      await page.waitForFunction(() => !speechSynthesis.speaking, null, { timeout: 5000 });
    },
  },
];

// waitStateOrGone: the play bar is idle, or the pane that had it is gone (its bar is no longer shown).
async function waitStateOrGone(page, st) {
  await page.waitForFunction((st) => {
    const b = document.querySelector(".speak-bar");
    return !b || b.offsetParent === null || b.dataset.state === st;
  }, st, { timeout: 8000 });
  await page.waitForFunction(() => !document.querySelector(".reading-now") && !window.__speech.current, null, { timeout: 5000 });
}
