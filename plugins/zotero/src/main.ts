// Zotero as a Glossa plugin: it offers the sources in a person's Zotero library to Glossa's citation picker and engine (the cite
// permission). It prefers the Zotero app on this computer and falls back to zotero.org with the person's own key. It only answers
// questions and only reads. See ../README.md.

import {
  Entry, Source, VIA_APP, VIA_WEB, ZoteroError, collections, explain, fail, isKind, item, items, localSource, lookupUser, webSource,
} from "./api";

const KEY = /^[A-Za-z0-9]{8}$/;

const webKey = async (): Promise<string> => (await glossa.secret.get()) || "";

// The zotero.org user each key belongs to, found out once while the plugin runs.
const users = new Map<string, string>();

async function web(key: string): Promise<Source> {
  let id = users.get(key);
  if (!id) {
    id = await lookupUser(key);
    users.set(key, id);
  }
  return webSource(key, id);
}

// A failure of the app that is a reason to try zotero.org: it is not running, does not allow other programs yet, or said something else.
const fallback = (e: unknown): boolean => e instanceof ZoteroError && (isKind(e, "notRunning") || isKind(e, "localOff") || isKind(e, "other"));

// use runs fn against the Zotero app on this computer and, if that cannot be reached and a key is saved, against zotero.org. It
// returns where the answer came from.
async function use<T>(fn: (s: Source) => Promise<T>): Promise<{ value: T; via: string }> {
  try {
    return { value: await fn(localSource()), via: VIA_APP };
  } catch (e) {
    const key = await webKey();
    if (!key || !fallback(e)) throw e;
    return { value: await fn(await web(key)), via: VIA_WEB };
  }
}

const wire = (e: Entry) => ({ key: e.key, csl: e.csl });

async function answer(call: CiteCall): Promise<CiteReply> {
  switch (call.op) {
    case "items": {
      if (call.collection && !KEY.test(call.collection)) throw Object.assign(new Error("That is not a Zotero collection."), { plain: true });
      const { value, via } = await use((s) => items(s, { collection: call.collection, query: call.query, start: call.start, limit: call.limit }));
      return { items: value.items.map(wire), total: value.total, nextStart: value.nextStart || undefined, version: value.version, via };
    }
    case "collections": {
      const { value, via } = await use((s) => collections(s));
      return { collections: value.map((c) => ({ key: c.key, name: c.name, parent: c.parent || undefined, items: c.items })), via };
    }
    case "item": {
      if (!KEY.test(call.key)) throw fail("notFound");
      const { value, via } = await use((s) => item(s, call.key));
      return { csl: value.entry.csl, version: value.version, via };
    }
    case "changed": {
      const keys = call.keys.filter((k) => KEY.test(k));
      if (!keys.length) return { notModified: true };
      const { value, via } = await use((s) => items(s, { keys, limit: keys.length, sinceVersion: call.since }));
      if (value.notModified) return { notModified: true, version: value.version, via };
      return { version: value.version, items: value.items.map(wire), via };
    }
  }
  throw new Error("It was asked something it does not know.");
}

// check looks at the link: the app on this computer first, then zotero.org when a key is saved.
interface Checked { ok: boolean; text: string }

async function check(): Promise<Checked> {
  try {
    const { via } = await use((s) => items(s, { limit: 1 }));
    return { ok: true, text: via === VIA_WEB ? "Connected through zotero.org, because the Zotero app was not available." : "Connected to Zotero." };
  } catch (e) {
    if (e instanceof ZoteroError) return { ok: false, text: e.message };
    const m = String((e as Error)?.message || "");
    return { ok: false, text: explain("other", m) };
  }
}

const remember = (c: Checked) => glossa.settings.set("last", c);

glossa.register({
  cite: answer,

  async button(call) {
    if (call.id !== "test") return;
    glossa.ui.notice("Checking Zotero…");
    const c = await check();
    await remember(c);
    glossa.ui.notice(c.text);
  },

  async status() {
    const lines: StatusLine[] = [];
    const c = await check();
    await remember(c);
    lines.push({ text: c.text, tone: c.ok ? "ok" : "warn" });
    lines.push({ text: (await webKey()) ? "A Zotero key is saved on this computer." : "No Zotero key saved." });
    return lines;
  },
});
