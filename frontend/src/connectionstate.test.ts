import { describe, expect, it } from "vitest";
import { ConnState, citationHint, citeSearchHint, emptyState, isUsable } from "./connectionstate";
import { ConnectionInfo } from "./connectwords";

const conn = (id: string, o: Partial<ConnectionInfo> = {}): ConnectionInfo => ({
  id, name: id, sign_in: "app", capabilities: [], sends: "", enabled: true, key_set: false, ...o,
});
const state = (o: Partial<ConnState>): ConnState => ({ ...emptyState(), ...o });

describe("isUsable", () => {
  it("needs Any on and paired", () => {
    expect(isUsable("any", state({ conns: [conn("any", { enabled: false })], anyPaired: true }))).toBe(false);
    expect(isUsable("any", state({ conns: [conn("any")], anyPaired: false }))).toBe(false);
    expect(isUsable("any", state({ conns: [conn("any")], anyPaired: true }))).toBe(true);
  });
  it("needs Obsidian on, with a vault and no problem", () => {
    const on = [conn("obsidian")];
    expect(isUsable("obsidian", state({ conns: on }))).toBe(false);
    expect(isUsable("obsidian", state({ conns: on, obsidian: { vault: true, problem: true } }))).toBe(false);
    expect(isUsable("obsidian", state({ conns: on, obsidian: { vault: true, problem: false } }))).toBe(true);
    expect(isUsable("obsidian", state({ conns: [conn("obsidian", { enabled: false })], obsidian: { vault: true, problem: false } }))).toBe(false);
  });
  it("needs a key for Readwise, and only where one is required for Zotero", () => {
    const key = { label: "Token", help: "", required: true };
    expect(isUsable("readwise", state({ conns: [conn("readwise", { key })] }))).toBe(false);
    expect(isUsable("readwise", state({ conns: [conn("readwise", { key, key_set: true })] }))).toBe(true);
    expect(isUsable("zotero", state({ conns: [conn("zotero", { key: { ...key, required: false } })] }))).toBe(true);
    expect(isUsable("zotero", state({ conns: [conn("zotero", { enabled: false })] }))).toBe(false);
  });
  it("is false for a connection that is not there", () => {
    expect(isUsable("any", emptyState())).toBe(false);
  });
});

describe("words that follow what is usable", () => {
  it("mentions Zotero only when it can be used", () => {
    expect(citeSearchHint(true)).toContain("Zotero");
    expect(citeSearchHint(false)).not.toContain("Zotero");
    expect(citationHint(false)).not.toContain("Zotero");
  });
});
