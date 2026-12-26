// T75b (F3): the interlinear display. Runs in the real app on the scratch library. The Hebrew and Greek modules are small
// test modules built from word lines in the STEPBible format that internal/bible/step_fixture_test.go writes (no download,
// no real data): TAHOT with Genesis 1 and a generated Psalm 119, TAGNT with John 1 and a generated John 6, and a copy of
// the Greek text as the importer made it before the interlinear change. The reinstall button is checked against a stub of
// bible.get, so nothing is fetched.

import { execFileSync } from "node:child_process";
import { mkdirSync } from "node:fs";
import { join } from "node:path";
import { repo } from "./app.mjs";

const PANE_MENU = "[aria-label='Pane menu']";
const scheme = async (t, which) => { await t.app.page.emulateMedia({ colorScheme: which }); await t.app.page.waitForTimeout(300); };
// The Interlinear button of a Bible that can show interlinear opens a small menu: Off, Inline, Pane (T109).
const chooseMode = async (page, button, mode) => { await button.click(); await page.locator(".popover .il-mode", { hasText: mode }).click(); };
const norm = (s) => s.replace(/\s+/g, " ").trim();

// writeModules builds the three test modules into the app's modules folder (the library copy this run owns), once per
// run: a second build would replace tahot.db while the app has it open, which Windows refuses.
const written = new Set();
function writeModules(t) {
  const dir = join(t.app.library, "modules");
  if (written.has(dir)) return;
  mkdirSync(dir, { recursive: true });
  execFileSync("go", ["test", "./internal/bible", "-run", "TestWriteSTEPFixture", "-count=1"], {
    cwd: repo, stdio: "inherit", env: { ...process.env, GLOSSA_STEP_FIXTURE_DIR: dir },
  });
  written.add(dir);
}

// open starts from a clean page with this Bible chosen and the passage open in the mode asked for.
async function open(t, module, hash, mode = "Study") {
  const { app } = t;
  await t.reset();
  await app.page.evaluate(([m, h]) => { localStorage.setItem("glossa.modules", JSON.stringify([m])); localStorage.removeItem("glossa.grid"); location.hash = h; }, [module, hash]);
  await app.page.reload();
  await app.page.waitForSelector(".grid-pane", { timeout: 15000 });
  await t.showMode(mode);
  await app.page.locator(".doc-bible .verse .vt:visible").first().waitFor({ timeout: 15000 });
  await t.settled();
}

const paneMenuItem = async (page, name) => {
  await page.locator(`${PANE_MENU}:visible`).first().click();
  return page.locator(".popover .menu-item", { hasText: name }).first();
};

async function turnOn(t) {
  const { page } = t.app;
  const item = await paneMenuItem(page, "Interlinear");
  await item.click();
  await page.locator(".doc-bible .il-verse:visible").first().waitFor({ timeout: 10000 });
  await t.settled();
}

// stacks reads the first verse's stacks, in the order of the page, with where each is.
const firstVerse = (page) => page.evaluate(() => {
  const v = [...document.querySelectorAll(".doc-bible .il-verse")].find((e) => e.offsetParent);
  const gen = (el, cls) => getComputedStyle(el.querySelector(cls), "::before").content.replace(/^"|"$/g, "");
  return {
    dir: v.getAttribute("dir"), lang: v.getAttribute("lang"),
    stacks: [...v.querySelectorAll(".il-stack")].map((s) => ({
      orig: s.querySelector(".il-orig").textContent, left: s.getBoundingClientRect().left, top: Math.round(s.getBoundingClientRect().top),
      translit: gen(s, ".il-translit"), gloss: gen(s, ".il-gloss"), strongs: gen(s, ".il-strongs"), morph: gen(s, ".il-morph"), lemma: gen(s, ".il-lemma"),
      shown: Object.fromEntries(["translit", "gloss", "strongs", "morph", "lemma"].map((k) => [k, getComputedStyle(s.querySelector(`.il-${k}`)).display !== "none"])),
      lineDir: getComputedStyle(s.querySelector(".il-gloss")).direction,
    })),
  };
});

// moreOptions opens the bar's folded options, where the choice of Greek words is, if they are not open already.
async function moreOptions(page) {
  await page.locator(".il-bar:visible .il-more[aria-expanded=false]").click({ timeout: 2000 }).catch(() => {});
}

export default [
  // T107: this check runs first on purpose: the Hebrew and Greek test modules are written into the library copy by the next
  // one, and until then the copy holds only the ordinary Bibles.
  {
    row: "T107: a Bible tab has an Interlinear button; without the Hebrew and Greek data it says so in one line and offers STEPBible's texts (no download here: bible.get is stubbed)",
    shot: "t107-il-offer.png",
    async run(t) {
      const { page } = t.app;
      const mods = await t.app.run("bible.modules");
      t.assert.equal(mods.some((m) => m.interlinear), false, "this check needs a library without the STEPBible texts");
      await t.app.resize(1536, 816);
      // T108: a Bible with Strong's numbers (engnet here) now has interlinear of its own, so the check uses one without.
      const plainId = mods.find((m) => !m.tagged && !m.interlinear).id;
      await open(t, plainId, "#passage/John.1");
      const btn = () => page.locator(".grid-tab.on .grid-tab-il:visible").first();
      t.assert.equal(await btn().getAttribute("aria-pressed"), "false");
      t.assert.match(await btn().getAttribute("title"), /Interlinear.*\(Alt\+I\)/, "the button says what it is and its key");
      await page.evaluate(() => {
        const app = window.go.main.App;
        const orig = app.Run.bind(app);
        window.__bibleGet = [];
        app.Run = (id, p) => {
          if (id !== "bible.get") return orig(id, p);
          window.__bibleGet.push(JSON.parse(p));
          return Promise.reject(JSON.stringify({ code: "unavailable", message: "no network in this test" }));
        };
      });
      await btn().click();
      const offer = page.locator(".il-offer:visible");
      await offer.waitFor({ timeout: 5000 });
      t.assert.match((await offer.locator(".il-offer-line").allTextContents()).join(" "), /needs the STEPBible texts, which are not installed/);
      t.assert.match(await offer.locator(".il-offer-line").first().textContent(), /has no Strong's numbers/);
      t.assert.ok(await offer.locator(".il-tagged-pick").count() > 0, "the installed Bibles with Strong's numbers are listed");
      t.assert.ok(await page.evaluate(() => document.activeElement?.classList.contains("il-tagged-pick")), "the offer has the keyboard");
      const get = offer.locator(".il-get");
      t.assert.equal((await get.textContent()).trim(), "Get the Hebrew and Greek interlinear data (STEPBible, CC BY 4.0)");
      await t.shot();
      // The offer goes to the install flow of Get Bibles, which asks for the size and licence first.
      await get.click();
      await page.waitForFunction(() => window.__bibleGet.length === 1);
      t.assert.deepEqual(await page.evaluate(() => window.__bibleGet[0]), { source: "stepbible", item: "TAHOT", preview: true });
      await page.locator(".doc-bible:visible .msg.error").waitFor({ timeout: 5000 });
      t.assert.equal(await get.isDisabled(), false, "a failed start can be tried again");
      await offer.locator(".il-offer-close").click();
      t.assert.equal(await page.locator(".il-offer:visible").count(), 0);
      // Alt+I asks the same, and the pane menu keeps its disabled item.
      await page.locator(".doc-bible .bible-text").first().focus();
      await page.keyboard.press("Alt+i");
      await page.locator(".il-offer:visible").waitFor({ timeout: 5000 });
      await page.keyboard.press("Alt+i");
      await page.locator(".il-offer:visible").waitFor({ state: "detached", timeout: 5000 });
      const item = await paneMenuItem(page, "Interlinear");
      t.assert.equal(await item.isDisabled(), true);
      await page.keyboard.press("Escape");
      // Read mode has no tabs: the button is in the top bar beside the version button.
      await t.showMode("Reader");
      const bar = page.locator(".reader-controls .grid-tools .grid-tab-il:visible");
      await bar.waitFor({ timeout: 5000 });
      t.assert.equal(await page.locator(".reader-controls .grid-tools .grid-tab-ver:visible").count(), 1);
      await bar.click();
      await page.locator(".il-offer:visible").waitFor({ timeout: 5000 });
      await t.shot("t107-il-offer-read.png");
    },
  },
  {
    row: "T75b: Interlinear is on the pane menu of a TAHOT or TAGNT tab; turning it on draws word stacks and is remembered in the tab",
    shot: "t75-01-on.png",
    async run(t) {
      const { page } = t.app;
      writeModules(t);
      const mods = await t.app.run("bible.modules");
      const by = Object.fromEntries(mods.map((m) => [m.id, m.interlinear ?? ""]));
      t.assert.deepEqual([by.tahot, by.tagnt, by.stepold], ["ready", "ready", "old"], JSON.stringify(by));
      t.assert.equal(by.engnet ?? by.netfree ?? "", "", "an ordinary Bible has no interlinear");

      // A Bible without the original: the menu item is there and says what it needs.
      await open(t, mods.find((m) => !m.interlinear && !m.tagged)?.id ?? "netfree", "#passage/Gen.1");
      let item = await paneMenuItem(page, "Interlinear");
      t.assert.equal(await item.isDisabled(), true);
      t.assert.match(await item.textContent(), /needs one Bible with Strong's numbers/);
      await page.keyboard.press("Escape");

      await open(t, "tahot", "#passage/Gen.1");
      t.assert.equal(await page.locator(".doc-bible .il-verse").count(), 0, "off until asked for");
      await turnOn(t);
      t.assert.equal(await page.locator(".doc-bible:visible .il-verse").count(), 3, "Genesis 1 of the fixture has three verses");
      t.assert.equal(await page.locator(".il-bar:visible").count(), 1);
      item = await paneMenuItem(page, "Turn off interlinear");
      t.assert.equal(await item.isDisabled(), false);
      await page.keyboard.press("Escape");
      await t.shot();
    },
  },
  {
    row: "T75b: Hebrew runs right to left (first word at the right, verse number at the right, lines inside a stack left to right); Greek runs left to right",
    shot: "t75-02-direction.png",
    async run(t) {
      const { page } = t.app;
      await open(t, "tahot", "#passage/Gen.1");
      await turnOn(t);
      const heb = await firstVerse(page);
      t.assert.equal(heb.dir, "rtl");
      t.assert.equal(heb.lang, "he");
      t.assert.deepEqual(heb.stacks.slice(0, 4).map((s) => s.orig), ["בְּרֵאשִׁ֖ית", "בָּרָ֣א", "אֱלֹהִ֑ים", "אֵ֥ת"], "stacks are in the order of the original");
      const lefts = heb.stacks.slice(0, 4).map((s) => s.left);
      t.assert.ok(lefts.every((x, i) => i === 0 || x < lefts[i - 1]), `each next word is further left: ${lefts}`);
      t.assert.equal(heb.stacks[0].lineDir, "ltr", "the English line inside a Hebrew stack is left to right");
      t.assert.equal(heb.stacks[0].gloss, "in/ beginning", "the split between prefix and word shows in the English");
      t.assert.equal(heb.stacks[0].translit, "be./re.Shit");
      const num = await page.evaluate(() => { const v = [...document.querySelectorAll(".doc-bible .il-verse")].find((e) => e.offsetParent); return v.querySelector(".vnum").getBoundingClientRect().left; });
      t.assert.ok(num > lefts[0], "the verse number is at the right, before the first word");
      // a wrapped verse starts again at the right
      await t.app.resize(560, 900);
      await t.settled();
      const w = await firstVerse(page);
      const rows = [...new Set(w.stacks.map((s) => s.top))];
      t.assert.ok(rows.length >= 2, `the verse wraps at a narrow width (${rows.length} rows)`);
      const firstOfRows = rows.map((r) => Math.max(...w.stacks.filter((s) => s.top === r).map((s) => s.left)));
      t.assert.ok(Math.max(...firstOfRows) - Math.min(...firstOfRows) < 80, `every row starts at the right: ${firstOfRows}`);
      await t.app.resize(1480, 950);
      await t.settled();

      await open(t, "tagnt", "#passage/John.1");
      await turnOn(t);
      const grc = await firstVerse(page);
      t.assert.equal(grc.dir, "ltr");
      t.assert.deepEqual(grc.stacks.slice(0, 3).map((s) => s.orig), ["Ἐν", "ἀρχῇ", "ἦν"]);
      const gl = grc.stacks.slice(0, 3).map((s) => s.left);
      t.assert.ok(gl.every((x, i) => i === 0 || x > gl[i - 1]), `each next word is further right: ${gl}`);
      t.assert.equal(grc.stacks[1].gloss, "[the] beginning", "supplied words are shown as the source has them");
      t.assert.equal(grc.stacks[1].translit, "archē");
      await t.shot();
    },
  },
  {
    row: "T75b: the line options (transliteration, English, Strong's, grammar, lemma) switch lines on and off, and are remembered and shared by Reader and Study",
    shot: "t75-03-lines.png",
    async run(t) {
      const { page } = t.app;
      await open(t, "tahot", "#passage/Gen.1", "Study");
      await turnOn(t);
      let s = (await firstVerse(page)).stacks[0];
      t.assert.deepEqual(s.shown, { translit: true, gloss: true, strongs: false, morph: false, lemma: false }, "Study starts with the main lines");
      const box = (k) => page.locator(`.il-bar:visible input[data-line=${k}]`);
      for (const k of ["strongs", "morph", "lemma"]) await box(k).check();
      s = (await firstVerse(page)).stacks[0];
      t.assert.deepEqual([s.strongs, s.morph, s.lemma], ["H9003/H7225", "HR/Ncfsa", "רֵאשִׁית"], "Strong's of each part, grammar code, lemma");
      await box("gloss").uncheck();
      s = (await firstVerse(page)).stacks[0];
      t.assert.deepEqual(s.shown, { translit: true, gloss: false, strongs: true, morph: true, lemma: true });
      await box("gloss").check();

      // Chosen once, the same in the Reader (whose own default is original plus English).
      await t.showMode("Reader");
      await page.locator(".doc-bible .il-verse:visible").first().waitFor({ timeout: 10000 });
      await t.settled();
      s = (await firstVerse(page)).stacks[0];
      t.assert.deepEqual(s.shown, { translit: true, gloss: true, strongs: true, morph: true, lemma: true }, "the Reader uses the lines chosen in Study");
      // and kept on this device
      await page.reload();
      await page.locator(".doc-bible .il-verse:visible").first().waitFor({ timeout: 15000 });
      s = (await firstVerse(page)).stacks[0];
      t.assert.equal(s.shown.lemma, true);
      await t.shot();
    },
  },
  {
    row: "T75b: Reader default is original plus English; Study default is all the main lines (screenshots, light and dark)",
    shot: "t75-reader-hebrew-light.png",
    async run(t) {
      const { page } = t.app;
      await open(t, "tahot", "#passage/Gen.1", "Reader");
      await turnOn(t);
      const s = (await firstVerse(page)).stacks[0];
      t.assert.deepEqual(s.shown, { translit: false, gloss: true, strongs: false, morph: false, lemma: false }, "the Reader shows the original and the English");
      await scheme(t, "light");
      await t.shot("t75-reader-hebrew-light.png");
      await scheme(t, "dark");
      await t.shot("t75-reader-hebrew-dark.png");
      await scheme(t, "light");
      await open(t, "tagnt", "#passage/John.1", "Reader");
      await turnOn(t);
      await t.shot("t75-reader-greek-light.png");
      await scheme(t, "dark");
      await t.shot("t75-reader-greek-dark.png");
      await scheme(t, "light");

      // Study with all the lines
      for (const [mod, hash, name] of [["tahot", "#passage/Gen.1", "genesis1"], ["tagnt", "#passage/John.1", "john1"]]) {
        await open(t, mod, hash, "Study");
        await turnOn(t);
        for (const k of ["strongs", "morph", "lemma"]) await page.locator(`.il-bar:visible input[data-line=${k}]`).check();
        await scheme(t, "light");
        await t.app.shot(`t75-study-${name}-light.png`);
        await scheme(t, "dark");
        await t.app.shot(`t75-study-${name}-dark.png`);
        await scheme(t, "light");
      }
    },
  },
  {
    row: "T75b: copying selected stacks copies the original words only, and a click on a stack opens the word study for its Strong's number",
    shot: "t75-05-word.png",
    async run(t) {
      const { page } = t.app;
      await open(t, "tagnt", "#passage/John.1");
      await turnOn(t);
      const copied = await page.evaluate(() => {
        const vt = [...document.querySelectorAll(".doc-bible .il-verse .vt")].find((e) => e.offsetParent);
        const r = document.createRange();
        r.selectNodeContents(vt);
        const sel = getSelection();
        sel.removeAllRanges();
        sel.addRange(r);
        const out = sel.toString();
        sel.removeAllRanges();
        return out;
      });
      t.assert.equal(norm(copied), "Ἐν ἀρχῇ ἦν ὁ Λόγος θεὸν", "the selection holds the original words");
      t.assert.equal(await page.evaluate(() => [...document.querySelectorAll(".doc-bible .il-verse .vt")].find((e) => e.offsetParent).textContent.replace(/\s+/g, " ").trim()), "Ἐν ἀρχῇ ἦν ὁ Λόγος θεὸν");

      const stack = page.locator(".doc-bible .il-verse:visible .il-stack").nth(4);
      t.assert.match(await stack.getAttribute("title"), /Word · Logos · G3056 · N-NSM/, "hover says what the stack holds");
      await stack.click();
      await page.locator("#rightbar .word-facts, .sidebar .word-facts").first().waitFor({ timeout: 10000 });
      t.assert.match(await page.locator(".word-facts").first().textContent(), /G3056/);
      await t.shot();
    },
  },
  {
    row: "T75b: an old-format STEPBible module offers 'Reinstall to get interlinear lines' (no download here: bible.get is stubbed) and still shows its words",
    shot: "t75-06-old.png",
    async run(t) {
      const { page } = t.app;
      await open(t, "stepold", "#passage/John.1");
      await turnOn(t);
      const v = await firstVerse(page);
      t.assert.deepEqual(v.stacks.slice(0, 2).map((s) => s.orig), ["Ἐν", "ἀρχῇ"], "an old module still shows its words");
      t.assert.equal(v.stacks[1].translit, "", "but not the transliteration");
      t.assert.equal(v.stacks[1].gloss, "[the] beginning");
      t.assert.equal(await page.locator(".il-bar:visible input[data-line=translit]").isDisabled(), true);
      t.assert.equal(await page.locator(".il-bar:visible input[data-line=lemma]").isDisabled(), true);
      const btn = page.locator(".il-bar:visible .il-reinstall");
      t.assert.equal(await btn.textContent(), "Reinstall to get interlinear lines");
      await page.evaluate(() => {
        const app = window.go.main.App;
        const orig = app.Run.bind(app);
        window.__bibleGet = [];
        app.Run = (id, p) => {
          if (id !== "bible.get") return orig(id, p);
          window.__bibleGet.push(JSON.parse(p));
          return Promise.reject(JSON.stringify({ code: "unavailable", message: "no network in this test" }));
        };
      });
      await t.shot();
      await btn.click();
      await page.waitForFunction(() => window.__bibleGet.length === 1);
      t.assert.deepEqual(await page.evaluate(() => window.__bibleGet[0]), { source: "stepbible", item: "TAGNT", id: "stepold", replace: true, accept_licence: true });
      await page.locator(".doc-bible:visible .msg.error").waitFor({ timeout: 5000 });
      t.assert.equal(await page.locator(".il-bar:visible .il-reinstall").isDisabled(), false, "a failed reinstall can be tried again");
      // the new module has no prompt
      await open(t, "tagnt", "#passage/John.1");
      await turnOn(t);
      t.assert.equal(await page.locator(".il-bar:visible .il-reinstall").count(), 0);
    },
  },
  {
    row: "T84b: a Greek text that records the SBL edition offers the choice between Nestle-Aland and SBL words; an old copy does not",
    shot: "t84-sbl-choice-light.png",
    async run(t) {
      const { page } = t.app;
      const origs = async () => (await firstVerse(page)).stacks.map((s) => s.orig);
      await page.evaluate(() => localStorage.removeItem("glossa.interlinear.edition"));
      await open(t, "tagnt", "#passage/John.1", "Study");
      await turnOn(t);
      await moreOptions(page);
      const radios = page.locator(".il-bar:visible input[name=il-edition]");
      t.assert.equal(await radios.count(), 2);
      t.assert.deepEqual((await origs()).slice(0, 6), ["Ἐν", "ἀρχῇ", "ἦν", "ὁ", "Λόγος", "θεὸν"], "Nestle-Aland words by default");
      t.assert.equal((await origs()).includes("καὶ"), false, "a word only the SBL edition has is not in the Nestle-Aland reading");

      // the SBL reading: one word less (NA only) and one word more (SBL only)
      await page.locator(".il-bar:visible input[data-edition=sbl]").check();
      await page.waitForFunction(() => [...document.querySelectorAll(".doc-bible .il-verse")].find((e) => e.offsetParent)?.querySelectorAll(".il-stack").length === 6);
      await t.settled();
      t.assert.deepEqual(await origs(), ["Ἐν", "ἀρχῇ", "ὁ", "Λόγος", "θεὸν", "καὶ"], "SBL words: ἦν is out and καὶ is in");
      t.assert.match(await page.locator(".il-bar:visible .il-editions").textContent(), /SBL \(Holmes 2010\): words as STEPBible marks them, in NA28 spelling/, "the choice says what it is");
      // the stored text and copying still follow the Nestle-Aland text for the verses that differ: no word highlights are drawn there
      t.assert.equal(await page.locator(".doc-bible:visible .il-verse .vt[data-sbl]").count(), 1, "only John 1:1 differs");
      await scheme(t, "light");
      await t.shot("t84-sbl-choice-light.png");

      // kept on this device, shared by Reader and Study
      await t.showMode("Reader");
      await page.locator(".doc-bible .il-verse:visible").first().waitFor({ timeout: 10000 });
      await t.settled();
      t.assert.equal((await origs()).includes("καὶ"), true, "the Reader uses the reading chosen in Study");
      await moreOptions(page);
      await page.locator(".il-bar:visible input[data-edition=na]").check();
      await page.waitForFunction(() => ![...document.querySelectorAll(".doc-bible .il-verse")].find((e) => e.offsetParent)?.textContent.includes("καὶ"));
      t.assert.equal((await origs()).includes("ἦν"), true);

      // a copy installed before the SBL edition was recorded has no choice, and shows the Nestle-Aland words
      await page.evaluate(() => localStorage.setItem("glossa.interlinear.edition", "sbl"));
      await open(t, "stepold", "#passage/John.1");
      await turnOn(t);
      t.assert.equal(await page.locator(".il-bar:visible input[name=il-edition]").count(), 0);
      t.assert.equal((await origs()).includes("καὶ"), false);
      await page.evaluate(() => localStorage.removeItem("glossa.interlinear.edition"));
    },
  },
  {
    row: "T75b: Read aloud in interlinear mode reads the English line, in English",
    shot: "t75-07-aloud.png",
    async run(t) {
      const { page } = t.app;
      await open(t, "tahot", "#passage/Gen.1", "Reader");
      await page.evaluate(() => {
        const log = { spoken: [], current: null };
        window.__speech = log;
        window.SpeechSynthesisUtterance = class { constructor(text) { this.text = text; this.rate = 1; this.voice = null; this.lang = ""; this.pitch = 1; } };
        const voices = [{ name: "Test Voice One", lang: "en-US", voiceURI: "Test Voice One", localService: true, default: true }];
        Object.defineProperty(window, "speechSynthesis", { configurable: true, writable: true, value: {
          getVoices: () => voices, get speaking() { return !!log.current; },
          speak(u) { log.current = u; log.spoken.push({ text: u.text, lang: u.lang }); },
          cancel() { log.current = null; }, pause() {}, resume() {}, addEventListener() {}, removeEventListener() {},
        } });
      });
      await turnOn(t);
      await page.locator(".speak-bar [data-speak=play]:visible").first().click();
      // the chapter heading is read first; the voice finishes it, then the first verse is read
      await page.waitForFunction(() => window.__speech.spoken.length >= 1, null, { timeout: 8000 });
      await page.evaluate(() => { const u = window.__speech.current; window.__speech.current = null; u.onend?.({}); });
      await page.waitForFunction(() => window.__speech.spoken.some((s) => /beginning/.test(s.text)), null, { timeout: 8000 });
      const sp = await page.evaluate(() => window.__speech.spoken);
      const verse1 = sp.find((s) => /beginning/.test(s.text));
      t.assert.equal(norm(verse1.text), "in beginning he created God the heavens and the earth");
      t.assert.ok(/^en/i.test(verse1.lang) || verse1.lang === "", `spoken in English, not Hebrew: "${verse1.lang}"`);
      await page.locator(".speak-bar [data-speak=stop]:visible").first().click().catch(() => {});
      await t.shot();
    },
  },
  {
    row: "T75b: Psalm 119 (176 verses) renders as stacks quickly and scrolls smoothly",
    shot: "t75-08-psalm119.png",
    async run(t) {
      const { page } = t.app;
      await open(t, "tahot", "#passage/Gen.1", "Study");
      await turnOn(t);
      const ms = await page.evaluate(() => new Promise((done) => {
        const t0 = performance.now();
        location.hash = "#passage/Ps.119";
        const tick = () => {
          const n = [...document.querySelectorAll(".doc-bible .il-verse")].filter((e) => e.offsetParent).length;
          if (n === 176) done(performance.now() - t0); else requestAnimationFrame(tick);
        };
        tick();
      }));
      const stacks = await page.locator(".doc-bible:visible .il-stack").count();
      console.log(`      Psalm 119: ${stacks} stacks, 176 verses, ${Math.round(ms)} ms from the passage change to the last verse on screen`);
      t.assert.ok(ms < 3000, `rendered in ${Math.round(ms)} ms`);
      await t.settled();
      const frames = await page.evaluate(() => new Promise((done) => {
        const sc = [...document.querySelectorAll("*")].filter((e) => e.offsetParent && e.scrollHeight > e.clientHeight + 200 && /auto|scroll/.test(getComputedStyle(e).overflowY)).sort((a, b) => b.scrollHeight - a.scrollHeight)[0];
        if (!sc) return done(null);
        const gaps = [];
        let last = performance.now(), n = 0;
        const step = () => {
          const now = performance.now();
          gaps.push(now - last);
          last = now;
          sc.scrollTop += sc.scrollHeight / 120;
          if (++n < 120) requestAnimationFrame(step); else done({ max: Math.round(Math.max(...gaps)), mean: Math.round(gaps.reduce((a, b) => a + b, 0) / gaps.length * 10) / 10, height: sc.scrollHeight });
        };
        requestAnimationFrame(step);
      }));
      console.log(`      Scrolling Psalm 119 (${frames?.height}px): mean frame ${frames?.mean} ms, longest ${frames?.max} ms`);
      t.assert.ok(frames && frames.max < 250, JSON.stringify(frames));
      await t.shot();
    },
  },
  {
    row: "T75b: the mode is remembered by the tab across a restart of the app",
    shot: "t75-09-restart.png",
    async run(t) {
      await open(t, "tahot", "#passage/Gen.1");
      await turnOn(t);
      await t.app.restart();
      const { page } = t.app;
      await page.waitForSelector(".shell", { timeout: 30000 });
      await page.locator(".doc-bible .il-verse:visible").first().waitFor({ timeout: 20000 });
      t.assert.equal((await firstVerse(page)).dir, "rtl");
      // and it can be turned off again
      const item = await paneMenuItem(page, "Turn off interlinear");
      await item.click();
      await page.waitForFunction(() => ![...document.querySelectorAll(".doc-bible .il-verse")].some((e) => e.offsetParent));
      t.assert.equal(await page.locator(".il-bar:visible").count(), 0);
      await t.shot();
    },
  },
  {
    row: "T107: the Interlinear button turns interlinear on and off (Study, Read and Alt+I); on an ordinary Bible it opens the installed Hebrew or Greek text",
    shot: "t107-il-on-1536-light.png",
    async run(t) {
      const { page } = t.app;
      writeModules(t);
      const mods = await t.app.run("bible.modules");
      const plain = mods.find((m) => !m.interlinear && !m.tagged && !["tahot", "tagnt", "stepold"].includes(m.id)).id;
      await t.app.resize(1536, 816);
      await open(t, "tahot", "#passage/Gen.1", "Study");
      const btn = () => page.locator(".grid-tab.on .grid-tab-il:visible").first();
      t.assert.equal(await btn().getAttribute("aria-pressed"), "false");
      await chooseMode(page, btn(), /^Inline/);
      await page.locator(".doc-bible .il-verse:visible").first().waitFor({ timeout: 10000 });
      t.assert.equal(await btn().getAttribute("aria-pressed"), "true");
      t.assert.match(await btn().getAttribute("title"), /Interlinear: off, inline or pane/);
      await t.shot("t107-il-on-1536-light.png");
      await scheme(t, "dark");
      await t.shot("t107-il-on-1536-dark.png");
      await scheme(t, "light");
      await chooseMode(page, btn(), /^Off/);
      await page.waitForFunction(() => ![...document.querySelectorAll(".doc-bible .il-verse")].some((e) => e.offsetParent));
      t.assert.equal(await btn().getAttribute("aria-pressed"), "false");
      // Alt+I from the text
      await page.locator(".doc-bible .bible-text").first().focus();
      await page.keyboard.press("Alt+i");
      await page.locator(".doc-bible .il-verse:visible").first().waitFor({ timeout: 10000 });
      await page.keyboard.press("Alt+i");
      await page.waitForFunction(() => ![...document.querySelectorAll(".doc-bible .il-verse")].some((e) => e.offsetParent));
      // Read mode, at the narrower size
      await t.app.resize(900, 700);
      await t.showMode("Reader");
      const bar = page.locator(".reader-controls .grid-tab-il:visible");
      await chooseMode(page, bar, /^Inline/);
      await page.locator(".doc-bible .il-verse:visible").first().waitFor({ timeout: 10000 });
      t.assert.equal(await bar.getAttribute("aria-pressed"), "true");
      await t.shot("t107-il-on-read-900-light.png");
      await scheme(t, "dark");
      await t.shot("t107-il-on-read-900-dark.png");
      await scheme(t, "light");
      await chooseMode(page, bar, /^Off/);
      await page.waitForFunction(() => ![...document.querySelectorAll(".doc-bible .il-verse")].some((e) => e.offsetParent));
      // An ordinary Bible: the button opens the Greek text for a New Testament passage, the Hebrew for an Old Testament one.
      await t.app.resize(1536, 816);
      await open(t, plain, "#passage/John.1", "Study");
      await btn().click();
      // T108: with Bibles that have Strong's numbers installed, the button lists them beside the original text.
      await page.locator(".il-offer:visible .il-use-original").click();
      await page.locator(`.doc-bible .il-verse:visible`).first().waitFor({ timeout: 10000 });
      const seen = await page.evaluate(() => [...document.querySelectorAll(".doc-bible .vt")].map((e) => e.dataset.module + "@" + !!e.offsetParent));
      t.assert.equal(await page.locator(`.doc-bible .vt[data-module="tagnt"]:visible`).count() > 0, true, "the Greek text is the one shown: " + seen.join(","));
      t.assert.equal(await page.locator(".grid-tab.on .grid-tab-ver-text").textContent(), "TAGNT");
      t.assert.equal(await btn().getAttribute("aria-pressed"), "true");
      await open(t, plain, "#passage/Gen.1", "Study");
      await btn().click();
      await page.locator(".il-offer:visible .il-use-original").click();
      await page.locator('.doc-bible .il-verse:visible').first().waitFor({ timeout: 10000 });
      t.assert.equal(await page.locator('.doc-bible .vt[data-module="tahot"]:visible').count() > 0, true, "the Hebrew text for the Old Testament");
      // Choosing an ordinary Bible again takes the tab out of interlinear.
      await page.locator(".grid-tab.on .grid-tab-ver:visible").first().click();
      await page.locator(`.popover .bible-pick[data-m="${plain}"]`).click();
      await page.waitForFunction(() => ![...document.querySelectorAll(".doc-bible .il-verse")].some((e) => e.offsetParent));
      t.assert.equal(await btn().getAttribute("aria-pressed"), "false", "the button no longer shows it on");
    },
  },
  {
    row: "T86: a Greek letter with a grave accent is drawn as one glyph, so the word is as wide as the same word without the accent",
    shot: "t86-greek-accent.png",
    async run(t) {
      const { page } = t.app;
      writeModules(t);
      await open(t, "tagnt", "#passage/John.1");
      await turnOn(t);
      const m = await page.evaluate(async () => {
        await document.fonts.ready;
        const stack = [...document.querySelectorAll(".doc-bible .il-stack")].find((e) => e.offsetParent && e.querySelector(".il-orig").textContent === "θεὸν");
        const orig = stack.querySelector(".il-orig");
        const probe = (text, family) => {
          const s = document.createElement("span");
          s.style.cssText = "position:absolute;visibility:hidden;white-space:nowrap;font-size:1.35em;" + (family ? `font-family:${family};` : "");
          s.textContent = text;
          orig.appendChild(s);
          const w = s.getBoundingClientRect().width;
          s.remove();
          return w;
        };
        return {
          codes: [...orig.textContent].map((c) => c.codePointAt(0).toString(16)),
          family: getComputedStyle(orig).fontFamily,
          withGrave: probe("θεὸν"), without: probe("θεον"),
          georgiaWith: probe("θεὸν", "Georgia"), georgiaWithout: probe("θεον", "Georgia"),
          loaded: document.fonts.check('16px "Glossa Greek"', "ὸ"),
        };
      });
      console.log(`      ${JSON.stringify(m)}`);
      t.assert.deepEqual(m.codes, ["3b8", "3b5", "1f78", "3bd"], "the displayed word keeps the precomposed letter");
      t.assert.ok(m.family.startsWith('"Glossa Greek"'), m.family);
      t.assert.ok(Math.abs(m.withGrave - m.without) <= 1, `with grave ${m.withGrave}px, without ${m.without}px`);
      await t.shot();
    },
  },
];
