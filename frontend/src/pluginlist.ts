// The logic behind the plugin manager's lists: what the search box keeps, how Installed splits into the plugins a
// person added and the ones that come with Glossa, and how Browse is filtered and ordered. Pure, so it is tested
// without the interface.

export type Kind = "connection" | "tool" | "sync" | "theme";
export interface Searchable { name: string; description?: string; author?: string; kind: Kind }

export const KIND_WORDS: Record<Kind, string> = { connection: "Connection", tool: "Tool", sync: "Sync", theme: "Theme" };

// matches: every word typed must be in the name, description, author or kind (any case). An empty search keeps all.
export function matches(p: Searchable, query: string): boolean {
  return matchesText(`${p.name} ${p.description ?? ""} ${p.author ?? ""} ${KIND_WORDS[p.kind]}`, query);
}

// matchesText: the same rule for any text.
export function matchesText(text: string, query: string): boolean {
  const hay = text.toLowerCase();
  return query.toLowerCase().split(/\s+/).filter(Boolean).every((w) => hay.includes(w));
}

export function filterBy<T extends Searchable>(list: T[], query: string): T[] {
  return list.filter((p) => matches(p, query));
}

// splitInstalled: the ones that came with Glossa in their own group; everything else is the person's.
export function splitInstalled<T extends { built_in: boolean }>(list: T[]): { own: T[]; included: T[] } {
  return { own: list.filter((p) => !p.built_in), included: list.filter((p) => p.built_in) };
}

export type KindFilter = "all" | Kind;

// browseOrder: filter the store's list by what was typed and by kind. Updates come first, then by name.
export function browseOrder<T extends Searchable & { update: boolean }>(items: T[], query: string, kind: KindFilter): T[] {
  return filterBy(items, query)
    .filter((p) => kind === "all" || p.kind === kind)
    .sort((a, b) => Number(b.update) - Number(a.update) || a.name.localeCompare(b.name, undefined, { sensitivity: "base" }));
}

// pageId is the Settings address of a plugin's own page.
export const pageId = (pluginId: string): string => `plugin-${pluginId}`;
