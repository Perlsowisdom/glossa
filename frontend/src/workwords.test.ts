import { describe, expect, it } from "vitest";
import { FolderRow, canNestUnder, sortSermons } from "./workwords";

const f = (id: string, name: string, sort: number, parent_id?: string, notes = 0, documents = 0): FolderRow =>
  ({ id, name, sort, parent_id, notes, documents });

const rows = [f("b", "Romans", 1, undefined, 2), f("a", "Advent", 0, undefined, 1, 1), f("c", "Week 2", 1, "a", 3), f("d", "Week 1", 0, "a", 0, 2),
  f("e", "Lost", 0, "zz", 1), f("g", "Deep", 0, "c")];

describe("the folder tree", () => {
  it("only nests under a top folder, and not a folder that holds folders", () => {
    expect(canNestUnder(rows, "b", "a")).toBe(true);
    expect(canNestUnder(rows, "a", "b")).toBe(false);
    expect(canNestUnder(rows, "b", "c")).toBe(false);
    expect(canNestUnder(rows, "b", "b")).toBe(false);
  });
});

describe("sorting sermons", () => {
  const s = [
    { id: "1", title: "Grace", passage: { display: "Eph 2", start: 49002001 }, preached_on: "2026-03-01", theme: "grace", updated_at: 1 },
    { id: "2", title: "advent hope", passage: { display: "Isa 9", start: 23009001 }, preached_on: "2025-12-01", updated_at: 2 },
    { id: "3", title: "Draft", updated_at: 3 },
  ];
  it("sorts by each column with blanks last", () => {
    expect(sortSermons(s, "title", "asc").map((x) => x.id)).toEqual(["2", "3", "1"]);
    expect(sortSermons(s, "passage", "asc").map((x) => x.id)).toEqual(["2", "1", "3"]);
    expect(sortSermons(s, "passage", "desc").map((x) => x.id)).toEqual(["1", "2", "3"]);
    expect(sortSermons(s, "preached", "desc").map((x) => x.id)).toEqual(["1", "2", "3"]);
    expect(sortSermons(s, "theme", "asc").map((x) => x.id)).toEqual(["1", "3", "2"]);
  });
});

