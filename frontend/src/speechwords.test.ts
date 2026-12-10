import { describe, expect, it } from "vitest";
import {
  NO_ENGINE, Unit, chooseVoice, chunks, cleanSpoken, continueAfter, firstVisibleIndex, groupVoices, localVoices, normalizeSpeech, pauseAfter,
  resumeOffset, startPlan, step, stripHeadingNumber, unitText,
} from "./speechwords";

describe("what is read", () => {
  it("leaves out verse numbers and footnote markers, keeps the words", () => {
    const t = unitText([{ text: "16", skip: true }, { text: " For God so " }, { text: "loved", }, { text: " the world" }, { text: "a", skip: true }, { text: ", that he gave." }]);
    expect(t).toBe("For God so loved the world, that he gave.");
  });
  it("does not run words together where something was skipped", () => {
    expect(unitText([{ text: "in the beginning" }, { text: "1", skip: true }, { text: "God created" }])).toBe("in the beginning God created");
  });
  it("joins pieces that touch without adding spaces inside a word", () => {
    expect(unitText([{ text: "the Lord" }, { text: "'s house" }])).toBe("the Lord's house");
  });
  it("removes marks left in the text: [1], superscripts, daggers, a lone asterisk", () => {
    expect(cleanSpoken("In the beginning[1] God² created † the heavens * and the earth.")).toBe("In the beginning God created the heavens and the earth.");
    expect(cleanSpoken("  a   b\n\nc , d ")).toBe("a b c, d");
  });
  it("drops a heading's own numbering but not a book's number", () => {
    expect(stripHeadingNumber("3. The Call")).toBe("The Call");
    expect(stripHeadingNumber("2.1 Background")).toBe("Background");
    expect(stripHeadingNumber("IV. Grace")).toBe("Grace");
    expect(stripHeadingNumber("§ 12 Of Faith")).toBe("Of Faith");
    expect(stripHeadingNumber("1 Corinthians 13")).toBe("1 Corinthians 13");
    expect(stripHeadingNumber("2.")).toBe("2.");
  });
  it("gives a heading a short pause and nothing else", () => {
    expect(pauseAfter("heading")).toBeGreaterThan(0);
    expect(pauseAfter("verse")).toBe(0);
    expect(pauseAfter("para")).toBe(0);
  });
});

describe("verse and paragraph boundaries", () => {
  it("keeps whole sentences together in one utterance when they fit", () => {
    expect(chunks("One. Two! Three?", 220)).toEqual(["One. Two! Three?"]);
  });
  it("cuts a long paragraph between sentences, never inside one that fits", () => {
    const s = "The first sentence is here. The second sentence is here. The third sentence is here.";
    const out = chunks(s, 40);
    expect(out).toEqual(["The first sentence is here.", "The second sentence is here.", "The third sentence is here."]);
    expect(out.join(" ")).toBe(s);
  });
  it("cuts one very long sentence at commas, then spaces", () => {
    const s = "alpha beta gamma, delta epsilon zeta, eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau";
    const out = chunks(s, 40);
    expect(out.length).toBeGreaterThan(2);
    for (const c of out) expect(c.length).toBeLessThanOrEqual(40);
    expect(out.join(" ")).toBe(s);
  });
  it("gives nothing for empty text", () => {
    expect(chunks("  ")).toEqual([]);
  });
  it("steps by a unit and says when it goes past either end", () => {
    expect(step(1, 1, 3)).toEqual({ index: 2, past: 0 });
    expect(step(2, 1, 3)).toEqual({ index: 2, past: 1 });
    expect(step(0, -1, 3)).toEqual({ index: 0, past: -1 });
  });
  it("carries on after the last verse read when the whole chapter is then shown, and from the top of a new chapter", () => {
    const whole: Unit[] = [3, 4, 5, 6].map((k) => ({ key: k, kind: "verse", text: `v${k}` }));
    expect(continueAfter(whole, 4)).toBe(2);
    const next: Unit[] = [{ key: 21, kind: "heading", text: "John 4" }, { key: 22, kind: "verse", text: "x" }].map((u, i) => ({ ...u, key: 1000 + i }) as Unit);
    expect(continueAfter(next, 6)).toBe(0);
    const withHeading: Unit[] = [{ kind: "heading", text: "Psalms 118" }, { key: 118001, kind: "verse", text: "a" }, { key: 118002, kind: "verse", text: "b" }];
    expect(continueAfter(withHeading, 117002)).toBe(0); // the heading is read before the first verse
    expect(continueAfter([{ kind: "heading", text: "H" }, ...whole], 4)).toBe(3); // the chapter shown whole: no step back over the verses
    expect(continueAfter(whole, 6)).toBe(-1); // nothing new after the last verse: the end
    expect(continueAfter([{ kind: "para", text: "a" }], undefined)).toBe(0);
  });
  it("finds the first unit on screen", () => {
    const boxes = [{ top: -300, bottom: -100 }, { top: -90, bottom: -1 }, { top: 10, bottom: 80 }, { top: 90, bottom: 160 }];
    expect(firstVisibleIndex(boxes, 0, 200)).toBe(2);
    expect(firstVisibleIndex([], 0, 200)).toBe(0);
  });
});

describe("resuming from a selection", () => {
  const units: Unit[] = [
    { key: 1, kind: "verse", text: "In the beginning God created the heavens and the earth." },
    { key: 2, kind: "verse", text: "The earth was without form and void, and darkness was over the face of the deep." },
  ];
  it("starts at the word the selection starts with, in the unit it is in", () => {
    const p = startPlan(units, { index: 1, text: "was without form and void" }, 0);
    expect(p.index).toBe(1);
    expect(units[1].text.slice(p.offset)).toMatch(/^was without form/);
  });
  it("starts at the beginning of a word when the selection starts inside it", () => {
    const p = startPlan(units, { index: 0, text: "eginning God" }, 3);
    expect(units[0].text.slice(p.offset)).toMatch(/^beginning God/);
  });
  it("starts at the unit's start when the selection is not found in it (it began before it)", () => {
    expect(resumeOffset(units[1].text, "something else entirely")).toBe(0);
    expect(startPlan(units, { index: 1, text: "" }, 0)).toEqual({ index: 1, offset: 0 });
  });
  it("starts at the first unit on screen with no selection, and says nothing to read for no units", () => {
    expect(startPlan(units, null, 1)).toEqual({ index: 1, offset: 0 });
    expect(startPlan(units, null, 9)).toEqual({ index: 1, offset: 0 });
    expect(startPlan([], null, 0).index).toBe(-1);
  });
});

describe("voices and settings", () => {
  const v = (name: string, lang: string, local = true, def = false) => ({ name, lang, voiceURI: name, localService: local, default: def });
  const list = [
    v("Microsoft David", "en-US", true, true), v("Microsoft Zira", "en-US"), v("Microsoft Katja", "de-DE"), v("Microsoft Helena", "es-ES"),
    v("Microsoft Aria Online (Natural)", "en-US", false), v("Greek Online", "el-GR", false),
  ];
  it("never offers a voice made online", () => {
    expect(localVoices(list).map((x) => x.name)).not.toContain("Microsoft Aria Online (Natural)");
    expect(groupVoices(list, "en-US").some((g) => g.lang === "el")).toBe(false);
  });
  it("groups by language with the preferred one first, then A to Z", () => {
    const g = groupVoices(list, "de-DE", (c) => ({ en: "English", de: "German", es: "Spanish" })[c] ?? c);
    expect(g.map((x) => x.label)).toEqual(["German", "English", "Spanish"]);
    expect(g[1].voices.map((x) => x.name)).toEqual(["Microsoft David", "Microsoft Zira"]);
  });
  it("prefers the saved voice, then the book's language, then the app's, then the default", () => {
    expect(chooseVoice(list, "Microsoft Zira", "de", "en-US")?.name).toBe("Microsoft Zira");
    expect(chooseVoice(list, "", "de", "en-US")?.name).toBe("Microsoft Katja");
    expect(chooseVoice(list, "", "es_ES", "en-US")?.name).toBe("Microsoft Helena");
    expect(chooseVoice(list, "", "grc", "es")?.name).toBe("Microsoft Helena");
    expect(chooseVoice(list, "", "", "fr")?.name).toBe("Microsoft David");
    expect(chooseVoice(list, "Gone", "", "")?.name).toBe("Microsoft David");
    expect(chooseVoice([v("Online", "en-US", false)], "", "en", "en")).toBeNull();
    expect(chooseVoice(list, "Microsoft Aria Online (Natural)", "", "")?.name).toBe("Microsoft David");
  });
  it("tidies saved settings: a known speed, a text voice", () => {
    expect(normalizeSpeech(null)).toEqual({ voice: "", rate: 1 });
    expect(normalizeSpeech({ voice: "x", rate: 1.3 })).toEqual({ voice: "x", rate: 1.25 });
    expect(normalizeSpeech({ voice: 4, rate: "fast" })).toEqual({ voice: "", rate: 1 });
    expect(normalizeSpeech({ rate: 99 }).rate).toBe(2);
  });
  it("says in words that there is no engine", () => {
    expect(NO_ENGINE).toMatch(/needs a speech engine/);
  });
});
