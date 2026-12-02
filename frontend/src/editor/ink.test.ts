import { describe, expect, it } from "vitest";
import { hits, parseInk, serializeInk } from "./ink";
import { parseMarkdown, toMarkdown } from "./markdown";

describe("ink blocks", () => {
  const doc = { h: 300, s: [{ t: "pen" as const, c: "blue" as const, w: 2 as const, p: [[1.5, 2, 0], [3.25, 4.75, 0.612]] }] };
  const md = serializeInk(doc);
  it("round trips through the Markdown reader and writer", () => {
    const blocks = parseMarkdown(`Before\n\n${md}\n\nAfter`);
    expect(blocks.map((b) => b.type)).toEqual(["paragraph", "ink", "paragraph"]);
    const once = toMarkdown(blocks);
    expect(once).toBe(`Before\n\n${md}\n\nAfter`);
    expect(toMarkdown(parseMarkdown(once))).toBe(once);
  });
  it("leaves damaged ink as plain text", () => {
    expect(parseMarkdown("```ink\n{nope\n```")[0].type).toBe("paragraph");
    expect(parseMarkdown('```ink\n{"v":3,"h":300,"s":[]}\n```')[0].type).toBe("paragraph");
    expect(parseMarkdown('```ink\n{"v":2,"h":300,"s":[{"t":"x"}]}\n```')[0].type).toBe("paragraph");
  });
  it("still reads the first format: one decimal, pressure 0 to 100", () => {
    const old = '```ink\n{"v":1,"h":300,"s":[{"t":"pen","c":"ink","w":2,"p":[[1.5,2,0],[3.3,4.8,61]]}]}\n```';
    const back = parseInk(old.split("\n"))!;
    expect(back.s[0].p).toEqual([[1.5, 2, 0], [3.3, 4.8, 0.61]]);
    expect(serializeInk(back)).toContain('"v":2');
    expect(parseMarkdown(old)[0].type).toBe("ink");
  });
  it("hit-tests whole strokes", () => {
    expect(hits(doc.s[0], 2, 3, 2)).toBe(true);
    expect(hits(doc.s[0], 200, 200, 2)).toBe(false);
  });
});
