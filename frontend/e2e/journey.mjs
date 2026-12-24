// npm run journey: a seminary student's sitting, from an empty Glossa to an exported paper and sermon and back again,
// in the real app (journey-steps.mjs says what the student does). Run it on demand and before each release; it is not part
// of npm run e2e. It needs Windows and the internet: the student really downloads openly licensed texts.
//
//   npm run journey                  build, then the whole journey
//   npm run journey -- --no-build    use the last build
//   npm run journey -- --until=3     stop after step 3
//
// Everything happens in a temporary library with its own settings, which is removed at the end. Screenshots and
// results.md go to e2e/shots/journey. The exit code is 1 when a step fails or something new is wrong. What is already known to be wrong is listed in KNOWN: it is
// printed each time, and the run says when it is fixed.

import { mkdirSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { shots, startApp, within } from "./app.mjs";
import { audit } from "./layout-sanity.e2e.mjs";
import { helpers } from "./helpers.mjs";

// Bugs the journey has found that are not fixed yet: the id of the check that sees it, and what a student sees.
export const KNOWN = {
  "keyboard-stays-in-search": "about a second after a new note is made, the cursor jumps from Search into the note's New tag box; what is typed becomes a tag",
  "click-a-word": "clicking a word shows nothing, though the Word tool says to click one: Show tagged words is off to begin with",
  "plain-bible-word": "a word in a Bible without Strong's numbers has no entry and no way to the original",
  "way-back": "there is no way back after following a reference from the Word tool",
  "paper-kept": "Turn into Sermon takes the paper out of My work: it becomes the sermon",
  "reader-shows-bible": "after writing, Reader fills the window with the sermon instead of the Bible",
  "note-title-shown": "a note's title and the path above it are cut off",
  "paper-title-shown": "a paper's title and the path above it are cut off",
  "sermon-title-shown": "a sermon's title and the path above it are cut off",
  "quote-with-citation": "a book has no way to quote a passage together with its citation",
  "copy-has-credit": "Copy, with the credit line copies no credit line",
  "first-start-link": "the first screen says to get a Bible in the Library, with nothing there to click",
  "search-carries-over": "going from Bibles to Books in Search loses the words",
  "word-heading-1": "the largest headings become Heading 2 in Word",
  "word-plain-words": "the Word tool shows a raw grammar code",
};

const SLOW_MS = 2000;
export const folder = join(shots, "journey");

// student is what a step gets: the page, the helpers of the other checks, and the ways to note what a person would notice.
export function student(app) {
  const seen = []; // { step, id, ok, what }
  let n = 0;
  const j = Object.assign(helpers(app, "journey.png"), {
    seen, step: "",
    // see notes whether something is as a person expects. Each id is one thing to look at.
    see(id, ok, what) {
      seen.push({ step: j.step, id, ok: !!ok, what });
      if (!ok) console.log(`      ${KNOWN[id] ? "known" : "WRONG"} [${id}] not so: ${what}`);
      return !!ok;
    },
    // look takes the step's next screenshot and checks what every screen must do: fill the window, cut nothing off, overlap nothing.
    async look(name) {
      await j.settled().catch(() => {});
      const file = `${String(++n).padStart(2, "0")}-${name}.png`;
      await app.shot(join("journey", file));
      let wrong = await app.page.evaluate(audit);
      // A page that fills the window (Focus) puts the rail away on purpose.
      if (await app.page.locator(".shell[data-focus]").count()) wrong = wrong.filter((w) => !/rail.*off-screen/.test(w));
      j.see(`layout-${name}`, wrong.length === 0, `the ${name} screen fits its window${wrong.length ? ` (${wrong.slice(0, 3).join("; ")})` : ""}`);
      return file;
    },
    // quick does something and waits for its result, and notes it when a person would have to wait for it.
    async quick(id, what, act, done) {
      const t = Date.now();
      await act();
      await done();
      const ms = Date.now() - t;
      j.see(`slow-${id}`, ms <= SLOW_MS, `${what} takes under ${SLOW_MS / 1000} s (it took ${(ms / 1000).toFixed(1)} s)`);
    },
    // pick answers the next "choose files" or "save as" window with these paths.
    pick: (paths) => app.page.evaluate((p) => {
      const a = window.go.main.App;
      a.PickFiles = async () => [].concat(p);
      a.SaveFile = async () => [].concat(p)[0];
    }, paths),
    // clipboard and paste: the page's own copy and paste, kept off the computer's clipboard (see tidy).
    clipboard: () => app.page.evaluate(() => window.__copied ?? ""),
    paste: (text) => app.page.evaluate((t) => {
      const d = new DataTransfer();
      d.setData("text/plain", t);
      document.activeElement.dispatchEvent(new ClipboardEvent("paste", { clipboardData: d, bubbles: true, cancelable: true }));
    }, text),
    tidy: () => app.page.evaluate(() => {
      Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: async (t) => { window.__copied = t; }, write: async (items) => { window.__copied = await (await items[0].getType("text/plain")).text(); } } });
    }),
    // reopen closes Glossa and starts it again on the same library, as the student does the next morning.
    async reopen() {
      await app.restart();
      Object.assign(j, helpers(app, "journey.png"));
      await j.tidy();
    },
    // size sets the real window's size, in the units the page uses.
    async size(w, h) {
      app.showBehind();
      await app.page.evaluate(([w, h]) => { window.runtime.WindowUnmaximise(); window.runtime.WindowSetSize(w, h); }, [w, h]);
      await app.page.waitForTimeout(400);
      return app.page.evaluate(() => [innerWidth, innerHeight]);
    },
  });
  return j;
}

async function main() {
  const args = process.argv.slice(2);
  const until = Number(args.find((a) => a.startsWith("--until="))?.slice(8)) || Infinity;
  const { default: steps, HOSTS } = await import("./journey-steps.mjs");
  mkdirSync(folder, { recursive: true });
  for (const f of readdirSync(folder)) rmSync(join(folder, f), { force: true });
  process.env.GLOSSA_E2E_SIZE = "native"; // the student's own window, not a pinned page size
  const app = await startApp({ build: !args.includes("--no-build"), fresh: true, net: HOSTS });
  let stopping;
  const stop = () => (stopping ??= app.stop());
  for (const sig of ["SIGINT", "SIGTERM", "SIGBREAK"]) process.on(sig, () => void stop().finally(() => process.exit(130)));
  const j = student(app);
  const results = [];
  try {
    await j.tidy();
    for (const s of steps.slice(0, until)) {
      j.step = s.name;
      const t = Date.now();
      try {
        await within(s.run(j), s.timeout ?? 180000, "the step to finish");
        results.push({ name: s.name, ok: true });
        console.log(`DONE  ${s.name}  (${Math.round((Date.now() - t) / 1000)} s)`);
      } catch (e) {
        results.push({ name: s.name, ok: false, error: String(e?.message ?? e).split("\n")[0] });
        await app.shot(join("journey", `STOPPED-step-${s.name.split(".")[0]}.png`)).catch(() => {});
        console.log(`FAIL  ${s.name}\n      ${String(e?.stack ?? e).split("\n").slice(0, 6).join("\n      ")}\n      ${await app.dump()}`);
        break; // the next step carries on from this one
      }
    }
  } finally {
    await stop();
  }
  const failed = results.filter((r) => !r.ok);
  const wrong = j.seen.filter((s) => !s.ok && !KNOWN[s.id]);
  const known = [...new Set(j.seen.filter((s) => !s.ok && KNOWN[s.id]).map((s) => s.id))];
  const fixed = Object.keys(KNOWN).filter((id) => j.seen.some((s) => s.id === id) && j.seen.every((s) => s.id !== id || s.ok));
  const lines = [
    ...results.map((r) => `- ${r.ok ? "done" : "FAILED"}: ${r.name}${r.error ? `: ${r.error}` : ""}`), "",
    ...wrong.map((s) => `- NEW [${s.id}] in "${s.step}": not so: ${s.what}`),
    ...known.map((id) => `- known [${id}]: ${KNOWN[id]}`),
    ...fixed.map((id) => `- fixed? [${id}] is all right now: take it out of KNOWN in journey.mjs`),
  ];
  writeFileSync(join(folder, "results.md"), `# Student journey\n\n${lines.join("\n")}\n`);
  console.log(`\n${results.length - failed.length} of ${steps.length} steps done; ${j.seen.length} things looked at, ${wrong.length} new problems, ${known.length} known.\n${lines.slice(results.length + 1).join("\n")}\nScreenshots in e2e/shots/journey.`);
  process.exit(failed.length || wrong.length ? 1 : 0);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) await main();
