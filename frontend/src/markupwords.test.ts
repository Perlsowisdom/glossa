import { describe, expect, it } from "vitest";
import { parseMarkup, plainText } from "./markupwords";

describe("parseMarkup", () => {

  it("survives unbalanced tags", () => {
    const nodes = parseMarkup(`a</j><j>b<w s="H1">c</j>d`);
    expect(plainText(nodes)).toBe("abcd");
  });
});

