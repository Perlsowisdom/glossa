// Signing in with BookFusion's device code flow: the plugin asks for a code, the person types it on BookFusion's own page, and the plugin
// asks for the token. A plugin has no timers, so "wait for the interval and ask again" is the person's "Check now": each press asks once,
// and never sooner than BookFusion's interval after the last time. The person's password never goes through Glossa.

import { CLIENT_ID, fail, request } from "./api";
import { put, say, token } from "./state";

const GRANT = "urn:ietf:params:oauth:grant-type:device_code";

interface Device { code: string; user: string; uri: string; interval: number; expires: number }

type Poll = { s: "ok"; token: string; who: string } | { s: "pending"; slower?: boolean } | { s: "refused" } | { s: "expired" };

async function device(): Promise<Device> {
  const r = await request("POST", "/api/user/auth/device", { client_id: CLIENT_ID });
  const code = r.json && r.json.device_code;
  if (!r.ok || !code) {
    const err = String((r.json && r.json.error) || "");
    // BookFusion has not (yet) issued Glossa its own client id.
    if (r.status === 400 || r.status === 401 || r.status === 403 || r.status === 404 || /client/i.test(err)) {
      await put("blocked", true);
      throw fail("notEnabled");
    }
    throw fail("other", `status ${r.status}`);
  }
  await put("blocked", false);
  const n = (v: unknown, d: number): number => (Number.isFinite(Number(v)) && v !== null && v !== "" ? Number(v) : d);
  return { code: String(code), user: String(r.json.user_code || ""), uri: String(r.json.verification_uri || "https://www.bookfusion.com/device"), interval: n(r.json.interval, 5), expires: n(r.json.expires_in, 600) };
}

async function poll(d: Device): Promise<Poll> {
  const r = await request("POST", "/api/user/auth/token", { grant_type: GRANT, client_id: CLIENT_ID, device_code: d.code });
  if (r.ok && r.json && r.json.access_token) {
    const j = r.json, u = j.user || {};
    const who = String(u.email || u.name || u.username || j.email || j.name || j.username || "");
    return { s: "ok", token: String(j.access_token), who };
  }
  const err = String((r.json && r.json.error) || "");
  if (err === "authorization_pending") return { s: "pending" };
  if (err === "slow_down") return { s: "pending", slower: true };
  if (err === "access_denied") return { s: "refused" };
  if (err === "expired_token" || r.status === 410) return { s: "expired" };
  if (/client/i.test(err)) {
    await put("blocked", true);
    throw fail("notEnabled");
  }
  throw fail("other", `status ${r.status}`);
}

// Says "pending" for as long as the code is good. Returns when signed in, refused, expired or closed.
export async function signIn(): Promise<void> {
  const d = await device();
  const until = Date.now() + d.expires * 1000;
  let gap = d.interval * 1000;
  let last = 0;
  let note = "";
  for (;;) {
    const answer = await glossa.ui.dialog({
      title: "Sign in to BookFusion",
      intro: `${note}Open ${d.uri} in any browser and type this code: ${d.user.replace(/_/g, "-")}. Approve Glossa there, then press Check. Glossa never sees your BookFusion password.`.slice(0, 300),
      fields: [{ id: "typed", type: "checkbox", label: "I typed the code on BookFusion’s page", default: true }],
      ok: "Check",
      cancel: "Cancel",
    });
    if (!answer) return;
    if (Date.now() > until) return say("The code ran out of time. Press “Sign in to BookFusion” for a new one.");
    if (last && Date.now() - last < gap) {
      note = `BookFusion asks Glossa to check no more than every ${Math.ceil(gap / 1000)} seconds. Wait a moment. `;
      continue;
    }
    last = Date.now();
    const p = await poll(d);
    if (p.s === "ok") {
      await glossa.secret.set(p.token);
      await put("who", p.who);
      await put("last", "Signed in to BookFusion.");
      glossa.ui.stateChanged();
      return say("Signed in to BookFusion.");
    }
    if (p.s === "refused") return say("BookFusion said no, so Glossa is not signed in.");
    if (p.s === "expired") return say("The code ran out of time. Press “Sign in to BookFusion” for a new one.");
    if (p.slower) gap += 5000;
    note = "BookFusion hasn’t confirmed yet. ";
  }
}

export async function signOut(): Promise<void> {
  await glossa.secret.clear();
  await put("who", "");
  await put("last", "");
  glossa.ui.stateChanged();
  say("Signed out of BookFusion. Your linked books stay linked.");
}

export const signedIn = async (): Promise<boolean> => !!(await token());

