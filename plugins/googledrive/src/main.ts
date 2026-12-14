// Google Drive as a Glossa sync plugin: Glossa's encrypted sync files live in a "Glossa Sync" folder in the person's own Drive,
// reached through the person's own Google client with the drive.file scope only (Glossa can see only the files it made). The plugin
// moves encrypted files by name; Glossa holds their contents and does all the encrypting, merging and checking. It never sees a token:
// glossa.net.fetch with auth: true signs each request. See ../README.md for how names map to Drive and what happens on a failure.

const ROOT = "Glossa Sync";
const FILES = "https://www.googleapis.com/drive/v3/files";
const UPLOAD = "https://www.googleapis.com/upload/drive/v3/files";
const FOLDER = "application/vnd.google-apps.folder";
// Drive's multipart upload is for 5 MB or less; a bigger file goes through a resumable upload sent in one request.
const MULTIPART_MAX = 5 * 1024 * 1024 - 64 * 1024;
// Folder ids are remembered for one sync run: a run is calls close together, so the cache is dropped after 2 quiet minutes.
const CACHE_MS = 2 * 60 * 1000;
const RETRIES = 3;

interface DriveFile {
  id: string;
  name: string;
  mimeType?: string;
  size?: string;
  createdTime?: string;
  modifiedTime?: string;
}

type Coded = Error & { plain: boolean; code?: string };

function fail(message: string, code?: string): never {
  const e = new Error(message) as Coded;
  e.plain = true;
  if (code) e.code = code;
  throw e;
}

// ---- talking to Drive ------------------------------------------------------------------------------------------------------

interface Send {
  json?: unknown;
  bytes?: SyncBytes;
  multipart?: FetchOptions["multipart"];
  headers?: Record<string, string>;
}

function reasonOf(r: FetchReply): { reason: string; message: string } {
  try {
    const e = JSON.parse(r.body).error;
    return { reason: String((e.errors && e.errors[0] && e.errors[0].reason) || e.status || ""), message: String(e.message || "") };
  } catch (_) {
    return { reason: "", message: "" };
  }
}

// What a Drive answer that is not a success means, in the words and codes Glossa expects.
function driveError(status: number, reason: string, message: string): never {
  if (status === 404) {
    const e = new Error("That file is not in your Google Drive.") as Coded & { fromDrive?: boolean };
    e.plain = true;
    e.code = "not_exist";
    e.fromDrive = true; // Drive itself said so: a folder we remembered may be gone
    throw e;
  }
  if (status === 403 && reason === "storageQuotaExceeded") fail("Your Google Drive is full.", "disk_full");
  if (status === 401) fail("Sign in to Google again.", "auth_expired");
  if (status === 429 || reason === "rateLimitExceeded" || reason === "userRateLimitExceeded") fail("Google asked Glossa to slow down. Try again in a minute.", "rate_limited");
  if (reason === "accessNotConfigured" || reason === "SERVICE_DISABLED") fail("The Google Drive API is not turned on for your Google client's project. Open “Setup guide” and check step 2.");
  if (status === 403) fail("Google would not let Glossa do that" + (message ? ": " + message.slice(0, 120) : ".") + " If you changed your client, sign in again.");
  fail("Google Drive answered with a problem" + (message ? ": " + message.slice(0, 120) : ` (${status}).`));
}

// A rate limit (429, or Google's 403 rateLimitExceeded) is waited out by Glossa itself (waitOnLimit); only a server error is asked again at once.
const retryable = (status: number) => status >= 500;

async function call(method: string, url: string, s: Send = {}): Promise<FetchReply> {
  const headers: Record<string, string> = { ...(s.headers || {}) };
  let body: string | undefined;
  if (s.json !== undefined) {
    body = JSON.stringify(s.json);
    headers["Content-Type"] = "application/json; charset=UTF-8";
  }
  for (let attempt = 0; ; attempt++) {
    // waitOnLimit: Glossa itself waits and asks again after a 429 or a 403 rate limit (a plugin has no timers).
    const r = await glossa.net.fetch(url, { method: method as FetchOptions["method"], headers, body, bodyBytes: s.bytes, multipart: s.multipart, auth: true, waitOnLimit: true });
    if (r.ok) return r;
    const { reason, message } = reasonOf(r);
    if (attempt < RETRIES && retryable(r.status)) continue;
    driveError(r.status, reason, message);
  }
}

const q = (s: string) => s.replace(/\\/g, "\\\\").replace(/'/g, "\\'");
const enc = encodeURIComponent;

async function query(where: string, fields: string): Promise<DriveFile[]> {
  const out: DriveFile[] = [];
  let token = "";
  do {
    const r = await call("GET", `${FILES}?q=${enc(where)}&fields=${enc("nextPageToken,files(" + fields + ")")}&pageSize=1000&spaces=drive${token ? "&pageToken=" + enc(token) : ""}`);
    const j = JSON.parse(r.body);
    out.push(...(j.files || []));
    token = j.nextPageToken || "";
  } while (token);
  return out;
}

// ---- the duplicate rule ----------------------------------------------------------------------------------------------------
// Drive lets two files, or two folders, share a name. Files: the newest wins (latest modifiedTime, then createdTime, then id).
// Folders: the oldest wins (earliest createdTime, then id), so every device settles on the same one. The others are left alone
// by reads and listings, and moved to the Drive bin by the next write to that name.

const stamp = (f: DriveFile, k: "modifiedTime" | "createdTime") => f[k] || "";
const newestFirst = (a: DriveFile, b: DriveFile) => (stamp(b, "modifiedTime") + stamp(b, "createdTime") + b.id).localeCompare(stamp(a, "modifiedTime") + stamp(a, "createdTime") + a.id);
const oldestFirst = (a: DriveFile, b: DriveFile) => (stamp(a, "createdTime") + a.id).localeCompare(stamp(b, "createdTime") + b.id);

const FIELDS = "id,name,mimeType,size,createdTime,modifiedTime";

async function findFolders(parent: string, name: string): Promise<DriveFile[]> {
  return (await query(`name='${q(name)}' and '${parent}' in parents and mimeType='${FOLDER}' and trashed=false`, FIELDS)).sort(oldestFirst);
}

async function findFiles(parent: string, name: string): Promise<DriveFile[]> {
  return (await query(`name='${q(name)}' and '${parent}' in parents and mimeType!='${FOLDER}' and trashed=false`, FIELDS)).sort(newestFirst);
}

// Never deletes for good: the Drive bin keeps it for 30 days. A file that is already gone is fine.
async function bin(id: string): Promise<void> {
  try {
    await call("PATCH", `${FILES}/${id}?fields=id`, { json: { trashed: true } });
  } catch (e) {
    if ((e as Coded).code !== "not_exist") throw e;
  }
}

// ---- names to folders ------------------------------------------------------------------------------------------------------

let cache: Record<string, string> = {};
let cacheAt = 0;

function freshCache() {
  const now = Date.now();
  if (now - cacheAt > CACHE_MS) cache = {};
  cacheAt = now;
}

const parts = (name: string) => name.split("/").filter((s) => s !== "");

async function makeFolder(parent: string, name: string): Promise<string> {
  const r = await call("POST", `${FILES}?fields=id`, { json: { name, mimeType: FOLDER, parents: [parent] } });
  const mine = JSON.parse(r.body).id as string;
  // Two devices may make the same folder at once: the oldest stays and the one just made goes to the bin.
  const all = await findFolders(parent, name);
  if (all.length && all[0].id !== mine) {
    await bin(mine);
    return all[0].id;
  }
  return mine;
}

// The Drive id of a folder below the sync root ("" is the root itself), or null when it is not there and create is false.
async function folderId(dir: string, create: boolean): Promise<string | null> {
  let parent = "root";
  let key = "";
  for (const seg of [ROOT, ...parts(dir)]) {
    key += "/" + seg;
    let id: string | undefined = cache[key];
    if (!id) {
      const found = await findFolders(parent, seg);
      if (found.length) id = found[0].id;
      else if (create) id = await makeFolder(parent, seg);
      else return null;
      cache[key] = id;
    }
    parent = id;
  }
  return parent;
}

const dirOf = (name: string) => parts(name).slice(0, -1).join("/");
const baseOf = (name: string) => parts(name).slice(-1)[0] || "";

// Runs fn, and once more with the remembered folders forgotten if Drive says a remembered folder is gone.
async function fresh<T>(fn: () => Promise<T>): Promise<T> {
  try {
    return await fn();
  } catch (e) {
    if (!(e as { fromDrive?: boolean }).fromDrive || !Object.keys(cache).length) throw e;
    cache = {};
    return await fn();
  }
}

// ---- the six calls ---------------------------------------------------------------------------------------------------------

async function list({ dir }: { dir: string }): Promise<SyncEntry[]> {
  return fresh(async () => {
    const id = await folderId(dir, false);
    if (!id) return [];
    const kids = await query(`'${id}' in parents and trashed=false`, FIELDS);
    const byName: Record<string, DriveFile> = {};
    for (const f of kids.sort(newestFirst)) {
      const have = byName[f.name];
      const folder = f.mimeType === FOLDER;
      if (!have) byName[f.name] = f;
      else if (folder && have.mimeType === FOLDER && oldestFirst(f, have) < 0) byName[f.name] = f; // a folder: the oldest
      // a file: the first seen is the newest
    }
    return Object.keys(byName).map((n) => ({ name: n, dir: byName[n].mimeType === FOLDER, size: Number(byName[n].size) || 0 }));
  });
}

async function read({ name }: { name: string }): Promise<SyncBytes> {
  return fresh(async () => {
    const parent = await folderId(dirOf(name), false);
    const file = parent ? (await findFiles(parent, baseOf(name)))[0] : undefined;
    if (!file) fail("There is no such file.", "not_exist");
    for (let attempt = 0; ; attempt++) {
      const r = await glossa.net.download(`${FILES}/${file.id}?alt=media`, { auth: true, waitOnLimit: true });
      if (r.ok && r.bytes) return r.bytes;
      if (attempt < RETRIES && r.status >= 500) continue;
      driveError(r.status, "", "");
    }
  });
}

async function upload(meta: Record<string, unknown>, data: SyncBytes): Promise<string> {
  const type = "application/octet-stream";
  if (data.size <= MULTIPART_MAX) {
    const r = await call("POST", `${UPLOAD}?uploadType=multipart&fields=id`, {
      multipart: { type: "related", parts: [{ headers: { "Content-Type": "application/json; charset=UTF-8" }, text: JSON.stringify(meta) }, { headers: { "Content-Type": type }, bytes: data }] },
    });
    return JSON.parse(r.body).id;
  }
  const start = await call("POST", `${UPLOAD}?uploadType=resumable&fields=id`, { json: meta, headers: { "X-Upload-Content-Type": type } });
  const where = start.headers["location"] || "";
  if (where.indexOf("https://www.googleapis.com/") !== 0) fail("Google Drive did not say where to send the file.");
  const r = await call("PUT", where, { bytes: data, headers: { "Content-Type": type } });
  return JSON.parse(r.body).id;
}

async function create({ name, data }: { name: string; data: SyncBytes }): Promise<void> {
  const base = baseOf(name);
  await fresh(async () => {
    const parent = (await folderId(dirOf(name), true)) as string;
    if ((await findFiles(parent, base)).length) fail("That file is already there.", "exists");
    const mine = await upload({ name: base, parents: [parent], mimeType: "application/octet-stream" }, data);
    // Two devices may make the same name at once: the first made stays, and the other says "exists" (and its file goes to the bin).
    const all = (await findFiles(parent, base)).sort(oldestFirst);
    if (all.length > 1 && all[0].id !== mine) {
      await bin(mine);
      fail("That file is already there.", "exists");
    }
  });
}

// The new name is given to the file that holds the new bytes, and only then is the old file at that name binned, so at every moment
// at least one file has the name: first both (the newest, the renamed one, wins), then one. No bytes are copied.
async function replace({ from, to }: { from: string; to: string }): Promise<void> {
  await fresh(async () => {
    const fromDir = await folderId(dirOf(from), false);
    const src = fromDir ? (await findFiles(fromDir, baseOf(from)))[0] : undefined;
    if (!src || !fromDir) fail("There is no such file.", "not_exist");
    const toDir = (await folderId(dirOf(to), true)) as string;
    const old = (await findFiles(toDir, baseOf(to))).filter((f) => f.id !== src.id);
    if (src.name !== baseOf(to) || fromDir !== toDir) {
      const move = fromDir !== toDir ? `&addParents=${toDir}&removeParents=${fromDir}` : "";
      // modifiedTime is set here so the renamed file is the newest, whatever Drive does to it on a rename.
      await call("PATCH", `${FILES}/${src.id}?fields=id${move}`, { json: { name: baseOf(to), modifiedTime: new Date().toISOString() } });
    }
    for (const f of old) await bin(f.id);
  });
}

async function remove({ name }: { name: string }): Promise<void> {
  await fresh(async () => {
    const parent = await folderId(dirOf(name), false);
    if (!parent) return;
    for (const f of await findFiles(parent, baseOf(name))) await bin(f.id);
  });
}

async function removeAll({ dir }: { dir: string }): Promise<void> {
  await fresh(async () => {
    const parent = await folderId(dirOf(dir), false);
    if (!parent) return;
    for (const f of await findFolders(parent, baseOf(dir))) await bin(f.id);
    const prefix = "/" + [ROOT, ...parts(dir)].join("/");
    for (const k of Object.keys(cache)) if (k === prefix || k.indexOf(prefix + "/") === 0) delete cache[k];
  });
}

// ---- the settings card -----------------------------------------------------------------------------------------------------

let lastSaved = "";

// Remembers the last thing that went wrong, in the words the person will read, and forgets it after a success.
async function note(message: string) {
  if (message === lastSaved) return;
  lastSaved = message;
  await glossa.settings.set("lastError", message);
}

const quiet = new Set(["not_exist", "exists"]);

function guard<A, T>(fn: (a: A) => Promise<T>): (a: A) => Promise<T> {
  return async (a: A) => {
    freshCache();
    try {
      const out = await fn(a);
      await note("");
      return out;
    } catch (e) {
      const c = e as Coded;
      if (!quiet.has(c.code || "")) await note(String(c.message || "Something went wrong with Google Drive."));
      throw e;
    }
  };
}

async function status(): Promise<StatusLine[]> {
  const out: StatusLine[] = [];
  const id = String((await glossa.settings.get("clientId")) || "").trim();
  const auth = await glossa.auth.status();
  if (!id) out.push({ text: "Paste your Google client ID and secret below. “Setup guide” shows how to make them.", tone: "warn" });
  else if (!auth.signedIn) out.push({ text: "Not signed in to Google. Press “Sign in to Google”.", tone: "warn" });
  else out.push({ text: `Signed in to Google. Glossa keeps its encrypted files in the “${ROOT}” folder in your Drive.`, tone: "ok" });
  const last = String((await glossa.settings.get("lastError")) || "");
  if (last) out.push({ text: last, tone: "problem" });
  return out;
}

const GUIDE = [
  "Open console.cloud.google.com in your web browser, sign in with the Google account whose Drive should hold Glossa's files, and make a new project. Any name will do, such as Glossa.",
  "In the menu choose APIs & Services, then Library, then Google Workspace. Press Google Drive API, then Enable.",
  "In the menu choose Google Auth platform and press Get started. Give the app a name (Glossa) and your email, choose the audience External, add your email as the contact, agree to the policy and press Create.",
  "Under Data Access press Add or Remove Scopes. Tick only the Google Drive API scope that ends in drive.file (it lets Glossa see only the files it makes). Save.",
  "Under Audience press Publish app, so the app is In production. If you leave it in Testing, Google ends your sign-in after 7 days and Glossa has to ask again every week.",
  "Under Clients press Create client. Choose the application type Desktop app, name it Glossa and press Create. Copy the client ID and the client secret into this card.",
  "Now press Sign in to Google. Google may say it has not verified the app. That is expected: the client is yours, and Google never reviewed it. Choose Advanced, then continue, then allow. Use the same client on your other devices.",
];

async function guide() {
  for (let i = 0; i < GUIDE.length; i++) {
    const a = await glossa.ui.dialog({
      title: `Setup guide, step ${i + 1} of ${GUIDE.length}`,
      intro: GUIDE[i],
      fields: [{ id: "done", type: "checkbox", label: "I have done this" }],
      ok: i + 1 < GUIDE.length ? "Next" : "Finish",
      cancel: "Close",
    });
    if (!a) return;
  }
}

glossa.register({
  ready: async () => (await glossa.auth.status()).signedIn,
  status,
  async button({ id }) {
    if (id === "guide") return guide();
    if (id === "signout") {
      await glossa.auth.signOut();
      await note("");
      glossa.ui.stateChanged();
      return;
    }
    if (id === "signin") {
      if (!String((await glossa.settings.get("clientId")) || "").trim()) fail("Paste your Google client ID first. “Setup guide” shows how to make one.");
      try {
        await glossa.auth.signIn({ offline: true });
      } catch (e) {
        await note(String((e as Error).message));
        throw e;
      }
      await note("");
      glossa.ui.stateChanged();
    }
  },
  list: guard(list),
  read: guard(read),
  create: guard(create),
  replace: guard(replace),
  remove: guard(remove),
  removeAll: guard(removeAll),
});
