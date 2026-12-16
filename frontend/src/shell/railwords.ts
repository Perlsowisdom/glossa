// Words for the rail's overflow button (shell/rail.ts). At phone width the dock has no room for the Reader's tools or for
// Help, so one button holds them: "Tools" with the tools and Help in a menu, or just "Help" where there are no tools.

// shortcut writes an aria-keyshortcuts value the way a person reads it: "Control+F" as "Ctrl+F".
export function shortcut(keys: string | undefined): string {
  if (!keys) return "";
  return keys.split(" ").map((k) => k.replace(/\bControl\b/g, "Ctrl")).join(" or ");
}

// overflowName is what the overflow button says and is called by a screen reader.
export function overflowName(tools: number): { label: string; name: string } {
  return tools > 0 ? { label: "Tools", name: "Tools and help" } : { label: "Help", name: "Help" };
}
