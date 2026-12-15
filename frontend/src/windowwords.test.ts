import { describe, expect, it } from "vitest";
import { inLibraryWindow, openMessage, parseOpen, setWindowMode } from "./windowwords";

describe("the library window's message to the main window", () => {
  it("carries a book tab and the reading mode, and reads back", () => {
    const spec = { kind: "book", itemId: "b1", fileId: "f1", title: "Romans" } as never;
    expect(parseOpen(openMessage(spec, "study"))).toEqual({ spec, mode: "study" });
    expect(parseOpen(openMessage(spec, "read"))?.mode).toBe("read");
    expect(parseOpen(openMessage(spec, "anything"))?.mode).toBe("read");
  });
  it("drops anything that is not a book tab", () => {
    for (const bad of ["", "nope", "null", "[1]", "{}", '{"spec":{"kind":"note"}}', '{"spec":"x"}', 5, null, undefined]) {
      expect(parseOpen(bad)).toBeNull();
    }
  });
  it("knows which window it is", () => {
    expect(inLibraryWindow()).toBe(false);
    setWindowMode("library");
    expect(inLibraryWindow()).toBe(true);
    setWindowMode("");
    expect(inLibraryWindow()).toBe(false);
  });
});
