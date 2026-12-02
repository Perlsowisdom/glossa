import { describe, expect, it } from "vitest";
import { licenceParams } from "./licencewords";

describe("licenceParams", () => {
  it("keeps Creative Commons IDs and records other IDs as open licences", () => {
    expect(licenceParams("free", { spdx: " CC-BY-4.0 " })).toEqual({ type: "creative_commons", spdx: "CC-BY-4.0" });
    expect(licenceParams("free", { spdx: "GFDL-1.3" })).toEqual({ type: "open_other", share_allowed: true, spdx: "GFDL-1.3" });
  });
});
