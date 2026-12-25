import { describe, expect, it } from "vitest";
import { plainMorph } from "./morphwords";

describe("plainMorph", () => {
  it("reads Greek codes", () => {
    expect(plainMorph("robinson:V-AAI-3S")).toBe("verb, aorist, active, indicative, third person, singular");
    expect(plainMorph("V-2AAP-NSM")).toBe("verb, aorist, active, participle, nominative, masculine, singular");
    expect(plainMorph("robinson:T-NSM robinson:N-NSM")).toBe("article, nominative, masculine, singular; noun, nominative, masculine, singular");
    expect(plainMorph("P-1GS")).toBe("personal pronoun, first person, genitive, singular");
    expect(plainMorph("CONJ")).toBe("conjunction");
  });
  it("reads Hebrew codes", () => {
    expect(plainMorph("oshm:HVqp3ms")).toBe("verb, qal, perfect, third person, masculine, singular");
    expect(plainMorph("HC/Td/Ncfpa")).toBe("and + article + noun, feminine, plural, absolute");
  });
  it("leaves out a code a reader cannot use", () => {
    expect(plainMorph("strongMorph:TH8804")).toBe("");
    expect(plainMorph("robinson:ZZZ")).toBe("");
    expect(plainMorph(undefined)).toBe("");
  });
});
