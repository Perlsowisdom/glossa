import { describe, expect, it } from "vitest";
import { exportSummary, importSummary } from "./highlightexchange";

const base = { kind: "book" as const, count: 5, added: 3, already_there: 1, unplaced: 1 };

describe("import summary", () => {
  it("counts what is added, kept and not placed", () => {
    const l = importSummary(base, "Romans");
    expect(l).toHaveLength(3);
    expect(l[0]).toContain("3 highlights");
    expect(l[1]).toContain("1 is already there");
    expect(l[2]).toContain("1 highlight could not be placed");
  });
  it("says so when nothing is new", () => {
    expect(importSummary({ ...base, added: 0, already_there: 0, unplaced: 0 }, "Romans")).toEqual(["Nothing new would be added."]);
  });
});

describe("export summary", () => {
  it("tells when the licence kept the words out", () => {
    expect(exportSummary({ count: 2, title: "T", quotes_left_out: true }).length).toBeGreaterThan(exportSummary({ count: 2, title: "T" }).length);
    expect(exportSummary({ count: 1, title: "T", path: "a.annotation" })).toBe("1 highlight saved to a.annotation.");
  });
});
