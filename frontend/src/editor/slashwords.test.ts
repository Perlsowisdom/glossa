import { describe, expect, it } from "vitest";
import { slashQuery, tableSize } from "./slashwords";

describe("slash menu", () => {
  it("finds a slash being typed before the caret", () => {
    expect(slashQuery("/")).toBe("");
    expect(slashQuery("text /hea")).toBe("hea");
    expect(slashQuery("/table3x2")).toBe("table3x2");
    expect(slashQuery("/table3×")).toBe("table3×");
    expect(slashQuery("and/or")).toBeNull();
    expect(slashQuery("/two words")).toBeNull();
    expect(slashQuery("1/2")).toBeNull();
  });
});

describe("table sizes", () => {
  it("caps anything over 10", () => {
    expect(tableSize("table12x30")).toEqual({ rows: 10, cols: 10 });
    expect(tableSize("table0x3")).toEqual({ rows: 1, cols: 3 });
  });
});
