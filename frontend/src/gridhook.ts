// The hook for the study grid's presets (T34b).
//
// The grid presets button appears in Study mode: on the rail when "Grid presets on the rail" is on
// (the default), otherwise in the Reader's top bar. Both call openGridPresets with the button that
// was pressed. Until the grid exists, the default handler shows a short popover saying so.
//
// T34b replaces it once, at start-up:
//
//   import { setGridPresets } from "./gridhook";
//   setGridPresets((anchor) => openPopover(anchor, presetPicker(), { label: "Grid presets", side: "right" }));
//
// The same request is also sent as a "glossa:grid-presets" event on window, with the anchor as its
// detail, for code that would rather listen than replace the handler.

import type { Tab, TabKind } from "./document/grid";
import { h } from "./dom";
import { togglePopover } from "./popover";

export type GridPresetsHandler = (anchor: HTMLElement) => void;

const placeholder: GridPresetsHandler = (anchor) => {
  togglePopover(anchor, () => h("div", { class: "pop-body" },
    h("h2", { class: "pop-title" }, "Grid presets"),
    h("p", { class: "hint" }, "Study mode will soon show up to nine resources side by side. Preset grids will be chosen here.")),
  { label: "Grid presets", side: anchor.closest(".rail") ? "right" : "below" });
};

let handler: GridPresetsHandler = placeholder;

export function setGridPresets(fn: GridPresetsHandler): void {
  handler = fn;
}

// The selected pane's view, for the sidebar tools that follow it (the Highlights tool). The grid
// sends "glossa:pane-changed" on document when the selected pane or its tab changes.
let selected: () => { markScope?(): unknown } | null = () => null;

export function setSelectedView(fn: () => { markScope?(): unknown } | null): void {
  selected = fn;
}

export function selectedMarkScope(): unknown {
  return selected()?.markScope?.() ?? null;
}

// The selected pane's current tab and the passage the pane is at, for the sidebar's Notes tool, which lists the notes
// related to what that pane shows.
let selectedTabFn: () => { tab: Tab; ref: string } | null = () => null;

export function setSelectedTab(fn: () => { tab: Tab; ref: string } | null): void {
  selectedTabFn = fn;
}

export function selectedTab(): { tab: Tab; ref: string } | null {
  return selectedTabFn();
}

export function openGridPresets(anchor: HTMLElement): void {
  window.dispatchEvent(new CustomEvent("glossa:grid-presets", { detail: anchor }));
  handler(anchor);
}

// The open tabs, for the phone's Tabs sheet (shell/phonebar.ts), which stands in for the tab strips a phone has no room for.
// "glossa:pane-changed" says when they may have changed.
export interface TabList {
  tabs(): { id: string; kind: TabKind; label: string; current: boolean }[];
  select(id: string): void;
  close(id: string): void;
  add(): void;
  canReopen(): boolean;
  reopen(): void;
}

let tabs: TabList | null = null;

export function setTabList(t: TabList): void {
  tabs = t;
}

// tabList is null until the Reader has been made.
export function tabList(): TabList | null {
  return tabs;
}
