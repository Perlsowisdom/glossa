// The tools the Reader puts on the left rail (Find, Bibles, Reading settings, Grid presets, More). The rail
// (shell/rail.ts) registers the handler when it is built; the Reader (views/reader.ts) sends the list whenever
// the mode, the selected pane or the settings change. A list sent before the rail exists is kept and handed over.

import type { RailTool } from "./rail";

export type { RailTool };

let handler: ((list: RailTool[]) => void) | null = null;
let latest: RailTool[] = [];

export function setRailTools(list: RailTool[]): void {
  latest = list;
  handler?.(list);
}

export function onRailTools(fn: (list: RailTool[]) => void): void {
  handler = fn;
  fn(latest);
}
