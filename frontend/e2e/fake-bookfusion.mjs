// A fake BookFusion for the real-app checks: the part of BookFusion's API the BookFusion plugin uses, shaped only from
// docs/sources/bookfusion-api.md. The plugin keeps asking for www.bookfusion.com; the app is started with GLOSSA_PLUGIN_HOSTS so that one
// name goes to this server, and the real BookFusion is never reached. Sign-in: the code is approved after `pending` polls (default 0).
//
//   requests(): every request, "METHOD path". reset(): back to the start. forbidden(): a client id other than "glossa".

import { createServer } from "node:http";
import { epub } from "./fixtures.mjs";

export const TOKEN = "e2e-bookfusion-token";

function start() {
  const books = [
    { id: 7, title: "Lectures on Romans", authors: ["Martin Luther"], formats: ["epub"], file: epub("Lectures on Romans", { author: "Martin Luther" }) },
    { id: 8, title: "The Bondage of the Will", authors: ["Martin Luther"], formats: ["mobi"] },
    { id: 9, title: "Institutes of the Christian Religion", authors: ["John Calvin"], formats: ["epub", "pdf"], file: epub("Institutes of the Christian Religion", { author: "John Calvin" }) },
  ];
  return { books, requests: [], clients: [], polls: 0, pending: 0 };
}

export async function startFakeBookFusion() {
  let state = start();
  const json = (res, status, v, headers = {}) => { res.writeHead(status, { "Content-Type": "application/json", ...headers }); res.end(v === undefined ? "" : JSON.stringify(v)); };
  const handler = (req, res) => {
    const url = new URL(req.url, "http://x");
    const p = url.pathname;
    state.requests.push(`${req.method} ${p}`);
    let raw = "";
    req.on("data", (d) => (raw += d));
    req.on("end", () => {
      let body = {};
      try { body = raw ? JSON.parse(raw) : {}; } catch { /* not JSON */ }
      if (p === "/api/user/auth/device") {
        state.clients.push(body.client_id);
        return json(res, 200, { device_code: "dev-e2e", user_code: "ABCD-EFGH", verification_uri: "https://www.bookfusion.com/device", interval: 0, expires_in: 600 });
      }
      if (p === "/api/user/auth/token") {
        state.polls++;
        if (state.pending > 0) { state.pending--; return json(res, 400, { error: "authorization_pending" }); }
        return json(res, 200, { access_token: TOKEN, token_type: "Bearer", user: { email: "reader@example.com" } });
      }
      const file = /^\/files\/(\d+)\./.exec(p);
      if (file) {
        const b = state.books.find((x) => x.id === Number(file[1]));
        if (!b?.file) { res.writeHead(404); return res.end(); }
        res.writeHead(200, { "Content-Type": "application/octet-stream" });
        return res.end(b.file);
      }
      if (req.headers.authorization !== `Bearer ${TOKEN}`) return json(res, 401, { error: "unauthorized" });
      if (p === "/api/user/books/search") {
        const q = String(body.query ?? "").toLowerCase();
        const list = state.books.filter((b) => !q || `${b.title} ${b.authors.join(" ")}`.toLowerCase().includes(q))
          .map((b) => ({ id: b.id, title: b.title, authors: b.authors, format: b.formats.join(","), formats: b.formats, language: "en" }));
        return json(res, 200, list, { "current-page": "1", "current-per-page": "20", "total-count": String(list.length) });
      }
      const dl = /^\/api\/user\/books\/(\d+)\/download$/.exec(p);
      if (dl) return json(res, 200, { url: `https://www.bookfusion.com/files/${dl[1]}.${body.content_type ?? "epub"}` });
      if (/\/reading_position$/.test(p)) return req.method === "GET" ? json(res, 404, { error: "not_found" }) : json(res, 200, body);
      if (p === "/api/user/highlights/search") return json(res, 200, []);
      if (p === "/api/user/reading/track") return json(res, 200, {});
      json(res, 404, { error: "not_found" });
    });
  };
  const srv = createServer(handler);
  await new Promise((ok, fail) => { srv.on("error", fail); srv.listen(0, "127.0.0.1", ok); });
  const port = srv.address().port;
  return {
    port,
    url: `http://127.0.0.1:${port}`,
    host: `127.0.0.1:${port}`,
    requests: () => [...state.requests],
    clients: () => [...state.clients],
    forbidden: () => state.clients.filter((c) => c !== "glossa"),
    setPending: (n) => { state.pending = n; },
    reset: () => { state = start(); },
    close: () => new Promise((done) => { srv.closeAllConnections?.(); srv.close(() => done()); }),
  };
}
