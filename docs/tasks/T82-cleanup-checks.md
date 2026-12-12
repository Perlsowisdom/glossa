# T82: E2e checks that ignore a failed plugin removal

Brief, 12 December 2026. This comes from the T78 follow-up in `docs/tasks/followups.md`, under "User bug list".

T78 found that `assistantdraft.e2e.mjs` removed leftover plugins with `.catch(() => {})` and later counted `plugin.list`. When a removal failed, nobody saw the error, and the check failed far away with a confusing message about "something installed".

T78 fixed that check. Its fix, in `frontend/e2e/assistantdraft.e2e.mjs` at about line 92, works like this:
- A removal that fails throws an error that names the plugin.
- After cleaning up, the check asserts that the list is empty.

The same pattern is in four more places:

- `frontend/e2e/plugins.e2e.mjs`:
  - the `cleanup()` helper, at about line 30;
  - the place where it counts `installed.length` after Cancel, at about line 98.
- `frontend/e2e/store.e2e.mjs`:
  - the leftover removal at about line 36;
  - the count at about line 78.
- `frontend/e2e/plugincommands.e2e.mjs`:
  - the leftover removal at about line 56. Its `plugin.list` call also swallows errors.

## What to do

1. In each of these places, make the leftover-plugin removal fail loudly, the way T78 did: `.catch((e) => { throw new Error(\`could not remove ${p.id} before the check: ${e.message}\`); })`.
   - Don't swallow errors from `plugin.list` either.
   - After the removal loop, assert that `plugin.list` is now empty, with a clear message.
2. Leave the other `.catch(() => {})` calls in `plugins.e2e.mjs` `cleanup()` as they are. These are `plugin.install`, `plugin.clear_secret` and `connect.sync.set_on_open`. They are best-effort resets of state that may legitimately not exist. Add a one-line comment saying why each is allowed to fail.
3. Don't change what any check asserts about the app. The counts stay exactly as they are; only the setup around them gets stricter.
4. If a shared helper in `frontend/e2e/helpers.mjs` would remove the repetition, add one: for example, `removeAllPlugins(app)`, which removes every plugin and then asserts the list is empty. Use it in all four files and in `assistantdraft.e2e.mjs`. That is optional: only do it if it stays small.
5. Run each touched check on its own, one at a time, in the foreground:
   - `node e2e/run.mjs plugins`
   - `node e2e/run.mjs store`
   - `node e2e/run.mjs plugincommands`
   - `node e2e/run.mjs assistantdraft`, if you changed it

   Report the pass and fail count for each. If a check now fails at a removal, that is a real finding: report what failed and why, and don't hide it.
6. In `docs/tasks/followups.md`, move the T78 sentence about these files to "Fixed", with one line.

## Rules

- No real network. Scratch libraries only. Never touch the user's real library, `%LOCALAPPDATA%\Programs\Glossa` or `%LOCALAPPDATA%\Temp\glossa-check`.
- Never weaken the install screen, the "Not reviewed" label, permission approval or plugin limits.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push, don't commit `frontend/dist`, never stash, don't switch branches, and keep LF line endings.
- Run every command in the foreground. Never start a second e2e run while one is running. Don't run the full e2e suite.
- Only test files and `docs/tasks/followups.md` should change. Don't change app code. If you think app code is wrong, report it instead.
