import { describe, expect, it } from "vitest";
import { browseOrder, filterBy, matches, splitInstalled } from "./pluginlist";

const p = (name: string, kind: "connection" | "tool" | "sync" | "theme" = "tool", extra: object = {}) => ({ name, kind, description: "", author: "", built_in: false, update: false, ...extra });

describe("the plugin list", () => {
  it("keeps what matches every word typed, in any case and in any field", () => {
    expect(matches(p("Word count", "tool", { description: "Counts words in notes" }), "COUNT notes")).toBe(true);
    expect(matches(p("Word count"), "count sermons")).toBe(false);
    expect(matches(p("Quiet", "theme"), "theme")).toBe(true);
    expect(filterBy([p("A"), p("B")], "  ")).toHaveLength(2);
  });

  it("puts the plugins that come with Glossa in their own group", () => {
    const s = splitInstalled([p("Any", "connection", { built_in: true }), p("Mine")]);
    expect(s.own.map((x) => x.name)).toEqual(["Mine"]);
    expect(s.included.map((x) => x.name)).toEqual(["Any"]);
  });

  it("filters Browse by kind and lists updates first, then by name", () => {
    const items = [p("Zeta"), p("alpha"), p("Mid", "theme"), p("Beta", "tool", { update: true })];
    expect(browseOrder(items, "", "all").map((x) => x.name)).toEqual(["Beta", "alpha", "Mid", "Zeta"]);
    expect(browseOrder(items, "", "theme").map((x) => x.name)).toEqual(["Mid"]);
    expect(browseOrder(items, "et", "all").map((x) => x.name)).toEqual(["Beta", "Zeta"]);
  });
});
