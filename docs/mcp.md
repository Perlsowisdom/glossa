# Using Glossa from an MCP client

`glossa mcp` runs a [Model Context Protocol](https://modelcontextprotocol.io) server on standard
input and output. It offers 14 core tools for the most common tasks, one call each, and two tools
that reach every other Glossa command: `find_command` and `run_command`. A command added later
appears through `find_command` without any change to the server.

Supported protocol versions: 2025-06-18, 2025-03-26 and 2024-11-05 (the server answers with the
client's version when it knows it, and with 2025-06-18 otherwise). It offers the `tools` capability.

An app that needs to reach the Glossa window that is already open, rather than the library file, uses the local API instead. See `docs/local-api.md`.

## Add it to a client

Most clients take a JSON entry like this (Claude Desktop, Claude Code `.mcp.json`, and others):

```json
{
  "mcpServers": {
    "glossa": {
      "command": "glossa",
      "args": ["-library", "C:\\Users\\you\\Documents\\Glossa\\library.db", "mcp"]
    }
  }
}
```

Global flags such as `-library` go before `mcp`. Without `-library`, the server uses the
`GLOSSA_LIBRARY` environment variable, then the default library in your user config folder.
If `glossa` is not on your `PATH`, give the full path to the executable as `command`.

With Claude Code: `claude mcp add glossa -- glossa -library /path/to/library.db mcp`.

## Tools

### Core tools

Each is one call. The first twelve only read. The last two change the library.

- `search_library`: search the text of the books in the library; returns matching places with a snippet.
- `read_passage`: read a Bible passage in one of the user's Bibles.
- `list_bibles`: list the user's Bibles with their abbreviations and licences.
- `read_book`: read one section (an EPUB chapter or a PDF page) of a library book.
- `list_notes`: list the user's notes, optionally only those on a passage or with certain words.
- `read_note`: read one note.
- `list_sermons`: list the user's sermons, lessons and studies.
- `read_sermon`: read one sermon, lesson or study.
- `list_highlights`: list the user's highlights, optionally only those on a passage.
- `passage_report`: gather what the library holds about a passage.
- `word_report`: gather what the library holds about a word, a Strong's number or an English word.
- `look_up_word`: look up a Strong's number or an original-language word in the lexicons and dictionaries.
- `write_note`: create a note, or change one by its `id`. Changes the library.
- `add_highlight`: highlight the verses in `ref`, in an optional `style` (a colour, with an optional mark). Changes the library.

### Finding and running any other command

- `find_command` takes `query`, some words to look for in command ids, summaries and parameter names.
  It returns up to 15 matches, each with its `id`, `summary`, `writes` (whether it changes anything)
  and its parameter schema. Leave `query` out to list the areas and how many commands each has.
- `run_command` takes `id` and `params`, and runs a command that `find_command` lists.

For example, to list the Bibles installed in the library:

```json
{"name": "run_command", "arguments": {"id": "bible.modules", "params": {}}}
```

To find commands about reading plans first:

```json
{"name": "find_command", "arguments": {"query": "reading plan"}}
```

### Notes on the tools

- Command ids (such as `note.create`) are not tool names. Reach a command with `run_command`.
- Annotations: the core tools that only read, and `find_command`, have `readOnlyHint` true. `write_note`
  and `add_highlight` do not. `run_command` has `destructiveHint` true, because it can run a command that
  writes.
- `inputSchema` is the parameter schema. Required parameters are listed in `required`.
- A successful result is a text block holding the JSON result. `run_command` and `find_command` also
  return `structuredContent` when the result is a JSON object.
- A failed call returns `isError: true` with text `code: message` (for example `bad_params: ...`), so the
  model can read it and retry. An unknown command id suggests the nearest ids. Protocol problems use
  JSON-RPC errors: -32700 parse error, -32600 invalid request, -32601 method not found, -32602 invalid
  params (including an unknown tool).

### Commands that plugins add

A plugin can add commands (`plugin.<plugin>.<name>`). They show up in `find_command` and run with `run_command` like any other, but only
while the plugin is installed and on. A plugin that can change the library counts as writing, and one that can read text has its results
passed through the licence check. A plugin command is never marked secret or only for Glossa's own window. See `docs/plugins.md`.

### What is never offered over MCP

`find_command` does not list these, and `run_command` refuses them with a plain message.

- **Commands that take a key, token or password**, such as `apibible.set_key`, `sync.unlock`,
  `plugin.set_secret` and `dbl.set_credentials`. Type those in Glossa's Settings. Through MCP the secret
  would pass through the other app's model.
- **Commands only Glossa's own interface uses**, such as `app.*`, `assistant.*`, `problems.*`,
  installing plugins or turning them on or off, and changing a book's or a Bible's licence (`library.set_licence`,
  `bible.set_licence`). Those are the person's decisions, made on Glossa's screens.
- **Six commands whose book or Bible text cannot be limited by its licence**: `book.file`,
  `book.verse_text`, `book.copy`, `document.quote`, `apibible.passage` and `apibible.search`. The core tools
  cover what a model needs.

The CLI still runs all of these.

### Licence gate

An MCP client is an AI model, so book and Bible text passes through the same licence gate as the
assistant's. The core tools that return such text are gated, and so are the 17 commands that
`run_command` runs and that return it (for example `bible.read`, `bible.search`, `book.section`,
`search.query`, `highlight.list` and `report.passage`). Open text goes freely. Limited text is given only up
to its quoting limit. A personal copy of a book is withheld. Commands not marked as returning book or Bible
text are not gated.

## Assistant mode

`glossa mcp-assistant` (also the desktop app's executable: `Glossa.exe -library <path> mcp-assistant`)
serves a different, fixed list of 14 tools: the assistant's 12 read-only tools (`search_library`,
`read_passage`, `list_bibles`, `read_book`, `list_notes`, `read_note`, `list_sermons`, `read_sermon`,
`list_highlights`, `passage_report`, `word_report`, `look_up_word`), and two that help write a plugin or
theme (`plugin_authoring_guide` and `check_plugin_draft`). None writes, no other command is reachable, and
every text it returns passes the licence gate as for an online model: quoting limits apply and personal
copies of books are withheld. It has no `find_command` or `run_command`. Glossa starts it for Claude Code
and Codex when you choose them as the assistant; set `GLOSSA_ASSISTANT_BIBLE` to name the Bible used when a
call names none.

## Try it by hand

```
echo '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read_passage","arguments":{"ref":"John 3:16"}}}' | glossa mcp
```

`glossa help` lists the commands, without the ones only Glossa's interface uses (`glossa help --all` lists
those too). `glossa describe <id>` shows one command's parameters.
