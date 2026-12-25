# Plugin handbook

How a plugin behaves at run time, and what to do when it doesn't. Start with [the tutorial](plugin-tutorial.md).
Permissions, limits and the manifest are in [`plugins.md`](plugins.md); exact types are in [`glossa.d.ts`](glossa.d.ts).

## When your code runs

The file runs once when Glossa starts the plugin, and must call `glossa.register` then. After that only your handlers
run. Glossa may start the plugin afresh at any time (a restart, another library, off and on), so keep nothing in a
variable that you can't lose. Use `settings`, `secret` and `links`.

A handler is **with the person** when they have just chosen something. Only then can it call `ui.dialog` or `ui.open`.

| Handler | Called when | Gets | Returns | With the person |
| --- | --- | --- | --- | --- |
| `menu` | A menu entry is chosen | `{ id, where, itemId }` (`work` has no `itemId`) | nothing | yes |
| `button` | A button on the settings card is pressed | `{ id }` | nothing | yes |
| `ready` | Glossa needs to know whether `"when": "ready"` entries and buttons show | nothing | `true` or `false` | no |
| `status` | The settings card is shown | nothing | `[{ text, tone }]` | no |
| `sync` | "Sync now", or Glossa opens | `{ reason }`: `"now"`, `"start"` or `"all"` | a sync result | no |
| `resolve` | The person settles a conflict | `{ kind, itemId, choice }` | nothing | don't count on it |
| `command` | Another program runs a command | `id, args, { via: "command" }` | `{ text, data }` or a string | no |
| `disabled` | The person turns the plugin off (10 seconds at most) | nothing | nothing | no |
| `cite` | The citation picker asks | see `glossa.d.ts` | see `glossa.d.ts` | no |
| `readingChanged` | A book's position or reading time changed | `bookId` | nothing | no |

A sync plugin answers `list`, `read`, `create`, `replace`, `remove` and `removeAll` instead: see `plugins.md`.

- **One thing at a time.** While a `menu` or `button` call runs, a second one is refused as busy.
- **`ready` is remembered.** Glossa asks once and keeps the answer. After your code changes something it depends on,
  call `glossa.ui.stateChanged()`. Make `ready` quick and don't use the network in it.
- **Notices** from a call that isn't with the person go to the log, not the screen. In `sync`, report through the result.

## Words Glossa shows

Names, labels, notices, form text and status lines must be plain words within a length limit. Glossa refuses text that
looks like code: `snake_case`, `thing.call()`, `undefined`, `null`, `NaN`, `[object`, tags and HTML entities.

| Text | Most characters |
| --- | --- |
| Plugin name, menu entry | 40 |
| Field label, sync button and switch | 60 |
| Description, field help | 300 |
| `sends` | 400 |
| Notice, status line | 200 |
| Form title / introduction / buttons | 60 / 300 / 30 |

A bad notice throws. A bad status line is left out without a message. Watch notices that include a title or a tag
from the library: `"Sent " + note.title` fails if the title looks like code or the whole is too long. Keep such
notices short, or catch the error.

## Errors

Throw an `Error`; Glossa shows "Your plugin ran into a problem: …" and logs the stack. When the message is meant for
the person, mark it and it is shown exactly as written:

```js
const error = new Error("The service is not running");
error.plain = true;
throw error;
```

A reply from `net.fetch` with status 404 or 500 is **not** an error. Check `reply.ok`. Some calls throw with a `code`
you can act on: `auth_needed`, `auth_expired`, `auth_cancelled`, `needs_confirmation`, `declined`, and for sync files
`not_exist`, `exists`, `folder_missing`, `disk_full`.

## Forms

```js
const answers = await glossa.ui.dialog({
  title: "Send which notes?",
  fields: [
    { id: "scope", type: "select", label: "Notes", options: [{ value: "tagged", label: "With a tag" }, { value: "all", label: "All" }] },
    { id: "tag", type: "text", label: "Tag" },
  ],
  ok: "Send",
});
if (!answers) return; // the person closed the form
```

A form has 1 to 12 fields of type `select`, `text`, `checkbox`, `date` or `mapping`; a choice has up to 200 options and
a mapping up to 60 rows. Unknown properties are refused. An unanswered form closes after 10 minutes.

## Keeping two sides in step

Store a link for each item with a fingerprint of what you last sent. `glossa.sync.decide` compares both sides with
their fingerprints and answers `"nothing"`, `"keepOwn"` (only Glossa's side changed), `"keepOther"` (only the outside
changed) or `"ask"` (both). Return `"ask"` items in `conflicts`, and act on the answer in `resolve`. All of `glossa.sync`
needs the `sync` permission. `folder-export` shows the whole pattern, including what to remember after the person
chooses to leave their own change.

## Testing

- Install into a scratch library from the terminal ([tutorial, step 5](plugin-tutorial.md#5-work-faster-from-a-terminal)).
- For a service, run a small fake on this computer. `net:loopback:ask` or `net:loopback:<port>` reaches it directly. For a
  real host you declared, start Glossa or `glossa` with `GLOSSA_PLUGIN_HOSTS=api.example.com=127.0.0.1:8099`.
- Try an empty library, a note with no title, a few thousand notes, a wrong key and the service switched off.
- Run your sync twice in a row. The second run should change nothing.

## When something fails

| You see | Likely cause |
| --- | --- |
| "This plugin didn't ask for …" | A permission is missing from `plugin.json`. Add it and install again. |
| "The code did not load" | A syntax error, `require`/`import`, `setTimeout`, `fetch` or another thing that [isn't there](plugins.md#the-javascript-level), or a `glossa` call while loading. Call `glossa` from handlers. |
| "it has no \"menu\" to answer with" | The handler isn't in `glossa.register`. |
| A menu entry is missing | The plugin is off, or the entry has `"when": "ready"` and `ready()` said no. |
| A button does nothing you expect | Check its `when`, and that `button` looks at `call.id`. |
| "Stopped: took too long" | Over 5 seconds of JavaScript without an `await`, or a call over 2 minutes. Page through large lists. Turn the plugin off and on. |
| "used too many waiting calls" | More than 16 calls at once, often `Promise.all` over a list. Go in small batches. |
| "it is busy with something else" | An earlier menu or button call hasn't finished, often a form still open. |
| "a question can only be asked while the person is using the plugin" | `ui.dialog` from `sync`, `command` or `status`. |

For anything else, read the problem log (Settings → About → "Open the log folder"), or run the same thing from the
terminal, which prints it.

## Before you publish

- Ask only for what the code uses. People read the list, and so does the reviewer.
- Say in `sends` exactly what leaves the computer and where.
- Never log or show a key. Keep it in `secret`.
- Set `minGlossa` to the oldest version you have tried.
- Raise `version` for every release. An update that asks for more permissions asks the person again.
- Pick a licence on the store's [list](https://github.com/Perlsowisdom/glossa-plugins/blob/main/allowed-licences.json).
- Then follow [the store's steps](https://github.com/Perlsowisdom/glossa-plugins#how-to-submit-a-plugin-or-theme).
