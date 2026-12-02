import { describe, expect, it } from "vitest";
import { handDays, splitList } from "./planwords";

describe("typed lists", () => {
  it("splits books and passages", () => {
    expect(splitList("Mark, Rom 1-8;\nPs 23")).toEqual(["Mark", "Rom 1-8", "Ps 23"]);
    expect(splitList("  ")).toEqual([]);
  });
  it("reads days listed by hand", () => {
    expect(handDays("John 1; Ps 23\n\nRom 8")).toEqual([{ refs: ["John 1", "Ps 23"] }, { refs: ["Rom 8"] }]);
  });
});

