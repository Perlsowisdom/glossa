// A fake Calibre content server for the real-app checks: the part of Calibre's content server that the Calibre plugin uses, shaped
// from Calibre's manual: the OPDS catalogue as OPDS 2 JSON (/opds, the catalogue's own search link, a list of all books), the
// /get/<FORMAT>/<id>/<library> downloads, and the viewer's highlight addresses. It listens on a free port of its own. The Calibre
// plugin talks to port 8080 (where a real Calibre may be running) or to an address typed in its card, so a check types this fake's
// address; a test never reaches a real Calibre.
//
//   requests(): every request, "METHOD path?query". forbidden(): requests that could change a book (anything but GET, or a POST
//   anywhere but the highlight address).
//   highlights(): what the viewer keeps for the Romans book. reset(): back to the start.

import { createServer } from "node:http";
import { epub } from "./fixtures.mjs";

const LIBRARY = "Library";

// The highlight Calibre's viewer has on the first paragraph of the first chapter of the e2e EPUB fixture
// ("The first words of chapter 1: all things work together for good."), as two paths inside the chapter.
const WORDS = "all things work together for good";
const START = 30; // the characters before it in that paragraph

function start() {
  const books = [
    { id: 1, title: "Lectures on Romans", author: "Martin Luther", files: { EPUB: epub("Lectures on Romans", { author: "Martin Luther" }) } },
    { id: 2, title: "The Bondage of the Will", author: "Martin Luther", files: { MOBI: Buffer.from("BOOKMOBI") } },
    { id: 3, title: "Institutes of the Christian Religion", author: "John Calvin", files: { EPUB: epub("Institutes of the Christian Religion", { author: "John Calvin" }), PDF: Buffer.from("%PDF-1.4\n%%EOF") } },
  ];
  const highlight = () => ({
    type: "highlight", uuid: "e2e-calibre-1", timestamp: "2026-01-02T03:04:05.000Z", highlighted_text: WORDS, notes: "Calibre note: Luther's comfort",
    start_cfi: `/4/4/1:${START}`, end_cfi: `/4/4/1:${START + WORDS.length}`, spine_name: "ch1.xhtml", spine_index: 0,
    style: { type: "builtin", kind: "color", which: "green" }, toc_family_titles: ["Chapter One"],
  });
  return { books, anns: { "1-EPUB": [highlight()] }, requests: [], highlight };
}

export async function startFakeCalibre() {
  let state = start();
  const json = (res, v) => { res.writeHead(200, { "Content-Type": "application/opds+json" }); res.end(JSON.stringify(v)); };
  const feed = (q) => ({
    metadata: { title: "Books" },
    publications: state.books.filter((b) => !q || `${b.title} ${b.author}`.toLowerCase().includes(q)).map((b) => ({
      metadata: { title: b.title, author: [{ name: b.author }], language: "en" },
      links: Object.keys(b.files).map((f) => ({ rel: "http://opds-spec.org/acquisition", href: `/get/${f}/${b.id}/${LIBRARY}`,
        type: { EPUB: "application/epub+zip", PDF: "application/pdf", MOBI: "application/x-mobipocket-ebook" }[f] })),
    })),
  });
  const handler = (req, res) => {
    const url = new URL(req.url, "http://x");
    state.requests.push(`${req.method} ${url.pathname}${url.search}`);
    const p = url.pathname;
    if (p === "/opds") {
      return json(res, { metadata: { title: "Calibre" }, links: [{ rel: "search", href: "/opds/search{?query}", type: "application/opds+json", templated: true }],
        navigation: [{ title: "All books", href: "/opds/navcatalog/allbooks", type: "application/opds+json" }] });
    }
    if (p === "/opds/navcatalog/allbooks") return json(res, feed(""));
    if (p === "/opds/search") return json(res, feed((url.searchParams.get("query") ?? "").toLowerCase()));
    const get = /^\/get\/([A-Z]+)\/(\d+)\//.exec(p);
    if (get) {
      const b = state.books.find((x) => x.id === Number(get[2]));
      const data = b?.files[get[1]];
      if (!data) { res.writeHead(404); return res.end(); }
      res.writeHead(200, { "Content-Type": "application/octet-stream" });
      return res.end(data);
    }
    const ann = /^\/book-(get|update)-annotations\/[^/]+\/([^/]+)$/.exec(p);
    if (ann && ann[1] === "get") return json(res, { highlight: state.anns[ann[2]] ?? [] });
    if (ann && req.method === "POST") {
      let body = "";
      req.on("data", (d) => (body += d));
      req.on("end", () => {
        const list = (state.anns[ann[2]] ??= []);
        for (const h of JSON.parse(body).highlight ?? []) {
          const i = list.findIndex((x) => x.uuid === h.uuid);
          if (i >= 0) list[i] = h; else list.push(h);
        }
        json(res, { ok: true });
      });
      return;
    }
    res.writeHead(404);
    res.end();
  };
  const srv = createServer(handler);
  await new Promise((ok, fail) => { srv.on("error", fail); srv.listen(0, "127.0.0.1", ok); });
  const port = srv.address().port;
  return {
    port,
    address: `127.0.0.1:${port}`,
    requests: () => [...state.requests],
    forget: () => { state.requests.length = 0; },
    forbidden: () => state.requests.filter((r) => !r.startsWith("GET ") && !r.startsWith("POST /book-update-annotations/")),
    highlights: (key = "1-EPUB") => [...(state.anns[key] ?? [])],
    reset: () => { state = start(); },
    close: () => new Promise((done) => { srv.closeAllConnections?.(); srv.close(() => done()); }),
  };
}
