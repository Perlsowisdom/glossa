import { describe, expect, it } from "vitest";
import { fitTabs } from "./sidebar";

describe("fitTabs", () => {
  it("swaps the chosen tab into the strip", () => expect(fitTabs([50, 50, 50, 50], 3, 150, 30)).toEqual([0, 3]));
});
