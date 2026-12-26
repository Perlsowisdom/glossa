// The tools the Reader puts on the left rail (Find, Bibles, Reading settings, Grid presets, More). The rail
// (shell/rail.ts) and the phone's bar (shell/phonebar.ts) register when they are built; the Reader (views/reader.ts) sends the list whenever
// the mode, the selected pane or the settings change. A list sent before they exist is kept and handed over.

import type { RailTool } from "./rail";

export type { RailTool };

const handlers: ((list: RailTool[]) => void)[] = [];
let latest: RailTool[] = [];

export function setRailTools(list: RailTool[]): void {
  latest = list;
  for (const fn of handlers) fn(list);
}

export function onRailTools(fn: (list: RailTool[]) => void): void {
  handlers.push(fn);
  fn(latest);
}
