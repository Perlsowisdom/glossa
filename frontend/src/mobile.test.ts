import { describe, expect, it } from "vitest";
import { mobileBridge } from "./mobile";

describe("the phone bridge", () => {
  it("gives each answer to the call that asked, in any order", async () => {
    const sent: number[] = [];
    const b = mobileBridge({ call: (n) => sent.push(n), openURL: () => {} });
    const first = b.App.Run("a", "{}");
    const second = b.App.Run("b", "{}");
    b.done(sent[1], false, "not_found: no b");
    b.done(sent[0], true, "1");
    await expect(first).resolves.toBe("1");
    await expect(second).rejects.toBe("not_found: no b");
  });
});
