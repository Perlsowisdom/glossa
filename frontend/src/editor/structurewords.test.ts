import { describe, expect, it } from "vitest";
import { foldedRange } from "./structurewords";

describe("folding", () => {
  it("hides a section up to the next heading as high", () => {
    // # A, p, ## B, p, # C, p
    const levels = [1, 0, 2, 0, 1, 0];
    expect(foldedRange(levels, [true, false, false, false, false, false])).toEqual([false, true, true, true, false, false]);
    expect(foldedRange(levels, [false, false, true, false, false, false])).toEqual([false, false, false, true, false, false]);
  });
});

