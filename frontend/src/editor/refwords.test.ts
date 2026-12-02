import { describe, expect, it } from "vitest";
import { refCandidates } from "./refwords";

const texts = (s: string) => refCandidates(s).map((c) => c.text);

describe("references before the caret", () => {
  it("offers the words before the numbers, longest first", () => {
    expect(texts("see Rom 8:28")).toEqual(["see Rom 8:28", "Rom 8:28"]);
    expect(texts("Rom 8:28")).toEqual(["Rom 8:28"]);
  });
});
