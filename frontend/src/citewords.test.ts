import { describe, expect, it } from "vitest";
import { matchStyles } from "./citewords";

describe("citation words", () => {
  it("finds styles by the words of their title or id", () => {
    const list = [{ id: "apa", title: "APA Style 7th edition" }, { id: "chicago-author-date", title: "Chicago Manual of Style 18th edition (author-date)" },
      { id: "nature", title: "Nature" }];
    expect(matchStyles(list, "chicago author").map((s) => s.id)).toEqual(["chicago-author-date"]);
    expect(matchStyles(list, "STYLE").map((s) => s.id)).toEqual(["apa", "chicago-author-date"]);
    expect(matchStyles(list, "")).toHaveLength(3);
    expect(matchStyles(list, "zz")).toEqual([]);
  });
});
