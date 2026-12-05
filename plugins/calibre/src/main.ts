// Calibre as a Glossa plugin: browse the library and add books to Glossa, and keep highlights in step with Calibre's viewer.
// See ../README.md. Calibre is only ever asked for what its manual describes; nothing in Calibre is changed except highlights, and
// only when the person turned on sending them.

import { Catalogue, explain, isKind } from "./api";
import { addFlow, say } from "./books";
import { folderChosen, highlightMode, put, server, way } from "./state";
import { resolveLink, syncAll } from "./sync";

async function status(): Promise<StatusLine[]> {
  if ((await way()) === "folder") {
    const info = await glossa.folder.info();
    if (!info.chosen) return [{ text: "Choose your Calibre library folder in this plugin’s settings.", tone: "warn" }];
    if (info.problem) return [{ text: info.problem, tone: "problem" }];
    return [
      { text: `Reading books from the folder ${info.name}. Glossa only reads there and never changes it.`, tone: "ok" },
      { text: "Highlights need Calibre’s content server, so only books come across this way.", tone: "warn" },
    ];
  }
  try {
    await new Catalogue(await server()).check();
  } catch (e) {
    if (isKind(e, "notRunning") || isKind(e, "needsPassword") || isKind(e, "wrongPassword") || isKind(e, "unreadable")) {
      return [{ text: (e as Error).message, tone: isKind(e, "notRunning") ? "warn" : "problem" }];
    }
    throw e;
  }
  const mode = await highlightMode();
  return [
    { text: "Connected to Calibre’s content server.", tone: "ok" },
    { text: mode === "off" ? "Highlights are not synced." : mode === "both" ? "Highlights go both ways." : "Calibre’s highlights come into Glossa; Glossa’s are not sent.", tone: "ok" },
  ];
}

glossa.register({
  async ready() {
    if ((await way()) === "folder") {
      const info = await glossa.folder.info();
      return info.chosen && !info.problem;
    }
    return true;
  },

  async menu(call) {
    if (call.id === "add") return addFlow();
  },

  async button(call) {
    if (call.id !== "test") return;
    const lines = await status();
    await put("last", lines.map((l) => l.text).join(" "));
    if (lines.length) say(lines[0].text);
  },

  async status() {
    return status();
  },

  async sync(call) {
    return syncAll(call.reason);
  },

  async resolve(call) {
    await resolveLink(call.itemId, call.choice);
  },
});

void explain;
void folderChosen;
