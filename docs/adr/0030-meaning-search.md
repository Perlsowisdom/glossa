# 0030: Meaning search: optional small models from Glossa's releases, and a graph of open Bible data, all on this computer

Status: Accepted, 19 December 2026. The user's words, choosing what search should forgive: misspellings, word forms and meaning. On how:
"It is possible to create a semantic graph similar to how Any does it for this search?", "if a small neural network, like less than
50mb could be used, that'd be great!", "Can we offer folks to download only the potion base search, or the potion base + MiniLM
search?" and, for where the models come from, "Glossa's GitHub releases".

## Context

Word search (ADR 0006, and package `fuzzy` for word forms and misspellings) finds only passages that use the words typed, or forms of
them. A search for "God keeps his promises" should also find passages about faithfulness that never use those words. It must run on
this computer, phones included (ADR 0008), and add no network use beyond what the person asks for (ADR 0009).

## Decision

Meaning results show as "Related in meaning", after the word matches, in search, the related-passages panel, related notes and the
assistant's lookups. They come from two parts that share one store of fingerprints, so no feature repeats another's work.

**1. A meaning graph, always on, no model.** Glossa follows links between things it already holds:

- words typed to the original-language words whose lexicon glosses use them (Strong's numbers in the installed lexicons);
- those words to every verse tagged with them, in every tagged Bible, whatever the translation says;
- verses one step on through OpenBible.info's cross-references (CC BY), when installed;
- verses to the person's notes on them and the library books that cite them (`search.refs`).

The graph is worked out when a search runs, from what is installed; it stores nothing.

**2. Optional models, in three levels.** Settings → Search, and a one-line offer in the search dropdown, let the person choose:

| Level | Models | Download | Use |
|---|---|---|---|
| Off (default) | none | none | word search and the graph |
| Quick | Model2Vec `potion-base-8M` (MinishLab, MIT; distilled from BAAI `bge-base-en-v1.5`, MIT) | about 8 MB | a static model: a passage's fingerprint is the average of its WordPiece tokens' vectors (256 numbers), so it costs a table lookup and a sum |
| Better | Quick, plus `all-MiniLM-L6-v2` (sentence-transformers, Apache-2.0) | about 23 MB more | a six-layer transformer (384 numbers) that re-ranks the best candidates |

- **Where from.** The models are downloaded only when the person chooses a level, from a release of Glossa's own GitHub repository
  (`models-1`), as 8-bit copies (one scale per row) made from pinned revisions of the originals by a converter in the repository. Each file
  is checked against a SHA-256 written into Glossa before it is used, and stored in the data folder; choosing Off deletes it. This is a
  network feature named here under ADR 0009: it sends nothing but the file request, and `docs/privacy.md` lists it.
- **How it runs.** In Go, with no AI runtime, native library or cgo: WordPiece tokenizing, then the static average, or MiniLM's
  forward pass with 8-bit weights on every core.
- **What is fingerprinted.**
  - Bibles: one English Bible, chosen automatically and changeable, whose verse fingerprints serve every installed translation through
    shared verse IDs. A few minutes with MiniLM, seconds with Quick.
  - Notes: when written or changed.
  - Library books: the Quick model while a folder is indexed for word search, in the same pass over the text. MiniLM only re-ranks
    the best hundred candidates of a search and keeps each fingerprint it makes, so its work grows with what is searched, not with the
    size of the library.
  - Heavy work waits while the computer is on battery.
- **Where fingerprints live.** A cache apart from `library.db` (never logged or synced), in the data folder under `meaning/`, keyed by
  model and text, so a changed passage or a new model version is simply fingerprinted again.
- The models read English only; other languages are reached through the graph.

**What it is built from.** Model2Vec's published method and model cards, the BERT and sentence-transformers papers and model cards,
SQLite, and the open datasets already listed in Glossa. The graph idea follows linked-notes apps in general. No code is taken from
another app, and nothing from Logos.

## Consequences

- `search.meaning` is a new command (CLI, MCP, the app): words in, passages and notes out, best first, each with why it was found
  ("similar in meaning", "uses ἀγάπη, G26", "cross-reference of John 3:16"). `meaning.level` and `meaning.set_level` read and set the
  level.
- Publishing the `models-1` release is done by the coordinator, once the user says so; until then the download is tested against a
  local fake server.
- A better model can replace these later as `models-2`; the cache is rebuilt when the model changes.
