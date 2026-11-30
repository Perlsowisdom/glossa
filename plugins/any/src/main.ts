// Any as a Glossa plugin: send a note or sermon to Any as a page (with a supertag and properties), bring a page in,
// and keep every linked page in step both ways. See ../README.md.

import { Client, explain, fail, isKind } from "./api";
import { importFlow, resolveLink, say, sendFlow } from "./flows";
import { Kind, plain } from "./items";
import { defaultSpace, find, forgetPairing, gate, get, isPaired, put } from "./state";
import { syncAll } from "./sync";

const kindOf = (where?: string): Kind => {
  if (where !== "note" && where !== "sermon") throw fail("other", "this goes on a note or a sermon");
  return where;
};

async function chooseSpace(cl: Client): Promise<void> {
  const spaces = await cl.spaces();
  if (!spaces.length) return say("Any has no spaces to send to.");
  const cur = await get<{ id: string }>("space");
  const a = await glossa.ui.dialog({
    title: "Send to this space",
    intro: "New notes and sermons go here. Pages you sent before stay where they are.",
    fields: [{ id: "space", type: "select", label: "Space", options: spaces.slice(0, 200).map((s) => ({ value: s.id, label: plain(s.name) })), default: cur && spaces.some((s) => s.id === cur.id) ? cur.id : spaces[0].id }],
    ok: "Use this space",
  });
  if (!a) return;
  const sp = spaces.find((s) => s.id === a.space);
  if (sp) await put("space", { id: sp.id, name: sp.name });
  say("Saved.");
}

async function pair(): Promise<void> {
  const f = await find();
  if (f.status !== 200) throw fail("refused");
  const spaces = await f.client.spaces(); // Any must answer the one question pairing allows
  await put("paired", { paired: true, account: f.account });
  glossa.ui.stateChanged();
  say("Glossa is paired with Any.");
  if (spaces.length === 1) await put("space", { id: spaces[0].id, name: spaces[0].name });
  else if (spaces.length > 1) await chooseSpace(f.client);
}

const count = (n: number) => (n === 1 ? "1 space is available" : `${n} spaces are available`);
const sentence = (s: string) => s[0].toUpperCase() + s.slice(1);

async function status(): Promise<StatusLine[]> {
  let f;
  try {
    f = await find();
  } catch (e) {
    if (isKind(e, "notRunning")) return [{ text: explain("notRunning"), tone: "warn" }];
    throw e;
  }
  if (f.status !== 200) return [{ text: explain("refused"), tone: "problem" }];
  const spaces = await f.client.spaces();
  const p = await get<{ paired: boolean; account?: string }>("paired");
  if (!p || !p.paired) {
    return [
      { text: `Any is running (${count(spaces.length)}), but Glossa is not paired with it yet.`, tone: "warn" },
      { text: "Pairing lets Glossa read the pages you pick and send the notes and sermons you choose.", tone: "warn" },
      { text: "Any doesn’t check yet which apps connect, so other programs on this computer can reach it too.", tone: "warn" },
    ];
  }
  if (f.account && p.account && f.account !== p.account) return [{ text: explain("different"), tone: "warn" }];
  const lines: StatusLine[] = [{ text: `Connected to Any. ${sentence(count(spaces.length))}.`, tone: "ok" }];
  const sp = await defaultSpace(f.client);
  lines.push(sp ? { text: `New notes and sermons go to the space ${plain(sp.name, 60)}.`, tone: "ok" } : { text: "Choose a space to send to, with “Choose space…”.", tone: "warn" });
  return lines;
}

glossa.register({
  async ready() {
    return isPaired();
  },

  async menu(call) {
    switch (call.id) {
      case "send": return sendFlow(kindOf(call.where), call.itemId!, false);
      case "change": return sendFlow(kindOf(call.where), call.itemId!, true);
      case "import": return importFlow();
    }
  },

  async button(call) {
    switch (call.id) {
      case "pair": return pair();
      case "unpair":
        await forgetPairing();
        glossa.ui.stateChanged();
        return say("Glossa is no longer paired with Any.");
      case "space": {
        const f = await find();
        if (f.status !== 200) throw fail("refused");
        await gate(f.account);
        return chooseSpace(f.client);
      }
      case "check": {
        const lines = await status();
        if (lines.length) say(lines[0].text);
      }
    }
  },

  async status() {
    return status();
  },

  async sync(call) {
    return syncAll(call.reason);
  },

  async resolve(call) {
    await resolveLink(call.kind as Kind, call.itemId, call.choice);
  },

  // Turning Any off also unpairs Glossa from it, keeping the links, so turning it on again asks to pair.
  async disabled() {
    await forgetPairing();
  },
});
