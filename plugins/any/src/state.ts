// Finding Any, pairing with it, and the settings this plugin keeps.

import { AnyError, Client, Space, fail, probe } from "./api";

// Where Glossa looks for Any when no address is typed: Any's own usual ports on this computer.
export const USUAL = ["127.0.0.1:31310", "127.0.0.1:31009"];

export interface Paired { paired: boolean; account?: string }
export interface Choice { map: Record<string, string>; name?: string }
export interface SpaceChoices { last?: string; types: Record<string, Choice> }
export type Choices = Record<string, SpaceChoices>;

export const get = <T>(key: string): Promise<T | null> => glossa.settings.get(key) as Promise<T | null>;
export const put = (key: string, value: unknown): Promise<void> => glossa.settings.set(key, value);

export async function isPaired(): Promise<boolean> {
  const p = await get<Paired>("paired");
  return !!p && p.paired === true;
}

// forgetPairing clears the pairing and the chosen space. The links to pages are kept, so pairing again finds the
// same pages.
export async function forgetPairing(): Promise<void> {
  await put("paired", { paired: false });
  await put("space", null);
}

export interface Found { client: Client; status: number; account: string; address: string }

// find looks for the Any app. An address typed in the card is tried alone. Otherwise the address found last
// time goes first, then each usual one in order; the one that answers is remembered for next time.
export async function find(): Promise<Found> {
  const typed = await get<string>("address");
  const key = (await glossa.secret.get()) || "";
  let tries: string[];
  let remember = false;
  const last = (await get<string>("found")) || "";
  if (typed) {
    tries = [typed];
  } else {
    remember = true;
    const usual = (await get<string[]>("candidates")) || USUAL;
    tries = last ? [last, ...usual.filter((u) => u !== last)] : usual.slice();
  }
  for (const addr of tries) {
    const root = "http://" + addr;
    const status = await probe(root);
    if (!status) continue;
    if (remember && addr !== last) await put("found", addr);
    const cl = new Client(root, key);
    let account = "";
    if (status === 200) {
      try {
        account = await new Client(root, "").health();
      } catch (e) {
        /* an answer with no account gives "" */
      }
    }
    return { client: cl, status, account, address: addr };
  }
  throw fail("notRunning");
}

// gate is the one place that says whether Glossa may use the Any it found: it must be paired, and with the
// account that is open now. A different account undoes the pairing.
export async function gate(account: string): Promise<void> {
  const p = await get<Paired>("paired");
  if (!p || p.paired !== true) throw fail("notPaired");
  if (account && p.account && account !== p.account) {
    await forgetPairing();
    glossa.ui.stateChanged();
    throw fail("different");
  }
}

// session finds Any and checks Glossa may use it. Every call that sends or reads a page starts here.
export async function session(): Promise<Client> {
  const f = await find();
  if (f.status !== 200) throw fail("refused");
  await gate(f.account);
  return f.client;
}

export async function defaultSpace(cl: Client): Promise<Space | null> {
  const d = await get<Space>("space");
  const list = await cl.spaces();
  if (d && d.id) {
    const hit = list.find((s) => s.id === d.id);
    if (hit) return hit;
  }
  return list.length === 1 ? list[0] : null;
}

export async function loadChoices(): Promise<Choices> {
  const c = await get<Choices>("choices");
  return c && typeof c === "object" ? c : {};
}

export async function saveChoice(space: string, typeId: string, map: Record<string, string>): Promise<void> {
  const all = await loadChoices();
  const sc = all[space] || { types: {} };
  sc.last = typeId;
  sc.types[typeId] = { map };
  all[space] = sc;
  await put("choices", all);
}

export const isAnyError = (e: unknown): e is AnyError => !!e && typeof (e as AnyError).kind === "string";
