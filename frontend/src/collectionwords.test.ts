import { describe, expect, it } from "vitest";
import { formFromRule, ruleFromForm } from "./collectionwords";

describe("ruleFromForm", () => {
  it("round trips through formFromRule", () => {
    const r = { type: "none", tradition: "Reformed", text: "romans", language: "en", year_from: 1500, year_to: 1700, folder_id: "f1", licence: "public_domain" };
    expect(ruleFromForm(formFromRule(r))).toEqual(r);
  });
});

