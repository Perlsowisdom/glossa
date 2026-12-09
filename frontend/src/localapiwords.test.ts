import { describe, expect, it } from "vitest";
import { appOfChange, levelWords, parseAsk, parseOpen } from "./localapiwords";

describe("local API events", () => {
  it("lists what an app may do in the fixed order, without repeats", () => {
    expect(levelWords(["write", "open", "open"])).toEqual(["open passages and books in Glossa", "add and change notes, highlights and lists"]);
    expect(levelWords([])).toEqual([]);
  });

  it("reads a connection question and ignores a malformed one", () => {
    expect(parseAsk({ id: "a1", name: " Reader ", levels: ["read", "root"] })).toEqual({ id: "a1", name: "Reader", levels: ["read"] });
    expect(parseAsk({ id: "a1", name: "", levels: ["read"] })).toBeNull();
    expect(parseAsk({ id: "a1", name: "X", levels: ["root"] })).toBeNull();
    expect(parseAsk(null)).toBeNull();
  });

  it("opens only app addresses and searches, never other addresses", () => {
    expect(parseOpen({ address: "#passage/John%203%3A16" })).toEqual({ address: "#passage/John%203%3A16" });
    expect(parseOpen({ address: "#settings/privacy" })).toBeNull();
    expect(parseOpen({ address: "https://example.com" })).toBeNull();
    expect(parseOpen({ search: " grace " })).toEqual({ search: "grace" });
    expect(parseOpen({})).toBeNull();
  });

  it("tells which app made a change from the command it was logged under", () => {
    expect(appOfChange("note.create via Sermon Prep")).toBe("Sermon Prep");
    expect(appOfChange("note.update")).toBe("");
  });
});
