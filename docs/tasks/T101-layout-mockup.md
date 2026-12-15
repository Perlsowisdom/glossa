# T101: Clickable mock-up of the new layout (left rail, read rail, filter sidebar, docking)

Brief, 14 December 2026. Design only: no app code changes. From the user's bug list (14 December):

- Editor: "The top bar doesn't really look good. Maybe having these icons/options added to the left rail."
- Read: "I don't love the leave focus button, I'd rather have an autohidden rail where you can select a different viewing area.
  That would also provide maximum viewing space."
- Library: "The library filtering should be in a secondary collapsable sidebar. It should be accessible via a filter button. An
  icon is best with a hover tooltip that says filter."
- Features: "A dock to screen feature for notetaking like what Microsoft OneNote offers. This would need a refactored menubar."

## What to make

One self-contained HTML file, `docs/mockups/T101-layout.html` (inline CSS and JS, no network, no external fonts), that looks
like Glossa today (read `frontend/src/style.css`, the left rail and top bar code, and `docs/ui-requirements.md` for colours, spacing
and icons) and lets the user click through:

1. **Study/Editor**: today's top-bar options moved into the left rail (grouped, icons with hover tooltips), the top bar removed or
   reduced to tabs only. Show where each current top-bar item went (a small "moved from the top bar" legend the user can toggle).
2. **Read**: no "Leave focus" button; a rail at the left edge that hides itself and slides in when the pointer reaches the edge
   (and with a key), offering the other views (Study, Library, Notes…). Text uses the full width otherwise.
3. **Library**: a Filter icon button (tooltip "Filter") that opens and closes a second, collapsible sidebar holding today's
   filters.
4. **Docking**: a "Dock to side" choice that turns the window into a narrow notes strip at the screen's edge (show it as a frame
   beside a pretend other app), and the reworked menu that offers it.
5. A switch at the top of the mock-up between "Now" and "Proposed" for each of the four, so the user can compare.

Use the real labels and icons from the app where they exist. Read the code; do not run the app against any real library.

## Rules

- Only `docs/mockups/T101-layout.html` (and optional screenshots in `docs/mockups/`) are added. No frontend or Go changes.
- Keep LF line endings. Don't edit `docs/tasks/followups.md`. Commit on the branch.

Done when the file opens in a browser and every item above can be clicked through.
