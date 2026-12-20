import { describe, expect, it } from "vitest";
import { formFromRule, ruleFromForm, ruleSummary } from "./collectionwords";

describe("ruleFromForm", () => {
  it("round trips through formFromRule", () => {
    const r = { type: "none", tradition: "Reformed", text: "romans", language: "en", year_from: 1500, year_to: 1700, folder_id: "f1", licence: "public_domain" };
    expect(ruleFromForm(formFromRule(r))).toEqual(r);
    expect(ruleFromForm(formFromRule({ licence_kind: "open" }))).toEqual({ licence_kind: "open" });
  });
});

describe("ruleSummary", () => {
  it("says it in plain words", () => {
    expect(ruleSummary({ type: "Commentary (New Testament)", tradition: "Reformed", author: "Calvin" }))
      .toBe("Commentary (New Testament), Reformed, by Calvin");
    expect(ruleSummary({ type: "none", year_from: 1500, year_to: 1600, licence: "creative_commons", language: "grc" }))
      .toBe("no type yet, Ancient Greek, 1500 to 1600, Creative Commons");
    expect(ruleSummary({ year_to: 1700, folder_id: "f" }, () => "Books")).toBe("1700 or earlier, in Books");
    expect(ruleSummary({})).toBe("all books");
  });
});

