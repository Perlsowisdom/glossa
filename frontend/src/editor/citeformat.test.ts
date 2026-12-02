import { describe, expect, it } from "vitest";
import { citeMarkdown, parseCite, type CiteData } from "./citeformat";

describe("citation Markdown", () => {
  const back = "\x5c";
  const cases: CiteData[] = [
    { key: "lib:01HXABC" },
    { key: "lib:01HXABC", label: "page", locator: "12" },
    { key: "lib:01HXABC", label: "page", locator: "12-14" },
    { key: "zotero:ABCD2345", label: "chapter", locator: "3" },
    { key: "zotero:ABCD2345", label: "verse", locator: "5", prefix: "see also", suffix: "for more, and more" },
    { key: "manual:01HX", suppress: true },
    { key: "manual:01HX", suffix: "and later" },
    { key: "bible:kjv", locator: "Rom 8:28-30" },
    { key: "bible:kjv", locator: "Gen 1:1", prefix: "cf." },
    { key: "lib:01HXABC", label: "page", locator: "7", prefix: "[odd] @ words", suffix: `a [bracket] and a back${back}slash` },
  ];
  it("round-trips each citation", () => {
    for (const c of cases) {
      const md = citeMarkdown(c);
      expect(parseCite(md + " after")).toEqual({ cite: c, len: md.length });
    }
  });
  it("is not fooled by links and plain brackets", () => {
    for (const s of ["[text](#passage/Rom.8.28)", "[@nokind:abc]", "[see @lib:ABC](http://x)", "[plain]", "[ @lib:ABC]", "[@lib:]"]) {
      expect(parseCite(s)).toBeNull();
    }
  });
});
