// The question Glossa asks before a plugin may send a personal copy of a book (ADR 0025 addendum, T95). Glossa draws it, from the
// book, the plugin and the hosts it declared. A plugin never supplies any of its words or controls. "Don't send" is the default:
// it has the focus, and Escape means it.

import { button, h } from "./dom";

export interface FileConfirm { id: number; book: string; plugin: string; hosts: string[] }
export type FileChoice = "once" | "always" | "no";

export interface FileConfirmText { title: string; lines: string[]; once: string; always: string; no: string }

// listHosts words the hosts in plain English: "a.com", "a.com and b.com", "a.com, b.com and c.com".
export function listHosts(hosts: string[]): string {
  if (hosts.length === 0) return "no online service it declared";
  if (hosts.length === 1) return hosts[0];
  return `${hosts.slice(0, -1).join(", ")} and ${hosts[hosts.length - 1]}`;
}

// fileConfirmText is every word of the dialog.
export function fileConfirmText(q: FileConfirm): FileConfirmText {
  return {
    title: `Send “${q.book}” to ${q.plugin}?`,
    lines: [
      `${q.plugin} wants to send the file of “${q.book}”. It may send to: ${listHosts(q.hosts)}.`,
      "This is your personal copy. Send it only to your own account. Glossa can’t check where it ends up.",
    ],
    once: "Send this time",
    always: `Always for this book with ${q.plugin}`,
    no: "Don’t send",
  };
}

// askFileConfirm shows the question and resolves to the answer. Escape, closing it and anything else is "no".
export function askFileConfirm(q: FileConfirm): Promise<FileChoice> {
  return new Promise((resolve) => {
    const t = fileConfirmText(q);
    let answer: FileChoice = "no";
    const done = (c: FileChoice) => { answer = c; dlg.close(); };
    const no = button(t.no, () => done("no"), { "data-file-confirm": "no" });
    const tid = "file-confirm-" + Math.random().toString(36).slice(2);
    const dlg = h("dialog", { class: "confirm file-confirm", "aria-labelledby": tid },
      h("h2", { id: tid }, t.title), ...t.lines.map((l) => h("p", {}, l)),
      h("div", { class: "row confirm-actions" }, no,
        button(t.always, () => done("always"), { "data-file-confirm": "always" }),
        button(t.once, () => done("once"), { class: "primary", "data-file-confirm": "once" }))) as HTMLDialogElement;
    dlg.addEventListener("cancel", (e) => { e.preventDefault(); done("no"); });
    dlg.addEventListener("close", () => { dlg.remove(); resolve(answer); });
    document.body.append(dlg);
    dlg.showModal();
    no.focus();
  });
}
