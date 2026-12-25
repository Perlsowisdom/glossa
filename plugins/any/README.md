# Any

The Any plugin for Glossa. It ships with Glossa (turn it on under Settings → Plugins) and is built from the TypeScript in
`src/`. Edit the source, run `npm run build` in `plugins/`, and commit the result in `internal/plugin/builtin/any/`; a test
fails when the two differ.

## What it does

- **Finds Any.** Any is the app on this computer that Glossa talks to. Glossa looks at 127.0.0.1:31310, then 127.0.0.1:31009,
  or at an address typed in the plugin's card (this computer only). It remembers where it found Any.
- **Pairs.** Until the person pairs Glossa with Any, nothing is read from Any or sent to it beyond finding it and listing its
  spaces. Pairing is approved in Glossa and checked against the account that is open in Any, so a different account asks to
  pair again. Turning the plugin off unpairs and keeps the links.
- **Send to Any.** A note or sermon becomes a page. The first send asks for the space, the supertag (one of the space's own
  types, or Plain page) and, for that supertag, which Glossa field fills which property. The choice is remembered for the space
  and supertag, so the next send needs no question. *Change supertag and properties…* asks again. Sending a linked item updates
  the same page: its text, its title and its mapped properties. A property is filled only when its kind fits (text to text, dates
  to a date, tags to a multi-select or tag list by option name, numbers to a number); only options that already exist are used;
  Glossa never makes a type, a property or an option in Any, and shows anything Any did not accept in plain words.
- **Import from Any.** Pick a page; it comes in as a note, linked, so importing it again updates the same note.
- **Sync.** Every linked note and sermon takes part, both ways: only Glossa changed, update the page; only Any changed, update
  the note or sermon (and the mapped properties that can come back: tags of a note; passages, preached date, theme and kind of a
  sermon); both changed, nothing is changed and it goes to the list that needs the person (keep Glossa's, keep Any's, or keep
  both). Deletes are never synced: a page removed in Any is listed with *Send again* and *Unlink*, and an item in Glossa's bin is
  skipped. A page whose change time has not moved since the last sync is not read at all. It runs from *Sync with Any now* (the
  card and Documents) and once when Glossa opens (a switch on the card turns that off), and skips quietly when Any is not open.

## What it never does

It never calls Any's sign-in or sign-out, shut-down, access, invite, account or delete addresses, and never changes the definition
of a type, property, part or dataset. It writes only a page's text, a new page, a page's type and its property values. A test makes
sure of that against a fake Any on a free port.

## Settings

| Setting | What it is |
| --- | --- |
| `address` | The address typed in the card (a `loopback` field). |
| `found`, `paired`, `space`, `choices` | Hidden: where Any was found, the pairing, the space new pages go to, and the supertag and properties used for each space. |
| `candidates` | Hidden: the usual addresses (tests change it so a test never reaches a real Any). |

The key slot (`secret`) is for a credential Any may one day hand out; it is sent as a bearer key when it is set.

Links are kept per device, as Glossa's links to Any always were. A link's `extra` holds the space, the page, both sides' fingerprints
from the last sync, the page's change time, its supertag and its property mapping.

