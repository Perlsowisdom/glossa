import { describe, expect, it } from "vitest";
import { familyText, kilobytes, refLabel } from "./atlaswords";

describe("timeline words", () => {
  it("groups family with parents first and leaves out empty groups", () => {
    const got = familyText([{ relation: "children", id: "a", name: "A" }, { relation: "father", id: "b", name: "B" }]);
    expect(got.map(([label]) => label)).toEqual(["Father", "Children"]);
  });
  it("writes sizes and references", () => {
    expect(kilobytes(2_758_249)).toBe("3 MB");
    expect(refLabel("1Sam.3.4")).toBe("1Sam 3:4");
  });
});
