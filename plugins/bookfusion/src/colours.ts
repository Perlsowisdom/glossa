// BookFusion keeps a highlight's colour as a hex colour and lets each app use its own palette, so a colour is matched to the nearest of
// Glossa's six by hue (the angle on the colour wheel). A grey or a very dark colour has no hue and becomes yellow. The hex Glossa sends
// for each of its colours is chosen so that it comes back as the same colour.

export type Colour = "yellow" | "orange" | "pink" | "green" | "blue" | "purple";

const PALETTE: Record<Colour, { hue: number; hex: string }> = {
  yellow: { hue: 55, hex: "#FFFF33" },
  orange: { hue: 30, hex: "#FF9933" },
  green: { hue: 120, hex: "#33FF66" },
  blue: { hue: 210, hex: "#3399FF" },
  purple: { hue: 270, hex: "#9966FF" },
  pink: { hue: 340, hex: "#FF6699" },
};

export const COLOURS = Object.keys(PALETTE) as Colour[];

export function hueOf(hex: string): number | null {
  const m = /^#?([0-9a-f]{6})$/i.exec(String(hex || "").trim()) || /^#?([0-9a-f])([0-9a-f])([0-9a-f])$/i.exec(String(hex || "").trim());
  if (!m) return null;
  const h = m.length === 2 ? m[1] : m[1] + m[1] + m[2] + m[2] + m[3] + m[3];
  const v = parseInt(h, 16);
  const r = ((v >> 16) & 255) / 255, g = ((v >> 8) & 255) / 255, b = (v & 255) / 255;
  const max = Math.max(r, g, b), min = Math.min(r, g, b), d = max - min;
  if (max < 0.2 || d / max < 0.15) return null;
  let hue: number;
  if (max === r) hue = ((g - b) / d) % 6;
  else if (max === g) hue = (b - r) / d + 2;
  else hue = (r - g) / d + 4;
  hue *= 60;
  return hue < 0 ? hue + 360 : hue;
}

export function colourOf(hex: unknown): Colour {
  const hue = hueOf(String(hex || ""));
  if (hue === null) return "yellow";
  let best: Colour = "yellow", bd = Infinity;
  for (const c of COLOURS) {
    const d = Math.abs(PALETTE[c].hue - hue);
    const dist = Math.min(d, 360 - d);
    if (dist < bd) { best = c; bd = dist; }
  }
  return best;
}

export const hexOf = (colour: string): string => (PALETTE[colour as Colour] || PALETTE.yellow).hex;
