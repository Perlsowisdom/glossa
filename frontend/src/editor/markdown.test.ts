import { describe, expect, it } from "vitest";
import { type Block, parseMarkdown, parsePasted, splitBlocks, joinBlocks, toMarkdown } from "./markdown";

const round = (md: string) => toMarkdown(parseMarkdown(md));

describe("blocks follow the canonical blank-line rules", () => {
  const cases: [string, string[]][] = [
    ["", []],
    ["a", ["a"]],
    ["a\n\nb", ["a", "b"]],
    ["a\nb", ["a\nb"]],
    ["a\n\n\nb", ["a", "", "b"]],
    ["a\n\n\n\nb", ["a", "", "", "b"]],
    ["\na", ["", "a"]],
    ["\n\na", ["", "", "a"]],
    ["a\n", ["a", ""]],
    ["\n", ["", ""]],
    ["\n\n", ["", "", ""]],
  ];
  it("splits and joins every case", () => {
    for (const [md, blocks] of cases) {
      expect(splitBlocks(md)).toEqual(blocks);
      expect(joinBlocks(blocks)).toBe(md);
    }
  });
});

describe("round trip", () => {
  const same = [
    "",
    "Plain text.",
    "Two paragraphs.\n\nSecond one.",
    "Line one\nline two in the same paragraph",
    "One\n\n\nafter an empty paragraph",
    "One\n\n\n\n\ntwo empty paragraphs",
    "\nstarts with an empty paragraph",
    "ends with one\n",
    "# Title\n\n## Sub\n\nText",
    "- a\n- b\n- c",
    "1. a\n2. b\n3. c",
    "> quoted\n> more",
    "Some **bold**, *italic*, `code` and [a link](https://example.com/x).",
    "***both*** and **bold with *italic* inside**",
    "[**bold link**](u)",
    "Verse: John 3:16 (ESV) – “love”",
    // Hand-written text the editor does not recognise stays exactly as it is.
    "* star list\n* second",
    "1. one\n3. three",
    "#nospace",
    "2 * 3 * 4",
    "snake_case_name and __dunder__",
    "- item\ncontinued",
    "```\ncode\n```",
    "<b>html</b>",
    "Trailing space ",
  ];
  it("gives back every text unchanged", () => {
    for (const md of same) expect(round(md)).toBe(md);
  });

});

describe("reading", () => {
  it("finds formatting", () => {
    const [b] = parseMarkdown("a **b** *c*");
    expect(b).toEqual({ type: "paragraph", spans: [
      { text: "a " }, { text: "b", bold: true }, { text: " " }, { text: "c", italic: true }] });
  });
});

describe("underline, dividers and verse quotations", () => {
  it("reads a credit line as a verse quotation", () => {
    const [b] = parseMarkdown("> **28** text\n> — [Rom 8:28](#passage/Rom.8.28) (KJV)");
    expect(b).toEqual({ type: "versequote", lines: ["**28** text", "— [Rom 8:28](#passage/Rom.8.28) (KJV)"] });
  });
  it("reads underline", () => {
    expect(parseMarkdown("<u>a</u>")[0]).toEqual({ type: "paragraph", spans: [{ text: "a", underline: true }] });
    expect(round("<u>unclosed")).toBe("<u>unclosed");
  });
});

describe("pasted Markdown", () => {
  it("leaves underscores inside words alone", () => {
    expect(parsePasted("snake_case_name")).toEqual([{ type: "paragraph", spans: [{ text: "snake_case_name" }] }]);
  });
});

describe("tables", () => {
  const md = "| Name | Ref |\n| --- | --- |\n| **Grace** | [Romans 8:28](#passage/Rom.8.28) |\n| a \\| b | line<br>two |";
  it("reads a GitHub-style table with formats, chips, pipes and line breaks", () => {
    const [b] = parseMarkdown(md);
    expect(b.type).toBe("table");
    if (b.type !== "table") return;
    expect(b.header).toBe(true);
    expect(b.rows).toHaveLength(3);
    expect(b.rows[1][0]).toEqual([{ text: "Grace", bold: true }]);
    expect(b.rows[1][1]).toEqual([{ text: "Romans 8:28", link: "#passage/Rom.8.28" }]);
    expect(b.rows[2][0]).toEqual([{ text: "a | b" }]);
    expect(b.rows[2][1]).toEqual([{ text: "line" }, { text: "", br: true }, { text: "two" }]);
  });
  it("leaves things that only look like tables as text", () => {
    for (const s of ["| a | b |", "| a | b |\n| - | - |", "| a | b |\n| --- | --- |\n| c |", "a | b\n--- | ---"]) {
      expect(parseMarkdown(s)[0].type).toBe("paragraph");
      expect(toMarkdown(parseMarkdown(s))).toBe(s);
    }
  });
});

describe("citations and the bibliography", () => {
  const md = "Grace is plain [@lib:01HXABC, p. 12]. Also **bold [see @zotero:ABCD2345, ch. 3, for more]** and a [link](#passage/Rom.8.28).\n\n"
    + "- a list item [-@manual:01HX]\n- [@bible:kjv, John 3:16]\n\n<!-- bibliography -->";
  it("round-trips exactly, and reads the marker as a block", () => {
    expect(round(md)).toBe(md);
    expect(parseMarkdown(md).map((b) => b.type)).toEqual(["paragraph", "list", "bibliography"]);
  });
  it("round-trips a citation with every part, and escapes brackets in the words", () => {
    const back = "\x5c";
    const s = `[see also @zotero:ABCD2345, v. 5, for ${back}[more${back}], and ${back}${back} more]`;
    const [p] = parseMarkdown(s);
    const c = (p as { spans: { cite?: { suffix?: string; prefix?: string; label?: string } }[] }).spans[0].cite!;
    expect(c).toMatchObject({ prefix: "see also", label: "verse", suffix: `for [more], and ${back} more` });
    expect(round(s)).toBe(s);
  });
});

describe("list items with a heading format", () => {
  const md = "1. ## First point\n2. plain item\n3. ### A **bold** word\n\n- ## Bullet heading\n- [x] # Done heading";
  it("keep their heading level and round-trip exactly", () => {
    const [num, bullets] = parseMarkdown(md) as Extract<Block, { type: "list" }>[];
    expect(num.levels).toEqual([2, 0, 3]);
    expect(num.items[0]).toEqual([{ text: "First point" }]);
    expect(bullets.type).toBe("list");
    expect(round(md)).toBe(md);
  });
  it("leave lists without a heading item as they were (no levels)", () => {
    const [l] = parseMarkdown("- a\n- b") as Extract<Block, { type: "list" }>[];
    expect(l.levels).toBeUndefined();
  });
  it("write an empty heading item without marks, which would read back as text", () => {
    const out = toMarkdown([{ type: "list", ordered: false, items: [[{ text: "x" }], []], levels: [2, 2] }]);
    expect(out).toBe("- ## x\n- ");
  });
});
