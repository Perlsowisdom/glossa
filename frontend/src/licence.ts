// Choosing a licence in plain words: four choices, with the exact terms under More options. Used for
// books in the Library and for installed Bibles, in four kinds. Nothing asks for a licence up front; the core gives
// each book or Bible the licence it states, or Personal copy, and this is how the user changes it.

import { Licence, run } from "./api";
import { segmented, segmentedValue, setSegmented } from "./controls";
import { button, field, h, select } from "./dom";
import { AI_CHOICES, AIUse, CHOICES, Choice, KindInfo, aiText, capLooser, capParams, kindOf, licenceParams, looser, originText, plainName } from "./licencewords";

export { originText, plainName } from "./licencewords";

export interface LicenceChooser {
  el: HTMLElement;
  // value is the parameters for library.set_licence.
  value(): Record<string, unknown>;
  set(l?: Partial<Licence> | null, kind?: Partial<KindInfo> | null): void;
}

// licenceChooser builds the four choices. limits adds print and export limits to More options.
export function licenceChooser(legend: string, limits = true): LicenceChooser {
  const hints = h("small", { class: "hint", "aria-live": "polite" });
  const showHint = (c: string) => { hints.textContent = CHOICES.find((x) => x[0] === c)?.[2] ?? ""; };
  const pills = segmented<Choice>({ label: legend, options: CHOICES.map(([value, label]) => [value as Choice, label]), value: "personal", onChange: showHint });
  showHint("personal");
  const text = (placeholder = "", type = "text") => h("input", { type, placeholder, autocomplete: "off", spellcheck: "false" });
  const spdx = text("e.g. CC-BY-SA-4.0");
  const holder = text();
  const url = text("https://", "url");
  const credit = h("textarea", { rows: 2 });
  const num = () => h("input", { type: "number", min: "0", step: "1", inputmode: "numeric" });
  const printPages = num(), printPercent = num(), exportPages = num(), exportPercent = num();

  const more = h("details", { class: "more" }, h("summary", {}, "More options"),
    h("div", { class: "grid2" },
      field("Licence ID", spdx, "Optional, such as CC-BY-SA-4.0; it must fit the kind you chose"),
      field("Rights holder", holder),
      field("Licence web address", url)),
    field("Credit line to show with quotations", credit),
    limits ? h("div", { class: "grid2" },
      field("Print at most (pages)", printPages), field("Print at most (% of the book)", printPercent),
      field("Copy or export at most (pages)", exportPages), field("Copy or export at most (% of the book)", exportPercent)) : null,
    limits ? h("p", { class: "hint" }, "Leave the limits empty to use the usual ones for the licence.") : null);

  const el = h("fieldset", { class: "licence" }, h("legend", {}, legend),
    pills, hints, more);

  const chosen = (): Choice => (segmentedValue(pills) as Choice) || "personal";
  const n = (i: HTMLInputElement) => Number(i.value) || undefined;

  return {
    el,
    value: () => licenceParams(chosen(), {
      spdx: spdx.value, rights_holder: holder.value, url: url.value, attribution: credit.value,
      print_pages: n(printPages), print_percent: n(printPercent), export_pages: n(exportPages), export_percent: n(exportPercent),
    }),
    set(l, kind) {
      const c = kindOf(l, kind);
      setSegmented(pills, c); showHint(c);
      spdx.value = l?.spdx ?? "";
      holder.value = l?.rights_holder ?? "";
      url.value = l?.url ?? "";
      credit.value = l?.attribution ?? "";
    },
  };
}

// aiLine shows the AI rule in one line, with the quoted words.
export function aiLine(kind?: Partial<KindInfo> | null): HTMLElement {
  return h("span", { class: "ai-line" }, aiText(kind));
}

// aiEditor lets the person change the AI rule alone. A stricter rule is saved at once; a looser one needs the
// confirmation "I have permission from the rights holder" (not asked for a work of their own), recorded with the date.
export function aiEditor(kind: Partial<KindInfo> | null | undefined, ownWork: boolean, save: (params: Record<string, unknown>) => void,
  work?: { kind: "book" | "module"; id: string }): HTMLElement {
  const now: AIUse = kind?.ai ?? (kind?.kind === "personal" ? "local" : "allowed");
  const pick = select(AI_CHOICES.map(([v, label]) => [v, label] as [string, string]), now, { "aria-label": "AI rule" });
  const sure = h("input", { type: "checkbox" });
  const ask = h("label", { class: "check", hidden: true }, sure, " I have permission from the rights holder");
  const nowP = kind?.ai_cap_percent ?? 0, nowD = kind?.ai_cap_days ?? 30;
  const pct = h("input", { type: "number", min: "0.1", max: "100", step: "any", value: String(nowP), "aria-label": "Most of the work, in percent" });
  const days = h("input", { type: "number", min: "1", max: "365", value: String(nowD), "aria-label": "Days the share is counted over" });
  const usage = h("small", { class: "hint" });
  if (work && nowP) {
    run<{ line?: string }>("assistant.ai_usage", work).then((u) => { usage.textContent = u?.line ?? ""; }, () => {});
  }
  const sync = () => {
    const capLoose = nowP > 0 && capLooser(Number(pct.value), Number(days.value), nowP, nowD);
    ask.hidden = ownWork || !(looser(pick.value as AIUse, now) || capLoose);
  };
  pick.addEventListener("change", sync);
  pct.addEventListener("input", sync);
  days.addEventListener("input", sync);
  const cap = nowP ? h("div", { class: "ai-cap" }, field("Most of the work online AI models may get, in percent", pct),
    field("Over how many days", days), usage) : null;
  return h("div", { class: "ai-edit" }, field("AI: may the text be sent to a model?", pick), cap, ask,
    button("Save AI rule", () => {
      const capChanged = nowP > 0 && (Number(pct.value) !== nowP || Number(days.value) !== nowD);
      if (pick.value === now && !capChanged) return;
      save({ ...(pick.value === now ? {} : { ai_use: pick.value }), ...(capChanged ? capParams(Number(pct.value), Number(days.value), false) : {}),
        ...(sure.checked ? { ai_permission: true } : {}) });
    }));
}

// licenceLine shows "Licence: Free to read · credit · no changes · no licence stated in the book · change". change opens
// the caller's editor.
export function licenceLine(l: Partial<Licence> | null | undefined, what: string, change: () => void, kind?: Partial<KindInfo> | null): HTMLElement {
  const from = originText(l?.origin, what);
  return h("span", { class: "licence-line" }, "Licence: ", h("strong", {}, plainName(l, kind)), kind?.tags?.length ? ` · ${kind.tags.join(" · ")}` : "",
    l?.spdx ? ` (${l.spdx})` : "", " · ", aiLine(kind), from ? h("small", { class: "hint" }, ` · ${from}`) : null, " · ",
    button("change", change, { class: "link", "aria-label": `Change the licence of this ${what}` }));
}

function limit(l: Licence["print_limit"]): string {
  if (!l) return "no limit";
  const parts = [];
  if (l.pages) parts.push(`${l.pages} pages`);
  if (l.percent) parts.push(`${l.percent}%`);
  return parts.length ? parts.join(" or ") : "no limit";
}

// termsText says in one line what a licence allows.
export function termsText(l: Licence): string {
  const yes = (b?: boolean) => (b ? "yes" : "no");
  return `Sharing: ${yes(l.share_allowed)} · Commercial use: ${yes(l.commercial_allowed)} · ` +
    `Print: ${limit(l.print_limit)} · Export: ${limit(l.export_limit)}`;
}
