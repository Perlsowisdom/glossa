import { describe, expect, it } from "vitest";
import { alsoInText, hiddenText, moveSource, showDuplicatesLabel, sourceMoveLabel } from "./sourceorderwords";

describe("moveSource", () => {
  it("moves one place and stops at the ends", () => {
    const o = ["helloao", "crosswire", "stepbible", "ebible"];
    expect(moveSource(o, 1, -1)).toEqual(["crosswire", "helloao", "stepbible", "ebible"]);
    expect(moveSource(o, 1, 1)).toEqual(["helloao", "stepbible", "crosswire", "ebible"]);
    expect(moveSource(o, 0, -1)).toEqual(o);
    expect(moveSource(o, 3, 1)).toEqual(o);
    expect(o[0]).toBe("helloao");
  });
});

describe("words", () => {
  it("says it plainly", () => {
    expect(sourceMoveLabel("CrossWire", -1)).toBe("Move CrossWire up");
    expect(sourceMoveLabel("CrossWire", 1)).toBe("Move CrossWire down");
    expect(hiddenText(1)).toBe("1 duplicate hidden from less preferred sources");
    expect(hiddenText(12)).toBe("12 duplicates hidden from less preferred sources");
    expect(showDuplicatesLabel(false)).toBe("Show them");
    expect(showDuplicatesLabel(true)).toBe("Hide them");
    expect(alsoInText("CrossWire")).toBe("Also in CrossWire");
  });
});
