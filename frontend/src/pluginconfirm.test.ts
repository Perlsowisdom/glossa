import { describe, expect, it } from "vitest";
import { fileConfirmText, listHosts } from "./pluginconfirm";

describe("the confirmation before a personal copy is sent", () => {
  const q = { id: 1, book: "Lectures on Romans", plugin: "Google Drive", hosts: ["www.googleapis.com", "oauth2.googleapis.com"] };

  it("names the book, the plugin and the hosts, and says what Glossa cannot check", () => {
    const t = fileConfirmText(q);
    const all = [t.title, ...t.lines].join("\n");
    expect(all).toContain("Lectures on Romans");
    expect(all).toContain("Google Drive");
    expect(all).toContain("www.googleapis.com and oauth2.googleapis.com");
    expect(all).toContain("This is your personal copy. Send it only to your own account. Glossa can’t check where it ends up.");
  });

  it("has the three buttons, worded as the brief says", () => {
    const t = fileConfirmText(q);
    expect(t.once).toBe("Send this time");
    expect(t.always).toBe("Always for this book with Google Drive");
    expect(t.no).toBe("Don’t send");
  });

  it("lists hosts plainly", () => {
    expect(listHosts([])).toBe("no online service it declared");
    expect(listHosts(["a.com"])).toBe("a.com");
    expect(listHosts(["a.com", "b.com", "c.com"])).toBe("a.com, b.com and c.com");
  });
});
