# Readwise

The Readwise plugin for Glossa. It ships with Glossa (turn it on under Settings → Plugins) and is built from the TypeScript in
`src/`. Edit the source, run `npm run build` in `plugins/`, and commit the result in `internal/plugin/builtin/readwise/`; a test
fails when the two differ.

## What it does

- **Checks the token.** Copy your access token from readwise.io/access_token and paste it in the card. It goes to the system
  keychain and is never shown again. *Check the token* asks Readwise whether it is good.
- **Brings highlights in as notes.** Each Readwise source (a book, an article, a podcast…) becomes one note: a line saying where it
  came from, then each highlight as a quote with your own note under it, its page or location and a link back to Readwise. A
  source that is a book is put on the library book when the title and the authors agree (letter case, accents, punctuation, a
  leading "The", "Last, First" against "First Last" and the part of a title after a colon are ignored; nothing fuzzier). When two
  library books fit, none is chosen and the note stands alone.
- **Preview.** Says how many sources and highlights Readwise has, how many match a book, and how many notes an import would make
  or update. Nothing is changed.
- **Import from Readwise now.** The first import is complete; later ones ask only for what changed after the last. A note you edited
  in Glossa is never overwritten: it goes to the list that needs you, where you choose *Use Readwise's text*, *Keep mine* (and stop
  updating it) or *Keep both*. A note you deleted is not made again. It uses the shared sync summary, the list that needs you and
  "Last synced". Nothing is ever sent to Readwise, so there is nothing to send. *Import everything again* asks for every highlight
  and also takes out the ones you deleted in Readwise. An import that runs long stops after about a minute and a half and carries
  on where it stopped the next time.
- **Does not sync when Glossa opens** unless the switch in the card is turned on.

## What it keeps

Each source and each highlight is a link of this plugin, kept with the library so a second device finds the same notes instead of
making copies. The time of the last import is kept on this device.

## What it never does

It never sends your library, books or notes to Readwise, never changes or deletes anything in Readwise, and never deletes a note.
Its only requests are `GET /api/v2/auth/` and `GET /api/v2/export/`, to readwise.io.

Written from Readwise's public API documentation (https://readwise.io/api_deets). No other code was used.
