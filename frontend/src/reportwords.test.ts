import { describe, expect, it } from "vitest";
import { routeOf } from "./reportwords";

describe("routes", () => {
  it("reads passage, word, topic and report addresses", () => {
    expect(routeOf("#passage/Rom.8.28-Rom.8.30")).toEqual({ to: "passage", ref: "Rom.8.28-Rom.8.30" });
    expect(routeOf("word/G25")).toEqual({ to: "report", kind: "word", query: "G25" });
    expect(routeOf("#topic/grace%20of%20god")).toEqual({ to: "report", kind: "topic", query: "grace of god" });
    expect(routeOf("#report/passage/Rom.8.28")).toEqual({ to: "report", kind: "passage", query: "Rom.8.28" });
  });
});

