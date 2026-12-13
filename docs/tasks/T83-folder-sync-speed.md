# T83: Make the folder-sync plugin faster

Brief, 12 December 2026.

T80 found that sync over the folder-sync plugin takes about twice as long as sync over the built-in folder transport: about 40 s for the `internal/sync` plugin pass, against 21 s. About 40% of the plugin pass's CPU went to `filepath.EvalSymlinks`.

Here is where those calls come from:
- `internal/plugin/apis_syncfolder.go` calls `safefolder.Open(p)` on every list, read and write. `Open` resolves the whole folder path with `EvalSymlinks` each time.
- `safefolder.Root.Resolve` then runs `EvalSymlinks` again on the parent folder.
- `Write` resolves a third time.

The follow-up is in `docs/tasks/followups.md`, under "Pictures (T72)" ("The folder-sync plugin re-checks the whole folder path..."). The user decided on 12 December 2026 to make it faster.

## What to do

Make it faster without letting any path escape the chosen folder. Every test in `internal/safefolder/safefolder_test.go` and every sync and plugin test must pass **unchanged**.

1. **Measure first.** Time `go test ./internal/sync -run . -json` (the plugin pass against the folder pass) and add a benchmark of the sync folder API: a list, then 50 reads and 50 writes. Report the before and after numbers.
2. **Open the folder once, not on every call.**
   - Keep the opened `*safefolder.Root` for the chosen folder path in the plugin host, for example on the plugin's runtime or in a small cache keyed by the path.
   - Re-open it only when the chosen path changes, or when a cheap check shows the folder itself changed:
     - `os.Lstat` the folder path;
     - compare it with the cached `FileInfo` using `os.SameFile`;
     - check that it is still a plain folder and not a link.

   If the person's folder is swapped for a link or for another folder, the next call must notice and either re-open it or refuse. Add a test for each case.
3. **Make `Resolve` do less, but only where it is safe.**
   - The walk with `os.Lstat` already refuses any folder on the way that is a link or a junction (`IsLink`).
   - When that walk reached the parent folder of the target and found every part to be a plain folder, the following `EvalSymlinks` probe of the parent proves nothing new. You may skip it in exactly that case.
   - Keep the probe whenever any part on the way doesn't exist yet, or isn't a plain folder.

   Explain in a code comment why this is safe. If you aren't sure it is safe, on Windows especially (junctions, mount points, other reparse points, 8.3 short names, case), don't skip it. Say so in your report instead.
4. **`Write`.** Keep the re-check after `MkdirAll`. You may make it reuse the cheaper `Resolve` from step 3.
5. **Tests.**
   - Everything existing passes unchanged.
   - Add tests for the cached folder being swapped for a link, and for it being swapped for another folder.
   - On Windows, add a test with a junction inside the folder that points outside. Look at how `linkDir` in `safefolder_test.go` makes one. It must still be refused.
6. **Docs.** Update the package comment in `safefolder.go` if the guarantees are worded differently. Move the follow-up bullet in `docs/tasks/followups.md` to "Fixed", with the before and after numbers.

## Rules

- **The safety rules come first.** No path may leave the chosen folder; links are never followed; nothing is deleted except through `syncops.go`'s existing rules. If speed and safety conflict, safety wins: report it rather than weaken anything.
- No real network.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push, never stash, don't switch branches. Keep LF line endings. Don't touch `frontend/`.
- Run every command in the foreground, with a timeout on long runs. No e2e runs.
- Run `npm ci` in `plugins/` before `go test ./internal/plugin`. Without it the bundle test fails for a reason that has nothing to do with this task.
- Before finishing, run `go test` for `./internal/safefolder/...`, `./internal/plugin/...` and `./internal/sync/...`, then `gofmt -l app internal cmd`, then `go vet ./...`. Also run `GOOS=linux go vet ./internal/...` and `GOOS=darwin go vet ./internal/...`.
