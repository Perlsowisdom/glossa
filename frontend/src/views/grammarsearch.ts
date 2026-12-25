// The Greek and Hebrew grammar tab of Search: words by dictionary form and parsing (bible.grammar). The lists follow
// the language chosen, so only the grammar that language has is offered.

import { Message, paramEnum, run } from "../api";
import { clear, field, h, select } from "../dom";
import { markSegments } from "../helpers";

type Language = "greek" | "hebrew";

interface GrammarResult {
  words: number;
  verses: number;
  books: { book: string; name: string; words: number }[];
  hits: { module: string; ref: string; text: string; snippet?: string; words: { word: string; lemma?: string; gloss?: string; parsing?: string }[] }[];
}

// The questions in the order they are asked; a language without one does not show it.
const FIELDS: { param: string; label: string; only?: Language }[] = [
  { param: "pos", label: "Part of speech" },
  { param: "stem", label: "Stem", only: "hebrew" },
  { param: "form", label: "Verb form", only: "hebrew" },
  { param: "tense", label: "Tense", only: "greek" },
  { param: "voice", label: "Voice", only: "greek" },
  { param: "mood", label: "Mood", only: "greek" },
  { param: "case", label: "Case", only: "greek" },
  { param: "person", label: "Person" },
  { param: "gender", label: "Gender" },
  { param: "number", label: "Number" },
  { param: "state", label: "State", only: "hebrew" },
];

export function grammarPanel(open: (ref: string, module: string) => void) {
  const msg = new Message();
  const language = select([["greek", "Greek"], ["hebrew", "Hebrew and Aramaic"]], "greek");
  const word = h("input", { type: "search", autocomplete: "off", dir: "auto" });
  const within = h("input", { type: "text", placeholder: "e.g. John, or Rom–Gal", autocomplete: "off" });
  const lists = FIELDS.map((f) => {
    const list = select([["", "Any"]], "");
    void paramEnum("bible.grammar", f.param).then((vs) => vs.forEach((v) => list.append(h("option", { value: v }, v))));
    return { ...f, list, el: field(f.label, list) };
  });
  const count = h("p", { class: "hint", role: "status", "aria-live": "polite" });
  const books = h("div", { class: "row grammar-books", role: "group", "aria-label": "Matches by book" });
  const results = h("ol", { class: "results" });
  const form = h("form", { class: "card", role: "search", "aria-label": "Search by grammar" },
    h("div", { class: "grid3" },
      field("Language", language),
      field("Word", word, "Optional: the dictionary form, or a Strong's number"),
      field("Only in", within, "Optional reference range")),
    h("div", { class: "grid3" }, lists.map((l) => l.el)),
    h("div", { class: "row" }, h("button", { type: "submit", class: "primary" }, "Find")));

  function show() {
    const hebrew = language.value === "hebrew";
    word.placeholder = hebrew ? "e.g. ברא or H1254" : "e.g. ἀγαπάω or G25";
    for (const l of lists) {
      l.el.hidden = !!l.only && l.only !== language.value;
      if (l.el.hidden) l.list.value = "";
    }
  }
  language.addEventListener("change", show);
  show();
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    void find();
  });

  async function find() {
    const p: Record<string, unknown> = {};
    if (word.value.trim()) p.word = word.value.trim();
    if (within.value.trim()) p.ref = within.value.trim();
    for (const l of lists) if (l.list.value) p[l.param] = l.list.value;
    clear(books);
    clear(results);
    if (!p.word && !lists.some((l) => l.list.value)) return void (count.textContent = "Type a word or choose some grammar.");
    // With nothing that belongs to one language, only the chosen testament is searched.
    if (!p.ref) p.ref = language.value === "hebrew" ? "Gen–Mal" : "Matt–Rev";
    count.textContent = "Searching…";
    const res = await msg.attempt(() => run<GrammarResult>("bible.grammar", p));
    if (!res) return void (count.textContent = "");
    count.textContent = res.words === 0 ? "No matches."
      : `${res.words} ${res.words === 1 ? "word" : "words"} in ${res.verses} ${res.verses === 1 ? "verse" : "verses"}` +
        (res.hits.length < res.verses ? ` (showing the first ${res.hits.length})` : "") + ".";
    clear(books, res.books.map((b) => {
      const chip = h("button", { type: "button", class: "badge", title: `Search only in ${b.name}` }, `${b.name} ${b.words}`);
      chip.addEventListener("click", () => {
        within.value = b.name;
        void find();
      });
      return chip;
    }));
    clear(results, res.hits.map((hit) => {
      const link = h("button", { type: "button", class: "link" }, hit.ref);
      link.addEventListener("click", () => open(hit.ref, hit.module));
      return h("li", {},
        h("div", { class: "row" }, link),
        h("p", { dir: "auto" }, markSegments(hit.snippet || hit.text).map((s) => (s.mark ? h("mark", {}, s.text) : s.text))),
        hit.words.map((w) => h("p", { class: "hint" },
          h("bdi", {}, w.word), " · ", h("bdi", {}, w.lemma ?? ""), w.gloss ? ` “${w.gloss}”` : "", w.parsing ? ` · ${w.parsing}` : "")));
    }));
  }

  return { el: h("div", {}, h("p", { class: "hint" }, "Finds words by their grammar in the Hebrew and Greek texts you have installed (under Bibles)."), form, msg.el, count, books, results), focus: () => word.focus() };
}
