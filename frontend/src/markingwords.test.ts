import { describe, expect, it } from "vitest";
import { replaced, wordAround } from "./markingwords";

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
