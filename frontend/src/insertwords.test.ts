import { describe, expect, it } from "vitest";
import { highlightText } from "./insertwords";

describe("highlight words", () => {
  it("reads all the words, or a range of them", () => {
    const row = { text: "  And we   know that all things  " };
    expect(highlightText(row)).toBe("And we know that all things");
    expect(highlightText(row, { start: 7, end: 11 })).toBe("know");
    expect(highlightText(row, { start: -5, end: 999 })).toBe("And we know that all things");
    expect(highlightText({ locator: { text: "from the locator" } })).toBe("from the locator");
  });
});
