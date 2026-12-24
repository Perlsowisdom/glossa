// Templates: text a new sermon or note can start from (template.list, template.save). The New menus offer them, a sermon's or
// note's ⋯ menu saves one, and the Templates view of My work (views/templates.ts) changes and deletes them.

import { Message, run } from "./api";
import { button, clear, h } from "./dom";
import { icon } from "./icons";
import { closePopover, openPopover } from "./popover";
import { navigate } from "./state";

export type TemplateKind = "sermon" | "note";

export interface Template {
  id: string;
  kind: TemplateKind;
  name: string;
  body: string;
  starter?: boolean;
}

export const TEMPLATE_KINDS: { kind: TemplateKind; label: string; icon: string }[] = [
  { kind: "sermon", label: "Sermons", icon: "sermon" },
  { kind: "note", label: "Notes", icon: "notes" },
];

// templateEntry is the New menu's "From a template…": it opens the list in the menu's place.
export function templateEntry(anchor: HTMLElement, msg: Message, kinds: TemplateKind[], use: (kind: TemplateKind, body: string) => void): HTMLElement {
  const b = button("", () => void pick(), {});
  b.append(icon("copy"), h("span", {}, "From a template…"));
  return b;

  async function pick() {
    const all = await msg.attempt(() => run<Template[]>("template.list"));
    if (!all) return;
    const entry = (label: string, kind: TemplateKind, body: string) => button(label, () => { closePopover(); use(kind, body); });
    openPopover(anchor, h("div", { class: "menu-list template-menu" },
      TEMPLATE_KINDS.filter((k) => kinds.includes(k.kind)).map((k) => [
        h("p", { class: "pop-title" }, k.label),
        entry("Blank", k.kind, ""),
        all.filter((t) => t.kind === k.kind).map((t) => entry(t.name, k.kind, t.body)),
      ]).flat(2),
      h("div", { class: "menu-sep", role: "separator" }),
      button("Change templates…", () => { closePopover(); navigate("templates"); })), { label: "Templates", menu: true });
  }
}

// saveAsTemplate asks for a name and keeps the text as a template.
export function saveAsTemplate(anchor: HTMLElement, msg: Message, kind: TemplateKind, name: string, body: string): void {
  if (!body.trim()) { msg.info("Write something first."); return; }
  const input = h("input", { type: "text", value: name, autocomplete: "off", "aria-label": "Name of the template" });
  const form = h("form", { class: "pop-body ref-pop" }, h("p", { class: "pop-title" }, "Save as a template"),
    h("div", { class: "row" }, input, h("button", { type: "submit", class: "primary" }, "Save")),
    h("p", { class: "ref-note" }, "Keeps the text and headings, without pictures."));
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    if (!input.value.trim()) { input.focus(); return; }
    const t = await msg.attempt(() => run<Template>("template.save", { kind, name: input.value, body }));
    closePopover(true);
    if (!t) return;
    clear(msg.el, `Saved the template "${t.name}". `, button("Show templates", () => navigate("templates"), { class: "link" }));
    msg.el.className = "msg ok";
    msg.el.setAttribute("role", "status");
  });
  openPopover(anchor, form, { label: "Save as a template", className: "doc-pop" });
  input.focus();
  input.select();
}
