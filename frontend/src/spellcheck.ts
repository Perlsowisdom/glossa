// Spell checking in the places people write prose: the note and sermon editors, page titles and the
// chat box. The web view does the checking with the system's own dictionaries and language, so
// nothing is sent anywhere. "Check spelling" (Settings → Writing) is on by default and kept on this
// device. Fields that take references, searches or addresses set spellcheck="false" themselves.

const KEY = "glossa.spellcheck";
export const SPELL_EVENT = "glossa:spellcheck";

// What marks a writing field, so the setting can reach it after it was made.
const PROSE = "[data-prose]";

export function spellOn(storage: Pick<Storage, "getItem"> | null = safeStorage()): boolean {
  try {
    return storage?.getItem(KEY) !== "0";
  } catch {
    return true;
  }
}

function safeStorage(): Storage | null {
  try {
    return localStorage;
  } catch {
    return null;
  }
}

// proseField marks el as a writing field and gives it the current setting.
export function proseField<T extends HTMLElement>(el: T): T {
  el.setAttribute("data-prose", "");
  el.setAttribute("spellcheck", spellOn() ? "true" : "false");
  return el;
}

export function setSpell(on: boolean, root: ParentNode = document): void {
  try {
    if (on) localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, "0");
  } catch {
    /* a convenience only */
  }
  root.querySelectorAll<HTMLElement>(PROSE).forEach((el) => el.setAttribute("spellcheck", on ? "true" : "false"));
  document.dispatchEvent(new Event(SPELL_EVENT));
}

// wantsNativeMenu says whether a right-click on target should show the web view's own menu. That
// menu is where suggestions and "Add to dictionary" come from, and the web view gives the page no
// other way to them. It is wanted only in writing fields with spell checking on; everywhere else
// Glossa shows its own menu or none, as before.
export function wantsNativeMenu(target: { closest(selector: string): unknown } | null, on: boolean): boolean {
  return on && !!target?.closest(PROSE);
}

// keepNativeMenuForWriting turns the native menu on for writing fields only. The app asks the web
// view for its menu everywhere (app/main.go), so this hides it elsewhere. A menu a pane opened for
// itself has already called preventDefault by now and is left alone.
export function keepNativeMenuForWriting(doc: Document = document): void {
  doc.addEventListener("contextmenu", (e) => {
    if (e.defaultPrevented) return;
    const t = e.target instanceof Element ? e.target : null;
    if (!wantsNativeMenu(t, spellOn())) e.preventDefault();
  });
}
