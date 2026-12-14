# T85g1: A sign-in helper for plugins (OAuth with a loopback redirect and PKCE)

Brief, 14 December 2026. Part 1 of the Google Drive work. Part 2 (T85g2) is the Drive plugin, which uses this helper.

The user chose Google Drive through the API with **only the `drive.file` scope** ("Glossa sees only files it created and files
the person picks"), and **each person brings their own Google client** (client id, plus the secret if Google issued one). A
shared, verified Glossa client can come later; it needs a domain and a privacy page, and it is not part of this task.

Read first:
- `docs/sources/online-book-hosting.md`, section 2 (Google Drive): scopes, the desktop OAuth flow, refresh token lifetimes.
- `docs/adr/0017-plugins-and-themes.md` and its addenda (permissions, secrets, `net:<host>`, `net:loopback:ask`).
- `docs/adr/0023-plugin-uploads.md` (T85c, just merged): `net.fetch` with `bodyBytes` and `multipart`.
- `internal/plugin/apis.go`, `internal/plugin/net.go`, and how `glossa.secret` and `glossa.ui.open` work.
- `docs/plugins.md` and `docs/glossa.d.ts`.

## What to build

A host-side helper, `glossa.auth.signIn(...)`, so a plugin never runs a web server, never sees the authorization code
exchange in clear text it could get wrong, and keeps tokens only in the computer's password store.

1. **The flow (RFC 8252 and Google's "OAuth for desktop apps"):**
   - Glossa starts a listener on `127.0.0.1` on a **random free port**, only for this sign-in, and closes it when the sign-in
     ends, fails, is cancelled, or after 5 minutes.
   - It makes a PKCE verifier and an **S256** challenge, and a random `state`.
   - It opens the person's browser at the provider's authorization page (with `redirect_uri=http://127.0.0.1:<port>`,
     `code_challenge`, `code_challenge_method=S256`, `state`, the scopes, and `access_type=offline` and `prompt=consent` when
     the plugin asks for a refresh token). Use the same "open in the browser" path the app uses elsewhere.
   - The listener accepts **one** request on the redirect path, checks `state`, shows a short plain page ("You can close this
     tab and go back to Glossa"; no scripts, no outside resources), and refuses anything else.
   - Glossa exchanges the code at the token endpoint (with the verifier, and the client secret only if one was given), and
     stores the token reply in the plugin's password-store slot. The plugin gets back **only** whether it worked, the granted
     scopes, and an expiry time: never the refresh token.
2. **Using the token:** `net.fetch` (and `net.download`) get an option, for example `auth: true`, that adds
   `Authorization: Bearer <access token>` from the stored sign-in, refreshing the access token first when it has expired or a
   reply is 401 once. The plugin never sees the access token either. A refresh that fails with `invalid_grant` clears the
   stored sign-in and throws a plain error the plugin can show ("Sign in to Google again").
3. **`glossa.auth.signOut()`** revokes the token at the provider's revoke endpoint when one is declared (best effort) and
   clears the slot. **`glossa.auth.status()`** says signed in or not, with scopes and expiry.
4. **Declaring it (`plugin.json`):** a new permission, for example `auth:oauth`, with the provider's authorization, token and
   revoke URLs and the scopes declared in `plugin.json`. Rules:
   - every URL is `https`, and the token and revoke hosts must also be declared `net:<host>` hosts;
   - the scopes a plugin may ask for are only those in `plugin.json`, and the install screen lists them in plain words
     (show the scope strings as they are if there is no plain wording);
   - the client id and secret come from the plugin's settings (the person pastes their own), never from the plugin's code at run
     time in a way that bypasses the declared provider. A plugin may also ship a client id in `plugin.json` for later.
5. **Never weaken anything:** the install screen, "Not reviewed", permission approval, plugin limits, host rules and the
   password store all stay as they are. Tokens and the client secret never go to the problem log (check the blanking-out
   covers them). The listener binds `127.0.0.1` only, never `0.0.0.0`.
6. **Docs:** `docs/glossa.d.ts` (mark the new API `guide:skip` if the assistant's guide would go over its cap; run the
   assistant tests), `docs/plugins.md` (permission, limits, the flow in a few lines), and a new **ADR 0024, Proposed**, "Plugin
   sign-in with OAuth". Add an entry to `docs/tasks/followups.md` for anything left out.

## Tests (no real network, never contact Google)

- A fake OAuth provider on an `httptest` TLS server: authorization, token and revoke endpoints.
- A fake "browser": the test catches the URL Glossa would open and makes the redirect request itself.
- Cover: a successful sign-in stores tokens and returns no secret to the plugin; a wrong `state` is refused; a second
  request to the listener is refused; the listener is closed after success, after a timeout (make the timeout injectable),
  and after a cancel; the PKCE verifier matches the challenge at the fake token endpoint; `auth: true` adds the bearer header;
  an expired token is refreshed once; `invalid_grant` clears the slot; an undeclared scope or a provider URL on an undeclared
  host is refused at install; tokens never appear in the log.

## Not in this task

- The Google Drive plugin itself (T85g2).
- A shared or verified Glossa Google client.
- Google Picker.

## Done when

The helper works against the fake provider, the targeted Go tests pass (`go test ./internal/plugin/... ./internal/assistant/...`,
`gofmt`, `go vet`, and `GOOS=linux`/`darwin` vet), the docs and ADR 0024 (Proposed) are written, and everything is committed on
the task branch.
