import { describe, expect, it } from "vitest";
import { NAV_GROUPS, groupOf, isOpen, normalizeFold, opened, toggled } from "./settingsnav";

const plugins = NAV_GROUPS.find((g) => g.id === "plugins")!;
const look = NAV_GROUPS.find((g) => g.id === "look")!;

describe("Settings groups", () => {
  it("puts each page, and every plugin's own page, in its group", () => {
    expect(groupOf("freebooks")).toBe("books");
    expect(groupOf("model")).toBe("data");
    expect(groupOf("plugins-browse")).toBe("plugins");
    expect(groupOf("plugin-any")).toBe("plugins");
    expect(groupOf("connections")).toBeUndefined();
  });

  it("starts with every group open except Plugins", () => {
    expect(NAV_GROUPS.filter((g) => !isOpen(g, {}, "appearance")).map((g) => g.id)).toEqual(["plugins"]);
  });

  it("opens the group that holds the shown page, even when it was folded", () => {
    expect(isOpen(plugins, { plugins: false }, "plugin-any")).toBe(true);
    expect(isOpen(look, { look: false }, "appearance")).toBe(true);
    expect(isOpen(look, { look: false }, "sync")).toBe(false);
  });

  it("remembers a fold and an unfold, and ignores junk", () => {
    expect(toggled(look, {}, "sync")).toEqual({ look: false });
    expect(toggled(plugins, { look: false }, "sync")).toEqual({ look: false, plugins: true });
    expect(normalizeFold({ look: "no", plugins: true, nope: true })).toEqual({ plugins: true });
    expect(normalizeFold(null)).toEqual({});
  });

  it("keeps a group open after a page in it was opened", () => {
    expect(opened({}, "plugin-any")).toEqual({ plugins: true });
    expect(opened({ look: false }, "writing")).toEqual({ look: true });
    expect(opened({}, "writing")).toEqual({});
  });
});
