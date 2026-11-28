// Words and choices for a Bible tab's version control: the tab reads "ESV · Isaiah 64", and the "ESV"
// part opens the list of Bibles. Pure functions, so they are unit-tested (bibletabwords.test.ts).

export const NO_BIBLE = "No Bible";
const SEP = " · ";

// bibleTitle is the label of a Bible tab: the versions shown, then the passage.
export function bibleTitle(names: string[], passage: string): string {
  return `${names.length ? names.join(", ") : NO_BIBLE}${SEP}${passage}`;
}

// splitBibleTitle cuts a Bible tab's label into the versions and the rest. A label without both parts
// (a tab not read yet) has no version control.
export function splitBibleTitle(label: string): { version: string; rest: string } | null {
  const i = label.indexOf(SEP);
  if (i <= 0 || i + SEP.length >= label.length) return null;
  return { version: label.slice(0, i), rest: label.slice(i + SEP.length) };
}

// versionLabel is what a screen reader says for the version control.
export function versionLabel(version: string): string {
  return version === NO_BIBLE ? "Choose a Bible" : `Change Bible (${version})`;
}

// pickBible is a plain click in the list: that Bible replaces what was shown.
export function pickBible(_chosen: string[], id: string): string[] {
  return [id];
}

// toggleBible is the ＋ on a row: add the Bible beside the others, or take it away again. At least one
// stays chosen. The order follows the installed list.
export function toggleBible(chosen: string[], id: string, installed: string[]): string[] {
  const on = new Set(chosen);
  if (on.has(id)) on.delete(id);
  else on.add(id);
  const out = installed.filter((x) => on.has(x));
  return out.length ? out : chosen;
}

// canRemove says whether a chosen Bible may be taken out of the side-by-side view.
export function canRemove(chosen: string[]): boolean {
  return chosen.length > 1;
}
