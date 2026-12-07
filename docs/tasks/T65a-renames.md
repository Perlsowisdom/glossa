# T65a: renames

The rule: command ids are `area.verb` or `area.thing.verb`, every segment lower snake_case, dots only between
area, thing and verb. Parameters are snake_case. One spelling: `licence`. No aliases: the old names stop working.

A check of all 263 commands found that every id segment and parameter was already lower snake_case. What broke the
rule was a *thing* joined to its verb with an underscore (`cite.styles_search`) where the thing is a group in its
own right, and two parameters. Verb phrases (`library.add_folder`, `sync.use_plugin`, `book.set_position`) and noun
phrases (`book.bible_map`, `library.search_roots`) are one segment and stay.

## Command ids (16)

| Old id | New id |
| --- | --- |
| `cite.styles_search` | `cite.styles.search` |
| `cite.styles_online` | `cite.styles.online` |
| `cite.styles_enable` | `cite.styles.enable` |
| `cite.styles_disable` | `cite.styles.disable` |
| `cite.styles_download` | `cite.styles.download` |
| `cite.styles_remove` | `cite.styles.remove` |
| `cite.manual_list` | `cite.manual.list` |
| `cite.manual_save` | `cite.manual.save` |
| `connect.sync_list` | `connect.sync.list` |
| `connect.sync_now` | `connect.sync.now` |
| `connect.sync_set_on_open` | `connect.sync.set_on_open` |
| `connect.sync_start` | `connect.sync.start` |
| `connect.sync_conflicts` | `connect.sync.conflicts` |
| `connect.sync_resolve` | `connect.sync.resolve` |
| `highlight.unplaced_remove` | `highlight.unplaced.remove` |
| `logos.library_refresh` | `logos.library.refresh` |

The names of these commands in the change history (the `changes` table) follow the new ids; rows already written
keep the old name. Stored settings keys such as `connect.sync_on_open.<id>` and `connect.sync_last.<id>` are data,
not command ids, and are not renamed.

## Parameters (2)

| Command | Old parameter | New parameter | Why |
| --- | --- | --- | --- |
| `plugin.menu` | `itemId` | `item_id` | snake_case, as in every other command |
| `dbl.download` | `license` | `licence` | one spelling; the description says Digital Bible Library calls it a "license" |

The `itemId` key inside `plugin.invoke`'s `arg` (and in a plugin's `menu({ id, where, itemId })` handler) is the
plugin API's own field, documented in `docs/plugins.md` and `docs/glossa.d.ts`, and is left for the plugin API
task (T67).

## Not renamed on purpose

The Digital Bible Library's own field names inside its API (`licenses`, the `/license/` path) are an outside
format and stay. SPDX identifiers stay.
