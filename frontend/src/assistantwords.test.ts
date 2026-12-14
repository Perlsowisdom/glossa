import { describe, expect, it } from "vitest";
import { draftFilesText, draftManifest, linkRefs, pluginFiles, segments, subscriptionView } from "./assistantwords";

describe("segments", () => {
  it("splits drafts from text", () => {
    const s = segments("Here is an outline.\n```draft\n# Hope\n- one\n```\nUse it well.");
    expect(s).toEqual([
      { kind: "text", text: "Here is an outline.\n" },
      { kind: "draft", text: "# Hope\n- one" },
      { kind: "text", text: "\nUse it well." },
    ]);
  });
});

describe("plugin drafts", () => {
  const block = '=== plugin.json ===\n{"id": "a", "name": "A", "kind": "tool"}\n=== README.md ===\nUse it:\n```js\nx();\n```\n';

  it("keeps a README's own fence inside a longer plugin fence, and splits the files", () => {
    const s = segments("Here.\n````plugin\n" + block + "````\nDone.");
    expect(s.map((x) => x.kind)).toEqual(["text", "plugin", "text"]);
    const files = pluginFiles(s[1].text);
    expect(files.map((f) => f.path)).toEqual(["plugin.json", "README.md"]);
    expect(files[1].content).toBe("Use it:\n```js\nx();\n```\n");
    expect(draftManifest(files)).toMatchObject({ id: "a", name: "A", kind: "tool" });
  });

  it("shows a block still being written as open, and a short fence does not end a longer one", () => {
    expect(segments("```plugin\n=== plugin.json ===\n{")).toEqual([{ kind: "plugin", text: "=== plugin.json ===\n{", open: true }]);
    expect(segments("````plugin\n=== a ===\n```\nmore")[0].open).toBe(true);
  });

  it("reads files written with Windows line ends and copies back what it read", () => {
    const files = pluginFiles("=== main.js ===\r\nglossa.register({});\r\n\r\n=== theme.css ===\r\n:root { --bg: #fff; }\r\n");
    expect(files).toEqual([{ path: "main.js", content: "glossa.register({});\n" }, { path: "theme.css", content: ":root { --bg: #fff; }\n" }]);
    expect(pluginFiles(draftFilesText(files))).toEqual(files);
    expect(draftManifest([{ path: "plugin.json", content: "{ not json" }])).toBeNull();
  });
});

describe("linkRefs", () => {
  it("links found references and skips existing links", () => {
    const text = "See Romans 8:28 and [John 3:16](#passage/John.3.16).";
    const out = linkRefs(text, [{ start: 4, end: 15, ref: "Rom.8.28" }, { start: 21, end: 31, ref: "John.3.16" }]);
    expect(out).toBe("See [Romans 8:28](#passage/Rom.8.28) and [John 3:16](#passage/John.3.16).");
  });
});


describe("subscriptionView", () => {
  const base = { id: "claude-code", label: "Claude Code", installed: true, signedIn: false };

  it("says what the subscription is, and that no key is needed", () => {
    expect(subscriptionView("claude-code", null).intro).toBe("Your Claude subscription (Pro or Max), through Claude Code. No key needed.");
    expect(subscriptionView("codex", null).intro).toBe("Your ChatGPT subscription, through Codex. No key needed.");
    expect(subscriptionView("codex", null).state).toBe("unknown");
  });

  it("points a missing tool to its install link", () => {
    const v = subscriptionView("claude-code", { ...base, installed: false });
    expect(v).toMatchObject({ state: "missing", who: "Claude Code isn't installed", action: "install", actionLabel: "Install Claude Code" });
  });

  it("offers Sign in, with a note, when signed out, and waits while the browser is open", () => {
    expect(subscriptionView("claude-code", base)).toMatchObject({ state: "out", action: "sign-in", actionLabel: "Sign in", note: "Opens your browser" });
    expect(subscriptionView("claude-code", base, true).actionLabel).toBe("Waiting for your browser…");
  });

  it("names the account and offers Sign out when signed in", () => {
    const v = subscriptionView("claude-code", { ...base, signedIn: true, account: "a@b.test", plan: "max", method: "claude.ai" });
    expect(v).toMatchObject({ state: "in", who: "Signed in as a@b.test (Max)", action: "sign-out", actionLabel: "Sign out", note: "" });
    expect(subscriptionView("codex", { ...base, id: "codex", signedIn: true, method: "ChatGPT" }).who).toBe("Signed in");
  });

  it("does not call an API key a subscription", () => {
    expect(subscriptionView("codex", { ...base, id: "codex", signedIn: true, method: "API key" }).note).toContain("not a subscription");
  });
});
