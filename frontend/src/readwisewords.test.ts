import { describe, expect, it } from "vitest";
import { plainText, shortText } from "./readwisewords";

describe("plainText", () => {
  it("drops the header's emphasis and links, rules and quote marks", () => {
    expect(plainText("*[From Readwise](https://readwise.io/bookreview/3)* · *[Original](https://x.org/a)*\n\n---\n\n> A **bold** word\n> and more"))
      .toBe("From Readwise · Original\n\nA bold word\nand more");
  });
});

describe("shortText and excerptText", () => {
  it("cuts at a word and says so", () => {
    expect(shortText("one two three four five", 12)).toBe("one two…");
    expect(shortText("short", 12)).toBe("short");
  });
});
