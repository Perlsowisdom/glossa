// Matching a Readwise source to a library book is deliberately strict. Both the title and the authors must agree after plain
// tidying (letter case, accents, punctuation, a leading "The", "A" or "An", "Last, First" against "First Last", the part of a
// title after a colon). Nothing fuzzier: no spelling guesses, no initials against full names, no matching on the title alone.
// When two library books match, none is chosen.

const LETTER = /\p{L}/u;
const DIGIT = /\p{Nd}/u;
const MARK = /\p{Mn}/u;

// fold lower-cases, removes accents and turns every run of anything but letters and digits into one space.
export function fold(input: string): string {
  const s = input.split("&").join(" and ").split("'").join("").split("’").join("").normalize("NFD");
  let out = "";
  let space = true;
  for (const ch of s) {
    if (MARK.test(ch)) continue;
    if (LETTER.test(ch) || DIGIT.test(ch)) {
      out += ch.toLowerCase();
      space = false;
    } else if (!space) {
      out += " ";
      space = true;
    }
  }
  return out.trim();
}

const ARTICLES = ["the ", "a ", "an "];

// titleParts splits a title into its main part (without a leading article) and its subtitle.
export function titleParts(title: string): { main: string; sub: string } {
  const i = title.indexOf(":");
  let main = fold(i < 0 ? title : title.slice(0, i));
  const sub = fold(i < 0 ? "" : title.slice(i + 1));
  for (const a of ARTICLES) {
    if (main.startsWith(a) && main.length > a.length) {
      main = main.slice(a.length);
      break;
    }
  }
  return { main, sub };
}

const fields = (s: string) => s.split(/\s+/).filter(Boolean);

// splitCommas reads one segment: "Last, First" is one name written backwards, "A, B" is two names.
function splitCommas(seg: string): string[] {
  const parts = seg.split(",");
  if (parts.length === 2 && fields(parts[0]).length === 1 && parts[1].trim() !== "") return [parts[1].trim() + " " + parts[0].trim()];
  return parts;
}

// authorKeys turns an author line into the sorted, folded names it holds. "Lewis, C. S." and "C. S. Lewis" give the same key;
// "A and B", "A & B" and "A; B" give two.
export function authorKeys(line: string): string[] {
  const l = line.split(" & ").join(";").split(" and ").join(";");
  const names: string[] = [];
  for (const seg of l.split(";")) names.push(...splitCommas(seg));
  const set = new Set<string>();
  for (const n of names) {
    const k = fold(n);
    if (k) set.add(k);
  }
  return [...set].sort();
}

interface LibBook { id: string; sub: string; authors: string }

// Matcher finds the library book a source belongs to. It reads the titles and authors of the library's books, nothing else.
export class Matcher {
  private byTitle = new Map<string, LibBook[]>();
  books = 0;

  static async load(): Promise<Matcher> {
    const m = new Matcher();
    for (let offset = 0; ; offset += 1000) {
      const page = await glossa.items.books({ limit: 1000, offset });
      for (const b of page) {
        const { main, sub: ts } = titleParts(b.title);
        const sub = ts || fold(b.subtitle || "");
        const names: string[] = [];
        for (const a of b.authors || []) names.push(...splitCommas(a));
        const keys = authorKeys(names.join(";"));
        if (!main || !keys.length) continue;
        const list = m.byTitle.get(main) || [];
        list.push({ id: b.id, sub, authors: keys.join("|") });
        m.byTitle.set(main, list);
        m.books++;
      }
      if (page.length < 1000) break;
    }
    return m;
  }

  // match returns the one library book the source belongs to. ambiguous is true when several fit, and then no book is returned.
  match(title: string, author: string): { id: string; ambiguous: boolean } {
    const { main, sub } = titleParts(title);
    const keys = authorKeys(author);
    if (!main || !keys.length) return { id: "", ambiguous: false };
    const want = keys.join("|");
    const found: string[] = [];
    for (const b of this.byTitle.get(main) || []) {
      if (b.authors !== want) continue;
      if (b.sub && sub && b.sub !== sub) continue; // two different subtitles: different books
      found.push(b.id);
    }
    if (found.length === 1) return { id: found[0], ambiguous: false };
    return { id: "", ambiguous: found.length > 1 };
  }
}
