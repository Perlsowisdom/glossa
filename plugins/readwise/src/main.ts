// Readwise as a Glossa plugin: bring your Readwise highlights in as notes, one per source (on the library book when the title and
// author match), and keep them up to date. It only reads from Readwise. See ../README.md.

import { checkToken } from "./api";
import { runImport, resolve } from "./import";
import { LastImport, Resume, get, loadSources, put } from "./state";
import { importLines, lastImportLine, linkedLine, previewLines } from "./words";

const token = async (): Promise<string> => (await glossa.secret.get()) || "";

async function needToken(): Promise<string> {
  const t = await token();
  if (!t) {
    const e = new Error("Paste your Readwise token first, in this plugin’s settings.") as Error & { plain: boolean };
    e.plain = true;
    throw e;
  }
  return t;
}

const report = (lines: string[]) => put("report", lines);

// say shows the first sentence as a notice (a notice is short); the whole answer stays on the card.
function say(lines: string[]) {
  const t = lines.join(" ");
  glossa.ui.notice(t.length > 190 ? lines[0] : t);
}

async function check(): Promise<void> {
  const t = await needToken();
  await checkToken(t);
  glossa.ui.notice("Connected to Readwise.");
}

async function preview(): Promise<void> {
  const t = await needToken();
  glossa.ui.notice("Asking Readwise what an import would do…");
  const run = await runImport(t, { dry: true, full: false });
  const lines = previewLines(run.res);
  if (run.more) lines.push("Readwise has more than Glossa looked at in one go; this is the first part.");
  await report(lines);
  say(lines);
}

async function status(): Promise<StatusLine[]> {
  if (!(await token())) return [{ text: "Paste your Readwise token above to bring in your highlights.", tone: "warn" }];
  const last = await get<LastImport>("last");
  const resume = await get<Resume>("resume");
  const lines: StatusLine[] = [{ text: lastImportLine(last), tone: "ok" }];
  let linked = 0;
  for (const s of (await loadSources()).values()) if (s.state === "linked") linked++;
  if (linked) lines.push({ text: linkedLine(linked), tone: "ok" });
  if (resume) lines.push({ text: "An import stopped part of the way. Import again to carry on where it stopped.", tone: "warn" });
  const rep = (await get<string[]>("report")) || [];
  for (const l of rep) if (typeof l === "string" && l && l.length <= 200) lines.push({ text: l, tone: "ok" });
  return lines;
}

glossa.register({
  async ready() {
    return !!(await token());
  },

  async button(call) {
    switch (call.id) {
      case "test": return check();
      case "preview": return preview();
    }
  },

  async status() {
    return status();
  },

  // Importing is the only sync there is: nothing is ever sent to Readwise. "all" asks for everything again.
  async sync(call) {
    const t = await needToken();
    const run = await runImport(t, { dry: false, full: call.reason === "all" });
    const lines = importLines(run.res);
    if (run.more) lines.push("There is more in Readwise. Import again to carry on.");
    await report(lines);
    return { checked: run.checked, updatedThere: 0, updatedHere: run.res.notes_new + run.res.notes_updated, conflicts: run.conflicts, changed: run.changed };
  },

  async resolve(call) {
    await resolve(call.itemId, call.choice);
  },
});
