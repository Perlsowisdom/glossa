# Your first Glossa plugin

You will build **Tag finder**: a menu entry on a note that says how many other notes share its tags, and a command
that scripts and AI tools can run to list the notes with a tag. It takes two files and no build tools. The finished
plugin is in [`examples/plugins/tag-finder`](examples/plugins/tag-finder).

## 1. Say what the plugin is

Make a folder called `tag-finder` and put this in `plugin.json`:

```json
{
  "id": "tag-finder",
  "name": "Tag finder",
  "version": "1.0.0",
  "author": "Your name",
  "licence": "Apache-2.0",
  "minGlossa": "0.7.0",
  "apiVersion": 1,
  "kind": "tool",
  "main": "main.js",
  "description": "Says how many other notes share a tag with the open note.",
  "permissions": ["items.read"],
  "menus": [{ "id": "related", "label": "Count notes with the same tags", "where": ["note"] }]
}
```

`permissions` is the whole of what your code can reach. This plugin asks to read, so it cannot change a note even by
mistake. `menus` puts an entry on every note; Glossa draws it, and your code runs when someone chooses it.

## 2. Write the code

Put this in `main.js`:

```js
async function notesTagged(tags) {
  // list gives at most 500 at a time, newest first, so read page by page.
  const found = [];
  for (let offset = 0; ; offset += 500) {
    const page = await glossa.items.list("note", { limit: 500, offset });
    found.push(...page.filter((n) => (n.tags || []).some((t) => tags.includes(t))));
    if (page.length < 500) return found;
  }
}

glossa.register({
  async menu(call) {
    const note = await glossa.items.get("note", call.itemId);
    const tags = note.tags || [];
    if (!tags.length) {
      glossa.ui.notice("This note has no tags yet");
      return;
    }
    const others = (await notesTagged(tags)).filter((n) => n.id !== note.id);
    glossa.ui.notice("Other notes with the same tags: " + others.length);
  },
});
```

`glossa.register` is how Glossa learns which questions you answer. Call it once, while the file loads. `call.id` is the
menu entry's id and `call.itemId` is the note it was chosen on.

## 3. Install and try it

1. Settings → Plugins → **Install from file**, and choose the folder (or a `.zip` of it).
2. Read the install screen. It is what other people will see.
3. Turn the plugin on. It starts off, and is marked **Not reviewed**.
4. Make two notes with the same tag, open the menu on one and choose your entry.

After changing a file, install the folder again. Glossa treats it as an update and keeps the switch, settings and links.

## 4. Add a command

Commands let other programs use your plugin. Add this to `plugin.json`:

```json
"commands": [
  {
    "id": "find_by_tag",
    "description": "List the titles of notes that have a tag.",
    "args": { "tag": { "type": "string", "description": "The tag to look for", "required": true } }
  }
]
```

and this handler inside `glossa.register({ ... })`:

```js
async command(id, args) {
  if (id !== "find_by_tag") return;
  const titles = (await notesTagged([args.tag])).map((n) => n.title || "(untitled)");
  return { text: titles.join("\n") || "No notes have that tag.", data: { titles } };
},
```

Glossa checks the arguments before your code runs. The command appears as `plugin.tag-finder.find_by_tag`.

## 5. Work faster from a terminal

The `glossa` command line tool installs and runs plugins without the window. Give it a scratch library so nothing
touches your real notes. Plugins are kept next to the library.

```sh
g="glossa -library /tmp/scratch/library.db"
$g run plugin.check_file path=./tag-finder                  # what is wrong with it, if anything
$g run plugin.install path=./tag-finder approved=true       # again after every change
$g run plugin.enable id=tag-finder
$g run note.create title=Grace body=text 'tags=["grace"]'   # prints the note's id
$g run plugin.tag-finder.find_by_tag tag=grace
$g run plugin.invoke id=tag-finder handler=menu arg.id=related arg.where=note arg.itemId=THE_NOTE_ID
```

`plugin.invoke` prints the notices your plugin showed. Errors and `console.log` lines are printed too.

One thing a scratch library does **not** separate: a key saved with `plugin.set_secret` goes to your computer's
password store under the plugin's id, so it is shared with your real library. Test with a made-up key, and an id you
don't already use.

## 6. Where to go next

- A plugin that talks to a service: [`examples/plugins/send-note`](examples/plugins/send-note) has a settings card, a
  saved token, web requests and a link that turns "Send" into "Update".
- A plugin that syncs: [`examples/plugins/folder-export`](examples/plugins/folder-export) joins "Sync now", writes
  files into a folder and asks before writing over a change.
- [`plugin-handbook.md`](plugin-handbook.md): every handler, forms, errors and what to check when something fails.
- [`plugins.md`](plugins.md): permissions, limits and `plugin.json` in full. [`glossa.d.ts`](glossa.d.ts): every
  call and its types. Point your editor at it for completion.
- Sharing it: [the store](https://github.com/Perlsowisdom/glossa-plugins#how-to-submit-a-plugin-or-theme).
