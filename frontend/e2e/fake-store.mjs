// A fake plugin store for the store check in the real app: an index.json and the zip it lists, served on 127.0.0.1.
// The app is started with GLOSSA_STORE_INDEX_URL pointing here (see app.mjs), so a test never reaches GitHub. The zip is
// made from a plugin folder in this repository, stored without compression, and the index lists its real size and
// SHA-256, as the real store does.

import { createHash } from "node:crypto";
import { readFileSync, readdirSync } from "node:fs";
import { createServer } from "node:http";
import { join } from "node:path";
import { crc32 } from "node:zlib";

function zipFolder(dir) {
  const parts = [];
  const central = [];
  let offset = 0;
  for (const name of readdirSync(dir).sort()) {
    const data = readFileSync(join(dir, name));
    const n = Buffer.from(name);
    const crc = crc32(data);
    const head = Buffer.alloc(30);
    head.writeUInt32LE(0x04034b50, 0); head.writeUInt16LE(20, 4); head.writeUInt32LE(crc, 14);
    head.writeUInt32LE(data.length, 18); head.writeUInt32LE(data.length, 22); head.writeUInt16LE(n.length, 26);
    const cen = Buffer.alloc(46);
    cen.writeUInt32LE(0x02014b50, 0); cen.writeUInt16LE(20, 4); cen.writeUInt16LE(20, 6); cen.writeUInt32LE(crc, 16);
    cen.writeUInt32LE(data.length, 20); cen.writeUInt32LE(data.length, 24); cen.writeUInt16LE(n.length, 28); cen.writeUInt32LE(offset, 42);
    parts.push(head, n, data);
    central.push(cen, n);
    offset += head.length + n.length + data.length;
  }
  const cd = Buffer.concat(central);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0); end.writeUInt16LE(central.length / 2, 8); end.writeUInt16LE(central.length / 2, 10);
  end.writeUInt32LE(cd.length, 12); end.writeUInt32LE(offset, 16);
  return Buffer.concat([...parts, cd, end]);
}

// folders: plugin folders to list. Each becomes one entry, from its plugin.json.
export async function startFakeStore(folders) {
  const files = new Map();
  const entries = [];
  let base = "";
  const requests = [];
  for (const dir of folders) {
    const m = JSON.parse(readFileSync(join(dir, "plugin.json"), "utf8"));
    const zip = zipFolder(dir);
    files.set(`/dl/${m.id}-${m.version}.zip`, zip);
    entries.push({
      id: m.id, name: m.name, kind: m.kind, version: m.version, author: m.author, licence: m.licence, description: m.description,
      permissions: m.permissions ?? [], sha256: createHash("sha256").update(zip).digest("hex"), size: zip.length, minGlossa: m.minGlossa,
      _path: `/dl/${m.id}-${m.version}.zip`,
    });
  }
  const srv = createServer((req, res) => {
    const path = new URL(req.url, "http://x").pathname;
    requests.push(path);
    if (path === "/index.json") {
      res.writeHead(200, { "Content-Type": "application/json" });
      return res.end(JSON.stringify({ format: 1, plugins: entries.map(({ _path, ...e }) => ({ ...e, url: base + _path })) }));
    }
    if (files.has(path)) { res.writeHead(200, { "Content-Type": "application/zip" }); return res.end(files.get(path)); }
    res.writeHead(404);
    res.end();
  });
  await new Promise((ok) => srv.listen(0, "127.0.0.1", ok));
  base = `http://127.0.0.1:${srv.address().port}`;
  return {
    indexUrl: `${base}/index.json`,
    requests,
    asked: (prefix) => requests.filter((p) => p.startsWith(prefix)).length,
    reset() { requests.length = 0; },
    close: () => new Promise((ok) => { srv.closeAllConnections?.(); srv.close(ok); }),
  };
}
