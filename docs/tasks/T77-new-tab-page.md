# T77: A "New tab" page for Ctrl+T (build)

Brief, 12 December 2026. Follow-up from T70: Ctrl+T opens the pane's + menu today. The user asked for a real empty "New tab" page instead: **"the empty page can just list the options from the + menu on the page with links to do those things."**

## What to build

1. **Ctrl+T** (and the + menu's own "New tab" item, if it gets one) opens a new tab in the focused pane, showing a **New tab** page.
2. **The page lists every choice the pane's + menu offers today, in the same groups and order, as links or buttons.**
   - Build the list from the same source the + menu uses, so the two can never drift apart. If the menu's items are built inline, factor them into one shared list that both read.
   - Choosing one does exactly what the menu item does, but **in this tab**, replacing the New tab page. It doesn't open yet another tab.
   - For items that open a picker or search first, the result also lands in this tab.
3. **Page design:**
   - plain and quiet: the heading "New tab", then the grouped links, each with the menu's icon and label;
   - keyboard: Tab and the arrow keys move between links, Enter runs one, and Esc or Ctrl+W closes the tab;
   - it fits the app's look in light and dark.
4. **Closing.** The tab is a normal tab: it closes with ×, Ctrl+W reopens with Ctrl+Shift+T, and a restart brings it back as a New tab page.
5. It works the same in a Study pane and in the Reader's pane. In the Reader, if the + menu doesn't apply there, Ctrl+T goes to Study as T70 decided. Check what T70 and T73 did and keep it consistent.

## Tests and rules

- Write vitest for the shared menu list, if you factor it out.
- Write one e2e file, `newtab.e2e.mjs`, in a scratch library. It checks:
  - Ctrl+T opens the page in the focused pane;
  - every + menu item appears on the page (compare to the menu itself);
  - clicking an item replaces the page in the same tab, with no extra tab;
  - keyboard navigation and Enter;
  - Esc closes it;
  - Ctrl+Shift+T reopens it;
  - a restart keeps it.
- Update any existing e2e that expects Ctrl+T to open the + menu (T70's `userbugs-notes.e2e.mjs`).
- Take screenshots `t77-*.png`, light and dark.
- Commit with `git -c user.email=52300301+Perlsowisdom@users.noreply.github.com -c user.name=Perlsowisdom commit`. Each message ends with a blank line, then `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Don't push. Don't commit `frontend/dist`. Never stash or switch branches.
- Don't touch the main checkout, the user's library or `%LOCALAPPDATA%\Temp\glossa-check`.
- No new dependencies and no real network.
- Run every command in the foreground. Never start a second e2e run while one is running.
- Before finishing, run `npm run build`, vitest, `newtab.e2e.mjs` on its own and any e2e file you updated.
