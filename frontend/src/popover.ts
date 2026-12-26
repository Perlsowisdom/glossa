// A small popover anchored to a button: rail settings, help, search, the Reader's menus. One is open
// at a time. Escape or a click outside closes it, and focus goes back to the button that opened it.

import { onPhone } from "./phone";
import { h } from "./dom";

export interface PopoverOptions {
  label: string;
  // right: beside the anchor (the rail); below: under it (toolbars). Both stay inside the window.
  side?: "right" | "below";
  // A menu holds buttons only and is reached with the arrow keys as well as Tab.
  menu?: boolean;
  onClose?: () => void;
  className?: string;
}

interface Open {
  el: HTMLElement;
  anchor: HTMLElement;
  close: (refocus?: boolean) => void;
  move: (to: HTMLElement) => void;
}

let current: Open | null = null;

export function popoverOpen(): boolean {
  return current !== null;
}

// reanchorPopover follows an anchor that was drawn again: the open popover moves to the new element.
export function reanchorPopover(from: HTMLElement, to: HTMLElement): void {
  if (current?.anchor === from) current.move(to);
}

// refitPopover places the open popover again, for content that grew after it opened (so it stays on screen).
export function refitPopover(): void {
  if (current) current.move(current.anchor);
}

export function closePopover(refocus = false): void {
  current?.close(refocus);
}

// togglePopover opens content beside anchor, or closes it when it is already open there.
export function togglePopover(anchor: HTMLElement, content: () => Node, o: PopoverOptions): HTMLElement | null {
  if (current?.anchor === anchor) {
    current.close(false);
    return null;
  }
  return openPopover(anchor, content(), o);
}

export function openPopover(anchor0: HTMLElement, content: Node, o: PopoverOptions): HTMLElement {
  current?.close(false);
  let anchor = anchor0;
  const el = h("div", {
    class: `popover ${o.className ?? ""}`, role: o.menu ? "menu" : "dialog", "aria-label": o.label, tabindex: "-1",
  }, content);
  if (o.menu) for (const b of el.querySelectorAll("button")) b.setAttribute("role", "menuitem");
  // Opened from a button on a phone it is a sheet that rises from the bottom (phone.css), over a scrim that closes it. One opened
  // from the text (a verse, the writing caret) stays beside it.
  const scrim = anchor.closest(".phone-bar") || (onPhone() && anchor.closest("button, .place-input")) ? h("div", { class: "sheet-scrim", onclick: () => close(false) }) : null;
  if (scrim) {
    el.classList.add("sheet");
    document.body.append(scrim);
  }
  document.body.append(el);
  anchor.setAttribute("aria-expanded", "true");

  const place = () => {
    const r = anchor.getBoundingClientRect();
    const w = el.offsetWidth;
    const ht = el.offsetHeight;
    const vw = document.documentElement.clientWidth;
    const vh = document.documentElement.clientHeight;
    let left: number;
    let top: number;
    if ((anchor.closest(".rail") ? "right" : o.side ?? "below") === "right") {
      left = r.right + 8;
      top = Math.min(r.top, vh - ht - 8);
    } else {
      left = Math.min(r.left, vw - w - 8);
      top = r.bottom + 4;
      // Above the anchor when there is no room under it; with no room either way, as low as it fits.
      if (top + ht > vh - 8) top = r.top - ht - 4 > 8 ? r.top - ht - 4 : vh - ht - 8;
    }
    el.style.left = `${Math.max(8, left)}px`;
    el.style.top = `${Math.max(8, top)}px`;
  };
  place();

  const onKey = (e: KeyboardEvent) => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      close(true);
      return;
    }
    if (o.menu && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
      const items = [...el.querySelectorAll<HTMLElement>("[role=menuitem]:not([disabled])")];
      const i = items.indexOf(document.activeElement as HTMLElement);
      const next = items[(i + (e.key === "ArrowDown" ? 1 : -1) + items.length) % items.length];
      if (next) {
        e.preventDefault();
        next.focus();
      }
    }
  };
  const onDown = (e: PointerEvent) => {
    const t = e.target as Node;
    if (!el.contains(t) && !anchor.contains(t) && t !== scrim) close(false);
  };
  // A phone's keyboard changes only the height, and it opens for the popover's own field.
  const width = window.innerWidth;
  const onResize = () => (window.innerWidth === width ? place() : close(false));
  el.addEventListener("keydown", onKey);
  document.addEventListener("pointerdown", onDown, true);
  window.addEventListener("resize", onResize);

  function close(refocus = false) {
    if (current?.el !== el) return;
    current = null;
    el.remove();
    scrim?.remove();
    anchor.setAttribute("aria-expanded", "false");
    document.removeEventListener("pointerdown", onDown, true);
    window.removeEventListener("resize", onResize);
    if (refocus) anchor.focus();
    o.onClose?.();
  }
  current = {
    el, anchor, close,
    move(to) {
      anchor.setAttribute("aria-expanded", "false");
      anchor = to;
      current!.anchor = to;
      to.setAttribute("aria-expanded", "true");
      place();
    },
  };
  // Clicking a menu item does its job and closes the menu.
  if (o.menu) el.addEventListener("click", (e) => { if ((e.target as Element).closest("button")) close(true); });

  const first = el.querySelector<HTMLElement>("input, select, textarea, button, a[href], [tabindex]:not([tabindex='-1'])");
  // A sheet that marks where the reader is (the passage chooser's book) starts there, so a phone's keyboard does not come up over the choices.
  const here = scrim && first instanceof HTMLInputElement ? el.querySelector<HTMLElement>("button[aria-current='true']") : null;
  (here ?? first ?? el).focus();
  here?.scrollIntoView({ block: "center" });
  return el;
}
