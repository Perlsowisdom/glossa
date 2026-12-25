// The Templates view of Documents: the texts a new sermon or note can start from. Opening one shows it as a page, saved as it is
// typed; Delete can be undone.

import { Message, pick, run, saveFile } from "../api";
import { offerUndo } from "../deletenotice";
import { saveIndicator, titleBox, verseRefPopover } from "../docpage";
import { named, tip } from "../controls";
import { button, clear, h } from "../dom";
import type { RichEditor } from "../editor/types";
import { icon } from "../icons";
import { TEMPLATE_KINDS, Template, TemplateKind } from "../templates";

const SAVE_AFTER = 900;

export function templatesView() {
  const msg = new Message();
  const lists = h("div", { class: "template-lists" });
  const [mark, line] = tip("Start a sermon or note from one with New, From a template.", "templates");
  const index = h("div", {},
    h("div", { class: "work-head" }, h("div", { class: "work-heading" }, named(h("h1", { class: "work-h1" }, "Templates"), mark), line),
      h("span", { class: "spacer" }), button("Import a template…", () => void importFile())),
    msg.el, lists);
  const pageHost = h("section", { class: "doc-detail work-page", "aria-label": "Template", hidden: true });
  const el = h("div", { class: "view work-view" }, index, pageHost);
  let page: { close(): Promise<void> } | null = null;

  async function refresh() {
    const all = await msg.attempt(() => run<Template[]>("template.list"));
    if (!all) return;
    clear(lists, TEMPLATE_KINDS.map((k) => {
      const some = all.filter((t) => t.kind === k.kind);
      return h("section", { class: "template-kind", "aria-label": k.label },
        h("div", { class: "row" }, h("h2", {}, k.label), h("span", { class: "spacer" }),
          button("New template", () => void make(k.kind), { "aria-label": `New template for ${k.label.toLowerCase()}` })),
        some.length ? h("ul", { class: "bin-list" }, some.map((t) => row(t, k.icon))) : h("p", { class: "hint" }, "No templates yet."));
    }));
  }

  function row(t: Template, iconName: string): HTMLElement {
    const headings = t.body.split("\n").filter((l) => /^#+ /.test(l)).map((l) => l.replace(/^#+ /, ""));
    return h("li", { class: "bin-row" }, h("span", { class: "bin-icon" }, icon(iconName)),
      h("div", { class: "bin-main" }, h("strong", {}, t.name), h("span", { class: "hint" }, headings.join(" · "))),
      h("div", { class: "bin-actions" },
        button("Edit", () => void open(t), { "aria-label": `Edit ${t.name}` }),
        button("Share…", () => void share(t), { "aria-label": `Share ${t.name} as a file` }),
        button("Delete", () => void remove(t), { class: "danger", "aria-label": `Delete ${t.name}` })));
  }

  async function share(t: Template) {
    const path = await msg.attempt(() => saveFile("Save the template", `${t.name.replace(/[<>:"/\\|?*]/g, "").trim() || "template"}.glossa-template`, "glossa-template"));
    if (!path) return;
    const r = await msg.attempt(() => run<{ path: string }>("template.export", { id: t.id, path }));
    if (r) msg.ok(`Saved ${r.path}`);
  }

  async function importFile() {
    const path = await msg.attempt(() => pick("file", "Choose a template file (.glossa-template)"));
    if (!path) return;
    const t = await msg.attempt(() => run<Template>("template.import", { path }));
    if (!t) return;
    await refresh();
    msg.ok(`Added the template "${t.name}".`);
  }

  async function make(kind: TemplateKind) {
    const t = await msg.attempt(() => run<Template>("template.save", { kind, name: "New template", body: "" }));
    if (t) await open(t, true);
  }

  async function remove(t: Template) {
    if (await msg.attempt(() => run("template.delete", { id: t.id })) === undefined) return;
    await refresh();
    offerUndo(msg, `Deleted the template "${t.name}".`, async () => {
      if (await msg.attempt(() => run("template.restore", { id: t.id })) === undefined) return;
      msg.clear();
      await refresh();
    });
  }

  async function open(t: Template, fresh = false) {
    await page?.close();
    let name = t.name;
    let dirty = false;
    let timer = 0;
    let editor: RichEditor | null = null;
    let saving: Promise<void> = Promise.resolve();
    const status = saveIndicator();
    const said = new Message();
    const back = button("", () => void closePage(), { class: "crumb crumb-back", title: "Back to the templates" });
    back.append(icon("prev"), h("span", {}, "Templates"));
    const title = titleBox({ value: fresh ? "" : t.name, placeholder: "Name of the template", label: "Name of the template",
      onInput: (v) => { name = v || t.name; changed(); }, onEnter: () => editor?.focus("start") });
    const host = h("div", { class: "page-text" });
    clear(pageHost, h("article", { class: "doc-page" }, h("div", { class: "page-head" },
      h("nav", { class: "crumbs", "aria-label": "Where it is filed" }, back), h("span", { class: "crumb-sep", "aria-hidden": "true" }, "›"), title.el, status.el),
    said.el, host));
    index.hidden = true;
    pageHost.hidden = false;

    function changed() {
      dirty = true;
      status.set("dirty");
      clearTimeout(timer);
      timer = window.setTimeout(() => void save(), SAVE_AFTER);
    }
    // One save at a time, in order, so an earlier text never lands over a later one.
    function save(): Promise<void> {
      clearTimeout(timer);
      return (saving = saving.then(async () => {
        if (!dirty) return;
        dirty = false;
        status.set("saving");
        const got = await said.attempt(() => run<Template>("template.save", { id: t.id, name, body: editor?.getMarkdown() ?? t.body }));
        if (!got) dirty = true;
        status.set(got ? "saved" : "error");
      }));
    }
    const onUnload = () => void save();
    window.addEventListener("beforeunload", onUnload);
    const mine = {
      async close() {
        await save();
        // A page that could not be saved stays open, with its text.
        if (dirty) throw new Error("not saved");
        window.removeEventListener("beforeunload", onUnload);
        editor?.destroy();
        editor = null;
        page = null;
      },
    };
    page = mine;
    const { createEditor } = await import("../editor");
    if (page !== mine) return;
    editor = createEditor(host, { markdown: t.body, placeholder: "Write here, or type / to insert", label: "Text of the template",
      onChange: changed, onVerseRef: verseRefPopover });
    if (fresh) title.focus();
    else editor.focus("start");
  }

  async function closePage() {
    try { await page?.close(); } catch { return; }
    clear(pageHost);
    pageHost.hidden = true;
    index.hidden = false;
    await refresh();
    lists.querySelector<HTMLElement>("button")?.focus();
  }

  return {
    el,
    // The page stays open when the view is come back to; choosing Templates again goes to the list.
    show: (again?: boolean) => (page ? (again ? closePage() : undefined) : refresh()),
    focus: () => { if (!page) lists.querySelector<HTMLElement>("button")?.focus(); },
  };
}
