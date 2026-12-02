import { describe, expect, it } from "vitest";
import { choicesFor } from "./pluginwords";

describe("choicesFor", () => {
  it("uses the words a connection chose for its three choices, and the usual ones for the rest", () => {
    const c = { choices: { glossa: { label: "Keep mine", hint: "Stops updating it." }, theirs: { label: "Use Readwise’s text" } } };
    const got = choicesFor(c, "Readwise");
    expect(got.map((o) => o.choice)).toEqual(["glossa", "theirs", "both"]);
    expect(got.map((o) => o.label)).toEqual(["Keep mine", "Use Readwise’s text", "Keep both"]);
    expect(got[0].hint).toBe("Stops updating it.");
    expect(got[1].hint).toBe("What is here is replaced.");
  });

  it("never rewords the choices for a page that is gone", () => {
    const got = choicesFor({ removed: true, choices: { glossa: { label: "Keep mine" } } }, "Any");
    expect(got.map((o) => o.label)).toEqual(["Send again", "Unlink"]);
  });
});
