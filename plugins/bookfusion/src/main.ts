// BookFusion as a Glossa plugin: sign in, add books from the person's BookFusion library, match books Glossa already has, and keep highlights,
// the reading position and (if the person turns it on) reading time in step. See ../README.md. Glossa talks only to www.bookfusion.com, and
// only after the person signed in; the token never leaves the password store.

import { signIn, signOut } from "./auth";
import { explain } from "./api";
import { addFlow, findFlow } from "./books";
import { get, linkedBooks, put, readingTimeOn, say, token } from "./state";
import { changed, syncAll } from "./sync";

async function status(): Promise<StatusLine[]> {
  if (!(await token())) {
    if ((await get<boolean>("blocked")) === true) return [{ text: explain("notEnabled"), tone: "warn" }];
    return [{ text: "Not signed in. Press “Sign in to BookFusion”.", tone: "warn" }];
  }
  const who = String((await get<string>("who")) || "");
  const n = (await linkedBooks()).length;
  const lines: StatusLine[] = [
    { text: who ? `Signed in to BookFusion as ${who}.` : "Signed in to BookFusion.", tone: "ok" },
    { text: n === 0 ? "No book is linked to BookFusion yet." : n === 1 ? "1 book is linked to BookFusion." : `${n} books are linked to BookFusion.`, tone: n ? "ok" : "warn" },
    { text: (await readingTimeOn()) ? "Your reading time is sent to BookFusion for linked books." : "Your reading time is not sent to BookFusion.", tone: "ok" },
  ];
  return lines;
}

glossa.register({
  async ready() {
    return !!(await token());
  },

  async menu(call) {
    if (call.id === "add") return addFlow();
    if (call.id === "find") return findFlow(call.itemId);
  },

  async button(call) {
    if (call.id === "signin") {
      await signIn();
      return;
    }
    if (call.id === "signout") {
      await signOut();
      return;
    }
  },

  async status() {
    return status();
  },

  async sync(call) {
    const out = await syncAll(call.reason);
    if (!out.skipped) await put("last", "Synced with BookFusion.");
    return out;
  },

  async readingChanged(bookId) {
    await changed(bookId);
  },
});

void say;
