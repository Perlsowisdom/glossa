import { describe, expect, it } from "vitest";
import { OpenDoc, flushOpenDocs, registerDoc, reloadOpenDocs } from "./activedoc";

// A sync saves what the person typed first, then reloads the pages it changed (and only those).
const fakeEl = { addEventListener() {}, removeEventListener() {} } as unknown as HTMLElement;
function doc(kind: "note" | "sermon", id: string, log: string[]): OpenDoc {
  return { kind, el: fakeEl, id: () => id, title: () => id, insert() {}, text: () => "",
    flush: async () => { log.push(`flush ${id}`); }, reload: async () => { log.push(`reload ${id}`); } };
}

describe("open pages and a sync", () => {
  it("saves every open page before a sync", async () => {
    const log: string[] = [];
    const off = [registerDoc(doc("note", "n1", log)), registerDoc(doc("sermon", "s1", log))];
    await flushOpenDocs();
    expect(log.sort()).toEqual(["flush n1", "flush s1"]);
    off.forEach((f) => f());
  });
  it("is not stopped by a page that cannot save or reload", async () => {
    const log: string[] = [];
    const bad: OpenDoc = { ...doc("note", "bad", log), flush: async () => { throw new Error("no"); }, reload: async () => { throw new Error("no"); } };
    const off = [registerDoc(bad), registerDoc(doc("note", "ok", log))];
    await flushOpenDocs();
    await reloadOpenDocs([{ kind: "note", item_id: "bad" }, { kind: "note", item_id: "ok" }]);
    expect(log).toContain("flush ok");
    expect(log).toContain("reload ok");
    off.forEach((f) => f());
  });
});
