import { describe, expect, it } from "vitest";
import { CHOICES, aiParams, aiText, capLooser, capParams, kindOf, licenceParams, looser, plainName } from "./licencewords";

describe("licenceParams", () => {
  it("keeps Creative Commons IDs and records other IDs as open licences", () => {
    expect(licenceParams("open", { spdx: " CC-BY-4.0 " })).toEqual({ type: "creative_commons", spdx: "CC-BY-4.0" });
    expect(licenceParams("open", { spdx: "GFDL-1.3" })).toEqual({ type: "open_other", share_allowed: true, spdx: "GFDL-1.3" });
    expect(licenceParams("open")).toEqual({ type: "creative_commons", spdx: "CC-BY-4.0" });
  });

  it("applies the defaults of the matching type, and ignores an ID that does not fit the kind", () => {
    expect(licenceParams("free")).toEqual({ type: "public_domain" });
    expect(licenceParams("free", { spdx: "CC0-1.0" })).toEqual({ type: "creative_commons", spdx: "CC0-1.0" });
    expect(licenceParams("read")).toEqual({ type: "creative_commons", spdx: "CC-BY-NC-ND-4.0" });
    expect(licenceParams("read", { spdx: "CC-BY-ND-4.0" })).toEqual({ type: "creative_commons", spdx: "CC-BY-ND-4.0" });
    // A licence that allows changes is not "free to read"; a no-changes ID is not "open".
    expect(licenceParams("read", { spdx: "CC-BY-4.0" })).toEqual({ type: "creative_commons", spdx: "CC-BY-NC-ND-4.0" });
    expect(licenceParams("open", { spdx: "CC-BY-NC-4.0" })).toEqual({ type: "creative_commons", spdx: "CC-BY-4.0" });
    expect(licenceParams("personal", { spdx: "CC-BY-4.0" })).toEqual({ type: "personal_purchase" });
  });
});

describe("kinds", () => {
  it("offers four kinds with a sentence each", () => {
    expect(CHOICES.map(([k]) => k)).toEqual(["free", "open", "read", "personal"]);
    for (const [, name, sentence] of CHOICES) expect(name && sentence).toBeTruthy();
  });

  it("takes the kind from the API when it sends one", () => {
    const info = { kind: "read" as const, name: "Free to read", sentence: "", tags: [] };
    expect(kindOf({ type: "public_domain" }, info)).toBe("read");
    expect(plainName({ type: "public_domain" }, info)).toBe("Free to read");
  });

  it("falls back to the core's rule for a licence that arrives without a kind, never giving more", () => {
    expect(kindOf({ type: "public_domain" })).toBe("free");
    expect(kindOf({ type: "own_work" })).toBe("free");
    expect(kindOf({ type: "creative_commons", spdx: "CC0-1.0" })).toBe("free");
    expect(kindOf({ type: "creative_commons", spdx: "CC-BY-SA-4.0" })).toBe("open");
    expect(kindOf({ type: "creative_commons", spdx: "CC-BY-NC-4.0" })).toBe("read");
    expect(kindOf({ type: "creative_commons", spdx: "CC-BY-ND-4.0" })).toBe("read");
    expect(kindOf({ type: "creative_commons" })).toBe("read");
    expect(kindOf({ type: "open_other", share_allowed: true })).toBe("open");
    expect(kindOf({ type: "open_other", share_allowed: false })).toBe("personal");
    expect(kindOf({ type: "unknown" })).toBe("personal");
    expect(kindOf(null)).toBe("personal");
    expect(plainName("personal_purchase")).toBe("Personal copy");
  });
});

describe("the AI rule", () => {
  it("says the rule in one line, with the quoted words", () => {
    expect(aiText({ kind: "open" })).toBe("AI: may be sent");
    expect(aiText({ kind: "personal" })).toBe("AI: only to a model on this computer");
    expect(aiText({ kind: "free", ai: "none", ai_line: "AI: never sent", ai_words: "No AI training." })).toBe("AI: never sent \u2013 \u201cNo AI training.\u201d");
  });
  it("asks for permission only to send more", () => {
    expect(looser("allowed", "local")).toBe(true);
    expect(looser("local", "none")).toBe(true);
    expect(looser("none", "allowed")).toBe(false);
    expect(looser("local", "local")).toBe(false);
    expect(aiParams("allowed", true)).toEqual({ ai_use: "allowed", ai_permission: true });
    expect(aiParams("none", false)).toEqual({ ai_use: "none" });
  });
});

describe("the AI cap", () => {
  it("asks permission only for a cap that sends more", () => {
    expect(capLooser(10, 30, 5, 30)).toBe(true);
    expect(capLooser(5, 10, 5, 30)).toBe(true);
    expect(capLooser(2, 60, 5, 30)).toBe(false);
    expect(capParams(2, 30, false)).toEqual({ ai_cap_percent: 2, ai_cap_days: 30 });
  });
});
