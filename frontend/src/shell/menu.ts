// The Menu button's menu (top of the left rail): Window (Dock to side, Keep on top), View (the rail), Document (Print or
// save, Passage report), then Settings, Commands and Help. Each entry calls what the app already has; main.ts passes
// those in. Arrow keys move, Esc closes and the focus goes back to the button (popover.ts).

import { button, h } from "../dom";
import { icon } from "../icons";
import { openPopover } from "../popover";
import { prefs, setPrefs } from "../state";
import { DockSide, sideLabel } from "./dockwords";

export interface MenuHooks {
  // Dock to side is offered only where the window can be docked (the desktop app's main window).
  dock?(side: DockSide): void;
  onTop?: { get(): boolean; set(on: boolean): void };
  // Full screen (F11); offered in the desktop app. blocked says why it cannot be used now (while docked).
  fullScreen?: { get(): boolean; set(on: boolean): void; blocked?: string };
  print(): void;
  // The Passage report is for the passage the Reader shows; null when there is none.
  report(): (() => void) | null;
  settings(): void;
  commands(): void;
  help(): void;
}

function entry(label: string, run: () => void, o: { icon?: string; key?: string; on?: boolean; disabled?: boolean; title?: string } = {}): HTMLButtonElement {
  const b = button("", run, { class: "menu-entry", title: o.title, disabled: o.disabled });
  b.append(
    h("span", { class: "menu-ico", "aria-hidden": "true" }, o.icon ? icon(o.icon) : null),
    h("span", { class: "menu-text" }, label));
  if (o.on !== undefined) b.append(h("span", { class: "menu-check", "aria-hidden": "true" }, o.on ? icon("check") : null));
  if (o.key) b.append(h("span", { class: "menu-key" }, o.key));
  if (o.on !== undefined) b.setAttribute("aria-label", `${label}, ${o.on ? "on" : "off"}`);
  return b;
}

const caption = (t: string) => h("div", { class: "menu-cap", role: "presentation" }, t);
const sep = () => h("div", { class: "menu-sep", role: "separator" });

export function openMenu(anchor: HTMLElement, hooks: MenuHooks): void {
  const rail = prefs.rail;
  const items: Node[] = [];

  items.push(caption("Window"));
  if (hooks.dock) {
    const dock = hooks.dock;
    const sub = h("div", { class: "menu-sub" });
    const toggle = entry("Dock to side", () => {}, { icon: "dock", key: "▸" });
    toggle.setAttribute("aria-haspopup", "menu");
    toggle.setAttribute("aria-expanded", "false");
    const expand = (on: boolean) => {
      toggle.setAttribute("aria-expanded", String(on));
      sub.replaceChildren();
      if (!on) return;
      for (const side of ["left", "right"] as DockSide[]) {
        const b = entry(sideLabel(side), () => dock(side), { icon: side === "left" ? "dockL" : "dock" });
        b.setAttribute("role", "menuitem");
        sub.append(b);
      }
      (sub.firstElementChild as HTMLElement | null)?.focus();
    };
    // Choosing it opens the two edges below it; the menu stays open (the click is not passed to the menu's own handler).
    toggle.onclick = (e) => {
      e.stopPropagation();
      expand(toggle.getAttribute("aria-expanded") !== "true");
    };
    toggle.addEventListener("keydown", (e) => {
      if (e.key === "ArrowRight" && toggle.getAttribute("aria-expanded") !== "true") {
        e.preventDefault();
        expand(true);
      }
    });
    sub.addEventListener("keydown", (e) => {
      if (e.key === "ArrowLeft") {
        e.preventDefault();
        e.stopPropagation();
        expand(false);
        toggle.focus();
      }
    });
    items.push(toggle, sub);
  }
  if (hooks.onTop) {
    const t = hooks.onTop;
    items.push(entry("Keep on top", () => t.set(!t.get()), { icon: "pin", on: t.get() }));
  }

  if (hooks.fullScreen) {
    const f = hooks.fullScreen;
    items.push(entry("Full screen", () => f.set(!f.get()), { key: "F11", on: f.get(), disabled: !!f.blocked, title: f.blocked }));
  }

  items.push(sep(), caption("View"),
    entry("Rail expanded, with names", () => setPrefs({ rail: { ...prefs.rail, width: rail.width === "expanded" ? "condensed" : "expanded" } }),
      { icon: "sliders", on: rail.width === "expanded", title: "Icons only, or icons with their names" }),
    entry("Hide the rail automatically", () => setPrefs({ rail: { ...prefs.rail, autoHide: !rail.autoHide } }),
      { on: rail.autoHide, title: "The rail comes back when you point at the left edge, or press Alt+0" }));

  const report = hooks.report();
  items.push(sep(), caption("Document"),
    entry("Print or save…", hooks.print, { icon: "print", key: "Ctrl+P" }),
    entry("Passage report", report ?? (() => {}), { icon: "report", disabled: !report, title: report ? "Everything your library holds about this passage" : "Open a passage first" }),
    sep(),
    entry("Settings…", hooks.settings, { icon: "sliders", key: "Ctrl+," }),
    entry("Commands", hooks.commands),
    entry("Help", hooks.help, { icon: "help" }));

  const body = h("div", { class: "menu-list app-menu" }, items);
  openPopover(anchor, body, { label: "Menu", side: "right", menu: true, className: "app-menu-pop" });
}
