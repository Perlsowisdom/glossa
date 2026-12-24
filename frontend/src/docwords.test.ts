import { describe, expect, it } from "vitest";
import { monthDays, suggestTags } from "./docwords";

describe("calendar", () => {
  it("lays out a month from Sunday", () => {
    const nov = monthDays(2026, 10); // 1 November 2026 is a Sunday
    expect(nov[0]).toEqual({ day: 1, iso: "2026-11-01", sunday: true });
    expect(nov).toHaveLength(30);
    const oct = monthDays(2026, 9); // 1 October 2026 is a Thursday
    expect(oct.slice(0, 4).every((d) => d.day === 0)).toBe(true);
    expect(oct[4]).toMatchObject({ day: 1, sunday: false });
    expect(oct.find((d) => d.day === 4)?.sunday).toBe(true);
  });
});


describe("tag suggestions", () => {
  const known = ["hope", "grace", "disgrace", "faith"]; // most used first
  it("offers the most used, leaving out the note's own", () => {
    expect(suggestTags(known, ["hope"], "", 2)).toEqual(["grace", "disgrace"]);
  });
  it("puts tags that start with what was typed first", () => {
    expect(suggestTags(["disgrace", "grace"], [], " GR")).toEqual(["grace", "disgrace"]);
  });
});
