// A fake Any for the real-app checks: the part of the Any app's own API that the Any plugin uses (/v1/spaces,
// types and their properties, objects/query, search, objects, the Markdown of a page, a page's type and property
// values, and /v1/health for the account id), shaped from the description the Any app publishes about itself
// (Any API 1.0). It listens on a free port of its own. The Any plugin only talks to the usual ports (31310 and
// 31009, which a real Any may be using) or to an address typed in its card, so a check types this fake's address
// and sets the plugin's usual addresses to none (see helpers.reset and any.e2e.mjs); a test never reaches the
// real Any app.
//
//   account: the id of the account open in it (GET /v1/health); change it to be a different Any.
//   edit(): changes a page the way the person would inside Any. setVal(): changes a property value.
//   refuse: when true it answers 401 to everything, like an Any that refuses Glossa.
//   bin(): puts a page in the bin.
//   pause()/resume(): Any quits and starts again on the same port.
//   rejectProps: a reason; every property write is then refused with it (on a 200).
//   forbidden(): any request the plugin must never make (a delete, a sign-in or shut-down, access, invites,
//   accounts, a write to a type, property, part or dataset definition, or a write it is not meant to make).

import { createServer } from "node:http";

export const PAGE_TYPE = "bafy-page-type";
export const SERMON_TYPE = "bafy-sermon-type";
export const TASK_TYPE = "bafy-task-type";

// The properties of the two supertags the fake has, in the shapes the description gives.
const PROPS = {
  [SERMON_TYPE]: [
    { id: "p-passages", name: "Passages", kind: "string", scope: "synced" },
    { id: "p-topics", name: "Topics", kind: "array", items: { kind: "string" }, xFormat: { options: [{ id: "o-faith", name: "Faith" }, { id: "o-hope", name: "Hope" }] } },
    { id: "p-preached", name: "Preached", kind: "datetime" },
    { id: "p-words", name: "Words", kind: "number" },
    { id: "p-done", name: "Done", kind: "boolean" },
  ],
  [TASK_TYPE]: [
    { id: "t-title", name: "Task title", kind: "string" },
    { id: "t-free", name: "Labels", kind: "array", items: { kind: "string" } },
  ],
};

const ALLOWED_WRITES = [
  /^\/v1\/spaces\/[^/]+\/objects\/[^/]+\/editor\/editor_blocks\/markdown$/,
  /^\/v1\/spaces\/[^/]+\/objects$/,
  /^\/v1\/spaces\/[^/]+\/objects\/query$/,
  /^\/v1\/spaces\/[^/]+\/search$/,
  /^\/v1\/spaces\/[^/]+\/properties\/[^/]+\/type\/[^/]+$/,
  /^\/v1\/spaces\/[^/]+\/properties\/[^/]+\/set\/[^/]+$/,
];
const NEVER = /\/auth|\/shutdown|\/acl\/|\/invite|\/account|\/delete-records|\/guest-key|\/members|\/devices|\/bundles|\/local|\/processes|\/identities/;
const DEFINITION = /^\/v1\/spaces\/[^/]+\/(types|collections)(\/|$)|\/datasets|\/parts|\/indexes/;

// why says why a request must never be made, or "".
export function why(method, path) {
  if (method === "DELETE") return "a delete";
  if (NEVER.test(path)) return "a sign-in, shut-down, access, invite or account address";
  if (method === "GET") return "";
  if (DEFINITION.test(path)) return "a write to a type, property, part or dataset definition";
  return ALLOWED_WRITES.some((re) => re.test(path)) ? "" : "a write the Any plugin is not meant to make";
}

export async function startFakeAny() {
  const state = { objs: new Map(), requests: [], rev: 0, next: 0, refuse: false, account: "e2e-account-1", conflictNext: false, rejectProps: "" };
  const touch = (o) => { o.rev = ++state.rev; o.version += 1; };
  const add = (space, name, markdown) => {
    const o = { id: `obj-${++state.next}`, space, name, markdown, rev: 0, version: 0, binned: false, type: "", vals: {} };
    touch(o);
    state.objs.set(o.id, o);
    return o;
  };
  // Shaped like the real Any app's rows: times are {"$date": …}; a binned page carries a top-level "bin".
  const record = (o) => ({
    id: o.id, any: { name: o.name, type: o.type || PAGE_TYPE, collections: [] }, modifiedAt: { $date: new Date(1700000000000 + o.rev).toISOString() },
    ...(o.binned ? { bin: { movedAt: { $date: "2026-11-28T00:00:00Z" }, movedBy: "someone" } } : {}),
    ...Object.fromEntries(Object.entries(o.vals).map(([k, v]) => [k, { ...v }])),
  });
  const bad = (r) => { const i = r.indexOf(" "); return why(r.slice(0, i), r.slice(i + 1)); };

  const handler = (req, res) => {
    const url = new URL(req.url, "http://x");
    const path = url.pathname;
    state.requests.push(`${req.method} ${path}`);
    let raw = "";
    req.on("data", (c) => { raw += c; });
    req.on("end", () => {
      const send = (code, body) => { res.writeHead(code, { "Content-Type": "application/json" }); res.end(JSON.stringify(body)); };
      const err = (code, ecode, message) => send(code, { error: { code: ecode, message } });
      const body = raw ? JSON.parse(raw) : {};
      if (why(req.method, path)) return err(405, "method.not_allowed", "Glossa must never call this");
      if (state.refuse) return err(401, "auth.required", "unauthorized");
      if (path === "/v1/health") return send(200, { status: "ok", version: "1.0", account: state.account });
      const seg = path.split("/").filter(Boolean); // v1 spaces {space} ...
      const inSpace = (list) => list.filter((o) => o.space === seg[2]);
      if (path === "/v1/spaces" && req.method === "GET") {
        return send(200, { spaces: [
          { id: "space-study", name: "Study", type: "space", spaceType: "personal", status: "active" },
          { id: "space-church", name: "Church", type: "space", spaceType: "shared", status: "active" }] });
      }
      if (seg[3] === "types" && seg.length === 4 && req.method === "GET") {
        return send(200, { types: [
          { id: "any", name: "Any", xKey: "any", builtIn: true }, { id: "spaceIndex", name: "Space Index", xKey: "spaceIndex", builtIn: true },
          { id: "type", name: "Type", xKey: "type", builtIn: true }, { id: "collection", name: "Collection", xKey: "collection", builtIn: true },
          { id: "bafy-note-type", name: "Note", xKey: "note", builtIn: true }, { id: PAGE_TYPE, name: "Page", xKey: "page", builtIn: true },
          { id: SERMON_TYPE, name: "Sermon notes", xKey: "sermon_notes" }, { id: TASK_TYPE, name: "Task", xKey: "task" }] });
      }
      if (seg[3] === "types" && seg[5] === "properties" && seg.length === 6 && req.method === "GET") {
        if (!PROPS[seg[4]]) return err(404, "type.not_found", "no such type");
        return send(200, { properties: PROPS[seg[4]] });
      }
      if (seg[3] === "objects" && seg[4] === "query" && req.method === "POST") {
        const want = body.filter?.["any.type"];
        const list = inSpace([...state.objs.values()]).filter((o) => !want || want === (o.type || PAGE_TYPE)).sort((a, b) => b.rev - a.rev);
        const off = body.offset ?? 0;
        const lim = body.limit || 100;
        return send(200, { records: list.slice(off, off + lim).map(record), total: list.length, hasNext: off + lim < list.length });
      }
      if (seg[3] === "search" && req.method === "POST") {
        if (!body.query) return err(400, "request.missing_field", "query is required");
        const q = body.query.toLowerCase();
        const want = body.filter?.["any.type"];
        const list = inSpace([...state.objs.values()]).filter((o) => (!want || want === (o.type || PAGE_TYPE)) && `${o.name} ${o.markdown}`.toLowerCase().includes(q));
        return send(200, { hits: list.map((o) => ({ objectId: o.id, dataset: "editor_blocks", data: o.markdown.slice(0, 80), score: 1 })), mode: "hybrid" });
      }
      if (seg[3] === "objects" && seg.length === 4 && req.method === "POST") {
        const name = body.initialProperties?.any?.name;
        if (![PAGE_TYPE, SERMON_TYPE, TASK_TYPE].includes(body.type) || !name) return err(400, "request.invalid_field", "type and initialProperties.any.name are required");
        const o = add(seg[2], name, "");
        if (body.type !== PAGE_TYPE) o.type = body.type;
        const rejections = [];
        for (const [owner, vals] of Object.entries(body.initialProperties)) {
          if (owner === "any") continue;
          for (const [pid, v] of Object.entries(vals)) {
            if (state.rejectProps) { rejections.push({ opIndex: 0, reason: state.rejectProps }); continue; }
            (o.vals[owner] ??= {})[pid] = v;
          }
        }
        return send(201, { objectId: o.id, rejections });
      }
      if (seg[3] === "properties" && seg[4] && req.method === "POST") {
        const o = state.objs.get(seg[4]);
        if (!o || o.space !== seg[2]) return err(404, "object.not_found", "no such object");
        if (seg[5] === "type") { o.type = seg[6] === PAGE_TYPE ? "" : seg[6]; touch(o); return send(200, { changeId: "c1", rejections: [] }); }
        if (seg[5] === "set") {
          const rej = [];
          const patch = body.patch ?? {};
          const keys = Object.keys(patch).sort();
          if (seg[6] === "any") {
            keys.forEach((k, i) => { if (k === "name" && !state.rejectProps) o.name = patch[k]; else rej.push({ opIndex: i, reason: "the name cannot be changed here" }); });
          } else {
            const known = new Set((PROPS[seg[6]] ?? []).map((d) => d.id));
            keys.forEach((k, i) => {
              if (state.rejectProps) rej.push({ opIndex: i, reason: state.rejectProps });
              else if (!known.has(k)) rej.push({ opIndex: i, reason: "no such property" });
              else (o.vals[seg[6]] ??= {})[k] = patch[k];
            });
          }
          touch(o);
          return send(200, { changeId: "c3", rejections: rej });
        }
      }
      if (seg[3] === "objects" && seg[4]) {
        const o = state.objs.get(seg[4]);
        if (!o || o.space !== seg[2]) return err(404, "object.not_found", "no such object");
        if (seg.length === 5 && req.method === "GET") return send(200, { objectId: o.id, record: record(o) });
        if (seg[5] === "editor" && seg[6] === "editor_blocks" && seg[7] === "markdown") {
          if (req.method === "GET") return send(200, { content: o.markdown, version: `v${o.version}` });
          if (req.method === "PUT") {
            if (state.conflictNext || (body.ifVersion && body.ifVersion !== `v${o.version}`)) {
              state.conflictNext = false;
              return err(409, "markdown.conflict", "the page changed");
            }
            o.markdown = body.content ?? "";
            touch(o);
            return send(200, { version: `v${o.version}`, unchanged: 0 });
          }
        }
      }
      err(404, "route.not_found", `no route ${path}`);
    });
  };

  const srv = createServer(handler);
  await new Promise((ok, fail) => { srv.on("error", fail); srv.listen(0, "127.0.0.1", ok); });
  const port = srv.address().port;
  return {
    url: `http://127.0.0.1:${port}`,
    address: `127.0.0.1:${port}`,
    port,
    // seed puts a page in a space and returns its id. A type (a supertag's id) makes it a page of that supertag.
    seed: (space, name, markdown, type = "") => { const o = add(space, name, markdown); o.type = type; return o.id; },
    // edit changes a page as the person would inside Any.
    edit: (id, name, markdown) => { const o = state.objs.get(id); o.name = name; o.markdown = markdown; touch(o); },
    // setVal changes a property value as the person would inside Any.
    setVal: (id, owner, prop, v) => { const o = state.objs.get(id); (o.vals[owner] ??= {})[prop] = v; touch(o); },
    bin: (id) => { state.objs.get(id).binned = true; },
    pages: () => [...state.objs.values()].map((o) => ({ ...o })),
    set refuse(v) { state.refuse = !!v; },
    set rejectProps(v) { state.rejectProps = v || ""; },
    get account() { return state.account; },
    set account(v) { state.account = v; },
    set conflictNext(v) { state.conflictNext = !!v; },
    pause: () => new Promise((done) => { srv.closeAllConnections?.(); srv.close(() => done()); }),
    resume: () => new Promise((ok, fail) => { srv.once("error", fail); srv.listen(port, "127.0.0.1", ok); }),
    requests: () => [...state.requests],
    forbidden: () => state.requests.filter(bad),
    forget: () => { state.requests.length = 0; },
    reset: () => { state.objs.clear(); state.requests.length = 0; state.refuse = false; state.account = "e2e-account-1"; state.conflictNext = false; state.rejectProps = ""; },
    close: () => new Promise((done) => { srv.closeAllConnections?.(); srv.close(() => done()); }),
  };
}
