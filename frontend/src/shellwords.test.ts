import { describe, expect, it } from "vitest";
import { normalizeTools } from "./shellwords";

describe("right sidebar tools", () => {
  it("keeps the saved order, drops unknown and repeated tools, adds new ones", () => {
    const t = normalizeTools([{ id: "word", shown: false }, { id: "nope" }, { id: "chat" }, { id: "word" }]);
    expect(t).toEqual([
      { id: "word", shown: false }, { id: "compare", shown: true }, { id: "chat", shown: true }, { id: "related", shown: true },
      { id: "notes", shown: true }, { id: "highlights", shown: true },
    ]);
  });
});

