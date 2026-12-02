import { describe, expect, it } from "vitest";
import { spellOn, wantsNativeMenu } from "./spellcheck";

const store = (v: string | null) => ({ getItem: () => v });
const inside = (yes: boolean) => ({ closest: (s: string) => (yes && s === "[data-prose]" ? {} : null) });

describe("spellOn", () => {
  it("is on until it is turned off", () => {
    expect(spellOn(store(null))).toBe(true);
    expect(spellOn(store("1"))).toBe(true);
    expect(spellOn(store("0"))).toBe(false);
  });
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
