# T84b: SBL edition reading, the SBLGNT download, and the missing TAGNT words

Brief, 12 December 2026. The user said "use what you can" for the SBL and UBS data. The research is in `docs/sources/sbl-ubs-via-stepbible-sword.md`; read sections 2 and 5 first. This task is that doc's build plan items 2, 3 and 6, plus the dropped-words bug. Leave out MorphGNT and the UBS dictionary: those wait for an owner decision.

## What to build

1. **Fix the dropped TAGNT words.**
   - `internal/bible/step.go`, at about line 74, keeps a Greek word only when its Word Type contains a capital `N`. About 1,000 words that STEPBible lists in NA27 or NA28 have a lower-case type (`no`, `ko`) and are dropped. Mat 3:6 "River" is one.
   - The new rule: keep a word when its `editions` column contains `NA27` or `NA28`.
   - Add a test with a few made-up TAGNT rows covering both cases. Use a fixture: no real data in the repo.
   - Check that the rule doesn't bring back words that the Nestle-Aland text puts only in the apparatus. Explain what you found in the report.
2. **"SBL edition" reading in the Greek interlinear.**
   - In the STEP importer, keep a short per-word flag for which editions contain the word. Keep it small; at least NA (27 or 28) and SBL.
   - In the Greek interlinear tab, let the person choose between "Nestle-Aland (NA27/28)" and "SBL (Holmes 2010)". The choice sits with the other interlinear line choices and is kept the same way (`glossa.interlinear.lines`, or a neighbouring key). Where the menu lives: `frontend/src/document/interlinear.ts` and `interlinearwords.ts`.
   - Label the SBL choice honestly, for example: "SBL edition: words as STEPBible marks them, in NA28 spelling". It is not the SBLGNT text.
   - Bump the importer version to `step-3`, so installed modules offer Reinstall as ADR 0022 describes. Old `step-2` modules must keep working, and must hide the SBL choice until they are reinstalled.
   - Amend ADR 0022 with a short dated note. It stays Accepted.
3. **SBLGNT as a download the person chooses, from Faithlife's repository.**
   - Add a built-in item in `internal/bible/repos`, the way TAGNT is added. It fetches the SBLGNT book files from `https://github.com/Faithlife/SBLGNT` (raw files) and installs them as a Greek Bible. The license is CC BY 4.0; keep the copyright line "© Society of Biblical Literature and Logos Bible Software 2010" and a link to the licence. Show the licence before installing, as the licence gate does for other items.
   - **Read the XML or text format first**, from the repository over the web, and choose the simplest importer: OSIS (`internal/bible/osis.go`) if it fits, or a small new importer. The text files may be easier. Include the Pericope Adulterae as the repository has it.
   - Tests use a small made-up fixture in the same format and a fake HTTP server. They make no real network calls.
   - Don't bundle any Bible text in the repo.
4. **Attribution fixes** in `internal/bible/repos/datasets.go`. These are from section 2.6 of the research doc:
   - add the `STEPBible.github.io/STEPBible-Data` link that the TAGNT and TAHOT file headers ask for;
   - bring the stored rights wording up to date with the current header.
5. **Docs.** Add a line to `docs/sources/sbl-ubs-via-stepbible-sword.md` saying what was built. Move the dropped-words follow-up in `docs/tasks/followups.md` to "Fixed", and add any new follow-ups.

## Checks

- Go tests for the touched packages, plus `gofmt -l app internal cmd` and `go vet ./...`.
- `npm run build` and `npx vitest run` in `frontend`.
- If there is an e2e check for the interlinear (search `frontend/e2e` for "interlinear"), extend it with the SBL choice on fixture data, and take one light-mode screenshot of the choice. Run only that check.

## Rules

- No real network in tests. Don't download real TAGNT or SBLGNT data into the repo or the worktree. Reading the format pages over the web is fine.
- Scratch libraries only. Never touch the user's real library, `%LOCALAPPDATA%\Programs\Glossa` or `%LOCALAPPDATA%\Temp\glossa-check`.
- Clean room: nothing from Logos or Accordance apps or files. Faithlife's public CC BY GitHub repository is fine.
- Run `npm ci` in `plugins/` before `go test ./internal/plugin`, if you run it.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash, don't switch branches, keep LF line endings.
- Run every command in the foreground. Never start a second e2e run while one is running. Don't run the full e2e suite.
