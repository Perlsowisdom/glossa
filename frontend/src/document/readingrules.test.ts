import { describe, expect, it } from "vitest";
import { BEAT_EVERY, IDLE_AFTER, beatTarget, shouldFollow } from "./readingrules";

const now = 10_000_000;

describe("when reading counts", () => {
  const one = [{ itemId: "b1", touched: 0 }];
  it("counts only with focus, an open book and something done in the last few minutes", () => {
    expect(beatTarget(now, now - 1000, true, one)).toBe("b1");
    expect(beatTarget(now, now - 1000, false, one)).toBeNull(); // the window is not in front
    expect(beatTarget(now, now - 1000, true, [])).toBeNull(); // no book is open
    expect(beatTarget(now, now - IDLE_AFTER - 1, true, one)).toBeNull(); // the person went away
    expect(beatTarget(now, now - IDLE_AFTER, true, one)).toBe("b1");
  });
  it("counts the book used last when several are open, and none when none was used", () => {
    const two = [{ itemId: "a", touched: now - 5000 }, { itemId: "b", touched: now - 1000 }];
    expect(beatTarget(now, now, true, two)).toBe("b");
    expect(beatTarget(now, now, true, [{ itemId: "a", touched: 0 }, { itemId: "b", touched: 0 }])).toBeNull();
  });
  it("beats more often than the core's gap, so a steady reader is one session", () => {
    expect(BEAT_EVERY).toBeLessThan(45_000);
  });
});

describe("following a place a plugin set", () => {
  it("follows when the person has not moved since the plugin asked", () => {
    expect(shouldFollow(1000, 2000)).toBe(true);
    expect(shouldFollow(2000, 2000)).toBe(true);
  });
  it("stays where the person is when they moved after the plugin asked", () => {
    expect(shouldFollow(2001, 2000)).toBe(false);
  });
});
