# Map editor MCP

The map editor accepts MCP tool calls with or without a window.
The editor remembers the MCP switch in the player profile. The `-mcp` flag
overrides that choice for one run. Each tool runs on the editor's frame loop.
The reply follows the frame that applied the call. Edits use the same undo
history as local input. Besides the window's keys, pointer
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

The token and the port persist. Each HTTP start reads `mapedit-mcp.json` and reuses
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

## Without a window

Add `-windowless` to a stdio start. Both games use the same tools as in the
window. The editor reads no local input. Give file paths in the calls.

```powershell
& 'C:\Games\Againrom\againrom.exe' --editor -assets 'C:\Games\ROM' -mcp stdio -windowless -size 1280x800
```

For the desktop client configuration below, use this argument list.

```json
"args": ["--editor", "-assets", "C:\\Games\\ROM", "-mcp", "stdio", "-windowless"]
```

`frame` returns a PNG at the size set by `-size` (default `1280x800`). It uses
the snapshot renderer, which omits projected shadows. The editor leaves the
window's panels, recent maps and mods, and MCP settings alone. It refuses
`-debug-log`, `-debug-slow` and `-debug-cpu` and ignores `AGAINROM_FRAMELOG`
and `AGAINROM_FRAMELOG_CPU`. A test play still opens the game's own window.

Apply field edits and save explicitly. The recovery copy omits text left
unapplied in a field. When the client closes standard input, the editor
finishes the last reply and exits. If work remains unsaved, the editor tries
to write a recovery copy and reports its folder or the reason for failure on
standard error. The map and mod files stay as last saved.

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
refused. A text argument given empty is refused by name, so leave it out instead;
only `replace`, a control's `value`, a variable's `name` and `filter` may be empty.
Tool results are text content containing JSON, except `frame`, which returns PNG
image content. Refusals use `isError: true`; ordinary window prompts
remain in the state and require the same confirmation as local input.

The list holds these 19 tools. Any other name returns `Unknown tool`. An edit
goes through the command the window has: the same checks, the same Undo history
and the same questions. `at` is an address: a slash path such as `map`,
`Unit/3`, `mod/missions` or `tabs/1`.

| Tool | Arguments | Result |
| --- | --- | --- |
| `state` | optional `actions` | Status, message, panel, popup, prompt, Help/report, dropdown, groups, tree (the left panel's rows, empty while it is minimized), selection, object fields, dirty flag, path and window size, plus `roots` (what an address can start from) and `keys` (the window keys heard now). With `"actions":true`, every window key instead: name, label, help and `heard`, the window input gate. |
| `key` | `name` (optional `ctrl`, `shift`), or `text`, or `button` (optional `field`, `value`); optional `verbose` | `name` presses a window key that `state` with `actions` lists; `last_call` is `MCP: key <name>` (after modification, for example `MCP: key ctrl+left`). `ctrl` and `shift` use the window's native text-navigation policy. On a map with unsaved changes and nothing open to close, `escape` asks the unsaved-changes question of leaving the editor. `text` types into the focused field. `button` clicks a control of the shown popup: `state`'s `buttons` list `key` (`apply`, `cancel`, `delete`, `button.N`, a row's action such as `addreply`, W's button and row keys), `field`, `value`, `caption`, `disabled`. |
| `pointer` | `action`, `x`, `y`; optional `button`, `shift`, `ctrl`, `alt`, `wheel`, `to_x`, `to_y`, `verbose` | The pointer at window pixels. |
| `frame` | `{}` | The drawn window including the agent pointer, or the snapshot renderer's image with `-windowless`. |
| `open` | `path` or `at`; with `at` `map` optional `x`, `y`; optional `discard`, `game`, `verbose` | Opens a map file, or shows what an address names. See [Window, mod and project](#window-mod-and-project). |
| `save` | optional `at` (`mod`, `mod/package`), `path`, `output`, `confirmed`, `verbose` | See [Saving](#saving). |
| `read` | `at`, optional `verbose`, `controls`, `filter`, `area`, `preview`, `new`, `values`, `x` and `y` by target | The form at an address, with the verbs it admits and what stands under it. See [Addresses and edits](#addresses-and-edits) and [Map addresses](#map-addresses). |
| `find` | `at` (a record kind, `records`, `map`, `texts`, `goals`, `zones`, `dialogues`, `mod/talk`, `tabs`, `recent`, `catalog`); optional `rule`, `area`, `text` | List what a rule, an area or a text picks. At `texts` also takes `scope`, `sources`, `lang`, `regex`. See [Text search](#text-search) and [Selectors](#selectors). |
| `set` | `at` and the arguments of that address, optional `verbose` | Edit a window control, mod rows, a record, a batch of records, a mission or a property of the map. |
| `add` | `at` and the arguments of that address, optional `verbose` | Make a map, a mod, a mission, a record, a drop zone, a trigger, stock, a box area, a global, a hand-out, an asset or an item recipe. |
| `copy` | `at`; `x`, `y`, or a selector or `area` with `x`, `y`; `from`, `to`, `offset`, `triggers`, `dry` between tabs; `from_mod`, `to_mod`, `from_map`, `to_map`, `players`, `maps`, `keys`, `rename`, `replace` between mods | Clone a record, copy a trigger, paste a copy on this map or another open map, or copy a region, maps and rows from another mod. |
| `move` | `at`; `x`, `y` for one, `by` for several, `number`, `step` or `place` for a mission; `dry`, `verbose` | Move a record, a drop zone, a batch, a selection, an area or a mission, free the cells of variables, or move old mod files. |
| `remove` | `at`; a selector and `dry` for several; `confirmed` for a mission, optional `verbose` | Delete a record, a drop zone, a dialogue, a batch, a selection, a mission or a line of either recent list. |
| `undo` | optional `redo` | The window's Undo, or Redo with `"redo":true`: it leaves a drag or pick and keeps an open message page on a page the map still holds. |
| `paint` | `plane` (`terrain`, `height`, `objects`, `passability`, `bridge`), `cells` (`[[x,y],...]`, the stroke in order), or `whole:true` for a whole map (see [Whole map](#whole-map)); optional `value`, `radius` (default 0), `shape` (`circle`, `square`), `fill` (`pattern`, `random`, `variant`), `variant`, `pool` and `mask` (`all`, `water`) for terrain; `set`, `flat`, `mode` (`step`, `level`, `smooth`) for height; `forest` (`{"kinds":[...],"share":25,"thin":false}`) for objects; `verbose` | One brush stroke. `pool` lists the variants (from 0, as `variant` counts) a `random` fill draws from; left out or empty, it draws from all. `mask` `water` makes a terrain stroke paint only the cells whose ground is water, the game's or a mod ground of the water kind; any other cell changes only where the corner rule needs it for the painted cells. `value` is a terrain class or object code from `read` at `brushes`, a height change (-31..31, not 0), the height with `set`, or 1 to close and 0 to open a cell. With `forest` the stroke is the object brush's Forest stroke and `value` is left out: it plants the object classes `kinds` over `share` per cent (1..100, default 25) of the open cells it covers, or with `thin` removes that share of those classes. A forest stroke draws from the window's stroke seed, so two strokes over one map plant different cells. A height stroke works as Height brush below states. `bridge` is the Bridge brush's drag: `value` 1 lays bridge structures over the cells the stroke covers, as the left button does, and 0 takes them away, as the right button does; each centre covers a rectangle of at least 3x2 cells, `2*radius+1` on a side, and `shape` is refused. As for the other planes, the cells between two centres are not filled, so a span takes every cell on it. |
| `check` | optional `at`, `ticks`, `hold`, `verbose` | The map check's findings. At `Trigger/N` try a trigger with `ticks` and `hold` (see [Triggers](#triggers)). At `mod/missions` or `mod/missions/KEY` check the campaign routes, with `verbose` for the list. |
| `test_play` | optional `hero` (0 man fighter, 1 woman fighter, 2 man mage, 3 woman mage), `party` (`[{"card","rows"}]`), `standard`, `confirmed` | Test play (F5), its notice and its party window. The game keeps test files in `testplay-profile` under the player profile and saves in `testplay-profile/saves` across runs. Each run starts with the player's settings. The map plays as it stands, unsaved edits included; the map, its file and its history stay as they are. An error of the map report refuses it and opens the report, as the window does. Warnings the notice lists refuse it with their lines unless `"confirmed":true`, as the notice's Continue does. Where the party window asks who plays, the call is its Start: without `party` the choice the window would open with; with `party` each card that plays by its key (`hero` is the map maker's hero) with the rows it comes with (`skills`, `spells`, `best`, those the card is offered); a card left out does not play. `hero` is the kind of hero the cards stand beside and `standard` the switch of a mission that declares its own party. Both are kept as the window keeps them. The report answers `played` and, with the party window, `party`: `hero`, `rows`, each card's `card`, `name`, `plays`, `rows` and `offered`, and `standard`. |
| `replace_text` | `find`, `replace`, optional `scope`, `sources`, `lang`, `regex`, `dry` | Preview or apply one [text replacement](#text-search) in the map and mod. |
| `renumber` | `kind` (`mission` or `global`), `from`, `to`; optional `dry` (`global` only) | `kind` `mission`: the Maps page's number field of the row numbered `from`, as `move` with `number` writes it, as one edit: a guest or added mission moves its chain and hand-outs with it, and the graph shows it at `to`. The result adds `mission` (the row's key), `from` and `to`. A number another mission holds is refused in the page's words and nothing changes; a number no row holds is refused (`the open mod has no mission number N`), and a number two rows hold names both. `kind` `global`: the Globals page's row of global `from` takes number `to` (its name, start value and notes stay), every check and action node of every map of the mod whose first slot names `from` takes `to`, and every hand-out row whose condition names `from` takes `to`, as one undo step. The open map's nodes change through the Script panel's value field; the other maps of the mod change as drafts, which the next Save writes; no map outside the mod is read or written. The result adds `row` (`name`, `id`), `maps` (each `map`, `nodes`, `open`), `offers`, `dry` and `note`. Refused, changing nothing: a `to` another global holds (naming it) or that a map names without a declaration, a `to` outside 1..1024, a `from` the mod does not declare, a map of the mod that cannot be read, a global node whose first slot is not a plain number, that is int, constant, X or Y (naming the map, the node and the slot type: the global it reads is not known), and a map that names `from` while it is open in another tab (close the tab first). `dry` true answers the same result and changes nothing. A game saved before the call loads the global at its default value: the save file still holds the value under the old number, but the mod no longer declares that number, so the load drops it; the result's `note` says so, on a `dry` call too. |

### Short results

Each tool answers its own result. A window call (`key`, `pointer`,
`open`) answers `last_call`, `status`, `message`, `mode`,
`dirty`, `path`, `game` (`rom1` or `rom2`, the game the editor shows), `home`, `closed_mod`, `saved`, `prompt`, `prompt_open`, `prompt_text`, `popup`,
`dropdown`, `report_open`, `report_note` and `selected`. `save` answers `last_call`, `saved` (the file the call wrote, empty when it
wrote none), `path`, `home`, `dirty`, `status`, `message`, `prompt`, `prompt_open`,
`report_open` and `report_note`. With `"verbose":true` each
answers the whole window state; `state` always does.

For window edits, `set`, `add`, `move` and `remove` return `at`, `changed`,
`changed_fields`, `warnings` on affected records, `dirty`, `message`,
`prompt` and `prompt_open`. A waiting question appears in `asks` in place
of changed fields. Each call keeps its own details, such as a new map's
`map` or a hand-out's `pick`. Use `"verbose":true` for the window's
`fields`, `buttons` and mission list.

`changed_fields` maps field keys to their values after the edit. A mission
uses the values from `read`, with `null` for a property that left the row.
A window field uses its displayed value. In a batch of `rows`, each field
key starts with the resulting row key and a dot.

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

The editor starts empty. File opens the recent lists. State reports
`recent_maps_open`, `recent_mods_open` and `unit_view` (empty, `summary` or
`detailed`). W keeps a current map of that mod selected. Otherwise choose a
map explicitly. Opening it leaves the Map panel as it was.

On a unit, `click` selects. Use `double_click` or `click` with `button: "right"`
to open the summary with `apply` and `details`. Use `compact` to return.
With `ctrl: true`, left and right clicks turn clockwise and back one step.
On a selected unit this turns all selected units in one undo step.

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
nothing. A save or map edit waits for a system file dialog, a window prompt
or an unapplied popup edit. Focus alone leaves the tools available. Answer a
prompt with `key enter` or close it with `key escape`. Close an open list
with `key escape` first. On a mod page, `key enter` accepts a single line,
`key tab` accepts a multiline field and `key escape` drops the edit. For a
map popup, use `key` with `button` set to `apply` or `cancel`. A
`save` or `open` call that is refused closes the path prompt it opened, so
the next call is not refused by it.

An edit that takes a creature, building, object, doll or speaker of the other game into
the mod says in `import` whether it made the mod's row or used the one there. A doll and a
speaker are taken by `set` at `mod/dolls`, key `dollimport`, and `mod/speakers`,
key `speakerimport`, with a value from `read`. At
`mod/creatures`, key `otherset` with an empty value takes the set of the other game's
creatures in one undo step: the fifth tier of a creature both games have, every tier of
the others. `import` then gives how many were taken, how many the mod had already, and
each one not taken with the reason.

A map edit returns a JSON report with `changed`, `record` (the record the call
names, as an address such as `Unit/3`), `script_id` (when that record is a unit or
structure: the number a script parameter names it by), `dirty`, `can_undo`,
`can_redo`, `message` (the status line), `prompt_open`, `cells` (up to 1024
changed cells as `[x,y]`) with `cells_total`, `cells_box` (the changed
cells' bounding cells `[x0,y0,x1,y1]`, corners included), `planes` (the
count of changed cells per plane: `terrain`, `passability`, `height`,
`objects`), `records` (the addresses of up to 256 changed records) with `records_total`, and
`warnings`: the map check's findings (see `check`) on the records the edit
changed or names, each with its `rule`, `error`, `text`, `record` and
`cell`. `paint` lists `cells` only with `"verbose":true`;
without it they answer the count, the box and the planes. A height `paint`
also answers `height_change`: `cells` (the cells the brush covered),
`changed` (those whose height changed), `box` (the covered cells' bounding
cells), and `min` and `max` (the smallest and largest change, after minus
before); with `"verbose":true`, `heights` lists up to 1024 covered cells as
`[x,y,before,after]`. A drop zone edit answers `drop_zone`: `zone` (its
number from 0), `cell`, `zones` (the count after the edit) and `removed`.
An edit of several records at once
(`move` and `remove` at `selection`, `copy`, `move` of an area) also
answers `selected` (the addresses the selection holds after it), `note` (the
selection's status text) and `refusals` (a reason per record the host
refused). A message edit answers `page`, the message page it wrote. The
report compares what the map
stores before and after the call: each cell's tile word, its passability
bit, height and object byte, and each record's stored bytes, so a field
change names its record. A call that changes nothing reports `changed`
false and no cells or records. `at` is the address of the record or drop zone
the call made or changed. `add` at `map` names `width`, `height` and
`playable` instead. A number field that stores 0 as "inherit" refuses a typed 0 with
the field prompt's words; an empty string is the prompt's empty text and
inherits.

### Window, mod and project

`state` lists the `roots` an address starts from. `read` on a root names what
stands under it, and every row that has an address gives it as `at`: a tab, a
group, a record, a hand-out's `select` button and a node of the graph among them.
`verbs` names what works at an address now; another verb is refused with that list. A key from a
list may hold `/` or `~`: encode `~` as `~0` and `/` as `~1`.

| Address | Call | What it does |
| --- | --- | --- |
| `map`, `mod` | `open` | The switch under the top bar, W and F7. The Mod mode fills the work area with the mod's list and pages; the Map mode comes back with its camera, palette, armed choice, selection and undo. The answer gives the `mode` that stands, `state` names it as `home.mode`, empty with nothing open. Refused for `mod` with no mod open, for `map` with no map open, and with the reason when the window keeps its mode. Every other tool acts on the map and on the mod in either mode. `open` at `map` with `x`, `y` moves the view to that cell and answers its window pixel `x`, `y`. |
| a map file | `open` with `path` | The window's typed Open prompt. With a mod open the map opens beside the open maps, and a map already open is shown. A map of no mod saves the open mod whole and closes it: what that save left out, each part with its `why`, and the recovery copy that holds it are in `closed_mod`. Otherwise unsaved changes, those of a mod with no map open too, still ask before replacing the document; with `"discard":true` the question is answered as its Open button does and the changes are dropped. A map of the other game makes the editor that game's and closes what was open. When the folder of that game is not known the call is refused and names the game; the person at the window chooses the folder. |
| `tabs`, `tabs/0` | `find` at `tabs`; `open` at `tabs/N` | The open maps in tab order: `at`, `caption` (the tab's, with the star of unsaved changes), `path`, `mission` (the mod's mission number, 0 for none), `dirty` (the map's own unsaved changes) and `shown`. With a mod open several maps stay open; the document the other tools read and edit is the map shown. `open` shows a map as a click on its tab does; the map left keeps its view, selection, changes and history. |
| `recent`, `recent/maps/1`, `recent/mods/1` | `find` at `recent`; `open`, `remove` at a line | File > Last maps and Last mods, even with both lists closed. Each line gives `at`, `n`, `name`, the title `mod` of the mod a map lay in, `gone` for a file that is not there and `reading` while the disk has not answered for it. No path is told; `message` says when a map opened without the mod it lay in. `open` presses the line (optional `discard`, and `game`, `rom1` or `rom2`, for a mod made for both games: without it the first call for such a mod is refused and asks for one); what does not open is an error, and the open list shows why. `remove` is the Take off button: the line leaves its list, its file stays. |
| `catalog`, `catalog/NAME` | `find` at `catalog`; `open` at a row | The Map window's catalogue list, opened first when it is not shown. The rows are the maps of both games. `find` gives each choosable row as `at` and `name`; `open` chooses the row as Enter on it does (optional `discard`, `game`). A row that opens a map answers `changed`, `width`, `height` and `playable`. |
| `groups/1` .. `groups/9` | `open` | The number keys 1..9: recalls the group and frames it. The report's `selected` names the group's units after the call, with `note` and `refusals`; a number no group carries changes nothing and says so in `note`. |
| `popup` | `set` with `fields` | Sets fields of the shown popup, an object of field key to value, as a person does: a choice by its number or label through the field's drop-down and its groups, a text or number typed over the field. W applies a field as its Enter does; another popup keeps the draft until `key` with `button` `apply`. `state`'s `fields` list `key`, `label`, `kind`, `value`, `choice`, `enabled` and `focus`; a repeated key reads `key#2`. |
| `mod/scripts` | `read`, `set`, `check`, `open` | The unpacked mod's script drafts. See [Mod scripts](#mod-scripts). |
| `mod/PAGE` | `open` | W's tab of that page: `about` (the whole mod's fields), `missions` (the Maps tab), `graph`, `worldmap`, `terrain`, `items`, `characters`, `adjustments`, `spells`, `dialogues`, `towns`, `bodies`, `screens`, `settings`, `speakers`, `globals`, `creatures`, `structures`, `objects`, `documents`, `dolls`, those the mod shows. `companions` shows the Characters page. `state` answers `mod_page`, `mod_pages` and `mod` (`open`, `id`, `packed`, `asks`). |
| `mod` | `add` with `id`, `title`, optional `game` | The mod window's (W) start page: the game (`rom1` or `rom2`, the game shown without it, required with no map open), its id and title fields, then Create. Unsaved work refuses a mod of the other game. W opens when it is not shown; an open mod is refused. A map open in the window goes into the mod as a draft no mission row names, and W shows its Maps page, where the answer to When this map is played (`playwhen`), `add` or `set` at `mod/missions` make it a mission keyed by the map's name. |
| `mod` | `add` with `open_map` true | File > Make a mod from this map: a new mod folder named for the map, with a copy of it, its texts and one mission that plays it. |
| `mod` | `copy` with `to_mod` | File > Add to a mod, for an open map of no mod: the map with its texts is copied into the mod, the copy becomes the open map and the first file stays. `to_mod` is a listed mod's name or a mod folder; without it nothing changes and the result lists the mods with the file the copy would take. |
| `mod/missions` | `read` | The open mod's missions and campaign graph as data. `missions` are its rows in the order of the mod's missions file, drafts last: `key`, `map`, `kind` (`campaign`, `guest`, `replace`, `draft`), `number`, `after`, `class` and `sex` when specified, `successor` (`-1` none; absent keeps the install's), `links` in its place when the successor depends on the starting hero (`mission`, `class`, `sex`), `title`, `landing` (`0` one companion: `guest`, or a party of one installed character; `1` a party array the row already holds; `2` main party), `guest`, `chapter`, `gold`, `party` (`character`, `hero`, `level`, `main_class`, `main_sex`), and when the row states them `passage` (`map`, `brief`, `none`), `briefing-screen` (`none`, `scroll`) and `map_point` (`object`, `record`, or `point` with `rect`, as the row's `map-point`). `mission_points`, present when the file has `[[mission-point]]` tables, lists each one's `number` and `map_point`. `graph` is the data the Graph page draws, from the reader the page itself uses: `nodes` by index (`node`, `kind` `start`/`mission`/`town`/`handout`/`film`, `number`, `title`, `key`, `place` `inn`/`shop`/`school`, `guest_after`, `column`, `row`, `marks` `map`/`flow`/`added`/`party`, `side`, `empty`, `destination`, `selected`, `pick`, `region`), `edges` and `routes` (`from`, `to`, `marked`, `heroes`), `mod`, and `refused`, `unbuilt` or `unread` when the mod's campaign is not built. `asks` is a question W waits on. A town's or hand-out's `pick` is what `set` at `mod/handout/PICK` takes. |
| `mod/missions`, `mod/missions/KEY` | `check` with optional `verbose` | Read the open project's [mission check](MODS.md#checking-mission-routes) for all missions or one. The reply counts `routes`, `errors` and `warnings`. With `verbose: true`, `lines` lists each `mission`, `level` (`route`, `error` or `warning`) and `text`. Routes include missions offered at the gate and explain when starting a guest mission by number skips a campaign link. A draft without a number has no route. No map starts and nothing is written. |
| `mod/missions` | `add` with `path`, `kind` (`guest`, `replace`, `draft`), `number` for `replace`, optional `after` with `class` or `sex` for `guest` | W's Maps page. `path` is a map its list holds (`maps/name.alm`) or a map file of the computer, which Add maps copies in alone with its pages and labels first; then the map becomes a guest mission, the replacement of mission `number`, or the by-file-name row. The result's `map` is the map's path in the mod. |
| `mod/missions` | `add` with `folder` | The Add maps button under the mod's list, over a folder of the computer: each map with its pages and labels becomes a draft no row names. The result's `maps` are their paths in the mod. |
| `mod/missions` | `copy` with `from_mod`, `to_mod` (the open mod's id), `maps`; optional `replace` | The From another mod button under the mod's list, as one edit: each map with its pages, labels and dialogues, placed as Add maps places a map, and the speakers bound to the map or named in its messages and dialogues, with their pictures. A map that replaces mission N there (by its row or its file name) replaces N here; a guest mission's map becomes a guest mission here as Make mission makes one; any other map stays a draft. A number the open mod already replaces (`mission N is already replaced by a mission of the mod`), a speaker number it holds for another record, a map kept per language and a name `from_mod` does not hold refuse the call in W's words and change nothing. The result's `maps` and `missions` are what it added. When present, `speaker_warnings` lists files the editor could not check for speakers and speaker numbers absent from the source mod. A required mod may supply them. |
| `mod/missions/KEY` | `set` with `kind` (`draft`, `guest`, `replace`, `campaign`), `number`, `after`, `class`, `sex`, optional `fields` | W's Maps page on one map of the open mod. KEY is a row's key, or a draft's map path. A draft becomes a mission as When this map is played makes it one; a mission changes through the fields `kind`, `after` and `number` with its row chosen; `draft` takes the row away through Remove and keeps the map. `replace` names the campaign mission `number` it replaces; `guest` takes `after`, the mission whose win starts it, and `number`, the number it runs as. With `guest` and `after`, `class` (`fighter` or `mage`) and `sex` (`male` or `female`) limit the guest to those starting heroes. Two guests may follow the same win if their heroes do not overlap. The same conditions on `campaign` narrow the incoming link. Supply `fields` to edit the row after placement in the same undo step. `campaign` inserts a mission or a draft into the campaign chain after mission `after` (required) through the Graph page's place field: the rows' `AutoGetMission` lead the win of `after` to it and its win to the mission `after` led to, so 10 → 20 becomes 10 → 11 → 20 and a second call after 11 makes 10 → 11 → 12 → 20. `number` is any free side number: neither the install nor the mod uses it, it is no multiple of ten and, where a link leads into it, it is above the main mission the campaign stands on. None takes the page's choice, between `after` and that successor. A guest after a mission that leads to another mission stays refused. The game's mod reader checks the rows and a refusal changes nothing; the mission keeps its key, so a save that waits for a guest finds it at its new number. The Graph page shows the mission at its new place. `state`'s `missions` list each map of the mod with `key`, `map`, `kind`, `number` and `after`, drafts with `kind` `draft`. |
| `mod/missions/KEY` | `set` with `after`, `successor`, `class`, `sex` and no `kind` | One edit: `after` is the Maps page's After mission field (the mission whose win starts a guest), then `successor` the Graph page's successor field (`0` keeps the install's, `-1` none, else a mission number). `class` and `sex` set the successor of those starting heroes and leave the others' as they are; `-1` then gives them the one mission the others are led to. A link that would leave one hero without a next mission beside another who has one is refused, and so is a link for heroes of whom none plays `mission`. A link the game's mod reader refuses, such as an added mission no successor or hand-out reaches any more, is refused. |
| `mod/missions/KEY` | `set` with `fields` (each `key`, `value`) | Several fields of one mission row of the open mod in order, as W's Maps page sets them with the mission shown, as one edit and one undo step. KEY is a row's key, or the map path of the one row of that map. The keys are the row's own fields: `kind`, `number`, `after`, `key`, `guest`, `gold`, `class`, `sex`, `report`, `landing` (`2` the main party, on any row: a campaign or replacing row, or a guest row played after a win; `0` one companion; `1` is refused unless the row already holds a party array), `party.N.*` and `adjust.N.*` fields and buttons (both take `character` with `-1` for the main hero, and `main_class` and `main_sex` for the campaign hero, with 0 for any, 1 for fighter or male and 2 for mage or female), `missiontitle.LANG` and `missionbriefing.LANG`. Setting `party.N.character` to `-1` clears the character, level, weapon, shield, armour, wear and pack. Choosing a character again clears `hero`. `passage` (`map`, `brief`, `none`, empty for the game's default), `briefing-screen` (`scroll`: the mission's scroll open at the top of the world map before the passage; `none` or empty for no scroll) and `map-point` (`X,Y`, empty to take it away) are written as W's World map page writes them, on the campaign's first mission too. In the second game only `map-point` of these is taken. The point of a mission of the game goes into a `[[mission-point]]` table when the row states none. `AutoGetMission` (the successor) and a campaign or replacing row's route fields go the Graph page's mission route, as the window sends them. A field the page does not offer the row (a mod field such as `title`), or shows as a line (`chapter`, and `carry`, the read-only line naming the town or map where a companion landing's record joins, or that none does), is refused; a change the page or the game's mod reader refuses is refused in its words, and the fields before it in the same call are not kept. The row buttons `up`, `down`, `remove`, `add` and `source` are refused and name the call that does it. The chosen row stays chosen. |
| `mod/worldmap` | `set` with `fields` `{"map":"move N X,Y"}`, `{"map":"clear N"}` or `{"map":"choose N"}` | W's World map page, both games: the first moves mission N, one of the game's or of a mod, to the map point X,Y (640 by 480 pixels, kept inside the picture); the second takes the mod's point away; the third chooses N. The mission needs no row. Each move or clear is one undo step. `read` at `mod/missions` shows the result. |
| `mod/missions/KEY` | `move` with `number`, `step` (`up`, `down`) or `place`; `class`, `sex` with a mission number as `place` | One edit. `number` renumbers the mission through its number field: a guest or added mission moves its chain, its hand-outs and its references with it. `step` moves its row up or down in the mod's missions file. `place` puts an added mission at another place of the campaign graph as the Graph page's place field (`set` at `mod/campaign.N`, key `place`) does: a mission number it then follows, a choice of that field, or a hand-out row's pick. A draft map with a mission number as `place` becomes a campaign mission there, as `set` with `kind` `campaign` makes it. |
| `mod/missions/KEY` | `remove`; optional `confirmed` | The Maps page's Not played on the mission; the map stays in the mod as a draft. When successors follow the mission the page asks to reconnect them first: `asks` names `mission`, the key `remove` and the value `confirmed`, and nothing changes. `remove` with `confirmed` true, or `set {"at":"mod/package","fields":{"remove":"confirmed"}}` (the window's confirm button), answers it on that mission, not on the chosen row. `confirmed` with no question pending for that mission is refused. |
| `mod/handout/PICK` | `set` with `fields` (each `key`, `value`) | Several fields of one town or hand-out node, as the Graph page's pick fields set them, in order, as one edit: `building`, `npc`, `town`, `chapter`, `mission`, `topic`, `kind`, `from`, `stages`, `won`, `global`, `globalcmp`, `globalvalue`, `off`, `remove`, and a town's `add.BUILDING`. `pick` is a node's `pick` from `read` at `mod/missions`; the result's `pick` is the hand-out the write leaves, which the Graph page then holds selected. |
| `mod/handout` | `add` with `town`, `building`, `mission`; optional `npc`, `fields` | A town node's `add.BUILDING` field (the tavern takes `npc`), then `fields` on the new hand-out, as one edit; the result's `pick` names it. |
| `mod/assets`, `mod/assets/KIND` | `read`; `add` with `path` at a kind, or `confirmed` at `mod/assets` | W's import of a file of the computer into the mod's assets: `assets/KIND/NAME`, NAME the file's name in lower case, KIND one that `read` at `mod/assets` lists; one undo step, written by the save. A file the kind's reader refuses is refused in its words. A file the mod holds under that name asks `import-replace` in `asks` and nothing changes; `confirmed` true answers it and is refused with no question pending. The result's `imported` is W's note naming the file. |
| `mod/assets` | `move` | W's Move old paths button: the files the mod's rows name on old paths are copied to their places, the rows rewritten and the old files removed in the mod's folder at once; the undo history ends there. Refused over unsaved changes, in W's words. The result's `moved` is W's note. |
| `mod/diff` | `read` with `values` `{"a":...,"b":...}` | Read only; needs a mod open in W, whose pages read both mods. Each mod is read as W opens one, and the answer is `b` against `a`: `missions` (keys `added`, `removed`, `changed` in kind, map, number, after or successor), `links` (`KEY after N`, `KEY successor N`, and `KEY successor N female mage` for a link by hero), `pages` (per page of rows, named as `read` names it: row keys `added` and `removed`, and `changed` rows, each `key` and `fields`, a field's values in `a` and `b`), `files` (paths) and `texts` (per language, strings keys). A folder that holds no mod is refused, naming it. |

For example, after mission 20 opens a town, send these two calls to give
fighters and mages different guest missions. Both maps start as drafts.
The first call also sets the landing. A call with only `fields` on a draft
gives its map path and the `set` address to use with `kind` and `after`.

```json
{"name":"set","arguments":{"at":"mod/missions/maps~1ford.alm","kind":"guest","after":20,"class":"fighter","fields":{"landing":2}}}
{"name":"set","arguments":{"at":"mod/missions/maps~164.alm","kind":"guest","after":20,"class":"mage"}}
```

### Saving

`save` with no argument is the window's Save key (Ctrl+S): the open map and its texts, in its mod or over its own file. With a map open, `home.unsaved` lists the mod's other unsaved work. With only a mod open it saves the mod. It asks nothing: errors of the open map are reported after the save, those of the rest of the mod are not, and work that cannot be written in place goes into a recovery copy; `home.left` lists the parts not written, each with its `why`, and `home.recovery` is the copy. A map with no file of its own yet is refused, naming `save` with `path`.

`save` with `at` `mod` is Save mod (Ctrl+Alt+S): the whole open mod, that is its pages, the open map and every other open map with unsaved changes. Refused with no mod open.

`save` with `path` is the typed Save As prompt. Install fences remain active; a refused save names the recovery copy it wrote. The map's own file is written as a plain save writes it. Another map at the path is written over: its earlier files are kept in a folder beside the recovery copies, which `home.replaced` names; a map open in another tab is refused. A folder that does not exist is named as missing; a save creates no folder. A path in a mod's folder adds a map of no mod to that mod, as `copy` at `mod` with `to_mod` does; from a map of a mod, a path outside it writes a copy and the open map stays the mod's.

`save` with `at` `mod/package` is W's Publish button, after setting the publish folder when `output` names one. Unsaved changes ask `publish-save` and an existing packed file asks `publish-replace` in `asks`; `confirmed` true answers the question pending for the folder W holds and is refused with none, and refused together with `output` (set `output` in one call, answer the question it asks in the next). The result's `published` is W's save note naming the packed file.


### Addresses and edits

Start with `read {"at":"mod"}`. Read any listed page with `verbose` to see its complete form.
A page address starts with `mod/`. Append a slash and one row key, even for a nested row.
Use the `at` returned with the row. When constructing an address, encode `~` as `~0` and
`/` as `~1` within each segment. Keep dots, spaces and case. A wrong address gives nearby
addresses. Keys inside `rows` are the raw keys. Read again after an edit moves rows.

```json
{"name":"read","arguments":{"at":"mod/settings","verbose":true}}
{"name":"set","arguments":{"at":"mod/settings","rows":[{"add":"newsetting","fields":{"label.en":"Speed"}}]}}
{"name":"read","arguments":{"at":"mod/settings/setting.0","values":{"max":6},"verbose":true}}
{"name":"set","arguments":{"at":"mod/settings/setting.0","fields":[{"key":"max","value":6},{"key":"default","value":5}]}}
{"name":"read","arguments":{"at":"mod/files/held.files~1en~1notes.txt"}}
```

A page of rows returns `fields`, `rows` and each row's `key`, `at`, `group`, `fields` and
child `rows`. Use the field key after the row key. Language keys such as `name.en` and
`name.ru` are independent. `mod/files` lists held files and up to 40 matching install files.
Its optional `filter` changes the window filter, which stays in effect. An empty string clears it.
`values` on a row shows the result of proposed fields on a copy of the draft, without an undo step.

Each field gives its `key`, `kind`, current `value` as text, `enabled` and `writable`.
When applicable it gives a label, `help`, `pick` file extensions, `min` and `max`,
`inherit` and the inherited `default`. Choices give a numeric `value` and `label`.
`shut` marks an unavailable choice. Lists over 32 choices appear in `choices_omitted`
unless `verbose` is true. `verbs` lists the commands for the target. A verbose reply adds
`schemas` for their arguments, `adds` for row creation and `controls` for the window's current
fields on a page of rows. The window checks dependent values when it applies the edit.

`read` with `controls:true` returns the window's current fields and buttons alone.
Send one field or button at the page address, with its full key and value.
Finish typing with Enter or Escape before another edit. An action marked
`window_only` needs its window control. For example, show Towns with `open` at `mod/towns`
and send the full offer key ending in `.talkopen` at `mod/towns`.
The same page holds the mod's `[[hire]]` rows: `set` or `add` with `add.hire` and a hire's number makes one, and
`hire.N.KEY` or `hire.N+FROM.KEY` is a key of the row that holds from chapter or stage FROM. A hire of the
game has only `hire`, `from`, `price`, `level`, `full`, `town` and `open`; `drop` removes the row.
Text limits `min_bytes` and `max_bytes` count bytes after trimming. On an item number
with `inherit:true`, an empty string restores the value shown in `default`.
Use `mod/package` for the folder, mission selection, About fields, save and publish,
`mod/campaign.N` for mission N, `mod/handout` for a graph selection and `mod/addmap`
for the Add map form. `open` at `mod/PAGE` changes the visible page.
A pending question appears in `asks`. For a button send its key with value `confirmed`,
for example `set {"at":"mod/package","fields":{"folder-open":"confirmed"}}`.
A mod made for both games takes a second field, `game`, beside `folder-open` or `folder`:
`{"folder-open":"PATH","game":"rom2"}`. Without it the first call is refused and names the games.

At a row address `fields` takes independent keys as an object, applied in key order,
or an array of `key` and `value` pairs in the supplied order, including repeated keys.
A choice takes a number or label. A picture takes a local path. To edit several rows,
send `rows` at the page address. Each entry takes `key` or `add`, optional add `value`,
`fields` and optional `remove:true`. Use `adds` to find the page or parent row's add key.
The editor creates new rows first, then edits rows from the bottom up and removes each
after its fields. A refusal leaves the draft and history intact. The question lists
the files to replace and the class removals that affect maps. Repeat the same batch
on the same page with `confirmed:true`. A package button or asset import cannot answer it. One undo takes back
the entire edit. The reply returns `rows` and `addresses` in request order, empty for deletions.

A map record uses its kind and index, for example `Unit/0`. Prefix an address with
`tabs/1/` to address the second open map without switching tabs. The mod project is
shared. When `controls_require_open` names a tab,
`open` it before operating its window controls. `set` takes integers for numeric record
fields and strings for text. `apply:true` uses the object popup transaction and
`cell:[12,10]` includes a move. A host without the requested transaction refuses it.
For Add steps use `read {"at":"Unit","new":true,"x":10,"y":10,"values":{"identity":1}}`.

On `mod/spells`, `read` gives `power`, `damage_factor`, `range_bonus`,
`duration_factor` and `magnitude` for each table the spell reads, and `set` takes each as its whole
list parted by commas, numbers and `own` (the spell's own rule at that row), empty to remove the table. `set` at `mod/spells` does what the
page does with the chosen spell: `table.KEY` opens a table, `table.step` with a row number chooses its row,
`spell.entry` sets that row's entry (empty takes it back), `table.back` leaves it. While a table is open
`read` lists its rows as lines: the index, the entry, the game's entry, then the number a cast takes
with the mod and in the game where the entry is a factor.

`copy` at `mod/PAGE` with `from_mod` (another mod's folder) copies rows of that page. PAGE is one of `items`, `spells`, `towns`, `bodies`,
`companions`, `settings`, `speakers`, `dolls`, `globals`. It takes `keys` (row keys of that page in `from_mod`, as
`read` lists them there) and optional `rename` (an object, row key of `from_mod` to key here),
`replace` and `dry`. The other mod is read as `read` at `mod/diff` reads it; each row becomes one row of the page's
whole write, as `set` writes it, so the call is one edit and one Undo step. A new row is made by the
page's add field (a treasure sprite or the picture of a body or speaker), which makes its
key here, then its fields are set in the page's order; a row every mod's page shows (`spell.NAME`,
`global.all`, `town.ID`) is written over the open mod's row of that key. A choice is written by its label;
a choice naming another row of the page names that row's copy when `keys` holds it,
else the open mod's row of the key `rename` gives or of the same key. A picture comes from `from_mod`'s
folder through the page's import (a packed `from_mod` with a picture is refused); a text comes in every
language through the row's text fields, under a key the page makes. `rename` gives a copied global or body
its name here, puts a copied row every mod shows over another row, or points a choice at a row of the open
mod. On Items only `treasure` rows can be copied. Two source rows cannot write the same destination key.
A spell with an empty icon, cast or burst field clears that override. The import copies the following read-only fields
(`cast_row`, `burst_row` and `imported` of a spell, `moveticks`, `attackticks` and `idleticks` of a body
whose frames differ), and a row that is off (a treasure showing `state`, a town showing
`on`) arrives off; a town here that is off is switched on before a copied town that is on is written. A
picture one write names twice is imported once. The result's `rows` maps each key of `from_mod` to its key here; `files` (`row`, `field`, `file`),
`texts` and `renames` list what came. `dry: true` answers the same lists with `rows` as the planned writes
(`from`, `key`, `add`, `value`, `fields`) and changes nothing. Every refusal is
`the copy of rows changed nothing: <reason>` and changes nothing: a row the page refuses in its words (a
global name the mod holds), a row naming a row neither copied nor held (named), a held picture (the
import's question, then `call it again with the same arguments and replace true to replace`), a kind not
copied (terrain grounds, characters, screens, town offers, a body for a weapon, files), and a row showing
any other line or action, as `row "<key>" shows <field> (<value>), which the <page> page cannot write`:
a body, join or speaker that is `off`, a speaker's `bound`, and `kept`, the keys of the row's file no page
writes (a spell's `rays`, `effect`, `heal_hostile`, `self_cast` or `area_hits`, an armour's `layer` or
`figure`, a body's `selection`, a town's `description`, `hooks`, `offers`, `missions` or `cite`). `dry`
refuses the same. A spell's `self_cast` is still read and kept, and has no effect.

Calls at the addresses of [Window, mod and project](#window-mod-and-project), `renumber` and
`set` on a mod page need no open map, run while a popup field holds
the keyboard and follow [Short results](#short-results).

### Map addresses

`read {"at":"map"}` gives the size, the playable area, the record counts and `targets`, the
addresses below. Every read gives `verbs`; with `verbose` it adds `schemas`, the arguments each
verb takes at that address. A read writes nothing. A verb the host refuses keeps the window's words.
An address on another open map (`tabs/1/Unit/0`) reads and takes `set` of record fields; for
every other edit show that map first, or use `copy` with `from` and `to`.

```json
{"name":"read","arguments":{"at":"Unit/0","verbose":true}}
{"name":"set","arguments":{"at":"Unit/0","fields":{"group":3}}}
{"name":"move","arguments":{"at":"Unit/0","x":12,"y":12}}
{"name":"copy","arguments":{"at":"Trigger/0"}}
{"name":"remove","arguments":{"at":"zones/0"}}
```

| Address | What it reads | What it takes |
| --- | --- | --- |
| `Unit/0` and every other `Kind/index` | `record` and every field with key, kind, value, choices, bounds and `writable`. A unit or structure has the read-only `script_id`; a unit that sets a definition names it in `Definition`. | `set` with `fields`, and with `apply` or `cell` as the object popup's Apply; `move` with `x`, `y`; `copy` with `x`, `y` for a unit, structure or sack; `remove`. |
| `Kind` with `new:true` | The Add window's steps in order with choices, defaults, whether each is asked, and the refusal of a value given in `values`. `x`, `y` name the cell. | `add` with `x`, `y` and `values` by step key. A step left out takes its default. |
| `records` | The kinds `add` makes. | Batches of any kinds, see [Selectors](#selectors). |
| `map` | Size, `playable`, `record_counts`, `targets`. With `x`, `y` also `cell`: terrain, height, objects, overlay, passability and border. With `verbose` also every record and script node. | `add` with `width`, `height`, optional `altitude`, `multiplayer`, `discard`, `game` (`rom1` or `rom2`: the game shown without it, required with nothing open); `set` resizes; `copy`, `move` with `area`. |
| `map/metadata`, `map/pages`, `map/package` | The fields of the Metadata (M) and Pages (X) prompts and of the mod package window (W). | `set` with one field. The package keys that open, close or switch what W edits belong to `mod/package`. |
| `drop` | The party's `cells`. | `set` with `x`, `y` on a map without drop zones. |
| `zones`, `zones/0` | The drop zones and their cells. | `add` at `zones` with `x`, `y`; `move` and `remove` at one. A zone is a drop action of the script, so the report's `records` names an `Action`. |
| `groups` | Each group with its player and units. | `set` with `units` (one player's) and `group`: 0 takes them out, -1 is the lowest free number. |
| `Stock` | | `add` with `unit` in ROM1, or with `structure`, a shop or an inn, in ROM2. |
| `Sack/0`, `Stock/0` | | `add` with `item` (from 1) appends a recipe. |
| `box` | | `add` with `area`, optional `trigger`: one more box condition pair on that trigger, or a new trigger. |
| `Trigger` | The wizard's ready conditions and actions, see [Triggers](#triggers). | `add` with `name`, `actions`, optional `conditions`, `once`. |
| `Trigger/0` | The record; with `verbose` also `wizard`. | `set` with `fields`, or with the arguments of `add` to rewrite it whole; `copy`; `remove`. |
| `goals`, `goals/0` | The Goals (G) report: arm, text, `pick` (the kind a target takes), the script record and the target's cell. | `set` at one with `target`, an address such as `Unit/3`. |
| `messages`, `messages/7` | The message pages and their text; one page gives its parts in order and the speakers a part takes. | `set` at a page or at `Action/0` with `parts`, see [Messages](#messages). `add` at `Message` with `parts` makes a page and the action that shows it. |
| `dialogues`, `dialogues/NAME`, `mod/talk/NAME` | The dialogue files of the open map's mod, or the open mod's own `dialogs` folder; one gives its `nodes` and `started_by`. | `set` with `nodes` writes or replaces it, see [Dialogues](#dialogues); `remove`. |
| `variables`, `variables/5` | The script's variables by number and name. | `set` at one with `name`, `to` or both; a number no variable has makes one. `move` at `variables` gives each variable a `variable-cell` warning names a free cell. |
| `globals` | The mod's globals. | `add` makes one of the first free number, named `global<number>`; `set` at `mod/globals` renames it. |
| `layers`, `layers/grid` | The toolbar's switches, `on` and `enabled`. | `set` at one with `on`. |
| `texts` | `on`: Texts inside the map. | `set` with `on`; `extend:true` answers the Extended map question as its button does. The switch takes no undo step. |
| `script` | `extended`. | `set` folds the triggers into the original records; `extend:true` moves them into the Againrom record. An edit that meets the Extended map question names this address. |
| `brushes` | Planes, terrain classes with variant counts, object codes, the largest radius and height change. | `paint`. |
| `heights` | With `area` (`[x0,y0,x1,y1]`, at most 4096 cells): `rows`, `min`, `max` and `label_zero`. | `paint`. |

`read` at a unit with `preview` gives the unit settings window's preview of number fields.
A unit's `identity` takes an identity value from its choices: the kind in the high 32 bits (0 creature,
1 person, 2 named character) and the row in the low 32 bits. Its `class`, `tier`, `definition`,
`npc` and `npcflag` are read-only. A unit's or structure's `name` is a text; an empty one returns
the class's name. A recipe's `spell` and `power` take any spell of the game. `power` takes 0..255 on
a weapon, a staff and a scroll; 101..255 makes the spell stronger by its own rule. On a weapon
`spell` also takes Poison Cloud's number plus 256, the poison with no cloud, on an extended map.

`add` at `Enchantment` with `area` in place of `x`, `y` is the trap area tool's drag: a trap on every
cell of the area as one edit and one trap set. `values` then holds `spell` and `power` alone.

A map's `width` and `height` are multiples of 8 from 32 to 256 for a new map. `set` at `map` gives the
open map new sides, 8..256, as one edit: the old cells keep their place at `anchor` (`top-left` default,
`top`, `top-right`, `left`, `center`, `right`, `bottom-left`, `bottom`, `bottom-right`), a new cell
holds the new map's tile and height and no object, and every record and script cell moves with the old
cells. The call names records that would fall outside or move onto a forbidden cell and counts the
scenery that would be lost. It refuses the change unless `crop` removes them. A record already on a
forbidden cell does not block the change. A condition or action that `crop`
cannot remove, for instance one a trigger names, stays: its cell goes with the ground off the map, below 0
or past the last cell, and `check` names it under `script-cell`. The report adds `anchor`, `offset`,
`moved`, `removed` and `stays`. A `dry` call also gives `outside` and changes nothing. In `outside` and
`removed`, all lost scenery shares one row with `kind` set to `Scenery` and `count` set to the number
of occupied scenery cells lost. This row has no `index`, `from` or `to`.

### Text search

`find` at `map` searches the record list. At `texts` it searches stored words.
The same sources serve Ctrl+F's mod search and `replace_text`. Search matches
case exactly and can match part of a word. An empty replacement deletes the match.
With `regex` true, `${1}` inserts the first captured group. Both `$1ов` and
`${1}ов` keep the Russian ending. Use braces before a Latin suffix.
The word boundaries `\b` and `\B` use ASCII word characters. A pattern such
as `\bкот\b` is refused. Preview first.

```json
{"name":"find","arguments":{"at":"texts","text":"Oak"}}
{"name":"replace_text","arguments":{"find":"Oak","replace":"Ash","dry":true}}
{"name":"replace_text","arguments":{"find":"Oak","replace":"Ash","sources":["text/en/strings.toml"],"dry":false}}
```

| `scope` | Stored words |
|---|---|
| `all` | All the following, by default. The project includes open tabs and closed maps. |
| `messages` | A message page or event section, once per stored part, including parts shared by several heroes. |
| `triggers` | Trigger, action and condition text fields. A label that selects a dialogue file stays a reference. |
| `dialogues` | Map dialogue nodes, hero variants and replies. |
| `talks` | Mod dialogues and the text files of town talks, including sections. |
| `strings` | Localized values by key, including mission titles, briefings, item and character names and mod window text. |
| `names` | Map names and descriptions, players, placed names, variable and setting labels, wear positions, speakers in maps and mod files, creatures, structures, decor, terrain, imported spells and mod title, author and description. |
| `pages` | Other map pages and global notes. |
| `files` | Other install text overrides in the mod, including individual sections. |

`lang` selects `en` or `ru`. Omitting it includes both and texts without
a language. A key shared by several rows or a file shared by maps counts
once. `count` counts matching stored values, or changed values for a
replacement. `hits` gives `source`, `scope`, `where`, `lang` when known,
`old` and `new`. `sources` and `languages` give counts. `no_hit` lists
the selected languages without hits. `excluded` names script text and
registry names, which the search leaves out. A name that is a strings key
stays intact. Its value is visited under `strings`. For an open replacement
map, an inherited page can become a mod draft. The install stays untouched.

`skipped` names unreadable files and refusals with their reasons. Unreadable
files stay unchanged. A preview with `blocked` true means that the editor
cannot apply the group, for example when a new name is too long.
To limit a run, pass a nonempty `sources` list of exact source names from the
preview. A page inside a map uses the map path followed by `#` and the page.
Preview checks the writers on copies. Omitting `dry` applies the edit.
One Undo on the initiating tab restores the group. A linked tab names
that tab when Undo reaches the replacement. Save the mod to write closed
files from the project drafts. Replacing dialogue text, as well as renumbering
globals, missions or once marks in dialogues, preserves comments and layout.
For texts inside a map, Undo and Redo also restore the language the editor
is not showing. Search sees both versions immediately. Save again to write them.
Opening a changed map before saving reads its draft. If that map was closed
during replacement, Undo and Redo name its tab and change nothing. Close it
without saving to discard later edits on that tab and keep the replacement.
Retry on the initiating tab. Undo and Redo check only the changed record
pages and, if edited, the map bytes outside the record. A conflict names
the file or `map#page` and leaves the group unchanged. Saving writes the
displayed page even if it matches the last save. The other language keeps
its replacement.

### Selectors

`find` at a kind lists its records; at `records` with `rule` or `area` it lists every kind. A rule is
an object of terms, all of which a record meets: `kinds` (at `records` only), `player` (owner slot),
`group` (0 for a unit in none), `name` (as the search field finds it), `area` (`[x0,y0,x1,y1]`) and
`fields` (key to a value or a choice's label). The answer is `count` and at most 1024 `records`, each
with `at`, `kind`, `index` and the terms the rule names. `find` at `map` with `text` gives the search
field's (Ctrl+F) hits.

`set`, `move` and `remove` at `records` or at a kind take `rule` or `records`, a list of addresses
such as `["Unit/0","Unit/3"]`, never both. `set` takes `fields`, `move` takes `by` (`[dx,dy]`).

```json
{"name":"find","arguments":{"at":"Unit","rule":{"player":1}}}
{"name":"set","arguments":{"at":"Unit","rule":{"player":1},"fields":{"owner":2},"dry":true}}
{"name":"set","arguments":{"at":"Unit","rule":{"player":1},"fields":{"owner":2}}}
```

A batch is one edit and one Undo step. When one record refuses, the call is refused, the text names
each refusing record with its reason, and nothing changes. The report adds `count` and `applied`, each
record with its `at` in the order its edit ran. `dry` answers that with each refusal and changes nothing.

`move` and `remove` at `selection` with `records` are a drag and Del of a selection: a record that
cannot go stays, `refusals` names it, and the others change. `move` at `map` with `area` and `by` moves
the records and objects of the area; the tiles and heights stay.

`copy` at `records` with a selector or `area` and `x`, `y` is Ctrl+C and Ctrl+V: the copy's top-left
lands on `x`, `y`. An area also carries its tiles, heights and objects. With `to`, a place in
`find` at `tabs`, the copy lands on that map, which is then shown and whose own Undo takes it back. With
`from` and `to` each record lands `offset` cells from where it stands, and `triggers:true` also copies
each trigger that names only copied records, with its own pages, dialogues and numbers; `left` lists
those that also name a record left behind. That copy is one Undo step, a record the map refuses
refuses it whole, and `dry` answers what would come. Each of its `records` gives `at` on the map it comes
from and `placed`, the address of its copy.

With `triggers:true`, the answer and the `dry` preview list each local variable number
already taken on the target under `variables`, with `from` and `to`. All copied triggers
that use the same variable get the same new number. Campaign globals keep their numbers.
When a trigger tests whom a unit attacks with `=` or `!=`, a plain constant naming a copied
unit takes that unit's new number. A constant used in another comparison keeps its
value. The trigger lists it in `shared_constants` with its source `condition` ID,
zero-based `pair` and `value`. Numbers outside the copied units stay unchanged.

Every record an answer names is an address that `at` and `records` take: `selected` of a `copy` goes to
`move` as it stands. An answer about an address under `tabs/N/` gives each address with that prefix.
`records` also takes the prefix of the shown map or, in a copy, of the map `from`.

#### Copy a region between mods

```json
{"name":"copy","arguments":{"at":"records","from_mod":"C:/mods/village","from_map":"ford","to_mod":"ambush","to_map":"maps/bank.alm","area":[9,9,13,11],"offset":[5,5],"dry":true}}
```

`to_mod` is the open mod's id. `from_mod` is a folder or the open mod's id.
Each map is a mission key or a path within its mod. Either map may be closed.
Open maps supply their current edits. Both mods must be for the same game.
As with whole maps, a map kept per language is refused.
The rectangle includes both corners. The offset defaults to zero.

Read `record_counts` and `records` for the placements, `triggers` for local triggers
and `left` for mixed triggers with the records outside. Source addresses without a tab
are relative to `from_map`. Local triggers include their pages and dialogues by default.
`triggers:false` leaves all triggers behind. `groups` gives the owner and old and new
numbers for each group. `collision:1` marks a taken group. `variables` gives the
old and new numbers for collisions in the copied script.

The reply lists each referenced player in `players` with `from` and `to` numbers.
An owner, a script player or a player's group goes to the target's player of the same
name, whatever his number. Players who share a name match in roster order, if both maps
have as many of them. A player without a match stops the copy and is named in `refusals`.
To choose the player yourself, pass a number for each source slot, for example `"players":{"5":1,"4":2}`.
The target must have slots 1 and 2 in this example. Its player names and relations stay in place.

Mixed triggers and triggers tied to the rectangle only by a cell appear once in `left`.
They stay behind without blocking the copy, even if they name cells outside the rectangle.
If a local trigger names an outside cell, the copy stops and reports the trigger and cell.
A missing mission task or a speaker local to the source map also stops the copy.
Traps and teleports outside the editor's selection appear in `left`. Selected traps
and teleports stop the copy and name their endpoints. A shop with stock or an inn
with offers stops the copy and names the goods record.

`missing` lists dependencies absent or incompatible at the destination.
`imports` includes speakers and their pictures that the map importer can bring.
Resolve every entry in `refusals` before copying. A different definition at the same
number, a missing picture or voice, or a refused placement stops the whole edit.
Repeat without `dry` to show the target and apply one edit. No source map is added.
Use `undo` there once to remove the placements, texts and imports together.
Use `save` at `mod` to keep the whole project.

### Mod scripts

No map is needed. Use `read {"at":"mod/scripts"}` to list files and actions.
Each key is the file's relative path plus `.source`, including any slashes.
Use one field per call. For example, `set {"at":"mod/scripts","fields":{"new":""}}`
adds the [Hunt example](MODS.md#buttons-and-windows). Read again for its name.
The first entry sets API 2. An existing entry stays intact and gets a separate example file.

- `set {"at":"mod/scripts","fields":{"main.star.source":"# draft\n"}}` replaces the draft text.
- `check {"at":"mod/scripts"}` returns `lines` or the game's `error` for the entry and its loads.
- `set {"at":"mod/scripts","fields":{"preview":""}}` shows the next window with sample data
  and no writes. Read `scripts.window`, `scripts.lines` or `scripts.error` in the reply.
  Use `frame {}` to see the picture. Setting `check` to `""` shows the report in the window.
- Check and preview use the editor text. When it differs from disk, the report includes
  one line in `lines` even if it also has an `error`.
- `save {"at":"mod"}` also saves unfinished scripts without a map. It skips unchanged scripts.
  When a draft conflicts with an outside edit, the save names the copy of the outside version.

### Triggers

`read` at `Trigger` gives each ready item's key, label, parameters with kinds and defaults, and
comparison. A unit or group parameter's `choices` is `units` or `groups`, the list of that name at the
top of the answer; a unit parameter also takes `hero_band`, `10001..11000`. With `verbose` each parameter
lists its own choices. The `c.heroclass` parameter `heroclass` takes 0 warrior or 1 mage.
The `c.herosex` parameter `herosex` takes 0 male or 1 female. Both checks return 0 without
a starting hero and require an extended map in either game.

`add` takes up to 3 `conditions` and 4 `actions`. A row is `{"item","params"}`, a condition also
`comparison` when its comparison is chosen. A parameter is an integer, `[x,y]` for a cell,
`[x1,y1,x2,y2]` for an area, or a text: a dialogue file's name or a global's name. Rows that share the key
`a.dialog` are a page of the map (`source` 0) and a dialogue file (`source` 1, then its name). A unit
or group outside the choices is refused. One action row that shows a message page may carry `parts` and leave
the page out: the trigger and the new page are one edit.

A rule beyond these limits is made of records: `add` at `Condition`, `Action` and `Trigger` with
`new:true` steps, and `set` with `fields` on each.

`copy` at a trigger puts the copy right after it, with its own conditions, actions and pages. A
trigger with a drop action is refused.

### Messages

A part is `{"body"}` for a new card, with `source` for a card the page holds, and optional `speaker` or
`speaker_unit`, a unit index. A card of the page left out is struck. `set` at `messages/7` rewrites that
page; at `Action/0` it gives the action a new page; with `page` there it points the action at that page
and rewrites it. A unit with no speaker record gets one first, as its own undo step; it needs a script
number no other unit holds, on a map that lives in a mod.

### Dialogues

A node is `{"id","name","text","speaker","next","voice","replies"}`, with `speaker_unit` in place of
`speaker` where wanted; `text` is by language (`en`, `ru`) and hero variant (`ru_woman`, `ru_mage`,
`ru_woman_mage` ...), one variant family per node. A reply is `{"text","next","once","mark",
"unavailable","when","do","conditions","actions"}`: `do` names existing actions by number, `when`
existing condition rows, a pair `{"left","right","cmp"}` or `{"hero"}` (`warrior`, `mage`, `male`,
`female`), and `conditions` and `actions` are new rows as a trigger takes them. At `mod/talk` a reply is
`{"text","next","unavailable","take","offer_when","set"}` and the talk is one undo step of the mod.
Triggers and replies that start a dialogue still start its replacement. A trigger, another dialogue's
reply or a tavern row that names a dialogue blocks removal; its own replies do not. While a dialogue
file cannot be read, a removal keeps the map's condition and action rows. For a reply, `started_by` gives the dialogue, node and
reply in `trigger` and sets `index` to -1.

### Whole map

`paint` with `whole:true` redraws `terrain` or `heights` at random, as Ctrl+E and the Random heights
window of Ctrl+Shift+R do, as one Undo step. `heights` takes `cells_per_hill` (64), `size_from` (3),
`size_to` (8), `height_from` (8), `height_to` (32), `hollows` (50 per cent), `shape` (`smooth`, `step`),
`start` (`present`, `even`), `even_height` (64), `lowest` (0), `highest` (127) and `relief` (`hills`,
`noise`, the original editor's command). Every call draws another result; there is no seed argument.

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
steps of 64 below the circle's lower half. Horizontal steps are never bounded. `read` at `heights`
gives the stored result and `height_change` in the report counts it.

The Layers menu's height numbers show 64 as 0. `read` at `heights` and the report's
`heights` give stored heights; the read names that offset as `label_zero`.

Read tools answer JSON and change nothing:

| Tool | Arguments | Answer |
| --- | --- | --- |
| `check` | optional `at`, `ticks`, `hold`, `verbose` | Without `at`, the map report with rule, record and cell. At `Trigger/N`, the trigger trial. At `mod/missions` or `mod/missions/KEY`, a summary of mission routes or the list with `verbose`. |

`check` with `at` `Trigger/N`, optional `ticks` (1..320, default 1) and `hold` (default false), is a trial. What one trigger of the open map does, unsaved edits included. The map starts in memory as test play starts it, with the hero alone when the map declares no party, at normal difficulty and with fixed random draws; nothing is written. The map runs to its first script pass and `ticks` ticks from there; a pass comes every 16 ticks, and every trigger of the map runs on it. `conditions` gives each pair's `left` and `right` (condition, text, `value`, and `why` when the game measured nothing), `compare`, `group` and `holds`, on the pass the trigger fired on, else on the last one; `tick` is that pass. `fires` says whether the trigger ran, `why` why not. With `"hold":true` the actions run as if every condition held; `conditions` still gives the true values. Each action's `did` lists what differs in the world right after it (`what`, the unit, number or cell, `from`, `to`; 100 at most, `total` counts all), `message` the page or dialogue shown (a page number without text is one the game keeps for its own notice), and `nothing` with `why` that it did neither. `after` is what differs at the end from the same run without this trigger's actions: a cast spell, a walk and a mission's end show there. `outcome` is `undecided`, `won` or `lost`. No script action has a sound of its own; the sound of a spell or a dialogue voice is not listed. A map that does not start is refused with the game's reason.

### Script IDs, groups, the playable area and warnings

- **Script IDs.** A script parameter names a unit or structure by its script
  ID, not by its index. `add` answers the new unit's or structure's
  `script_id`; `read` at the record gives it as `ScriptID` and the read-only field
  `script_id`; `read` at `Trigger` lists the placed units' IDs, with the hero
  band 10001..11000, as a unit parameter's choices, and the groups the map's
  units carry as a group parameter's. A trigger refuses
  a unit or group value outside those choices. The window lists heroes 1 to 8
  and keeps a loaded hero value. `check` names, under `script-reference`, a unit
  value above 11000, which no placement holds.
- **Item actions.** A trigger takes `a.undress` (unit), `a.wear` (unit, item), `a.handitem`
  (unit, receiver, item), `a.dropall` (unit) and `a.giveall` (unit, receiver)
  beside `a.giveitem` and `a.takeitem`. `a.undress` and `a.wear` need an extended map. Use
  `set` at `script` with `extend` true, then `save` to an `.almx` path. The rows run
  in order, so `a.undress` and then `a.giveall` hand over the worn things too.
  Use `a.giveitem` and then `a.wear` with the same unit and item to give the item and put it on.
  The first matching item in the pack goes into its usual place. Displaced items return to the pack.
  In a trial (`check` at `Trigger/N`) a change named `worn` gives the worn place as `id` and the
  item's name in `from` or `to`.
- **Groups.** A unit's Add steps include `group`. Without a `group` value a
  new unit takes the lowest group number that no unit of the map carries and
  no script or outpost names, so each unit added that way is a script group of
  its own; a `group` value always wins. `set` at `groups` puts units in one
  group afterwards.
- **Playable area.** The border ring is the 8 cells next to each edge of the
  map (`mapload.Playable`); at load the game moves a unit placed there to the
  nearest inner cell. `add` and `read` at `map` answer `playable` as `x0,y0..x1,y1`
  (corners included), or `none` on a map of 16 cells or fewer on a side.
  `add`, `move` and `copy` refuse a unit, a structure or a drop zone on a ring
  cell, naming the playable area in the refusal. A structure is judged by
  its cell, the footprint's top-left. Terrain, height, object (scenery) and
  passability strokes take ring cells, and so does a sack or a cell spell
  added on one. `check` warns of a structure whose footprint meets the ring
  (`structure-border`): one from a map written elsewhere, or one whose cell
  is playable and whose footprint reaches into the ring, which the edit's
  `warnings` then name.
- **Warnings.** An edit's `warnings` are the `check` findings on the records
  it touched; they come from the same rule table, so `check` gives the same
  rows for the whole map. The `wear-item` warning names an item neither a fighter nor a mage
  can wear. It points to the trigger or to the action node if no trigger uses it.

### Example: a small map from nothing

```text
add      {"at":"map","width":32,"height":32}
read     {"at":"brushes"}
paint    {"plane":"terrain","value":<sand class>,"radius":4,"shape":"square","cells":[[16,16]]}
paint    {"plane":"height","value":6,"radius":2,"cells":[[8,24]]}
add      {"at":"Player","values":{"name":"Rivals"}}
read     {"at":"Unit","new":true,"x":12,"y":12}
add      {"at":"Unit","x":12,"y":12,"values":{"identity":<creature>,"owner":<first owner>}}
add      {"at":"Unit","x":20,"y":20,"values":{"identity":<creature>,"owner":<last owner>}}
add      {"at":"Structure","x":10,"y":17,"values":{"kind":5,"owner":<first owner>}}
add      {"at":"zones","x":13,"y":14}
read     {"at":"Trigger"}
add      {"at":"Trigger","name":"Victory","conditions":[{"item":"c.heroarea","params":[<hero>,[18,18,22,22]]}],"actions":[{"item":"a.win"}]}
check    {}
save     {"path":"C:\\Maps\\small.alm"}
```

The values in angle brackets come from the reads before them: `brushes`
names the classes, `Unit` the identity and owner choices, `Trigger` the
condition's default hero. `TestMapEditorMCPBuildsAPlayableMapFromEmpty`
runs this session on a synthetic table.

### Example: a village whose chief's death wins

```text
add    {"at":"map","width":32,"height":32}
add    {"at":"Structure","x":16,"y":9,"values":{"kind":5}}
add    {"at":"Unit","x":10,"y":10,"values":{"identity":<creature>}}
add    {"at":"Unit","x":14,"y":14,"values":{"identity":<creature>}}
read   {"at":"Unit/1"}
add    {"at":"Unit","x":18,"y":18,"values":{"identity":<creature>,"group":1}}
read   {"at":"Trigger"}
add    {"at":"Trigger","name":"Chief","conditions":[{"item":"c.unitdead","params":[<chief>]}],"actions":[{"item":"a.win"}]}
check  {}
```

The new map answers `"playable":"8,8..23,23"`, so every placement stands in
8..23 on both axes. The second unit is the chief: `<chief>` is the
`script_id` its `add` answers, which `read` gives as `ScriptID` and lists
among the `c.unitdead` unit choices. The first two
units take groups 1 and 2, one each; the third joins group 1 because the
call names it. A `c.unitdead` row naming a value the map does not hold,
such as 20001, is refused. `TestMapEditorMCPVictoryTriggerNamesTheUnitAddRecordReports`
runs this session on a synthetic table and finds the condition naming the
chief's cell.

### Example: a selection, a group, a stock, a message and a goal

```text
read     {"at":"map","x":18,"y":14}
move     {"at":"selection","records":["Unit/2","Unit/3"],"by":[0,4]}
set      {"at":"groups","units":[2,3],"group":-1}
add      {"at":"Stock","unit":0}
add      {"at":"Message","parts":[{"body":"Hold the bridge"},{"body":"Then go north"}]}
read     {"at":"messages/<page>"}
find     {"at":"goals"}
set      {"at":"goals/<goal>","target":"Unit/3"}
save     {"path":"C:\\Maps\\session.alm"}
```

`<page>` is the `page` the `add` report names; `<goal>` is a goal
whose `pick` is `Unit`. Each edit is one Undo step.
`TestMapEditorMCPExampleSessionSavesAndReopens` runs this session on a
synthetic map with four units and a script with goals, then reopens the
saved map and its message page.

### Not covered by the tools

The system file and folder windows stay with the person: `set`
refuses `folder.pick`, `output.pick` and `open`, and takes the path as the
value of `folder`, `folder-open` or `output` instead. The game window a test
play starts is the game's own.

The mod package window's folder, output, mission choice and confirmations
are `set` keys at `mod/package`; a call at `mod/missions/KEY` changes a row
without choosing it.

A message page written from inside the trigger wizard, with the wizard's
unapplied trigger, as one edit is `add` at `Trigger` with `parts` on the
dialogue action row. `check` at `Trigger/N` runs a trigger without the game and gives
what it changed; how it looks and sounds is seen in a mission only.

The unit settings window's Apply is `set` at the unit with `apply`; its preview is
`read` at the unit with `preview`.

## Flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `-mcp` | empty | `stdio` or `http`; empty disables MCP. |
| `-windowless` | off | Run `-mcp stdio` without the editor window. |
| `-size` | `1280x800` | Image size for `-windowless` and `-snapshot`, from `640x480` to `3840x2160`. |
| `-mcp-address` | `127.0.0.1:0` | HTTP bind address; any other host is refused. Port 0 tries the wanted port of the record and takes a free one when it is busy. |
| `-mcp-new-token` | off | Make a new bearer token and record it in `mapedit-mcp.json`. |
| `-mcp-pace` | `0` | Pause between tool calls, from zero to one minute. |

Both forms of MCP exclude `-list`, `-check`, `-snapshot` and `-out`. Those
[one-shot commands](MODS.md#the-editor-without-a-window) exit after their
task. The `-assets`, `-map`, `-new` and `-mod` flags retain their meanings.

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
