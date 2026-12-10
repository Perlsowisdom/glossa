// A library book in one pane. Reflowable books (EPUB, DOCX, HTML, Markdown, text) are shown one
// section at a time as HTML the core has already sanitised; PDF pages are drawn by pdf.js from bytes
// the core sends (document/pdf.ts). Highlights and notes are anchored to paragraph markers in the
// HTML (or rectangles on a PDF page), copying goes through book.copy so the licence applies, and
// Bible references in the text move the pane's linked Bibles. A tab with no book shows a picker.

import type { Locator } from "./open";
import { DocHost, DocView } from "./view";
import { newCtx } from "./bookctx";
import { destroy, open, scrolling, show, wirePaging } from "./bookpaging";
import { grow } from "./bookscroll";
import { SpeechSource, SpeechUnit, blockUnits, stopIf } from "../readaloud";
import { stripHeadingNumber } from "../speechwords";
import { wireMarks } from "./bookmarks";
import { wireInk } from "./bookink";
import { wireLinks } from "./booklinks";
import { bookMenu, choose } from "./bookmenu";
import { trackReading } from "./bookreading";

export type { Anchor } from "./bookinfo";

export function bookDoc(host: DocHost): DocView {
    const c = newCtx(host);
    wirePaging(c);
    wireLinks(c);
    wireMarks(c);
    wireInk(c);
    const untrack = trackReading(c);
  const menu = bookMenu(c);

  // Read aloud: the paragraphs and headings of a text book, as shown. Pages: at the end of the section the next one is shown;
  // Scroll: the next one is loaded below. Each unit's key is its section and place in it, so reading carries on after the
  // last one read whichever sections are loaded. A PDF's pages are pictures, so it offers nothing.
  const lastSec = () => Number((c.text.lastElementChild as HTMLElement | null)?.dataset.sec);
  const speech: SpeechSource = {
    el: c.el,
    label: "this section",
    nothing: () => (c.book && !c.book.reflowable ? "Reading aloud works with books that flow as text. A PDF's pages are pictures, so there is no text to read." : "There is nothing here to read aloud."),
    units() {
      const out: SpeechUnit[] = [];
      if (!c.book?.reflowable) return out;
      for (const sec of c.text.children) {
        const n = Number((sec as HTMLElement).dataset.sec);
        blockUnits(sec, stripHeadingNumber).forEach((u, i) => out.push({ ...u, key: n * 1e6 + i }));
      }
      return out;
    },
    async more() {
      const b = c.book;
      if (!b?.reflowable) return false;
      if (scrolling(c)) {
        const last = lastSec();
        if (!last || last >= b.sections) return false;
        for (let t = 0; t < 30 && c.growing; t++) await new Promise((r) => setTimeout(r, 100));
        if (lastSec() === last) await grow(c, 1);
        return lastSec() > last;
      }
      for (let n = c.section + 1; n <= b.sections; n++) {
        await show(c, n, {});
        if (!c.alive || c.section !== n) return false;
        if (speech.units().length) return true;
      }
      return false;
    },
  };

const t = host.tab();
if (t.itemId) void open(c, { itemId: t.itemId, fileId: t.fileId, locator: t.locator as Locator | undefined, section: t.locator ? undefined : t.section, anchor: t.anchor, offset: t.offset });
else choose(c);
if (t.locator || t.anchor) queueMicrotask(() => host.update({ locator: undefined, anchor: undefined, offset: undefined }));

  return {
    el: c.el, placeBox: c.placeBox, menu, speech, focus: () => c.body.focus(),
    markScope: () => (c.book ? { kind: "item", itemId: c.book.item_id, title: c.book.title || "this book", section: c.section, unit: c.book.reflowable ? "section" : "page" } : null),
    destroy() {
      stopIf(speech);
      c.unwireMarks();
      c.unwireInk();
      untrack();
      destroy(c);
    },
  };
}
