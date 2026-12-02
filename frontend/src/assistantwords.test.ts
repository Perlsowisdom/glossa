import { describe, expect, it } from "vitest";
import { linkRefs, segments } from "./assistantwords";

describe("segments", () => {
  it("splits drafts from text", () => {
    const s = segments("Here is an outline.\n```draft\n# Hope\n- one\n```\nUse it well.");
    expect(s).toEqual([
      { kind: "text", text: "Here is an outline.\n" },
      { kind: "draft", text: "# Hope\n- one" },
      { kind: "text", text: "\nUse it well." },
    ]);
  });
});

describe("linkRefs", () => {
  it("links found references and skips existing links", () => {
    const text = "See Romans 8:28 and [John 3:16](#passage/John.3.16).";
    const out = linkRefs(text, [{ start: 4, end: 15, ref: "Rom.8.28" }, { start: 21, end: 31, ref: "John.3.16" }]);
    expect(out).toBe("See [Romans 8:28](#passage/Rom.8.28) and [John 3:16](#passage/John.3.16).");
  });
});

