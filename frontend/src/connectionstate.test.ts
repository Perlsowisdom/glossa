import { describe, expect, it } from "vitest";
import { ConnState, emptyState, isUsable } from "./connectionstate";
import { ConnectionInfo } from "./connectwords";

const conn = (id: string, o: Partial<ConnectionInfo> = {}): ConnectionInfo => ({
  id, name: id, sign_in: "app", capabilities: [], sends: "", enabled: true, key_set: false, ...o,
});
const state = (o: Partial<ConnState>): ConnState => ({ ...emptyState(), ...o });

describe("isUsable", () => {
  it("needs Obsidian on, with a vault and no problem", () => {
    const on = [conn("obsidian")];
    expect(isUsable("obsidian", state({ conns: on }))).toBe(false);
    expect(isUsable("obsidian", state({ conns: on, obsidian: { vault: true, problem: true } }))).toBe(false);
    expect(isUsable("obsidian", state({ conns: on, obsidian: { vault: true, problem: false } }))).toBe(true);
    expect(isUsable("obsidian", state({ conns: [conn("obsidian", { enabled: false })], obsidian: { vault: true, problem: false } }))).toBe(false);
  });
  it("needs a key only where one is required for Zotero", () => {
    const key = { label: "Key", help: "", required: true };
    expect(isUsable("zotero", state({ conns: [conn("zotero", { key: { ...key, required: false } })] }))).toBe(true);
    expect(isUsable("zotero", state({ conns: [conn("zotero", { enabled: false })] }))).toBe(false);
  });
});

