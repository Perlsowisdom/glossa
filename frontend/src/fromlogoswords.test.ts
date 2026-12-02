import { describe, expect, it } from "vitest";
import { LogosBook, bulkLine, bulkPlan } from "./fromlogoswords";

const book = (o: Partial<LogosBook> = {}): LogosBook => ({
  resource_id: "LLS:KJV", title: "King James Version", type: "text.monograph.bible", type_label: "Bible", public_domain: true, link: "logosres:LLS:KJV", ...o,
});

describe("sources", () => {
  const fc = (source: string, o = {}) => ({ source, item: "i", name: "Name", kind: "book", confidence: "certain" as const, installed: false, ...o });
  it("plans a bulk download of certain copies that are not in Glossa yet", () => {
    const b = (state: string, free: ReturnType<typeof fc>) => book({ state: state as "free", free });
    const plan = bulkPlan([b("free", fc("ccel")), b("free", fc("gutenberg", { confidence: "likely" })), b("already", fc("ccel", { installed: true })), b("free", fc("crosswire", { size: 2097152 }))]);
    expect(plan.length).toBe(2);
    expect(bulkLine(plan, 1)).toBe("2 books: 1 from CCEL, 1 from Bible modules; at least 2.0 MB (1 size is not known until the download). 1 possible match is left out: check those one at a time.");
    expect(bulkLine([plan[0]], 0)).toBe("1 book: 1 from CCEL; the sizes are not known until each download.");
  });
});
