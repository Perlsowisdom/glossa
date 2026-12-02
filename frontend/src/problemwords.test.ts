import { describe, expect, it } from "vitest";
import { HEAD_NOTE, setNote } from "./problemwords";

const report = `${HEAD_NOTE}\n\n\n\n## Glossa\n\n- Version: 1\n\n## Recent log\n\nline\n`;

describe("setNote", () => {
  it("replaces an earlier note", () => {
    const once = setNote(report, "first");
    expect(setNote(once, "second")).toBe(setNote(report, "second"));
  });
});

