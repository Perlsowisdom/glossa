import { describe, expect, it } from "vitest";
import { spellOn, wantsNativeMenu } from "./spellcheck";

const inside = (yes: boolean) => ({ closest: (s: string) => (yes && s === "[data-prose]" ? {} : null) });

describe("spellOn", () => {
  it("is on when storage is missing or throws", () => {
    expect(spellOn(null)).toBe(true);
    expect(spellOn({ getItem: () => { throw new Error("blocked"); } })).toBe(true);
  });
});

describe("wantsNativeMenu", () => {
  it("only in writing fields with spell checking on", () => {
    expect(wantsNativeMenu(inside(true), true)).toBe(true);
    expect(wantsNativeMenu(inside(true), false)).toBe(false);
    expect(wantsNativeMenu(inside(false), true)).toBe(false);
    expect(wantsNativeMenu(null, true)).toBe(false);
  });
});
