// A picture in a note or sermon is one Markdown line of its own (ADR 0021): an image whose address names the picture by the
// SHA-256 of its bytes, with the width it was dragged to after "?w=":
//
//   ![A caption](picture:5f2c...e1?w=480)
//
// "]" and "\" in the caption are written with a "\" before them. internal/picture/refs.go reads and writes the same line.

export interface PictureRef {
  id: string;
  caption: string;
  width: number; // pixels; 0 is the picture's own size
}

export const MIN_WIDTH = 60;
export const MAX_WIDTH = 4000;

const LINE = /^!\[((?:[^\]\\\n]|\\.)*)\]\(picture:([0-9a-f]{64})(?:\?w=(\d{1,4}))?\)$/;

export function parsePictureLine(s: string): PictureRef | null {
  const m = LINE.exec(s);
  if (!m) return null;
  return { id: m[2], caption: m[1].replace(/\\(.)/g, "$1"), width: m[3] ? Number(m[3]) : 0 };
}

export function writePictureLine(p: PictureRef): string {
  const caption = p.caption.replace(/\s+/g, " ").trim().replace(/\\/g, "\\\\").replace(/\]/g, "\\]");
  const w = Math.round(p.width);
  return `![${caption}](picture:${p.id}${w > 0 ? `?w=${Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, w))}` : ""})`;
}

// What a picture is to anyone who cannot see it, as the assistant, MCP and plugins are told.
export function placeholder(caption: string): string {
  return caption ? `[picture: ${caption}]` : "[picture]";
}

// What the editor needs from the app to keep and show pictures. Without it the editor offers no picture control.
export interface PictureHost {
  // Choose a file with the system's picker and keep it; the id of the picture, or null when cancelled.
  pick(): Promise<string | null>;
  // Keep a picture from the clipboard or a dragged file; the id.
  add(file: File): Promise<string>;
  // The picture to draw: a URL for the image once this device has it, or null while it is on its way from another device.
  load(id: string): Promise<{ url: string | null; width: number; height: number } | null>;
}
