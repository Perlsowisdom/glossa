# 0024: Plugin sign-in with OAuth

Status: Accepted 18 December 2026 (the user: "I think you can accept any outstanding ADRs"). (T85g1; the user chose Google Drive through its API with only the `drive.file` scope, each person bringing their own Google client,
on 14 December 2026; see `docs/sources/online-book-hosting.md`, section 2). Builds on ADR 0017 (plugins, declared permissions, secrets, hosts),
ADR 0009 (privacy) and ADR 0023 (uploads). Not accepted until the user accepts it.

## Context

A plugin that keeps files in an online account must be signed in to it. OAuth 2.0 for a program on the person's computer (RFC 8252) means
a loopback web server, a browser, a one-time code, and tokens that last for weeks. A plugin cannot be trusted to run any of that safely:
it cannot open a listener (it has no such permission), and a token handed to JavaScript can be sent to any declared host or written to a log.

## Decision

**Glossa runs the sign-in; the plugin asks for it.** `glossa.auth.signIn({ scopes?, offline? })`, `glossa.auth.status()` and
`glossa.auth.signOut()`, available to a plugin that asks for the permission `auth:oauth`. The plugin is only ever told whether it worked, the granted
scopes and when the access token runs out. It never sees the authorization code, the access token, the refresh token or the PKCE verifier.

**The flow (RFC 8252, RFC 7636).** Glossa listens on `127.0.0.1` (never `0.0.0.0`) on a random free port, for this one sign-in only. It makes a
PKCE verifier and an S256 challenge, and a random `state`, and opens the person's browser at the provider's authorization page with
`redirect_uri=http://127.0.0.1:<port>/callback`, the challenge, the state and the scopes (and `access_type=offline`, `prompt=consent` when the plugin
asks for a refresh token). The listener answers GET on `/callback` only, and only for the Host `127.0.0.1:<port>`; the first request with the right state ends
the sign-in and gets a short plain page (no scripts, no outside resources, a restrictive Content-Security-Policy); a request with the wrong state is refused
with 400 and does not end the wait (after five, Glossa gives up); a request after the first, and any other path, method or Host, is refused. The listener is
closed when the sign-in succeeds, fails, is declined, is cancelled (the plugin stops or Glossa quits) or after five minutes. Glossa then exchanges the code at
the token endpoint with the verifier (and the client secret only if the person gave one) and keeps the reply.

**Where tokens live.** In the computer's password store under `plugin.<id>.oauth`, one JSON value (access token, refresh token, expiry, scopes, client id). This is
not the plugin's own key slot (`glossa.secret`), which the plugin can read. A sign-in is removed when its plugin is removed. The tokens are added to what the
problem log blanks out, like a key; they are not put in a setting, a link or an error.

**Declaring it.** In `plugin.json`, the permission `auth:oauth` and an `oauth` part:

```json
"permissions": ["auth:oauth", "net:oauth2.googleapis.com", "net:www.googleapis.com", "settings", "secret"],
"oauth": {
  "provider": "Google",
  "authUrl": "https://accounts.google.com/o/oauth2/v2/auth",
  "tokenUrl": "https://oauth2.googleapis.com/token",
  "revokeUrl": "https://oauth2.googleapis.com/revoke",
  "scopes": ["https://www.googleapis.com/auth/drive.file"],
  "apiHosts": ["www.googleapis.com"],
  "clientIdField": "clientId",
  "clientSecretField": "clientSecret"
}
```

Every URL is `https`, on a host name, with no password, fragment or odd port. The token and revoke hosts must also be declared `net:<host>` (Glossa talks to them for
the plugin, under the same host rules). `scopes` are the only scopes the plugin may ask for; the install screen lists them, in plain words for the ones Glossa
knows and as they are for the rest, and an update that adds one asks the person again. The client id is the one the person pastes in the settings field named
by `clientIdField` (a `text` field; the plugin cannot change it), or a `clientId` shipped in `plugin.json`; the person's wins. The client secret, if the provider
issued one, is the plugin's `secret` field named by `clientSecretField`.

**Using the sign-in.** `glossa.net.fetch` and `glossa.net.download` take `auth: true`. Glossa adds `Authorization: Bearer <access token>` (dropping any Authorization the plugin
set), refreshing the token first when it has expired and once after a 401, and only for an https address at one of `apiHosts` (themselves declared `net:<host>`
hosts): a plugin cannot point its sign-in at another declared host. A refresh that fails with `invalid_grant` clears the stored sign-in and throws a plain error
("Sign in to Google again.", code `auth_expired`); any other refresh failure keeps it. Refreshes are one at a time, so three calls at once refresh once.

**Signing out.** `signOut()` asks the revoke endpoint to revoke the token, when one is declared (best effort), and always clears the slot.

**What does not change.** The install screen, "Not reviewed", permission approval, plugin limits, host rules, the password store and the log's blanking stay as
they are. `signIn` works only while the person is using the plugin (a button or menu entry), like `ui.open`; while it waits it shows a notice every 45 seconds so the
plugin is not stopped for being quiet. `apiVersion` stays 1: these are additions.

## Consequences

- A Google Drive plugin can use a person's own Google client with the `drive.file` scope and never hold a token. Until a shared, verified Glossa client exists (it
  needs a domain and a privacy page), each person creates their own, and Google may expire a refresh token after 7 days while that client is in testing mode.
- A plugin that is signed in can send requests as the person to its `apiHosts`, with the scopes the person approved at install. That is the trust the person gave it.
- Uninstalling a plugin clears its sign-in from the computer but does not revoke it at the provider; the person can do that in their account.
- Not covered: device-code or other flows, providers that need a client secret in the authorization request, several sign-ins per plugin, and sharing one sign-in
  between plugins.
