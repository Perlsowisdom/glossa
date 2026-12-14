import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
const css = readFileSync(new URL("./style.css", import.meta.url), "utf8");

// T86: Greek Extended letters must be drawn by a font that has them, not split into letter + accent.
describe("Greek reading font", () => {
  const faces = [...css.matchAll(/@font-face\s*\{[^}]*\}/g)].map((m) => m[0]).filter((f) => f.includes('"Glossa Greek"'));

  it("defines Glossa Greek for the Greek ranges only, from system fonts", () => {
    expect(faces.length).toBeGreaterThanOrEqual(1);
    for (const f of faces) {
      expect(f).toMatch(/unicode-range:\s*U\+0370-03FF,\s*U\+1F00-1FFF\s*;/);
      expect(f).toMatch(/src:\s*local\(/);
      expect(f).not.toMatch(/url\(/);
      expect(f).not.toMatch(/U\+05|U\+0590|U\+FB1/); // Hebrew stays as it was
    }
  });

  it("lists it first in --reading, before Georgia", () => {
    const m = css.match(/--reading:\s*([^;]+);/);
    expect(m).not.toBeNull();
    const fonts = m[1].split(",").map((x) => x.trim());
    expect(fonts[0]).toBe('"Glossa Greek"');
    expect(fonts).toContain("Georgia");
  });

  it("covers regular, bold and italic faces", () => {
    expect(faces.some((f) => /font-weight:\s*400/.test(f) && /font-style:\s*normal/.test(f))).toBe(true);
    expect(faces.some((f) => /font-weight:\s*700/.test(f))).toBe(true);
    expect(faces.some((f) => /font-style:\s*italic/.test(f))).toBe(true);
  });
});
