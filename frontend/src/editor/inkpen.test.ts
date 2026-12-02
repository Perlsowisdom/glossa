import { describe, expect, it } from "vitest";
import { restorePen } from "./inkpen";

describe("the remembered pen", () => {
  it("never starts on the eraser, and drops values it does not know", () => {
    expect(restorePen({ tool: "erase", colour: "teal", width: 9 })).toEqual({ tool: "pen", colour: "ink", width: 2 });
  });
});
