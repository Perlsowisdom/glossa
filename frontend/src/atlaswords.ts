// What the Timeline view (views/timeline.ts) reads from the atlas.* commands, and its few words.

export interface AtlasStatus {
  installed: boolean;
  download_bytes: number;
  attribution: string;
}

export interface AtlasThing {
  id: string;
  kind: "person" | "place";
  name: string;
  about?: string;
}

export interface AtlasEvent {
  id: number;
  title: string;
  date: string;
  ref?: string;
  people: AtlasThing[];
  places: AtlasThing[];
}

export interface Relative {
  relation: string;
  id: string;
  name: string;
}

export interface AtlasDetail {
  name: string;
  type?: string;
  also_called?: string;
  born?: string;
  died?: string;
  latitude?: number;
  longitude?: number;
  precision?: string;
  description?: string;
  family: Relative[];
  refs: string[];
  events: AtlasEvent[];
  attribution: string;
}

const RELATIONS: [string, string][] = [["father", "Father"], ["mother", "Mother"], ["partners", "Married to or had children with"],
  ["siblings", "Brothers and sisters"], ["children", "Children"]];

// familyText groups relatives under a label each, parents first.
export function familyText(family: Relative[]): [string, Relative[]][] {
  return RELATIONS.map(([k, label]): [string, Relative[]] => [label, family.filter((r) => r.relation === k)])
    .filter(([, who]) => who.length > 0);
}

export function kilobytes(bytes: number): string {
  return bytes >= 1e6 ? `${Math.round(bytes / 1e6)} MB` : `${Math.max(1, Math.round(bytes / 1e3))} KB`;
}

// refLabel writes an OSIS reference, "1Sam.3.4", as "1Sam 3:4".
export function refLabel(osis: string): string {
  const [book, chapter, verse] = osis.split(".");
  return verse ? `${book} ${chapter}:${verse}` : osis;
}
