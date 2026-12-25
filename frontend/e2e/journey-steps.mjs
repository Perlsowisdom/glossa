// The student journey, step by step (journey.mjs runs it). One student studies Romans 8:28-39 in one sitting, with real
// clicks and typing in the real window. Three things are not the real ones: Windows' own "choose files" and "save as"
// windows, which answer with a path at once, and the clipboard, which stays inside the page so yours is not overwritten.
//
// j.see(id, ok, what) notes something a person would notice and goes on; a step only throws when nothing after it could work.

import { execFileSync } from "node:child_process";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { inflateRawSync } from "node:zlib";
import { pdf, zip } from "./fixtures.mjs";

export const BOOK = "A Short Commentary on Romans 8";
export const LECTURE = "romans-lecture";
const NOTE = "The golden chain";
const PAPER = "More than Conquerors: Romans 8:28-39";
const SERMON = "Nothing Can Separate Us";
export const QUOTE = "God bends all things toward good";

// The hosts the texts come from: public-domain and openly licensed Bibles, lexicons and commentaries, as a student gets them.
export const HOSTS = ["crosswire.org", "ebible.org", "bible.helloao.org", "raw.githubusercontent.com", "media.githubusercontent.com", "a.openbible.info", "bereanbible.com"];

const xhtml = (body) => `<?xml version="1.0" encoding="UTF-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title></head><body>${body}</body></html>`;
const paras = (n, text) => Array.from({ length: n }, (_, i) => `<p>${i + 1}. ${text}</p>`).join("");

// commentary is a made-up book on the passage, with an author, a publisher and a year to cite.
function commentary() {
  return zip([
    ["mimetype", "application/epub+zip"],
    ["META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="c.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`],
    ["c.opf", `<?xml version="1.0" encoding="UTF-8"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="u"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="u">urn:uuid:student-romans</dc:identifier><dc:title>${BOOK}</dc:title><dc:creator>Anna Whitfield</dc:creator><dc:publisher>Harbour Press</dc:publisher><dc:date>1911</dc:date><dc:language>en</dc:language><dc:rights>Public domain</dc:rights></metadata><manifest><item id="n" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/><item id="a" href="a.xhtml" media-type="application/xhtml+xml"/><item id="b" href="b.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/><itemref idref="b"/></spine></package>`],
    ["nav.xhtml", `<?xml version="1.0" encoding="UTF-8"?><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><body><nav epub:type="toc"><ol><li><a href="a.xhtml">Romans 8:28-30</a></li><li><a href="b.xhtml">Romans 8:31-39</a></li></ol></nav></body></html>`],
    ["a.xhtml", xhtml(`<h1>Romans 8:28-30</h1><p id="q">Paul does not say that all things are good, but that ${QUOTE}.</p>${paras(14, "The purpose of God stands behind the calling of the believer, and the chain of verbs from foreknew to glorified has no broken link.")}`)],
    ["b.xhtml", xhtml(`<h1>Romans 8:31-39</h1><p>The questions of the paragraph are the questions of a courtroom, and each is left without an accuser.</p>${paras(14, "Neither height nor depth can separate the church from the love of Christ.")}`)],
  ]);
}

const rail = (page, name) => page.locator(".rail .rail-item", { hasText: new RegExp(`^${name}$`) }).first();

// spot finds words on screen inside the elements a selector names: where they start and end, as a reader's eye does.
async function spot(page, selector, words) {
  const find = () => page.evaluate(([selector, words]) => {
    for (const el of [...document.querySelectorAll(selector)].filter((e) => e.getClientRects().length)) {
      const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      for (let n = walk.nextNode(); n; n = walk.nextNode()) {
        const i = n.data.indexOf(words);
        if (i < 0) continue;
        const r = document.createRange();
        r.setStart(n, i);
        r.setEnd(n, i + words.length);
        const box = r.getBoundingClientRect();
        if (box.top < 110 || box.bottom > innerHeight - 60) n.parentElement.scrollIntoView({ block: "center" });
        const rs = r.getClientRects(), a = rs[0], b = rs[rs.length - 1];
        return { x1: a.left + 1, y1: a.top + a.height / 2, x2: b.right - 1, y2: b.top + b.height / 2 };
      }
    }
    return null;
  }, [selector, words]);
  if (!(await find())) throw new Error(`"${words}" is not on screen in ${selector}`);
  await page.waitForTimeout(400); // a scroll to it has ended
  return find();
}
const verse = (module, n) => `.doc-bible .vt[data-module="${module}"][data-tb="450080${n}"]`;

// drag selects words with the mouse, from the first letter to the last.
async function drag(page, selector, words) {
  const p = await spot(page, selector, words);
  await page.mouse.move(p.x1, p.y1);
  await page.mouse.down();
  for (const [x, y] of [[(p.x1 + p.x2) / 2, (p.y1 + p.y2) / 2], [p.x2, p.y2]]) {
    await page.mouse.move(x, y, { steps: 4 });
    await page.waitForTimeout(60);
  }
  await page.mouse.up();
  await page.waitForTimeout(100);
  await page.locator(".mark-bar").waitFor({ timeout: 5000 });
}
async function twice(page, selector, word) {
  const p = await spot(page, selector, word);
  // At a hand's speed: two clicks with no time between them are not what a person does, and Glossa takes them differently.
  await page.mouse.move((p.x1 + p.x2) / 2, p.y1);
  for (const clickCount of [1, 2]) {
    await page.mouse.down({ clickCount });
    await page.waitForTimeout(60);
    await page.mouse.up({ clickCount });
    await page.waitForTimeout(80);
  }
  await page.locator(".mark-bar").waitFor({ timeout: 5000 });
}
const mark = (page, name) => page.locator(".mark-bar").getByRole("button", { name }).click();
// away closes a popover or toolbar and drops the selection.
async function away(page) {
  await page.keyboard.press("Escape");
  await page.evaluate(() => getSelection().removeAllRanges());
  await page.locator(".popover:visible, .mark-bar").first().waitFor({ state: "detached", timeout: 3000 }).catch(() => {});
  await page.waitForTimeout(500); // past the double-click time
}
const focused = (page) => page.evaluate(() => { const e = document.activeElement; return e.getAttribute("aria-label") || e.placeholder || e.className || e.tagName; });
const place = (page) => page.locator(".place-input:visible").inputValue();
const sideTool = (page, name) => page.locator("#rightbar").getByRole("tab", { name, exact: true });
const type = (page, text) => page.keyboard.type(text, { delay: 8 });

async function goTo(j, ref) {
  const { page } = j;
  await page.locator(".place-input:visible").click();
  await page.keyboard.press("Control+a");
  await type(page, ref);
  await page.keyboard.press("Enter");
}

async function search(page, words) {
  const box = page.locator(".search-drop-pop input:visible");
  if (!(await box.count())) await rail(page, "Search").click();
  await box.click(); // whatever held the keyboard, a student clicks the box
  await type(page, words);
  await page.keyboard.press("Enter");
  await page.locator(".view:visible h1", { hasText: "Search" }).waitFor({ timeout: 5000 });
}
const kind = (page, name) => page.getByRole("tablist", { name: "What to search" }).getByRole("tab", { name, exact: true });
const results = (page) => page.locator(".view:visible").first();

// cut says which of these elements show less than the whole of their text.
const cut = (page, selector) => page.evaluate((sel) => [...document.querySelectorAll(sel)].filter((e) => e.getClientRects().length && e.scrollWidth > e.clientWidth + 1).map((e) => e.textContent.trim()), selector);

// readDocx opens a Word file the way Word does: the zip, then the paragraphs with their styles and the footnotes.
export function readDocx(path) {
  const b = readFileSync(path);
  const part = (name) => {
    let at = b.readUInt32LE(b.lastIndexOf(Buffer.from([0x50, 0x4b, 5, 6])) + 16);
    while (b.readUInt32LE(at) === 0x02014b50) {
      const [size, n, x, c, off] = [b.readUInt32LE(at + 20), b.readUInt16LE(at + 28), b.readUInt16LE(at + 30), b.readUInt16LE(at + 32), b.readUInt32LE(at + 42)];
      if (b.toString("utf8", at + 46, at + 46 + n) === name) {
        const from = off + 30 + b.readUInt16LE(off + 26) + b.readUInt16LE(off + 28);
        const body = b.subarray(from, from + size);
        return (b.readUInt16LE(at + 10) ? inflateRawSync(body) : body).toString("utf8");
      }
      at += 46 + n + x + c;
    }
    return "";
  };
  const text = (xml) => xml.replace(/<[^>]+>/g, "").replaceAll("&quot;", '"').replaceAll("&apos;", "'").replaceAll("&#39;", "'").replaceAll("&lt;", "<").replaceAll("&gt;", ">").replaceAll("&amp;", "&").trim();
  const paragraphs = (part("word/document.xml").match(/<w:p[ >].*?<\/w:p>/gs) ?? []).map((p) => ({ style: /<w:pStyle w:val="([^"]+)"/.exec(p)?.[1] ?? "", text: text(p), note: p.includes("<w:footnoteReference") }));
  return { paragraphs, footnotes: text(part("word/footnotes.xml")) };
}

// saveWord saves the open page through Print or save, checks that the file opens, and gives back what is in it.
async function saveWord(j, name) {
  const { page } = j;
  const path = join(dirname(j.app.library), "downloads", `${name}.docx`);
  await j.pick(path);
  await page.keyboard.press("Control+p");
  const dlg = page.locator("dialog[open]");
  await dlg.locator(".paper *").first().waitFor({ timeout: 10000 });
  await j.look(`${name}-export`);
  await j.quick(`${name}-word`, "Saving as Word", () => dlg.getByRole("button", { name: "Word", exact: true }).click(), () => dlg.getByText(/^Saved Word/).waitFor({ timeout: 20000 }));
  await dlg.getByRole("button", { name: "Close" }).click();
  // Pandoc, when this computer has it, is a second reader that did not come from here.
  try { execFileSync("pandoc", [path, "-t", "plain"], { stdio: "pipe", timeout: 20000 }); } catch (e) { if (e.code !== "ENOENT") throw new Error(`Pandoc cannot open ${name}.docx: ${e.message}`); }
  return readDocx(path);
}

const main = (page) => page.locator(".rich-text[contenteditable=true]:visible").filter({ hasNot: page.locator("#rightbar *") }).first();
const saved = (page) => page.waitForFunction(() => [...document.querySelectorAll(".save-state")].filter((e) => e.getClientRects().length).every((e) => e.dataset.state === "saved"), null, { timeout: 10000 });

// install gets one text from Get Bibles: choose the kind, search its name, Install, agree.
async function install(j, kind, search, name) {
  const { page } = j;
  const s = page.locator("section[aria-label='Get Bibles']");
  await s.getByLabel("What to get").selectOption(kind);
  await s.getByLabel("Search Bibles").click();
  await page.keyboard.press("Control+a");
  await page.keyboard.type(search);
  const button = s.getByRole("button", { name: `Install ${name}`, exact: true }).first();
  await button.click({ timeout: 10000 });
  const box = s.getByRole("dialog");
  await box.waitFor({ timeout: 15000 });
  j.see("install-box-in-view", await box.evaluate((e) => { const r = e.getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight; }), `the box that asks before installing ${name} is on screen`);
  await box.getByRole("button", { name: "Install", exact: true }).click();
  // Either the message that this one is installed, or an error.
  const said = s.locator(".msg:visible").filter({ hasText: `Installed ${name}` }).or(s.locator(".msg.error:visible")).first();
  await said.waitFor({ timeout: 120000 });
  const text = await said.innerText();
  if (!text.startsWith("Installed")) throw new Error(`Installing ${name}: ${text}`);
}

export default [
  {
    name: "1. First start: get Bibles, a lexicon and a commentary, and add an EPUB and a PDF",
    async run(j) {
      const { page, app } = j;
      await page.locator(".reader:visible").waitFor();
      j.see("first-start-says-what-to-do", await page.getByText(/No Bibles are installed yet/).isVisible(), "an empty Glossa says what to do first");
      j.see("first-start-link", await page.locator(".doc-bible:visible").locator("a, button").filter({ hasText: /Get/ }).count() > 0, "the first screen has something to click that gets a Bible");
      await j.look("first-start");
      await rail(page, "Library").click();
      await page.getByRole("link", { name: "Get Bibles" }).or(page.getByRole("button", { name: "Get Bibles" })).first().click();
      await page.getByRole("button", { name: "Turn on Bible catalogues" }).click();
      const s = page.locator("section[aria-label='Get Bibles']");
      await s.locator("table.list tbody tr").first().waitFor({ timeout: 90000 }).catch(() => { throw new Error("no catalogue came: this step needs the internet"); });
      await j.look("get-bibles");
      await install(j, "bible", "king james version (1769)", "King James Version (1769) with Strongs Numbers and Morphology and CatchWords");
      await install(j, "bible", "berean", "Berean Standard Bible");
      await install(j, "dictionary", "stepbible brief", "Greek lexicon (STEPBible brief lexicon, Abbott-Smith)");
      await install(j, "commentary", "matthew henry", "Matthew Henry's Concise Commentary on the Whole Bible");
      await j.look("bibles-installed");

      const dir = join(dirname(app.library), "downloads");
      mkdirSync(dir, { recursive: true });
      const files = [join(dir, "romans-commentary.epub"), join(dir, `${LECTURE}.pdf`)];
      writeFileSync(files[0], commentary());
      writeFileSync(files[1], pdf(["Lecture one: assurance in Romans 8.", "Lecture two: the love of God in Christ."]));
      await page.getByRole("link", { name: "Your library" }).or(page.getByRole("button", { name: "Your library" })).first().click();
      await j.pick(files);
      // Added books are copied into this run's folder, never into the person's Documents: the test names the folder.
      await page.evaluate((into) => {
        const a = window.go.main.App, run = a.Run.bind(a);
        a.Run = (id, params) => run(id, id === "library.add" ? JSON.stringify({ ...JSON.parse(params), into }) : params);
      }, join(dirname(app.library), "books"));
      await page.locator(".view:visible").getByRole("button", { name: /^Add books/ }).first().click();
      await page.getByRole("menuitem", { name: /Choose files/ }).click();
      await page.locator(".book-tile:visible, .lib-table tbody tr:visible").filter({ hasText: BOOK }).first().waitFor({ timeout: 15000 });
      await page.locator(".book-tile:visible, .lib-table tbody tr:visible").filter({ hasText: LECTURE }).first().waitFor({ timeout: 15000 });
      // Never the person's own folders: stop the run if a copy went anywhere but this run's folder.
      const { folders } = await app.run("library.folders").then((r) => (Array.isArray(r) ? { folders: r } : r));
      const outside = folders.filter((f) => !f.path.toLowerCase().startsWith(dirname(app.library).toLowerCase()));
      if (!folders.length || outside.length) throw new Error(`books were copied outside the test's folder: ${outside.map((f) => f.path).join(", ") || "no folder listed"}`);
      await j.look("library");
    },
  },
  {
    name: "2. Read Romans 8:28-39, compare two translations, resize the window",
    async run(j) {
      const { page } = j;
      await rail(page, "Reader").click();
      await j.quick("open-passage", "Opening the passage", () => goTo(j, "Romans 8:28-39"), () => page.locator(verse("bsb", 28)).or(page.locator(verse("kjv", 28))).first().waitFor());
      await j.look("passage");
      const versions = page.locator(".topbar button:visible", { hasText: /^(BSB|KJV)/ }).first();
      await versions.click();
      for (const b of ["BSB", "KJV"]) {
        const add = page.getByRole("button", { name: `Show ${b} side by side` });
        if (await add.count()) await add.click();
      }
      await page.keyboard.press("Escape");
      await page.locator(verse("kjv", 28)).waitFor();
      await page.locator(verse("bsb", 28)).waitFor();
      const across = await page.evaluate(([a, b]) => { const [x, y] = [a, b].map((s) => document.querySelector(s).getBoundingClientRect()); return Math.abs(x.top - y.top) < 8 && (x.right <= y.left || y.right <= x.left); }, [verse("bsb", 28), verse("kjv", 28)]);
      j.see("side-by-side", across, "verse 28 stands on one line in both translations, beside each other");
      for (const [name, w, h] of [["small", 900, 640], ["large", 1500, 790]]) {
        const [iw, ih] = await j.size(w, h);
        if (Math.abs(iw - w) > 40) throw new Error(`the window did not take the ${name} size: ${iw} x ${ih}`);
        await j.look(`compare-${name}`);
        const gap = await page.evaluate(() => {
          const g = document.querySelector(".study-grid").getBoundingClientRect(), t = [...document.querySelectorAll(".doc-bible .bible-text")].find((e) => e.getClientRects().length);
          const right = document.querySelector(".right-rail")?.getBoundingClientRect().left ?? innerWidth;
          return { below: Math.round(innerHeight - g.bottom), beside: Math.round(right - g.right), textOut: Math.round(t.getBoundingClientRect().right - g.right) };
        });
        j.see(`fills-${name}`, gap.below <= 16 && gap.beside <= 24 && gap.textOut <= 1, `the reader fills the ${name} window (${JSON.stringify(gap)})`);
      }
      await j.size(1200, 800);
    },
  },
  {
    name: "3. Study a word: the Greek behind it, its lexicon entry, where else it is used",
    async run(j) {
      const { page } = j;
      const word = verse("kjv", 29);
      const answer = page.locator(".lookup-pop:visible, #rightbar .study-word h3:visible");
      const p = await spot(page, word, "predestinate");
      await page.mouse.click((p.x1 + p.x2) / 2, p.y1);
      await page.waitForTimeout(800);
      j.see("click-a-word", await answer.count() > 0, "clicking a word in a Bible with Strong's numbers shows the Greek, as the Word tool says it does");
      await away(page);

      await twice(page, word, "predestinate");
      await mark(page, /Look up/);
      await page.locator(".lookup-pop").waitFor();
      j.see("double-click-look-up", /G4309/.test(await page.locator(".lookup-pop").innerText()), "a word chosen with a double click and looked up shows its Greek");
      await j.look("double-click-look-up");
      await away(page);

      await twice(page, verse("bsb", 29), "predestined");
      await mark(page, /Look up/);
      await page.locator(".lookup-pop").waitFor();
      j.see("plain-bible-word", /G4309/.test(await page.locator(".lookup-pop").innerText()), "a word in a Bible without Strong's numbers still leads to the Greek");
      await away(page);

      await drag(page, word, "predestinate");
      await mark(page, /Look up/);
      const card = page.locator(".lookup-pop");
      await card.getByText("G4309").waitFor({ timeout: 5000 });
      await j.look("look-up");
      await j.quick("word-tool", "The Word tool", () => card.getByRole("button", { name: /Word tool/ }).click(), () => page.locator("#rightbar .occurrences:visible").waitFor({ timeout: 15000 }));
      const tool = page.locator("#rightbar .study-word");
      const said = await tool.innerText();
      j.see("lexicon-entry", /foreordain/.test(said), "the lexicon entry says what the word means");
      j.see("word-plain-words", !/robinson:/.test(said), "the word's grammar is in plain words, not a code like robinson:V-AAI-3S");
      await j.look("word-tool");
      await j.quick("follow-reference", "Following a reference", () => tool.getByRole("link", { name: "Ephesians 1:5", exact: true }).last().click(), () => page.waitForFunction(() => /^Ephesians 1:5/.test([...document.querySelectorAll(".place-input")].find((e) => e.offsetParent)?.value ?? "")));
      j.see("way-back", await page.locator(".topbar:visible, .rail").getByRole("button", { name: /^(Go )?back\b/i }).count() > 0, "after following a reference there is a way back to the passage being studied");
      await goTo(j, "Romans 8:28-39");
      await page.locator(verse("kjv", 29)).waitFor();
    },
  },
  {
    name: "4. Search the Bible and the books, with a misspelling",
    async run(j) {
      const { page } = j;
      await j.quick("search-bible", "Searching the Bibles", () => search(page, "seperate us from the love of Christ"), () => results(page).getByText("Romans 8:35").first().waitFor());
      await j.look("search-bible");
      await kind(page, "Books").click();
      const box = page.locator(".view:visible input[type=search]:visible").first();
      j.see("search-carries-over", /seperate/.test(await box.inputValue()), "going from Bibles to Books keeps the words being searched for");
      await box.click();
      await page.keyboard.press("Control+a");
      await type(page, "courtrom accuser");
      await page.keyboard.press("Enter");
      await results(page).getByText(BOOK).first().waitFor({ timeout: 10000 });
      j.see("search-books", /courtroom/.test(await results(page).innerText()), "a misspelt word finds the sentence in the book");
      await j.look("search-books");
    },
  },
  {
    name: "5. Highlight, write a note on a verse with a tag, and find the note",
    async run(j) {
      const { page, app } = j;
      await rail(page, "Reader").click();
      j.see("place-kept-after-search", await place(page) === "Romans 8:28-39", "the Reader is still at the passage after searching");
      await drag(page, verse("bsb", 28), "God works all things together");
      await mark(page, "Highlight yellow");
      await page.locator(".doc-bible .hl-yellow", { hasText: "God works all things together" }).first().waitFor({ timeout: 5000 });
      await away(page);

      // A word chosen with a double click: the note belongs to its verse.
      const chip = page.locator("#rightbar .note-page:visible").getByRole("button", { name: /^Remove .*\d/ });
      await twice(page, verse("bsb", 30), "justified");
      await mark(page, "Add a note");
      await chip.waitFor({ timeout: 5000 });
      j.see("double-click-note-verse", await chip.getAttribute("aria-label") === "Remove Romans 8:30", `a note on a double-clicked word in verse 30 belongs to verse 30 (it says: ${await chip.getAttribute("aria-label")})`);
      await page.locator("#rightbar .crumb-back:visible").click(); // nothing was written: this one is left
      await page.waitForTimeout(500);

      await drag(page, verse("bsb", 30), "glorified");
      await mark(page, "Add a note");
      await chip.waitFor({ timeout: 5000 });
      j.see("note-verse", await chip.getAttribute("aria-label") === "Remove Romans 8:30", "a note on words in verse 30 belongs to verse 30");
      await type(page, NOTE);
      await page.keyboard.press("Enter");
      await type(page, "Every verb has God as its subject; assurance rests on him.");
      const note = page.locator("#rightbar .note-page:visible");
      j.see("note-typing", (await note.locator(".rich-text").innerText()).trim() === "Every verb has God as its subject; assurance rests on him.", "what is typed after the title is the note's text");
      await note.getByRole("button", { name: "+ tag" }).click();
      await type(page, "assurance");
      await page.keyboard.press("Enter");
      await page.keyboard.press("Escape");
      // At once on to Search, as a quick student does, while the note saves itself.
      await rail(page, "Search").click();
      await page.waitForTimeout(2500);
      const at = await focused(page);
      j.see("keyboard-stays-in-search", /search/i.test(at), `the keyboard stays in the search box while the note saves (it went to: ${at})`);
      await page.keyboard.press("Escape");
      await saved(page);
      j.see("note-title-shown", (await cut(page, "#rightbar .page-title")).length === 0, `the note's short title "${NOTE}" is shown whole beside the Bible`);
      await j.look("highlight-and-note");
      const kept = (await app.run("note.list", { limit: 20 })).find((n) => n.title === NOTE);
      j.see("note-kept", kept?.ref?.display === "Romans 8:30" && kept.tags.join() === "assurance", `the note is kept with its verse and tag (${JSON.stringify([kept?.ref?.display, kept?.tags])})`);

      await search(page, "asurance subject");
      await kind(page, "Notes").click();
      const box = page.locator(".view:visible input[type=search]:visible").first();
      await box.click();
      await page.keyboard.press("Control+a");
      await type(page, "asurance");
      await page.keyboard.press("Enter");
      const hit = results(page).getByText(NOTE).first();
      j.see("search-notes", await hit.waitFor({ timeout: 5000 }).then(() => true, () => false), "a misspelt word finds the note");
      await j.look("search-notes");
    },
  },
  {
    name: "6. Read the commentary and the book on the passage, and copy a quotation",
    async run(j) {
      const { page } = j;
      await rail(page, "Reader").click();
      await sideTool(page, "Related").click();
      await page.locator("#rightbar .commentary:visible", { hasText: "Matthew Henry" }).waitFor({ timeout: 5000 });
      await j.look("commentary");
      await rail(page, "Library").click();
      await page.locator(".book-tile:visible, .lib-table tbody tr:visible").filter({ hasText: BOOK }).first().click();
      await j.quick("open-book", "Opening a book", () => page.locator("button:visible", { hasText: /^Open in Study$/ }).first().click(), () => page.locator(".doc-book:visible .book-text p").first().waitFor());
      await j.look("book");
      // To the Bible's tab and back: the tab clicked is the one shown, and nothing else opens.
      const tab = (name) => page.locator(".grid-tab:visible", { hasText: name }).first();
      if (await tab("Romans 8").count()) {
        await page.locator(".grid-tab:visible", { hasText: /BSB|KJV/ }).first().click();
        await page.waitForTimeout(500);
        j.see("bible-tab-click", await page.locator(".doc-bible:visible").count() > 0 && await page.locator(".popover:visible").count() === 0, "clicking the Bible's tab shows the Bible, and opens no menu");
        await page.keyboard.press("Escape");
        await page.locator(".grid-tab:visible", { hasText: "Short Commentary" }).first().click();
        await page.locator(".doc-book:visible .book-text p").first().waitFor();
      }
      await drag(page, ".doc-book .book-text p", QUOTE);
      const names = await page.locator(".mark-bar button").evaluateAll((bs) => bs.map((b) => b.getAttribute("aria-label")));
      j.see("quote-with-citation", names.some((n) => /cite|quote/i.test(n)), "words selected in a book can be quoted with their citation in one go");
      await mark(page, /^Copy/);
      await page.waitForTimeout(300);
      const copied = await j.clipboard();
      j.see("copy-has-words", copied.includes(QUOTE), "Copy takes the selected words");
      j.see("copy-has-credit", /Whitfield/.test(copied), `"Copy, with the credit line" brings the credit line (it copied: ${copied})`);
      await j.look("quotation");
    },
  },
  {
    name: "7. Write the exegesis paper and save it as Word",
    async run(j) {
      const { page } = j;
      await rail(page, "(My work|Documents)").click(); // renamed by PR 3: either name
      await page.locator(".new-btn:visible").click();
      await page.locator(".popover:visible button", { hasText: /^Note/ }).first().click();
      await page.waitForFunction(() => document.activeElement?.getAttribute("aria-label") === "Title");
      await type(page, PAPER);
      await page.keyboard.press("Enter");
      await type(page, "# Introduction");
      await page.keyboard.press("Enter");
      await type(page, "Paul ends the chapter with assurance.");
      await page.keyboard.press("Enter");
      await type(page, "/verse");
      await page.locator(".popover:visible, [role=listbox]:visible").getByText("Verse text").first().click();
      await page.waitForFunction(() => document.activeElement?.getAttribute("aria-label") === "Verses to quote");
      await type(page, "Romans 8:28");
      await page.waitForTimeout(500);
      await page.keyboard.press("Enter");
      const text = main(page);
      await text.locator(".verse-quote").waitFor({ timeout: 5000 });
      await type(page, "# Providence");
      await page.keyboard.press("Enter");
      await type(page, "Whitfield writes: ");
      await j.paste(QUOTE);
      await type(page, " /citation");
      await page.locator(".popover:visible, [role=listbox]:visible").getByText("Citation").first().click();
      const cite = page.locator(".cite-pop");
      await cite.waitFor();
      await cite.locator("input[type=search]").click();
      await type(page, "Short Commentary");
      await cite.locator(".cite-row", { hasText: BOOK }).first().click();
      await cite.locator("input[type=text]").first().click();
      await type(page, "12");
      await j.look("cite");
      await cite.getByRole("button", { name: "Insert citation" }).click();
      await cite.waitFor({ state: "detached" });
      await type(page, " This is the point of the paper.");
      j.see("caret-after-citation", /12\s*This is the point of the paper\./.test((await text.innerText()).replace(/\s+/g, " ")), "typing goes on after the citation");
      await page.keyboard.press("Enter");
      await type(page, "/bibliography");
      await page.locator(".popover:visible, [role=listbox]:visible").getByText("Bibliography").first().click();
      await text.locator(".cite-bib-entry", { hasText: "Whitfield" }).waitFor({ timeout: 5000 });
      await saved(page);
      j.see("paper-title-shown", (await cut(page, ".note-page .page-title")).length === 0, "the paper's title is shown whole while writing");
      await j.look("paper");

      const doc = await saveWord(j, "paper");
      const find = (words) => doc.paragraphs.find((p) => p.text.includes(words));
      j.see("word-title", doc.paragraphs[0]?.text === PAPER && doc.paragraphs[0].style === "Title", "the Word file starts with the paper's title");
      j.see("word-verse", /28\s*And we know that God works all things together/.test(find("And we know")?.text ?? "") && find("And we know").style === "Quote", "the verse is in the Word file, as a quotation");
      j.see("word-quote", find(QUOTE)?.note, "the quotation has a footnote in the Word file");
      j.see("word-footnote", /Anna Whitfield,\s+A Short Commentary on Romans 8\s+\(Harbour Press, 1911\), 12/.test(doc.footnotes), `the footnote is the full citation with its page (${doc.footnotes})`);
      j.see("word-bibliography", !!find("Whitfield, Anna."), "the bibliography lists the book");
      const level = (words) => Number(/^Heading(\d)$/.exec(doc.paragraphs.find((p) => p.text === words)?.style ?? "")?.[1] ?? 0);
      j.see("word-headings", level("Introduction") > 0 && level("Introduction") === level("Providence"), "the paper's headings are Word headings");
      j.see("word-heading-levels", level("Introduction") === level("Bibliography"), `the paper's sections and its bibliography are headings of the same level (Introduction ${level("Introduction")}, Bibliography ${level("Bibliography")})`);
      j.see("word-heading-1", level("Introduction") === 1, `the paper's largest headings are Word's Heading 1 (they are Heading ${level("Introduction")})`);
    },
  },
  {
    name: "8. Turn the study into a sermon outline and save it as Word",
    async run(j) {
      const { page } = j;
      await page.locator(".note-page .page-more").locator("visible=true").first().click();
      await page.locator(".popover:visible button", { hasText: /^Turn into/ }).click();
      await page.locator(".popover:visible button", { hasText: /^Sermon$/ }).click();
      const sermon = page.locator(".sermon-page").locator("visible=true").first();
      await sermon.waitFor();
      await sermon.locator(".verse-quote").waitFor({ timeout: 5000 });
      j.see("sermon-from-paper", /Introduction[\s\S]*And we know that God works[\s\S]*Whitfield/.test(await main(page).innerText()), "the sermon starts with the paper's headings, verse and citation");
      const title = sermon.locator(".page-title");
      await title.click();
      await page.keyboard.press("Control+a");
      await type(page, SERMON);
      // The outline goes under the introduction.
      const under = await spot(page, ".sermon-page .rich-text p", "chapter with assurance.");
      await page.mouse.click(under.x2, under.y2);
      await page.keyboard.press("End");
      await page.keyboard.press("Enter");
      const points = ["God works for our good", "God is for us", "Nothing can separate us"];
      for (const [i, p] of points.entries()) {
        if (i) await page.keyboard.press("Enter");
        await type(page, `# ${p}`);
        await page.keyboard.press("Enter");
        await type(page, `Point ${i + 1} from the passage.`);
      }
      await saved(page);
      const heads = (await main(page).locator("h1, h2, h3").allInnerTexts()).filter((h) => h !== "Bibliography");
      j.see("sermon-outline", heads.join("|") === ["Introduction", ...points, "Providence"].join("|"), `the outline's points are headings, where they were typed (${heads.join(" | ")})`);
      j.see("sermon-title-shown", (await cut(page, ".sermon-page .page-title, .sermon-page .crumb")).length === 0, "the sermon's title and the path above it are shown whole");
      await j.look("sermon");
      const doc = await saveWord(j, "sermon");
      j.see("sermon-word", doc.paragraphs[0]?.text === SERMON && points.every((p) => doc.paragraphs.some((x) => x.text === p && /^Heading/.test(x.style))) && doc.paragraphs.some((x) => x.text === "Point 3 from the passage."), "the Word file has the sermon's title, points and text");
    },
  },
  {
    name: "9. Close Glossa and open it again: everything is there, in the same place",
    async run(j) {
      const before = j.page;
      await rail(before, "Reader").click();
      await before.waitForTimeout(800);
      // Reader shows the selected pane's Bible or book alone, so a book is right here; the sermon or a note is not.
      const writing = await before.locator(".sermon-page:visible").count() > 0;
      j.see("reader-shows-bible", !writing, "after writing, the Reader button goes back to reading");
      if (await before.locator(".doc-bible:visible").count() === 0) {
        await j.look("reader-after-writing");
        if (writing) await before.keyboard.press("Escape"); // out of the page that fills the window
        await rail(before, "Study").click();
        await before.locator(".grid-tab:visible", { hasText: /BSB|KJV/ }).first().click();
        await rail(before, "Reader").click();
      }
      await before.locator(verse("bsb", 28)).waitFor();
      await j.look("before-closing");
      const was = { place: await place(before), size: await before.evaluate(() => [innerWidth, innerHeight]), tabs: await before.locator(".grid-tab").allInnerTexts() };
      await j.reopen();
      const { page } = j;
      const back = await page.locator(verse("bsb", 28)).waitFor({ timeout: 10000 }).then(() => true, () => false);
      await j.look("after-reopening");
      const now = { place: await place(page).catch(() => ""), size: await page.evaluate(() => [innerWidth, innerHeight]), tabs: await page.locator(".grid-tab").allInnerTexts() };
      j.see("reopen-place", back && now.place === was.place, `Glossa opens at ${was.place} again (it shows ${now.place || "something else"})`);
      j.see("reopen-both-bibles", await page.locator(verse("kjv", 28)).count() > 0, "both translations are still side by side");
      j.see("reopen-tabs", now.tabs.join() === was.tabs.join(), `the open tabs are the same (${was.tabs.length} before, ${now.tabs.length} after)`);
      j.see("reopen-size", Math.abs(now.size[0] - was.size[0]) < 20 && Math.abs(now.size[1] - was.size[1]) < 20, `the window has the size it was left at (${was.size} before, ${now.size} after)`);
      j.see("reopen-highlight", await page.locator(".doc-bible .hl-yellow", { hasText: "God works all things together" }).count() > 0, "the highlight is still there");
      await rail(page, "(My work|Documents)").click(); // renamed by PR 3: either name
      await page.locator("a.work-link:visible, button:visible, li:visible").filter({ hasText: /^All notes/ }).first().click();
      const listed = (title) => page.getByText(title, { exact: true }).locator("visible=true").first().waitFor({ timeout: 5000 }).then(() => true, () => false);
      j.see("reopen-note", await listed(NOTE), `the note "${NOTE}" is in My work`);
      j.see("paper-kept", await listed(PAPER), "the paper is still in My work after a sermon was made from it");
      await page.locator("a.work-link:visible", { hasText: /^Sermons/ }).click();
      const sermon = page.getByText(SERMON, { exact: true }).locator("visible=true").first();
      j.see("reopen-sermon", await sermon.waitFor({ timeout: 5000 }).then(() => true, () => false), "the sermon is in My work");
      await sermon.dblclick({ timeout: 5000 }).catch(() => {});
      const text = page.locator(".rich-text:visible", { hasText: "Point 3 from the passage." }).first();
      await text.locator(".cite-bib-entry").waitFor({ timeout: 8000 }).catch(() => {});
      const said = await text.innerText({ timeout: 2000 }).catch(() => "");
      j.see("reopen-writing", [QUOTE, "Whitfield, Anna.", "And we know that God works", "Nothing can separate us"].every((w) => said.includes(w)), "the sermon opens with its outline, quotation, verse and bibliography");
      await j.look("sermon-again");
      await rail(page, "Library").click();
      await page.locator(".book-tile:visible, .lib-table tbody tr:visible").nth(1).waitFor({ timeout: 5000 }).catch(() => {});
      j.see("reopen-books", await page.locator(".book-tile:visible, .lib-table tbody tr:visible").count() === 2, "both books are in the library");
    },
  },
  {
    name: "10. Keep the sermon as a template, start another from it, rename and delete the template",
    async run(j) {
      const { page, app } = j;
      const NAME = "Romans outline", RENAMED = "Assurance outline", ADDED = "A closing prayer for this week.";
      const docs = () => app.run("document.list", {});
      const body = async (id) => (await app.run("document.get", { id })).body;
      const template = async (name) => (await app.run("template.list", { kind: "sermon" })).find((t) => t.name === name);
      const shown = () => page.locator(".sermon-page:visible").first();
      const until = async (fn, what) => {
        for (let i = 0; i < 40; i++) { if (await fn()) return; await page.waitForTimeout(150); }
        throw new Error(what);
      };
      const work = async (name) => {
        await rail(page, "Documents").click();
        await page.locator("a.work-link:visible", { hasText: new RegExp(`^${name}`) }).first().click();
      };
      const fromTemplate = async () => {
        await work("Sermons");
        await page.locator(".view:visible").getByRole("button", { name: "New", exact: true }).click();
        await page.locator(".popover:visible").getByRole("menuitem", { name: "From a template…" }).click();
        await page.locator(".template-menu").waitFor();
      };

      const original = (await docs()).find((d) => d.title === SERMON);
      if (!original) throw new Error(`no sermon called ${SERMON}`);
      const before = await body(original.id);
      await work("Sermons");
      await page.getByText(SERMON, { exact: true }).locator("visible=true").first().dblclick();
      await shown().locator(".rich-text", { hasText: "Point 3 from the passage." }).waitFor();
      await shown().getByRole("button", { name: "Sermon actions" }).click();
      await page.locator(".popover:visible").getByRole("menuitem", { name: "Save as a template…" }).click();
      const box = page.getByRole("textbox", { name: "Name of the template" });
      await box.waitFor();
      j.see("template-name-offered", await box.inputValue() === SERMON, "the sermon's title is offered as the template's name");
      await box.press("Control+a");
      await type(page, NAME);
      await j.look("template-save");
      await page.keyboard.press("Enter");
      await until(() => template(NAME), "the template was not saved");
      const kept = (await template(NAME)).body;
      j.see("template-has-sermon", kept.trim() === before.trim(), "the template holds the sermon's whole text");

      const ids = (await docs()).map((d) => d.id);
      await fromTemplate();
      await j.look("template-menu");
      await page.locator(".template-menu").getByRole("menuitem", { name: NAME }).click();
      const text = main(page);
      await shown().locator(".rich-text", { hasText: "Point 3 from the passage." }).waitFor();
      const made = (await docs()).filter((d) => !ids.includes(d.id));
      if (made.length !== 1) throw new Error(`${made.length} sermons were made from the template`);
      // The bibliography is filled in after the text, as in step 9.
      await text.locator(".cite-bib-entry").waitFor({ timeout: 8000 }).catch(() => {});
      const said = await text.innerText();
      const wanted = ["Introduction", "Paul ends the chapter", "And we know that God works", QUOTE, "Whitfield, Anna.", "God works for our good", "God is for us", "Nothing can separate us", "Point 3 from the passage."];
      const lost = wanted.filter((w) => !said.includes(w));
      j.see("template-content-arrived", lost.length === 0, `the new sermon has the template's text (missing: ${lost.join(" | ")})`);
      j.see("template-verse-and-cite", await text.locator(".verse-quote").count() === 1 && await text.locator(".cite-bib-entry", { hasText: "Whitfield" }).count() === 1, "the new sermon has the verse as a quotation and its bibliography");
      j.see("template-markdown", (await body(made[0].id)).trim() === before.trim(), "the new sermon's stored text is the original's");
      await j.look("from-template");
      const word = await saveWord(j, "from-template");
      j.see("template-word-footnote", /Anna Whitfield[\s\S]*A Short Commentary on Romans 8[\s\S]*12/.test(word.footnotes) && word.paragraphs.some((p) => p.text.includes("Whitfield, Anna.")), "the new sermon's Word file has the footnote and bibliography");

      // Edit the new one.
      const at = await spot(page, ".sermon-page .rich-text p", "Point 3 from the passage.");
      await page.mouse.click(at.x2, at.y2);
      await page.keyboard.press("End");
      await page.keyboard.press("Enter");
      await type(page, ADDED);
      await saved(page);
      await until(async () => (await body(made[0].id)).includes(ADDED), "what was typed was not saved in the new sermon");
      await j.look("from-template-edited");
      j.see("template-unchanged-by-edit", (await template(NAME)).body === kept, "editing the new sermon leaves the template as it was");
      j.see("original-unchanged", await body(original.id) === before, "editing the new sermon leaves the first sermon as it was");

      // Rename.
      await work("Templates");
      await page.locator(".view:visible").getByRole("button", { name: `Edit ${NAME}` }).click();
      await page.getByRole("textbox", { name: "Text of the template" }).waitFor();
      const title = page.locator(".view:visible").getByRole("textbox", { name: "Name of the template" });
      await title.click();
      await page.keyboard.press("Control+a");
      await type(page, RENAMED);
      await until(() => template(RENAMED), "the new name was not saved");
      await page.locator(".view:visible .crumb-back").click();
      await page.locator(".view:visible").getByRole("button", { name: `Edit ${RENAMED}` }).waitFor();
      j.see("template-renamed", !(await template(NAME)) && (await template(RENAMED)).body === kept, "the template has its new name only, with the same text");
      await j.look("templates-list");

      // Delete.
      await page.locator(".view:visible").getByRole("button", { name: `Delete ${RENAMED}` }).click();
      await until(async () => !(await template(RENAMED)), "the template was not deleted");
      await fromTemplate();
      j.see("template-gone-from-menu", await page.locator(".template-menu").getByRole("menuitem", { name: RENAMED }).count() === 0, "a deleted template is not offered");
      await page.keyboard.press("Escape");
      j.see("sermons-survive-delete", await body(original.id) === before && (await body(made[0].id)).includes(ADDED), "deleting the template leaves both sermons");
    },
  },
];
