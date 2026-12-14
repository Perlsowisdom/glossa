# T91: give the assistant's plugin guide room again

## Why

The assistant's plugin-writing guide is built from `docs/glossa.d.ts` (parts between `// guide:skip` and `// guide:end` are left out) plus its examples. `TestTheGuideLoadsOnlyWhenAskedAndStaysSmall` in `internal/assistant/authoring_test.go` fails when it passes `MaxGuideBytes` (48 KB). After T85b it is about 49,086 bytes, only 66 bytes under, so the next plugin API addition will break CI.

## What to do

1. Run `go test ./internal/assistant -run TestTheGuideLoadsOnlyWhenAskedAndStaysSmall -v` and note the plugin guide's size. Find how the guide is assembled (search `internal/assistant` for `guide:skip` and `Guide(`).
2. Get the plugin guide to at most 45,000 bytes, without raising `MaxGuideBytes` and without dropping anything a plugin author needs to write a working plugin. In this order of preference:
   - wrap API parts the assistant doesn't write plugins for (already-hidden neighbours show the pattern) in `guide:skip`;
   - shorten long doc comments that repeat what the type says;
   - trim or shorten examples (the test's message says "trim the examples first").
   `docs/glossa.d.ts` is also the public type file for plugin authors: `guide:skip` only hides text from the assistant's guide, so prefer it over deleting text people read.
3. Don't change any type, function or field in `glossa.d.ts`; only comments and skip markers. Check that any test which compares `glossa.d.ts` with the Go API still passes.

## Tests

- `go test ./internal/assistant/...` and `go test ./internal/plugin/...` (run `npm ci` in `plugins/` first; it has been run in this worktree). Report the guide size before and after.

## Rules

- Work only in your worktree. Never push, never stash, never switch branches. Never commit `frontend/dist`. Keep LF line endings. Don't touch `frontend/`.
- Mark the "plugin guide is near its cap" follow-up in `docs/tasks/followups.md` done with a pointer to T91 and the new size.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`, ending the message with a blank line and `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Report: sizes before and after, what you hid or shortened, tests run with results.
