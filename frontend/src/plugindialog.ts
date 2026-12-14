// Plugin forms and notices, drawn with Glossa's own controls. A plugin declares a form as data (select, text,
// checkbox, date, and a field-mapping list); it never supplies HTML. Notices are short, show one at a time
// and never block.

import { button, h } from "./dom";
import { flash } from "./listpicker";

export interface DialogOption { value: string; label: string }
export interface DialogField {
  id: string;
  type: "select" | "text" | "checkbox" | "date" | "mapping";
  label: string;
  help?: string;
  options?: DialogOption[];
  rows?: { id: string; label: string; value?: string; options?: DialogOption[] }[];
  emptyLabel?: string;
  default?: unknown;
  required?: boolean;
}
export interface DialogSpec { title: string; intro?: string; fields: DialogField[]; ok?: string; cancel?: string }
export interface PluginCall {
  call?: string;
  dialog?: { id: number; spec: DialogSpec };
  confirm?: { id: number; book: string; plugin: string; hosts: string[] };
  notices: string[];
  done: boolean;
  result?: unknown;
}

const queue: string[] = [];
let showing = false;

// noticeQueue shows the notices one after another, each for a few seconds, without blocking anything.
export function noticeQueue(texts: string[]): void {
  queue.push(...texts);
  if (showing) return;
  showing = true;
  const next = () => {
    const t = queue.shift();
    if (!t) { showing = false; return; }
    flash(t);
    setTimeout(next, 3600);
  };
  next();
}

// askPluginDialog shows the form and resolves to the answers, or null when it was closed.
export function askPluginDialog(spec: DialogSpec): Promise<Record<string, unknown> | null> {
  return new Promise((resolve) => {
    const dlg = h("dialog", { class: "any-dialog plugin-dialog", "aria-labelledby": "plugin-dlg-title" }) as HTMLDialogElement;
    const getters: [string, () => unknown][] = [];
    const rows = spec.fields.map((f) => {
      const id = `pf-${f.id}`;
      let control: HTMLElement;
      if (f.type === "select") {
        const sel = h("select", { id }, (f.options ?? []).map((o) => h("option", { value: o.value }, o.label))) as HTMLSelectElement;
        if (typeof f.default === "string") sel.value = f.default;
        getters.push([f.id, () => sel.value]);
        control = sel;
      } else if (f.type === "checkbox") {
        const box = h("input", { type: "checkbox", id }) as HTMLInputElement;
        box.checked = f.default === true;
        getters.push([f.id, () => box.checked]);
        control = box;
      } else if (f.type === "mapping") {
        const table = h("table", { class: "plugin-mapping", id }, h("tbody", {}, (f.rows ?? []).map((r) => {
          const sel = h("select", { "aria-label": `Where ${r.label} goes`, "data-row": r.id },
            [h("option", { value: "" }, f.emptyLabel ?? "Don’t use"), ...(r.options ?? f.options ?? []).map((o) => h("option", { value: o.value }, o.label))]) as HTMLSelectElement;
          sel.value = r.value ?? "";
          return h("tr", {}, h("th", { scope: "row" }, r.label), h("td", {}, sel));
        })));
        getters.push([f.id, () => Object.fromEntries([...table.querySelectorAll<HTMLSelectElement>("select")].map((s) => [s.dataset.row!, s.value]))]);
        control = table;
      } else {
        const input = h("input", { type: f.type === "date" ? "date" : "text", id }) as HTMLInputElement;
        if (typeof f.default === "string") input.value = f.default;
        getters.push([f.id, () => input.value]);
        control = input;
      }
      return h("div", { class: "field plugin-field", "data-field": f.id },
        h("label", { class: "field-label", for: id }, f.label), control, f.help ? h("p", { class: "hint" }, f.help) : null);
    });
    let answered = false;
    dlg.append(
      h("h3", { id: "plugin-dlg-title" }, spec.title),
      ...(spec.intro ? [h("p", { class: "hint" }, spec.intro)] : []),
      ...rows,
      h("div", { class: "row end" },
        button(spec.cancel ?? "Not now", () => dlg.close()),
        button(spec.ok ?? "OK", () => { answered = true; dlg.close(); }, { class: "primary", "data-plugin-ok": "1" })));
    dlg.addEventListener("close", () => {
      resolve(answered ? Object.fromEntries(getters.map(([k, g]) => [k, g()])) : null);
      dlg.remove();
    });
    document.body.append(dlg);
    dlg.showModal();
    dlg.querySelector<HTMLElement>("input, select, button")?.focus();
  });
}
