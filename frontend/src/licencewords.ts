// Licences in four plain kinds. The core decides which kind a licence is (Licence.Kind in Go) and
// sends it as licence_kind; this file only chooses a kind to apply and words it. kindOf works the
// kind out itself only for a licence that arrives without one, and mirrors the core's rule.

export type Choice = "free" | "open" | "read" | "personal";

// KindInfo is what the API sends as licence_kind.
export interface KindInfo {
  kind: Choice;
  name: string;
  sentence: string;
  tags: string[];
  ai?: AIUse;
  ai_line?: string;
  ai_words?: string;
  ai_confirmed?: string;
  ai_cap_percent?: number;
  ai_cap_days?: number;
}

export type AIUse = "allowed" | "local" | "none";

// AI_CHOICES are the rules for sending a work's text to an AI model, most open first.
export const AI_CHOICES: [AIUse, string][] = [
  ["allowed", "May be sent (within the quoting limit)"],
  ["local", "Only to a model on this computer"],
  ["none", "Never sent"],
];

const AI_LINES: Record<AIUse, string> = { allowed: "AI: may be sent", local: "AI: only to a model on this computer", none: "AI: never sent" };

// aiText is the AI rule in one line, with the quoted words when there are any. The core sends the line;
// without one the rule is worked out from the kind, as the core does.
export function aiText(info?: Partial<KindInfo> | null): string {
  const rule = info?.ai ?? (info?.kind === "personal" ? "local" : "allowed");
  const line = info?.ai_line || AI_LINES[rule];
  return info?.ai_words ? `${line} \u2013 \u201c${info.ai_words}\u201d` : line;
}

// aiParams are the parameters that set only the AI rule. Sending more than the rule now holding needs the
// person's confirmation of permission from the rights holder (their own work needs none).
export function aiParams(use: AIUse, permission: boolean): Record<string, unknown> {
  return permission ? { ai_use: use, ai_permission: true } : { ai_use: use };
}

// looser says whether use sends more than the rule now holding.
export function looser(use: AIUse, now: AIUse): boolean {
  const rank = (u: AIUse) => AI_CHOICES.findIndex(([k]) => k === u);
  return rank(use) < rank(now);
}

export const CHOICES: [Choice, string, string][] = [
  ["free", "Free to use", "Use it any way you like. Public domain, CC0 or your own work."],
  ["open", "Open, with credit", "Share and change it; credit the source (and keep the same licence, if it says so)."],
  ["read", "Free to read", "Read, quote and share it as it is; don't sell it or change it."],
  ["personal", "Personal copy", "For you only; quotes are limited."],
];

export interface LicenceLike {
  type?: string;
  spdx?: string;
  share_allowed?: boolean;
  commercial_allowed?: boolean;
  origin?: string;
}

// kindOf is the kind of a licence: the one the API sent, or, for a licence without one, the core's rule.
export function kindOf(l: LicenceLike | null | undefined, info?: Partial<KindInfo> | null): Choice {
  if (info?.kind) return info.kind;
  const id = (l?.spdx ?? "").toUpperCase();
  switch (l?.type) {
    case "public_domain":
    case "own_work": return "free";
    case "creative_commons":
      if (id.startsWith("CC0")) return "free";
      return id.startsWith("CC-BY") && !id.includes("-NC") && !id.includes("-ND") ? "open" : "read";
    case "open_other": return l.share_allowed === false ? "personal" : "open";
  }
  return "personal";
}

export function choiceName(c: Choice): string {
  return CHOICES.find(([k]) => k === c)?.[1] ?? "Personal copy";
}

// plainName names a licence by its kind. info is the licence_kind the API sent with it, when there is one.
export function plainName(l: LicenceLike | string | null | undefined, info?: Partial<KindInfo> | null): string {
  if (info?.name) return info.name;
  return choiceName(kindOf(typeof l === "string" ? { type: l } : l, info));
}

// kindText is the kind and its tags in one line: "Free to read · credit · no changes".
export function kindText(l: LicenceLike | null | undefined, info?: Partial<KindInfo> | null): string {
  return [plainName(l, info), ...(info?.tags ?? [])].join(" · ");
}

// originText says where a licence came from, for a book or a Bible.
export function originText(origin: string | undefined, what = "book"): string {
  switch (origin) {
    case "file": return `from the ${what}'s own details`;
    case "default": return `no licence stated in the ${what}`;
    case "user": return "set by you";
  }
  return "";
}

export interface Extra {
  spdx?: string;
  rights_holder?: string;
  url?: string;
  attribution?: string;
  print_pages?: number;
  print_percent?: number;
  export_pages?: number;
  export_percent?: number;
}

// licenceParams turns a chosen kind and the More options fields into library.set_licence parameters.
// It applies today's defaults for the matching licence type, as Go's FromKind does: a licence ID
// that does not fit the kind is ignored, so choosing a kind never gives more than choosing its type did.
export function licenceParams(c: Choice, x: Extra = {}): Record<string, unknown> {
  const p: Record<string, unknown> = {};
  let spdx = x.spdx?.trim() ?? "";
  const up = spdx.toUpperCase();
  const byNcNd = up.startsWith("CC-BY") && (up.includes("-NC") || up.includes("-ND"));
  const by = up.startsWith("CC-BY") && !byNcNd;
  switch (c) {
    case "free":
      if (up.startsWith("CC0")) p.type = "creative_commons";
      else { p.type = "public_domain"; spdx = ""; }
      break;
    case "open":
      if (by) p.type = "creative_commons";
      else if (spdx && !up.startsWith("CC")) { p.type = "open_other"; p.share_allowed = true; }
      else { p.type = "creative_commons"; spdx = "CC-BY-4.0"; }
      break;
    case "read":
      p.type = "creative_commons";
      if (!byNcNd) spdx = "CC-BY-NC-ND-4.0";
      break;
    case "personal": p.type = "personal_purchase"; spdx = ""; break;
  }
  if (spdx) p.spdx = spdx;
  for (const k of ["rights_holder", "url", "attribution"] as const) {
    const v = x[k]?.trim();
    if (v) p[k] = v;
  }
  const limit = (pages?: number, percent?: number) => {
    const l: Record<string, number> = {};
    if (pages && pages > 0) l.pages = pages;
    if (percent && percent > 0) l.percent = percent;
    return Object.keys(l).length ? l : undefined;
  };
  const print = limit(x.print_pages, x.print_percent);
  const exp = limit(x.export_pages, x.export_percent);
  if (print) p.print_limit = print;
  if (exp) p.export_limit = exp;
  return p;
}

// capParams are the parameters that set only the cap on how much of a work goes to online models. A looser cap (more
// percent, fewer days) needs the person's confirmation of permission from the rights holder (their own work needs none).
export function capParams(percent: number, days: number, permission: boolean): Record<string, unknown> {
  return permission ? { ai_cap_percent: percent, ai_cap_days: days, ai_permission: true } : { ai_cap_percent: percent, ai_cap_days: days };
}

// capLooser says whether a cap sends more than the one now holding.
export function capLooser(percent: number, days: number, nowPercent: number, nowDays: number): boolean {
  return percent > nowPercent || days < nowDays;
}
