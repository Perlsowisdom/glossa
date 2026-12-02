import { describe, expect, it } from "vitest";
import { loadWaiting, saveWaiting } from "./printwords";

describe("print words", () => {

  it("remembers parts to print later, and copes with bad storage", () => {
    const mem: Record<string, string> = {};
    const store = { getItem: (k: string) => mem[k] ?? null, setItem: (k: string, v: string) => void (mem[k] = v) };
    expect(loadWaiting(store)).toEqual([]);
    saveWaiting([{ title: "a", sources: [{ kind: "note", id: "1" }], options: {}, saved: "2026-10-29" }], store);
    expect(loadWaiting(store)[0].title).toBe("a");
    mem["glossa.printLater"] = "{bad";
    expect(loadWaiting(store)).toEqual([]);
  });
});
