# Map editor MCP

The map editor can accept MCP tool calls while its window remains visible.
The editor remembers the MCP switch in the player profile. The `-mcp` flag
overrides that choice for one run. Each tool runs through the editor's input
doors on its window loop. The result follows the frame that applied it. Edits
use the same undo history as local input. Besides the window's keys, pointer
and text, typed edit and read tools place records, paint, write triggers and
read what an edit needs (see Typed edit tools).

## Connect to an open window

Start the editor with HTTP enabled. Use the installed executable and an asset
root from a lawful installation. These commands are for the owner to run:

```powershell
& 'C:\Games\Againrom\againrom.exe' --editor -assets 'C:\Games\ROM' -mcp http -mcp-address 127.0.0.1:8765 -mcp-pace 300ms
```

The status strip shows the URL. The Window menu's MCP connection row opens a
connection report with that URL, the bearer token and the path of the MCP
record, with a note row when the start made a new token or could not use the
wanted port. The window stays closed on startup. Switching off the server
closes the window and clears the displayed details. The selected player
profile contains one record, `mapedit-mcp.json`, with `url`, `token` and `port`
fields. The profile is resolved by the game's existing profile rules, including
`AGAINROM_PROFILE`. An executable inside an installation uses its selected
private `Againrom` profile, with the existing user configuration fallback.
Explicit profile paths keep the install write fence.

Replace `TOKEN` with that window's token:

```powershell
claude mcp add --transport http againrom-editor http://127.0.0.1:8765/mcp --header "Authorization: Bearer TOKEN"
```

The token and the port persist. Every start reads `mapedit-mcp.json` and reuses
its token, so a client configured once keeps working after the editor restarts.
The record's `port` is the wanted port, 8765 in a new record, and `url` is the
address on that port. The default address is `127.0.0.1:0`: the editor tries the
wanted port and, when it is busy, for example because a second editor is
running, takes a free port for that run only. The status strip gives the
run's address. The connection window and the diagnostic line explain why
the editor chose another port. The record does not
change, so a second editor does not write its address over the first one's and
the next start tries the wanted port again. A client set to the wanted port does
not reach such a run.

An address with a port, such as `127.0.0.1:8765`, is used as given, fails when
the port is busy and becomes the wanted port. A record that holds another port
than the one the clients use is corrected by one start with
`-mcp http -mcp-address 127.0.0.1:8765`; the token stays.

To rotate the token, start the editor once with `-mcp-new-token`. It makes a new
token, records it and reports it; later starts reuse the new one. A record that
is missing, unreadable or malformed is replaced by a new one in the same way,
with a diagnostic line, and never stops the editor from starting.

The record remains after shutdown; it does not imply that its process is still
running. It is written to a temporary file in the profile and renamed over the
old record, so an interrupted start leaves the old record or the new one. The
file mode is `0600` on systems supporting those permission bits. Windows uses
the profile directory's access control.

HTTP accepts authenticated POST requests at `/mcp`. GET and DELETE return 405.
The listener binds only to `127.0.0.1`. Requests with an Origin must name the
exact `http://127.0.0.1:port` origin. Native clients can omit Origin. Host must
match that same address and port. There is no OAuth or browser login flow.

## Let the client start the window

Stdio uses no network listener. All stdout is MCP JSON; diagnostics use stderr.

```powershell
claude mcp add --transport stdio againrom-editor -- 'C:\Games\Againrom\againrom.exe' --editor -assets 'C:\Games\ROM' -mcp stdio -mcp-pace 300ms
```

The client starts the executable and its window when it connects. Keep the
window open while using its tools. Closing the window closes its request queue.

With stdio the client owns the editor process. When the client session ends,
because the user leaves the client, the client restarts or reconnects the
server, or the client crashes, the client closes the window's standard input
and may then terminate the process. A terminated editor closes without the
unsaved-changes prompt, so edits made since the last save, the person's and the
agent's alike, are lost. Save before ending the client session. For a window
the owner keeps, use the HTTP route above: the window is started by the person,
and ending a client leaves it open. When the editor sees its standard input end
before it is terminated, the status strip shows "MCP client disconnected (stdio
input ended)"; the editor cannot stop a termination that follows.

## Desktop client configuration

A desktop MCP client with local stdio support can use this JSON configuration:

```json
{
  "mcpServers": {
    "againrom-editor": {
      "command": "C:\\Games\\Againrom\\againrom.exe",
      "args": ["--editor", "-assets", "C:\\Games\\ROM", "-mcp", "stdio", "-mcp-pace", "300ms"]
    }
  }
}
```

A desktop client with Streamable HTTP and static header support can instead
attach to an already open window:

```json
{
  "mcpServers": {
    "againrom-editor": {
      "type": "http",
      "url": "http://127.0.0.1:8765/mcp",
      "headers": {"Authorization": "Bearer TOKEN"}
    }
  }
}
```

HTTP configuration keys depend on the client. The stdio configuration is the
portable choice for clients without native HTTP support.

## Tool table

Arguments are JSON objects. Unknown fields, null fields and wrong types are
refused. Tool results are text content containing JSON, except `frame`, which
returns PNG image content. Refusals use `isError: true`; ordinary window prompts
remain in the state and require the same confirmation as local input.

| Tool | Arguments | Window route and result |
| --- | --- | --- |
| `actions` | `{}` | Every named `editorKeyRows` row: name, label, localized help, and `heard`. The flag describes the window input gate; individual actions retain their own context checks. |
| `key` | `{"name":"unit"}`; optional `verbose` | Calls `Key` with any name `actions` lists; there is no tool per key. Answers the short window result below with `last_call` `MCP: key <name>` (the name after `ctrl`/`shift` modification, for example `MCP: key ctrl+left`), or the whole window state with `verbose`. Optional `ctrl` and `shift` use the window's native text-navigation policy, for example `{"name":"left","ctrl":true}`. On a map with unsaved changes and nothing open to close, `escape` opens the unsaved-changes question of leaving the editor, as the window's Esc does. |
| `text` | `{"text":"value"}`; optional `verbose` | Calls `TextInput` on the focused field. |
| `pointer` | `{"action":"click","x":400,"y":300}`; optional `verbose` | Calls `Pointer` at window pixels. |
| `cell` | `{"x":10,"y":12}` | Calls `ShowCell`, then `CellPoint`; returns window `x,y`. |
| `state` | `{}` | Status, message, panel, popup, prompt, Help/report, dropdown, groups, tree (the left panel's rows, empty while it is minimized), selection, object fields, dirty flag, path and window size. |
| `frame` | `{}` | Reads the editor's drawn window after Draw, including the agent pointer. It does not call the diagnostic snapshot composer. |
| `map` | `{"x":10,"y":12}`; optional `verbose` | Without `verbose`: `width`, `height`, `playable` (the cells inside the border ring, `x0,y0..x1,y1`), `cell` (the cell's terrain, height, objects, overlay, passability and border flag; a missing plane is null or marked unknown) and `record_counts` (the count of each record group). It lists no players, units, structures or loot. With `"verbose":true` it lists them, with the other records (`records`) and the script nodes and triggers (`script`), instead of `record_counts`; the `records` tool lists the records meeting a cell range. |
| `open_maps` | `{}` | The open maps in tab order: `caption` (the tab's, with the star of unsaved changes), `path`, `mission` (the mod's mission number, 0 for none), `dirty` (the map's own unsaved changes) and `shown`. With a mod open several maps stay open; the document every other tool reads and edits is the map shown. |
| `show_map` | `{"map":0}`; optional `verbose` | Shows the open map at that place of `open_maps`, as a click on its tab does. The map left stays open with its view, selection, changes and history. |
| `open` | `{"path":"C:\\Maps\\map.alm"}`; optional `discard`, `verbose` | Uses the window's typed Open prompt. With a mod open the map opens beside the open maps, and a map already open is shown. A map of no mod saves the open mod whole and closes it: what that save left out, each part with its `why`, and the recovery copy that holds it are in `closed_mod`. Otherwise unsaved changes, those of a mod with no map open too, still ask before replacing the document; with `"discard":true` the question is answered as its Open button does and the changes are dropped. |
| `save` | `{}`; optional `verbose` | Uses the window's Save key route (Ctrl+S): the open map and its texts, in its mod or over its own file. With a map open, `home.unsaved` lists the mod's other unsaved work. With only a mod open, `save` saves the mod. It asks nothing: errors of the open map are reported after the save, those of the rest of the mod are not, and work that cannot be written in place goes into a recovery copy; `home.left` lists the parts not written, each with its `why`, and `home.recovery` is the copy. A map with no file of its own yet is refused, naming `save_as`; the Save prompt the route opened is closed again. |
| `save_mod` | `{}`; optional `verbose` | Save mod (Ctrl+Alt+S): the whole open mod, that is its pages, the open map and every other open map with unsaved changes. What was not written is in `home.left`. Refused with no mod open. |
| `save_as` | `{"path":"C:\\Maps\\copy.alm"}`; optional `verbose` | Uses the window's typed Save As prompt. Install fences remain active; a refused save names the recovery copy it wrote. The map's own file is written as `save` writes it. Another map at the path is written over: its earlier files are kept in a folder beside the recovery copies, which `home.replaced` names; a map open in another tab is refused. A folder that does not exist is named as missing; a save creates no folder. A path in a mod's folder adds a map of no mod to that mod, as `add_open_map_to_mod` does; from a map of a mod, a path outside it writes a copy and the open map stays the mod's. |

### Short results

Each tool answers its own result. A window tool (`key`, `text`, `pointer`,
`open`) answers `last_call`, `status`, `message`, `mode`,
`dirty`, `path`, `home`, `closed_mod`, `saved`, `prompt`, `prompt_open`, `prompt_text`, `popup`,
`dropdown`, `report_open`, `report_note` and `selected`. `save`, `save_mod` and
`save_as` answer `last_call`, `saved` (the file the call wrote, empty when it
wrote none), `path`, `home`, `dirty`, `status`, `message`, `prompt`, `prompt_open`,
`report_open` and `report_note`. With `"verbose":true` each
answers the whole window state; `state` always does.

`home` is the row under the top bar: `text` as the window shows it, `mod`
(empty for a map of no mod), `map`, `state` of the last save and `unsaved`,
the names of the parts not saved. A map has one home. Opening a map of no mod
saves the open mod and closes it; opening a mod closes a map of no mod.
`closed_mod` stands only in the answer of the call that closed a mod whose save
left a part out: `mod`, `left` and `recovery`, the folder of the copy.

A save writes whatever the check finds in the map or the mod and asks
nothing: the result has `saved` and no `isError`. Errors of the open map set
`report_open` and their count in `report_note`; errors of the rest of the mod are
not named.

The place that chooses this is `everyToolOwnResult` in
`pkg/ui/mapeditormcp.go`.

`pointer.action` accepts `move`, `press`, `release`, `click`, `double_click`,
`drag` and `wheel`. `button` is `left` (default), `right` or `middle`.
`shift`, `ctrl` and `alt` are optional booleans. `wheel` is the wheel amount,
from -1000 to 1000.
`drag` requires `to_x` and `to_y`. Coordinates must be inside the window.
Press/release levels persist between calls. A held agent button owns the
pointer only until the person presses a button, moves the mouse, scrolls the
wheel or pans with the arrow keys in the window, or until the stdio client's
input ends or the window closes its queue. The editor then releases the button
through its own pointer release at the agent's last point, so a drag ends as a
person's release would end it, and the person's input goes through. An HTTP
client that leaves is not seen by the window, so a button it left held ends by
the person's input. Clicks and drags release their button automatically. Drags include eight intermediate points, each shown in a frame.

The agent cursor is a light cross at the last supplied pointer point. The
status strip shows the last call, such as `MCP: key unit`. `-mcp-pace` leaves a
pause between completed tool calls; multi-frame gestures still progress with
the window's frames. Local input is available between calls, except for the
pointer while an agent button is held (see above). While a gesture is being
applied, its frames own the input route.

## Typed edit tools

Each typed edit tool is one row of the editor command table
(`pkg/ui/mapeditorcommands.go`). The window's route for the same edit calls
the same row's apply method, so a typed call writes the bytes the window
writes, takes one step of the same Undo history, and shows a host refusal on
the window's status line. `tools/list` gives each tool's input schema; extra,
null, missing or mistyped arguments are refused with `isError` and change
nothing. A typed call is refused while a window prompt, path question or
popup field is open; finish or cancel it with `key` first. The refusal names
what is open: the system file dialog, the prompt by its title (`key enter`
answers it, `key escape` closes it), or the popup field being typed. A
`save_as` or `open` call that is refused closes the path prompt it opened, so
the next call is not refused by it.

An edit that takes a creature, building, object, doll or speaker of the other game into
the mod says in `import` whether it made the mod's row or used the one there. A doll and a
speaker are taken by `set_mod_field`: scope `dolls`, key `dollimport`, and scope `speakers`,
key `speakerimport`, the value a number or label `mod_page` lists for the field. Scope
`creatures`, key `otherset` with an empty value takes the set of the other game's
creatures in one undo step: the fifth tier of a creature both games have, every tier of
the others. `import` then gives how many were taken, how many the mod had already, and
each one not taken with the reason.

An edit answers a JSON report: `changed`, `record` (the record the call
names, as `{"Kind","Index"}`), `script_id` (when that record is a unit or
structure: the number a script parameter names it by), `dirty`, `can_undo`,
`can_redo`, `message` (the status line), `prompt_open`, `cells` (up to 1024
changed cells as `[x,y]`) with `cells_total`, `cells_box` (the changed
cells' bounding cells `[x0,y0,x1,y1]`, corners included), `planes` (the
count of changed cells per plane: `terrain`, `passability`, `height`,
`objects`), `records` (up to 256 changed records) with `records_total`, and
`warnings`: the map check's findings (see `check`) on the records the edit
changed or names, each with its `rule`, `error`, `text`, `record` and
`cell`. `paint` and `randomize` list `cells` only with `"verbose":true`;
without it they answer the count, the box and the planes. A height `paint`
also answers `height_change`: `cells` (the cells the brush covered),
`changed` (those whose height changed), `box` (the covered cells' bounding
cells), and `min` and `max` (the smallest and largest change, after minus
before); with `"verbose":true`, `heights` lists up to 1024 covered cells as
`[x,y,before,after]`. A drop zone edit answers `drop_zone`: `zone` (its
number from 0), `cell`, `zones` (the count after the edit) and `removed`.
An edit of several records at once
(`move_records`, `delete_records`, `copy_records`, `move_area`) also
answers `selected` (the records the selection holds after it), `note` (the
selection's status text) and `refusals` (a reason per record the host
refused). A message edit answers `page`, the message page it wrote. The
report compares what the map
stores before and after the call: each cell's tile word, its passability
bit, height and object byte, and each record's stored bytes, so a field
change names its record. A call that changes nothing reports `changed`
false and no cells or records. `new_map` names `width`, `height` and
`playable` instead. A number field that stores 0 as "inherit" refuses a typed 0 with
the field prompt's words; a field entry without `value` is the prompt's
empty text and inherits.

| Tool | Arguments | Window route |
| --- | --- | --- |
| `new_map` | `width`, `height`; optional `altitude` (0..126, default 64), `multiplayer`, `discard` | The catalogue's New question. Sizes are multiples of 8 from 32 to 256. Unsaved changes still ask; `"discard":true` drops them as the question's Open button does. |
| `open_catalog_map` | optional `name`, `discard` | The Map window's catalogue list: the choosable row whose text, trimmed, is `name`, opened as Enter on that row does, whether the catalogue is shown or not (it opens first). Without `name` the call only lists the choosable rows' names in `maps` and changes nothing; a name no row matches is refused. Unsaved changes still ask; `"discard":true` drops them as `new_map` does. A row that opens a map answers `changed`, `width`, `height` and `playable`; `map` names the row. |
| `open_recent` | optional `kind` (`map`, `mod`), `n`, `discard` | A press on line `n`, from 1, of the start page's last maps or last mods, whether the page is shown or not. Without `n` the call lists both, `maps` and `mods`, each line with `n`, `name`, the title `mod` of the mod a map lay in, `gone` for a file that is not there and `reading` while the disk has not answered for it, and changes nothing. No path is told; `message` says when a map opened without the mod it lay in. What does not open is an error, and the start page shows why. Unsaved changes are asked about as from the window; `"discard":true` drops them as `new_map` does. |
| `forget_recent` | `kind` (`map`, `mod`), `n` | The Take off button: line `n` leaves its list, its file stays. Answers both lists. |
| `paint` | `plane` (`terrain`, `height`, `objects`, `passability`, `bridge`), `cells` (`[[x,y],...]`, the stroke in order); optional `value`, `radius` (default 0), `shape` (`circle`, `square`), `fill` (`pattern`, `random`, `variant`), `variant`, `pool` and `mask` (`all`, `water`) for terrain; `set`, `flat`, `mode` (`step`, `level`, `smooth`) for height; `forest` (`{"kinds":[...],"share":25,"thin":false}`) for objects; `verbose` | One brush stroke. `pool` lists the variants (from 0, as `variant` counts) a `random` fill draws from; left out or empty, it draws from all. `mask` `water` makes a terrain stroke paint only the cells whose ground is water, the game's or a mod ground of the water kind; any other cell changes only where the corner rule needs it for the painted cells. `value` is a terrain class or object code from `brushes`, a height change (-31..31, not 0), the height with `set`, or 1 to close and 0 to open a cell. With `forest` the stroke is the object brush's Forest stroke and `value` is left out: it plants the object classes `kinds` over `share` per cent (1..100, default 25) of the open cells it covers, or with `thin` removes that share of those classes. A forest stroke draws from the window's stroke seed, so two strokes over one map plant different cells. A height stroke works as Height brush below states. `bridge` is the Bridge brush's drag: `value` 1 lays bridge structures over the cells the stroke covers, as the left button does, and 0 takes them away, as the right button does; each centre covers a rectangle of at least 3x2 cells, `2*radius+1` on a side, and `shape` is refused. As for the other planes, the cells between two centres are not filled, so a span takes every cell on it. |
| `add_record` | `kind`; optional `x`, `y` for a record on a cell; optional `values` by step key; `parts` for a `Message`; `area` (`[x0,y0,x1,y1]`) for an `Enchantment` trap area | The Add window, step by step with its defaults and checks. `add_steps` lists the steps and choices. A unit's steps are identity (who the unit is: a creature's Units row, a person's Humans row or a named character's NPC record, each choice's value as `add_steps` lists it), owner, group and cell; a unit, structure or drop zone is refused on a cell of the border ring. Kinds: `Enchantment`, `Unit`, `Structure`, `Sack`, `Player`, `Trigger`, `Action`, `Condition`, `Message`. A `Message` takes `parts` alone (see `write_message`) and adds a new message page and an action that shows it, as the Add window's New message and the message editor's Apply do. An `Enchantment` with `area` instead of `x`, `y` is the trap area tool's drag on the Traps and spells palette: a trap of the first trap template on every cell of the area, as one edit and one trap set that Del removes whole. `values` holds `spell` and `power` alone; `power` is refused for a spell that takes none and takes the step's default when left out. An area over cell 0,0 or off the map is refused with the window's words. |
| `set_field` | `kind`, `index`, `key`; `value` (number) or `text` | The field prompt (F). `record` lists the keys. A structure's own name, like a unit's, is the text field `name`, kept in the map's page `structures.txt` (`units.txt` for a unit); an empty text returns the class's name. A unit's `identity` takes an identity value: the kind in the high 32 bits (0 creature, 1 person, 2 named character) and, in the low 32 bits, the Units row, the Humans row or the npc record; `record` and `add_steps` list each value. A unit's `class`, `tier`, `definition`, `npc` and `npcflag` are read-only, and `set_field` refuses them with "the unit's ... key is read-only"; the identity writes them. |
| `set_fields` | `kind`, `index`, `fields` (a list of `{"key","value"}` for a number or `{"key","text"}` for a text) | A script record popup's Apply: one edit. |
| `set_object` | `kind`, `index`; optional `fields`, `cell` (`[x,y]`) | The object popup's Apply: fields and a move as one edit. |
| `move_record` | `kind`, `index`, `x`, `y` | A drag on the map. A unit or structure is refused on a cell of the border ring. |
| `clone_record` | `kind`, `index`, `x`, `y` | Clone (C) and a click. Units, structures and sacks; a unit or structure is refused on a cell of the border ring. |
| `delete_record` | `kind`, `index` | Del. |
| `set_drop_cell` | `x`, `y` | The drop tool (D) on a map without drop zones. A cell of the border ring is refused. On a map that keeps drop zones it is refused, naming `add_drop_zone`, `move_drop_zone` and `delete_drop_zone`. |
| `add_drop_zone`, `move_drop_zone`, `delete_drop_zone` | `x`, `y`; `zone` (from 0) | The drop tool's click, drag and Del. A drop zone is a drop action of the map's script, so the report's `records` names an `Action`; its `drop_zone` names the zone. A cell of the border ring is refused. |
| `write_trigger` | `name`, `actions`; optional `conditions`, `once` (default true), `index` (default -1 adds a trigger) | The trigger wizard's Apply. Each row is `{"item", "params"}`, a condition also `comparison` when its comparison is chosen; `trigger_items` lists the items. A parameter is an integer (a `register` or `entry` parameter takes its number only; the wizard shows the names, and `mod_fields` scope `documents` reads them), `[x,y]` for a cell, `[x1,y1,x2,y2]` for an area, or a text: a dialogue file's name for a `dialogue` parameter, checked as the wizard checks the typed name, or a global's name for a `global` parameter (a global also takes its number; `trigger_items` lists the globals under the parameter's `choices`, `add_global` adds one). Two rows share the key `a.dialog`: a dialog from a message page (`source` 0) and from a dialogue file (`source` 1, then the dialogue's name); the row is the first of them that takes the parameters, so `[1, "talk"]` starts the dialogue file `talk`. A unit or group parameter is one of the choices `trigger_items` lists, or a unit of the hero band 10001..11000; any other value is refused. One action row of a call whose item shows a message page (`a.dialog`) may carry `parts`, as `write_message` takes them, and leave the message parameter out: the trigger and the new page its action shows are one edit and one Undo step, as the wizard's message editor writes them. The place that allows this is `writeTriggerDialogue` in `pkg/ui/mapeditorcommands.go`. |
| `copy_trigger` | `index` | The trigger window's Copy and the Tools menu's Copy trigger. The copy stands right after trigger `index`, the later triggers one index on; it has the original's pairs, comparisons, groups and fire-once flag, new conditions and actions of its own with the original's operations and parameters, and the name with the copy mark. Each message action of the copy shows a new page holding the text of the original's page at the copy, so a text written to either page later leaves the other. One edit and one Undo step, which removes the copy and its pages. A trigger with a drop action is refused with the reason and nothing is written. |
| `move_records` | `records` (`[{"kind","index"},...]`), `dx`, `dy` | A drag of a selection: units, structures and sacks move together as one edit. A record that would leave the map, enter the border ring (a unit or structure) or enter a closed cell is not moved: the report's `refusals` names it, as the window's drag does, and the other records move in the same step. |
| `delete_records` | `records` | Del on a selection. |
| `copy_records` | `records` or `area` (`[x0,y0,x1,y1]`, corners included); `x`, `y` | Ctrl+C and a Ctrl+V click on the same map. The copy's top-left lands on `x,y`. An area copy also carries the area's tiles, heights and objects. |
| `paste_into_map` | `map` (its place in `open_maps`, not the map shown), `records` or `area`, `x`, `y` | Ctrl+C on the map shown, a click on map `map`'s tab and a Ctrl+V click there: the copy lands with its top-left on `x,y` of that map as one edit of that map, and that map is then shown, so `undo` takes the paste back from its own history. A pasted unit's group takes a number no unit and no script of that map uses. The report compares that map before and after and names it as `map`. A paste the host refuses shows the map shown before again and changes nothing. |
| `copy_between_maps` | `from`, `to` (places in `open_maps`); one of `records`, `rule` (as `select_records` takes it; its units, structures and sacks) or `area`; optional `offset` (`[dx,dy]`, default `[0,0]`), `triggers`, `dry` | Ctrl+C on map `from`, a click on map `to`'s tab and a Ctrl+V click there, with each record landing `offset` cells from where it stands: the same clip and paste as `paste_into_map`. With `"triggers":true` each trigger of `from` that names only copied records (by unit or structure number, or by a group whose units are all copied) is copied as `copy_trigger` copies one: new nodes, a new page with the same text for each message, a new dialogue for each dialogue it starts, its name kept, its unit, structure and group numbers naming the copies and its cells moved by `offset`. Paste and trigger copies are one edit and one Undo step of `to`, which is then shown. A record or trigger `to` refuses (outside the map, a kind its game lacks, a cell the paste refuses) refuses the call: the text reads `copy_between_maps changed nothing: <Kind> <index>: <reason>; ...` in the window's words, and nothing changes. The report adds `from`, `map`, `count`, `records` (each `kind`, `index`, `cell` on `to`, and `placed` or `refused`), and with `triggers` the `triggers` copied (`index`, `name`, `copy`) and the `left` ones that also name a record not copied (`index`, `name`, `names`). With `"dry":true` it answers that and changes nothing; the map shown stays. |
| `move_area` | `area`, `dx`, `dy`; optional `records` (default every unit, structure and sack in the area) | A drag inside a selection box: the records and the objects move, the tiles and heights stay. |
| `apply_to_records` | `rule` (as `select_records` takes it) or `records`; one of `set` (fields as `set_fields` takes them), `move` (`[dx,dy]`), `delete` (`true`); optional `dry` | No window action: the window edits one record, or one selection, at a time. Each selected record takes its own command, `set_fields`, `move_record` to its cell plus `dx,dy`, or `delete_record`, and all of them are one edit and one Undo step. A move runs the record furthest along `dx,dy` first; a delete takes units, structures and sacks, the highest index of each kind first, as Del on a selection does. Each value is checked per record as the field prompt checks it. When any record refuses, the call is refused, nothing changes, and the text reads `apply_to_records changed nothing: N of M records refuse; <Kind> <index>: <reason>; ...`, each reason in the words `set_field`, `move_record` or `delete_record` gives for that record. The report adds `count` and `applied`: each record in the order its command ran, with `fields` (`key`, `from`, `to`), `from` and `to` cells, or `delete`. With `"dry":true` the call answers `applied` with `refused` beside each refusing record, `dry` and the `refused` count, and changes nothing. |
| `set_units_group` | `units` (unit indices of one player), `group` | The group keys (Ctrl+0..9) and the To group question. `group` 0 takes the units out of their groups; -1 is a new group, the lowest free number. |
| `select_group` | `group` (1..9) | The number keys 1..9: recalls the group and frames it. The report's `selected` names the group's units after the call, with `note` and `refusals` as the selection commands give them; a number no group carries changes nothing and says so in `note`. |
| `add_stock` | `unit` | K on a selected unit: the unit's shop stock. |
| `add_item_recipe` | `kind` (`Stock`, `Sack`), `index`, `item` (from 1) | I and its item prompt. The recipe's `spell` and `power` fields then take any spell of the game; on a weapon the spell's choice label says when it is cast, or that it helps the one struck or does nothing. For Control Spirit `power` changes nothing. `power` takes 0..255 on a weapon, a staff and a scroll and is refused above; 101..255 makes the spell stronger by its own rule. On a weapon `spell` also takes Poison Cloud's number plus 256: the poison goes on the wounded unit with no cloud, and the map must be extended first (`.almx`). |
| `write_message` | `parts`; `page`, `action` or both | The message editor's Apply. `page` alone rewrites that page; `action` alone gives the action a new page; both point the action at the page and rewrite it. A part is `{"body"}` for a new card, with `source` for a card the page holds (`messages` lists them) and optional `speaker` or `speaker_unit`; a card of the page left out is struck. `speaker_unit` is a unit index: the part names the speaker record bound to that unit, which shows the unit itself (`docs/mods/MODS.md`, Speakers); a unit with none gets one first, with no picture, as its own undo step. The unit needs a script number no other unit holds, on a map that lives in a mod. Parts of `add_record` and `write_trigger` take it the same way. |
| `add_box_area` | `area`; optional `trigger` (default -1, a new trigger) | The box area tool (L) and its trigger choice: one more box condition pair on the trigger. A trigger with three pairs is refused. |
| `set_goal_target` | `goal`, `kind` (`Unit`, `Structure`), `index` | A pick from the Goals (G) report. `goals` lists the goals and the kind each takes. |
| `set_map_field` | `scope` (`metadata`, `pages`, `package`), `key`, `value` | The Metadata (M) and Pages (X) prompts and the mod package window (W). `map_fields` lists the keys. The package keys `folder`, `folder-open`, `newmod`, `closemod`, `unpack`, `unpack-replace`, `output`, `source` and `map` open, close or switch what W edits; `set_map_field` refuses them and `set_mod_field` sets them. |
| `randomize` | `plane` (`terrain`, `heights`); optional `verbose`; for `heights` also optional `cells_per_hill` (64, 4..65536), `size_from` (3), `size_to` (8, radius 0..16), `height_from` (8), `height_to` (32, 1..127), `hollows` (50, percent), `shape` (`smooth`, `step`), `start` (`present`, `even`), `even_height` (64), `lowest` (0), `highest` (127), `relief` (`hills`, `noise`) | Ctrl+E and the Random heights window of Ctrl+Shift+R. `relief` `noise` is the original editor's command: every height but the 8 cells next to each edge goes 0 to 6 up or down, and no other setting counts. A setting left out takes the default. Every call draws another result and is one undo step; a second call adds to the first. A `from` above its `to`, or `lowest` above `highest`, is refused, and so is a relief setting with `terrain`. There is no `seed` argument: a call that sends one is refused as an unknown argument. |
| `resize_map` | `width`, `height`; optional `anchor` (`top-left` default, `top`, `top-right`, `left`, `center`, `right`, `bottom-left`, `bottom`, `bottom-right`), `crop`, `dry` | No window action. Gives the map new sides as one edit and one Undo step, in both games. The old tiles, heights and objects keep their place at the anchor, every old cell with its height and object byte, the second game's 8-cell band included; on `center` the odd cell goes right or down. A new cell holds the new map's tile and height (grass 0x11, height 64) and no object. Units, structures, sacks, traps with their source and target cells, script cells and areas, and second-game music areas move with the old cells. A side outside 8..256 is refused with the bounds. A record or script node whose first cell would fall off the map, or on a cell `add_record` refuses its kind (in the first game the border ring for a unit, structure, sack or drop zone; in the second the unit band and a structure 8 or fewer cells from an edge), refuses the call, naming each as kind, index and cell; a map that already holds such a record is refused on any resize until it moves or `crop` removes it. With `"crop":true` each is removed as `delete_record` removes it, a drop zone as `delete_drop_zone` removes it, a trap alone (its trap set keeps the traps that stay), and a removal those refuse (a script node a trigger still names) refuses the call. The report adds `anchor`, `offset` (where the old top-left cell lands), `moved` and `removed` (`kind`, `index`, `from`, `to`); `removed` is every record the removals took, one without a cell (a drop zone's trigger, a unit's `Stock`) by `kind` and `index` only. A structure's footprint is not judged, only its cell. With `"dry":true` the call answers them with `outside` and `dry` and changes nothing. |
| `add_global` | `{}` | The trigger wizard's New global choice: the Globals page's adder gives the open map's mod a global of the first free number, named `global<number>`, as one edit. The report names it as `global` (its number) and `name`; `write_trigger` takes either at a global parameter and `set_mod_field` scope `globals` renames it. A map outside a mod is refused. |
| `name_variable` | `number`; optional `to`, `name` | The Name... prompt: names the variable `number`, gives it the number `to`, or makes it when no variable has the number, as one edit. An empty `name` removes the name. Every tool takes and answers a variable's number, never the cell the game keeps it in. |
| `move_variables` | `{}` | The report's Move variables: each variable a `variable-cell` warning names gets a free cell, as one edit. |
| `set_texts_inside` | `on`; optional `extend` | The File menu's and the save window's Texts inside the map switch: on, the save writes the map's pages into the map's texts record. The switch takes no undo step, as in the window; the report names it as `texts_inside`. An original map is refused with the Extended map question's title and reason unless `"extend":true` answers it as its Extend and apply button does: the map is extended as one edit, which `undo` takes back, and the switch turns on. |
| `set_layer` | `layer` (a toolbar switch key, such as `border`, `areas`, `drops`, `footprints`, `issues`, `heightlabels`, `passview`, `grid`), `on` | A press on the toolbar button or menu row of `layer`, only when its state differs from `on`; an unknown or disabled switch is refused. The report adds `layer` and `on`, the layer's state after the call. |
| `fold_script` | optional `extend` | By default the triggers of an extended map fold back into the original trigger records; with `"extend":true` an original map's triggers move into the Againrom script record (the question an edit the original records cannot hold asks). One edit. A fold the original records cannot hold is refused in the question's words; a fold of an original map and an extension of an extended map are refused. Any typed edit that meets the Extended map question is refused with its title and reason and names `fold_script` as its answer. |
| `test_play` | optional `hero` (0 man fighter, 1 woman fighter, 2 man mage, 3 woman mage), `party` (`[{"card","rows"}]`), `standard`, `confirmed` | Test play (F5), its notice and its party window. The map plays as it stands, unsaved edits included; the map, its file and its history stay as they are. An error of the map report refuses it and opens the report, as the window does. Warnings the notice lists refuse it with their lines unless `"confirmed":true`, as the notice's Continue does. Where the party window asks who plays, the call is its Start: without `party` the choice the window would open with; with `party` each card that plays by its key (`hero` is the map maker's hero) with the rows it comes with (`skills`, `spells`, `best`, those the card is offered); a card left out does not play. `hero` is the kind of hero the cards stand beside and `standard` the switch of a mission that declares its own party. Both are kept as the window keeps them. The report answers `played` and, with the party window, `party`: `hero`, `rows`, each card's `card`, `name`, `plays`, `rows` and `offered`, and `standard`. |
| `undo`, `redo` | `{}` | The window's Undo and Redo, the same function: it leaves a drag or pick and keeps an open message page on a page the map still holds. |
| `write_dialogue` | `name`, `nodes`; optional `folder` | The dialogue window's Apply, through the one dialogue writer. `folder` `dialogs` writes the open mod's own `dialogs/` folder, the talks of the towns file's tavern and inn rows, as one undo step of the mod that Save mod writes. A reply there is `{"text", "next", "unavailable", "take", "offer_when", "set"}`: `take` takes the row's quest, `offer_when` is an offer row's `when` list and `set` the list of global changes, both as the text the file holds (`[{ won = 30 }]`, `[{ global = 1, add = 1 }]`); a map's `once`, `mark`, `when`, `do`, `conditions` and `actions` are refused there, and `take`, `offer_when` and `set` in a map's folder. Without it the call writes the open map's folder. A node is `{"id", "name", "text", "speaker", "next", "voice", "replies"}`, with `speaker_unit` in place of `speaker` as `write_message` takes it (a read gives `speaker`); `text` is by language (`en`, `ru`) and, on a node, by language and hero variant (`ru_woman`, `ru_man`, `ru_mage`, `ru_fighter`, `ru_woman_mage` ...), one variant family per node. A reply is `{"text", "next", "once", "mark", "unavailable", "when", "do", "conditions", "actions"}`: `do` names existing actions by number, `when` existing condition rows, a condition pair `{"left", "right", "cmp"}` or a starting hero condition `{"hero"}` (`warrior`, `mage`, `male` or `female`), and `conditions`/`actions` are new rows as `write_trigger` takes them (the window's new-action route). A once reply with no `mark` takes a free number; a new `mark` that is a variable's number is refused. A name the map's mod holds is replaced in place: every trigger that starts it keeps starting it. A draft that breaks a file check is refused with every check. |
| `delete_dialogue` | `name`; optional `folder` | The dialogue window's Delete. A dialogue a trigger starts is refused, naming each trigger and its starting actions, `Mill (#5)`; in `folder` `dialogs`, a talk a tavern or inn row names is refused, naming each row. |
| `replace_text` | `find`, `replace`; optional `scope` (`all`, `messages`, `triggers`, `dialogues`, `strings`; default `all`), `lang` (`en`, `ru`), `regex`, `dry` | No window action. One text reader reads the open map's message pages part by part, its triggers' text fields, its dialogues (each node in every language and hero variant, and each reply) and the open mod's strings files, which hold the mission titles and briefings and every page's texts. Each hit is listed in `hits` (`scope`, `where`, `lang`, `old`, `new`; a map text has no `lang`, and `lang` leaves map texts out). A real call writes the changed pages, trigger fields and dialogues as `write_message`, `set_fields` and `write_dialogue` write them, as one edit and one Undo step of the map, and the changed strings through the strings files' row step as one more Undo step of the mod; `steps` counts them. A part the map refuses refuses the call: `replace_text changed nothing: <reason>`, and nothing changes. With `"dry":true` the call answers `count` and `hits` and changes nothing. |
| `new_mod` | `id`, `title` | The mod window's (W) start page: its id and title fields, then Create. W opens when it is not shown; an open mod is refused. A map open in the window goes into the mod as a draft no mission row names, and W shows its Maps page, where the answer to When this map is played (`playwhen`), `add_map_to_mod` or `place_mission` make it a mission keyed by the map's name. |
| `add_map_to_mod` | `path`, `kind` (`guest`, `replace`, `byname`, `draft`); `number` for `replace` | W's Maps page. `path` is a map its list holds (`maps/name.alm`) or a map file of the computer, which Add maps copies in alone with its pages and labels first; then the map becomes a guest mission, the replacement of mission `number`, or the by-file-name row. The result's `map` is the map's path in the mod. |
| `place_mission` | `mission`, `kind` (`draft`, `guest`, `replace`, `campaign`); `number`, `after`; `class`, `sex` (kind `campaign`: the mission stands on the line of those starting heroes only) | W's Maps page on one map of the open mod. `mission` is a row's key, or a draft's map path. A draft becomes a mission as When this map is played makes it one; a mission changes through the fields `kind`, `after` and `number` with its row chosen; `draft` takes the row away through Remove and keeps the map. `replace` names the campaign mission `number` it replaces; `guest` takes `after`, the mission whose win starts it, and `number`, the number it runs as. `campaign` inserts a mission or a draft into the campaign chain after mission `after` (required) through the Graph page's place field: the rows' `AutoGetMission` lead the win of `after` to it and its win to the mission `after` led to, so 10 → 20 becomes 10 → 11 → 20 and a second call after 11 makes 10 → 11 → 12 → 20. `number` is any free side number: neither the install nor the mod uses it, it is no multiple of ten and, where a link leads into it, it is above the main mission the campaign stands on. None takes the page's choice, between `after` and that successor. A guest after a mission that leads to another mission stays refused. The game's mod reader checks the rows and a refusal changes nothing; the mission keeps its key, so a save that waits for a guest finds it at its new number. The Graph page shows the mission at its new place. `state`'s `missions` list each map of the mod with `key`, `map`, `kind`, `number` and `after`, drafts with `kind` `draft`. |
| `press` | `key`; optional `field`, `value` | A click on a control of the shown popup. `state`'s `buttons` list each control: `key` (`apply`, `cancel`, `delete`, `button.N`, a row's action such as `addreply`, W's button and row keys), `field`, `value`, `caption`, `disabled`. |
| `set_popup_field` | `key`, `value` | Sets a field of the shown popup as the person does: a choice by its number or label through the field's drop-down and its groups, a text or number typed over the field. W applies the field as its Enter does; any other popup keeps the draft until `apply` is pressed. `state`'s `fields` list `key`, `label`, `kind`, `value`, `choice`, `enabled` and `focus`; a repeated key reads `key#2`. |
| `editor_mode` | `mode` (`map`, `mod`) | The switch under the top bar, W and F7. The Mod mode fills the work area with the mod's list and pages; the Map mode comes back with its camera, palette, armed choice, selection and undo. The answer gives the `mode` that stands, `state` names it as `home.mode`, empty with nothing open. Refused for `mod` with no mod open, for `map` with no map open, and with the reason when the window keeps its mode. Every other tool acts on the map and on the mod in either mode. |
| `mod_page` | `name` | W's tab of that page: `about` (About the mod: the whole mod's fields), `missions` (the Maps tab: the chosen map's settings), `graph`, `worldmap` (`world map`), `terrain`, `items`, `characters`, `adjustments`, `spells`, `dialogues`, `towns`, `bodies`, `screens`, `settings`, `speakers`, `globals`, `creatures`, `structures`, `objects`, `documents`, `dolls`, those the mod shows. `companions` shows the Characters page, where companion joins stand. `state` answers `mod_page`, `mod_pages` and `mod` (`open`, `id`, `packed`, `asks`). |
| `set_mod_field` | `scope`, `key`, `value` | Sets a field of a scope of W or presses one of its action fields or buttons, through W's own field and button route; one call is one undo step. The scopes are `worldmap`, `terrain`, `items`, `characters`, `adjustments`, `spells`, `towns`, `bodies`, `companions`, `screens`, `settings`, `speakers`, `globals`, `creatures`, `structures`, `objects`, `documents`, `dolls`, `installfiles`, `dialogues`, `campaign.N` (the Graph page's mission N), `handout` (the Graph page's pick), `addmap` (its add-map form) and `package` (About the mod and the Maps page together). Of the shown map `package` takes `playwhen` (0 not played, 1 after a mission, 2 instead of the game's mission; 0 is refused for the last mission of a map whose file name is a mission's number), then `playafter` or `playinstead` with the mission, `anothermission` (one more mission on the map), `mapmission` (which mission of a map of several the page shows) and `openmap` (opens it on the field). A choice takes its number or label; a value the page refuses is refused in the page's words and changes nothing. A question W asks first comes back as `asks` and nothing changes until it is answered; `confirmed` is taken only for the key `asks` names, and with no question pending it is refused and the mod stays as it was. `folder` takes a mod folder, mod.toml or packed mod to open, or a folder that does not exist yet to make a mod in; `folder-open` takes a mod folder, mod.toml or packed mod, or empty to close the mod; `closemod` closes it; `newmod` makes a mod from the open map and is an unknown key while a mod is open. With unsaved changes in the open mod, `folder` (an existing folder), `folder-open` and `closemod` ask the leave question, as the window does: `asks` names the key `folder-open` and the value `confirmed`, which drops the changes and goes on to the folder (or closes the mod); the question stays open, so another tool call is refused until `key` `escape` closes it or `confirmed` answers it. `save` saves the changes first. Refused because only a person can answer them: `folder.pick` and `output.pick` (the system folder window; set `folder` or `output` to the path) and `open` (the system file window; `folder-open` takes the path). `close` is refused: it only hides W. The `adjustments` and `objects` pages have no `read_` or `write_` tool: `mod_page` shows them and `set_mod_field` with their scope sets one field at a time. `objects` takes `newobject` (a png path), `object.N.name`, `object.N.tree` (1 Trees, 0 Objects), `object.N.picture`, `object.N.remove` and, with the other game's install named, `objectimport`; `adjustments` takes `adjust.KEY.N.FIELD` (KEY a mission, N its adjustment, FIELD `character`, a statistic or skill, a gear field or `documents`). |
| `write_mission` | `mission`, `fields` (each `key`, `value`) | Several fields of one mission row of the open mod in order, as W's Maps page sets them with the mission shown, as one edit and one undo step. `mission` is a row's key, or the map path of the one row of that map. The keys are the row's own fields: `kind`, `number`, `after`, `key`, `guest`, `gold`, `class`, `sex`, `report`, `landing` (`2` the main party, on any row: a campaign or replacing row, or a guest row played after a win; `0` one companion; `1` is refused unless the row already holds a party array), the party's `party.N.*` fields and buttons, `missiontitle.LANG` and `missionbriefing.LANG`. `passage` (`map`, `brief`, `none`, empty for the game's default), `briefing-screen` (`scroll`: the mission's scroll open at the top of the world map before the passage; `none` or empty for no scroll) and `map-point` (`X,Y`, empty to take it away) are written as W's World map page writes them, on the campaign's first mission too. `AutoGetMission` (the successor) and a campaign or replacing row's route fields go the Graph page's mission route, as the window sends them. A field the page does not offer the row (a mod field such as `title`), or shows as a line (`chapter`, and `carry`, the read-only line naming the town or map where a companion landing's record joins, or that none does), is refused; a change the page or the game's mod reader refuses is refused in its words, and the fields before it in the same call are not kept. The row buttons `up`, `down`, `remove`, `add` and `source` are refused and named to their tools. The chosen row stays chosen. |
| `move_mission` | `mission`; one of `number`, `step` (`up`, `down`), `place`; with a mission number as `place` also `class`, `sex` (the line of those starting heroes only) | One edit. `number` renumbers the mission through its number field: a guest or added mission moves its chain, its hand-outs and its references with it. `step` moves its row up or down in the mod's missions file. `place` puts an added mission at another place of the campaign graph as the Graph page's place field (`set_mod_field` scope `campaign.N`, key `place`) does: a mission number it then follows, a choice of that field, or a hand-out row's pick. A draft map with a mission number as `place` becomes a campaign mission there, as `place_mission` `kind` `campaign` makes it. |
| `remove_mission` | `mission`; optional `confirmed` | The Maps page's Not played on the mission; the map stays in the mod as a draft. When successors follow the mission the page asks to reconnect them first: `asks` names `mission`, the key `remove` and the value `confirmed`, and nothing changes. `remove_mission` with `confirmed` true, or `set_mod_field` `package` `remove` `confirmed` (the window's confirm button), answers it on that mission, not on the chosen row. `confirmed` with no question pending for that mission is refused. |
| `link_missions` | `mission`; `after`, `successor` or both; with `successor` also `class` (`fighter`, `mage`), `sex` (`male`, `female`) | One edit: `after` is the Maps page's After mission field (the mission whose win starts a guest), then `successor` the Graph page's successor field (`0` keeps the install's, `-1` none, else a mission number). `class` and `sex` set the successor of those starting heroes and leave the others' as they are; `-1` then gives them the one mission the others are led to. A link that would leave one hero without a next mission beside another who has one is refused, and so is a link for heroes of whom none plays `mission`. A link the game's mod reader refuses, such as an added mission no successor or hand-out reaches any more, is refused. |
| `add_open_map_to_mod` | optional `mod` | File > Add to a mod, for an open map of no mod: the map with its texts is copied into the mod, the copy becomes the open map and the first file stays. `mod` is a listed mod's name or a mod folder; without it nothing changes and the result lists the mods with the file the copy would take. |
| `make_mod_from_map` | `{}` | File > Make a mod from this map: a new mod folder named for the map, with a copy of it, its texts and one mission that plays it. |
| `add_maps_from_folder` | `folder` | The Add maps button under the mod's list, over a folder of the computer: each map with its pages and labels becomes a draft no row names. The result's `maps` are their paths in the mod. |
| `copy_mod_maps` | `from_mod` (another mod's folder or packed file), `to_mod` (the open mod's id), `maps` (mission keys or map paths of `from_mod`) | The From another mod button under the mod's list, as one edit: each map with its pages, labels and dialogues, placed as Add maps places a map, and the speaker records it is bound to or its dialogues show, with their pictures. A map that replaces mission N there (by its row or its file name) replaces N here; a guest mission's map becomes a guest mission here as Make mission makes one; any other map stays a draft. A number the open mod already replaces (`mission N is already replaced by a mission of the mod`), a speaker number it holds for another record, a map kept per language and a name `from_mod` does not hold refuse the call in W's words and change nothing. The result's `maps` and `missions` are what it added. |
| `renumber` | `kind` (`mission` or `global`), `from`, `to`; optional `dry` (`global` only) | `kind` `mission`: the Maps page's number field of the row numbered `from`, as `move_mission` `number` writes it, as one edit: a guest or added mission moves its chain and hand-outs with it, and the graph shows it at `to`. The result adds `mission` (the row's key), `from` and `to`. A number another mission holds is refused in the page's words and nothing changes; a number no row holds is refused (`the open mod has no mission number N`), and a number two rows hold names both. `kind` `global`: the Globals page's row of global `from` takes number `to` (its name, start value and notes stay), every check and action node of every map of the mod whose first slot names `from` takes `to`, and every hand-out row whose condition names `from` takes `to`, as one undo step. The open map's nodes change through the Script panel's value field; the other maps of the mod change as drafts, which the next Save writes; no map outside the mod is read or written. The result adds `row` (`name`, `id`), `maps` (each `map`, `nodes`, `open`), `offers`, `dry` and `note`. Refused, changing nothing: a `to` another global holds (naming it) or that a map names without a declaration, a `to` outside 1..1024, a `from` the mod does not declare, a map of the mod that cannot be read, a global node whose first slot is not a plain number, that is int, constant, X or Y (naming the map, the node and the slot type: the global it reads is not known), and a map that names `from` while it is open in another tab (close the tab first). `dry` true answers the same result and changes nothing. A game saved before the call loads the global at its default value: the save file still holds the value under the old number, but the mod no longer declares that number, so the load drops it; the result's `note` says so, on a `dry` call too. |
| `write_handout` | `pick`, `fields` (each `key`, `value`) | Several fields of one town or hand-out node, as the Graph page's pick fields set them, in order, as one edit: `building`, `npc`, `town`, `chapter`, `mission`, `topic`, `kind`, `from`, `stages`, `won`, `global`, `globalcmp`, `globalvalue`, `off`, `remove`, and a town's `add.BUILDING`. `pick` is a node's `pick` from `mod_missions`; the result's `pick` is the hand-out the write leaves, which the Graph page then holds selected. |
| `write_town_offer` | `town`, `building`, `mission`; optional `npc`, `fields` | A town node's `add.BUILDING` field (the tavern takes `npc`), then `fields` on the new hand-out, as one edit; the result's `pick` names it. |
| `write_terrain`, `write_characters`, `write_items`, `write_spells`, `write_towns`, `write_bodies`, `write_companions`, `write_screens`, `write_settings`, `write_speakers`, `write_globals`, `write_files` | `rows` (each `key` or `add`; optional `value`, `fields` (each `key`, `value`), `remove`); optional `confirmed` | Rows of that W page as one edit and one undo step, each edit through the page's own route. A row with `key` (`ground.GROUP`, `character.N`, `adjust.KEY.N`, `item.KEY`, `weapon.KEY`, `change.N`, `material.N`, `treasure.KEY`, `spell.NAME`, `global.all`, `town.ID`, `offer.TOWN.CHAPTER.NPC`, `offer.TOWN.CHAPTER.NPC.when.N`, `inn.TOPIC.NPC`, `inn.TOPIC.NPC.when.N`, `body.N`, `weapon.N`, `join.N`, `screen.N`, `screen.N.text.M`, `screen.N.items.M`, `screen.N.rows.M`, `setting.N`, `speaker.N`, `global.N`, `install.PATH`, `held.FILE`, as `read_<page>` lists it, a row under another row included) changes its `fields` in order and is removed after them when `remove` is true (an offer's removal is its `drop` button, which switches a game offer off); a row with `add` is new: the page's add field (`newground` with a png or bmp of the computer, `new` or `change` with a character source's number or label, `new.armour`, `new.weapon`, `new.change`, `new.material` with a game item's number or label, `new.treasure` with a png of the computer, `add` with a character's number or label (an offer in the first chapter the character has none), `newbody` with a png of the computer, `newweapon`, `newjoin`, `newscreen`, `newaction`, `newsetting`, `newspeaker` with a png of the computer, `newglobal`), or a row's add field after its key (`screen.0.addline`: a body row at the end of that screen; `offer.1.10.9.addwhen` or `inn.TOPIC.NPC.addwhen` with a condition kind: a condition at the end of that offer's when list), and its `value`, then its `fields`. An edit that gives a row a new key (an offer's character or chapter) names the row by the new key in the result. The spells, adjustments and files pages add no row. A field key is the part after the row key, such as `name.en`, `label.ru`, `max`, `talk`, `sprite`, `icon`, `picture`, or on the files page an `install.PATH` row's language folder (`common`, `en`, `ru`), which imports a file of the computer as the mod's replacement of the install file PATH in that folder, held to the rule the game serves it by; `remove` on a `held.FILE` row (a file the mod holds under `files/`) presses its `drop`. A files write drops before it imports. A picture field takes a file path of the computer and imports it into the mod in the same step, through the page's own import; an empty value clears a spell's picture and an item's sprite, as the window does, and a page that refuses an empty value refuses it in its words. New rows are made first, then the rows from the last up, so a removal never moves a row the call still writes. A row key the page does not show, a field the row does not show or shows as a line, and a value the page refuses are refused in the page's words and the call changes nothing; a choice value is checked as `set_mod_field` checks it. A picture over a file the mod holds already, which the page asks about, writes nothing and reports the held files, and W waits on the question, as `set_mod_field` asks it; the same call again with `confirmed` true replaces them, in the one edit with the call's other rows. `confirmed` with no question waiting is refused. A ground the terrain page adds asks the same when the mod holds a strip of its group. An edit that moves other rows of a kind the call names (removing an added weapon takes its material records off the page) is refused; write those rows in another call. The result's `rows` are each row's key after the write, empty for a removed row. A tavern row's quest fields are `missionkey` (a mission row of the mod with a key, by number or key; 0 none), `talk` (a `dialogs/` file by number or name; 0 none), `talkopen` (shows the talk in the dialogue window), `lasts`, `speaker` (a speaker record of the mod by its number; 0 none) and `town` (0 leaves `town` absent: Plagat); a `speaker.N` row's `figure` takes a choice's number or a tavern sheet's name (`HeroMage`; 0 none); a `when.N` row shows its kind's fields of `kind`, `won`, `global`, `globalcmp`, `globalvalue`, `chapter`, `cmp`, `companion`, `in`, `hero`, and `remove`. |
| `publish_mod` | optional `output`, `confirmed` | W's Publish button after setting the publish folder when `output` names one. Unsaved changes ask `publish-save` and an existing packed file asks `publish-replace` in `asks`; `confirmed` true answers the question pending for the folder W holds and is refused with none, and refused together with `output` (set `output` in one call, answer the question it asks in the next). The result's `published` is W's save note naming the packed file. |
| `import_mod_asset` | `kind`, `path`, or `confirmed` alone | W's import of a file of the computer into the mod's assets, through the package scope's import key: `assets/KIND/NAME`, NAME the file's name in lower case, `kind` one of `items`, `bodies`, `speakers`, `towns`, `spells`; one undo step, written by the save. A file the kind's reader refuses is refused in its words. A file the mod holds under that name asks `import-replace` in `asks` and nothing changes; `confirmed` true answers it and is refused with no question pending. The result's `imported` is W's note naming the file. |
| `move_old_files` | `{}` | W's Move old paths button: the files the mod's rows name on old paths are copied to their places, the rows rewritten and the old files removed in the mod's folder at once; the undo history ends there. Refused over unsaved changes, in W's words. The result's `moved` is W's note. |

A spell's formula tables are fields of its row: `read_spells` gives `power`, `damage_factor`, `range_bonus`,
`duration_factor` and `magnitude` for each table the spell reads, and `write_spells` takes each as its whole
list parted by commas, numbers and `own` (the spell's own rule at that row), empty to remove the table. `set_mod_field` with scope `spells` does what the
page does with the chosen spell: `table.KEY` opens a table, `table.step` with a row number chooses its row,
`spell.entry` sets that row's entry (empty takes it back), `table.back` leaves it. While a table is open
`mod_fields` lists its rows as lines: the index, the entry, the game's entry, then the number a cast takes
with the mod and in the game where the entry is a factor.

`import_mod_rows` takes `from_mod` (another mod's folder), `page` (`items`, `spells`, `towns`, `bodies`,
`companions`, `settings`, `speakers`, `globals`), `keys` (row keys of that page in `from_mod`, as
`read_<page>` lists them there) and optional `rename` (an object, row key of `from_mod` to key here),
`replace` and `dry`. The other mod is read as `diff_mods` reads it; each row becomes one row of the page's
whole write, as `write_<page>` writes it, so the call is one edit and one Undo step. A new row is made by the
page's add field (the armour's stand-in, the weapon's base, the body's or speaker's picture), which makes its
key here, then its fields are set in the page's order; a row every mod's page shows (`spell.NAME`,
`global.all`, `town.ID`) is written over the open mod's row of that key. A choice is written by its label;
a choice naming another row of the page (a material's weapon) names that row's copy when `keys` holds it,
else the open mod's row of the key `rename` gives or of the same key. A picture comes from `from_mod`'s
folder through the page's import (a packed `from_mod` with a picture is refused); a text comes in every
language through the row's text fields, under a key the page makes. `rename` gives a copied global or body
its name here, puts a copied row every mod shows over another row, or points a choice at a row of the open
mod. A row arrives as the game reads it: the lines the page shows but does not offer are copied
(`cast_row`, `burst_row` and `imported` of a spell, `moveticks`, `attackticks` and `idleticks` of a body
whose frames differ), and a row that is off (an armour, weapon or change showing `state`, a town showing
`on`) arrives off; a town here that is off is switched on before a copied town that is on is written. A
picture one write names twice is imported once. The result's `rows` maps each key of `from_mod` to its key here; `files` (`row`, `field`, `file`),
`texts` and `renames` list what came. `dry: true` answers the same lists with `rows` as the planned writes
(`from`, `key`, `add`, `value`, `fields`) and changes nothing. Every refusal is
`import_mod_rows changed nothing: <reason>` and changes nothing: a row the page refuses in its words (a
global name the mod holds), a row naming a row neither copied nor held (named), a held picture (the
import's question, then `call it again with the same arguments and replace true to replace`), a kind not
copied (terrain grounds, characters, screens, town offers, a body for a weapon, files), and a row showing
any other line or action, as `row "<key>" shows <field> (<value>), which the <page> page cannot write`:
a body, join or speaker that is `off`, a speaker's `bound`, and `kept`, the keys of the row's file no page
writes (a spell's `rays`, `effect`, `heal_hostile`, `self_cast` or `area_hits`, an armour's `layer` or
`figure`, a body's `selection`, a town's `description`, `hooks`, `offers`, `missions` or `cite`). `dry`
refuses the same.

The window commands (`new_mod`, `add_map_to_mod`, `place_mission`, `press`,
`set_popup_field`, `editor_mode`, `mod_page`, `set_mod_field`, `write_mission`, `move_mission`, `remove_mission`,
`link_missions`, `add_open_map_to_mod`, `make_mod_from_map`, `add_maps_from_folder`, `copy_mod_maps`, `import_mod_rows`, `renumber`, `write_handout`, `write_town_offer`, `publish_mod`, `import_mod_asset`,
`move_old_files` and the `write_<page>` tools) need no open map, run while a popup field holds
the keyboard, and answer the window's state: `fields`, `buttons`, `note`, `mod`,
`mod_page`, `mod_pages`, `missions`, `popup`, `dropdown`, `prompt_open` and
`changed`.

### Height brush

A height `paint` is the window's height stroke (`pkg/game` `paintStroke`
over `pkg/mapedit` `Brush`); no other route writes heights. `cells` are the
stroke's centres in order. The brush covers `radius` cells around each
centre (a circle or a square of `shape`). The line between two centres is not
filled: the window's drag fills it from its pointer samples before the stroke,
and a typed stroke takes the centres as given, so a line takes every centre on
it. Three centres 9 cells apart with radius 4 cover 3 × 49 = 147 cells.

| Mode | `value` | Each covered cell |
| --- | --- | --- |
| `step` (default) | a change -31..31, not 0 | gains `value` once, however many centres cover it |
| `level` | a change -31..31, not 0 | takes the target: the first centre's height before the stroke plus `value`, clamped to 0..127; no blend at the rim |
| `smooth` | a change -31..31, not 0 | gains `value` × w / 64 around each centre in turn, w from 64 at the centre through 63, 59, 53, 45, 36, 24, 12 to 0 one cell past the radius (a cosine of the distance); a cell two centres cover gains twice |
| `set` without `flat` | a height 0..255, written clamped to 0..127 | only the first centre counts: the cells of a circle of radius at least 1 around it move toward `value` by the cosine of their distance, and the other centres are unused |
| `set` with `flat` | a height 0..255, written clamped to 0..127 | every covered cell of every centre takes `value` |

`level` with `value` 30 on a new map (every cell 64) gives 94: the target is
64 + 30, written to every covered cell. `smooth` with `value` 12 and radius 4
gives the centre +12 and a cell next to it +11 (12 × 63 / 64, rounded toward
0).
The brush bounds only some row steps (`TERR-245`, `TERR-251`), and a step above 31 can
remain. `step`, `level`, `smooth` and `set` with `flat` lower a covered cell
that stands more than 31 above the cell in the row above it, whether or not
that cell is covered; in the rows above the first centre's row they first
raise a covered cell that stands more than 31 below the cell under it.
`set` without `flat` bounds only the covered cells whose column distance from
the first centre is less than their row distance, each against its neighbour
towards the first centre's row (the upper cell is raised above the centre, the
lower cell lowered below it); the first centre's row and the other covered
cells are not bounded, so covered cells can stand 33 apart (`set` 127 at radius 2 leaves 89 over 56). A cell
the stroke does not cover never changes, so a covered cell can stand 32 or
more from an uncovered neighbour: `set` with `flat` 0 over a map at 64 leaves
steps of 64 below the circle's lower half. Horizontal steps are never bounded. `heights`
reads the stored result and `height_change` in the report counts it.

The Layers menu's height numbers show 64 as 0. `heights` and the report's
`heights` give stored heights; `heights` names that offset as `label_zero`.

Read tools answer JSON and change nothing:

| Tool | Arguments | Answer |
| --- | --- | --- |
| `record` | `kind`, `index`; optional `verbose` | The record, with `ScriptID` for a unit or structure, and every field in the shape `mod_fields` gives (`key`, `label`, `kind`, `value` as text, `enabled`, `choices`, as `mod_fields` lists them). A unit or structure also has the read-only field `script_id`; no tool writes it. A unit that sets a definition names it in `Definition`: the Humans row its npc flag or definition id reaches, or the id no row answers. A field with more than 32 choices lists none; `choices_omitted` names each such field and its count, and `"verbose":true` lists them all. A message action's page list holds every page of the map. |
| `records` | `x0`, `y0`, `x1`, `y1` | The records whose footprint meets the cell range, corners included. |
| `select_records` | `rule` | The records a rule selects, in the map's record order: `count` and `records` (at most 1024 listed), each with `kind`, `index` and the value of each term the rule names (`player`, `group`, `label` and `name`, `cell`, `fields` in the shape `record` gives). A rule is an object of terms, all of which a record meets; `{}` selects every record. Terms: `kinds` (a list of record kinds, any of them); `player` (a unit's or structure's owner slot as `record` reads it; other kinds have none); `group` (a unit's group as `record` reads it, 0 for none); `name` (the records the search field finds for that text, as `search` lists them, letter case aside); `area` (`[x0,y0,x1,y1]`, the records `records` reads for that range); `fields` (field key to the value `record` shows for it: an integer, or a text that is the value or the choice's label, for example `{"owner":"1: Self"}`). |
| `heights` | `x0`, `y0`, `x1`, `y1` | The stored height of every cell of the range, corners included, at most 4096 cells: `rows` top to bottom, each left to right, `range`, `min`, `max` and `label_zero` (64, the height the Layers menu shows as 0). A reversed range or a cell off the map is refused. |
| `add_steps` | optional `kind`, `x`, `y`, `values` | Without `kind`, the kinds `add_record` adds; with it, the steps in order with choices, defaults, whether each is asked, and a refusal of a given value. |
| `brushes` | `{}` | Planes, terrain classes with names and variant counts, object codes with names, largest radius and height change. |
| `check` | `{}` | The map report: every error and warning with its rule, record and cell. |
| `trigger_items` | optional `verbose` | The wizard's conditions and actions: item key, label, parameters with kind and default, comparison. A unit or group parameter's `choices` is `units` or `groups`: the list of that name at the top of the answer, which holds the placed units by script ID or the groups the map's units carry. A unit parameter also names `hero_band`, `10001..11000`, which any unit parameter also takes. A unit choice whose unit sets a definition names it, as `record`'s `Definition` does. With `"verbose":true` each parameter lists its own `choices`, the hero band's units included, and the two lists at the top are left out. A `heroclass` parameter (the starting hero class check) lists `choices` 0 warrior and 1 mage; the check is false in a mission with no starting hero. |
| `try_trigger` | `index`; optional `ticks` (1..320, default 1), `hold` (default false) | What one trigger of the open map does, unsaved edits included. The map starts in memory as test play starts it, with the hero alone when the map declares no party, at normal difficulty and with fixed random draws; nothing is written. The map runs to its first script pass and `ticks` ticks from there; a pass comes every 16 ticks, and every trigger of the map runs on it. `conditions` gives each pair's `left` and `right` (condition, text, `value`, and `why` when the game measured nothing), `compare`, `group` and `holds`, on the pass the trigger fired on, else on the last one; `tick` is that pass. `fires` says whether the trigger ran, `why` why not. With `"hold":true` the actions run as if every condition held; `conditions` still gives the true values. Each action's `did` lists what differs in the world right after it (`what`, the unit, number or cell, `from`, `to`; 100 at most, `total` counts all), `message` the page or dialogue shown (a page number without text is one the game keeps for its own notice), and `nothing` with `why` that it did neither. `after` is what differs at the end from the same run without this trigger's actions: a cast spell, a walk and a mission's end show there. `outcome` is `undecided`, `won` or `lost`. No script action has a sound of its own; the sound of a spell or a dialogue voice is not listed. A map that does not start is refused with the game's reason. |
| `map_fields` | `scope` | The fields of the Metadata or Pages prompt or of the mod package window, in the shape `mod_fields` gives. |
| `mod_fields` | `scope`; optional `verbose` | The fields of a scope of W, `set_mod_field`'s scopes, as its page shows them: `key`, `label`, `kind` (`text`, `number`, `choice`, `line`, `action`), `value`, `choice`, `enabled`, `group` (the row a field stands in), `of` (the row whose button it is), `help`, `pick` (the file extensions a value names) and `choices` (`value`, `label`, `shut`). `buttons` are the scope's controls that are no field, each with the `key` and `value` `set_mod_field` takes; `asks` is a question W waits on. A field of more than 32 choices lists them only with `"verbose":true`, else `choices_omitted` names it. A scope of a page W does not show is refused; a page that is empty lists no fields. |
| `mod_missions` | `{}` | The open mod's missions and campaign graph as data. `missions` are its rows in the order of the mod's missions file, drafts last: `key`, `map`, `kind` (`campaign`, `guest`, `replace`, `draft`), `number`, `after`, `successor` (`-1` none; absent keeps the install's), `links` in its place when the successor depends on the starting hero (`mission`, `class`, `sex`), `title`, `landing` (`0` one companion: `guest`, or a party of one installed character; `1` a party array the row already holds; `2` main party), `guest`, `chapter`, `gold`, `party` (`character`, `hero`, `level`), and when the row states them `passage` (`map`, `brief`, `none`), `briefing-screen` (`none`, `scroll`) and `map_point` (`object`, `record`, or `point` with `rect`, as the row's `map-point`). `graph` is the data the Graph page draws, from the reader the page itself uses: `nodes` by index (`node`, `kind` `start`/`mission`/`town`/`handout`/`film`, `number`, `title`, `key`, `place` `inn`/`shop`/`school`, `guest_after`, `column`, `row`, `marks` `map`/`flow`/`added`/`party`, `side`, `empty`, `destination`, `selected`, `pick`, `region`), `edges` and `routes` (`from`, `to`, `marked`, `heroes`), `mod`, and `refused`, `unbuilt` or `unread` when the mod's campaign is not built. `asks` is a question W waits on. A town's or hand-out's `pick` is what `write_handout` takes. |
| `diff_mods` | `a`, `b` (mod folders of the computer) | Read only; needs a mod open in W, whose pages read both mods. Each mod is read as W opens one, and the answer is `b` against `a`: `missions` (keys `added`, `removed`, `changed` in kind, map, number, after or successor), `links` (`KEY after N`, `KEY successor N`, and `KEY successor N female mage` for a link by hero), `pages` (per page of rows, named as `read_<page>` names it: row keys `added` and `removed`, and `changed` rows, each `key` and `fields`, a field's values in `a` and `b`), `files` (paths) and `texts` (per language, strings keys). A folder that holds no mod is refused, naming it. |
| `goals` | `{}` | The Goals (G) report: goal index, arm, text, `pick` (the kind a target takes, empty when the goal takes none), the script record and the target's cell. |
| `messages` | optional `page` | Without `page`, the message pages the map's script shows and their text; with it, the page's parts in order (`source`, `number`, `body`, `speaker`) and the speakers a part takes. |
| `unit_settings` | `index`; optional `fields` (number fields) | The unit settings window's preview: every field of the unit as it reads with the given values set. Nothing is written. Its fields, like `state`'s object fields, are in the shape `mod_fields` gives. |
| `dialogues` | optional `folder` | The dialogue files of the open map's mod: `name`, `nodes` (the count) and `started_by`, each trigger that starts it with `trigger` (its name or `#n`), `index` and `actions` (its actions that start it). With `folder` `dialogs`, the open mod's own `dialogs/` folder, drafts included, each `started_by` the tavern rows that name it as their talk (`trigger` is the row key `offer.TOWN.CHAPTER.NPC`). The map's folder and the mod's folder are read by one folder reader. |
| `read_dialogue` | `name`; optional `folder` | One dialogue as `write_dialogue` takes it, `nodes` with every reply's `when` and `do` as node numbers, and `started_by`. |
| `search` | `text` | The search field's (Ctrl+F) hits for `text`, in the order its list shows them: each hit's `category`, its row's `label` and the `record` (`{"Kind","Index"}`) or `group` (`player`, `group`, `units`) choosing the hit selects. The field matches within the names and texts the Objects tree lists, letter case aside. |
| `read_terrain`, `read_characters`, `read_items`, `read_spells`, `read_towns`, `read_bodies`, `read_companions`, `read_screens`, `read_settings`, `read_speakers`, `read_globals`, `read_files` | optional `verbose`; `read_files` also `filter` | That W page whole, from the page's own fields. The files page (scope `installfiles`) lists the files the mod holds under `files/` and at most 40 install files its filter matches; `filter` sets that filter first, as the page's filter field does, and it stays the page's filter, which `write_files` then sees. The terrain and spells pages show one chosen row at a time; their read gives every row (each ground the mod adds; each game spell and `global.all`), each as the page shows it when chosen. `fields` are the page's own (its add fields and lines), `rows` its rows in order, each with `key` (what `write_<page>` takes), `group` (the name over the row), `fields`, each field as `mod_fields` gives it with the key after the row key, and `rows`, the rows that stand under it (a town's tavern offers, a screen's paragraphs, lines or table rows). A text the page shows in one language (a character's name, a setting's label, an offer's talk, a screen's title or paragraph) is given in every language, `name.en` and `name.ru`, each read from its own language; a write of one language changes only that language. A shop's or a school's offer is no row of the towns page (`write_handout`). A field of more than 32 choices lists them only with `verbose`. |

### Script IDs, groups, the playable area and warnings

- **Script IDs.** A script parameter names a unit or structure by its script
  ID, not by its index. `add_record` answers the new unit's or structure's
  `script_id`; `record` gives it as `ScriptID` and the read-only field
  `script_id`; `trigger_items` lists the placed units' IDs, with the hero
  band 10001..11000, as a unit parameter's choices, and the groups the map's
  units carry as a group parameter's. `write_trigger` refuses
  a unit or group value outside those choices. The window lists heroes 1 to 8
  and keeps a loaded hero value. `check` names, under `script-reference`, a unit
  value above 11000, which no placement holds.
- **Item actions.** `write_trigger` takes `a.undress` (unit), `a.handitem`
  (unit, receiver, item), `a.dropall` (unit) and `a.giveall` (unit, receiver)
  beside `a.giveitem` and `a.takeitem`. `a.undress` needs an extended map:
  `fold_script` with `extend` true, then `save_as` to an `.almx`. The rows run
  in order, so `a.undress` and then `a.giveall` hand over the worn things too.
  In `try_trigger` a change named `worn` gives the worn place as `id` and the
  item's name in `from` or `to`.
- **Groups.** A unit's Add steps include `group`. Without a `group` value a
  new unit takes the lowest group number no unit of the map carries, so each
  unit added that way is a script group of its own; a `group` value always
  wins. `set_units_group` puts units in one group afterwards.
- **Playable area.** The border ring is the 8 cells next to each edge of the
  map (`mapload.Playable`); at load the game moves a unit placed there to the
  nearest inner cell. `new_map` and `map` answer `playable` as `x0,y0..x1,y1`
  (corners included), or `none` on a map of 16 cells or fewer on a side.
  `add_record`, `move_record`, `clone_record`, `move_records`, `copy_records`
  and the drop zone tools refuse a unit, a structure or a drop zone on a ring
  cell, naming the playable area in the refusal. A structure is judged by
  its cell, the footprint's top-left. Terrain, height, object (scenery) and
  passability strokes take ring cells, and so does a sack or a cell spell
  added on one. `check` warns of a structure whose footprint meets the ring
  (`structure-border`): one from a map written elsewhere, or one whose cell
  is playable and whose footprint reaches into the ring, which the edit's
  `warnings` then name.
- **Warnings.** An edit's `warnings` are the `check` findings on the records
  it touched; they come from the same rule table, so `check` gives the same
  rows for the whole map.

### Example: a small map from nothing

```text
new_map       {"width":32,"height":32}
brushes       {}
paint         {"plane":"terrain","value":<sand class>,"radius":4,"shape":"square","cells":[[16,16]]}
paint         {"plane":"height","value":6,"radius":2,"cells":[[8,24]]}
add_record    {"kind":"Player","values":{"name":"Rivals"}}
add_steps     {"kind":"Unit","x":12,"y":12}
add_record    {"kind":"Unit","x":12,"y":12,"values":{"identity":<creature>,"owner":<first owner>}}
add_record    {"kind":"Unit","x":20,"y":20,"values":{"identity":<creature>,"owner":<last owner>}}
add_record    {"kind":"Structure","x":10,"y":17,"values":{"kind":5,"owner":<first owner>}}
add_drop_zone {"x":13,"y":14}
trigger_items {}
write_trigger {"name":"Victory","conditions":[{"item":"c.heroarea","params":[<hero>,[18,18,22,22]]}],"actions":[{"item":"a.win"}]}
check         {}
save_as       {"path":"C:\\Maps\\small.alm"}
```

The values in angle brackets come from the reads before them: `brushes`
names the classes, `add_steps` the identity and owner choices, `trigger_items` the
condition's default hero. `TestMapEditorMCPBuildsAPlayableMapFromEmpty`
runs this session on a synthetic table.

### Example: a village whose chief's death wins

```text
new_map       {"width":32,"height":32}
add_record    {"kind":"Structure","x":16,"y":9,"values":{"kind":5}}
add_record    {"kind":"Unit","x":10,"y":10,"values":{"identity":<creature>}}
add_record    {"kind":"Unit","x":14,"y":14,"values":{"identity":<creature>}}
record        {"kind":"Unit","index":1}
add_record    {"kind":"Unit","x":18,"y":18,"values":{"identity":<creature>,"group":1}}
trigger_items {}
write_trigger {"name":"Chief","conditions":[{"item":"c.unitdead","params":[<chief>]}],"actions":[{"item":"a.win"}]}
check         {}
```

`new_map` answers `"playable":"8,8..23,23"`, so every placement stands in
8..23 on both axes. The second unit is the chief: `<chief>` is the
`script_id` its `add_record` answers, which `record` gives as `ScriptID` and
`trigger_items` lists among the `c.unitdead` unit choices. The first two
units take groups 1 and 2, one each; the third joins group 1 because the
call names it. A `c.unitdead` row naming a value the map does not hold,
such as 20001, is refused. `TestMapEditorMCPVictoryTriggerNamesTheUnitAddRecordReports`
runs this session on a synthetic table and finds the condition naming the
chief's cell.

### Example: a selection, a group, a stock, a message and a goal

```text
map             {"x":18,"y":14}
move_records    {"records":[{"kind":"Unit","index":2},{"kind":"Unit","index":3}],"dx":0,"dy":4}
set_units_group {"units":[2,3],"group":-1}
add_stock       {"unit":0}
add_record      {"kind":"Message","parts":[{"body":"Hold the bridge"},{"body":"Then go north"}]}
messages        {"page":<page>}
goals           {}
set_goal_target {"goal":<goal>,"kind":"Unit","index":3}
save_as         {"path":"C:\\Maps\\session.alm"}
```

`<page>` is the `page` the `add_record` report names; `<goal>` is a goal
whose `pick` is `Unit`. Each edit is one Undo step.
`TestMapEditorMCPExampleSessionSavesAndReopens` runs this session on a
synthetic map with four units and a script with goals, then reopens the
saved map and its message page.

### Not covered by typed tools

The system file and folder windows stay with the person: `set_mod_field`
refuses `folder.pick`, `output.pick` and `open`, and takes the path as the
value of `folder`, `folder-open` or `output` instead. The game window a test
play starts is the game's own.

The mod package window's folder, output, mission choice and confirmations
are `set_mod_field` keys; the mission tools change a row without choosing
it.

A message page written from inside the trigger wizard, with the wizard's
unapplied trigger, as one edit is `write_trigger` with `parts` on the
dialogue action row. `try_trigger` runs a trigger without the game and gives
what it changed; how it looks and sounds is seen in a mission only.

The unit settings window's Apply is `set_object`; its preview is
`unit_settings`.

`resize_map` resizes an open map. Save, Save As and Open remain the tools
above.

## Flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `-mcp` | empty | `stdio` or `http`; empty disables MCP. |
| `-mcp-address` | `127.0.0.1:0` | HTTP bind address; any other host is refused. Port 0 tries the wanted port of the record and takes a free one when it is busy. |
| `-mcp-new-token` | off | Make a new bearer token and record it in `mapedit-mcp.json`. |
| `-mcp-pace` | `0` | Pause between tool calls, from zero to one minute. |

MCP requires the window route. It cannot be combined with `-list`, `-check`,
`-snapshot` or `-out`. Without a window those flags check, draw and make a map
(see "The editor without a window" in [MODS.md](MODS.md)); there is no
windowless form of the tools. The existing `-assets`, `-map`, `-new` and `-mod` flags
retain their meanings.

## First visible check

After connecting, ask the client to make these three tool calls in order:

1. `state {}`: identify the open document and current prompts.
2. `key {"name":"help"}`: the Help report opens in the visible window.
3. `frame {}`: inspect the PNG of that window and its Help report.

Use `key {"name":"escape"}` afterwards to close Help. To point at a map
record, obtain `cell {"x":10,"y":12}`, then pass its returned coordinates
to `pointer` with `action: "click"`. Read `state` after confirmations and
edits; `key {"name":"undo"}` uses the owner's normal history.

## Protocol and limits

The current revision is `2026-07-28`: `server/discover`, per-request version and
capability metadata, and `resultType: "complete"` are supported. Modern
`server/discover` and `tools/list` results include `ttlMs: 300000` and
`cacheScope: "public"` over HTTP and stdio. Other results and legacy replies
carry no cache hints. HTTP requests supply matching `MCP-Protocol-Version`,
`Mcp-Method` and, for tools/call,
`Mcp-Name` headers. Legacy `2025-11-25` clients can use `initialize`,
`notifications/initialized`, `ping`, `tools/list` and `tools/call` on the same
protocol layer. HTTP uses JSON responses without sessions or SSE streams.
Requests are limited to 1 MiB, and the queue holds 64 waiting calls. Calls are
applied in queue admission order, one at a time: a call starts after the one
before it has answered, so calls sent together run in the order they arrive
and none is refused because another is running. A call can still be refused
by what an earlier call left open, such as a prompt; the refusal names it
(see Typed edit tools). Concurrent clients share the same document and undo
history.

Typed edit tools come from the editor command table the window's own routes
call (see Typed edit tools); there is no second edit path beside it.

Resources, subscriptions, progress notifications, tasks, prompts, OAuth and
SSE are not implemented. Stdio processes one request at a time; cancellation
notifications do not interrupt a running call. HTTP cancellation can remove a
waiting request, but cannot roll back an edit already applied. Use Undo for
that. A minimized or stalled drawing loop can delay completion. MCP cannot
attach retroactively to a window launched without the flag, and the client
cannot automate an operating-system dialog. Agent Open/Save actions use the
editor's existing typed fallback prompts.

Ordinary tests exercise synthetic maps and a synthetic capture callback. They
verify protocol, queue/frame acknowledgement, pointer input, undo and temporary
Save As output, and that each typed edit writes the bytes and undo steps of
its window route. They do not establish installed EN/RU rendering or a live GPU
readback. A release must run the existing EN/RU editor frame, interaction and
move/undo/save/reopen witnesses, plus the visible first check above.

## References

- [MCP versioning](https://modelcontextprotocol.io/specification/2026-07-28/basic/versioning)
- [MCP caching](https://modelcontextprotocol.io/specification/2026-07-28/server/utilities/caching)
- [MCP Streamable HTTP](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)
- [Claude Code MCP setup](https://code.claude.com/docs/en/mcp)
