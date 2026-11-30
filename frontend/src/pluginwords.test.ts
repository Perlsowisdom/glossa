import { describe, expect, it } from "vitest";
import { choicesFor, conflictHeading, conflictIntro, lastSynced, reviewLabel, syncButton } from "./pluginwords";

const fmt = { time: () => "14:05", date: () => "3 March 2026" };

describe("Last synced", () => {
  const now = new Date(2026, 10, 29, 15, 0, 0).getTime();
  it("says when it never ran", () => expect(lastSynced(0, now, fmt)).toBe("Not synced yet."));
  it("says just now, minutes and hours", () => {
    expect(lastSynced(now - 20_000, now, fmt)).toBe("Last synced: just now");
    expect(lastSynced(now - 60_000, now, fmt)).toBe("Last synced: 1 minute ago");
    expect(lastSynced(now - 5 * 60_000, now, fmt)).toBe("Last synced: 5 minutes ago");
    expect(lastSynced(now - 61 * 60_000, now, fmt)).toBe("Last synced: 1 hour ago");
    expect(lastSynced(now - 2 * 3_600_000, now, fmt)).toBe("Last synced: 2 hours ago");
  });
  it("says yesterday, then a date", () => {
    expect(lastSynced(new Date(2026, 10, 28, 14, 5).getTime(), now, fmt)).toBe("Last synced: yesterday at 14:05");
    expect(lastSynced(new Date(2026, 9, 3, 14, 5).getTime(), now, fmt)).toBe("Last synced: 3 March 2026 at 14:05");
  });
  it("never goes into the future when the clock is behind", () => expect(lastSynced(now + 5000, now, fmt)).toBe("Last synced: just now"));
});

describe("the words of a sync", () => {
  it("names the button after the plugin", () => expect(syncButton("Any")).toBe("Sync with Any now"));
  it("offers the usual three for a conflict", () => {
    const c = choicesFor({}, "Any");
    expect(c.map((x) => x.label)).toEqual(["Keep Glossa’s", "Keep Any’s", "Keep both"]);
    expect(c.map((x) => x.choice)).toEqual(["glossa", "theirs", "both"]);
  });
  it("offers Send again or Unlink for a page that is gone, and deletes nothing", () => {
    const c = choicesFor({ removed: true }, "Any");
    expect(c.map((x) => x.label)).toEqual(["Send again", "Unlink"]);
    expect(c.map((x) => x.choice)).toEqual(["glossa", "theirs"]);
    expect(c.every((x) => !/delete/i.test(x.label))).toBe(true);
  });
  it("heads and introduces the list in plain words", () => {
    expect(conflictHeading(3)).toBe("Needs you (3)");
    expect(conflictIntro(false)).toContain("changed in both places");
    expect(conflictIntro(true)).toContain("Nothing here has been deleted");
    expect(reviewLabel(1)).toBe("Review 1 item");
    expect(reviewLabel(2)).toBe("Review 2 items");
  });
  it("uses no code names", () => {
    const all = [syncButton("Any"), ...choicesFor({}, "Any").flatMap((x) => [x.label, x.hint]), ...choicesFor({ removed: true }, "Any").flatMap((x) => [x.label, x.hint]), conflictIntro(true)].join(" ");
    expect(all).not.toMatch(/[a-z]+_[a-z]+|\.\w+\(/);
  });
});
