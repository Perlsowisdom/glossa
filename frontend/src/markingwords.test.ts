import { describe, expect, it } from "vitest";
import { hlClasses, parseStyle, replaced, styleOf, wordAround } from "./markingwords";

describe("highlight ranges", () => {
  const list = [
    { id: "a", verse_start: 43003016, verse_end: 43003016 },
    { id: "b", verse_start: 43003015, verse_end: 43003017 },
    { id: "c", verse_start: 43003017, verse_end: 43003018 },
    { id: "d" },
  ];
  it("replaces only highlights wholly inside the new one", () => {
    expect(replaced(list, 43003016, 43003017).map((x) => x.id)).toEqual(["a"]);
    expect(replaced(list, 43003015, 43003018).map((x) => x.id)).toEqual(["a", "b", "c"]);
    expect(replaced(list, 43003019, 43003020)).toEqual([]);
  });
});

describe("the word under the pointer", () => {
  const t = "In the beginning was the Word, and God’s word-play.";
  it("finds whole words", () => {
    expect(wordAround(t, 9)).toEqual([7, 16]);
    expect(t.slice(...wordAround(t, 26)!)).toBe("Word");
    expect(t.slice(...wordAround(t, 39)!)).toBe("God’s");
    expect(t.slice(...wordAround(t, 44)!)).toBe("word-play");
  });
});

describe("highlight styles", () => {
  it("reads every stored style, old and new, and writes it back the same", () => {
    for (const st of ["yellow", "orange", "green-underline", "pink-strikethrough", "orange-outline", "purple-underline"]) {
      expect(styleOf(parseStyle(st))).toBe(st);
    }
    expect(parseStyle("underline")).toEqual({ colour: "yellow", look: "underline" });
    expect(parseStyle("orange-strikethrough")).toEqual({ colour: "orange", look: "strikethrough" });
    expect(parseStyle("plaid")).toEqual({ colour: "yellow", look: "solid" });
  });
  it("draws each mark with its own class", () => {
    expect(hlClasses("orange")).toEqual(["hl", "hl-orange"]);
    expect(hlClasses("blue-strikethrough")).toEqual(["hl", "hl-blue", "hl-s"]);
    expect(hlClasses("blue-outline")).toEqual(["hl", "hl-blue", "hl-o"]);
    expect(hlClasses("underline")).toEqual(["hl", "hl-yellow", "hl-u"]);
  });
});
