# T86: Greek accents drawn apart from their letters

## The bug

In the interlinear (and likely every Greek reading), a vowel with a grave accent shows the accent beside the letter instead of above it. The T84b screenshot showed "θεο` ν" for θεὸν and "και`" for καὶ. Followups.md line 274 has the note.

## What is known

- The text holds precomposed Greek Extended letters: U+1F78 ὸ (omicron with varia), U+1F76 ὶ, U+1F70, U+1F72, U+1FD2 and others. Varia decomposes canonically to the letter plus U+0300.
- The reading font is `--reading: Georgia, "Iowan Old Style", "Palatino Linotype", serif` (`frontend/src/style.css` line 5). Georgia has basic Greek but probably not Greek Extended. The likely cause: the browser (WebView2 on Windows, WebKit on the Mac) decomposes ὸ to ο + U+0300 when Georgia lacks the precomposed glyph, then draws U+0300 with a Latin-positioned or fallback mark, so it lands beside the letter.
- The interlinear styles are at `style.css` about line 2096 (`.il-orig`, `.il-lemma`). Other Greek appears in `.bible-text`, `.lookup-lemma`, `.compare-verse dd`, `.hl-text`, report verses and book text.

## What to do

1. Confirm the cause. Check which code points the rendered word has (does any code path normalise to NFD? `internal/bible/dict.go` line 51 strips marks for search keys; make sure display text never goes through that). Check which fonts on Windows have Greek Extended (`Palatino Linotype`, `Times New Roman`, `Segoe UI`, `Cambria` should). Read font cmaps with a small script if useful; don't guess.
2. Fix it so Greek (U+0370–03FF, U+1F00–1FFF) is drawn by a font that has the precomposed glyphs, everywhere `--reading` is used, without changing how English text looks. The preferred way: an `@font-face` family such as "Glossa Greek" with `src: local(...)` entries and `unicode-range: U+0370-03FF, U+1F00-1FFF`, put first in `--reading`. Cover Windows and the Mac (macOS has Greek Extended in e.g. "Times New Roman", "Palatino", "Lucida Grande"; check). The sans reading option (`data-font="sans"`) and `.il-line` need the same treatment if they show Greek.
3. Don't bundle a font file unless system fonts truly can't cover it. If one is needed, stop and write why in your report; licences other than MIT or Apache-2.0 need the user's decision.
4. Hebrew must look the same as before: leave Hebrew ranges alone.

## Tests

- A vitest that checks the CSS defines the Greek family with the right `unicode-range` and that `--reading` lists it first.
- An e2e check in the interlinear e2e file: open a Greek verse with ὸ or ὶ, and check with `document.fonts` / `getComputedStyle` that the Greek range resolves to the new family, or measure that the word's width with the grave equals the width with the same letters without the grave (±1px). A measurement is better than a style check, since it catches the real bug. Take a screenshot to `%TEMP%` and look at it.
- Run only the tests for files you touched: the vitest files and the interlinear e2e. No full suite.

## Rules

- Work only in your worktree. Never push. Never commit `frontend/dist`.
- Never touch the user's real libraries, apps or `%LOCALAPPDATA%\Programs\Glossa`.
- No real network in tests.
- Mark followups.md line 274 as done, pointing to T86, and add any new follow-ups you find.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`, ending the message with a blank line and `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Report: the cause you confirmed (with evidence), the fix, the tests run and their results, and the screenshot path.
