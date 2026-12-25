// Syncing a plugin's items with what is outside Glossa, as the person sees it: one summary line after each sync,
// "Needs you" opening one list for the items that changed on both sides (or whose other side is gone), and the
// pages that are open reloading when a sync changed what they show. Plugins decide what to sync; this only shows it.

import { Message, run } from "./api";
import { reloadOpenDocs, flushOpenDocs } from "./activedoc";
import { button, clear, h } from "./dom";
import { flash } from "./listpicker";
import { SyncConflict, choicesFor, conflictHeading, conflictIntro, reviewLabel } from "./pluginwords";
import { workChanged } from "./work";

export interface SyncRunInfo {
  id: string;
  name: string;
  message: string;
  failed?: boolean;
  skipped?: string;
  conflicts: SyncConflict[];
  changed: { kind: string; item_id: string }[];
}

// syncPlugin is "Sync … now": unsaved edits in open notes and sermons are saved first (so a sync never overwrites
// them), then the plugin syncs, then pages it changed reload.
// all asks it to look at everything again, not only what changed (a button the plugin declared).
export async function syncPlugin(id: string, all = false): Promise<SyncRunInfo> {
  await flushOpenDocs();
  const r = await run<SyncRunInfo>("connect.sync.now", all ? { id, all: true } : { id });
  await afterSync(r);
  return r;
}

// afterSync reloads the open pages the sync changed, and tells Documents.
export async function afterSync(r: Pick<SyncRunInfo, "changed">): Promise<void> {
  if (r.changed?.length) {
    await reloadOpenDocs(r.changed);
    workChanged();
  }
}

let toast: HTMLElement | null = null;
let hideTimer = 0;

// announce shows one summary for a sync, never blocking. When something needs the person it carries a button that
// opens the list.
export function announce(r: Pick<SyncRunInfo, "message" | "conflicts">): void {
  if (!r.message) return;
  if (!r.conflicts?.length) return flash(r.message);
  toast?.remove();
  const el = h("div", { class: "sync-toast", role: "status", "data-sync-toast": "1" },
    h("span", {}, r.message), button(reviewLabel(r.conflicts.length), () => { el.remove(); void showConflicts(); }, { class: "primary", "data-review": "1" }),
    button("Not now", () => el.remove(), { "aria-label": "Dismiss" }));
  toast = el;
  document.body.append(el);
  clearTimeout(hideTimer);
  hideTimer = window.setTimeout(() => el.remove(), 15000);
}

// The notice for the sync when Glossa opens: one for each plugin that had something to say.
export function announceRuns(runs: SyncRunInfo[]): void {
  for (const r of runs) announce(r);
  void afterSyncAll(runs);
}

async function afterSyncAll(runs: SyncRunInfo[]): Promise<void> {
  const changed = runs.flatMap((r) => r.changed ?? []);
  if (changed.length) await afterSync({ changed });
}

// conflictCards draws the list: for each item what each side holds and the choices. settle carries one out.
export function conflictCards(conflicts: SyncConflict[], names: Record<string, string>, settle: (c: SyncConflict, choice: string) => void): HTMLElement {
  const removedOnly = conflicts.every((c) => c.removed);
  return h("section", { class: "settings-card plugin-conflicts", "aria-labelledby": "plugin-conflicts-h" },
    h("h3", { id: "plugin-conflicts-h" }, conflictHeading(conflicts.length)),
    h("p", { class: "hint" }, conflictIntro(removedOnly)),
    conflicts.map((c) => {
      const name = names[c.source] ?? "the other side";
      return h("div", { class: "any-sides-card plugin-conflict", "data-item": c.item_id, "data-removed": c.removed ? "1" : null },
        h("p", {}, h("strong", {}, c.title || "(untitled)"), c.removed ? h("span", { class: "badge warn plugin-removed" }, `Page removed in ${name}`) : null),
        h("div", { class: "any-sides" },
          h("div", { class: "any-side" }, h("h4", {}, "In Glossa"), h("p", { class: "any-side-text" }, c.glossa_excerpt || "(empty)")),
          h("div", { class: "any-side" }, h("h4", {}, `In ${name}`), h("p", { class: "any-side-text" }, c.removed ? "This page is no longer there." : c.theirs_excerpt || "(empty)"))),
        h("div", { class: "row wrap" }, choicesFor(c, name).map((o) => h("span", { class: "plugin-choice" },
          button(o.label, () => settle(c, o.choice), { "data-choice": o.choice, title: o.hint, class: o.choice === "glossa" ? "primary" : "" })))));
    }));
}

// settleConflict carries out one choice and returns what is left.
export async function settleConflict(c: SyncConflict, choice: string): Promise<SyncConflict[]> {
  await run("connect.sync.resolve", { id: c.source, kind: c.kind, item_id: c.item_id, choice });
  await reloadOpenDocs([{ kind: c.kind, item_id: c.item_id }]);
  workChanged();
  return (await run<{ conflicts: SyncConflict[] }>("connect.sync.conflicts")).conflicts;
}

export async function connectionNames(): Promise<Record<string, string>> {
  const list = await run<{ id: string; name: string }[]>("connect.sync.list").catch(() => []);
  return Object.fromEntries(list.map((s) => [s.id, s.name]));
}

// showConflicts opens the one list in a dialog (from the summary's button).
export async function showConflicts(): Promise<void> {
  const msg = new Message();
  const dlg = h("dialog", { class: "any-dialog sync-conflicts", "aria-label": "Needs you" });
  const body = h("div", {});
  dlg.append(body, msg.el, h("div", { class: "row end" }, button("Close", () => dlg.close())));
  dlg.addEventListener("close", () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
  const names = await connectionNames();
  const draw = (list: SyncConflict[]) => {
    if (!list.length) return clear(body, h("p", {}, "Everything is settled."));
    clear(body, conflictCards(list, names, (c, choice) => void (async () => {
      try {
        draw(await settleConflict(c, choice));
        flash("Settled.");
      } catch (e) {
        msg.error(e);
      }
    })()));
  };
  try {
    draw((await run<{ conflicts: SyncConflict[] }>("connect.sync.conflicts")).conflicts);
  } catch (e) {
    msg.error(e);
  }
}
