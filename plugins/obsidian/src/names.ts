// File names: a title becomes a name that Windows, macOS and Linux all accept and that Obsidian can link to.

const MAX_NAME_RUNES = 100; // leaves room for " (2)" and ".md" within a path Windows accepts

// A name a Windows program cannot use for a file, whatever its extension.
const RESERVED = new Set(["CON", "PRN", "AUX", "NUL", "CLOCK$"]);

function isReserved(name: string): boolean {
  let base = name;
  const dot = base.indexOf(".");
  if (dot >= 0) base = base.slice(0, dot);
  base = base.replace(/ +$/, "").toUpperCase();
  if (RESERVED.has(base)) return true;
  return base.length === 4 && (base.startsWith("COM") || base.startsWith("LPT")) && base[3] >= "0" && base[3] <= "9";
}

// safeName turns a title into a file name (without the .md): no \ / : * ? " < > |, no # ^ [ ] (they break links), no control characters,
// no dots or spaces at the end, not a reserved name, and not too long.
export function safeName(title: string): string {
  let out = "";
  for (const r of title) {
    if (`\\/:*?"<>|#^[]`.includes(r)) out += "-";
    else if (/[\u0000-\u001f\u007f-\u009f\u00a0 ]/.test(r)) out += " ";
    else out += r;
  }
  let name = out.split(/\s+/).filter((p) => p !== "").join(" ");
  const runes = Array.from(name);
  if (runes.length > MAX_NAME_RUNES) name = runes.slice(0, MAX_NAME_RUNES).join("");
  name = name.replace(/[. ]+$/, "");
  name = name.replace(/^[. ]+/, ""); // a leading dot would hide it
  if (name === "") name = "Untitled";
  if (isReserved(name)) name = "_" + name; // a leading mark: a trailing one would leave "nul.txt_" reserved
  return name;
}

// cleanRel turns a path inside the vault into a clean slash-separated one, or returns null when it leaves the vault.
export function cleanRel(rel: string): string | null {
  const r = rel.replace(/\\/g, "/");
  if (r.includes("\0") || r.startsWith("/")) return null;
  const parts: string[] = [];
  for (const p of r.split("/")) {
    if (p === "" || p === ".") continue;
    if (p === ".." || p.includes(":")) return null;
    parts.push(p);
  }
  return parts.join("/");
}

export const fold = (p: string) => p.toLowerCase();
