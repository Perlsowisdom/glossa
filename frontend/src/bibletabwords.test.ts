import { describe, expect, it } from "vitest";
import { NO_BIBLE, bibleTitle, canRemove, pickBible, splitBibleTitle, toggleBible, versionLabel } from "./bibletabwords";

describe("Bible tab label", () => {
  it("joins versions and passage, and splits them again", () => {
    expect(bibleTitle(["ESV"], "Isaiah 64")).toBe("ESV · Isaiah 64");
    expect(bibleTitle(["ESV", "KJV"], "John 3:16")).toBe("ESV, KJV · John 3:16");
    expect(splitBibleTitle("ESV, KJV · John 3:16")).toEqual({ version: "ESV, KJV", rest: "John 3:16" });
  });
  it("says so when no Bible is chosen", () => {
    expect(bibleTitle([], "John 3")).toBe(`${NO_BIBLE} · John 3`);
    expect(versionLabel(NO_BIBLE)).toBe("Choose a Bible");
  });
  it("has no version part when the label has no separator", () => {
    expect(splitBibleTitle("Bible")).toBeNull();
    expect(splitBibleTitle(" · John 3")).toBeNull();
    expect(splitBibleTitle("ESV · ")).toBeNull();
  });
  it("labels the control for a screen reader", () => {
    expect(versionLabel("ESV")).toBe("Change Bible (ESV)");
  });
});

describe("choosing Bibles", () => {
  const installed = ["esv", "kjv", "web"];
  it("a plain pick replaces what was shown", () => {
    expect(pickBible(["esv", "kjv"], "web")).toEqual(["web"]);
  });
  it("＋ adds beside the others, in the installed order", () => {
    expect(toggleBible(["web"], "esv", installed)).toEqual(["esv", "web"]);
  });
  it("＋ again takes it away, but never the last one", () => {
    expect(toggleBible(["esv", "kjv"], "kjv", installed)).toEqual(["esv"]);
    expect(toggleBible(["esv"], "esv", installed)).toEqual(["esv"]);
    expect(canRemove(["esv"])).toBe(false);
    expect(canRemove(["esv", "kjv"])).toBe(true);
  });
});
