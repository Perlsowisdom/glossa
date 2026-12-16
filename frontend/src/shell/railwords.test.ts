import { describe, expect, it } from "vitest";
import { overflowName, shortcut } from "./railwords";

describe("railwords", () => {
  it("writes shortcuts as people read them", () => {
    expect(shortcut("Control+F")).toBe("Ctrl+F");
    expect(shortcut("Control+F Alt+F")).toBe("Ctrl+F or Alt+F");
    expect(shortcut(undefined)).toBe("");
  });
  it("names the overflow button by what it holds", () => {
    expect(overflowName(3)).toEqual({ label: "Tools", name: "Tools and help" });
    expect(overflowName(0)).toEqual({ label: "Help", name: "Help" });
  });
});
