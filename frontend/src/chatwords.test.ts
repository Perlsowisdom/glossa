import { describe, expect, it } from "vitest";
import { Attachment, InsertTarget, attachKey, chipNote, isAttachableFile, orderTargets } from "./chatwords";

describe("attachable files", () => {
  it("takes text, Markdown, PDF, DOCX and EPUB by their ending, in any case", () => {
    for (const f of ["a.txt", "B.MD", "c.pdf", "d.docx", "e.epub", "C:\\dir\\f.Markdown"]) expect(isAttachableFile(f)).toBe(true);
    for (const f of ["a.png", "b", "c.doc", "pdf"]) expect(isAttachableFile(f)).toBe(false);
  });
});

describe("one chip per thing", () => {
  it("names the same attachment the same way", () => {
    expect(attachKey({ kind: "passage", ref: "Romans 8" })).toBe(attachKey({ kind: "passage", ref: "romans 8" }));
    expect(attachKey({ kind: "book", id: "x" })).not.toBe(attachKey({ kind: "book", id: "x", section: 2 }));
    expect(attachKey({ kind: "note", id: "1" })).not.toBe(attachKey({ kind: "sermon", id: "1" }));
  });
  it("marks a chip whose text is not all sent", () => {
    const a = { id: "1", kind: "book", name: "B", chars: 0, summary: "" } as Attachment;
    expect([chipNote(a), chipNote({ ...a, shortened: true }), chipNote({ ...a, refused: true, shortened: true })]).toEqual(["", "shortened", "not sent"]);
  });
});

describe("where Insert into note offers to put a draft", () => {
  const t = (id: string, title: string, open = false): InsertTarget => ({ kind: "note", id, title, open });
  it("puts the open pages first and lists a saved page once", () => {
    const got = orderTargets([t("b", "Grace", true)], [t("a", "Faith"), t("b", "Grace"), t("c", "Hope")], "");
    expect(got.map((x) => x.id)).toEqual(["b", "a", "c"]);
  });
  it("filters by every typed word, open pages included", () => {
    const got = orderTargets([t("b", "Grace alone", true), t("d", "Sermon", true)], [t("a", "Grace and faith"), t("c", "Hope")], "grace");
    expect(got.map((x) => x.id)).toEqual(["b", "a"]);
  });
});
