# Mod data files

A mod is one folder with `mod.toml` and optional data, assets and Starlark logic.
The game reads each enabled mod's settings, install files and data before it
calls `init(game, settings)` in that mod's optional entry script. A refusal
stops launch. A bad row usually names its file and line. A missing manifest
field or an invalid setting override can name just the file or mod and key.
`againrom -dump-base <folder>` writes the install's own records in this
format (section Base dump). `againrom --headless <scenario.json>` runs the
game with no window and writes the frame of a town (section Headless runs).
A mod's `files` folder replaces install pictures, sounds and texts (section
Install files). A mod folder packs into one file, `mod-<id>.res`, that the
game reads as the folder (section Packed mods).
`againrom -help` (also `--help`, `-h`, `/?`) lists every flag with a line each.
A flag the game does not have ends the program before the game window opens,
with exit code 2: it names the flag and the nearest known one. Run from a
console, or with the error output sent to a file or a pipe, it opens no window
at all; started from a shortcut, it shows a message window.

## Fixed tree

This table is normative. `pkg/mod/kinds.go` defines it; `TestModsDocListsFixedTree`
checks these rows. `*` matches one path component, `**` any number of folders,
`{lang}` is `en` or `ru`, `{layer}` also admits `common`, and `<N>` is a campaign
mission number. Only the manifest is required.

<!-- fixed-tree:start -->
| kind | paths | formats | found by | language |
|---|---|---|---|---|
| factors | `data/factors.toml` | TOML subset, numbers with a fraction | held file | shared |
| items | `data/items.toml`, `assets/items/**/*.png` | TOML subset; PNG | held file; row sprite | shared |
| characters | `data/characters.toml` | TOML subset | held file | shared |
| screens | `data/screens.toml` | TOML subset | held file | shared |
| companions | `data/companions.toml` | TOML subset | held file | shared |
| spells | `data/spells.toml`, `assets/spells/*.png`, `assets/spells/*.16a`, `assets/spells/*.256`, `assets/spells/*.wav` | TOML subset; PNG icons, projectile sheets, WAV sounds | held file; row icon, cast, burst and sounds | shared |
| body sheets | `data/bodies.toml`, `assets/bodies/**/*.png`, `assets/bodies/**/*.256` | TOML subset; PNG or 256-colour unit sheets | held file; row heroes and heroes_l | shared |
| weapon bodies | `data/wpnbodies.toml`, `data/weapon-bodies.toml` | TOML subset | held file | shared |
| terrain | `data/terrain.toml` | TOML subset; 8-bit BMP or PNG strips | held file; strip group via install path | shared |
| globals | `data/globals.toml` | TOML subset | held file | shared; a note per language |
| documents | `data/documents.toml`, `assets/documents/*.png` | TOML subset; PNG | held file; register icon and look, entry picture | shared; text keys |
| dolls | `data/dolls.toml`, `assets/dolls/*.png` | TOML subset; PNG | held file; row picture | shared |
| missions | `data/missions.toml` | TOML subset | held file; row map and texts | shared; {lang} in map |
| towns | `data/towns.toml`, `assets/towns/**/*.json`, `assets/towns/**/*.bmp`, `assets/towns/**/*.png` | TOML subset; JSON; BMP; PNG; UTF-8 TXT | held file; description; mod: art; talk install path | shared; name, description and talk texts per language |
| speakers | `data/speakers.toml`, `assets/speakers/*.png` | TOML subset; PNG faces | held file; row picture | shared |
| structures | `data/structures.toml`, `assets/structures/*.png` | TOML subset; PNG | held file; row picture, destroyed and info_picture | shared |
| objects | `data/objects.toml`, `assets/objects/*.png` | TOML subset; PNG | held file; row picture | shared |
| creatures | `data/creatures.toml`, `assets/creatures/**/*.256`, `assets/creatures/**/*.pal`, `assets/creatures/**/*.bmp`, `assets/creatures/**/*.wav` | TOML subset; unit sheets, colour tables, BMP, WAV | held file; row sheet, info_picture and sounds | shared |
| settings | `settings.toml` | TOML subset | held file | shared; labels per language |
| state | `state.toml` | TOML subset | held file | shared |
| manifest | `mod.toml` | TOML subset | required fixed path | shared |
| entry script | `main.star` | Starlark | optional fixed path; existing manifest entry | shared |
| script modules | `**/*.star` | Starlark | script load | shared |
| button pictures | `assets/buttons/*.png` | PNG, 32x32 | icon of ui.icon in a script | shared |
| strings | `text/{lang}/strings.toml` | TOML subset | fixed path per language | en or ru |
| mission maps | `maps/*.alm`, `maps/*.almx`, `maps/{lang}/*.alm`, `maps/{lang}/*.almx` | ALM or ALMX | mission row | shared or en/ru |
| mission pages | `maps/*.text/*.txt`, `maps/*.text/{lang}/*.txt`, `maps/{lang}/*.text/*.txt`, `maps/{lang}/*.text/{lang}/*.txt`, `<N>.text/*.txt`, `<N>.text/{lang}/*.txt` | UTF-8 TXT | beside map; row texts as lower layer | shared or en/ru |
| mission dialogues | `maps/*.dialogs/*.toml`, `maps/{lang}/*.dialogs/*.toml`, `dialogs/*.toml` | TOML subset | beside an .almx map; a message action's label names the file; in dialogs/, a tavern row's talk | texts per language key |
| map variable numbers and names | `maps/*.variables`, `maps/{lang}/*.variables` | JSON | beside map; editor only | shared |
| install pictures | `files/{layer}/**/*.bmp`, `files/{layer}/**/*.png`, `files/{layer}/**/*.256`, `files/{layer}/**/*.16a`, `files/{layer}/**/*.16`, `files/{layer}/**/*.pal`, `files/{layer}/**/*.256/frame_*.png`, `files/{layer}/**/*.16a/frame_*.png` | BMP, PNG, native sheet or palette | install path | common or en/ru |
| install sounds | `files/{layer}/**/*.wav` | PCM or Microsoft ADPCM WAV | install path | common or en/ru |
| install texts | `files/{layer}/**/*.txt` | UTF-8 TXT | install path | common or en/ru |
| install registries | `files/{layer}/**/map.reg`, `files/{layer}/**/scenario.reg`, `files/{layer}/**/globalmap.reg`, `files/{layer}/**/npc.reg` | REG registry | install path | common or en/ru |
| map by number | `<N>.alm`, `<N>.almx`, `maps/<N>.alm`, `maps/<N>.almx` | ALM or ALMX | campaign mission number | shared |
| read-me | `README.md` | Markdown | fixed path; for people | shared |
<!-- fixed-tree:end -->

Every held catalog or configuration file loads without a script. Holding any of
the data files marks the mod as changing state, even for empty tables and speaker-only mods.
So does a dialogue file, unless the mod has numbered maps, which are checked on their own.
A live setting or a memory declaration also marks it. Starter settings alone do not.
A script can supply rules and windows. An existing manifest `entry` remains supported.
Older mods call `game.data.add` on a held file: the call is accepted once without
adding records again, a second call refuses, and a new mod does not need it.
Settings resolve before the files load, so a conditional script does not prevent a
held file loading.

Old paths named by rows remain readable and packed. Old mission map and page paths,
and the second weapon bodies name, produce check warnings naming the fixed place.

The mod window's "Move old paths" button puts files in the right folders and
updates the rows that name them. If another part of the mod still reads a file
at its old path, the button copies it and leaves the original there.

A creature's sheet, its outline and colour tables, and each listed sound keep
their original folder paths under `assets/creatures/`. A `.256` body sheet keeps its
old folder under `assets/bodies/` and takes its outline sheet. The move refuses,
naming both paths, when a target holds a different file or a sheet would gain
another one's outline or colour table, and changes nothing.
A title or briefing key with a page produces a warning because
the key wins. A map file that no mission names and whose file name replaces no
mission produces the warning "no mission names this map; the game does not play
it". It reads the mod's one map list (`mod.MapList`), which the map editor
shows. A mission whose map file is absent is refused, not warned about: "no
such file in the mod folder". A map path with `{lang}` may hold one language's
file alone. The packed name table supports components through 255 UTF-8
bytes, so names over 15 bytes need no warning.

Files outside this table and outside paths named by rows are warned about and
excluded from packing and the digest. Dotted names are ignored. The top-level
read-me is packed and normally excluded from the digest. API 2 counts every
script it runs, even a read-me selected as the entry. Removing an unread file from an
old mod's digest changes its save mark once: a save made with the old digest will
report different files. A previously state-free speaker-only mod now enters the
save mark. An older save still opens under it.

## Files a row names

A row that names a file of the mod (an item's `sprite`, a body's `heroes` and
`heroes_l`, a speaker's `picture`, a town's `description`, a mission's `map` and
`texts`) and a `mod:` art key of a town description all pass one rule:

- the value is a relative path inside the mod folder, written with `/`;
- no `\`, no `:`, no leading `/`, no `..` that leaves the folder;
- no component starts with a dot;
- each component holds at most 255 bytes and no control character;
- the value is UTF-8; a name that is not UTF-8 is refused;
- an item's sprite and a body's sheets end in `.png`, and a town's description of
  the mod ends in `.json`; case does not matter;
- the mod holds the file. A missing file is refused at the row's line.

An item's sprite and a body's sheets must be written clean (`assets/items/a.png`,
not `./assets/items/a.png`); the other values are read as their clean path.

A mod's own pictures and descriptions belong under `assets/<kind>/`:
`assets/items/`, `assets/bodies/`, `assets/speakers/`, `assets/towns/`. A file a row
names from another place still loads, plays and packs. `againrom -check` and the map
editor's mod status line report two warnings about these files:

```text
warning: mod "east": data/items.toml:7: sprite art/pike.png uses an old path; use assets/items/<name>.png
warning: mod "east": assets/items/lost.png: no row names this file of items; the game does not read it
```

The first names a file a row reads from outside `assets/`; a `mod:` art key outside
`assets/towns/` gets the same warning at its description file. The second names a
file under `assets/` that no row and no art key names. Neither stops the mod.

### Importing a file in the map editor

The map editor copies a picked file into the open mod at `assets/<kind>/<name>`.
`<name>` is the picked file's own name in lower case, cut to 255 bytes with its
extension kept. The file is checked at once by the reader the game uses for that
kind, and a file the game would refuse is refused there, with the same message:

| kind | file | checked as |
|---|---|---|
| items | `.png` | an item picture, 1 to 80 pixels a side |
| bodies | `.png` | a readable PNG sheet |
| dolls | `.png` | a 160 by 240 picture, each pixel clear or opaque, at most 256 colours |
| speakers | `.png` | a face of the message window's size |
| towns | `.json` | a town description |
| towns | `.bmp` | a 24-bit or 8-bit BMP the game decodes |

The import is one undo step and writes nothing: the file is a draft of the project,
and **Save mod** (Ctrl+Alt+S) writes it with the rest of the mod. Undo takes
the draft away. After a save, undo and another **Save mod** remove the file
from the folder. When the mod already
holds a file of that name, the editor asks before it replaces it. A packed mod
takes no import until unpacked.

A speaker's picture on the Speakers page is this import: the face is copied to
`assets/speakers/<id>.png`. Pages for the other kinds beyond Towns, Bodies, Companions,
Dialogues, Screens, Settings and Speakers wait for the import of their files.

## Data kinds

Every kind of data a mod carries is declared once in `pkg/mod/kinds.go`, and
a test holds this table to those declarations. A catalog kind is game data
the base holds as layer 0; each mod is a layer over it, keyed by the record
key. A merged kind combines the mods through one layer step: a record adds,
changes the fields it names, or switches a record off. A kept kind keeps its
own rules until the story named migrates it. A configuration kind has no base
catalog. Every held data file is read automatically before the optional entry script.
Where the table calls for `load-after`, `requires` also establishes the
order. Either can do so through other enabled mods. Only `requires` makes
the other mod mandatory.

| kind | file | key | layer | two mods on one record | see |
|---|---|---|---|---|---|
| factors | `data/factors.toml` | `material` or `tier`, its name in the item tables; `key` of a material the mod adds | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; one field is one factor of one material or tier | Materials and tiers in one place |
| items | `data/items.toml` | the row: `key` (an added item or weapon row), `item` (a shipped row); a mask bit is one field of its row | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; one field is one number of a row, one mask bit (row, tier, material) or `off`; two mods adding one key need `load-after` too | Items, `DIV-1861`, `DIV-4005`, `DIV-4006`, `DIV-4007`, `docs/story/1201_1300/1272/story.md`, `docs/story/1501_1600/1509/story.md` |
| characters | `data/characters.toml` | `key` (a character of the catalog); `target` (an edit of a definition row or a family of tier rows) | catalog, merged | catalog keys: yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; `off` switches a mod's character off; target edits: all operations apply in load order, including overlapping families and rows, without requiring load-after | Guest parties, `docs/story/1201_1300/1278/story.md`, `docs/story/1501_1600/1508/story.md`, `DIV-4002`, `DIV-4003` |
| screens | `data/screens.toml` | `key`, within the mod | configuration | no: a screen is its mod's own; one action is added by one mod | `DIV-1894`, `DIV-1906`, `docs/story/1201_1300/1277/story.md` |
| companions | `data/companions.toml` | `chapter` and `companion` | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; `off` switches a condition off | `docs/story/1201_1300/1280/story.md`, `DIV-3909` |
| spells | `data/spells.toml` | `target`, a spell name (Spell names), and the field; `[global]` keys | catalog, merged | yes, for different fields: the rows merge one per spell in load order; one field of one spell, or one global key, set by two mods is refused, `load-after` or not; two mods that bring one spell with the same numbers agree | Spell names, Spell damage columns, Spell pictures, `docs/story/1301_1400/1341/story.md`, `docs/story/1601_1700/1673/story.md`, `docs/story/1601_1700/1700/story.md`, `DIV-2364` |
| body sheets | `data/bodies.toml` | `name` | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; a later sheet replaces the whole sheet; `off` switches a sheet off | Body sheets, `DIV-2913`, `DIV-2914`, `DIV-3910` |
| weapon bodies | `data/wpnbodies.toml` (also `data/weapon-bodies.toml`) | the weapon row, by `weapon`, `row` or both | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; a weapon row is never switched off | Weapon bodies, `DIV-2912`, `DIV-3911` |
| terrain | `data/terrain.toml` | `group` | configuration | no: a group is one mod's | New terrain tiles, `docs/story/1501_1600/1573/story.md`, `docs/story/1801_1900/1890/story.md`, `DIV-4412`, `DIV-4413` |
| globals | `data/globals.toml` | `id`, from 1 to 1024, within the mod | configuration | no: a global is its mod's own, and a map sees the globals of the mod that plays it | Global variables, `DIV-5108`, `docs/story/1701_1800/1750/story.md`, `DIV-5421`, `docs/story/1801_1900/1804/story.md` |
| documents | `data/documents.toml` | register `id`, from 1 to 64, within the mod; entry `id` within its register | configuration | no: a register is its mod's own | Document registers, `docs/story/1901_2000/1941/story.md` |
| dolls | `data/dolls.toml` | `figure` and `face`, a face number from 64 to 127 | configuration | no: two mods serving one figure and face are refused unless `load-after` orders them | Dolls, `docs/story/1901_2000/1996/story.md` |
| missions | `data/missions.toml` | `number`; `key` within the mod | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; a later mission replaces the whole mission; the last mod in load order gives a mission's `map-point`, with or without `load-after`; `off` switches a mission off; one guest mission plays after one win | Missions, Moving a mission on the world map, `docs/story/1401_1500/1408/story.md`, `docs/story/1501_1600/1508/story.md`, `docs/story/2101_2200/2164/story.md`, `DIV-4001`, `DIV-8043` |
| towns | `data/towns.toml` | `id`; a tavern row by `town`, `chapter` and `npc`; a shop or school row by `town`, `chapter` and `mission`; an inn row by `topic` and `npc`; a hire by `hire` and `from` | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; `off` removes an extra chapter town, a tavern row, an inn row or a hire's row of an earlier mod. `name` and `name-key` count as one field, as do `brief` and `brief-key`, and `stages` and `from` of an inn row | Towns, Tavern rows, Inn rows, `docs/story/1401_1500/1486/story.md`, `docs/story/1501_1600/1513/story.md`, `docs/story/1501_1600/1532/story.md` |
| speakers | `data/speakers.toml` | `id`, a record number from 20000 to 99999 | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; `off` switches a record off | Speakers, `docs/story/1601_1700/1624/story.md` |
| structures | `data/structures.toml` | `key`, a name of 1 to 32 characters of a-z, 0-9 and _ | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; `off` switches a row off and keeps its class id | Structures, `docs/story/1901_2000/1985/story.md` |
| objects | `data/objects.toml` | `key`, a name of 1 to 32 characters of a-z, 0-9 and _ | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; `off` switches a row off and keeps its placement byte | Objects |
| creatures | `data/creatures.toml` | `key`, a name of 1 to 32 characters of a-z, 0-9 and _ | catalog, merged | yes, when `load-after` orders the mods: the later wins and the check names the override; without an order the launch is refused; `off` switches a row off and keeps its class id | Creatures, `docs/story/2001_2100/2032/story.md` |
| settings | `settings.toml` | the table name | configuration | no: a setting is its mod's own | `docs/story/1201_1300/1267/story.md` |

The base dump writes layer 0 of towns only; the other catalog kinds have no
dump yet (`docs/story/1401_1500/1496/story.md`).

## Global variables

A mod declares global variables in `data/globals.toml`, one `[[global]]`
table each, at most 1024 per mod:

```toml
[[global]]
id = 2
name = "mill_coins"
initial = 5
en = "Coins the miller owes."
```

`id` is an integer from 1 to 1024, unique within the mod; a map names the
global by this id. `name` is a lower-case letter followed by at most 31
lower-case letters, digits or `_`, unique within the mod; the editor and the
checks show it. `initial` is the value a campaign starts with, an int32,
0 when absent. A note per language code (`en`, `ru`) is optional. A refusal
names the file and the line.

A map's script reads and writes a global through three nodes:

| node | kind | slots | effect |
|---|---|---|---|
| Read global | check | global | writes the global's value as its result |
| Set global | action | global, value | the global takes the value |
| Add to global | action | global, delta | the global takes its value plus the signed delta, wrapping at the int32 range as a variable does |

A trigger and a dialogue reply (`when`, `do`) use them as any other node. A
map sees the globals of the mod that plays its mission, seated with their
initials when the mission starts; a map outside a mod sees none. A global
the mod does not declare reads 0 and takes no write. `againrom -check`, the
launch refuse a map naming one, with the map, the trigger or reply, and the
id; the editor's Save writes the map and its check lists the error. A map whose script holds a global node runs
only as an extended map (`.almx`); the original has no such node
(`DIV-5108`). The same nodes, files and rules hold on a map of the second game
(`DIV-5421`).

Scope is one campaign run. A new campaign starts at the initials. A mission
starts with the values the campaign holds; a won mission gives its values
back to the campaign, and the next mission starts with them. Loss, exit and
restart discard the mission's writes: a restarted mission starts with the
values it started with. When a guest chain wins, the waiting party's
campaign takes the chain's values.

A save keeps the campaign's values per mod (`globals` in the save's mod
record). A town save and its load keep them. A mission save keeps the live
values and the values the mission started with: its load gives the live
values back, and a restart after that load starts with the entry values. A
save without the record, such as an original save or one written before,
starts at the initials. When the mod's declaration changed since the save, a
kept id keeps its value, a new id takes its initial, and a dropped id is
gone and named in the load window. Values of a mod that is off stay in the
record, are written back unchanged and return when the mod is on.

The map editor's mod window has a Globals page that writes this file: New,
and per global its name, number, starting value, note, the maps and replies
that use it, and Remove. A number is given once and never again while a map
of the mod names it; a global a map or reply uses is not removed, and the
refusal names the users. The trigger wizard and the Dialog window's replies
offer "A global compared", "Set a global" and "Add to a global" by name, with
a choice that adds a global and puts it in the slot.

Scripts of the same mod read a global as `e.state.mill_coins`, `v.state.mill_coins` or `p.state.mill_coins` and write
it with `set_state` and `modify_state`, as they do [mod memory](#mod-memory): in an event, in a press of a town and in
[`on_between_missions`](#between-two-missions). On a map of the mod the script and the triggers share one value. On the map of
the game or of another mod a script reads the campaign's value, and a write stops the function. A result beyond the
int32 range is refused, where the action of a map wraps. In a network game a global reads its starting value.

A town's offer row can also wait on a global: see "Offer rows that wait on a
global" under Towns.

## Document registers

A mod declares document registers in `data/documents.toml`. A register is
one folder item with its own name and icon. It shows its own entries in
file order or copies the current pages of another folder. Each page holds
text or a picture (`docs/story/1901_2000/1941/story.md`).

```toml
[[register]]
id   = 2
name = "docs.mapcase"                  # a text key, the folder's name
icon = "assets/documents/mapcase.png"  # optional 80x80 PNG

[[entry]]
register = 2
id       = 1
text     = "docs.mapcase.note"         # a text key

[[entry]]
register = 2
id       = 2
picture  = "assets/documents/ford.png" # a PNG drawn at its size
```

A register takes an `id` from 1 to 64 within the mod; an entry an `id` from
1 to 64 within its register, below the register's table. An entry holds one
of `text` and `picture`. Without `icon` the folder shows the stock documents
icon. A refusal names the file and the line.

A line break in an entry's text (`\n` in `strings.toml`) starts a new
paragraph. A blank line is drawn only at the start of the text. A tab, or a
character the install's alphabet lacks, stops the launch and `-check`. An
entry's picture is a PNG of any colour type; a clear pixel shows the sheet.

A register can have its own look. Every key is optional; without them the
panel is the game's.

```toml
[[register]]
id          = 1
name        = "letters.folder"
sheet       = "assets/documents/sheet.png"
left        = "assets/documents/left.png"
left_hover  = "assets/documents/left_hover.png"
left_press  = "assets/documents/left_press.png"
text_color  = "#f2e4c0"
```

| keys | value |
|---|---|
| `sheet` | PNG of 640x480, the whole panel; its clear pixels are black |
| `left`, `left_hover`, `left_press` | PNG of 56x40, the left arrow at 0,200 |
| `right`, `right_hover`, `right_press` | PNG of 60x40, the right arrow at 576,200 |
| `ok`, `ok_hover`, `ok_press` | PNG of 44x32, the OK button at 560,416 |
| `text_color` | `"#rrggbb"`, the colour of the text |

The game draws the plain picture, the `_hover` one under the pointer and the
`_press` one while the button is held. A missing `_hover` is the plain
picture; a missing `_press` is the `_hover` one, else the plain one. `_hover`
and `_press` need the plain picture of their control. A control with none of
the three keeps the game's. A clear pixel of a button shows the register's
sheet. The size is exact, because the player clicks the whole picture: a
picture of another size, a broken PNG or a missing file stops the launch and
`-check` with the file and the line.

The text starts at 92,72, is 456 pixels wide and has 21 lines a page; keep the
sheet calm there. An entry's picture is drawn from 92,72. A copy has its own
look and does not take its source's.

[letters](examples/letters/) is such a folder for the first game and
[letters-2](examples/letters-2/) the same for the second, because a map belongs
to one game. Copy it into `mods/` and start its mission 25 from the starter, or
win mission 20. The hero has the folder in his bag.

The optional string `source` makes a register a copy. This folder shows
register 2 of the required mod `other-mod` each time it opens.

```toml
[[register]]
id = 3
name = "docs.letters"
source = "other-mod:2"
```

Use `"2"` for register 2 of this mod, even if it comes later in the file.
Use `"game"` for the game's Valuable Documents. A different mod must be
in `requires`, directly or through another mod. `load-after` alone does
not qualify. Launch refuses a disabled requirement as usual. The reader
refuses any other form, a missing register, a reference to the folder
itself, a source that is a copy, a mod outside the requirements or an
`[[entry]]` for a copy.

The panel takes the playing mod's held entries from the live mission and
a required mod's held entries from the campaign. The source mod supplies
the text and pictures. An empty source opens no panel. Closing the panel
counts one **Register opened** for the copy alone. Only a source in the
playing mod gets **Entry read** for the pages reached. **Add register
entry** on a copy does nothing and **Entry read** on it always gives 0.
The map report warns about both. **Give register folder** works as usual.

In a network game each player sees their own Valuable Documents in their
install language. The game sends the close to all players without entry
numbers for these pages. A loose network map starts with a fresh town
and has no mission mod to supply register folders.

Each register adds its folder as an item of the carried table, as a
treasure of price 0 takes a row (Treasures). The folder is passed, dropped,
lies on the ground and is picked up as any item; its use opens the documents
panel on its register, the same panel the stock Valuable Documents open.

The map editor's mod window has a Documents page that writes this file: Add
a register, and per register its name (in the page's language), its icon (a
PNG imported into `assets/documents/`; empty for the stock icon), its sheet,
the nine button pictures and the text colour (empty for the game's), its number,
the triggers and mission starts that give its folder, its entries (a text in
the page's language or an imported PNG) each with the triggers and mission
starts that add it, Add a text entry, Add a picture entry and Remove.
**Pages from** offers the register's own entries, Valuable Documents
and every other register with its own entries in this mod or a required
mod. Remove all entries before choosing a source. Copies hide both Add
entry buttons. Change each copy's source before removing its source
register or making that register a copy.

A map's script names a register and an entry by their ids:

| node | kind | slots | effect |
|---|---|---|---|
| Give register folder | action | unit, register | the folder goes into the unit's bag, unless it lies anywhere in the world |
| Add register entry | action | register, entry | the register holds the entry; one it holds already changes nothing |
| Register opened | check | register | the number of closes of the register's panel |
| Entry read | check | register, entry | 1 once the player reached the entry's page before a close, else 0 |

An entry added reaches the register wherever its folder is. The close of a
register's panel counts one open and marks each entry whose page the player
reached; a trigger on «at least 1» fires on that close. The nodes run on
both script records of the first game and on a map of the second game, which
follows the first. The trigger wizard offers them in both games as "A
register's documents closed", "A register entry read", "Give a register's
folder" and "Add an entry to a register", under Items. A mission seats the registers of the
mod that plays it. A row's `adjust` gives folders and entries at a fresh
start (`documents`, Character adjustments).

Scope is one campaign run, as for globals. A won mission gives its
registers' state (held entries, entries read, opens) back to the campaign,
and the next mission of the mod starts with the entries each register holds:
a folder carried in a bag keeps its entries. The opens and the entries read
count per mission, so each mission starts them at zero and empty; a mission
save keeps its mission's counts. A town save keeps the campaign's registers (`documents`
in the save's mod record); a mission save keeps the live registers and
the campaign's. A save that holds a folder, or a register's state with no
folder in the world, is SAVX (Saves under Items); the stock game's Valuable
Documents stay SAV. SAVE keeps a copy's open count with the register.
After LOAD the panel resolves the source on each opening. The save holds
no duplicate pages.

## mod.toml

`mod.toml` holds top-level `key = value` lines. A `[table]` header ends the
manifest keys. Duplicate and unknown top-level keys fail at their line.
A list can span lines or be a single string. The limit is 64 KiB per file for
`mod.toml`, `settings.toml` and `state.toml`. Data tables and strings files allow 1 MiB each.

| key | value |
|---|---|
| `id` | required string; the mod's name, equal to its folder name (a packed mod: the `<id>` of `mod-<id>.res`), 1 to 64 characters of `a-z 0-9 . _ -` starting with a letter or digit |
| `title` | required string; the name shown to the player |
| `version` | required string, not empty |
| `author` | optional string for people; shown and edited in W |
| `description` | optional string for people; shown and edited in W |
| `api` | integer, default 1. Use 2 for combat rules (Rules in scripts) |
| `applies-to` | a string or list; default `["common"]`. Entries are `common` (every install), an install id such as `rom1-en`, or a family word: `rom1` (every first-game install) or `rom2` (every second-game install). The mod is refused on an install none of them names |
| `entry` | the Starlark file; default `main.star` when the folder holds one |
| `picture-density` | 1, 2 or 4, default 1: how many pixels a side the mod's map pictures have for one of the game's (see "Sharper pictures of the map") |
| `requires` | ids the mod needs, each with an optional constraint such as `"base>=1.0"` (operators `>=`, `<=`, `>`, `<`, `=` or `==`, dotted numbers). The required mod must be enabled and loads before this one |
| `conflicts` | ids that must not be enabled together with this mod |
| `load-after` | ids this mod loads after when they are enabled; it orders and does not require |
| `second-game` | Optional path to the other game's install. Choose **Second game's folder** on **About the mod** to copy pictures, structures, objects, creatures, dolls and speakers. An invalid folder disables the imports. Rows already copied still work. |

Ordinary loading ignores non-string `author`, `description` and `second-game`
values and non-ID names in `conflicts` and `load-after`. The editor requires
strings and valid dependency syntax. Re-selecting a displayed target list
outside its seven choices keeps that list unchanged.

```toml
id          = "second-town"
title       = "Second Town"
version     = "1.0"
author      = "A. Modder"
applies-to  = ["rom1"]
requires    = ["base-art>=1.0"]
load-after  = ["other-mod"]
```

### Load order and the starter's list

The game loads the enabled mods in one order: mods whose `applies-to` is
`common` first, then the others, each group by id, except that a mod always
follows the mods it `requires` and the enabled mods it names in `load-after`.
The order the mods were ticked in and the order of `-mods` do not count. The
launch and `againrom -check` refuse a set holding an `api` this build does not
run, an `applies-to` that does not name the base, an enabled mod a `conflicts`
names, a `requires` that is disabled, unusable or outside its version constraint, or a cycle of `requires`
and `load-after`; they print the first refusal.

The starter's **Modules** page has a tab for each game, and each game has its own
ticks. It lists the enabled mods in that load order; then any enabled mod whose
folder is missing or whose `mod.toml` cannot be read; then the mods that are not
enabled, by folder name, without those made for the other game alone. Click a
title to read the details on the right, and use the checkbox to turn a module
on or off. A red title marks a refusal, with the reason on the right, and an
enabled module with a refusal blocks both play and the check. A mod that
is not enabled and does not fit the folder of the game (its `applies-to` or its
`api`) says so and can still be ticked. **Plain game, no modules** starts the
game without any and keeps the ticks.

`starter.ini` keeps the ticks in `[mods]` as `enabled-rom1` and `enabled-rom2`,
the choice of a plain game as `plain-rom1` and `plain-rom2`. `enabled` is what
runs with the game selected last; the map editor reads it. A file of an older
starter has `enabled` alone: it goes to both games, each without the mods made
for the other one alone.

### The mods folder, and starting a mod's mission from the starter

The default mods folder is the one on the starter's **Modules** page
(`dir` of `[mods]` in `starter.ini`), else `mods` beside the programs.
The starter passes the folder to the game as `-mods-dir`. It gives the editor
its working directory (`-starter-cwd`) so relative paths in `dir` still work
when the folder changes. An explicit `-mods-dir` on the editor command line
overrides `dir`. A folder chosen in the editor takes precedence over both
while it exists.

A game or an editor started without the starter and without `-mods-dir`
reads the `starter.ini` in the folder
`AGAINROM_PROFILE` names when there is one there, else the `starter.ini` beside
it, and resolves the same folder. A `starter.ini` kept elsewhere (`starter -ini <path>`, the macOS
application, the Linux AppImage) is known to the starter and to the programs it
starts: the map editor reads there the ticked mods, their settings, the mods
folder and the game folders, and F5 plays with them.

The starter reads the mods folder again when its window regains focus, and on
**rescan**. A mod published or copied there while the starter was open is
listed; the ticks, the order and the chosen mission stay.

Tick a mod and the **Missions** page shows, on the tab of the game, the missions
the mod declares in `data/missions.toml`: each numbered row that is not `off`, by
its number and its title in the starter's language. A map file named by its
mission number that no row names (`10.alm`, `maps/20.alm`, see below) is listed
as `10. replaced by the map 10.alm`, only when the campaign of the game's folder
holds mission 10 and its map: the starter asks the game's own test, and a file
the game would warn of is not listed. With an install that cannot be read the
starter lists the rows alone, drops every such file and refuses nothing for it.
The starter opens no mod map. A disabled mod shows no missions. A mod
without `data/missions.toml` can still list numbered replacement maps.
An invalid declaration shows the reader's error.

Choose a mission and press **start mission**: the game starts with the enabled
mods on that mission (`-mods <ids> -mission <n>`). On the demo this starts the
mission with the default party. A click on the game's logo
starts it with the enabled mods and no mission of the list; the **Mission number**
of the settings still applies there. The starter writes `starter.ini` at every
change, so nothing needs saving. Missions of several mods stand under the names
of their mods, and the wheel scrolls a long list.

### Settings and scripts

Put `settings.toml` beside `mod.toml`. Each `[key]` starts one setting.
Use 1 to 32 lowercase Latin letters, digits or underscores, starting with a
letter. Each setting needs `type` and `default`. An optional `label` is a
string or a table such as `{ en = "Cost", ru = "Цена" }`. Without a label
the starter shows the key.

| `type` | default and bounds |
|---|---|
| `"int"` | Integer between the required `min` and `max`, inclusive |
| `"bool"` | `true` or `false` |
| `"choice"` | String matching one of the strings in `choices`, for example `["low", "high"]` |

The starter passes overrides as `-mod-setting <id>.<key>=<value>`.
A disabled mod, a repeated override, an unknown key or an invalid value
stops launch. On the command line include `-mods`. For example, check
the following mod with Fire Ball's cost set to 9 using
`againrom.exe -check -mods training -mod-setting training.fire_ball_mana=9`.

#### Training example

Put these four files under `mods/training/`. The rule sets the training
limit to 150. Fire Ball costs 6 mana by default. Other spells cost three
quarters of their usual mana, rounded down.

`mod.toml`

```toml
id = "training"
title = "Training"
version = "1.0"
```

`settings.toml`

```toml
[skill_cap]
type = "int"
default = 150
min = 100
max = 150

[fire_ball_mana]
type = "int"
default = 6
min = 0
max = 100
```

`data/spells.toml`

```toml
[global]
mana_mul = [3, 4]

[[spell]]
target = "Fire_Ball"
mana = "@fire_ball_mana"
```

`main.star`

```python
def init(game, settings):
    game.rules.skill_cap = settings.skill_cap
```

Each script sees its own settings and the rules left by earlier mods.
`game.rules.skill_cap` takes an integer from 1 to 150 and starts at 100.
The other rule is `game.rules.abandon` (Mission abandon). Assigning either
marks the mod as changing state. `load` reads only `.star` files in the
same mod. The entry script, its modules and `init` share 20 million steps
and a 128 MiB memory budget.

What the script gives to `print` is [seen in a check and in a trace](#try-it), not in play.
A script reports a problem with `fail("text")`; the refusal names the mod,
the file and the line (`mod "m": main.star:3: fail: text`), and it stops the
check or the launch.

## Rules in scripts

A fact returns nothing, and a question returns an answer or `None` to leave the choice to the game.
With several mods the later one in the load order is asked first and one answer stands, but `on_before_damage` runs in all of them in load order and each sees what the last one left.

| Event | Kind | People | Return | Meaning of `None` |
|---|---|---|---|---|
| `on_attack_started` | Fact | `attacker`, `target`, `party` | Nothing | Continue the attack |
| `on_attack_finished` | Fact | `attacker`, `target`, `party` | Nothing | Keep the result |
| `on_damage` | Fact | `attacker`, `target`, `party` | Nothing | Keep the result |
| `on_spell_hit` | Fact | `attacker`, `target`, `party` | Nothing | Keep the result |
| `on_item_used` | Fact | `unit` | Nothing | Keep the result |
| `on_gear_changed` | Fact | `unit` | Nothing | Keep the result |
| `on_before_damage` | Question | `attacker`, `target`, `party` | The harm as a number, or `"miss"` | The harm stands |
| `on_kill` | Fact | `attacker`, `target`, `party` | Nothing | Keep the result |
| `on_mission_started` | Fact | `party` | Nothing | Begin the mission |
| `on_mission_won` | Fact | `party` | Nothing | Keep the win |
| `on_second` | Fact | `party` | Nothing | The mission goes on |
| `on_between_missions` | Fact | `party` | Nothing | The campaign goes on |
| `on_experience` | Fact | `hero`, `enemy`, `party` | Nothing | Only `current_action(e)` passes the award on |
| `on_training` | Question | `hero`, `enemy` | 0 to 100 percent | No extra experience |
| `on_cast` | Question | `hero` | `(spell_id, target_id)` or `x.pick` | Allow ordinary support |
| `on_walk_cast` | Question | `hero` | `(spell_id, target_id)` | Walk on |
| `on_clear_path` | Question | `attacker`, `target`, `fallen` | `True` or `False` | Do not strike |
| `on_weapon` | Question | `hero`, `enemy` | Set `1` or `2` | Keep the current set |

```python
def on_training(e):
    if e.miss:
        return 50
```

With `api = 2` in `mod.toml`, put these lines in `main.star`. A fighter
earns half the raw experience for a miss. No `init` is needed.

| Read | Meaning |
|---|---|
| `e.miss` | 1 for a complete miss by the hero, 0 for a wound the hero takes |
| `e.amount` | On a miss, the primary damage roll before armour. On a wound, health lost to the blow before its spell |
| `e.hero`, `e.enemy` | The fighter and the hostile computer opponent after the blow and its spell |
| `.id`, `.hp`, `.max_hp`, `.mana` | On either unit, its map number, current and maximum health, and current mana in points |
| `e.settings.name` | This mod's setting. Integers keep their value, booleans give 1 or 0, choices give their key |

Both games call the rule for a human player's permanent party fighters,
including companions. Both units must survive. One blow gives at most one
call, for a positive amount. A wound from a second part of the blow
takes precedence over a primary miss. A stopped blow, a kill and a
separate spell give no call.
In ROM1 a swing already under way can still give experience if the target
leaves the map temporarily, while ROM2 skips that target and neither game
counts a deleted target.

Return an integer from 0 to 100. The share uses the enemy's experience
value and maximum health even when the hero takes the blow. The game
rounds the share down before applying Mind, reward restrictions and
the skill cap. It trains the weapon in hand and keeps normal awards.

### Fields in scripts

Read `e` in an event, `v` in a window or map line and `p` in a press.
Fields and lists show the start of the call. Even after a command, `p.hero` and
`p.view.party` keep their old values. The command returns new values.
The next mod sees the first mod's changes.

| Object | Fields |
|---|---|
| Unit and hero | `id`, `hp`, `max_hp`, `mana`, `max_mana`, `kind`, `type`, `tier`, `owner`, `hired`, `summoned`, `flying`, `x`, `y`, `defence`, `armor`, `speed`, `sight`, `effects`, `mage`, `stats`, `skills`, `experience`, `worn`, `pack`, `state` |
| stat | `id`, `name`, `value`, `limit` |
| skill | `id`, `name`, `level`, `limit`, `school_price` |
| item | `name`, `word`, `count`, `worn`, `kind`, `two_handed`, `price`, `effects`, `weight`, `capacity`, `free`, `damage_min`, `damage_max`, `to_hit`, `defence`, `armor`, `range`, `slot`, `wearer`, `lines` |
| choice | `word`, `name` |
| cell | `passable`, `free` |
| hire | `id`, `count`, `full`, `open`, `rest`, `level`, `price`, `removed` |
| player | `id`, `name`, `human`, `playing`, `units` |
| unit effect | `word`, `seconds` |
| enchantment | `word`, `name`, `value`, `minimum`, `limit` |
| item effect | `word`, `name`, `value` |
| spell in on_cast | `id`, `name`, `word`, `cost`, `school`, `level`, `range`, `attack`, `targets` |
| spell in v.book | `id`, `name`, `word`, `cost`, `school`, `level`, `range` |
| on_attack_started | `mission`, `time`, `state`, `settings`, `attacker`, `target`, `party`, `skill` |
| on_attack_finished | `mission`, `time`, `state`, `settings`, `attacker`, `target`, `party`, `skill`, `hit`, `damage`, `felled`, `value`, `hit_worth` |
| on_damage | `mission`, `time`, `state`, `settings`, `attacker`, `target`, `party`, `skill`, `damage`, `cause`, `spell`, `felled` |
| on_spell_hit | `mission`, `time`, `state`, `settings`, `attacker`, `target`, `party`, `skill`, `spell`, `damage`, `healed`, `effect` |
| on_item_used | `mission`, `time`, `state`, `settings`, `unit`, `item`, `healed` |
| on_gear_changed | `mission`, `time`, `state`, `settings`, `unit`, `put_on`, `taken_off` |
| on_before_damage | `mission`, `time`, `state`, `settings`, `attacker`, `target`, `party`, `skill`, `damage`, `rolled`, `cause`, `spell` |
| on_kill | `mission`, `time`, `state`, `settings`, `attacker`, `target`, `party`, `skill`, `value` |
| on_mission_started | `mission`, `time`, `state`, `settings`, `party` |
| on_mission_won | `mission`, `time`, `state`, `settings`, `party` |
| on_second | `mission`, `time`, `state`, `settings`, `party` |
| on_between_missions | `mission`, `time`, `state`, `settings`, `party`, `next` |
| on_experience | `mission`, `time`, `state`, `settings`, `hero`, `enemy`, `party`, `skill`, `cause`, `amount`, `value`, `worth` |
| on_training | `mission`, `time`, `state`, `settings`, `hero`, `enemy`, `amount`, `miss` |
| on_cast | `mission`, `time`, `state`, `settings`, `hero`, `spells`, `attacks`, `heal_cost`, `walking` |
| on_walk_cast | `mission`, `time`, `state`, `settings`, `hero`, `spells`, `attacks`, `heal_cost`, `walking` |
| on_clear_path | `mission`, `time`, `state`, `settings`, `attacker`, `target`, `fallen`, `ally` |
| attack offer | `spell`, `target`, `lead`, `pick`, `cost`, `level`, `hp`, `damage`, `friends`, `overlap` |
| on_weapon | `mission`, `time`, `state`, `settings`, `hero`, `enemy`, `distance`, `phase`, `current`, `by_hand`, `casting`, `first`, `second` |
| hand set | `weapon`, `shield`, `ready`, `worn`, `allowed`, `reach` |
| view | `mission`, `time`, `state`, `party`, `hero`, `items`, `book`, `settings`, `gold`, `kills`, `stage`, `next`, `local`, `place` |
| press | `mission`, `time`, `state`, `party`, `hero`, `view`, `id`, `index` |

`mission` is the mission number, zero in town and in network play. `v.stage` is the stage of the campaign and
`v.next` the list of the missions the party can go to, such as `[20, 21]`. The first game counts the stage by its current
main mission. Both are for a page of a town: elsewhere the stage is 0 and the list is empty. In a window or press,
`party` lists the player's permanent heroes, leader first. `p.party` and `p.view.party` share that list.
Unit flags are 1 or 0 in events and `True` or `False` in windows and presses.
For `state`, `time` and the two forms of a boolean see [Mod memory](#mod-memory).

`owner` is the player number, `x` and `y` the cell, `defence` the defence score and `armor` absorption.
`hired` marks a human player's unit except a permanent hero or a summon.
A monster has a false `mage` and empty stat, skill and item lists. Only permanent heroes
have things in `worn` and `pack`. Missing values give 0, `None` or an empty list.

`name` depends on language. Only windows and presses can read it. In events use
`id` for stats, skills and players and `word` for items and spells. Use the item word from
the mod files. An item without a word gives `None`. An item in an event, as `e.item` or a
thing in `e.put_on` and `e.taken_off`, is the value `find_item` gives; read its `word` and
`kind`. Spell words are in the
[table](#spell-names), for example `Fire_Arrow`. Spell `range` counts cells.
A unit effect rounds `seconds` up (16 ticks per second). A potion effect has
`word` equal to `"Potion"`. An item effect gives a number, spell word or range as text in `value`.
In a window or press, show its `name` and pass its `word` to the enchanter.

Item kinds are `weapon`, `shield`, `armor`, `potion`, `scroll`, `book` and `other`.
An item's `worn` is its slot number, zero in the pack. The purse stays out of `pack`.

#### Item tables

| Call | Result |
|---|---|
| `find_item(name, tier=None, material=None)` | One item as `give_item` would make it, or `None` |
| `item_rows(slot=None)` | Armour, shield and weapon rows with at least one pair, in table order |
| `item_tiers(row=None)` | All tiers, or those available for the row |
| `item_materials(row=None, tier=None)` | All materials, or those available for the row, tier or both |

Each choice has a `word` for the next call and a `name` for display. Only a window or press can read `name`.
For example, `item_rows("head")` lists headgear. A wear position key also works.
Use the words from the lists. Spaces and underscores match in tier and material words.
An unknown filter stops the list call. A known filter can give an empty list.

Pass a full item word to `find_item`, or a row word with a tier or material.
A bare row means `Common` and `None`. With either option supplied, a missing pair gives `None`.
The result has `count` 1 and `worn` 0. No call changes a pack. Each costs 16 steps plus one per list entry.
Events, windows and presses read the same game and mod tables.

`weight` is for one piece. `capacity` is its new enchantment capacity.
`free` subtracts effect points as the shop does and can be negative. A cast costs no points on a weapon.
Only weapons, shields and armour have capacity. For every other item, `capacity` and `free` are both 0.
`damage_min`, `damage_max`, `to_hit`, `defence`, `armor` and `range` give the base card numbers before effects.
A missing line gives zero. `slot` is a slot word such as `weapon` or `ring`, or a wear position key.
`wearer` is `fighter`, `mage` or `any`. A thing nobody can wear has `wearer` set to `None`.
A thing without a place has `slot` set to `None` too.

Pick a single weapon, shield or piece of armour from the `worn` list of a living hero. Extra wear positions work too.

| Call | Result |
|---|---|
| `enchant_choices(item, replace=None)` | Effects that fit after removing `replace`, if given |
| `enchanted(item, effect, amount, replace=None)` | The resulting item, or `None` if the change cannot be made |

Use effect words for `effect` and `replace`. Each choice gives its `word` and current `value` (0 if absent).
Choose an amount from `minimum` to `limit`, inclusive. For an existing effect, `minimum` is 1.
Only a window or press can read `name`. Each call costs 16 steps plus one per choice.
Neither changes the item. Unknown words and amounts below 1 are errors.

New effects must suit the piece and its other effects and meet the table minimum. A cast can only be raised.
A range grows at the low end and keeps its spread. The enchanter counts cast power even on a weapon,
where `free` ignores it. A changed `[[thing]]` keeps its name and picture. Its word is its key followed by
the new effects in braces when they have a written form.

`-check` warns about unknown words in quotes and missing pairs in `find_item` and `give_item`.
An unknown gift still stops the check.

A window or press can read `lines`, one string per hint line below the name, without the leading `#`.
Each line costs one extra step. `ui.item(item)` shows a found item with its hint and no count.

| Call | Answer |
|---|---|
| `count_item(unit, word)` | The sum of `count` over the matching worn and packed items, 0 if the unit has none. It works while drawing, changes nothing and costs 16 steps even for a full pack. An unknown word raises an error |
| `has_room(unit, word)` | Whether the pack takes one such item now, also after what this function has given. Ask it before `pay`: `if not has_room(p.hero, "Potion Big Mana"): refuse("No room")` |

A loop costs about 17 steps per item. Allow about 58 items in 1024 steps or 28 in 512.

Put either example in `main.star`. The first marks an attack on an orc.
The second marks the killer if a two-handed weapon is equipped.

```python
def on_attack_started(e):
    if e.target and e.target.kind == "orc":
        ui.float_text(e.target, "Orc")
```

```python
def on_kill(e):
    if e.attacker:
        for item in e.attacker.worn:
            if item.two_handed:
                ui.float_text(e.attacker, "2H")
                return
```

For `Orc_Bow.3`, `kind` is `"orc"`, `type` is `"orc_bow"` and `tier` is 3.
Use the lower-case part before the dot for the type. The tier defaults to 1.
Outside this table the kind equals the type. A person has kind `human` and tier 0. His type is his row of Humans in lower case: a
mace guard of the tavern, `NPC14_1`, reads as `npc14_1`, and a mod's own hire as the row he is built from, whatever he
wears, before a SAVE and after a LOAD. The player's own heroes read `None` in a network game.
So does, in every game, a party member whom no row names: a `[[character]]` with a `key` of its own, or an `npc` that only speaks.
A mod creature takes its type and tier from `key` and `face`. Enter `forest` under Kind in scripts
on the Creatures page or add `kind = "forest"` to a `[[creature]]` row of `data/creatures.toml`.
Use 1 to 32 characters (a-z, 0-9, _) starting with a letter. Omit the field for
the imported creature's kind if known, otherwise its `key`.

| Kind | Row names before the dot, in the same order |
|---|---|
| `goblin` | Goblin_Pike, Goblin_Sling |
| `orc` | Orc_Sword, Orc_Bow, Orc_Shaman, Orc_ShamanLeader, MercenaryOrc, MercenaryOrcBase, MercenaryOrc60/70/80/90/100/110 |
| `ogre` | Ogre |
| `troll` | Troll, MercenaryTroll, MercenaryTrollBase, MercenaryTroll70/80/90/100/110 |
| `bat` | Bat_Sonic |
| `ghost`, `bee`, `squirrel`, `turtle` | Ghost, Bee, Squirrel, Turtle |
| `dragon`, `daemon`, `wolf`, `spider` | Dragon, Daemon, Wolf, Spider |
| `succubus`, `dino`, `sheep`, `urd`, `root` | Succubus, Dino, Sheep, Urd, Root |
| `caterpillar` | Foot_Animated |
| `skeleton` | F_Skeleton, A_Skeleton, M_Skeleton |
| `zombie` | F_Zombie, A_Zombie |
| `necromancer` | Necromancer, GoodNecro, GoodNecroLeader, Necro_Air, Necro_Astral, Necro_Earth, Necro_Fire, Necro_Water, Necro_Female1–5, Necro_Male1–5, Necro_Leader1–5 |
| `druid` | Druid, Druid_Female2–5, Druid_Male2–5, Druid_Leader2–5, Druid_Mercenary, Druid_Preacher, MercenaryDruidBase, MercenaryDruid60/70/80/90/100/110 |
| `catapult` | Catapult, CatapultBase, MercenaryCatapult |
| `ballista` | Ballista |
| `human` | Human |

`-check` warns about unknown quoted words in `count_item` and in `==` or `!=` comparisons
with a unit kind or type, item kind, item word or spell word, `e.spell` and `e.effect` too. It flags reads of `name` in events.
Show the source, as in `e.target.kind`, `v.book[0].word` or `i.word` in a loop over `v.items`.
It skips words in variables and expressions. It checks kinds, types and spells against
both games' shared tables, items and extra rows against the installed game and loaded mods.
These warnings allow the mod to load.

### Combat experience

Copy [killxp](examples/killxp/) into `mods/killxp/` and enable it in the
starter. Both games now give combat experience only for kills. The
`credit` setting gives it to the killer (`killer`, the default) or divides
it equally (`party`). If a hired mercenary, a summoned creature or a monster
makes the kill, nobody gains experience, even with `party`. Green text
shows each recipient's gain beside the damage figures.

Ordinary play pays half the enemy's value at the kill and the rest through
blows, so the example pays the whole value at the kill, at least 1 XP.
The award comes when the enemy dies for good, about 0.6 to 1 second after
the last blow or up to about 3 seconds if left lying at 0 to −9 health.

Put `api = 2` in `mod.toml`. The choice stands in `killxp/settings.toml`.

```toml
[credit]
type = "choice"
choices = ["killer", "party"]
label = { en = "Kills (killer or equal party shares)", ru = "За убийство (убийце или поровну отряду)" }
default = "killer"
```

Here is the whole script in `killxp/main.star`.

```python
def on_experience(e):
    pass


def on_kill(e):
    to = e.party if e.settings.credit == "party" else e.attacker
    for gain in give_experience(to, max(e.value, 1)):
        ui.float_text(gain.unit, "+", gain.amount, " XP", color=0x60ff90)
```

#### Combat facts

A fact tells each mod what just happened. All handlers run in load order
without needing `load-after`. Return nothing. An answer, including
`change(...)`, is an error. The next mod still runs.

| Fact | When | Extra fields | Calls per tick | Steps per mod |
|---|---|---|---|---|
| `on_attack_started(e)` | Once at the start of a swing or bow shot | `skill` | 64 | 512 |
| `on_attack_finished(e)` | After the blow, its weapon spell and ordinary awards | `skill`, `hit`, `damage`, `felled`, `value`, `hit_worth` | 128 | 512 |
| `on_damage(e)` | For each loss of health, after all units have acted | `skill`, `damage`, `cause`, `spell`, `felled` | 240 | 512 |
| `on_spell_hit(e)` | For each unit a spell reached, after all units have acted | `skill`, `spell`, `damage`, `healed`, `effect` | 128 | 512 |
| `on_item_used(e)` | For each potion, scroll or book a unit has spent, after all units have acted | `unit`, `item`, `healed` | 64 | 512 |
| `on_gear_changed(e)` | Once a tick for a permanent hero whose worn things changed, after all units have acted | `unit`, `put_on`, `taken_off` | 64 | 2048 |
| `on_kill(e)` | At final death, after gold, counts and quest credit | `skill`, `value` | 240 | 1024 |

Casts, including attacks that start as weapon spells, have no swing facts.
A saved swing resumes without another start.
A script can change harm before it is dealt:
[`on_before_damage`](#change-harm-with-on_before_damagee) is asked at the moment
of the harm, before `on_damage` and `on_spell_hit`. A blow it stops or turns into
a miss ends in `on_attack_finished` like a stopped or missed blow of the game.
Excess facts of each kind are skipped and the limit is reported once.

```python
def on_attack_started(e):
    if e.target and e.target.hp * 2 < e.target.max_hp:
        ui.float_text(e.attacker, "Finish him")
```

The combat facts have `attacker`, `target`, `party`, `mission`, `time`, `state` and this mod's `settings`.
If the mod has no settings, `settings` is `None`.
A missing unit is `None`, including an uncredited killer. See [unit fields](#fields-in-scripts).
The party lists the player's living
permanent heroes on the map, including companions but excluding hired
mercenaries. The actor comes first, then ascending unit number. A monster,
a hired mercenary or a summoned creature has `party = None`.

The deed trains `skill` 1 to 5, or 0 for none. `value` is the whole
target value after Mind and game modifiers, zero for an ineligible pair.
A miss, an unreachable target or a refused strike on a flyer gives
`hit = 0`. Armour can leave `hit = 1` and `damage = 0`. Damage counts
health lost to the blow alone. If a living target falls to the blow or
its spell, `felled` is 1, otherwise 0.

On a miss, `hit_worth` estimates the hero's gain for a successful blow.
For a hero under attack it estimates a return blow against this attacker.
It uses the missed primary roll or the midpoint for a return blow,
midpoints for extra rolls, armour and the skill cap. It draws no random
numbers. Without an eligible fighter facing a hostile computer opponent
it is zero.

```python
def on_attack_finished(e):
    if not e.hit:
        ui.float_text(e.attacker, "Miss")
```

#### Every loss of health with `on_damage(e)`

The event comes once for each loss of health by a blow, a spell or poison,
in the order of the losses. The spell may come from a book, a scroll, a weapon,
a building or the map. A blow with a weapon spell gives two events, the blow
first. An area spell gives one for each unit it hurts, each time it hurts.
A large unit is hurt once for each of its cells the spell covers, so it can
give several events in one tick. Poison hurts it once at a time.

| Field | Value |
|---|---|
| `attacker` | Who did it. `None` when nobody did, when he has left the map, and for poison laid by one who has died since |
| `target` | Who lost health, or `None` when he is already gone |
| `damage` | Health lost |
| `cause` | `"blow"`, `"spell"` or `"poison"` |
| `spell` | The word of the spell, as in `on_cast`, or `None` for a blow |
| `skill` | The skill this loss trains in the attacker, 1 to 5, or 0 for none |
| `felled` | 1 when this very loss made a standing target fall, otherwise 0. A fallen unit may get up and fall again; count the dead in `on_kill`, which comes once, at final death |

The events of a tick come together, after all units have acted. `hp` of both
units shows that end, so an attacker may already be dead. Test
`e.attacker.hp > 0` before healing him. With several events in a tick each one
sees what the scripts before it changed.

There is no event for a miss, a blow the armour stops, healing, health a
map trigger or a taken off item takes, the health Fire Sacrifice costs,
damage to a building or harm to a decayed body. Health a script takes
with `modify_hp`, `deal_damage` or `cast_spell` gives none either, so an answer cannot call itself.

Copy [vampire](examples/vampire/) to `mods/vampire/` or create these four files.
A hero gets back a share of the health his blows, spells and poison take from
units of other players. Open **Vampire** on the hero pane to set the share.

`mods/vampire/mod.toml`

```toml
id = "vampire"
title = "Vampire"
version = "1.0"
api = 2
```

`mods/vampire/settings.toml`

```toml
[share]
scope = "hero"
type = "int"
label = { en = "Health from harm done (%)", ru = "Здоровье от урона (%)" }
min = 0
max = 50
default = 20
```

`mods/vampire/state.toml`

```toml
[drunk]
scope = "hero"
type = "int"
min = 0
max = 1000000000
default = 0
```

`mods/vampire/main.star`

```python
NAME = tr("Vampire", "Вампир")

def on_damage(e):
    a = e.attacker
    if e.party and a.hp > 0 and e.target and e.target.owner != a.owner:
        gain = min(e.damage * e.settings.share // 100, a.max_hp - a.hp)
        if gain > 0:
            modify_hp(a, gain)
            modify_state("drunk", gain, hero=a)
            ui.float_text(a, "+", gain, color=0xff4040)

def page(v):
    return ui.window(NAME, ui.slider("share"),
        ui.value(tr("Health taken", "Выпито здоровья"), v.hero.state.drunk))

ui.entry("hero", NAME, page, hero="any")
```

#### Every unit a spell reaches with `on_spell_hit(e)`

The event comes once for each unit one application of a spell reaches, whoever
sent it: a book, a scroll, a weapon, a building, the map or a thing picked up.
It is told for harm, healing, Drain Life (its victim) and an effect. It also
comes when protection left no damage or a heal found full health. An area
that strikes at once is one event for each unit, however many of its cells
were covered. Each stage of a spell that spreads in rings counts anew.
A wall or a cloud that stays gives an event only when it lays an effect the unit
did not have. What it takes is in `on_damage` alone.

| Field | Value |
|---|---|
| `attacker` | Who cast it. `None` when nobody did or when he has left the map |
| `target` | Whom it reached, or `None` when he is already gone |
| `spell` | The word of the spell, as in `on_cast` |
| `damage` | Health this application took, or 0 |
| `healed` | Health it gave back, or 0 |
| `effect` | The word of the effect it left on the target, as in `effects` of a unit, or `None`. Bless that only takes off Curse leaves none |
| `skill` | The skill it trains in the attacker, 1 to 5, or 0 for none. For a mage who heals or blesses it is the school of the spell |

`on_damage` and `on_spell_hit` share one order, that of the events themselves.
The losses of an application come before its hit. An area gives all its losses first,
then one hit for each unit in the order it reached them. A blow with a
weapon spell gives the loss of the blow, the loss of the spell and the hit.
Both units show the end of the tick, as in `on_damage`.

An attacking spell on a unit that is no enemy is told too: one's own, an ally's or
a neutral that stays neutral. After it `give_experience` can pay. A script that pays
for `damage` must compare the owners itself, as the mender below does for `healed`.

There is no event for a cast that was refused or did not work, a heal the game keeps
from an enemy, Teleport, Summon, Control Spirit, a building as the target, a later
pulse of a standing effect or anything a script does.

Copy [mender](examples/mender/) to `mods/mender/` or create these three files.
A mage gains experience in the school of the spell for the health he gives back to
units of his own player, himself included. Open **Mender** in the spell book to set the share.

`mods/mender/mod.toml`

```toml
id = "mender"
title = "Mender"
version = "1.0"
api = 2
```

`mods/mender/settings.toml`

```toml
[percent]
scope = "hero"
type = "int"
label = { en = "Experience for healing (%)", ru = "Опыт за лечение (%)" }
min = 0
max = 200
default = 100
```

`mods/mender/main.star`

```python
NAME = tr("Mender", "Целитель")

def on_spell_hit(e):
    mage = e.attacker
    patient = e.target
    if not (e.healed and e.party and mage.mage and patient and patient.owner == mage.owner):
        return
    ui.float_text(patient, "+", e.healed, color=0x60ff60)
    for gain in give_experience(mage, e.healed * e.settings.percent // 100):
        ui.float_text(gain.unit, "+", gain.amount, " XP", color=0x60ff60)

def page(v):
    return ui.window(NAME, ui.slider("percent"))

ui.entry("book", NAME, page, hero="mage", key=True)
```

#### A thing is used

```python
def on_item_used(e):
    if e.item and e.item.kind == "potion" and e.healed > 0:
        ui.float_text(e.unit, "+", e.healed)
```

`on_item_used(e)` is told once for each potion, scroll or book a unit has spent,
after all units have acted. A refused use, `take_item`, a trade and a drop give no call.
A scroll counts when it leaves the pack, before its spell is cast. One that comes back
because another order took its place has been told already.

| Field | Value |
|---|---|
| `unit` | The unit that spent it |
| `item` | The thing, as `find_item` gives it. Read `e.item.word` and `e.item.kind`; `name` differs by language and is not for events. `None` when it has no word |
| `healed` | Health it gave at once, or 0 |

At most 64 calls a tick, 512 steps each.

Copy [potion-diary](examples/potion-diary/) to `mods/potion-diary/`. It counts each hero's potions in memory of scope `hero` and floats the word and the count over him.

#### What a hero wears changes

```python
def on_gear_changed(e):
    for thing in e.put_on:
        if thing and thing.kind == "weapon":
            ui.float_text(e.unit, thing.word)
```

`on_gear_changed(e)` is told once a tick for a permanent hero whose worn things
differ from those at the start of the tick, whatever moves he made in it.
It comes after all units have acted and after `on_item_used`.
It is not told at a LOAD, when a hero arrives, falls or leaves in the tick,
for `enchant_item`, or for a change `on_weapon` makes.

| Field | Value |
|---|---|
| `unit` | The hero whose things changed |
| `put_on` | The things he put on, in slot order |
| `taken_off` | The things he took off, in slot order |

Each thing in these lists is the value `find_item` gives: read `thing.word` and
`thing.kind`. A thing without a word is `None` here. A thing that only moved to another place is in neither list.
At most 64 calls a tick, 2,048 steps each.

#### Change harm with `on_before_damage(e)`

The game asks once for each loss of health a blow, a spell, poison or a script is about to
deal, after armour and every resistance and before the health goes. The script
lets the harm stand, gives another number or calls it a miss. These are the losses
`on_damage` tells of, and those of `deal_damage` and `cast_spell`, which it does not tell. The question stands before `on_damage` and `on_spell_hit`,
at the moment of the harm, when other units have still to act in this tick.
A large unit under an area spell is asked for on each of its cells.

| Field | Value |
|---|---|
| `attacker` | Who does it. `None` when nobody does, when he has left the map, and for poison laid by one who has died since |
| `target` | Who is about to lose health |
| `damage` | The harm after armour and resistance, as the mods before this one left it |
| `rolled` | All this harm before armour and every resistance, the elemental parts of a blow included |
| `cause` | `"blow"`, `"spell"`, `"poison"` or `"script"` |
| `spell` | The word of the spell, as in `on_cast`, also for one of `cast_spell`. `None` for a blow and for `deal_damage` |
| `skill` | The skill this harm trains in the attacker, 1 to 5, or 0 for none |

| Answer | What happens |
|---|---|
| `None` | The harm stands |
| A whole number | This is the harm. Below 0 counts as 0, above 2147483647 as 2147483647. Drain Life takes no more than the health the target has and 10 more |
| `"miss"` | No harm, and a blow becomes a miss |
| Anything else | An error of the script. The harm stands |

| `cause` | Where it comes from | After 0 | After `"miss"` |
|---|---|---|---|
| `"blow"` | A swing or a shot | A blow the armour stopped. `on_attack_finished` gives `hit = 1` and `damage = 0` | A miss. `on_attack_finished` gives `hit = 0`, with `hit_worth` as after any miss, and `on_training` can pay for it |
| `"spell"` | A book, a scroll, a weapon, a building, the map, an area, Drain Life, an effect that lowers health at once or by pulses | The spell has reached the target and takes nothing. `on_spell_hit` gives `damage = 0`. Drain Life gives nothing | The same as 0 |
| `"poison"` | Each bite of poison | This bite takes nothing. The poison stays | The same as 0 |
| `"script"` | [`deal_damage`](#hurt-a-unit) of any mod and the harm of a spell of [`cast_spell`](#cast-a-spell). `attacker` is the `source` | `deal_damage` returns 0, and the function that called it goes on. The spell takes nothing | The same as 0 |

After 0 or `"miss"` nothing was lost, so `on_damage` is not told at all. After
another number it tells the health truly lost. Experience, the credit for the
kill, the spell a weapon casts on a wound and what Drain Life gives all follow
the harm answered.

The game does not ask about a miss, harm the armour left at 0, a building, a
decayed body, health a script changes with `modify_hp` and everything else `on_damage` leaves out.
It makes its own draws for the blow or the spell before it asks, so a mod that
answers `None` changes nothing in the fight. The forecast in `e.attacks` and
`hit_worth` do not know what a mod will answer.

Every mod with this event runs, in load order, without `load-after`. Each sees in
`damage` what the last one left. After 0 or `"miss"` the rest are not asked.
What a function wrote with `set_state` stays, also when a later mod stops the harm.

Inside the event work the calls that only ask, [`chance`](#act-by-chance),
`set_state`, `modify_state` and `ui.float_text`. Everything else that acts
is an error, because the harm is not dealt yet, and `-check` names the file and the
line. Do it in `on_damage` or `on_attack_finished`. A setting with `scope = "hero"`
gives in `e.settings` the value of the attacker. A rule of the target keeps its
number in [memory](#mod-memory) or in a setting without `scope`.

A hero who sometimes dodges a blow:

```python
def on_before_damage(e):
    if e.cause == "blow" and e.target.skills and chance(20):
        ui.float_text(e.target, "Dodge", color=0x80c0ff)
        return "miss"
```

A critical hit of the party:

```python
def on_before_damage(e):
    if e.cause == "blow" and e.party and chance(10):
        ui.float_text(e.attacker, "Critical hit", color=0xffd040)
        return e.damage * 2
```

Copy [ward](examples/ward/) to `mods/ward/` or create these four files. A ward
takes the harm done to a hero until it is spent, and it fills again with time.
A line on the map and the page **Ward** on the hero pane show what is left.
The memory holds how much was spent and when. A new mission clears it, so every
mission begins with a full ward. In town `v.time` is 0, before the time kept,
and the page shows the ward full.

`mods/ward/mod.toml`

```toml
id = "ward"
title = "Ward"
version = "1.0"
api = 2
```

`mods/ward/settings.toml`

```toml
[size]
type = "int"
label = { en = "Harm the ward takes (points)", ru = "Сколько урона держит оберег" }
min = 1
max = 10000
default = 30

[refill]
type = "int"
label = { en = "Points back a second", ru = "Сколько возвращается за секунду" }
min = 0
max = 1000
default = 1
```

`mods/ward/state.toml`

```toml
[used]
scope = "hero"
type = "int"
min = 0
max = 10000
default = 0

[at]
scope = "hero"
type = "int"
min = 0
max = 2147483647
default = 0
```

`mods/ward/main.star`

```python
NAME = tr("Ward", "Оберег")

def left(hero, now, settings):
    memory = hero.state
    if now < memory.at:
        return settings.size
    return max(settings.size - max(memory.used - (now - memory.at) * settings.refill, 0), 0)

def on_mission_started(e):
    for hero in e.party:
        if hero.state:
            set_state("used", 0, hero=hero)
            set_state("at", 0, hero=hero)

def on_before_damage(e):
    hero = e.target
    if hero.state and hero.hp > 0:
        rest = left(hero, e.time, e.settings)
        takes = min(e.damage, rest)
        if takes > 0:
            set_state("used", e.settings.size - rest + takes, hero=hero)
            set_state("at", e.time, hero=hero)
            return e.damage - takes

def bar(v):
    if v.hero and v.hero.state:
        return ui.progress(NAME, left(v.hero, v.time, v.settings), v.settings.size)

def page(v):
    return ui.window(NAME, bar(v), ui.value(tr("Points back a second", "Возвращается за секунду"), v.settings.refill))

ui.entry("hero", NAME, page, hero="any")
ui.hud(bar)
```

#### Methods

Call `give_experience(to, amount)` in any event but `on_before_damage`. In a question there is no
deed, so every receiver trains his own skill.
Use a unit from the event or the party itself. `None` pays nobody.
Give a final integer from 0 to 2147483647. Mind does not apply again.
The actor trains the deed's skill, skipping a deed with no skill.
Others train their weapon or main school. A missing main school uses
the highest trained school, lowest slot on a tie. Add `skill=1` through
`skill=5`, or a skill word, to choose one slot for everyone, fighters included.

Session and enemy reward restrictions apply to each receiver. For the
target, the attacker is the enemy. An ownerless target or dead killer
pays nobody. As in ordinary play, a blow against another player's unit
gives no experience. Only blows against computer opponents count.
In `on_damage` this holds for a spell and poison too, and in `on_spell_hit`
for a spell on a hostile unit. On a unit that is not hostile, as with a heal or a
blessing, no enemy stands against the receiver, so the healer can be paid.
The limits of the game type and of the skill stay.
Eligible party members split the sum equally in party order,
one extra point each until the remainder runs out. Each share has its own
cap. Excess is lost. A skill at its limit gets nothing.

Both forms return a list of actual gains in payment order. Each has
`unit` after payment and positive `amount`. No gain gives an empty list.
These payments trigger no events. Invalid arguments and a call past the
limit of 64 commands fail before payment. An error drops that handler's text and
keeps completed payments.

#### Ordinary awards and current_action

For each ordinary award `on_experience(e)` runs first in the last loaded
mod defining it. Calling `current_action(e)` once with this very event
passes the award to the previous mod, ending at the game's payment, and
returns all gains made below in the same list format.

Return nothing. Omitting the call skips the remaining awards for this
event. An error or step limit before delegation or a successful payment
lets the next mod run. After either action the handler stops with the
payments already made. Each tick allows 64 awards with 512 steps per
mod per award. Further awards go straight to the game.

Read `mission`, `time`, `state`, `hero`, `enemy` (`None` for a book), `party`, `settings`, `skill`,
`value`, `amount` (ordinary gain), `worth` (before the personal cap)
and `cause`. Causes are `"blow"`, `"spell"`, `"book"`, `"poison"`,
`"kill"` and the extra awards `"miss"` and `"wound"` from `on_training`.
[Practice](examples/practice/) still runs. To show ordinary gains, use
this handler alone.

```python
def on_experience(e):
    for gain in current_action(e):
        ui.float_text(gain.unit, "+", gain.amount, " XP")
```

`-trace-rules` shows facts, calls to `current_action`, requested and
paid amounts and the reason `skill at its limit`. It also names the reasons of refused commands.

### Start and win of a mission

| Fact | When | Calls per tick | Steps per mod |
|---|---|---|---|
| `on_mission_started(e)` | Once, at the first step of a new mission | 64 | 4096 |
| `on_mission_won(e)` | Once, when the script of the map reports the win, before the victory window | 64 | 4096 |

`e.party` lists the player's living permanent heroes on the map, main hero first.
In a network game each player with such a hero gets his own call. A player who enters a running map
is told the start once, and not again when he returns with the same hero.

A LOAD repeats neither fact. After Continue on the victory window the win stays silent, and
a loss tells nothing. What the start gives is there in the first frame. What the win gives
goes to the town and the next mission with the party.
`pay` takes the gold of the player whose party it is. A setting of one hero is read for `e.party[0]`.

Copy [purse](examples/purse/) to `mods/purse/`. It pays 100 gold for each companion at the start and 1000 at the win.

```python
START = 100
WIN = 1000


def reward(hero, gold):
    modify_gold(hero, gold)
    ui.float_text(hero, "+", gold, color=0xffd040)


def on_mission_started(e):
    companions = len(e.party) - 1
    if companions > 0:
        reward(e.party[0], START * companions)


def on_mission_won(e):
    reward(e.party[0], WIN)
```

#### Between two missions

`on_between_missions(e)` is called once for each win, when the party is home, the reward is paid and the
hired men have recovered, and before the next map or the town opens. It is the place to change the campaign.
A loss, a restart, a mission left, the last mission of the campaign and a network game give no call.

| Read | Meaning |
|---|---|
| `e.mission` | The mission just won |
| `e.next` | The mission that opens at once, `None` when the party goes to its town or to the map |
| `e.party` | The party as it came home, main hero first. The fallen the game brings back are among them |
| `e.state` | [Mod memory](#mod-memory). Names of scope `mission` still hold what the won mission left, to read only |

The commands of a [town button](#change-something-in-a-town) work here with the same bounds, `enchant_item` too, and so do `set_state`,
`modify_state` and `set_setting`. What they change stands in the next save. `give_experience` to the party
divides the amount among its living heroes. `has_room`, `print` and [`chance`](#act-by-chance) work as in a town. There is no
map and no screen: `cast_spell`, `cell`, `deal_damage`, `get_players`, `get_relation`, `get_units`, `order_unit`, `remove_unit`, `set_relation`, `spawn_unit`, `ui.float_text` and the window calls
stop the function, and `-check` names the line. Every mod is told, in load order.

The hires of the campaign can be changed here and nowhere else:

| Call | Result |
|---|---|
| `get_hires()` | All hires by number: those of the game from 1, then a mod's own from 101. Each has `id`, `count` of the men who can be hired, the `full` number, `open` (1 while the town can offer him), `rest` (missions he still rests), `level` of the next man hired (0 where he has none), `price` of all his men together and `removed` |
| `modify_hire(id, amount)` | Adds men, or takes them away with a negative amount, within none and the full number. Returns how many there are now. At none the tavern does not offer them |
| `set_hire(id, open=False)` | Closes a hire until a script calls `set_hire(id, open=True)`. The game keeps counting his men and his rest. Returns `None` |
| `set_hire(id, level=3)` | Gives the men hired from now on this level. Those already hired keep theirs. Both values may stand in one call. Returns `None` |
| `remove_hire(id)` | Removes him from this campaign for good: no tavern offers him again and he does not recover. The other calls on him stop the function |

In the first game a hire is a squad: numbers 1 and 2 are the Catapult and the Ballista, 3 to 15 the rows `NPC03` to
`NPC15`, and 14 are the mace guards. Men taken away come back as the fallen do, one after each later win. `open=True` also puts a
squad on the campaign's list before its time. He is then offered in each chapter whose own list has him.

In the second game a hire is one man, numbers 1 to 20. His `full` is always 1, and `count` is 1 while he can be
hired and 0 while he is closed or lost. `modify_hire(id, -1)` closes him and `modify_hire(id, 1)` opens him, also after he
fell, and no win brings him back by itself. A number the game holds no man for is refused.
A mod's own hire, 101 to 200, is a squad in both games and comes back as his row says ([A mod's own hires](#a-mods-own-hires)).

The chapter or the stage of the campaign gives the level, a `[[hire]]` row of a mod may state another
([Hires of a mod](#hires-of-a-mod)), and a script's level goes before both. A level the game has no row for stops the function: 1 to 4 in
the first game, none for hires 1 and 2; in the second game the levels its table holds for that hire. A level changes no price.
What a script closed or removed, and the level it gave, stands in the save and stays there when the mod is off. A refusal reads `hire` in `-trace-rules`.

Copy [guards](examples/guards/) to `mods/guards/`. The three mace guards of mission 20 of the first game are the men the
tavern hires out as number 14. Each who dies there is missing from that squad in the town, and with all three dead the tavern
offers no mace guards. Later wins give them back one at a time.

```python
def on_between_missions(e):
    if e.mission == 20:
        modify_gold(e.party[0], 500)
```

### Act each second

`on_second(e)` runs once in each second of a running mission, in both games and in network play.
It is one call for the whole map, whoever plays, and every mod gets it in load order.

| Question | Answer |
|---|---|
| What is in `e.party` | The living permanent heroes on the map of all persons, by player number, each main hero first. It may be empty |
| What is `e.time` | The seconds of the mission. It grows by exactly 1 with each call, and the first call has 1 |
| Does a LOAD lose a second | No. It neither loses nor repeats one |
| Which seconds are these | Those of the game, 16 ticks each. At a fast speed they pass sooner. A pause, a menu and the town have none |
| Who pays with `pay` | The one person who plays, while a hero of his lives. With several persons, or without a hero, it stops the function with the reason `gold`. `modify_gold(unit, sum)` works always |
| Whose settings are read | A setting of one hero is that of `e.party[0]` when one person plays, and `None` with several |

Copy [thorn-ring](examples/thorn-ring/) to `mods/thorn-ring/`. Each five seconds a plain silver ring
takes 2 health from every enemy who stands beside the hero who wears it. Who dies of it is that hero's kill.

```python
RING = "Uncommon Silver Ring"
HARM = 2


def on_second(e):
    if e.time % 5 != 0:
        return
    for u in e.party:
        if u.hp <= 0 or not [i for i in u.worn if i.word == RING]:
            continue
        for foe in get_units(near=u, reach=1):
            if get_relation(u.owner, foe.owner) == "hostile":
                deal_damage(foe, HARM, source=u)
```

Mistakes to avoid:

- `e.party[0]` with an empty party is an error. Ask `if e.party:` first, or go through the party with a loop.
- `e.time == 300` is true once. For each fifth second ask `e.time % 5 == 0`. A setting of 0 in place of the 5 is a
  division by zero, so give the setting `min = 1`.
- A thing a hero wears is in `u.worn`. `count_item` counts the pack too.

### Rising text with `ui.float_text`

Use `ui.float_text(unit, part, ...)` in a fact, `on_item_used`, `on_gear_changed`, `on_experience`,
`on_training`, `on_before_damage`, `on_cast`, `on_walk_cast`, `on_clear_path`, `on_weapon` or their helpers. A page, HUD,
`init` or top-level code cannot call it. It returns `None`.

| Argument | Default | What to give |
|---|---|---|
| `unit` | Required | A unit from this event, such as `e.hero`, `e.enemy` or a target from `e.spells`. A number is invalid. `None` draws nothing |
| `part, ...` | At least one | Strings, integers and texts of `tr`. The game draws a `tr` text in the player's language and joins the parts without spaces. Use 1 to 32 printable characters in total, in each language |
| `color=` | `0xffffff` (white) | RGB from `0x000000` to `0xffffff` |
| `side=` | Away from damage, left for your own units and right for others | −4 to 4 pixels per animation tick. Zero goes straight up |
| `speed=` | 3 | 1 to 6 pixels up per animation tick |

Each handler can draw 16 lines. The step shows at most 128. Extra lines
are silently dropped. Errors and rejected answers discard that call's text.
Lines over one unit in one tick stack in order, even when
identical. They follow the damage display switch and fog of war, last one
second and disappear on load. A save keeps no labels.

### Choose a spell with `on_cast(e)`

In both games one living mage in a human player's permanent party gets a
turn each tick. The game takes the tick modulo the number of these mages
in ascending map number order. A busy mage misses the turn. Movement,
retreat, a manual order, an explicit support order and an action already
under way take priority. The game tries the assigned spells and ordinary
healing at rest before asking the mod. In the second game that healing is
part of support: while a wounded unit waits for it, the mod is not asked,
unless you ordered the mage to attack someone. Clear the assigned spells to
give the rule more chances.

| Read | Meaning |
|---|---|
| `e.hero` | Mage with the [unit fields](#fields-in-scripts) |
| `e.settings.name` | This mod's starter value |
| `e.spells` | Known automatic book spells the mage can pay for, in ascending spell number order |
| `s.id`, `s.cost` | Spell number and mana cost from the mage's book |
| `s.word`, `s.range` | Spell word and range in cells |
| `s.school`, `s.level` | School number and the mage's current skill in that school |
| `s.attack` | 1 for an attack aimed at enemies, 0 otherwise |
| `s.targets` | Up to 20 units with the same fields as the hero, nearest first, ties by map number |

Distance is the larger of the two differences between the units' map cells.
A large creature is measured from its top left cell. Sight, allegiance,
reach and spell restrictions apply. An ordered attack keeps its victim, who
must already be an enemy. Support follows the player's level and target
settings. Healing offers the normal patient and summoning the caster.
Spells without targets stay out. An empty list skips the call.

A downed enemy has `t.hp` of 0 or less. He is listed for damaging spells,
because the game's own automatic cast finishes the downed too. Test
`t.hp > 0` to spend mana on standing enemies only.

Area spells follow the rules of the automatic cast, even at a victim you
ordered the mage to attack.

- In the first game a target is left out if the area would hurt the mage,
  your other units or your allies.
- The second game does not protect friends. Fire Ball, Wall of Fire, Poison
  Cloud and Blizzard are listed only while the area around some enemy in
  sight holds more enemies than other units and not the mage. The spell
  goes to the target you name and can still hurt friends beside him.

Return `(s.id, t.id)` with a target from that spell's list, or the `pick`
of an entry of `e.attacks` below. The mage casts from the current position
and keeps the assigned spells and attack range.
Returning `None` or falling through leaves ordinary support available. So
does a pair outside the list, which the game also reports. None of them
spends mana.

#### What an attack would do

`e.attacks` tells the rule what each attack would do before the mage pays
for it. It has an entry for every attack of `e.spells` and each of its
targets, in the same order: the aim at the unit first, then the aim ahead
of it, when there is one. The game works an entry out only when the script
reads the list.

| Read | Meaning |
|---|---|
| `x.spell`, `x.target` | Spell number and map number of the target |
| `x.cost`, `x.level`, `x.hp` | Mana cost, the mage's skill in the school, the target's health |
| `x.damage` | Health the first impact takes from the enemies in sight, added up; from each no more than he has |
| `x.friends` | The mage's own and allied units, himself included, that the area would reach. In the first game it is 0, because such an aim is never listed |
| `x.lead` | 1 for an aim at the ground ahead of a walking enemy |
| `x.overlap` | 1 when the spell crosses a damaging area that already lies in sight |
| `x.pick` | Return it to cast this entry |
| `e.heal_cost` | Mana cost of the cheapest heal the mage casts by himself, with or without a patient; 0 when he has none |

The damage is what the game would do with every random roll at its middle,
against the protection the targets have now. The first impact is the
explosion, the first wave of a spreading spell, or the first moment of a
cloud or wall, with every bite of that moment: Poison Cloud bites twice then
in the first game and once in the second. Later moments are not counted, so a
curse or a wall that only blocks shows 0. A spell that falls on random cells, such as Meteor Storm, stays in
`e.spells` but is not listed here. Reading the list changes nothing in the
game.

An aim ahead exists only for a spell that can be aimed at the ground, and a
target that is walking in sight. The game follows his walk for the time the
mage turns and casts, the flight, and the wait before a cloud, wall or
spreading spell first strikes. It stops where he is going, or where the
mage's side no longer sees. A walker goes round a wall, or an area one cell
about its centre, that already stands: there is no aim ahead when he would
reach it only after the step he is in as it appears. So a fast walker often
has none for Wall of Fire.

#### Train the weaker school

Copy [tutor](examples/tutor/) or create these three files. Among the attacks
that do at least a set share of the best damage, the mage takes the school he
knows less, then the weakest enemy. In the first game no listed aim reaches
his own side. In the second the risk slider is the only guard: at 0, as it
starts, he takes no aim that reaches them now; at 1 or more he may hit that
many. The choices are on two tabs behind the button of the mage's book.

`mods/tutor/mod.toml`

```toml
id = "tutor"
title = "School practice"
version = "1.0"
api = 2
```

`mods/tutor/main.star`

```python
def on_cast(e):
    a = e.settings
    mana = e.hero.mana - (e.heal_cost if a.heal else a.reserve)
    risk = a.risk
    lead = a.lead
    zones = a.zones
    ok = [x for x in e.attacks if x.damage and x.cost <= mana and x.friends <= risk and (lead or not x.lead) and (zones or not x.overlap)]
    if not ok:
        return
    floor = max([x.damage for x in ok]) * (100 - a.loss)
    # One number orders by the weaker school, then the weaker victim, then damage.
    school = 1000000000000 if a.train else 0
    victim = 1000000 if a.weak else 0
    top = None
    for x in ok:
        if x.damage * 100 >= floor:
            rank = x.damage - x.level * school - x.hp * victim
            if top == None or rank > top:
                top = rank
                best = x
    return best.pick

title = tr("Mage tactics", "Тактика мага")

def tactics(v):
    return ui.window(title,
        ui.tabs("plan",
            ui.page(title, ui.check("train"), ui.check("weak"), ui.check("lead"),
                ui.check("zones"), ui.check("heal"), ui.slider("reserve")),
            ui.page(tr("Risk limits", "Пределы риска"),
                ui.text(tr("The first game never aims at your own; risk is for the second.", "В первой игре по своим не бьет; риск нужен во второй.")),
                ui.slider("risk"), ui.slider("loss"))),
        ui.button("reset", tr("Reset", "Сброс"), on_press=reset))

def reset(p):
    ui.reset()

ui.entry("book", title, tactics, hero = "mage", key = True)
```

`mods/tutor/settings.toml`

```toml
[train]
scope = "hero"
type = "bool"
label = { en = "Train the weaker school", ru = "Тренировать слабую школу" }
default = true

[loss]
scope = "hero"
type = "int"
label = { en = "Damage loss (%)", ru = "Допуск потери урона (%)" }
min = 0
max = 100
default = 50

[weak]
scope = "hero"
type = "bool"
label = { en = "Finish the weakest", ru = "Добивать слабейшего" }
default = true

[risk]
scope = "hero"
type = "int"
label = { en = "Allies exposed at most", ru = "Риск для своих, чел." }
min = 0
max = 4
default = 0

[lead]
scope = "hero"
type = "bool"
label = { en = "Allow leading", ru = "Упреждение" }
default = true

[zones]
scope = "hero"
type = "bool"
label = { en = "Allow overlapping areas", ru = "Сочетание зон" }
default = true

[heal]
scope = "hero"
type = "bool"
label = { en = "Reserve one heal", ru = "Запас на одно лечение" }
default = true

[reserve]
scope = "hero"
type = "int"
label = { en = "Otherwise keep mana", ru = "Иначе оставить маны" }
min = 0
max = 500
default = 12
```

#### Stop to help with `on_walk_cast(e)`

In both games, define this function in `main.star` with `api = 2` to let a
party mage pause between steps. Each permanent mage under human control
gets a chance on reaching the centre of a cell if the walk continues.
The last cell belongs to ordinary casting. A new order that tick, an
attack, retreat, escort, support order, pickup, collection, building use
or another action takes priority.

One function can answer both events because they have the same fields, with
`e.walking` set to 1 in `on_walk_cast` and 0 in `on_cast`.

```python
def on_walk_cast(e):
    return on_cast(e)
```

On the move, `e.attacks` is empty and `e.spells` lists only support spells
with `attack` set to 0. The game checks the support level and target settings, plus
the support spells the player assigned. In the first game, with support
off, the usual idle heal can still appear if the mage can spare the mana.
The game skips empty lists and targets already under the same buff.

Return `(s.id, t.id)` from the list without `lead`. The mage stops, casts, recovers and
continues to the same destination unless given a new order. Another pause
requires another step. Return `None` to walk on.

Copy [march](examples/march/) or create these files. Open **Help on the
march** in the spell book and switch it on for each mage you want to stop.
The mage heals the offered patient below the chosen percentage of full
health (60 by default). Otherwise the mage casts Haste if offered.

`mods/march/mod.toml`

```toml
id = "march"
title = "Help on the march"
version = "1.0"
api = 2
```

`mods/march/main.star`

```python
def on_walk_cast(e):
    if not e.settings.walk:
        return
    for s in e.spells:
        if s.word == "Heal":
            for t in s.targets:
                if t.hp * 100 < e.settings.below * t.max_hp:
                    return (s.id, t.id)
    for s in e.spells:
        if s.word == "Haste":
            return (s.id, s.targets[0].id)

title = tr("Help on the march", "Помощь в пути")

def march(v):
    return ui.window(title, ui.check("walk"), ui.slider("below"))

ui.entry("book", title, march, hero = "mage", key = True)
```

`mods/march/settings.toml`

```toml
[walk]
scope = "hero"
type = "bool"
label = { en = "Stop to help", ru = "Останавливаться для помощи" }
default = false

[below]
scope = "hero"
type = "int"
label = { en = "Heal below (%)", ru = "Лечить при здоровье ниже (%)" }
min = 0
max = 100
default = 60
```

#### Keep mana for healing

Use [reserve](examples/reserve/) on its own. Set the amount to keep in
the starter, for example to the cost of a heal. The mage uses the first
attack that leaves that much mana and has a standing target. The reserve applies only to attacks
this rule requests. Assigned spells and ordinary support can still spend it.

`mods/reserve/mod.toml`

```toml
id = "reserve"
title = "Mana for healing"
version = "1.0"
api = 2
```

`mods/reserve/settings.toml`

```toml
[keep]
type = "int"
label = { en = "Keep mana", ru = "Запас маны" }
min = 0
max = 10000
default = 10
```

`mods/reserve/main.star`

```python
def on_cast(e):
    for s in e.spells:
        if s.attack and e.hero.mana - s.cost >= e.settings.keep:
            for t in s.targets:
                if t.hp > 0:
                    return (s.id, t.id)
```

### Clear a passage with `on_clear_path(e)`

A computer fighter chasing an enemy may find the next step blocked by a
fallen unit that can still be healed. The game asks only when the fighter
cannot find a step around it and removing that unit alone would open the
whole step. The fighter must see it and be able to hit it in melee.

The fighter `e.attacker` is chasing `e.target`. The unit in the way is
`e.fallen`. If it belongs to the fighter's side or an ally, `e.ally` is 1.
For a hostile unit it is 0. Neutral units are never offered.
Read `e.mission` and shared settings as usual. Hero settings give `None`.

Return `True` for one swing. `False`, `None` or an error leaves the chase
alone. This question does not accept `change(...)`.
Only one fighter gets the offer for a given body each tick.
The game asks before each swing. The mod can allow up to ten attempts
per fall. A swing can miss or deal no damage. Either counts as an attempt.
Healing the unit in time cancels the strike. The fighter resumes chasing
the same enemy if it is still a valid target.

On the ground, a fallen unit at 0 health stays at 0 unless healed or hurt.
From −1 to −9 it gradually loses health on its own. At −10 or below it can
no longer be healed. The way opens only when the game removes the body
from the cell.

If a saved swing has lost its attempt count, the game still loads.
The fighter cancels the swing on the next tick. If the save assigns two
fighters to the same body, only the first in turn order may strike.

Finishing an ally can prevent healing and affect quests. The blow keeps
the previous attacker's credit and leaves relations alone.

Copy [clearway](examples/clearway/) or create these three files.
The example allows strikes against fallen enemies. To include allies,
open **Clear a passage** on the panel and tick **Finish fallen allies**.
In multiplayer only the host can change this shared setting.

`mods/clearway/mod.toml`

```toml
id = "clearway"
title = "Clear a passage"
version = "1.0"
api = 2
```

`mods/clearway/main.star`

```python
def on_clear_path(e):
    return e.ally == 0 or e.settings.allies == 1

title = tr("Clear a passage", "Расчистить проход")

def passage(v):
    return ui.window(title, ui.check("allies"))

ui.entry("panel", title, passage, key=True)
```

`mods/clearway/settings.toml`

```toml
[allies]
scope = "mod"
type = "bool"
label = { en = "Finish fallen allies", ru = "Добивать упавших союзников" }
default = false
```

### Two weapon sets with `on_weapon(e)`

A hero of yours keeps two sets, I and II: a weapon and a shield each. The
player fills them in a window of the mod and takes one by a button.
[hands](examples/hands/) is the whole mod. The sets belong to the mod that
defines `on_weapon`: its rows, `ui.swap` and `ui.take` work only with that
handler. It may return `None` every time and leave the choice to the player.

A set names the things themselves. A second sword of the same kind does not
stand in for the recorded one. A recorded thing that is sold, given to another
member, dropped, worn out or gone leaves its own place empty; the other hand
and the other set stay. A thing bought back is a new thing.

The sets stay with the hero or companion: through the town, its saves and the
next missions. A saved game and a player who joins keep them. A save opened with
the mod off keeps them for the time it is on again. A mission started
without a mod that has `on_weapon` ends them, and so does a new map of a
network game. An exported character takes none along.

Put `ui.kit(1)` and `ui.kit(2)` in a window of an entry with `hero`, or in a
`ui.row`. A mod window is too narrow for two of them side by side, so the row
places one under the other. Each is the row of one set:

| Part of the row | What it does |
|---|---|
| Two cells, weapon and shield | Show what the set holds. The pointer names it |
| `<` and `>` | Choose another thing for that hand out of the hero's pack and hands |
| Record | Store what the hero holds now as this set |
| Clear | Empty the set |
| Take | Put the set in the hero's hands. In hand: he holds it already |

A two-handed weapon leaves the shield cell empty. A set is taken whole, both
hands in the same step, or not at all, and the usual rules say who may wear
what. A button waits for the next step of the game.

From a press, `ui.swap()` takes the set the hero does not hold, and `ui.take(1)`
or `ui.take(2)` takes that one. The weapon-swap key of the game, `W` or
`Shift+W` where `W` opens the quest log, does what `ui.swap()` does once a
hero has a set.

`on_weapon(e)` returns `1`, `2` or `None` to keep what the hero holds:

```python
def on_weapon(e):
    if e.phase == "attack" and not e.current.allowed:
        if e.second.ready and e.second.allowed:
            return 2
    return None
```

Record a sword as I and a bow as II. With this rule, order an attack on a
flyer. The fighter can draw the bow before the sword would cost him the
order. A nearer enemy on the ground does not replace the flyer in the question.

| `e` | Value |
|---|---|
| `e.phase` | `"attack"` for a specific enemy or `"idle"` for the nearest visible enemy of a free fighter |
| `e.settings.name` | A setting of this mod |
| `e.hero`, `e.enemy` | Each has the [unit fields](#fields-in-scripts) |
| `e.distance` | Gap to that enemy in cells, `1` beside it |
| `e.by_hand` | `1` while a fight goes on in which the player himself changed this hero's weapon or shield, else `0` |
| `e.casting` | `1` if any visible enemy is casting, including one behind the target |
| `e.current`, `e.first`, `e.second` | Hands now, set I and set II. Each has `ready`, `worn`, `weapon` and `shield` (item codes, `0` for none), `allowed` and `reach` |

A set may hold a shield alone, after its weapon was sold or lost. It is still
ready, and a hero who takes it fights with bare hands. Check that `weapon` is
not `0`, as the example does.

A recorded set is ready when both hands can be filled as recorded. Check
`allowed` for whether that weapon can hit this enemy in this game. Compare
`distance` with `reach` for whether the enemy is close enough. A long weapon
alone need not let a fighter strike a flyer in the second game.

The rule also runs for a group order, a fighter choosing an enemy, a new
swing and a fighter who still holds a target but cannot reach it by walking.
An order during a swing, Stone Curse, a cast or a scroll waits until the
fighter can change weapons. Saving or joining keeps the queued enemy.
A pass keeps the usual choice. If a set is missing or cannot hit the named
enemy, the fighter keeps his weapon and the mod report gives the reason.

A change by hand takes priority for that step. A later call can change it back,
so return `None` while `e.by_hand` is `1` to leave the player his choice. The
example does so at the top. The game itself forbids nothing.
Taking a set, the swap key, and putting on or taking off a weapon or shield
count. Record, Clear, the arrows and an order that changed no hand do not.
The fight ends after 16 quiet steps in a row, one second at the usual speed.
A step is quiet when the hero attacks nobody, no enemy aims at him and he sees
none. `e.by_hand` also ends with the mission, when the weapon is lost, dropped
or sold, when the script changes the set and when both sets are cleared. A
saved game and a player who joins keep it.

Only standing fighters with sets are asked. A mage can still switch by hand.
An automatic change that would bring the fighter down fails. The rule runs
at most once per fighter per tick, with 512 steps per call. Every fighter
with a target has his own call. After attacks, up to four idle fighters
take their turn. Above 8,192 units the game skips the idle search and
`e.casting` in an attack reports only whether the named enemy is casting.

### Limits

Give the handler one required argument. Define named helpers and constants
at the top level or import them with `load("lib.star", "share")` from the
same mod. Nested functions and lambdas are unavailable.
Globals freeze after loading. Use signed 64-bit integers, `//` for division,
strings, comparisons of simple values, loops and plain assignments.
Use `==` and `!=` on units to compare their identity in any function.
Lists and dictionaries can use one loop per comprehension. Use scalar
keys and index one element at a time. Dictionaries keep insertion order.

Use `len`, `range`, `min`, `max`, `sorted` and `fail("message")`.
Keep range arguments between −536870912 and 536870912 inclusive.
A failure message takes up to 256 bytes.
Sorting and extrema take simple values. Use positional arguments.
Tuples can be constructed as pairs. A pair is not taken apart by `a, b = f()`: write
`p = f()`, then `p[0]` and `p[1]`. `+` adds numbers only. To join lists `a` and `b`, write
`[a[i] if i < len(a) else b[i - len(a)] for i in range(len(a) + len(b))]`. Texts are
not joined: put the number in the text with [`tr`](#words-and-numbers-of-a-text). Collection methods, slices, recursion, floating point,
the system clock and access to the computer are unavailable.
The one source of randomness is [`chance`](#act-by-chance).

| Limit | Maximum |
|---|---|
| Source | 64 KiB per file, 256 KiB together, 32 files deep |
| Settings | 32 per mod. Integer bounds fit signed 32 bits. Up to 32 distinct ASCII choices of 1–32 characters |
| Memory | 64 names per mod, with the same integer and choice limits as settings |
| Acting calls | 64 per event handler or press, including messages, `give_experience` and `chance` |
| Load | 1,000,000 steps per mod, 128 levels of nested syntax |
| `spawn_unit` | 16 units per tick for all mods together, none while 2048 living units stand on the map |
| `cast_spell` | 16 spells per tick for all mods together, none while 256 spells of scripts wait, fly or stand as an area |
| `on_experience` | 64 calls per tick, 512 steps each |
| `on_attack_started` | 64 calls per tick, 512 steps each |
| `on_attack_finished` | 128 calls per tick, 512 steps each |
| `on_damage` | 240 calls per tick, 512 steps each |
| `on_spell_hit` | 128 calls per tick, 512 steps each |
| `on_item_used` | 64 calls per tick, 512 steps each |
| `on_gear_changed` | 64 calls per tick, 2,048 steps each |
| `on_before_damage` | 4,096 questions per tick for all mods together, 512 steps per mod in each. Past them the game's own harm stands, reported once |
| `on_kill` | 240 calls per tick, 1024 steps each |
| `on_mission_started`, `on_mission_won` | 64 calls per tick, 4,096 steps each |
| `on_second` | One call per second of a mission, 16,384 steps each |
| `on_between_missions` | One call per win, 4,096 steps |
| Training | First 32 qualifying blows per tick in order, 256 steps each |
| Casting | One call per tick, 49,152 steps and up to 16,384 extra unit or cell visits, and as many again for `e.attacks`. An oversized choice is skipped in full and reported once |
| `on_walk_cast` | Up to 8 calls per tick in unit order, 8,192 steps and 16,384 extra unit or cell visits per call |
| `on_clear_path` | Up to 8 calls per tick in unit order, 1,024 steps each |
| Weapon sets | One call per fighter per tick, up to four idle calls, 512 steps each |
| Collections and temporary data | 2,048 entries per collection, 256 KiB temporary payload per call |

Check and launch refuse bad declarations, syntax and missing dependencies.
Training, cast and weapon decisions keep ordinary play on errors or exhausted budgets.
In `on_before_damage` the harm then stands as the mods before left it.
The game names the mod, file and line on the first failure of each kind
at that line.
Each kind of handler has its own budget. Later turns still run.

`tutor` takes about 115 steps for an entry of `e.attacks` that passes its
filters and far less for one it drops, so about 420 entries fit one call even
when every one passes. Measured on the spell books of both games with twenty
enemies in reach: 280 entries standing and up to 403 walking, 16,000 to
25,000 steps, about 1 ms of script. 400 entries that all pass take 46,500
steps and 2 ms. The game needs 1 to 3 ms more to make the list and the
forecast. The forecast used at most 15,300 of its 16,384 visits.

Making the list for `on_cast` reads every unit of the map up to five times
and the sight of the mage's side up to twice. An area costs only its cells
and the units on them. By this count the largest shipped map, Horror with
1,815 units, uses about 9,100 visits before sight and targets. A large
party there, or a map with well over 2,000 units, can pass the limit. The
mod is then not asked and ordinary support goes on.

When several mods define `on_training`, `on_cast`, `on_walk_cast`, `on_clear_path` or `on_weapon`, the game asks the one that stands later in the load order first.
Its `None` passes the question back to the mod before it, and so does an error. At the end the game's own rule decides.
The first other answer stands, `False` and `0` too, and the rest are not asked. To be asked before another mod, name that mod in `load-after`.
The facts and [`on_before_damage`](#change-harm-with-on_before_damagee) run in every mod and need no order.
Use the same mods, files, order and starter values for network play
and to resume a mission. Both network players also need the same version
of AgainROM and the same game in the same language with unchanged game files.

### Try it

| Call | What it does |
|---|---|
| `print("left", e.target, n)` | Writes a line with the mod, the file and the line of the script to the error output: `againrom: hunt/main.star:12: left <unit 7> 3` |

You see the line with `-check`, with `-trace-rules` and in a [headless run](#headless-runs). In play
nothing is written, and the script does the same. `print` works everywhere, takes any values and
costs 4 steps and one for each value. A mod prints up to 64 lines in one step of the game, one
load, one drawing or one press. It is told once that there were more. A window drawn again prints
only what has changed. A press that acts on a map prints at its step, on every machine that shows
such lines. To show a value in play use `ui.float_text` in an event or `ui.message` in a handler.

`-check` runs the top level of the scripts. It names syntax errors, unknown names,
event fields, settings and memory. It checks literal writes and follows calls
from drawing functions. It names a call of a script command or of your own function
with too many or too few arguments; a call of a function that reading cannot tell
is not judged. It also names an argument whose kind the writing plainly shows to be
wrong, such as a list in `ui.value` or text in quotes where a number is wanted.
A name or a computed value is not judged. It runs no handler. Computed values still need a test in play.

Copy [practice](examples/practice/) to `mods/practice/`. Choose the two
percentages in the starter. In a separate terminal launch, pass each
setting you want to change from its default of 50% for a miss or 5% for a wound.
Replace GAME with the install folder. The first command shows the active
rule and any overrides. The second shows each decision in a fight against
a computer enemy, including the percentage and the experience gained.

```text
againrom.exe -assets "GAME" -mods practice -mod-setting practice.miss=25 -mod-setting practice.taken=10 -check
againrom.exe -assets "GAME" -mods practice -mod-setting practice.miss=25 -mod-setting practice.taken=10 -trace-rules
```

## Buttons and windows

Open an unpacked mod in the editor and choose **Mod scripts**. Select a file to edit
its text. **New example (API 2)** creates the following Hunt example as `main.star`
and sets the manifest to API 2 in the same undo step. With an entry already in place,
**New example file** adds a separate `hunt.star` with a free name. It leaves the
entry and API alone. Copy the desired lines into the entry to use them.
Copy, cut and paste keep tab indentation.

**Check** runs the script loader of `-check` with the draft manifest, settings,
memory declarations and scripts, required mods and default settings. Only modules reached from the entry
run. Click an error in this mod to edit its line. Errors in required mods
stay in the report. **Preview** cycles through windows, town squares and rooms.
It names rows cut off by a panel. It uses seven kills and a sample hero for windows that request
one. The picture accepts no input and writes nothing. Both reports say when
they use script text that differs from disk.

**Save mod** (Ctrl+Alt+S) works without a map and accepts script errors.
If another program changed a script left untouched here, saving and undoing
a title edit keep that change. If both editors changed the script, the save
names the copy of the outside version kept beside the file.

```python
def hunt(v):
    return ui.window("Hunt", ui.value("Monsters", v.kills))

ui.entry("panel", "Hunt", hunt)
```

Put this in `main.star` with `api = 2` in the manifest. Both games show
a button by the command panel. A shared button opens a scrolling list in
mod order, then by function name. Reuse a mission window in town with
`ui.entry("town", "Hunt", hunt)`. Give each window at one place its own
named function except for town variants below. Functions can appear in any order in a file, but a constant must precede the line
that reads it while the file loads. A function with a computed default becomes
available at its definition. Use `tr("Hunt", "Охота")` wherever a label is expected.

### Words and numbers of a text

`tr` gives a text in the language of the player. Every call that takes a text takes it: the calls of `ui`, `refuse` and `fail`.

| Write | Text |
|---|---|
| `tr("Hunt", "Охота")` | One in English, one in Russian |
| `tr("hunt.title")` | The text of that key in [`text/en/strings.toml` and `text/ru/strings.toml`](#texts-of-a-mod) of the mod |
| `tr("hunt.left", n=left)` | The same with a number: where the text holds `{n}`, the number stands |
| `tr("Left: {n}", "Осталось: {n}", n=left)` | The same without a key |

The names are yours, and there may be several: `tr("hunt.left", n=left, all=total)`. Each takes a whole number, never a text.
A text without a number after the key keeps its braces. `-check` names a key that no file has, a number without its place
in the text and a place without its number, if the key or the text stands in quotes.
A label holds 1 to 256 characters in each language, the numbers included.

| Call at the top level of the main file | Effect |
|---|---|
| `ui.entry(place, caption, fill, hero=None, key=False, tip=None)` | Offer a window. The name of the fill function identifies the entry. |
| `ui.hud(fill)` | Offer one line on the map. Return `ui.text`, `ui.value`, a progress bar, a string or `tr` text alone, or `None` to leave it blank. The game writes the mod's id before the line. |

| Place | Button |
|---|---|
| `"main"` | Main menu, lower left |
| `"game"` | End of the in-game menu |
| `"settings"` | Mods in Game Options |
| `"panel"` | Beside the command panel |
| `"hero"` | Beside the selected hero's card |
| `"inventory"`, `"book"` | Above the open strips |
| `"portrait"` | Top right corner of the character pane on the map. It shows [one small button](#a-small-button-and-the-corner-of-the-character-pane) and opens no window |
| `"stats-top-left"`, `"stats-top-right"`, `"stats-bottom-left"`, `"stats-bottom-right"` | Corners of the statistics card below the character pane on the map. Each shows [one small button](#a-small-button-and-the-corner-of-the-character-pane) and opens no window |
| `"town"` | Square in either game. A free `at=` position puts a button on the square at every size. With `at=` omitted or the spot occupied, only Alt+M opens the entry at 640×480, 800×600 and 1024×768. |
| `"shop"` | Shop in either game |
| `"tavern"` | Tavern or inn, including an inn on a mission map |
| `"school"` | School in the first game. The second game has none and warns; use the square, shop or tavern |
| `"world"` | World map in either game |

Each entry appears only at the named place. Only `"game"` adds a script row
to the in-game menu, in town or on a mission. For both the square and the menu,
register the same window twice, with `"town"` and `"game"`. Over a town
both windows read the same town data. `v.place` names the entry used.

In the last five places, Alt+M opens the entries for that place.
A button beside the lower right corner also opens them where the margin
allows. On the square it offers only entries without a free `at=`.
A long side caption becomes Mods on a plain button or frame. On the world map, pressing Alt before M
will neither start a mission nor start or skip a journey.
The [practice](examples/practice/) button shows both training percentages.

On game, panel, hero, inventory, book, portrait and the four corners of the
statistics card, add `key=True` to offer a shortcut in
Keys. It starts unassigned. Taking a key moves it from its previous
action. Defaults clears the assignment. Keys belong to the player's
profile for that game. The shortcut works on the map even with the strip hidden.

In ordinary windows in town and on the world map, `hero="any"`, `"fighter"` or `"mage"`
binds the starting hero. Read the hero, items and book in the fill function.
Without `hero=` a window has no `v.hero`; in a room it means all members.
A button can run [town commands](#change-something-in-a-town).
Changes to live settings take effect immediately and travel with the
campaign save into the next mission. A shop or inn on a mission map uses
the local player's first main hero and the mission's orders. Only the host
can change shared settings there. A network wait hides the window and
blocks entry. When play resumes in the same room, the window returns with
the text you typed. Leaving closes it.

The hero is fixed in these ordinary windows. If the hero does not match the filter,
the game says which hero the window requires. Weapon set rows are hidden
and `ui.swap()` and `ui.take()` do nothing, including in shops and inns
on a mission map.

Use the same hero filter on mission entries
to require one selected party hero of your own. Without one the game
asks the player to select a hero. The page follows that
hero until closed or the hero is lost. A map line follows the selection.
The game refreshes up to three enabled lines every five ticks, in mod
order. In Game Options choose Mods, then Map lines to hide all or
individual lines for this run. The lines take no clicks.

| Read in the fill function | Meaning |
|---|---|
| `v.place` | Entry place, or `"hud"` for a map line |
| `v.settings.name` | This mod's starter or [live](#settings-that-change-in-play) value in the mission or campaign. The main menu uses defaults for live values. A hero's setting is `None` while `v.hero` is |
| `v.kills` | Monsters credited to this player in the mission, zero outside a mission |
| `v.hero` | Hero in the pane of a room, otherwise the bound hero or `None`. See [fields](#fields-in-scripts). |
| `v.state`, `v.time` | [Mod memory](#mod-memory) and whole mission seconds |
| `v.mission`, `v.party` | Mission number and permanent heroes, leader first |
| `v.local.get("choice", 0)` | Local list selection or tab by control ID, counting from zero, or the committed text of a `ui.field` |
| `v.items` | Worn items by slot, then the pack in order. The purse has the balance in `count`. Empty without a hero. See [item fields](#fields-in-scripts). |
| `v.book` | Known spells in book order. Empty without a hero. See [spell fields](#fields-in-scripts). |

| Return or include in a window | Result |
|---|---|
| `ui.window(title, *rows)` | A window with a fixed title and exit. Give the rows as separate arguments. |
| `ui.row(*children)` | Children side by side. A child with no room goes under the others. A row inside a row is one child, so it makes a column |
| `ui.text(label)`, `ui.heading(label)` | Wrapped paragraph or section heading |
| `ui.value(label, value)` | Label and value in two columns. The value is a number, a string or a `tr` text |
| `ui.progress(label, n, maximum)` | Bar and number. Use signed 32-bit integers and a positive maximum. |
| `ui.picture(ui.art("2.3"))` | The picture of entry 3 in document register 2 of this mod, fitted to the row |
| `ui.list("choice", ["One", "Two"])` | List text or integers. Select locally. Enter or double-click sends a press. |
| `ui.list("skill", [(s.name, s.level) for s in v.hero.skills])` | A pair puts text on the left and a value (text or integer) on the right. Only lists take pairs. `rows=5` shows five rows at once, 1 to 12, 4 without it. |
| `ui.tabs("tab", ui.page("A", ui.text("One")), ui.page("B", ui.text("Two")))` | Switch between groups of rows |
| `ui.check("show")` | Check box of a live `bool` setting |
| `ui.slider("miss_share")` | Slider of a live `int` setting |
| `ui.number("miss_share")` | The same setting by typed digits and `-`, `+`, which count from the field |
| `ui.select("mode", ["One", "Two"])` | A live `choice` setting by arrows or a drop-down list |
| `ui.radio("mode", ["One", "Two"])` | The same as a group of radio buttons, at most 10 choices. A group taller than the window scrolls |
| `ui.field("note", "Note")` | A local line of text, 64 characters. Enter or leaving the field commits it to `v.local`. It changes no rule |
| `ui.item(v.items[0])` | The cell of an item with its count and its game hint |
| `ui.spell(v.book[0])` | The book icon of a spell with its hint |
| `ui.hero(v.hero)` | The portrait of the bound hero, as his card shows it, no higher than the window body |
| `ui.button("done", "Done", style="frame", on_press=ui.close)` | Send a press when released inside, or with Enter. See the styles under [A room in a town](#a-room-in-a-town). |
| `ui.button("done", "Done", tip="Return to play", on_press=ui.close)` | Any child or entry takes `tip=`, text or `tr` of 1–256 characters. Use one hint per element. A child can override its row. A cut caption comes before the hint. |
| `ui.tip(ui.button("done", "Done", on_press=ui.close), "Return to play")` | Attach a hint to any child, on hover or keyboard focus |
| `ui.kit(1)`, `ui.kit(2)` | The row of a [weapon set](#two-weapon-sets-with-on_weapone) of `v.hero` |

A click or arrow key in a list updates `v.local.get("skill", 0)` for the
list above and calls `fill` in the same step. A command can use that index
for its price. The selection stays through a command or a change of hero.
If the index is past the end, the last row becomes active.

Set the handler on the control, as in `ui.button("learn", "Learn", on_press=train)`
or `ui.list("skill", names, on_press=train)`. Give the name of a function taking
one required argument, without parentheses. Use `on_press=ui.close` to leave.
An explicit `None` is invalid. The same rule applies to room commands.

Define a common `on_press(p)` for the remaining controls if needed. Only one
handler runs per press. Every button needs one, except a small button with `setting=`. A list without a handler just
changes the selection. Read `p.state`, `p.time`, `p.mission`, `p.party`, `p.id`, `p.view`, `p.hero` (the same as `p.view.hero`)
and `p.index` (list position starting at zero, otherwise `None`).

```python
def note(v):
    return ui.window("Note", ui.button("hello", "Hello"), ui.button("leave", "Leave"))

def on_press(p):
    if p.id == "leave":
        ui.close()
    else:
        ui.message("Hello!")

ui.entry("panel", "Note", note)
```

Call any of these in a handler. An optional `return` before a call
ends the function and runs the command once. With no `open` or `close` the page stays open.

| Call | Result |
|---|---|
| `ui.close()` | Leave |
| `ui.open(other_fill)` | Replace the page with another entry at the same place in this mod |
| `ui.set("mode", "on")` | Change one live setting of this mod |
| `ui.reset()` | Return this mod's hero settings to their defaults on a page with a hero, else the shared ones |
| `ui.swap()` | Take the [weapon set](#two-weapon-sets-with-on_weapone) the hero does not hold |
| `ui.take(1)`, `ui.take(2)` | Take that set |
| `ui.message(text)` | Show a message |

The game applies the changes in call order, then follows the last `ui.close`
or `ui.open`, then shows messages. An error stops the function at its line and
closes the page. Calls above that line still count. The limit is 64 calls per press, including messages.

`ui.window`, `ui.panel`, `ui.row` and `ui.page` also take a list of rows in the
place of a row and skip `None`, so a comprehension makes a grid:
`ui.row([ui.item(i) for i in v.items])`. There is no `*list`.
`ui.item` can also show the result of `find_item`. Use `ui.spell` with entries from `v.book`
and `ui.hero` with `v.hero`. A list shows a scroll bar inside its column
only when more entries are available than it can show.
The `id` of a check box, slider, number, select or radio
is its setting, so bind a setting once per window.

The window body scrolls. A portrait, a row of cells or a group that does
not fit is cut at its edge and never covers the way out.

Tab and Shift+Tab walk the controls, close an open drop-down list and
scroll to the next control. Arrows move a slider, a radio group or a
list, choose in a drop-down, and go left or right between the controls of
a row. Enter presses or commits, Space ticks a check box. Escape or a
right click closes an open list or gives a typed edit its old value
first, then closes the window.

An edit keeps the focus until a click or Tab, and keeps it when the rows
above change. Enter, leaving the field or pressing Close applies the
text of a `ui.field` or a whole number within bounds. A button reads
the latest text in `p.view.local`. An invalid number stays in focus with
the allowed range shown until the player corrects or cancels the edit.

A check box or slider takes its caption, bounds and `id` from the
setting, so use each once per window. In a window a hero's setting needs an entry
with `hero`. In a mission these controls, `ui.set` and `ui.reset` send the same change
as the page of settings: it waits with `...` for the next step of the
game, only the host changes a shared value, and a setting with
`editable = false` is refused. A press on a mission page can also pay, give, teach and
write memory, see [Change something on a map](#change-something-on-a-map).
An order the game cannot apply when
its step comes leaves the old value and says so.
A map button adds no pause. A window opened in a menu keeps its pause.
A dialogue or an outcome hides a window on the map and gives it back
afterwards, unless the mission or the hero is gone. A map button appears only
when it fits. On the mission
map, hover over a shortened Mods button to read the full caption.

The game calls the fill function on opening, after local changes and
on mission ticks when visible values change. Reading `v.time` also refreshes
the page or line when the whole second changes. Use at most 16 entries per
mod, 64 controls per window or room including tab pages, 256 item and spell
cells, 256 labels per list,
256 characters per label and unique control IDs of 1 to 64 bytes.
Pictures come from the mod's document registers in file order, then from
`assets/buttons/`, up to
1024 pixels per side and 4,194,304 pixels in total. A fill or press
gets 32,768 steps, a line or the fill of a corner button 2,048. A bad page closes with a message.
A broken line disappears.

### A small button and the corner of the character pane

`ui.icon(id, label, icon, ...)` is a button of 32 by 32 pixels with a picture on
a framed tile. It stands anywhere a button does, several in a `ui.row`, but not
among the `commands=` of a room.
It is a short way to write `ui.button(id, label, icon=icon, style="small", ...)`.
It takes the other arguments of `ui.button` by name, except `style=` and `line=`.

```python
def camp(v):
    short = None if v.gold >= 50 else "Not enough gold"
    return ui.window("Camp", ui.row(
        ui.icon("heal", "Heal", "Potion Big Healing", tip="For 50 gold", off=short, on_press=heal),
        ui.icon("buy", "Buy a potion", "Potion Big Mana", tip="For 50 gold", off=short, on_press=buy)))

def heal(p):
    wounds = p.hero.max_hp - p.hero.hp
    if wounds <= 0:
        refuse("This hero is not wounded.")
    pay(50)
    modify_hp(p.hero, wounds)
    ui.message("The wounds are dressed.")

def buy(p):
    pay(50)
    give_item(p.hero, "Potion Big Mana")

ui.entry("panel", "Camp", camp, hero="any")
```

| Argument | Effect |
|---|---|
| `icon="Wood Crossbow"` | The game's picture of an item, by the word `give_item` takes. A weapon or armor needs its material: `"Long Sword"` alone has no picture, and the check says so. An entry of `v.items` or the answer of `find_item` works too |
| `icon="assets/buttons/camp.png"` | A picture of the mod, exactly 32x32. One with a transparent pixel lies on the tile, an opaque one covers it. `ui.art` of that size works too |
| `label`, `tip` | The label is not drawn. It is the first line of the hint, and `tip` comes under it |
| `icon=[a, b]`, `state=n` | 2 to 8 pictures. `state` says which one shows, from 0; `True` and `False` are 1 and 0. `label` and `tip` may be lists of the same length |
| `icon=[a, b]`, `setting="far"` | One picture for each value of a live `bool` or `choice` setting, `False` first. A press sets the next value, after the last the first. Give no `on_press` and no `state` |
| `off="Not enough gold"` | Works on any button. It is dark, takes no press, and its hint ends with this text. `None` leaves it on |

A change made elsewhere shows at once.

The place `"portrait"` puts one small button on the character pane during a
mission. Its function returns one small button, or `None` for no button now.
This one switches a hero's own `bool` setting `far` and needs no handler:

```python
# The picture follows v.settings.far: False is near, True is far.
def weapon(v):
    return ui.icon("weapon", ["Fights near", "Fights from afar"],
                   ["Iron Long Sword", "Wood Crossbow"], setting="far")

ui.entry("portrait", "Weapon", weapon, hero="fighter", key=True)
```

The script needs this setting:

`settings.toml`

```toml
[far]
scope = "hero"
type = "bool"
label = { en = "Fights from afar", ru = "Стреляет издали" }
default = false
```

`hero=` works as in other mission places: one selected hero of your own.
A press does what a press in a mission window does. `ui.open(page)` opens a page
the mod registered at `"panel"`, `"hero"`, `"inventory"` or `"book"`, and
`ui.close()` does nothing.
When several entries fit, the first in mod order shows. A right click shows the
next, and the hint names it. The shortcut of `key=True` presses the button of
its entry.

The places `"stats-top-left"`, `"stats-top-right"`, `"stats-bottom-left"` and
`"stats-bottom-right"` put one small button each on the corners of the
statistics card below the character pane during a mission. They follow the
same rules as `"portrait"`, each with its own entries, hint and right click.
They stand on the ornament of the card and cover none of its text, and they
stay while the pack and the book are open. The card stands at every window
size; no button stands there while the player shows the statistics in the pane
itself with J. Each corner needs a function of its own, since the function
names the entry.

```python
def mana(v):
    off = None if v.gold >= 50 else "Not enough gold"
    return ui.icon("buy", "Mana potion", "Potion Big Mana",
                   tip="For 50 gold", off=off, on_press=buy)

def buy(p):
    pay(50)
    give_item(p.hero, "Potion Big Mana")
    ui.message("The mana potion is in the pack.")

ui.entry("stats-bottom-right", "Mana potion", mana, hero="any")
```

Copy [first-aid](examples/first-aid/) to `mods/first-aid/`. It has this button and one that dresses wounds for 50 gold.

### A room in a town

Return a room from a square entry to show the party beside your own panels.
[Trainer](examples/trainer/) shows skills and prices. Its buttons only show messages.

```python
def room(v):
    return ui.room(ui.panel((16, 10), (432, 120),
                            ui.value("Gold", v.gold), ui.button("hello", "Hello", on_press=greet)))

def greet(p):
    ui.message("Welcome!")

ui.entry("town", "Trainer", room, at=(290, 40), town="kaarg")
```

| Call | Effect |
|---|---|
| `ui.entry("town", caption, fill, hero=None, at=None, town=None, tip=None, key=False, style="button")` | All squares by default. `at=(x,y)` puts the button on the picture. Omit it for the side button. |
| `ui.room(*panels, commands=[], background=None, pack=False, book=False)` | Up to 8 panels and 4 command buttons. Black field or a 464×480 `ui.art` picture. |
| `ui.panel(at, size, *rows, tip=None)` | Two pairs of integers. At least 108×108 inside the field. Window rows start 20 pixels inside the frame and do not scroll. |
| `ui.button(id, label, line=None, tip=None, style="frame", on_press=train, icon=None, state=None, setting=None, off=None)` | Text or integer. `line` goes below the label. Use unique IDs across panels and commands, up to 64 controls. |
| `ui.message(text)` | Show a message. |

Use the town word from the Towns page, for example `kaarg`, `plagat` or `druids`.
For the same fill, the matching town wins over the general entry.
An unknown word matches nothing. The button must fit inside 640×480.
Over a door, person or earlier button it moves to the side. Alt+M still opens it.

| `style=` on `ui.entry("town", ...)` and `ui.button` | Appearance |
|---|---|
| `"button"` | Filled button, the default on the square. There it is 36 pixels high and 80–160 wide by caption. |
| `"frame"` | Outline and caption, with no shade underneath. The default in windows and panels. |
| `"plate"` | Carved town plate with the command font. The caption turns yellow on hover and sinks one pixel on press. Without the picture the game uses `"button"`. |
| `"small"` | [Tile of 32×32](#a-small-button-and-the-corner-of-the-character-pane) with the picture of `icon=`, the same as `ui.icon`. Not for `ui.entry` and `commands=`. |

The plate keeps its height. On the square its width runs from 80 pixels
to the full plate width (122–130, depending on the picture). Each line has 16 pixels less
for text. The hint shows the full text of a cut line.
Panel buttons keep their layout. Allow extra height for a plate.
In `commands=` the original town plates remain unless a button specifies `style=`.

Arrows change `v.hero`. As in the shop, the room skips hired soldiers.
`hero=None` or `"any"` includes all other members,
`"fighter"` or `"mage"` filters them. Read `v.gold` and the hero's `max_mana`,
`mage`, `stats` (`id`, `name`, `value`, `limit`) and `skills` (`id`, `name`,
`level`, `limit`, `school_price` for the next lesson at the school rate from the first game).

I or the bag opens the pack, B or the pane corner the book. Both are for viewing.
Escape or right click closes the top layer first. With fewer than four commands
the game adds Exit. A button can also call `ui.close()`.

Drawing and loading change nothing. Call this from a function the game runs for an action, such as on_press.
The game can call `fill` twice on opening. It first tries a window.
Use `-check` for calls through helpers,
double hints, unknown towns and button placement. Use Preview to see clipping.
In a [headless run](#headless-runs), use `frame` on the square, `activate`
with target `mod:trainer/room`, then `frame`, then `activate` with target
`heal`. Read `message` in the state.

### A smithy

Copy [forge](examples/forge/) to `mods/forge/`. The Smithy button appears near the bottom of every town square.
Choose a place, shape, quality and material. Each list follows the previous pick.
The heading shows the gold you have. The card shows the price and warns if this hero cannot wear the piece.
The room supplies Exit. Buy looks up the same three words again.

```python
item = find_item(row.word, tier.word, material.word)
if not item or item.price <= 0:
    refuse("Not for sale")
pay(item.price)
give_item(press.hero, item.word)
```

Here `row`, `tier` and `material` are the selected entries. A failed payment stops the press before the gift.
As with other commands, a later refusal does not undo a payment.

### An enchanter

Copy [enchant](examples/enchant/) to `mods/enchant/`. Pick a worn item, keep its effects or choose one to
replace, then select an effect and an amount. The list starts at `effect.minimum`.
The card shows the result before you buy.
The mod sets the fee. Here `item` comes from `press.hero.worn`, `effect` is a choice from the list
and `old` is the word to remove, or `None`.

```python
made = enchanted(item, effect.word, amount, replace=old)
if not made or made.price <= item.price:
    refuse("Not for sale")
pay(made.price - item.price)
enchant_item(press.hero, item, effect.word, amount, replace=old)
```

Ask first, then pay and change the item in the same press. A failed payment stops the press.
A later refusal leaves earlier payments in place.

### Which call runs where

| Call | Loading | Drawing, map line | Press in a town | Press on a map | Press in a shop or an inn on a map | Press in the main menu or Game Options | Event of a mission | `on_before_damage` | Between missions |
|---|---|---|---|---|---|---|---|---|---|
| `tr`, `print`, `fail`, `count_item`, `has_room`, `find_item`, `enchant_choices`, `enchanted` | yes | yes | yes | yes | yes | yes | yes | yes | yes |
| `ui.window` and all that draws | no | yes | no | no | no | no | no | no | no |
| `ui.message`, `ui.open`, `ui.close`, `ui.set` | no | no | yes | yes | yes | yes | no | no | no |
| `ui.float_text` | no | no | no | yes | no | no | yes | yes | no |
| `cell`, `get_players`, `get_relation` | no | on a map | no | yes | no | no | yes | yes | no |
| `get_units` | no | on a map | no | yes | no | no | yes | no | no |
| `pay`, `modify_...`, `give_item`, `take_item`, `give_experience`, `enchant_item`, `refuse` | no | no | yes | yes | no | no | yes | no | yes |
| `spawn_unit`, `remove_unit`, `deal_damage`, `cast_spell`, `order_unit`, `set_relation` | no | no | no | yes | no | no | yes | no | no |
| `get_hires`, `set_hire`, `modify_hire`, `remove_hire` | no | no | no | no | no | no | no | no | yes |
| `chance` | no | no | yes | yes | no | no | yes | yes | yes |
| `set_state`, `modify_state` | no | no | yes | yes | no | no | yes | yes | yes |
| `set_setting` | no | no | yes | yes | no | no | yes | no | yes |
| `change` | no | no | no | no | no | no | `on_training`, `on_cast`, `on_walk_cast`, `on_weapon` | no | no |

A shop or an inn on a map trades with its own copy of the packs and the purse until its deal goes back to the
game. A command beside it would be lost or done twice, so its pages only show things. Put the button on a page of the map.
Where a press cannot run a call, the handler stops and the player reads why. `-check` names a call that stands where it does not run,
but says nothing about the pages of a shop, an inn, the main menu and Game Options.

### Change something in a town

For `set_state`, `modify_state` and `set_setting` see [Mod memory](#mod-memory).
Use a button or list handler for the commands below. Drawing and loading cannot run them, nor can
a page of the main menu or of Game Options, nor one opened in a shop or an inn on a mission map. A press on a map page runs them too, see
[Change something on a map](#change-something-on-a-map), and so do the events of a mission,
see [Change something in an event](#change-something-in-an-event).

| Command | Bounds and result | When it stops the handler |
|---|---|---|
| `pay(sum)` | 0 to 2147483647 gold. Returns the balance after payment. | Too little gold. |
| `modify_skill(unit, skill, amount)` | Adds to the trained level, from 1 to `skill.limit` (100). Sets experience for that level. Returns the level. | Wrong class or level outside the range. |
| `modify_stat(unit, stat, amount)` | Adds to `stat.value`, from 1 to `stat.limit`. Returns the value. | The result falls outside the range. |
| `modify_hp(unit, amount)` | Adds to current health, from 1. More than the unit can hold stops at `unit.max_hp`. Returns the health it has then. | Would kill the unit. On a map [`deal_damage`](#hurt-a-unit) can. |
| `modify_mana(unit, amount)` | Adds to current mana, from 0. More than the unit can hold stops at `unit.max_mana`. Returns the mana it has then. | Would go below zero. |
| `modify_gold(unit, amount)` | Adds to the shared purse, from 0 to 2147483647. Returns the balance. | Would go outside the range. |
| `enchant_item(unit, item, effect, amount, replace=None)` | Changes the worn piece in place and returns `None`. Takes no gold. | The hero, place or piece changed, or the effect does not fit. |
| `give_item(unit, name, count=1)` | Puts 1 to 1,000 things in the pack. Pass their `word`. The shown `name` depends on language. Returns `None`. | The pack cannot take them all. Then it gets none. |
| `take_item(unit, name, count=1)` | Takes 1 to 1,000 things out of the pack, all or none. What the unit wears stays. Returns `None`. | The pack holds fewer: "It is not in the pack." |
| `give_experience(to, amount, skill=None)` | 0 to 2147483647 for a unit. Returns a list of gains with `unit` and `amount`. | Caps reduce the award. An empty list is a valid result. |
| `refuse(reason)` | Text or `tr`, 1 to 256 characters. | Always stops and shows the reason. |

Pass `press.hero` or one hero from `press.party` at a time. Changes need a living unit.

`count_item` counts worn things and `take_item` does not take them, so a count of 5 does not promise five in the pack.
Take before you give: if the pack holds too few, the handler stops and the reward stays with you.
`has_room` asks about one more thing only. A quest thing can be taken too, and a mission that asks for it can then not be won.
Copy [bones](examples/bones/) to `mods/bones/`. The killer of a skeleton gets a bone, and a button beside the hero's card changes five for a ring:

```python
# A skeleton leaves a bone to its killer. Five bones buy a ring.
def on_kill(e):
    if e.attacker and e.target.kind == "skeleton":
        give_item(e.attacker, "bone")


def page(v):
    return ui.window(tr("Five bones", "Пять костей"),
                     ui.value(tr("Bones", "Кости"), count_item(v.hero, "bone")),
                     ui.button("trade", tr("Take a ring", "Взять кольцо"), on_press=trade))


def trade(p):
    # The bones go first: without five of them the press stops here.
    take_item(p.hero, "bone", 5)
    give_item(p.hero, "Uncommon Silver Ring")


ui.entry("hero", tr("Bones", "Кости"), page, hero="any")
```

Use signed whole numbers for `modify_*`. Zero does nothing and is no refusal.
A higher maximum leaves current health or mana alone. A lower one cuts it to fit.

Use `body`, `reaction`, `mind` or `spirit` for a stat. The five skills in order
are `blade`, `axe`, `bludgeon`, `pike`, `shooting` for fighters and `fire`, `water`,
`air`, `earth`, `astral` for mages. Experience takes a skill word or slot 1 to 5.
Omit it for the unit's own skill. Use `-check` to find commands reached from
a fill and unknown skill, stat and item names written as string literals.
An unknown effect in quotes is an error in `enchant_item` and a warning in `enchanted` or `enchant_choices`.

Check the limit, pay first, then make the change. The [school](examples/school/)
in Plagat computes its own price of 200 times 1.1 to the power of the level,
dropping the fraction at the end. The script below charges 25 gold per level reached.

```python
def lessons(v):
    return ui.window("Lessons",
                     ui.value("Gold", v.gold),
                     ui.button("one", "One lesson", on_press=buy_one),
                     ui.button("many", "As many as I can pay", on_press=buy_lessons))

ui.entry("town", "Lessons", lessons, hero="any")

def lesson_price(level):
    return 25 * (level + 1)

def buy_one(press):
    skill = press.hero.skills[0]
    if skill.level >= skill.limit:
        refuse(tr("This skill is at its limit.", "Этот навык уже на пределе."))
    pay(lesson_price(skill.level))
    modify_skill(press.hero, skill.id, 1)

def buy_lessons(press):
    skill = press.hero.skills[0]
    level = skill.level
    gold = press.view.gold
    for step in range(32):
        if level >= skill.limit:
            return
        price = lesson_price(level)
        if gold < price:
            return
        gold = pay(price)
        level = modify_skill(press.hero, skill.id, 1)
```

Each command takes effect at once. A refusal stops the handler, shows the
reason and refreshes the open page. An error closes the page and reports the
file and line, keeping earlier changes, messages and UI calls.

`press.hero` and `press.view` show the moment of the press. The next press
sees the changes. To buy every lesson the gold lasts for, `buy_lessons` uses the balance
and level returned by the commands. Two calls per lesson allow up to 32 lessons per press.

### Change something on a map

The same page with the same handler works in town and on the map, in both games, alone and in network play.
Copy [healer](examples/healer/) to `mods/healer/`. Select one hero, open Healer and press Heal.

```python
NAME = tr("Healer", "Лекарь")
PRICE = 50
HEAL = 20


def healer(v):
    return ui.window(NAME,
        ui.value(tr("Gold", "Золото"), v.gold),
        ui.value(tr("Health", "Здоровье"), v.hero.hp),
        ui.value(tr("Price", "Цена"), PRICE),
        ui.button("heal", tr("Heal", "Лечить"), on_press=heal))


def heal(p):
    wounds = p.hero.max_hp - p.hero.hp
    if wounds <= 0:
        refuse(tr("This hero is not wounded.", "Этот герой не ранен."))
    pay(PRICE)
    modify_hp(p.hero, min(HEAL, wounds))
    ui.message(tr("The wounds are dressed.", "Раны перевязаны."))


ui.entry("panel", NAME, healer, hero="any")
ui.entry("town", NAME, healer, hero="any")
```

A press that only shows something is answered at once. A press that pays, gives, teaches or writes goes to
the next step of the game. The button shows `...` until the answer comes, and no other such press
is taken meanwhile. In a paused game it waits, and a save keeps it. Check first, then `pay`, then make
the change: the game has gone on since the player looked at the page, so `p.hero` and `p.view` show the hero and
the purse at that step. What stands above a refusal or an error stays done.
A hero who died meanwhile is no longer in `p.party`, and those behind him move up. To act on a companion, give him a
button with his `id` in its name and look for that `id` in `p.party`.

| Question | Answer |
|---|---|
| Whom | Living units on the map that belong to the player who pressed, and only his gold. [`deal_damage`](#hurt-a-unit) also hurts the units of computer players he sees, [`cast_spell`](#cast-a-spell) is cast at them, and [`order_unit`](#give-a-unit-an-order) gives orders to them. An area spell harms whoever stands there |
| Which commands | All of the table above, and [`spawn_unit`](#put-a-unit-on-the-map), [`remove_unit`](#take-a-unit-off-the-map), [`deal_damage`](#hurt-a-unit), [`cast_spell`](#cast-a-spell), [`order_unit`](#give-a-unit-an-order), [`set_relation`](#players-and-diplomacy), `ui.float_text` and [`chance`](#act-by-chance) as in an event. `modify_state` and `set_state` write memory. `set_setting` obeys the rule of the settings page: only the host changes a shared setting, and `editable = false` is refused |
| Which function | One that stands in a file of the mod under its own `def` name. An order carries the name of the function to every machine |
| What travels | `p.id`, `p.index` and `p.view.local`, up to 4 KB together |
| Names | `name` and `lines` differ by language and stop such a press. Compare `word` or `id`. `-check` names the file and the line |
| `ui.message`, `ui.open`, `ui.close` | Only the player who pressed sees them. If another window is open by then, only the message is shown |
| How many | Four presses of one player in one step |

If the hero falls or the player leaves before the step, nothing changes. After a load without the mod, the page or the
function, the waiting press is dropped and the load window says so.

### Change something in an event

Every command of the table above works in every [event](#rules-in-scripts) of a mission, in facts and in
questions, in both games and in network play. Bounds and results are the same.
Only [`on_before_damage`](#change-harm-with-on_before_damagee) takes `chance`, `set_state` and `modify_state` alone.
For something that happens now and then see [`chance`](#act-by-chance).
`modify_gold` and the other changes of a unit need a living one: a fallen unit stops the handler,
so test `hp > 0` first.

```python
def on_kill(e):
    if e.party and e.target.kind == "orc" and e.attacker != None and e.attacker.hp > 0:
        modify_gold(e.attacker, 10)
        modify_hp(e.attacker, min(5, e.attacker.max_hp - e.attacker.hp))
```

| Question | Answer |
|---|---|
| Whom | Any living unit on the map that the event gives you. A fallen one stops the function |
| Whose gold does `pay` take | That of the player of `attacker` or `hero`. If no person plays that unit, that of the player of `target` or `enemy`. If no person plays either, the function stops. At the start and the win of a mission, the player whose party it is pays. For [`on_second`](#act-each-second) it is the one person who plays |
| Whose gold does `modify_gold` change | That of the player who owns the unit |
| Who has stats and skills | Heroes and all other people, hired ones too. A creature has none, hired or not, and the function stops |
| How far does a stat rise | By the room a potion of that stat still has. What the hero gained earlier in the same mission takes from it |
| What about `enchant_item` | It changes the piece the unit wears. Health and mana stay as they are, or fall to a lower maximum. The weapon a hero has worn unchanged since he was created cannot be enchanted yet and is refused |
| Can a command kill | Only [`deal_damage`](#hurt-a-unit) and the spell of [`cast_spell`](#cast-a-spell). `modify_hp` leaves at least 1 |
| Does a command start another event | Only a death does: it gives `on_kill`. `deal_damage` also asks `on_before_damage` at once, while your function waits. A spell asks it when it harms |

`e` shows the start of the function, a command returns the new value.
Windows belong to a press. `ui.message`, `ui.set`, `ui.open`, `ui.close` and the other window calls stop an event, `ui.float_text`
works, and `current_action` needs `on_experience`. `-check` names the file and the line.

A refusal stops the function without a word to the player. What was done
above it stays, and a question gets the ordinary choice of the game.
`-trace-rules` names the line and the reason: `gold`, `item`, `hp`, `mana`,
`stat`, `skill`, `enchant` or the text of `refuse`. A [new unit](#put-a-unit-on-the-map), a [removed one](#take-a-unit-off-the-map), a [hurt one](#hurt-a-unit) and a [relation](#players-and-diplomacy) add their own reasons.

The game tests the answer to a question after the commands. A spell does not
start if the function has spent its mana, a set of hands must still reach the enemy, and
a fighter must still see the fallen unit he is to strike.

### Put a unit on the map

```python
def on_kill(e):
    if e.target.kind == "orc":
        ground = cell(e.target.x + 2, e.target.y, e.target)
        if ground.passable and ground.free:
            spawn_unit(e.target.type, e.target.x + 2, e.target.y, e.target.owner, e.target.tier)
```

| Call | Answer | Where |
|---|---|---|
| `spawn_unit(name, x, y, owner=None, tier=None)` | The new unit with all the fields of `e.target` | Any event of a mission and a press on a map, in both games and in network play |
| `cell(x, y, who=None)` | A record with `passable` and `free` | Events, windows, map lines and presses. 16 steps |

`name` is a row of Units (`"Orc_Bow.3"`), a `type` with its `tier` (`"orc_bow"`, 3) or a row of
Humans for a person. Case does not matter, a creature comes before a person, and a type alone is tier 1.
A person has no `type`, so write the row. A row that makes a hero is not taken.
The unit has the numbers of its row at the difficulty of the mission.

`owner` is a player number of this map, as in `unit.owner`. Without it the unit joins the computer
player with the lowest number to whom the first human player is hostile. So at
`on_mission_started` and `on_mission_won`, where no unit is a target, leave it out to get an enemy.
A computer player's unit guards its cell and fights what it sees. A human player's
unit takes orders like a hired one and stays behind when the mission ends.
Either gives experience, gold and quest credit when it dies.
A save holds it. With your mod off the save still opens and the unit stays on the map. A creature
that your mod itself brought leaves the map then, and the window names it. It comes back, to its
owner too, when the mod is on in the same mission (Saves).

`passable` tells whether the ground takes the unit, `free` whether no unit of its layer (ground or air)
stands on the cell, steps into it or is about to. `who` is a unit or a name and gives the size and
the way of moving. Without it the question is about a walker of one cell. A large unit is asked about all of its
cells, and `x`, `y` is the upper left one. A unit asked about also takes its own cells, and a fresh body
takes the cell it lies on. The end of someone's order is free. Off the map both are `False`.
No call gives the size of the map, and a `cell` off the map costs its 16 steps too: search near a
unit, and split a long search over several events (see [Limits](#limits)).
In a window, map line or press both are `None` when the player does not see one of the cells now.
An event counts invisible units in `free`. A window, map line or press counts only those its player is shown. In a town `cell` stops the function.

A walking unit has `x`, `y` of the cell it leaves until the middle of the step, then of the cell it enters.
A body has the cell it fell on.

| `spawn_unit` refuses | Reason in `-trace-rules` |
|---|---|
| Without `owner`, no computer player of the map is hostile to the party. Name an `owner` | `owner: the map has no computer player hostile to the party; name an owner` |
| The map has no player of the number given as `owner`, or he has left | `owner` |
| All scripts together have added 16 units this tick, or 2048 living units stand on the map | `limit` |
| The unit would not stand on exactly that cell, by the answers of `cell` | `cell` |
| There is no map, as in a town | `map` |

A refusal changes nothing and stops the function. An unknown name or a tier the
row lacks is an error, and `-check` finds it when the name is written in quotes.
A call in a drawing function is an error too. A button on a map calls the unit at the next step, the same one on every machine. If the cell was taken
meanwhile, the player reads the refusal. A button in a town puts no unit on a map, and `-check` warns of one that tries.

The new unit belongs to no group of the mission's script and has no map number. It counts where the script counts
all living units of a player, or looks for the player's unit nearest to a cell. So a mission won by killing every enemy waits for it too.

Copy [avenger](examples/avenger/) to `mods/avenger/`. Another orc of the same kind and
tier comes for the killer of an orc, to the first free cell round them. A new one is
avenged as well, so a setting limits their number in a mission, and [mod memory](#mod-memory) counts them.

### Take a unit off the map

```python
def on_second(e):
    if e.time == 60:
        for u in get_units():
            if u.type == "ghost":
                remove_unit(u)
```

`remove_unit(unit)` takes a living unit off the map at once, without a death, and returns `None`. It runs in any event of a mission and
in a press on a map, in both games and in network play. A press takes away only units of the player who pressed.

There is no body, no sack, no experience and no gold, nobody is credited with a kill, and `on_kill` is not told. What the unit wore
and carried goes with it, a thing the mission asks for too. Take such a thing out first with `take_item`.
Its cell is free at once, so `spawn_unit` can put another there in the same function. A blow or an arrow on its way to the unit does nothing.
What the unit itself has shot or cast before flies on.

| `remove_unit` refuses | Reason in `-trace-rules` |
|---|---|
| The unit is not on the map: it has fallen, has been removed, or sits in a shop, an inn or a building. Also a unit of another player in a press | `unit` |
| The unit is a permanent hero, whoever commands him now | `hero` |
| The mission names him: a check of its script asks about him, or a task of an inn does | `mission` |
| There is no map, as in a town | `map` |

A refusal changes nothing and stops the function. After a press the player reads why.

| What the game makes of it | Answer |
|---|---|
| A hired man | He counts as fallen when the mission ends, in both games |
| A mission won by killing everyone | It can be won by removing the last enemy |
| A task of an inn to kill a band | It counts deaths, so a removed unit does not help it |
| A creature a mage has summoned | It no longer counts among his creatures, and he can summon another |
| An enemy of an Outpost | The Outpost sends a new one, as after a death |
| A save | It does not hold the unit. Its number is no longer in use |

Copy [familiar](examples/familiar/) to `mods/familiar/`. A squirrel comes to the hero in the first second of a mission and is gone
after thirty. The mod keeps its `id` in [memory](#mod-memory) of scope `mission`, so a LOAD loses nothing and the next mission starts afresh.
In the second game a new unit can get the number of a fallen one, so compare `type` as well as `id` before you remove a unit you remember.

### Hurt a unit

```python
def on_attack_finished(e):
    if e.hit and e.target != None and e.target.hp > 0:
        deal_damage(e.target, 5, source=e.attacker, kind="fire")
```

`deal_damage(unit, amount, source=None, kind=None)` takes health from a living unit, who may die of it, and returns the health taken.
It runs in any event of a mission except `on_before_damage`, and in a press on a map, in both games and in network play.
Everyone sees and hears the harm as that of a spell.
The units of the event keep showing the health they had when the function began. What was taken is in the answer of the call.

| Argument | Meaning |
|---|---|
| `unit` | Who is hurt |
| `amount` | 1 to 32767. Armour stops none of it |
| `source` | The unit whose harm it is. A death is his kill. Without it a death is the kill of who struck the unit last, and nobody's if none did |
| `kind` | The skill whose protection takes its percent off: `"fire"`, `"water"`, `"air"`, `"earth"` or `"astral"`, and for weapons `"blade"`, `"axe"`, `"bludgeon"`, `"pike"` or `"shooting"`. Without it nothing protects |

A unit without health stands until his own next turn to act, within a tick, and falls then. Until then he is no living unit: `get_units` leaves him out
and a second `deal_damage` is refused. His death is like any other, with a body, loot, gold, the count of kills, the tasks and `on_kill`.

| `deal_damage` refuses | Reason in `-trace-rules` |
|---|---|
| The unit is not on the map: it has fallen, has no health left, has been removed, or sits in a shop, an inn or a building | `unit` |
| In a press: a unit of another person, one of a computer player that is not seen now, or a `source` that is not a living unit of who pressed | `unit` |
| There is no map, as in a town | `map` |

A refusal changes nothing and stops the function. Two blows in one function need a look at the first answer: ask `get_units` again or hurt once.

| Question | Answer |
|---|---|
| Who is told | `on_kill` at a death, in the next turns of the game. `on_damage` and `on_spell_hit` are not told. `on_before_damage` is asked first, with `cause` `"script"`, and may change the harm. Then the answer of `deal_damage` is what was truly taken |
| Can it run forever | No. A function that hurts from `on_kill` is called once for each death, each after the one before it has ended, within the [calls of a tick](#rules-in-scripts) |
| Experience | A fighter who is the `source` gets that of a kill. A mage gets none, as his kill names no spell. The wound itself gives none to either. Pay with `give_experience` if you want more |
| Who cannot die | A unit the map has made undying loses health and stays |
| The last hero | He can die of it, and the mission is lost as after any death |
| The `source` has fallen or was removed | One whose body still lies there keeps the kill. One who is gone from the map has none, and nobody has it |
| Does the unit strike back | The harm itself changes no relation and gives no order |
| A save | A save between the harm and the fall holds both: the unit falls after the LOAD |
| How many | One of the 64 commands of a call |

### Cast a spell

```python
def on_kill(e):
    if e.target.kind == "orc":
        place = (e.target.x, e.target.y)
        cast_spell(place, "Fire_Ball", place)
```

`cast_spell(source, spell, target, power=None)` casts a spell of the running game without mana, book, distance or a turn.
It runs in any event of a mission except `on_before_damage`, and in a press on a map, in both games and in network play. It returns nothing.

| Argument | Meaning |
|---|---|
| `source` | A unit or a cell `(x, y)` the spell flies from. A unit is the caster: a death by the spell is his kill. He needs no book, does not turn and goes on with what he does. From a cell nobody casts it |
| `spell` | The word of the spell as events give it in `e.spell`, such as `"Fire_Ball"`. `"Teleport"`, `"Control_Spirit"`, `"Summon"` and `"Fire_Sacrifice"` are errors: they do nothing without a mage at his book or spend him |
| `target` | A unit or a cell. An area spell at a unit lands on his cell. A spell for a unit, such as `"Heal"` or `"Fire_Arrow"`, needs a unit |
| `power` | The skill it is cast with, 1 to 255. Without it 99, whoever the source is |

Called in `on_second` or `on_mission_started` the spell lands in the same tick, from everywhere else in the next. Spells of one tick land in the order of the calls.

| `cast_spell` refuses | Reason in `-trace-rules` |
|---|---|
| The unit in `source` has fallen or is not on the map. In a press: he is not a living unit of who pressed | `unit` |
| The spell needs a unit and got a cell, or it does nothing to this unit, as one who has left the map | `target` |
| In a press: the target is a unit of another person, or one of a computer player that is not seen now | `target` |
| The cell is off the map. In a press: it is not seen now | `cell` |
| All scripts together have cast 16 spells this tick, or 256 spells of scripts wait, fly or stand as an area | `limit` |
| There is no map, as in a town | `map` |

A refusal changes nothing and stops the function.

| Question | Answer |
|---|---|
| Who is told | `on_kill` at a death. `on_damage` and `on_spell_hit` are not told of it, and nobody is asked with `on_cast`. `on_before_damage` is asked about each harm with `cause` `"script"`, and `spell` names the spell. This holds to the end of a wall, a cloud or a poison the spell leaves. A poison somebody lays anew is told of by who laid it last |
| Can it run forever | No. Who casts from `on_kill` casts once for each death |
| Experience | That of a kill goes to the source as for any spell. The harm itself and a healing give none |
| The source falls or leaves before it lands | From one whose body still lies there it flies, and the kill is his. If he has left the map it flies from his last cell and is nobody's |
| The target leaves before it lands | The spell is lost. One who walks away is followed |
| One unit as both | It works: a mage can heal or burn himself |
| A healing at an enemy | It does nothing, as from a book. From a cell it heals anybody |
| `"Prismatic_Spray"` | With a unit as its source it strikes those round the target too, from a cell the target alone |
| Does the unit strike back | One hit by a spell of a unit takes him for an enemy, as after any spell of his. A spell of nobody changes no relation |
| How it looks | The flight, the picture and the sound of the spell. The source makes no movement |
| A spell this game does not have | `-check` warns, and the call is an error that names the spell. A spell a mod brings into the game works |
| A save | A spell that waits, flies, burns or poisons is saved and goes on after the LOAD, its source too |
| How many | Each is one of the 64 commands of a call |

Copy [burster](examples/burster/) to `mods/burster/`. An orc that dies leaves a Fire Ball on its cell. One orc may set off the next: each dies once, so the chain ends.

```python
KIND = "orc"


def on_kill(e):
    if e.target.kind == KIND:
        place = (e.target.x, e.target.y)
        cast_spell(place, "Fire_Ball", place)
```

### Give a unit an order

```python
def on_kill(e):
    if e.target.kind == "orc" and e.attacker:
        for u in get_units(near=e.target, reach=3):
            if u.kind == "orc" and u.owner == e.target.owner:
                order_unit(u, "attack", e.attacker)
```

`order_unit(unit, order, target)` gives a map order to one unit of a computer player.
It runs in any event of a mission except `on_before_damage`, and in a press on a map,
in both games and in network play. It returns nothing.
Give an order when something changes, not every second: the same order called again starts its work anew.

| Order | Target | What it does |
|---|---|---|
| `none` | None | Stops the unit and clears its order |
| `guard` | None | Guards the cell it stands on. It notices an enemy as far as its sight reaches, at least 8 cells, or the guard range of the install when that is higher |
| `stand` | None | Stands ground on its cell |
| `roam` | None | Roams around its cell |
| `move` | A unit or a cell | Walks to the cell. A unit means the cell it stands on at the call |
| `attack_move` | A unit or a cell | Walks to the cell and fights what it meets. A unit means the cell it stands on at the call |
| `patrol` | A unit or a cell | Patrols around the cell. A unit means the cell it stands on at the call |
| `attack` | A unit | Attacks that unit |
| `defend` | A unit | Stays within 3 cells of that unit and fights what comes near it |
| `follow` | A unit | Follows that unit, staying within 3 cells of it |

`order` must be one of these words. A wrong word, a missing target or a target the order
does not take stops the function with an error.

The order waits until the end of the tick, after the units have acted. Orders of one
tick run in the order of the calls, and hold from the end of the tick. A refusal changes
nothing and stops the function.

The unit gets a Group of its own, so the map's later orders to his old Group miss him.
If a check of the mission's script names his Group, the call is refused with `mission`.

| `order_unit` refuses | Reason in `-trace-rules` |
|---|---|
| The unit is not on the map: it has fallen, has been removed or is off the map. In a press: one the player does not see | `unit` |
| The unit belongs to a person, hired or summoned | `owner` |
| A check of the mission names the unit's Group | `mission` |
| The target is not on the map, is the unit itself, or in a press is not seen now | `target` |
| The cell is off the map, or in a press is not seen now | `cell` |
| There is no map, as in a town | `map` |

| Question | Answer |
|---|---|
| Who takes orders | Units of computer players only. A unit of a person is refused with `owner`, a hired or summoned one too |
| When does it act | At the end of the tick, after the units have acted. The order holds from then |
| Why not each second | The same order called again starts its work anew. Give it when something changes |
| A target that falls or leaves | The order is dropped at the end of the tick when the unit or its target has fallen, left the map or, for the unit, gone to a person |
| A save | It keeps the orders the units have. After a LOAD a unit goes on with his |
| How many | Each is one of the 64 commands of a call |

Copy [watch](examples/watch/) to `mods/watch/`. Two orcs of a computer side stand beside its first unit, patrol a cell six cells away, and attack a person's unit that comes within five cells.

### Find the units near a place

```python
def on_second(e):
    for hero in e.party:
        for u in get_units(near=hero, reach=3):
            if get_relation(u.owner, hero.owner) == "hostile":
                ui.float_text(hero, "!")
                break
```

`get_units(near=None, reach=None, owner=None)` gives the living units on the map as they are now, without bodies and buildings.
Each has all the fields of `e.target`. The call changes nothing.

| Argument | Meaning |
|---|---|
| `near` | A unit, which is not in the list itself, or a cell `(x, y)`. The nearest unit comes first, and of two equally near the one with the lower `id`. Without it the list goes by `id` |
| `reach` | 1 to 255 cells from `near`, counted edge to edge as for a weapon: a neighbour is at 1. Only together with `near` |
| `owner` | A player number, as in `unit.owner`. A number no player has is an error |

The list holds up to 64 units, the nearest ones. It costs 64 steps and one more for each unit in it.
A full list takes 5 KiB of the 256 KiB of temporary data of a call, so one function can make about 50 of them.
Ask once and keep the list, not once for each unit of a list.
An event sees every unit. A window, a map line and a press see only those the player is shown.
A cell off the map has nobody near it. A unit that `spawn_unit` has made in the same function is in the list.
In a town there is no map: a press stops with "This action is only available on a map", and in a window the call is an error.

Mistakes to avoid: `get_units()[0]` when nobody is there, and taking every unit near for an enemy. The party and its
friends are in the list too, so ask `get_relation`.

### Players and diplomacy

```python
def on_mission_started(e):
    ours = e.party[0].owner
    for p in get_players():
        if not p.human and get_relation(p.id, ours) == "neutral":
            set_relation(p.id, ours, "hostile")
```

| Call | Answer | Where |
|---|---|---|
| `get_players()` | The players the map has, by number | Events, windows, map lines and presses. 16 steps and one more for each player |
| `get_relation(a, b)` | How player `a` treats player `b`: `"hostile"`, `"neutral"` or `"ally"` | The same. 16 steps |
| `set_relation(a, b, relation)` | `None` | Any event of a mission and a press on a map, in both games and in network play |

`id` is the number a unit has as `owner`. `human` tells a person from a computer, and `playing` is `False` for a person
who has left the game. Both are `True` or `False` everywhere. `units` counts the living units on the map now.
In a window, map line or press it is `None` for every player but the one who looks.
`name` is the name the game shows. Only windows and presses read it. A press that [acts on a map](#change-something-on-a-map) uses `id`.

A relation has a direction: `a` may be hostile to `b` while `b` is neutral to `a`. Call `set_relation` twice to change both.
A player is his own ally. A number no player has is an error. In a town `get_players` and `get_relation` stop the function.

A change interrupts nothing: a unit that already attacks goes on, and the new relation counts at its next choice.
A blow makes both sides hostile where they were neutral, but an ally stays an ally. So a truce in the middle of a fight needs `"ally"`.
The map's own script reads and writes the same relations, and the later write stands.
Many maps decide the mission by a relation. In mission 10 of the second game a neutral side made an ally
loses the mission at once. Change only a side whose part in the mission you know.
A map that waits for the death of a side can still be won: an attack order strikes an ally too. A blow he survives
gives no experience, his death gives the usual reward.
The relation goes into saves. With your mod off the save still opens and the relation stays as it was.

| `set_relation` refuses | Reason in `-trace-rules` |
|---|---|
| The map has no such player, the player has left, or `a` and `b` are the same | `owner` |
| `a` is a person in a network game, who settles his relations himself, or the session allows no change | `diplomacy` |
| There is no map, as in a town | `map` |

A refusal changes nothing and stops the function. The same relation again is no refusal. An unknown word is an
error, and `-check` finds it when it is written in quotes. A call in a drawing function is an error too.
A button in a town changes no relation, and `-check` warns of one that tries.

Copy [truce](examples/truce/) to `mods/truce/`. When a hero kills one of a hostile computer side and
only a few of it are left, the side and the hero's player become allies. A setting gives the number. It does nothing in a network game.

### Act by chance

`chance(percent)` answers `True` in `percent` of 100 calls and `False` in the others.
At 0 it is always `False`, at 100 always `True`.

Copy [luck](examples/luck/) to `mods/luck/` or create these three files. A kill by
one of the party now and then brings gold. The starter sets how often and how much.

`mods/luck/mod.toml`

```toml
id = "luck"
title = "Luck"
version = "1.0"
api = 2
```

`mods/luck/settings.toml`

```toml
[luck]
type = "int"
label = { en = "Chance of gold for a kill (%)", ru = "Шанс получить золото за убийство (%)" }
min = 0
max = 100
default = 10

[gold]
type = "int"
label = { en = "How much gold", ru = "Сколько золота" }
min = 1
max = 10000
default = 50
```

`mods/luck/main.star`

```python
def on_kill(e):
    if e.party and chance(e.settings.luck):
        modify_gold(e.attacker, e.settings.gold)
        ui.float_text(e.attacker, "+", e.settings.gold, color=0xffd040)
```

| Question | Answer |
|---|---|
| What does it take | A whole number from 0 to 100. Anything else is an error of the script |
| Where does it work | In every event of a mission, in facts and in questions, in `on_between_missions`, and in a press in a town or in a window of the map. A press on a map [goes on as an order](#change-something-on-a-map), and the number is drawn at its step |
| Where does it not | Loading, a drawing function and a map line: an error, and `-check` names the file and the line. A page of a shop or an inn on a map, of the main menu or of Game Options: the handler stops, the player reads why, and `-check` warns |
| Does it change the game's own luck | No. Its numbers are apart. If your mod does nothing with the answer, the fight goes as it does without the mod |
| Network play and LOAD | Every machine gets the same answers. After a LOAD of one save the answers are the same as long as the fight goes the same way, and in a town and between missions too. With the original generator of random numbers a LOAD in a town may change them |
| Two calls | Each call is a new number. To use one answer twice, keep it in a name |

`on_cast`, `on_walk_cast`, `on_clear_path` and `on_weapon` are asked again and again, and
a chance in them is rolled each time. At 10 percent such a question soon gets its `True`.

### Count monsters

Copy [count](examples/count/) to `mods/count/`. These three files are the
whole mod. Start a mission, bind the button in Keys, kill a monster
and compare the window and the line. The check box turns the line off.

`mod.toml`

```toml
id = "count"
title = "Hunt"
version = "1.0"
api = 2
```

`settings.toml`

```toml
[show]
scope = "mod"
type = "bool"
label = { en = "Enable map line", ru = "Разрешить строку на карте" }
default = true
```

`main.star`

```python
title = tr("Monsters killed", "Убито монстров")

def tally(v):
    return ui.window(title, ui.value(title, v.kills), ui.check("show"))

def line(v):
    if v.settings.show:
        return ui.value(title, v.kills)

ui.entry("panel", title, tally, key=True)
ui.hud(line)
```

### Show a hero

Copy [card](examples/card/) to `mods/card/`. It shows the portrait, the
worn things, the pack and the book of one hero, with two live settings
of his: whether the pack shows, and the health below which a map line
warns. Start a mission, select a hero and press the button by the
command panel.

`mod.toml`

```toml
id = "card"
title = "Hero card"
version = "1.0"
api = 2
```

`settings.toml`

```toml
[pack]
scope = "hero"
type = "choice"
choices = ["show", "hide"]
label = { en = "Pack", ru = "Сумка" }
default = "show"

[low]
scope = "hero"
type = "int"
label = { en = "Warn below health (%)", ru = "Предупредить при здоровье ниже (%)" }
min = 0
max = 100
default = 35
```

`main.star`

```python
title = tr("Hero card", "Карточка героя")

def card(v):
    worn = [ui.item(i) for i in v.items if i.worn]
    pack = [ui.item(i) for i in v.items if not i.worn]
    book = [ui.spell(s) for s in v.book]
    shown = pack and v.settings.pack == "show"
    return ui.window(title,
        ui.row(ui.hero(v.hero),
               ui.row(ui.number("low"),
                      ui.row(worn),
                      ui.row(book),
                      ui.radio("pack", [tr("Show", "Показывать"), tr("Hide", "Скрыть")]),
                      ui.row(pack) if shown else None)))

def warning(v):
    h = v.hero
    if h and h.hp * 100 < h.max_hp * v.settings.low:
        return ui.value(tr("Low health", "Мало здоровья"), h.hp)

ui.entry("panel", title, card, hero="any", key=True)
ui.hud(warning)
```

## Mod memory

`state.toml` describes the names, bounds and defaults. The save holds the values
in the `.savx`, beside live settings in a separate record. The game never edits
`state.toml` or writes a file beside the save. Only differences from defaults take space.

Put the file beside `mod.toml` with `api = 2` in the manifest.

```toml
[orcs]
scope = "mission"
type = "int"
min = 0
max = 5
default = 0
```

Give each of up to 64 names a scope. Use the same keys, types, defaults and bounds
as [settings](#settings-and-scripts). Omit `label` and `editable`. A name can also
be a setting of this mod. Keep it out of `data/globals.toml`: a [global](#global-variables) is read through `state` too.

| When | `mission` | `campaign` | `hero` |
|---|---|---|---|
| Start | Default on each map, including a guest mission | Default in a new campaign | Default for each permanent hero |
| Save and load | Current value | Current value | Current value |
| Victory | Discarded | Carried forward | Carried with the hero |
| Loss, quit or retry | Default | Value at entry | Value at entry |
| Death or departure | Kept | Kept | Death clears it when the body goes. An absent companion keeps it until return |
| Town after a mod update | Default, read only | Keep what still fits, find choices by key | Same |
| Open mission after a mod update | Keep values that still fit and match choices by key. LOAD lists each key whose value was lost | Same | Same |
| Network map | Shared | Shared for this map only | Per hero for this map, kept on return after death |
| Joining | Current value | Current value | Defaults for the new hero |

Read this mod's shared values as `e.state.orcs`, `v.state.orcs` or `p.state.orcs`.
With no shared names, `state` is `None`. Read a human player's permanent hero
or companion through `u.state`, even while the body remains. Other units and
heroes without declared names give `None`. A memory bool reads as `True` or
`False`, a bool setting as 1 or 0. A choice reads as its key.
`e.time`, `v.time` and `p.time` count whole mission seconds (16 ticks each), zero in town.

| Call in an event or a press in town or on a map page | Result |
|---|---|
| `modify_state(name, amount, hero=None)` | Add a signed 64-bit integer to integer memory. Return the new value |
| `set_state(name, value, hero=None)` | Set a number, boolean or choice key. Return `None` |
| `set_setting(name, value, hero=None)` | Set a live setting, even with `editable = false`. On a map page the rule of the settings page holds. Return `None` |

Pass `hero=u` for hero names. Omit it for all others. Reads show the start of the function.
Writes stand immediately, even after a later error or rejected answer. The next
handler sees them in the same tick. A press on a page in a shop
on a running map cannot write. Drawing and loading cannot write.

A refusal leaves that value alone and stops the function. In events it is silent.
`-trace-rules` names the mod, file, line and reason (`state` or `setting`).
A press shows a message. Use `-check` for undeclared names, wrong hero
arguments, impossible values, mission writes confined to town and calls from drawing helpers.

[Orc hunt](examples/orc-hunt/) counts kills with `modify_state("orcs", 1)`.
The fifth pays 500 gold on the spot with `modify_gold(e.attacker, 500)`, and
the line then shows the hunts won in this campaign. Gold comes before the
count, so after a refusal the next orc pays.
Use a setting for a player option. Use memory for a count or a reward the game owes.

A unit can be remembered by its `id`. 0 is the `id` of a real unit, so let "nobody" be -1: `min = -1` and `default = -1`.
A LOAD keeps the `id` of every unit. It is not kept for a creature of your mod that left the map while the mod was off
and came back with it, and it means nothing in the next mission.

## Settings that change in play

For new mods use [Mod memory](#mod-memory) for private values.
Use `set_setting` for an immediate write. Combining it with `change` on
the same setting in one call is a script error.

```python
def on_training(e):
    if e.miss:
        return change("miss_share", min(e.settings.miss_share + 1, 100), e.settings.miss_share)
```

Each miss pays the hero's own percentage and raises it by one. The setting
stands in `settings.toml`, and the manifest needs `api = 2`.

```toml
[miss_share]
scope = "hero"
type = "int"
label = { en = "Credit for a miss (%)", ru = "Опыт за промах (%)" }
min = 0
max = 100
default = 25
```

| Write | Meaning |
|---|---|
| `scope = "mod"` | One value for the whole game |
| `scope = "hero"` | One value for each permanent hero of a party |
| no `scope` | A starter value, fixed at launch |
| `editable = false` | Only scripts change it. The page shows it, Defaults leaves it. Needs a `scope` |
| `e.settings.name` | Read it. In a rule a hero's setting is that of the hero in the event |
| `change("name", value, answer)` | As the whole return value, write one setting and give `answer`. Use `None` as the answer for ordinary play |

A live value starts at its `default`. Types, bounds and labels work as in
[Settings and scripts](#settings-and-scripts), with up to 32 settings of
both kinds together. Check and launch refuse a wrong declaration and name
the file and the line. The starter does not list live settings, and
`-mod-setting` and `@name` in data files take starter values only.

During a mission the player finds shared settings in the game options
under Mods, and a hero's settings under the button beside the card of
the selected hero. With pages of mods at the same place both buttons open a
list, where this page is called Mod settings. Whole numbers are sliders, `bool` is a check box and
`choice` a list. Give a choice key its own caption with a text of the same
key in `text/<lang>/strings.toml`. Defaults returns every setting the
player may change to its `default`. A player edit waits for the next step of the
game, marked with `...`, and rules read it from their next event on.

`change` writes a setting of its own mod only, to the hero of the event
where the setting has one. The write takes effect at that event, so the next
event already reads it. A wrong name, a value out of bounds or a bad answer
drops both the write and the answer.

In `on_cast` and `on_walk_cast`, `change` takes effect when the mage starts the chosen spell or
when the rule passes with `None`. A refused choice or a spell that cannot start
drops the write from `change`. An earlier `set_setting` on another key stands.

| Where | What happens to the values |
|---|---|
| Save and load | Kept, with changes that still wait. Such a save is a `.savx` |
| Victory in the campaign | Carried to the next mission |
| A new version of the mod | Town and mission saves keep them. A choice is found by its key. A setting whose choice is gone, whose type changed or whose value is out of bounds starts at its `default` |
| Restarting a mission | Back to the values at its start |
| Network game | The same for all, for one map. A player changes his own heroes, the host the shared settings. Whoever joins gets the current values |

## Screens

`data/screens.toml` adds pages and menu entries. A `[[screen]]` table is a page
of text the game draws; a mod ships no screen code.

| key | value |
|---|---|
| `key` | required; 1 to 32 of a-z, 0-9 and `_`, starting with a letter |
| `kind` | required; `info` (paragraphs), `list` (lines) or `table` (label and value) |
| `title` | required; a text key; its text holds 1 to 40 characters |
| `menu` | required; a text key, the menu entry; 1 to 28 characters |
| `place` | required; `main`, `game` or `both`: the main menu, the game menu or both |
| `text` | for `info`: an array of text keys, one paragraph each |
| `items` | for `list`: an array of text keys, one line each |
| `rows` | for `table`: an array of `["label key", "value key"]` pairs |

A screen holds at most 60 entries; a paragraph or line holds 1 to 1200
characters and a label or value 1 to 40. Pages use the game's settings window and show the mod ID.
When the entries no longer fit beside the main menu or below the game menu,
Mods opens a scrolling list in load order. Select a page with the arrows and
Enter or click its row. Escape returns to the list. Mission actions keep
their own entries.

```toml
[[screen]]
key   = "about"
kind  = "info"
title = "about.title"
menu  = "about.menu"
place = "both"
text  = ["about.p1", "about.p2"]
```

An `[[action]]` table adds an entry to the game menu over a mission, with no
page: `key`, `action` (`abandon` or `restart`), `menu` (a text key, 1 to 40
characters) and optionally `confirm` (a text key of the confirming row, shown
for `restart` only; `abandon` acts at once). It takes no `place`, and each
action is added by one mod only.

## Mission abandon

Both base games offer Abandon mission over an undecided mission entered from
a town. Choosing it returns the party, money and items held at entry; it records
no victory or payment, and the mission stays offered. The row is not in the first list of the
game menu but on the page that ends the mission (`End Quest` in the second game). The first game's loaded
mission uses its current party as DIV-1907 states. A loaded second-game mission
has no retained entry town and shows no abandon entry.

`game.rules.abandon` is an integer rule, default `1` (on), with values `0` and
`1`. A mod that does not set it keeps the default. To remove the base action:

```python
def init(game, settings):
    game.rules.abandon = 0
```

A mod's `[[action]]` with `action = "abandon"` replaces the base action with its
own label on the end page. It acts immediately, with no confirmation. The switch
controls the base action, so an explicit mod action remains available even with
the switch off. Base actions take no mod menu slot. The `mission-abandon`
example remains the first-game fixture for this replacement.

## Install files

A mod replaces an install's picture, sound or text by carrying a file at the
same install path under its `files` folder. No script line is needed: the
game reads the mod's file wherever it reads the install's.

```
my-mod/
  mod.toml
  files/
    common/graphics/interface/town/townmain.bmp   every install
    common/main/graphics/famehall/hall.png         every install
    common/sfx/<path of a sound>.wav               every install
    en/main/text/sites.txt                         English installs
    ru/main/text/sites.txt                         Russian installs
```

The install path is the archive name and the path inside it, as the
install's resource files hold it: `main/`, `graphics/`, `scenario/`,
`world/`, `movies/` or `sfx/`, then the path. Case does not matter.

The second game's map text, `main/text/globalmap.txt`, is merged by section: a
`#title<n>` or `#briefing<n>` the mod's file holds replaces the install's, a
new one is added, and every other card of the install stays as it is. Write
only the sections the mod changes. When two mods carry the file, the later one's
sections go over the earlier's; the others stay. The game finds a section by the first key that
begins with the asked one. A new section it could not find so, such as
`#title3` beside the install's `#title30`, refuses launch with its name; use
the mission row's `title` and `briefing` there.

A file can replace a file the install holds. Added missions can also supply
their numbered pages in `main/text/battle/m<M>/` and `main/text/mission<M>.txt`.
Tavern dialogue uses `main/text/inn/npc/npc<NN>m<M>.txt`, with at least two
digits for the NPC and the mission number, or the chapter for a talk with no
mission. Shop and school dialogue use `main/text/shop/npc31m<M>.txt` and
`main/text/training/npc34m<M>.txt`. The terrain strips of an added group
can also use new paths (see "New terrain tiles").

Language folders are `common`, `en` and `ru`. On an install the game reads
the folder of the install's language (`en` on `rom1-en` and `rom2-en`, `ru`
on `rom1-ru` and `rom2-ru`) and `common`; for one path the language folder's
file wins over `common`'s. The other language's folder is held to the folder
rules below and not read; only the files the install reads are
checked against the install. Names that start with a dot are skipped in this folder, and no
mod reader takes a path with such a component (see "Packed mods").

| kind | extension | rule |
|---|---|---|
| picture | `.bmp`, `.png` | same pixel dimensions as the installed BMP. A BMP must also match its depth (8 or 24 bits) |
| indexed sheet | `.256` | Keep the frame count, each frame's size and the presence or absence of a built-in palette. |
| sheet with coverage | `.16a` | Keep the leading palette, frame count and each frame's size. Used for effects, cursors and some fonts. |
| font sheet | `.16` | Keep the glyph count and each glyph's size. The game still uses the separate file of character widths. |
| colour table | `.pal` | Match the installed length in bytes and the table format at this path. |
| sound | `.wav` | Mono or stereo 8-bit or 16-bit PCM, or 4-bit Microsoft ADPCM. Conversion to 22,050 Hz stereo 16-bit PCM must produce at least one complete frame and at most 256 MiB. |
| text | `.txt` | UTF-8; the game writes it into the install's bytes, so one file reads right on English and Russian. A character the install's alphabet has no byte for is refused |
| registry | `map.reg`, `scenario.reg`, `globalmap.reg`, `npc.reg` | the registry format; `map.reg` only at `world/data/map.reg` (see "Route values"), the other three at `scenario/` (see "Campaign registries") |

Use the installed BMP's name with a `.png` extension. The [picture example](examples/picture)
replaces `main/graphics/famehall/hall.bmp` with a 640 by 480 pixel PNG. Gold stars
frame pale parchment. The game draws names and scores in dark colours, so the
example keeps the centre light. Redraw any words and buttons painted into the
game's picture.
The example shows the OK button as a red wax seal. The game converts the PNG
in memory. It serves a replacement BMP byte for byte.

Keep just one of `x.png` and `x.bmp` in each language folder. Both stand for
`x.bmp`, so an English PNG wins over a common BMP. The same address decides
which mod wins. In the editor's **Files** page, find the BMP path and choose
either format. Confirming a change of format removes the other file in that
language folder. One Undo restores the previous file.

- For a 24-bit BMP the game draws the PNG over black. Fully transparent
  pixels become black. They remain clear wherever the game skips black.
- For a terrain tile strip (`graphics/terrain/tile<G>-<VV>.bmp`), use opaque
  pixels and at most 256 colours. An indexed PNG keeps its table and indices.
- For every other 8-bit BMP, including hit masks, the path map and
  `graphics/terrain/dirt.bmp`, each pixel must be opaque and match a colour
  in the installed BMP exactly. Reordering the PNG palette is safe. Turn off
  smoothing to avoid new edge colours. If a colour occurs several times in
  the BMP table, the game picks the index used in the installed picture.
  If it uses none, the first entry wins. If it uses several, the game refuses
  the ambiguous pixel. Pixel errors give the coordinates and colour.

For a sheet or palette, use the same path and extension on **Files** or under
`files/common/`. The game reads native replacements
byte for byte. It skips extra bytes between the last frame and the trailer.
Frame numbers start at zero. An empty installed sheet has no picture to replace.

A recoloured body can stay in its native `.256` form. Keep the colour indices
used by the tables beside the sheet. To change the colours of one tier, replace
its `.pal` at its own path. Tier palettes carry a BMP colour table.
Under `graphics/units/`, the `human.pal` files in `humans`, `heroes` and
`heroes_l` each hold 16 owner tables. The game reads player colours only
from `graphics/units/humans/human.pal`.

The game draws the edge sheet `xb.256` with the palette of its base sheet
`x.256`. When changing that palette, replace both sheets together so the
same indices refer to the same colours in both.

**PNG frame folders**

A folder named after a sheet replaces it as one picture. Copy [sheet](examples/sheet/)
to `mods/sheet/` and enable it to see turquoise ground sacks in either game.
Each of the two folders holds six 32 × 32 drawings, from `frame_000.png` to
`frame_005.png`. The sack grows at values 10, 100, 1,000, 10,000 and 100,000.

To edit a sheet, export it into an empty folder outside the install. For example,
these commands use the paths inside `graphics.res`. The tools are [not in the download](#the-sheet-tools).

```
sprtool png graphics.res backpack/sprites.256 sprites.256
sprtool png graphics.res backpack/spritesb.256 spritesb.256
```

Edit the drawings and put both folders under `files/common/graphics/backpack/`.
For a coverage sheet use `sprtool png16a <archive> <path> <dir>` and put the
folder at the corresponding `.16a` path. Keep each frame's size and the exact
names `frame_000.png`, `frame_001.png` and so on. Include every frame once.
Leave out other files and subfolders. If export skips an empty frame, use the
native sheet. **Files** shows the folder. It imports single files only.
Move the folder out before importing a native sheet at that path in the same
language. Packing a mod includes the drawings. Pictures alone leave saves
independent of the mod.

These rules are for a mod of the ordinary size. A mod with `picture-density` 2 or 4
takes any number of colours (see "Sharper pictures of the map").

- Use 8-bit RGB channels and up to 256 distinct painted colours. Clear pixels
  use no colour. For `.256`, alpha must be 0 or 255.
- For `.16a`, alpha 0 stays clear. Positive alpha rounds to the nearest
  coverage from 1/16 through 16/16. One RGB colour can use all 16 levels.
- When the installed `x.256` and `xb.256` have equal frame counts, supply
  both as folders in the same mod. Together they have room for 256 colours.
  The exporter reports when it uses the base palette for the edge sheet.
- Keep `.16` fonts native for their glyph values and separate widths. Keep
  `.256` sheets under `graphics/units/` and `graphics/projectiles/` native
  for recolouring and external tables. Sheets without a built-in palette
  also need their original indices.
- In a mod with `picture-density` 2 or 4 a folder may bring a building sheet.
  Each frame is then 2 or 4 times as wide and as high.

#### The sheet tools

`sprtool` and `png2spr256` do not come with the game. Build them with Go from a copy of the
source: `go build -o tools/ ./cmd/sprtool ./cmd/png2spr256`.

**Native sheets**

`sprtool png <archive> <path> <dir>` reads a `.256` entry in a resource archive
and writes one PNG per frame. Without a built-in palette it shows indices in
greyscale. `png2spr256 -o out.256 frame0.png frame1.png` writes a sheet with a
built-in palette in the order of the arguments. Use it for sheets with their
own palette. Its optional `-palette` accepts a PNG or JASC-PAL text. A game's
binary `.pal` cannot be used as that text file.

Each file is at most 16 MiB. `againrom -check` and the launch refuse, naming
the mod and the file: a file outside a language folder, a folder that is not
a language, a file directly under a language folder, another extension, a
path the install does not hold, a BMP of another depth, a picture of another size, a sound
the game cannot decode, a text that is not UTF-8 or holds a character the
install cannot write. On success `-check` prints
`againrom: install files=<count> state-free=<mods> (<the rule>)`.

Two mods may serve one path only when one loads after the other (`requires`
or `load-after`). The later mod's file is read and the check prints
`againrom: override: install file <path>: mod "b" (<file>) overrides mod "a"
(<file>)`. Without an order the launch is refused naming both mods.

A mod that sets no rule, holds no state data file and serves no text file
(`.txt`) or registry changes no game state: it is listed after `state-free=`.
A text feeds the definitions the game builds its state from (the body list,
item names, class and spell tables), so a mod that serves any text is marked
even when that text changes nothing; a registry is marked the same way. A picture or a sound is only drawn and
played. A state-free mod is not written into a save's mod mark, so a save
made with a mod of pictures and sounds loads without it. A mod that changes
game state is marked.

A town or mission save loads in either game when its mods changed, were
switched off or removed, or when others were added. A save made without mods
loads under any. LOAD matches items by mod and key, and by number in a save
that names no items; the window then says so. An added mod starts with its
defaults. The window lists what each holder lost, displaced equipment put in
a pack, lowered party skills and reset settings. Identical losses appear
once. Quick load shows the same window. Saving again records the current mods.

What belongs to a mod that is off is put away in the save, not lost: its items
wherever they were held, its spells, and its settings, memory, globals,
documents and reports. No screen shows it, and every SAVE writes it again. When
the mod is on, a LOAD gives each thing back once and lists it. It goes to the
one who held it, and to the same slot if that is free. The thing of a hero who
waits while guests play a mission waits for him, and a LOAD after it gives it
back. If the holder is gone, the first hero gets it. The window has separate words for things put away,
returned and lost for good. A mod that is on but no longer has the thing loses
it for good.

The material a mod gave to an item of another returns too. While the mod is off
the item stays with its holder as one of the base material. Later the material
goes back to it where it lies, else to the like item its holder or the party
has, and to as many of a stack as are left. If none is left, it is gone.

These do not return: skill levels above the cap, items of a mod's own companion that left with the
mod, spells of a waiting guest, and spells in quick cells. In a mission the
orders for a spell that is put away are dropped. Shop shelves are filled anew.

If the party's town is gone, the party stands in the first open town of the
campaign. If the current main mission is gone between missions, the campaign
stands at the next one. Both are listed.

A spell that no active mod brings leaves each mage and other unit, along with its
books, scrolls, quick cell and automatic casting. Missing items leave hired
companions too. A waiting guest follows a renumbered mission. Undeclared
missions and their waiting guests leave the campaign lists. The mission in
progress must still be declared.

A mission keeps its saved units, buildings, sacks, triggers and relations between players. The ground
comes from the current map. Start the mission again to use edited triggers.
LOAD refuses a different map size. A creature or building class may change its
number: LOAD finds it by mod and key. Older marks without class or trigger
item names can only use the saved numbers. LOAD warns when it matches them by
number. A missing named trigger item can no longer be found or given.

A creature whose class is gone leaves the map before the first frame. This is
no death: nobody gets experience, nothing drops and no trigger of a death
runs. Orders, spells and shots at it end. While its mod is off the save keeps
its place, health, group and things, and it comes back when you turn the mod on
in the same mission, to its cell or the nearest free one. When the mission is
over, or you begin it anew, it is dropped. It returns as its class makes it: skills
gained in play, orders and spells at work on it do not come back. A building of a
gone class leaves with its shop or inn. It returns to its own cells with its
health and goods. While something stands on them it waits, and the window says so.
A hired creature leaves the party, and the first hero gets its things. It returns
as your unit, outside the party. In a town such a creature leaves the party the
same way, and its hire waits: it marches again when its mod is on. A mod's own hire
leaves with his gear and is hired again with the mod ([A mod's own hires](#a-mods-own-hires)).
A trigger that asks about any of them, or about a thing one of them has, finds
nobody, so a goal may be out of reach; the window says so. The spells in a book
take the mana cost and the reach they have under the mods that are on. A spell that is gone ends where it flies or works,
without a last blow, and a unit that was casting it stands. A lasting area of a
shipped spell lies on until its time is over, though the mod that made it last is off.

What a unit outside the party held, and what lay on the ground, belongs to its
mission and is dropped when the mission is over or begun anew. A thing that finds
no room on its return waits in the save, and the window names it. A thing of a
guest who waits in another mission comes back in the town. If a part of what the
save put away cannot be read, the window names it and the save opens without it.

An item of a material that is gone is the same item of its base, with the
price and numbers it was saved with, and the list names the material: as put
away when its mod is off, and as gone when the mod is on without it.

LOAD still refuses, by name, when the file cannot be read, when it belongs to
another base game, when no hero can be made or nobody is left in the party, and
when the mission or its map is no longer there.

### Sharper pictures of the map

In a large window or when you zoom in, one pixel of the game's pictures covers
several on your screen. A mod can bring the same ground, buildings, trees, creatures
and people with two or four pixels a side for each one. The game shows them once a pixel of the map covers
1.5 pixels of the window; a full HD window reaches that at zoom 1. The map editor
shows them at the same zooms while the mod is open. Write the density
in `mod.toml`:

```
picture-density = 2
```

Put each ground strip at its install path, `files/common/graphics/terrain/tile<G>-<VV>.png`,
and make it that many times larger both ways. The game's strip of 32 by 448
pixels is 64 by 896 at density 2 and 128 by 1792 at density 4. Cells stand in
the same order. Use an opaque PNG with any number of colours, or a BMP of 8 or 24
bits. The game still darkens and tints the ground by the hour, so draw it in
plain daylight. Try [sharp-ground](examples/sharp-ground/): the first
game's plain grass, `tile1-03`, at density 2. Its cells join on every side, since the
game puts any of them side by side.

Put each sheet of frames at its install path too, under `files/common/graphics/`:

| path | what it draws |
|---|---|
| `structures/<folder>/<name>.256` | buildings |
| `objects/<folder>/<name>.256` | trees and other objects of the map |
| `units/<folder>/<name>.256` | creatures and people, the bodies of heroes under `units/heroes/` and `units/heroes_l/` |
| `backpack/sprites.256`, `backpack/spritesb.256` | a sack on the ground and its edge |
| `projectiles/<folder>/<name>.256`, `.16a` | shots, spells and the smoke behind them (`smoke0`, `smoke1`) |

Keep the number and the order of the frames and make each frame that many times
larger both ways: a frame of 32 by 32 pixels is 64 by 64 at density 2. `sprtool png` writes the
frames of the game's sheet as PNG files, and
`png2spr256 -o house.256 frame0.png frame1.png` packs the new ones, with up to
256 colours in a sheet and clear pixels left clear. The game lights them by the
hour as well.

A folder of the PNG files themselves can stand for the sheet: put it at the path of
the sheet and name the files as "PNG frame folders" says. There every drawing keeps
its own colours, any number of them. Alpha in a `.256` folder is 0 or 255, and a
`.16a` folder keeps the alpha you drew. Give `x.256` and its edge `xb.256` both as
folders or both as files. Sheets of `units/` and `.256` shots stay files. The game
reads a frame when it draws it: a launch checks the names and sizes, and
`againrom -check` opens every drawing.

The game draws some bodies through its own colour tables: people in the colours of
their owner, and the kinds of one creature that share a sheet in the colours of each
kind. The numbers of the colours decide there. Keep the palette order of the
install's sheet in such a sheet, or the wrong places change colour. A body turned to
stone is grey in any palette.

An edge sheet `xb.256` holds the soft edge of the sheet `x.256`, drawn half
clear with Smoothing on. Bring both together. The game draws the edge
in the colours of your sharper `x.256`, or of the sheet the game itself uses
when your mod has none, and leaves the palette in `xb.256` unread. An edge given as a
folder keeps the colours of its drawings. Give two native
sheets one colour table: `png2spr256 -palette colours.png`, once for each.

Shots and spells keep the format of the game's sheet. A `.16a` sheet has 16 levels of
coverage and is drawn as it is at any hour. `sprtool png16a` writes its frames, and a folder
of the new ones at the path of the sheet stands for it (see "PNG frame folders"). The game
shows a `.256` shot twice as bright as its colours. A sheet without a palette, such as an
arrow, is drawn in the colours of `projectiles/projectiles.pal`: keep the numbers of its
colours. The picture a mod adds for its own spell under `assets` stays at size 1.

The density in use follows the zoom and the size of the window:

| window | zoom 1 | zoom 1.5 | zoom 2 | zoom 3 | zoom 5 and more |
|---|---|---|---|---|---|
| 640 by 480 | 1 | 1 | 1 | 2 | 4 |
| 1280 by 720, 1366 by 768 | 1 | 2 | 2 | 4 | 4 |
| 1920 by 1080 | 2 | 2 | 4 | 4 | 4 |
| 2560 by 1440 | 2 | 4 | 4 | 4 | 4 |
| 3840 by 2160 | 2 | 4 | 4 | 4 | 4 |

At 3840 by 2160 density 4 begins at zoom 1.1: at zoom 1 the picture of the whole
view would be too wide for it.

- At density 1 you see the game's own pictures, or those of the ordinary size
  from another mod.
- A mod of density 2 is drawn at 2 where the table says 4. A mod of density 4
  is scaled down where the table says 2.
- Strips and sheets you leave out stay the game's own. Burnt earth
  keeps the game's pictures too. Clicks, shadows and the size and place of
  everything on the map stay as they are with the game's pictures.
- When the pictures in view need too much video memory, the game takes the next lower
  density until you change the zoom.
- The map editor always shows the map at size 1.

A mod with the key at 2 or 4 may bring no other pictures under `files`. The game
refuses a picture that is neither a terrain strip nor one of the sheets above in
the install, and one of the wrong size (it names the size found and the size wanted,
and in a sheet the frame). It also refuses a strip with a clear pixel (it names
the place) and a sheet with another number of frames or without its palette. Put
other pictures into a second mod without the key.
The start of the game reads only the sizes of the frames in a sheet, so a large pack
does not slow it down. To check every frame, start the game with `-check`, or open the
**Files** page or save the mod in the editor: a frame that cannot be read is refused by its
number. In play such a sheet is dropped with one line in the log, and you see the
game's own picture.
When two mods bring one picture, the later one wins. If the later one is of the
ordinary size, the sharper one is not shown at all.

### Route values

A mod sets how far computer units search routes by carrying
`files/<layer>/world/data/map.reg`, for the first and the second game alike. The file
replaces the install's `map.reg`; the scenario archive's three registries are
taken only as "Campaign registries" states. The game reads
`[Path Finding]` (`SpeedMultiplier`, `StaticScanAhead`, `DynamicScanAhead`,
`StaticRefreshRate`, `DynamicRefreshRate`, `DynamicByStaticLookup`,
`StaticIsntNeeded`, whole numbers; key names are cut to 15 characters),
`[Scanning]` (`ScanShift`) and `[Terrain]` (`CostLand` to `CostRoad`). A key the
file lacks keeps the value the original ships (`SpeedMultiplier` 8, `ScanShift`
7). A refresh rate above 255 means never and below 0 means always; the
original's values stay inside that range. `SpeedMultiplier` multiplies a ground
unit's speed in its step rate; `ScanShift` is the fixed-point precision of the
computer units' sight, not of the player's fog. A `SpeedMultiplier` outside 1 to
255 or a `ScanShift` outside 1 to 8 is refused when the registry loads (the mod
is refused by name, the install fails to open), never clamped. A terrain cost
is 1 to 255. A cost of 0, or 256, which is stored as 0, is refused when the
registry loads. A mod without the file changes nothing.

The mark names each mod item the save holds, worn in a wear position or not, by its mod's
id and its key (`"mod"` and `"key"`), and an item of an added material by the
material's too (`"material_mod"` and `"material"`). Item codes are handed out in load order,
so adding or removing an item moves the codes of the items after it; under
changed mods each held item keeps the item its key names, at whatever code
that item has now. Equipment keeps its tier and material even if the shop
can no longer roll that pair. A key reused for another equipment slot or
changed between equipment and treasure counts as removal of the old item.
A save written before marks named their items loads under
changed mods too: its items are found by number, and the window says so.

A LOAD the mark refuses opens a window on the Load page of either game. It
closes with OK or Escape. A refusal outside the Load page, such as a headless
run's, is one line of text. `-mods-accept-unmarked` is still accepted and does
nothing: a save without a mark loads without it.

A new sound file is served only under `sfx/voice/`, as a dialogue voice (see
Interactive dialogues); a replacement sound must decode as before.

The file layer excludes `speech.res`, `music.res`, loose files beside the
install's resource files and pictures stored inside `.reg` or `.alm` files.

## Campaign registries

A mod brings its own campaign by replacing the install's three scenario
registries under `files/`:

```
campaign-frame/
  mod.toml
  files/common/scenario/scenario.reg    the campaign's mission sections
  files/common/scenario/globalmap.reg   the world map's objects
  files/common/scenario/npc.reg         the NPC records
  maps/10.alm                            a mission map
  maps/30.text/title.txt                 its text page
```

The install's own campaign, world-map and NPC loaders read these files
through the same overlay as every install file, and each must parse as a
registry. A mod without these files plays exactly as before. Its maps under
`maps/` and pages under `maps/<stem>.text/` serve its missions at
`scenario/<N>.alm` and `main/text/battle/m<N>/`, and `data/missions.toml`
works as Missions states.

The mod's campaign plays in the original frame: the first main mission is
10, main missions step by 10 to at most 150, and the campaign has one town.
A `[Mission<n>]` section of its `scenario.reg` is a main mission when its
number is a multiple of 10, or a side mission numbered 1 to 9 before mission
10 (chapter 0); every `[MissionObjects]` key of its `globalmap.reg` names
one of them, and `LastMission` on a mission ends the campaign there. Side
missions 1 to 9 are offered in the first town the player reaches, until won
or until their age ends them (a building list of any chapter that names one
makes the first town's chapter offer it). New Game with the mod active opens the mod's first main
mission. A mission number that is not a multiple of 10 and not 1 to 9, one
above 150, or a second town is refused when the mod loads, naming the mod
and the file.

A save made in a mod's campaign writes the campaign position in the same
fields and loads under that mod; a registry changes game state, so the save's
mark names the mod.

## New terrain tiles

A mod adds terrain tile groups 13 to 31; the install's groups 0 to 12 stay as
they are. A group is one row of the mod's `data/terrain.toml` and four strips
under `files/common/`, one for each blend column, at the tile loader's path:
group g, column b is `graphics/terrain/tile<G>-<VV>.bmp` with G = g/4 + 1 and
VV = 4 * (g mod 4) + b in two digits.

```
snow-field/
  mod.toml
  data/terrain.toml
  files/common/graphics/terrain/tile4-04.bmp   group 13, column 0
  files/common/graphics/terrain/tile4-05.bmp   group 13, column 1
  files/common/graphics/terrain/tile4-06.bmp   group 13, column 2
  files/common/graphics/terrain/tile4-07.bmp   group 13, column 3
  files/common/graphics/terrain/tile8-12.bmp   group 31, columns 0 to 3:
  files/common/graphics/terrain/tile8-13.bmp   tile8-12 to tile8-15
  files/common/graphics/terrain/tile8-14.bmp
  files/common/graphics/terrain/tile8-15.bmp
```

```toml
[[group]]
group = 13
kind = "grass"
name = "Snow"
minimap = "#e8f0f8"

[[group]]
group = 31
kind = "mountain"
name = "Ice"
```

| field | rule |
|---|---|
| `group` | 13..31, required; one row per group |
| `kind` | required: `land`, `grass`, `flowers`, `sand`, `cracked`, `stones`, `savanna`, `mountain`, `water` or `road`. A cell of the group takes that kind's cost, passability and block: `mountain` and `water` block (DIV-4413) |
| `secondary` | optional: the kind the group blends into, one of the kinds above but `water`; for a row of kind `water`, the land its shore meets. Without it the group is painted in whole cells. See "Blending groups" and "Water groups" |
| `water` | optional, a row of kind `water` with `secondary` only: the water the group meets, `"water"` for the install's water or the `group` number of another water row of this file that names its `secondary`. See "Water groups" |
| `water_strips` | with `water`, required: the `group` of a water row of this file, with no `secondary` and no `water` of its own, whose strips hold the joint |
| `name` | required, 1 to 32 bytes; the map editor's terrain list shows it |
| `minimap` | optional `#rrggbb`; without it the minimap uses the kind's colour |

A strip can be an 8-bit BMP with its own colour table or an opaque PNG
with at most 256 colours. For PNG change the extension in the paths above
to `.png`. Each strip is 32 px wide and 1 to 14 cells of 32 px tall. Cell f from the top
is frame f of that column, and a cell's tile word names its frame. A strip
that replaces one of the install's groups 0 to 12 keeps the rule of "Install
files" instead.

`againrom -check` and the launch refuse, naming the mod and the file: a strip
outside the strip rule, a strip of a group no row of the same mod adds, a row
whose group lacks one of its four strips, a row outside 13..31, a second row
for a group, a row without `group`, `kind` or `name`, an unknown kind, an
unknown or `water` secondary, a strip of a blending group shorter than its
layout needs, a group that two mods add, and a malformed joint with water:
`water` or `water_strips` on a row of another kind, one without the other,
`water` without `secondary`, a `water_strips` group that is no plain water
row of the file or holds a second joint, a `water` group that is no water row
of the file with a `secondary`, and two rows that each name the other.

A mod that adds a group changes game state: a save made with it holds the
mod in its mark.

With the mod open in the map editor (`againrom --editor -mod <mod folder>` or the mod
chosen in the editor), the terrain list shows each group after the install's
terrains, by its `name` and with its first frame as the swatch (a blending
group: its first full cell). The brush paints a group without `secondary` in
whole cells. Its words are every frame of the group's
four strips, so a stroke mixes the four strips: each cell takes one word,
chosen by the brush's fill (the cell's position, a draw, or the one variant
chosen). It leaves its neighbours as they are: such a cell takes no
corner blend, and Random terrain (Ctrl+E) leaves it unchanged. The saved map keeps the words and sets the group's bit in the
map's group mask (DIV-4412). The game refuses a map whose mask or cells name
a group no active mod adds, or a frame the group's strip lacks, naming the
group and the map. Publish packs the strips and `data/terrain.toml` with the
rest of the mod. A group with `secondary` is painted as "Blending groups"
says.

### Blending groups

A row with `secondary` is a strip of the install's blend layout, as the
install's Grass is over Land: its four strips are the layout's four columns,
with full cells, edges, inner corners and tips at the frames the install's
own strips hold them. The layout reads frames 0 to 5 of columns 0 and 3 and
frames 0 to 12 of columns 1 and 2, so those strips hold at least 6, 13, 13
and 6 frames; the install's strips hold 14 each. A full cell is column 3,
frames 0 to 5, or column 1, frame 1.

```toml
[[group]]
group     = 24
kind      = "grass"
secondary = "land"
name      = "Snow drift"
```

The map editor's brush paints such a group by the install's corner rule:
painted cells take its full cells, their neighbours take the edges, corners
and tips that join it to its secondary, and between it and a kind no strip
joins to it the brush puts the secondary, as it puts Land between Grass and
Sand. A later stroke of any terrain beside it rewrites those cells by the same
rule, and Random terrain (Ctrl+E) draws each cell among the group's words that
show the same corners. A cell of the group takes, by its frame, the kind or
the secondary and the cost between them that the install's strips give a cell
of that frame (TERR-PASS-050): an edge of a `mountain` group over `stones`
blocks where the install's Mountain edge blocks. The minimap draws every cell
of the group in the row's colour: the install colours a transition cell from
that word's own entry in its colour picture, which holds none for a mod group.
The saved map keeps the words and the group mask as for any mod group. The
editor's terrain page sets the field as "Blends into" (none, or a kind); it
refuses a ground whose picture lacks the layout, and a ground that walks as
water.

### Water groups

A row of kind `water` with `secondary` meets that land as the install's
water meets Land: its four strips hold the install's water layout, full
cells, edges, inner and outer corners, at the frames the install's water
strips hold them. The water layout reads frames 0 to 7 of every column, so
each strip holds at least 8 frames. A full cell is column 3, frames 0 to 4,
or column 1, frame 1. Such a row may also name the water it meets, the
install's water or another water row of the same file that names its own
`secondary`, and the row whose four strips hold that joint in the same water
layout, the group's own water on the full side:

```toml
[[group]]
group        = 25
kind         = "water"
secondary    = "land"
water        = "water"
water_strips = 26
name         = "Swamp"

[[group]]
group = 26
kind  = "water"
name  = "Swamp to water"
```

The brush paints such a group by the one corner rule: its shore toward the
land, its joint toward the water it meets, and between it and any other kind
its `secondary`. Where its land, its water and the group meet at one corner,
the rule's junction gives way to the lower class, as it does where Cracked,
Stones and Land meet, so a joint shows only where the group lies in that
water away from the land. Every cell of a water row, shore and joint
included, is water: blocked, with the water cost, as every cell of the
install's water groups is (TERR-PASS-049, TERR-PASS-050). The terrain list
does not offer a joint's row, a row another row names as `water_strips`: the
rule paints it. A mod water group is drawn unanimated and starts no river
sound: the game animates and hears only the install's water groups 8 to 11.
The editor's terrain page sets neither field.

## Packed mods

A mod ships as its folder or as one file: the folder packed into a RES
file, the archive format of the game's own `.res` files, named
`mod-<id>.res` and put in the mods folder beside the mod folders. The game
reads the file as the folder it was packed from: the same `mod.toml`,
scripts, settings, data files, texts and `files` folder, under the same
checks, with the same refusals. `-mods <id>` finds either form, and
`againrom -check` reports a packed mod as its folder, with `dir=` naming the
file. A save's mod mark records the mod's files, not its form, so a save
made with the folder loads with the packed file and the reverse.

Pack a mod folder from a terminal:

```
againrom.exe -pack-mod C:\Mods\east-town -pack-out C:\Games\Againrom\mods
```

`-pack-out` names an existing folder; the game writes
`mod-<id>.res` there, prints `againrom: packed <folder> into <file>`, and
exits. It needs no install and opens no window. The fixed-tree files and old paths
named by rows are packed; unread files outside that description are left out.
The mod report and the packer list editor copies by path. A listed folder
includes everything under it. A file or folder ending in `.disk-YYYYMMDD-HHMMSS`
is a copy when the date and 24-hour time are valid. A collision adds a hyphen
and a positive decimal number without leading zeros, starting at 1 for files
and 2 for folders. The spelling is exact. A later extension stays visible.
The same exclusion applies to the two unfinished row files
`data/missions.toml.unfinished` and `data/towns.toml.unfinished`, and to
`recovery/YYYYMMDD-HHMMSS-<pid>` and `recovery/YYYYMMDD-HHMMSS-replaced-<number>`
folders. A hand-made name matching the whole rule is also skipped.
Dotted names (`.git`) are ignored, which no mod reader takes: a script or data path with a dotted component is refused naming the path, for a
folder and for the packed file alike. Names match without case by one rule, for a folder and a pack alike
and on every host: ASCII `A`-`Z` and the Cyrillic letters of CP866 (`Ё`, `Є`, `Ї`, `Ў` too) of another case name the same file. The case of any other
letter does not fold: `éclair.star` does not name `Éclair.star`, in a folder on Windows as in a pack. A pack holding two names equal under the rule is refused naming both. The pack is refused, writing nothing, and the refusal names
the reason and, for a file, the file:

- the file exists; `-pack-replace` writes over it;
- the `-pack-out` folder is a game folder or lies inside one (a folder
  holding the game's archives);
- a file or folder component exceeds 255 UTF-8 bytes, is invalid UTF-8,
  or holds a control character; Cyrillic letters usually take two UTF-8 bytes;
- the root holds `mod-names.json`, a name reserved without case for the
  packed mod's name table, as either a file or a folder; folder mods refuse
  that name too;
- a link or another non-regular file, or a file larger than 16 MiB;
- the folder is not a mod `-check` would take: no `mod.toml`, or an `id`
  other than the folder's name.

In the mods folder:

- a folder and a packed file of one `id` are both refused, naming both;
  keep one of them;
- a file named `mod*.res` that is not `mod-<id>.res` with a valid `id`, a
  packed file whose `mod.toml` names another `id`, and a file the game
  cannot read as a RES are refused naming the file; other `.res` files are
  not mods and are left alone;
- names inside a packed mod and inside a folder match without regard to the
  case of `A`-`Z` and the Cyrillic letters of CP866 (`Ё`, `Є`, `Ї`, `Ў`
  too), and of no other letter, whatever the host file system folds.

### Name table

The RES container and the install's RES reader keep their format. A mod
component over 15 UTF-8 bytes, or one CP866 cannot encode, is stored under a
short name. Other components keep their names. The packer chooses short
names in tree order: `~` and a 14-digit lowercase hexadecimal counter,
starting at 1 and skipping a name already held by that folder, without case.

When at least one component needs a short name, the root RES file
`mod-names.json` holds UTF-8 JSON of this form:

```json
{"version":1,"entries":[{"path":"data/~00000000000001","name":"weapon-bodies.toml"}]}
```

Each entry names one renamed file or directory. `path` is its full path in
the RES, including short names of its parents; `name` is its original UTF-8
component. The table is at most 16 MiB. The packed tree reader restores
components before indexing and sorting the tree. Every mod reader sees the
original paths; the table itself is absent from that tree and its digest.
Duplicate entries, missing target nodes, invalid components, restored names
equal without case and an unsupported version are refused. A root entry
with the reserved name must be a valid table, never author content.

Without a table, an existing pack reads by its stored names as before.
When no component needs renaming, packing emits no table and keeps the
previous pack bytes. The digest and save mark always use the original
folder names and contents.

The map editor saves into a mod folder only. It opens a packed mod read-only
(see The map editor): every change and every save into it is refused, and the
packed file stays as it was. To change a packed mod, change its folder and
pack it again.

## Items

`data/items.toml` holds six kinds of table. `[[item]]` adds an armour or
shield item and `[[change]]` sets the price, weight, defence or absorption of
a shipped row (`docs/story/1201_1300/1272/story.md`). `[[material]]` allows or forbids one
material for one tier of a row. `[[weapon]]` adds a weapon row as a copy of a
shipped one. `[[treasure]]` adds an item to sell (below). `[[thing]]` names
one finished item with its own magic (Finished things, below). Row, tier and
material names are those of the install's `Data.bin`, which every first-game
install spells in English. A space and an underscore match in these names.
The first matching row in a table wins. A change that names a row in more
than one item table is refused.

`off = true` in a `[[change]]` switches its row off; `off = false` switches it
back on. An `[[item]]`, `[[weapon]]` or `[[treasure]]` row a mod adds, named by its `key`,
then takes no item code: no shop, party or map offers it. A shipped row
switched off keeps its shipped numbers, and every material mask of its tiers is
emptied, so no shop sells it; an item of it a save already holds still loads.
A change of an added row sets `off` only; its numbers are its own row's.
The editor's Items page writes these tables (`docs/story/1601_1700/1666/story.md`).
On a mod's maps, added items take the numbers of the mod's `requires` set and
translate at load (see Own numbers on a mod's maps).

### Armour and clothing

An `[[item]]` needs `key`, `name`, `slot` and `stand-in`. Use a unique key of
1 to 32 lowercase Latin letters, digits or underscores starting with a
letter. The `name` points to a text of 1 to 40 characters. For example, put
`"item.cloak" = "Cloak"` in `text/en/strings.toml` and this first-game row
in `data/items.toml`.

```toml
[[item]]
key = "cloak"
name = "item.cloak"
slot = "shield"
stand-in = "Buckler"
position = "cloak"
figure = "Cloak"
defence = 2
weight = 4
price = 60
for = "fighter"
shop = true
```

- `slot` selects `shield`, `ring`, `amulet`, `head`, `body`, `outer`,
  `bracers`, `gloves` or `boots`. The `stand-in` must be a shipped item
  of that slot. It supplies the default pictures. `figure` borrows the
  worn picture of a shipped armour row.
- `position` names a place for clothing beside the twelve of the game (see
  Wear positions). The item leaves the pack when worn and comes off like a
  helmet. Its `slot` then only says which table holds its row. Without
  `position` the item is worn in `slot`.
- `defence` and `absorption` take 0..1000000000, `weight` 0..1000000
  and `price` 0..100000000. All four default to zero; an item with `shop = true`
  needs a `price` above zero, or nobody can buy it, and the check says so. `for` defaults
  to `"any"` and also accepts `"fighter"` or `"mage"`. `shop` defaults
  to `false`.
- Across item tables, `sprite` is a PNG with each side 1 to 80 pixels
  and at least one visible pixel. The game reduces the palette to at
  most 256 colours. See Materials on a row for the `doll_` pictures.

### Wear positions

A person has the twelve places of the game and one place for each wear
position. A worn item's defence, absorption, weight and magic count in
each. Four positions are ready for every mod: `underwear`, `trousers`,
`gambeson` and `cloak`. A `[[position]]` table in `data/items.toml` adds
another:

```toml
[[position]]
key = "scarf"
name_en = "Scarf"
name_ru = "Шарф"
fighter = 6
mage = 6
```

- All five fields are required. The `key` follows the rule for item keys, and
  an item names it as `position = "scarf"`. A table with the key of a ready
  position, or of another mod's, replaces it: the last mod in the load order
  wins, and the Mods page lists the override.
- `fighter` and `mage` say when the doll of that class draws the item: just
  before the item of the named place, so that item covers it. The places are
  1 weapon, 2 shield, 4 ring, 5 amulet, 6 head, 7 body, 8 outer, 9 bracers,
  10 gloves, 11 legs and 12 boots. Place 3 is unused and refused.
- The fighter's doll is drawn in the order 12, 11, 7, 4, 5, 9, 10, 1, 8, 6, 2.
  When the weapon is drawn last, 2 comes before 1.
- The mage's order is 8, 12, 11, 10, 4, 7, 5, 9, 2, 1, 6. The back of a mage's
  outer item is painted behind the body and its front over everything, so
  `mage = 8` puts an item lowest on the body, under all the others.
- `trousers` and `underwear` stand at 12, `gambeson` at 7 and `cloak` at 6 for
  both classes. Items of two positions at one place are drawn in the order of
  the positions: the four ready ones, then the added ones.
- The opaque pixels of the item's doll picture answer the pointer. An item
  covered on the doll has its own cell in the inventory window, the shop and
  the inn.
- The hero, his party, placed persons and enemies wear these items. A thing in
  a position counts, shows on the person's portrait, falls at death with the
  rest and is kept by a save. The figure on the map does not change.
- A person's row or a unit template puts the item on by its name, in the cell of
  the item's table: the `shield` cell for a `slot = "shield"` item, an `armour`
  cell for the others. The class gate is the one of any armour. A second item of
  one position takes the place, and the first goes to the pack.
- A row and a unit template have one `shield`. Naming a `slot = "shield"` item of
  a position there takes the shield of the row away, with no message.
- A creature wears one only when a unit template gives it to it, and its card in
  the editor has no fields for the positions.
- In the map editor, a placed person's card has one field for each position that
  an item of the open mod, or of a mod it needs, names. The map holds the choice
  with the person's other things.
- `layer` and `anchor` of older mods are refused; write `position` instead.
- The editor's Items page has a Wear positions page for all of this.

### Item names with magic and bonuses

Wherever a person's gear is named (`weapon`, `shield`, `armour`, `pack` and
`wear`), an item name may carry magic and bonuses in braces:

```
Wood Staff {castSpell=Meteor_Storm:60,body=20}
```

The full name is an optional shape word, an optional material word and the row
name, as in `Iron Short Sword`; for a row a mod adds, the row name is its `key`
(`Iron war_glaive`). The words are the item tables' English ones on every
language install. In all gear, bags and shop goods, `Adamantium Long Sword`
gives the plain sword and `Rare Adamantium Long Sword` gives the rare one.
After mod things and magic rows, the game tries the full name with the plain
shape as the default, then the displayed name only if the tables do not
recognise the full name. A name with no material word takes the material
`None`, which is a different item with different numbers: `war_glaive` alone
is not `Iron war_glaive`, and a mod that forbids `None` with `[[material]]`
still gets it from the bare name.

The braces hold `key=value` entries separated by commas.

- `castSpell=<spell>:<power>`: the spell the weapon casts (see "Spell names";
  write a space as `_`) and its power. A third number, as in
  `castSpell=Meteor_Storm:30:50`, is not read. A chance to cast is the `chance`
  of a `[[thing]]`.
- A bonus is a whole number, which may be negative. The keys are `body`, `mind`,
  `reaction`, `spirit`, `health`, `healthMax`, `healthRegeneration`, `mana`,
  `manaMax`, `manaRegeneration`, `toHit`, `damageMin`, `damageMax`,
  `damageBonus`, `defence`, `absorbtion` (spelled so), `speed`,
  `rotationSpeed`, `scanRange`, `protection0`, `protectionFire`,
  `protectionWater`, `protectionAir`, `protectionEarth`, `protectionAstral`,
  `fighterSkill0`, `skillBlade`, `skillAxe`, `skillBludgeon`, `skillPike`,
  `skillShooting`, `mageSkill0`, `skillFire`, `skillWater`, `skillAir`,
  `skillEarth`, `skillAstral`, `itemLore`, `magicLore`, `creatureLore` and
  `price`. Case does not matter.
- A damage of one kind takes a range: `damage`, `damageFire`, `damageWater`,
  `damageAir`, `damageEarth` or `damageAstral`, as in `damageFire=3-6`.

A bonus has no bound of its own short of a 32-bit whole number, and a
statistic a bonus raises is not cut at 100 (`DIV-7019`; the original cuts it).
An entry with a misspelt key or a spell the game does not have refuses launch,
and `-check` names it: `"castSpell=Bogus:60" names no effect or no spell of
this game`.

An item row takes no braces. To sell one set magic item, name it, braces
included, in the `things` of a `[[shop]]` row (see "Shop and school rows"), or
make it a `[[thing]]` with a name of its own (see "Finished things"):

```toml
[[shop]]
things = ["Wood Staff {castSpell=Fire_Arrow:60}"]
```

### Changes of a shipped row

A `[[change]]` names a shipped row by `item` and sets any of these keys; each
key it leaves out keeps the row's value.

| key | rows | value |
|---|---|---|
| `price`, `weight` | every row | the common iron item's number, as `[[item]]` states it; a weight is 0 to 1000000 |
| `defence`, `absorption` | armour and shield | the common iron item's number |
| `damage-min`, `damage-max`, `to-hit`, `range` | weapon | as in a `[[weapon]]` row, the same bounds |
| `kind`, `two-handed`, `swing`, `rest` | weapon | as in a `[[weapon]]` row |
| `for` | every row | `any`, `fighter` or `mage`: parameter 15 (`ITEM-220`) |
| `off` | every row | `true` or `false` (above) |

A weapon key on an armour or shield row, `defence` or `absorption` on a weapon
row, and a value out of its bounds are refused naming the file and the line.
The damage of a changed weapon row is held to the rule of a `[[weapon]]` row
over the shipped row's masks.

```toml
# Daggers reach two cells and only fighters use them.
[[change]]
item  = "Dagger"
range = 2
for   = "fighter"
```

### Materials on a row

Each armour, shield and weapon row holds one material mask per tier
(`DAT-MATMASK-020`). The shop's candidates, the item picture set and every
other reader of the mask read the mask after the mods.

| key | value |
|---|---|
| `item` | an armour, shield or weapon row's name, or the `key` of an `[[item]]` or `[[weapon]]` row this mod or one it loads after adds |
| `tier` | `Common`, `Uncommon`, `Rare`, `Very Rare` or `Elven` |
| `material` | a material's name: `Iron` to `Crystal`, or `None`, or the key of a material a mod adds |
| `allow` | `true` adds the pair to the row, `false` removes it |
| `sprite` | Optional inventory PNG, 1 to 80 pixels per side |
| `name` | optional: a text key, the pair's shown name |
| `price`, `weight`, `defence`, `mana` | optional: the pair's own number, in place of the one derived from the row's column |
| `absorption` | optional, armour and shield rows: the pair's own absorption |
| `damage-min`, `damage-max`, `to-hit` | optional, weapon rows: the pair's own damage and to-hit |
| `shop` | optional, `false` keeps the pair out of the shops; the default `true` lets them roll it |
| `doll_mfighter`, `doll_mmage`, `doll_ffighter`, `doll_fmage` | optional: a 160x240 PNG, the pair's own layer on that figure |

An allowed pair the install has no inventory picture of needs `sprite`; without
it the mod is refused when it loads, naming the file, the line, the row, the
tier and the material. A forbidden pair takes no `sprite` and no `name` and
never rolls in a shop; LOAD tests no mask (`ITEM-224`), so an item of it a
save already holds still loads. The doll paints a pair by its code's figure
layers (`HERO-APPEAR-051`). A pair a mod adds to a shipped row has none in the
install; it is painted, on each figure, with the layers of the row's first
shipped pair that has them there, the second layer too on the slots that have
one. A row with no layer on a figure paints none there, for every pair.

A `doll_` key gives the pair its own first layer on one figure: `doll_mfighter`
(man fighter), `doll_mmage`, `doll_ffighter` or `doll_fmage`. The PNG follows the
rules of a doll's picture (`assets/dolls`): 160 by 240, every pixel clear or
opaque, at most 256 colours. The install's layers of every slot are one frame of
that size, so the picture is one frame too. A figure with no `doll_` key keeps
the borrowed layer; one the install holds no layer for stays bare unless the key
gives it one. The key sets the first layer only: the second layer of a slot that
has one stays the borrowed one. An `[[item]]` row takes the same keys and they
become the layer of each of its pairs, which a `[[material]]` on the row's `key`
may replace by its own. A forbidden pair takes no `doll_` key.

An `[[item]]` row starts with one pair, common iron, which is the row itself:
a `[[material]]` of that pair is refused, and `off` in a `[[change]]` switches
it. Every other pair a `[[material]]` allows on the row's `key` is an item of
the row: it is scaled from the row's numbers, named by the row's name unless
it gives its own, pictured by its `sprite`, else the row's, else the stand-in's,
and drawn as the row's item is. Shops roll it as they roll a shipped pair, and
a save holds the row's stand-in for it.

```toml
# A common bone pike, with its own picture and name.
[[material]]
item     = "Pike"
tier     = "Common"
material = "Bone"
allow    = true
sprite   = "assets/items/bone-pike.png"
name     = "item.bone_pike"
```

A number a `[[material]]` states overrides that pair alone: every reader of an
item's numbers (the shop's price and the sell price, the weight, the armour, the
damage, the mana capacity, the inventory card and the editor's numbers) reads it
from the same place that derives the others. A number left out stays derived from
the row's column by the tier and the material, so a `[[change]]` of the row still
moves every pair that states none. The bounds are those of the `[[change]]` keys
(price 0 to 100000000, weight and mana capacity 0 to 1000000, defence and
absorption 0 to 1000000000) and of a weapon row's
keys (below); a number out of its bound, an `absorption` on a weapon pair,
a weapon number on an armour or shield pair, and any number or `shop` on a
forbidden pair are refused naming the file and the line. An item a save already
holds keeps the numbers it was made with (see "Materials and tiers in one
place"). `shop = false` keeps a real
item (a map, a trigger or a reward may give it) that no shop rolls by itself.
The editor's Items page shows each number as a field of the chosen pair, empty
while the game derives it, and the shop choice beside them.

```toml
# A common bone pike worth 900 gold, a defence of 3, never rolled by a shop.
[[material]]
item     = "Pike"
tier     = "Common"
material = "Bone"
allow    = true
sprite   = "assets/items/bone-pike.png"
price    = 900
defence  = 3
shop     = false
```

```toml
# Rare meteoric chain boots, drawn on both fighters with the mod's layer.
[[material]]
item          = "Chain Boots"
tier          = "Rare"
material      = "Meteoric"
allow         = true
sprite        = "assets/items/meteoric-chain-boots.png"
doll_mfighter = "assets/items/meteoric-boots-man.png"
doll_ffighter = "assets/items/meteoric-boots-woman.png"
```

### Materials and tiers in one place

A number of an armour, a shield or a weapon is its row's number times the
factor of its tier times the factor of its material (`ITEM-SCALE-017`).
`data/factors.toml` changes those factors: one `[[factor]]` moves every item of
the material or tier in shops, on item cards, on heroes, on the creatures and
people of maps and in random finds.

```toml
# Adamantium weighs half as much as iron and costs ten times as much.
[[factor]]
material = "Adamantium"
weight   = 0.5
price    = 10

# Elven items hold more magic.
[[factor]]
tier = "Elven"
mana = 6
```

| key | value |
|---|---|
| `material` | `Iron`, `Bronze`, `Steel`, `Silver`, `Gold`, `Mithrill`, `Adamantium`, `Meteoric`, `Wood`, `Magic Wood`, `Leather`, `Hard Leather`, `Dragon Leather`, `Bone`, `Crystal` or `None` |
| `tier` | `Common`, `Uncommon`, `Rare`, `Very Rare` or `Elven`; in the second game also `Bad` and `Good` |
| `price`, `weight`, `damage`, `to-hit`, `defence`, `absorption`, `mana` | the factor, a number from 0 to 2147483647 with or without a fraction: `2`, `0.5` |

A row names one material or one tier and at least one factor. The value
replaces the game's own factor; it does not multiply it. A factor left out
stays the install's, and the two games hold different ones: the editor's Items
page shows them under Materials and tiers. A changed factor of weight counts an
item's weight, `mana` its magic capacity.

- A number a `[[material]]` of `data/items.toml` states for one pair stands as
  stated.
- A `[[change]]`, an `[[item]]` and a `[[weapon]]` state a row's numbers by the
  install's own factors, as without this file; the changed factors then apply.
  Iron at a tenth of its price makes the iron item of a changed row ten times
  cheaper and leaves its steel item alone.
- An item's name is a whole line of its own in both games, so a material or a
  tier of the game has no name to change here.
- An item a save already holds keeps its price, its weight and a weapon's
  damage, to-hit and defence; a worn armour is counted anew. Items made after
  the change have the new numbers. SAVX stores a weight or equipment number
  past its field beside the item. Older records with only a flag for such
  numbers use the active tables. When the mods differ, the load window
  lists the differences for those records.
- A price factor of 0 makes goods nobody can buy: a shop keeps an item of price
  0 on its shelf.

Refused with the file and the line: a name the open game does not have, a row
with both names, with none or with no factor, a factor below 0, and a factor
that takes an item of the tables past what an item holds: a weight or a mana
capacity over 1000000, or a damage of a `fire` or `water` weapon outside 0..255.
Checked are the tiers and materials each row allows, and for a row that allows
none, as `Flame Thrower`, the common item with no material.
Two mods on one factor of one material or tier need `load-after`; on different
factors they need nothing. Both sides of a network game must have the same
file.

### A material of the mod's own

A `[[factor]]` with a `key` adds a material. It starts from one of the game's:
every armour, shield and weapon row that takes the base takes the new one too,
of the same tiers. Shops sell it, maps, rewards, dress and random finds give it.

```toml
# Damascus: made of whatever steel is made of, stronger and dearer.
[[factor]]
key    = "damascus"
name   = "material.damascus"
base   = "Steel"
damage = 1.5
price  = 4
```

| key | value |
|---|---|
| `key` | the material's key: 1 to 32 of `a`-`z`, `0`-`9` and `_`, starting with a letter |
| `name` | a text key: the word an item's name carries, 1 to 40 characters |
| `base` | a material of the game, by its name in the table above |
| the seven factors | optional, as above; one left out is the base's own of the install, without a mod's change of the base |

The word stands in an item's name where the name of the base pair has the word
of its material; a name with no such word takes it first. A Russian text may
give up to four forms parted by `|`: masculine, feminine, neuter and plural, as
`Булатный|Булатная|Булатное|Булатные`. The name of the item picks the form by
its ending.

Everything else goes by the key, as by a game material's name:

- a `[[material]]` allows, forbids or sets one pair: its numbers, its `name`,
  its `sprite` and its `doll_` layers;
- a `[[factor]]` with `material = "damascus"` in another mod changes it;
- a `[[thing]]` takes it as its `material`;
- a gear list, `wear`, `pack` and a `[[shop]]` row's `things` write it before
  the item: `damascus Long Sword`.

Without a picture of its own a pair shows the base pair's: in the bag, on the
figure of the hero and on the body on the map.

A save or extended character file (`.a2cx` or `.chrx`) names the material by
mod and key in its mark. A shipped row stands in as the pair of the base
material. A row added by a mod uses its own stand-in. On a load the mark
allows, a material that kept its key takes its current number and base.
If the material is gone, the item keeps its saved base. The save's list
names the missing material.

A map holds the material's number
in the upper half of the item code; the original game reads the lower half, the
base pair's item. The number is the material's place among those your mod and
the mods it `requires` add; beside other mods the game translates it at load
(see "Own numbers on a mod's maps"). The map editor writes both. Loot and
script items take the current base of the numbered material. The map stores
no material key, so keep the order of the added materials on existing maps.

Refused with the file and the line: a `key` without `name` or `base`; a `base`
that is no material of the game; a key two mods add; an item key equal to it; a
word over its bound or with more than four forms. The mods of one launch add at
most 65535 materials.

The editor's Items page adds a material with New material, lists it with the
game's under Materials and tiers and gives it a row in the grid of every item.
Remove takes it out with the records of single pairs that name it; it is refused
while a finished thing, the dress of a character or of a mission's party, or a
shop's row of the mod names it.

### How far a number goes

Health, mana, damage, to-hit, defence and absorption count in full up to
2147483647 and stop there. What a file can state:

| where | field | largest value |
|---|---|---|
| map file, a placed unit | maximum health and mana | 65535 |
| map file, a placed unit | current health | 32767 |
| map file, a placed unit | statistics, defence, absorption, protections | 255 |
| `data/creatures.toml` `stats` | health, mana, damage, to-hit, defence, absorption | 2147483647 |
| `data/creatures.toml` `stats` | protections, speed, sight | as the game's rows |
| `data/items.toml` | damage of kinds `blade` to `shooting`, to-hit, defence, absorption | 1000000000 |
| `data/items.toml` | damage of kinds `fire` and `water` | 255 |
| `data/factors.toml` | every factor | 2147483647 |
| `data/spells.toml` | the bounds of its own table | |
| script action that sets a unit's health, defence or absorption | | 2147483647 |

A `.sav` holds health, to-hit, defence and absorption up to 32767 and a damage
base or spread up to 255. A second-game creature's base up to 127 with a spread
up to 255 is held as it stands, and larger ones, up to 1905 and 3825, when both
are multiples of 15. When one value of the state does not fit its field, the
game writes the save as `.savx`, which holds every value in full.

### Weapon rows

A `[[weapon]]` table adds a weapon row. It starts as a copy of the shipped row
`base` names: every parameter, the material masks, the pictures of each pair
and the body it is drawn with are the base row's. The mod sets only the
parameters below; any other key is refused naming the file and the line. The
row takes the lowest free row of the weapon table (rows 28 to 31 on a shipped
install, `DAT-WEAPCELLS-023`); a fifth added row is refused.

| key | parameter | meaning | claim |
|---|---|---|---|
| `key` | | the row's key: 1 to 32 of `a`-`z`, `0`-`9` and `_`, starting with a letter | |
| `name` | | a text key, the shown name of every pair | |
| `base` | | the shipped weapon row it copies | |
| `price` | 2 | price of the common iron item | `SHOP-103`, `ITEM-WEAPCOL-021` |
| `weight` | 3 | weight, 0 to 1000000 | `ITEM-SCALE-017` |
| `damage-min`, `damage-max` | 6, 7 | physical damage, 0 to 1000000000 | `ITEM-DMGCOL-018`, `ITEM-WEAPCOL-021` |
| `to-hit` | 8 | to-hit, 0 to 1000000000 | `ITEM-SCALE-017` |
| `defence` | 9 | defence, 0 to 1000000000 | `ITEM-SCALE-017` |
| `range` | 11 | reach in cells, 1 to 255, not scaled | `ITEM-221` |
| `kind` | 5 | `blade`, `axe`, `bludgeon`, `pike` or `shooting` (1 to 5, the skill a blow trains and takes); `fire` or `water` (11, 12: the damage is the second component, of fire or water) | `ITEM-WEAPCOL-021` |
| `swing`, `rest` | 12, 13 | the swing before a blow and the rest after it, 1 to 255 | `ITEM-WEAPCOL-021` |
| `two-handed` | 14 | `true` (2: the shield comes off) or `false` (-1) | `ITEM-WEAPCOL-021` |
| `for` | 15 | `any`, `fighter` or `mage` (3, 1, 2) | `ITEM-220` |
| `sprite` | | Optional inventory PNG for every pair, 1 to 80 pixels per side | |
| `tiers` | | Optional list of tiers the row exists in | `DAT-MATMASK-020` |
| `materials` | | Optional list of materials the row exists in | `DAT-MATMASK-020` |

Price, weight, damage, to-hit and defence scale by tier and material as the
shipped rows' do. The damage pair must stay in order: `damage-min` may not
exceed `damage-max` (after the base row's value fills a key you leave out).
For a `fire` or `water` weapon the scaled base and spread must also stay within
0..255 for every tier and material the row's masks allow (a pair whose factor
is above 1 lowers the largest value you may write). A row that breaks either is refused
when the mod loads, naming the row, both values and the pair. Parameters 0, 1,
4, 10 and 16 have no known reader (`ITEM-219`) and stay the base row's.
A gear list names the new weapon by a material word and the `key`, as
`Iron war_glaive`; the `key` alone is the material `None` (see "Item names with
magic and bonuses"). Both games' shops draw an added weapon row as they draw a
shipped one, by its material masks, `price` and `for`. In both games a random
sack of a network map draws it too, in the second game also a death's item list.
`[[material]]` tables name the new row by its `key`. A
`data/wpnbodies.toml` record names it by its `key` as `weapon` to draw it with
another body; the hero's class key stays the base row's.

```toml
# A war glaive: a Pike that hits harder and reaches three cells.
[[weapon]]
key        = "war_glaive"
name       = "item.war_glaive"
base       = "Pike"
damage-min = 40
damage-max = 80
range      = 3
price      = 900
```

#### One sword, not twelve

Without `tiers` and `materials` a row exists in every pair of its base row, so
shops and sacks offer a named sword in all of them. With them it exists only in
the pairs of the base row whose tier and material are listed; a list left out
does not limit. Names are those of the `[[material]]` table, a mod's own
material included. A shop, a sack, a gear list, a `[[thing]]` and the editor
follow this; a gear list that names another pair is refused. The bare `key`
means the material `None`, so write the material. A `[[material]]` with
`allow = true` still adds a pair. A tier or material the base row has no pair
for is refused.

```toml
# The king's sword exists as one item: an Uncommon Steel one.
[[weapon]]
key       = "kings_sword"
name      = "item.kings_sword"
base      = "Long Sword"
tiers     = ["Uncommon"]
materials = ["Steel"]
```

A gear list names it `Uncommon Steel kings_sword`.

### Treasures

A `[[treasure]]` table adds a treasure: an item that is only sold. It is
never worn or used. It lies in the pack, a map places it on the ground or in
a sack as it places any item, a script action that gives an item gives it,
and every shop buys it and never sells it: a sold treasure goes on no shelf.

| key | value |
|---|---|
| `key` | the row's key: 1 to 32 of `a`-`z`, `0`-`9` and `_`, starting with a letter |
| `name` | a text key, the shown name |
| `price` | the value of one unit, 1 to 100000000 |
| `sprite` | Inventory PNG, 1 to 80 pixels per side |

Every key is required; any other key is refused naming the file and the line.
A treasure takes a row of the carried items' table (`MagicItems`), whose
parameter 0 is an ordinary row's value (`ITEM-MAGVAL-090`), so the shop pays
for it as for any item: half the quantity times the price, rounded up
(`SHOP-SELL-010`). The row is the lowest free one past the install's rows up
to 127, skipping each row the documents gate reads (`ITEM-DOC-053`); a mod
set past that is refused naming the row's file and line. 127 is the second
game's bound too: its bag reads bit 7 of a carried code's row as a book. The
second game's table holds 96 rows (`R2-ASSET-421`), so its treasures take
rows from 97; its shop pays and keeps a treasure off its shelves by the same
deal rule.

```toml
# A gold cup, sold for 750.
[[treasure]]
key    = "gold_cup"
name   = "item.gold_cup"
price  = 1500
sprite = "assets/items/gold-cup.png"
```

### Finished things

A `[[thing]]` table names one finished item once: its base, its one tier and
material, its bonuses, its spell, its name, its pictures and its price. Every
place of a mod that takes an item name takes the thing's `key` or its shown
name and means exactly that thing: the dress and the pack of a creature, a
character or an `adjust` entry (so also what a quest gives), a `[[shop]]` row
(Shop and school rows, below), and the editor's lists for a sack on a map, a
unit's dress and an item of a script. Both games.

| key | value |
|---|---|
| `key` | the row's key: 1 to 32 of `a`-`z`, `0`-`9` and `_`, starting with a letter |
| `name` | a text key, the shown name |
| `base` | a row of the armour, shield or weapon table (rings and amulets are armour rows), or the key of an `[[item]]` or `[[weapon]]` row of a loaded mod |
| `tier`, `material` | the one pair the thing is, by the names of the install's tables or the key of a material a mod adds |
| `bonus` | optional: `name=value` parts with commas between them |
| `spell`, `power` | optional, a weapon only: a spell by its name in the install's tables, and its power, 1 to 255; one needs the other |
| `chance` | optional: how many of 100 wounding blows or shots cast the spell, 1 to 100; without it every one does, as in the game |
| `price` | optional, 1 to 100000000; without it the game counts the price |
| `number` | optional, 1 to 48: the number maps hold the thing by, instead of the one its key gives |
| `sprite`, `doll_mfighter`, `doll_mmage`, `doll_ffighter`, `doll_fmage` | optional pictures, as in `[[material]]`; without them the base's pictures: the figure layers of its own pair, or, where the install has none, those of the row's first pair that has them |

The bonus names are those of a braced item name. A bonus is a whole number,
not 0, and each has a bound; a value past it is refused naming the file, the
line and the bound:

| bonus | bound |
|---|---|
| `body`, `mind`, `reaction`, `spirit`, `protection...`, `skill...` | -100 to 100 |
| `healthmax`, `healthregeneration`, `manamax`, `manaregeneration`, `tohit`, `damagemin`, `damagemax`, `defence`, `absorbtion`, `speed`, `rotationspeed`, `scanrange`, `damagebonus` | -32767 to 32767 |
| `damage`, `damagefire`, `damagewater`, `damageair`, `damageearth`, `damageastral` | `low-high`, each 0 to 255 |

```toml
# A steel sword that burns three wounded in ten.
[[thing]]
key      = "stormcaller"
name     = "item.stormcaller"
base     = "Long Sword"
tier     = "Rare"
material = "Steel"
bonus    = "body=3, tohit=15"
spell    = "Fire Arrow"
power    = 40
chance   = 30
price    = 25000
sprite   = "assets/items/stormcaller.png"
```

An item is a thing when its base, tier, material, bonuses and spell are the
thing's, in that order; its name and pictures then show, whoever made it. So
two things equal in all of these are refused. A thing with no bonus and no
spell renames every item of its pair, and its `price` is the pair's, as in
`[[material]]`: a shop draws it by chance as it draws the pair, and an item of
the pair with other magic counts from that price too. No shop draws any other
thing by chance: name it in a `[[shop]]` row.

The shown name is the one of the language the game runs in. A name the item
tables hold stays theirs, and a name two things show gives neither: write the
key. A name in dress, `wear` or a pack that is no item is refused.

A map and its script hold a thing by its base and a number, 1 to 48, which the
key alone gives: no other thing and no other mod moves it, and a new key is a
new number. When two things of one base meet on one number, the load is refused
naming both; write `number` in the row of one of them. A thing made of a row a
mod adds also follows the code of that row, which load order gives. A map that
holds a thing needs the mod.

A save holds the item by the records it always had. A chance has no place in
the original's files: a save with such an item is a `.savx`, and a map is an
`.almx` when the item is made in it with its magic; a sack that holds the
thing's number leaves the map an `.alm`. A character file is written without
the spell, so the item in it is no longer the thing: it has the base's name,
picture and counted price and keeps its bonuses (`DIV-7156`). A mage strikes
with a weapon that has a chance, and the mage's card shows no spell damage for
it; without a chance the mage casts its spell instead of a blow, as in the
game.

`shop = false` in a `[[weapon]]` row keeps every pair of the row out of what
shops draw, as in `[[material]]` for one pair.

### Two mods on one row

Items merge through the layer step of the merged kinds. A field is one
number of one row or one mask bit (row, tier, material). Two mods that set
one field, or add one `key`, need an order through `load-after` or
`requires`. The later mod wins and `againrom -check` names the override.
Without an order, launch fails and names both mods.

### Saves

A SAVE under a mod that adds or allows items names the mod set in the
`AgainromMods` leaf. A LOAD without the mod puts its items away (Saves). A pair a mod allows
on a shipped row keeps its own code in the SAV: the code is valid and LOAD
tests no mask (`ITEM-224`). An item of an added weapon row is written as the
same pair of the base row (code and row) and the leaf lists the object with
its true code and row; LOAD under the same mod set writes them back. A save
whose leaf lists no such object, as every save written before this, holds
shipped items only.

A treasure has no install item code and no item stands in for it: its object
holds its own code and the leaf lists it by mod and key. Such a state, like one with a weapon that poisons with no cloud, does not
fit SAV, so the one save producer writes it as SAVX, the SAV with that record,
under `.savx` (owner ruling); a state without either is written exactly as
before. The Save window, a named save and the mission-start save name it
`.savx`; the quick and timed slots keep their `.sav` names.

Large missions also use SAVX. The archive numbers classes and objects together
from 1 in the order they first appear. Ordinary SAV tags stay unchanged. SAVX
uses the 16-bit tag `0x8000` followed by a 16-bit index. For indices above
65,535 the second word is zero and a 32-bit little-endian index follows.
A reference to a class starts another instance. A reference to an object
reuses that object. The reader accepts only earlier entries and limits the
table to 1,048,576 entries.

A character of a network game follows the same rule. His file is the original's,
`.chr` or `.a2c`, while he fits it. An item of a mod, worn or carried, a weapon
that poisons with no cloud or a number above its field makes it `.chrx` or
`.a2cx`, and the file goes back to the original form when he fits again. The
extended file names each item of a mod by the mod's id and the item's key. After
an update or a changed setting of the mod the hero keeps the item, under the code
the key has now. If the item is missing or its key now names a different
equipment slot or kind, the extended character file stays unchanged and
does not open. An item of an added material no active mod holds comes as
the item of its base. A character file of an older version that holds a
mod's item still loads and becomes extended at the next write.

## Spell names

A `[[spell]]` row of `data/spells.toml` names its spell in `target` by one
name in both games: the spell's name in this table, with `_` or a space
between words (`Fire_Ball` and `Fire Ball` are one spell). The number is the
spell's row in that game; a dash marks a spell the game lacks. On a custom
spell table, `target` names a row by the table's own name. The rows of several
mods for one spell combine into one row: a later row changes only the fields
it names and keeps every other value an earlier row set, `heal_hostile`
included. The catalog is `pkg/rules/spellcatalog.go`. A number
with a star is the one a spell has when a mod brings it into that game.

| name | first game | second game |
|---|---|---|
| `Fire_Arrow` | 1 | 1 |
| `Fire_Ball` | 2 | 2 |
| `Wall_of_Fire` | 3 | 3 |
| `Fire_Sacrifice` | 4 | 30* |
| `Protection_from_Fire` | 5 | 4 |
| `Heal` | 6 | 24 |
| `Freezing_Cloud` | 7 | 31* |
| `Poison_Cloud` | 8 | 6 |
| `Acid_Stream` | 9 | 9 |
| `Protection_from_Water` | 10 | 8 |
| `Drain_Life` | 11 | 26 |
| `Light` | 12 | 15 |
| `Lightning` | 13 | 10 |
| `Prismatic_Spray` | 14 | 11 |
| `Invisibility` | 15 | 12 |
| `Protection_from_Air` | 16 | 13 |
| `Darkness` | 17 | 14 |
| `Shield` | 18 | 27 |
| `Wall_of_Earth` | 19 | 17 |
| `Stone_Curse` | 20 | 18 |
| `Meteor_Storm` | 21 | - |
| `Protection_from_Earth` | 22 | 19 |
| `Bless` | 23 | 20 |
| `Haste` | 24 | 21 |
| `Control_Spirit` | 25 | 22 |
| `Teleport` | 26 | 23 |
| `Curse` | 27 | 28 |
| `Slow` | 28 | 29 |
| `Ice_Missile` | 29* | 5 |
| `Blizzard` | 30* | 7 |
| `Diamond_Dust` | 31* | 16 |
| `Summon` | - | 25 |

## Spell costs and effects

In `data/spells.toml` a `[[spell]]` needs a `target` and at least one
change. It can change the following fields in both games.

| field | value |
|---|---|
| `mana` | Cost in mana points, 0..32767 |
| `range`, `radius` | Base range and radius in cells, each 0..255 |
| `duration`, `area_duration` | Base duration 0..4095 and area lifetime base 0..4000. A unit represents 16 ticks before the spell's own power calculation. |
| `rays` | 1..100 for Prismatic Spray |
| `area_hits` | `"all"`, `"not_own"` or `"hostile"` on an area spell |
| `heal_hostile` | Boolean for healing hostile units on a healing spell |
| `self_cast` | Boolean on a damaging spell. Still accepted, but without effect: both games cast an attack spell ordered at the caster himself |
| `effect` | Inline table changing one or more of `kind`, `mode`, `magnitude` (-32768..32767) and `duration` (0..4095) |

Effect kinds are `none`, `health`, `speed`, `scanrange`, `absorption`,
`protectionfire`, `protectionwater`, `protectionair` and `protectionearth`.
Give a non-empty effect a mode if it has none to inherit. Modes are
`duration`, `continuous`, `charges` and `singleuse`. Quote these names.
The `magnitude` inside `effect` is one number. The separate `magnitude`
key on the spell is a formula table.

In `[global]`, `mana_mul`, `range_mul`, `radius_mul`, `duration_mul`,
`damage_mul` and `heal_mul` take `[numerator, denominator]`. The numerator
is 0..1000000 and the denominator 1..1000000. The game multiplies, divides
with truncation and clamps the result to the field's bounds. A field set
on the spell skips its multiplier. `duration_mul` covers spell, area and
effect durations. Restorative spells use `heal_mul` for their damage pair.

These numbers can also be `"@key"` for an integer setting of the same mod.
For a boolean field an integer setting must give 0 or 1. See the
[training example](#training-example) for a cost that overrides `mana_mul`.

## Spell switch and book positions

`data/spells.toml` sets which spells the book shows, and where:

| field | where | value | effect |
|---|---|---|---|
| `off` | `[[spell]]` row | `true` or `false` | `true` takes the spell out of the book of the player's mage and party and out of every shop's books and scrolls; `false` keeps it on |
| `book_position` | `[[spell]]` row | 1..28 | the spell's cell in the book, counted from 1 |
| `book_size` | `[global]` | 1..28 | the number of cells the book shows; a spell whose cell is past it is off |

Both games draw a book of 24 cells, 12 columns in two rows; 28 is the most a
book can hold, the save's book slots. A book of 25 to 28 cells draws 13 or 14
columns: the bar's art repeats a column for each. A position is display order
only. A hidden spell keeps its learned state under its spell number. It
can reappear when enabled again, subject to the save's mod check. A map
unit casts what the map gives it. Shops use their own stock rules for
enabled spells.

The mod check refuses, naming the mod, the file and the line:

- `book_size is N, outside 1..28` and `book_position is N, outside 1..28`;
- `NAME is off, so book_position does not apply to it`;
- `NAME has no place in this game's book, so it is on only with a
  book_position`, for `off = false` alone on a spell the game's book has no
  cell for; with a `book_position` such a spell enters the book, its cell
  drawn empty while the game has no picture for it;
- `book_position of NAME is N, outside 1..S`, where S is `book_size`;
- `NAME is on, but its book position P is past book_size S`;
- `book_position P holds both NAME and NAME`: a spell keeps its cell unless
  a row moves it or turns it off.

Each of `off`, `book_position` and `book_size` is set by one mod.

### The Spells page of the mod window

The map editor's mod window has a Spells page that writes `data/spells.toml`.
From the top it shows the chosen spell's numbers, each empty while the game's
value stands, with the game's value as the hint; the All spells button unfolds
the `[global]` ratios and `book_size`. Below stand the catalog of both games'
spells, one picture per cell, and the mod's book, drawn as the game draws it.
A spell of the other game is greyed until the mod brings it; one the game has
no number left for takes no press. A spell without a picture shows its
initials.

| gesture | what it writes |
|---|---|
| drag a book cell onto another | the two spells' `book_position` swap |
| drag a catalog spell onto an empty cell | the spell's `book_position`, `off` cleared |
| drag a book cell onto a catalog cell, or Remove with the spell chosen | `off = true`, `book_position` cleared |

A position equal to the game's own cell is left out of the file. The note line
names the rows a gesture wrote. The book holds at most 28 cells; the `+` at
each end only explains that. The game run from the mod shows the page's book.

Below the chosen spell's numbers stand three pickers, Book icon, Cast picture
and Burst picture. A picked host file is checked as the game reads it, copied
to `assets/spells/<name>` and named in the spell's row, in one undo step; an
emptied picker takes the field out of the row. The catalog and the book draw
the mod's icon, also for a spell the game's book has no picture for.

**Use the other game** copies the chosen spell's available pictures,
including the book icon and the cast and burst sheets with their registry
rows. The row gets `imported = true`. On **About the mod**, set **Second
game's folder** with **Choose folder** or, when offered, **Take the
starter's install**. The latter selects the first valid install of the
other game in the starter's list. The button requires a valid folder.
The editor records the folder in `mod.toml` as `second-game`. Packing
leaves that line out of the packed `mod.toml`, and the field is no part of
the mod's digest; the author's own `mod.toml` keeps it. The copied pictures
still work.

For a spell this game lacks the same button brings the spell itself; see
Spells of the other game. **Take the spell out of the mod** removes it.

## Spell pictures

A `[[spell]]` row of `data/spells.toml` can give its spell its own pictures:

| field | value | effect |
|---|---|---|
| `icon` | `assets/spells/<name>.png`, 36x36 | the spell's cell in the book, the shops and the catalog |
| `cast` | `assets/spells/<name>.16a` or `.256` | the flying picture, projectile row `2*spell+8` |
| `cast_row` | `{ phases, rotation_phases, width, height, palette, flip, homing }` | that picture's registry keys |
| `burst` | `assets/spells/<name>.16a` or `.256` | the burst, projectile row `2*spell+9` |
| `burst_row` | as `cast_row` | the burst's registry keys |
| `cast_sound`, `burst_sound` | `assets/spells/<name>.wav` | the sounds of the cast and of the burst |
| `imported` | `true` or `false` | marks what is copied from a game install |

Both games read these fields. A key `cast_row` or `burst_row` leaves out is
taken from the sheet: phases its frame count, one rotation, width and height
its first frame, palette 1, flip 0. Bounds: phases, width and height 1..1024,
rotation_phases 1..64, palette, flip and homing 0..1. A `.256` sheet with palette 0 is
drawn through the install's shared projectile colour table. A sound or homing
the row leaves out stays the install's.

To make a `.256` sheet from drawings, `png2spr256 -o out.256 frame0.png
[frame1.png ...]` writes one frame per PNG (sizes may differ). PNGs that are
paletted with one shared palette of at most 256 colours keep it; otherwise one
palette is built from all the frames' colours. Fully transparent pixels stay
transparent. `-palette pal.png` or `-palette pal.pal` (JASC-PAL) forces a
palette. It refuses more than 256 colours, a half-transparent pixel, a colour
of 16 bits a channel that 8 bits cannot hold, and a pixel missing from a forced
palette, naming the frame and the x,y; it never reduces colours itself. It prints the frame count, the size and the palette
source.

The mod's rows govern the game the mod runs, the flight time of each cast
included, so a game with such a mod may hash differently from one without it.
A row copied with Use the other game equals that install's row and changes no
timing. A game without a mod, or with a mod that names no picture, keeps the
install's pictures, timing and hash, and the save holds no picture field.

The mod check refuses, naming the mod, the file, the line and the picture: a
file the mod lacks, an icon of another size or not a PNG, a sheet the
projectile loader reads no frame from, a `cast_row` without `cast`, a
`burst_row` without `burst`, and `imported` on a row that names no picture and
brings no spell.
A row marked `imported` warns: `the row's pictures are copied from a game
install; publish the mod only where the game's rights allow it`. Publishing
such a mod from the editor writes it and names those spells in the same
warning.

## Spells of the other game

A `[[spell]]` row with `table` brings into the game a spell only the other one
has. **Use the other game** on the Spells page writes the row:

| field | value |
|---|---|
| `table` | the 22 cells of the spell's row in its own game's Spells table; the third is the school, 1..5 |
| `effects` | the text that ends that row, for a spell with an effect |
| `name` | the spell's name, 1 to 40 characters, or a key of the mod's strings; the button takes the other install's word |

The pictures, sounds and other fields are those of any spell row. The game then
knows the spell under the starred number of Spell names. A book, a staff, a
creature, a script and the computer's mages take it as any other. The first
game's shops also sell its book and scroll; the second game's shops sell
neither. It flies and hits as in its own game, by its own row of numbers.
A row without `book_position` gets the first free cell of the book.

A first-game mod can bring Ice Missile, Blizzard and Diamond Dust, a
second-game mod Fire Sacrifice and Freezing Cloud. A game has 31 spell numbers,
so Summon and Meteor Storm find none left.

Two mods may bring one spell with the same `table` and `effects`; the later
mod's name, pictures and sounds stand. Two that differ in the numbers are
refused by name.

## Spell damage columns

For the first game, `data/spells.toml` accepts `damage = { min = N, max = N }`
with each column in 0..6898, ordered and not both zero. The second game retains
its 0..255 column domain. Global damage and healing multipliers clamp their
columns to the corresponding game's bound. At power 255, 6898 scales to 65531,
inside the original random wrapper's non-overflowing spread domain.

Without a `damage_factor` table both scaled products and their spread stay
whole, with the original's binary64 rounding, whatever the columns; the
original keeps the low byte of each, which no installed row passes. A
`damage_factor` table keeps its integer formula, and in both games its pair
stays whole too. The popup states the whole pair, and every cast deals it: at
once, in flight, on an area and on a building. The target's resistance, the
division of Fire Ball by a large unit's cells and the five points a building
takes off come after it. An `"own"` entry of a table plays as a row without a
table. A mission saved while a cast above 255 is in flight, or its area
stands, is written as SAVX and keeps the whole pair
(`DIV-3002`, `DIV-2224`, `DIV-2327`).

The Spells page shows a damaging spell's damage as this formula. Power is the
school's skill plus Mind less 30, held to 0..255; k is power / 30 + 1; the cast
rolls from the base least column times k to the base most column times k, each
cut to a whole number. The page has one field for each base column
(`damage_min`, `damage_max`, written as the row's `damage` pair; one typed
alone takes the game's number for the other, kept in order), the fixed 30, 30
and 255 as read-only lines with help, and a line of the damage at the skill
plus Mind sums 30, 60, 100 and 130, read under the mod's columns, ratio and
tables. The original fixes the 30 and the 30, so the file has no key for them;
the per-power factor is the `damage_factor` table of Spell formula tables.

## Spell formula tables

`data/spells.toml` can replace a spell's numbers with integer tables, in a
`[[spell]]` row or, except `magnitude`, in `[global]` for every spell. Both
games read the same keys in the same form. A row's table belongs to the spell
the game the mod runs on gives that name (see Spell names), so the
second game's Slow is its spell 29.

| key | indexed by | entries | entry | the number a cast takes |
|---|---|---|---|---|
| `power` | skill level plus Mind | 1..511 | 0..255 | the cast power |
| `damage_factor` | power | 1..256 | 0..30000 | each damage column times the entry / 30 |
| `range_bonus` | power | 1..256 | 0..255 | the range column plus the entry, at most 255 |
| `duration_factor` | power | 1..256 | 0..1000000 | the duration column × 16 × the entry / 1000 ticks, at most 65535 |
| `magnitude` | power | 1..256 | -32768..32767 | the effect's magnitude |

An entry is a whole number, `"@setting"` for an integer setting of the mod, or
`"own"`, which leaves that index to the spell: it plays exactly as without any
table, the `[global]` one included. `damage_factor = ["own", "own", 90, "own"]`
changes power 2 alone.

An index past the last entry reads the last entry. A row's table wins over
the `[global]` one, and each table is set by one mod. Without a table every
number is the game's own: power is skill level plus Mind less 30, held to
0..255; the second game's damage is each column × (power + 30) / 30, the
table that keeps it being entry n = n + 30. Invisibility's duration base is 3
in both games, whatever its column holds; without a table the second game's
Invisibility lasts power × 16 ticks.

Which spells read a table:

- `damage_factor`: a spell with a damage or healing pair.
- `range_bonus`: a spell whose range is above 0.
- `duration_factor`: the protections, Invisibility, Shield, Bless, Curse,
  Haste and Slow in both games; Stone Curse in the first game.
- `magnitude`: the protections, Shield, Haste, Slow, Light, Darkness, Bless,
  Curse and Poison Cloud in both games; Freezing Cloud in the first game.

No table reaches an area's life, the Prismatic Spray rays (`rays` caps
them) or the second game's Stone Curse duration, which a cast draws from 0
up to power × 480 / 100 ticks (half that from a scroll or a weapon) times
(100 − the target's Earth protection) / 100; a `[global]`
`duration_factor` leaves that Stone Curse unchanged.

The Spells page edits a spell's own tables in both games. Its right column has
a button for each table the chosen spell reads. An open table lists every row
the key allows: the index (skill plus Mind for `power`, power for the others),
the entry, the game's own entry, and for `damage_factor`, `range_bonus` and
`duration_factor` the damage, range or ticks a cast takes with the mod and in
the game. A press on a row, or its number typed, chooses it; its entry is typed
beside the list, and one more field holds the whole table as numbers parted by
commas or `own`. The first entry typed leaves every other row `own`, or, where
the file has a `[global]` table, to that table's entries, so no other row plays
otherwise; equal entries at the end are left out. An entry left empty takes the
row back, a table whose rows are all taken back leaves the file, and the empty
whole field removes it at once. An entry written `"@setting"` stays so until
its own number is changed. The bounds are those of the table above. The game's
entry is the number nearest the game's rule, which rounds where no whole entry
meets it; the numbers in play beside it are exact. A `[global]` table is edited
in the file.

The mod check refuses, naming the mod, the file and the line:

- `KEY has N entries, want 1..M` and `KEY entry I is V, outside LO..HI`;
- `NAME has no damage or healing pair, so damage_factor does not apply to it`;
- `NAME has range 0, so range_bonus does not apply to it`;
- `NAME has no power-scaled duration, so duration_factor does not apply to it`;
- `NAME draws its duration from 0 up to a ceiling of power in this game, so
  duration_factor does not apply to it`: the second game's Stone Curse;
- `NAME has no power-scaled magnitude, so magnitude does not apply to it`;
- `magnitude has no [global] table`.

## Weapon bodies

`data/wpnbodies.toml` holds `[[weapon]]` tables. Each draws one weapon row
with another body. The first name of this file, `data/weapon-bodies.toml`, is
also read in both a mod folder and a packed mod. A mod that holds both names
is refused, naming both files.

| key | value |
|---|---|
| `weapon` | the weapon table row's name, as the install's weapon table spells it (`War Hammer` on every install) |
| `row` | the weapon row number, 1 to 31 |
| `body` | a body the install ships under both `heroes` and `heroes_l`, or a body a loaded mod supplies |

A table gives `weapon`, `row` or both; both must name the same row. `body`
names the base body. A hero with a shield takes the `_` form of a chosen body when a `_` sheet
exists (under both directories for a shipped body, supplied by the mod for a
supplied one), else the body itself. A row the shipped body list leaves blank, two choices for one
row in one mod, and an unknown weapon, row or body are refused. Two mods that
choose a body for one row need `load-after`: the later choice is drawn and
`againrom -check` names the override; without an order the launch is refused
naming both mods.

The choice changes the picture only: the sheet, its geometry and the order the
doll paints the weapon and shield layers in. Sound, attack timing, casting,
shooting and everything a save or the world hash holds stay those of the
weapon's shipped body. A save holds the shipped body's name.

```toml
# The War Hammer is drawn with the mace body.
[[weapon]]
weapon = "War Hammer"
body   = "clubman"
```

## Body sheets

`data/bodies.toml` holds `[[body]]` tables. Each supplies a body under both
directories, one PNG or one `.256` sheet per directory.

| key | value |
|---|---|
| `name` | the body's name, 1 to 32 of `a-z`, `0-9` and `_`, starting with a letter; a name the install ships is refused |
| `heroes`, `heroes_l` | the PNG or `.256` sheet paths inside the mod folder, for the plain and the light armour directory; both must end in `.png` or both in `.256` |
| `frame` | PNG only: `[width, height]` of one frame, each 1 to 512 pixels |
| `origin` | PNG only: `[x, y]` of the pixel that stands on the ground point, inside the frame (`x` below its width, `y` below its height) |
| `directions` | PNG only: `8`, or `5` with directions 5 to 7 drawn mirrored |
| `move`, `attack` | PNG only: `{ frames = n, ticks = t }`: 1 to 64 frames; `ticks` is one count for every frame or an array of one count per frame, each 1 to 255 |
| `idle` | PNG only, optional, as `move`, with 0 to 64 frames |
| `class` | `.256` only, required: an inline table of units.reg keys, as `data/creatures.toml` `class`, with `Width`, `Height`, `MovePhases` and `AttackPhases` above 0; the engine's keys (ID, File, DescText, Sound, InfoPicture, Parent, Palette, Dying, InMapEditor, Index) are refused, as are `frame`, `origin`, `directions`, `move`, `attack`, `idle` and `selection` |
| `weapon-last` | optional, `true` to paint the weapon layer after the shield layer on the doll |
| `selection` | PNG only, optional `[x1, y1, x2, y2]`, the selection box inside the frame |
| `off` | `true` switches off a sheet an earlier mod supplies and stands alone with `name` |

The PNG is a grid of `frame`-sized cells. Row 0 holds the standing frames, one
per facing: 16, or 9 at 5 directions. Then, for `move`, `attack` and `idle` in
that order, one row per direction holds that action's frames from column 0.
A pixel with alpha 0 is background; every other pixel is opaque, and a sheet
is reduced to at most 256 colours. A cell outside the picture, or a cell with
no visible pixel, is refused, naming the action, direction and cell. A `.256`
body is one sheet per directory with its own palette, and an outline sheet
`spritesb.256` is read beside each sheet when present; it draws as a shipped
body with owner shading and the outline, its geometry, selection and animation
coming from `class`, and is its own dying body when `DyingPhases` is above 0,
else a fallen hero takes the shipped dying body of the directory. A sheet with
fewer frames than the class keys address, one the decoder refuses, or one that
holds no frame, is refused. `againrom -check` warns once per PNG file holding
pixels with alpha 1 to 254 and once for one holding more than 256 colours.

Two mods that supply one `name` need `load-after`: the later mod's sheet
replaces the whole sheet and `againrom -check` names the override; without an
order the launch is refused naming both mods.

A fallen hero is drawn with the shipped dying body of the directory, unless a
`.256` body states its own dying. A PNG body has no owner shading and no
silhouette sheet. A shield form is a second body named with the `_` suffix.

```toml
# A two-handed body: 8 directions, 16 standing frames on row 0, then one row
# per direction for each of move, attack and idle (25 rows of 64x80 cells).
[[body]]
name        = "hammer2h"
heroes      = "assets/bodies/hammer2h.png"
heroes_l    = "assets/bodies/hammer2h_l.png"
frame       = [64, 80]
origin      = [32, 70]
directions  = 8
move        = { frames = 6, ticks = 2 }
attack      = { frames = 5, ticks = [2, 2, 3, 3, 2] }
idle        = { frames = 2, ticks = 8 }
weapon-last = true
selection   = [16, 10, 48, 74]
```

```toml
# A .256 body: its sheet and outline sheet are read, and its class keys state
# its geometry, selection and animation.
[[body]]
name        = "mace2h"
heroes      = "assets/bodies/mace2h/heroes/sprites.256"
heroes_l    = "assets/bodies/mace2h/heroes_l/sprites.256"
class       = { Width = 64, Height = 80, CenterX = 32, CenterY = 70, MovePhases = 6, AttackPhases = 5, DyingPhases = 4, IdlePhases = 2, MoveAnimTime = [2, 2, 2, 2, 2, 2], MoveAnimFrame = [0, 1, 2, 3, 4, 5], AttackAnimTime = [2, 2, 3, 3, 2], AttackAnimFrame = [0, 1, 2, 3, 4], IdleAnimTime = [8, 8], IdleAnimFrame = [0, 1], SelectionX1 = 16, SelectionY1 = 10, SelectionX2 = 48, SelectionY2 = 74 }
weapon-last = true
```

A PNG exported from a shipped sheet through the sheet's own palette carries
that sheet's stored player-colour entries as fixed colours (a PNG body is
never recoloured per player); to keep the player colour, supply the `.256`
sheet instead.

A mod draws a weapon with its own body by loading both files and naming the
body in the choice:

```toml
[[weapon]]
weapon = "War Hammer"
body   = "hammer2h"
```

A mod that loads on both games lists `"rom1"` and `"rom2"` (or `"rom2-en"`
and `"rom2-ru"`) in `applies-to`. `-check` prints `againrom: weapon bodies=N body sheets=M`.

The map editor's Bodies page writes `data/bodies.toml` and `data/wpnbodies.toml`.

The editor keeps `state.toml` with the mod files.
It writes screens to `data/screens.toml`, settings to `settings.toml`
in the mod root and speakers to `data/speakers.toml`. The Speakers page
imports a portrait and keeps speakers named by messages, town offers and
dialogues. A refusal names the users or the file the editor could not check.

## Writing text files

To change a word across a mod, open one of its maps. Press Ctrl+F, type the
word and choose **Find and replace across the mod** at the end of the list.
Search is case-sensitive and includes parts of words. Choose literal text
or a regular expression. An empty replacement deletes the match. English
or Russian alone skips texts without a language. The default includes them.

Press Enter to see the count. Scroll through separate lines for each source,
place, old text and new text. Unreadable files come first and stay unchanged. The
search omits script text and registry names. A replacement that cannot fit
blocks the edit. Press Enter again to apply or Esc to cancel.

Undo from the map where the replacement started restores the texts together.
Even after saving, Undo and Redo restore both languages inside the map.
Save again to keep the restored texts on disk.
A linked tab names that map when Undo reaches the shared replacement.
Opening a changed map before saving shows the replacement, including texts
inside the map. Undo and Redo wait for that tab to close. Closing it without
saving keeps the replacement and discards later edits on that tab. Retry
on the map where the replacement started.
Save the mod to keep the changes, including drafts of closed maps. Typing
the original words back on a page keeps them in that language alone.
For a map closed during replacement, Undo and Redo keep unrelated pages,
including pages added when saving. A conflict names the page or map and
leaves the whole group unchanged.
A shared text changes everywhere its key or file is used. See
[Text search](MAPEDIT-MCP.md#text-search) for the sources and language rules.

### Texts of a mod

`text/en/strings.toml` and `text/ru/strings.toml` hold one `"key" = "text"`
line per text and no `[table]`. Another file names a text by its key, a script with [`tr("key")`](#words-and-numbers-of-a-text). A key may
be quoted or bare; quote a key with a dot.

```toml
"ford.title" = "The ford"
"ford.briefing" = "Cross the river and find the stone."
```

For each key the game reads the first non-empty text in its own language,
then in the other language. A key with only empty strings has empty text.

The second game keeps a mission's texts in one file,
`files/en/main/text/mission<M>.txt` (and `files/ru/...`), where `<M>` is the
mission number. The file is split by lines that start with `#`: `#briefing`,
`#subobjective1` and on, `#event1` and on (the message of that number) and
`#failure2` and on (the text of that loss reason). Line ends may be CR LF or
bare line feeds. Write the section names in lower
case and in numeric order, so that `#event1` comes before `#event10`. A page of
a message starts with a tag, `<part=1>` or, with a speaker, `<part=1 npc=N>`.

```
#briefing
Light the three fires.
#subobjective1
Light the first fire.
#event1
<part=1>
The first fire is burning.
<part=2>
Two more.
```

## Missions

`data/missions.toml` holds `[[mission]]` tables. A guest mission
(`kind = "guest"`, the default) adds one mission played after a campaign
mission is won and before the town that win opens, or after another guest
mission is won (see Chains). A row without `party` or `guest` is played by
the main party. While a guest party plays, the main party waits: it is kept as
the town SAV of that moment and comes back through the town LOAD when the
guest party wins the last mission of the chain. A replacing mission
(`kind = "replace"`) plays a campaign mission of the install on the mod's
map. A campaign row (`kind = "campaign"`) sets its successor or party and may
add a mission; see Campaign flow below.

| key | value |
|---|---|
| `kind` | optional; `"guest"` (default), `"replace"` or `"campaign"` |
| `key` | required; 1 to 32 of a-z, 0-9 and `_`, starting with a letter |
| `number` | required; the mission number the mission runs as, 1..65535; a `guest` row may not use a campaign number or one of the install's `scenario` container; a `replace` row must (see Replacing a campaign mission); a campaign row numbered 1 to 9 adds a side mission of chapter 0, offered in the first town the player reaches |
| `map` | the map file inside the mod folder (at most 1 MiB); optional for a campaign row of an installed mission |
| `texts` | optional; a folder inside the mod whose `*.txt` files (at most 4096) serve as the mission's `main/text/battle/m<number>/` files: `eventNN.txt`, `tipsNN.txt`, `briefmap.txt`, the world map's mission text, `units.txt`, the names of the map's placed units, and `structures.txt`, the names of its placed buildings. Write them in UTF-8; the game encodes each into the running install's bytes, so one folder reads right on the English and the Russian base. Typographic quotes, dashes, the ellipsis and the no-break space are written as their plain forms (`"`, `'`, `-`, `...`, a space); any other character the install has no byte for is dropped, and the map check names it when the editor saves into the mod. A file that is not valid UTF-8 is served byte for byte, as mods written before UTF-8 were; `units.txt` and `structures.txt` on a Russian second-game install follow the rule under "A building's window". A short install-encoded Russian file whose high bytes happen to form valid UTF-8 (CP866 `e2 a0 ac`) is read as UTF-8; whole sentences are not |
| `title`, `briefing` | optional; text keys of the mod's `text/<lang>/strings.toml`: the one store of the mission's title and of the briefing the in-game Task window shows, served as the mission's `title.txt` and `briefing.txt`. The mod window's Name and Briefing fields and the editor's X pages `title.txt` and `briefing.txt` of this mission's map read and write these keys, so an edit in one shows in the other and no page file is written for them. A `title.txt` or `briefing.txt` in the row's `texts` folder is kept for mods written before the keys: it is read, in the game and in X, only while the row has no key or the key has no text in either language; a row's key text always wins over it. In the first game the world map card gives the title 149 pixels, about 15 letters; a longer title is cut there and `-check` warns. The second game's map does not cut it |
| `after` | guest rows only, required; the mission whose win starts this mission: a campaign mission whose successor is a town (in the second game, any mission of the campaign), or a guest mission of the active mods |
| `party` | who plays the row: `"main"`, `"hero"`, one character key (`"npc22"`), a list of keys (`["npc22", "sellsword"]`) or an array of `{ character = "...", level = 1..4, weapon = "...", shield = "...", armour = ["...", ...], wear = ["..."], pack = ["..."] }` tables with optional `main_class` and `main_sex`, 1 to 8 members per starting hero (see Guest parties and Row gear). Without `party` or `guest` the main party plays the row. Every character plays from the registry of met characters (see The registry of met characters) |
| `guest` | an older form of `party = "npc<N>"` that still loads: a companion of the campaign (a town `AddHero` or a map handover) who plays the row; not with `party` |
| `chapter` | optional and ignored: an older row's return town; the join place follows from where the campaign meets the companion |
| `AutoGetMission` | campaign and replace rows only; the successor mission number; `-1` removes the automatic link; or a list of variants `[{ mission = 13, class = "fighter" }, { mission = 14, class = "mage" }]`, each `mission` with optional `class` and `sex`, the successor of the starting hero the variant admits (see Missions by starting hero) |
| `Payment` | campaign and replace rows only; optional payment to the main party on completion, 0..1000000 |
| `adjust` | Optional on any row. An array of changes in order, each optionally limited by `main_class` and `main_sex`, for example `[{ character = "npc23", body = ">=45", fire = "+5", fire_experience = "+5000", pack = ["..."], wear = ["..."] }]`. A fresh start applies statistics, skills, then skill experience up to the skill limit, then gear and documents. See Character adjustments and Row gear. |
| `gold` | optional, 0..1000000, default 0; the guest party's purse; refused on a row the main party plays, which keeps its own purse |
| `carry` | optional; only `"join"`: the companion joins, as he or she ended the chain, at the first later town that grants or map that hands him over |
| `class` | optional, a guest mission or a replacing mission; `"fighter"` or `"mage"`: the mission plays only when the starting hero is of that class (see Missions by starting hero) |
| `sex` | optional, a guest mission or a replacing mission; `"male"` or `"female"`: the mission plays only when the starting hero is of that sex |
| `report` | optional, a row with a `map`; the name of a dialogue file in the map's dialogue folder (`<stem>.dialogs/<name>.toml`, see Interactive dialogues) whose nodes offer no replies. The town plays it once after the mission's win (see Mission reports) |
| `report-place` | optional, only with `report`; `"tavern"` or `"inn"`: the room page the report plays in. Without it the report plays in the town's talk room: the tavern in the first game, the inn in the second. A room no town of the game has brings a warning, and the report never plays |
| `passage` | optional, first game; `"map"`, `"brief"` or `"none"`: how the win that opens the mission leads into it (see The road to a mission) The first mission New Game opens may use `"map"` too: the cross shows at its point, then it opens |
| `briefing-screen` | optional, first game. With `"none"` (default) the passage starts at once. With `"scroll"` the mission's scroll unrolls under the pointer on the world map. Click it or press Enter to start the passage. A text briefing ignores this setting (see The road to a mission) |
| `road-from` | optional, first game; a mission number, positive and other than the row's own: forces the road origin of the mission to that mission's point for the whole party, whatever the party members' locations say (see The road to a mission) |
| `route_color` | optional, both games; a palette name, `"road"`, `"red"`, `"blue"`, `"green"`, `"cyan"`, `"violet"`, `"orange"`, `"white"` or `"magenta"`: the colour of the road to the mission on the world map. No RGB value is read (see Road colours) |
| `map-point` | optional; the mission's world-map point, written as a town's `map-point` (see Towns): `{ object = n }`, `{ record = true }` or `{ point = [x, y], rect = [x, y, w, h] }`. It wins over the place the game gives the mission. To move a mission without a row for it, see Moving a mission on the world map |
| `off` | `true` switches off the mission of `number` another mod declares; the table then holds only `number`, `off` and `kind`. `false` in a whole mission row brings back the number an earlier mod switched off |

`{lang}` in `map` or `texts` becomes the language the game runs in (`en`,
`ru`). Missions merge by `number`: a mod that loads after another (its
`load-after` names that mod) replaces that mod's mission of the same number
as a whole, and the check names the override; without that order two mods
cannot declare one number. One mission follows one win for each starting
hero: two guest missions after one mission whose `class` and `sex` admit one
hero are refused at load, naming both files and lines. Every
member of a guest party comes back as he ended the mission, with what he
carries (see The registry of met characters); the guest party's purse and
payment stay behind. A SAVE inside a guest mission
names the mod and the mission; a LOAD without that mod refuses.

A map's own pages take priority: `<stem>.text/<lang>/`, then
`<stem>.text/` beside its ALM. The declared `texts` folder supplies missing
pages; a folder ending in `/en` or `/ru` also reads page files in its parent
as a fallback. Other files in that parent are ignored. A replacing campaign mission finally keeps the install's
page for a number the map and mod leave out. Priority applies per file. A page
name that none of these sources supplies for the install's language is taken
from the same folders of the other language (`en` or `ru`), in the same order;
the install's own page of that name still beats it.

The map editor's Save As copies every language folder and unlanguaged page
beside the new ALM into `<stem>.text/`. Changed workspace pages go into
`<stem>.text/<lang>/`. Both destinations must be new and outside the install,
even when the source has no pages. Saving an editor-owned package keeps its recorded
unlanguaged and other-language pages. Unchanged unlanguaged pages stay
unlanguaged. A page that exists only in the other language's folder shows in
the editor and in the game, and Save As and W keep it in that folder: only a
page changed in the workspace is written under the install's language.
Page storage does not change ALM or SAV layout.

One place rule puts a mission's files into a mod. The map lies at
`maps/<stem>.alm`, or `maps/<stem>.almx` when it holds the extended record;
`<stem>` is the source map's file name without its extension, `m<N>` for a
numbered name, `map` for a new map, with `-2`, `-3` and on added when the
name is taken. The pages lie beside it in `maps/<stem>.text/` and
`maps/<stem>.text/<lang>/`, the variables' numbers and names in
`maps/<stem>.variables`. The row names `map` and no `texts`. W's package
save, Add to a mod and F5 test play write by this rule; `cmd/modmission`
writes its per-language form, `maps/<lang>/m<N>.alm` with the pages in
`maps/<lang>/m<N>.text/<lang>/`.

A mod written in an older layout opens, checks, plays and packs as it
stands; `againrom -check` prints a warning for each old path. The older
layouts are `mission/map.alm` with `mission/text/`, Add's
`mission/map<N>/map.alm` with `mission/map<N>/text/`, and
`mission/{lang}/map.alm` with `mission/{lang}/text`. Its next save through W
moves each such row's map, labels and pages under the place rule and
rewrites the row's `map` and `texts` keys in place:

- The moved files keep their bytes and names. The pages of the old `texts`
  folder, and of its parent when the folder ends in a language, join the
  pages beside the map unless a page read before them holds the name.
- A per-language map keeps its language folder, `maps/{lang}/<stem>.alm`,
  and its `texts` key names the new pages folder.
- A map that holds the extended record but is named `.alm` is renamed `.almx`.
- A speaker record bound to a moved map names the map's new path.
- Old folders the move empties are removed. Every other file and key stays as
  written. Each language reads the same map and pages before and after.
- A row whose new file a held file already takes, and rows that share a map
  but not a `texts` folder, stay where they are.

A mod already in the tree, opened and saved without an edit, keeps its bytes.
F5 writes the moved layout only into its private copy. The move changes the
mod's content digest, as any edit does.

```toml
[[mission]]
key      = "prologue"
number   = 25
map      = "maps/{lang}/prologue.alm"
title    = "prologue.title"
briefing = "prologue.briefing"
after    = 20
party    = "npc22"
```

### Own numbers on a mod's maps

A mod's map names buildings, trees, decorations, items (armour, shields,
weapons, their material pairs and finished things, treasures and document
folders in sacks, script item
parameters, and second-game inn offers), the materials a mod adds and creatures
by the numbers their rows take when only that mod and the mods it `requires` (directly or through another;
`load-after` does not count) are on, as the editor writes them. With other mods
on, the game translates those numbers at load in one pass to the numbers those
rows take in the whole set; the file on disk does not change. With one mod or
none, nothing changes.

If a mod (or a mod it `requires`) edits or overrides a building, tree,
decoration, item, material or creature added by another mod without requiring
that mod, its maps are read
as written for the whole set and stay untranslated for every kind. The mod
that added the row still translates as usual, unless another mod outside its
`requires` set switches one of its added items off (an off item takes no code),
in which case its maps stay as written too. The mod warnings name the mod,
the map and the reason its numbers could not be translated. The warning
does not prevent play. The usual checks on the map and the mods still apply.

A save taken inside a mission by an older version of the game keeps the numbers
its saved world holds (its placed buildings keep drawing with the saved world's
classes); a new start of the mission gets the translated numbers.

### What works only in the first game

In the second game, use these forms instead.

- To change a town of the game, keep its ID and edit its map text, point,
  picture or rooms. Only the first game can switch off a town, and only there
  a town lists `missions`. Both games take a new town (see
  [A new town in the second game](#a-new-town-in-the-second-game)).
- Use `[[inn]]` in place of `[[tavern]]`, with `mission`, `once`, `order` and
  `lasts` as there; `stages` stands for `chapter` (see "Inn rows").
  Only the first game takes shop and school jobs.
- A `[[join]]` names a talk of the inn: `building = "inn"` with `talk` and
  `topic`. See "Campaign companions in the second game".
- `passage`, `road-from` and `briefing-screen` do nothing on any mission, and the check
  warns of each row that asks for a road, text screen or scroll. Write the map card in `briefing`.
- Leave out guest parties. See "Missions in the second game" for the
  warning on a replacement and the refusal on other rows.

### Campaign flow

A campaign row takes `key` and `number`. Without `map` it uses the install's
map. With `map` it replaces that map, or adds a side-numbered mission when
the install declares no such number. An added number must not be a multiple
of ten, must not occupy an installed map and must be reached by an automatic
link or handed out by a town row (below). Numbers 1 to 9 are side missions
of chapter 0: a campaign row of one plays like a side mission and is
offered in the first town the player reaches, through the town row that hands
it out, until it is won or its age ends it. It has no payment unless `Payment` sets one.

`AutoGetMission` uses the scenario registry's spelling. Winning the source
normally opens the target at once. In the first game, an open town can
intervene if the target has no valid point on the loaded world map
(see [Checking mission routes](#checking-mission-routes)). The target must be an installed
main mission above the current main mission, or a mission the mod adds
above it. Installed side missions are refused, even with their own row;
supporting them as automatic targets is open debt. The load checks the whole chain and the
retention of installed side missions; cycles, missing targets and backward
requests refuse launch with the file and line. The install's links remain
where no row overrides them. Removing a link (`AutoGetMission = -1`) runs
the normal completion and returns to the town with the next main mission
available. An added mission without a link does the same.

A town row can hand an added mission out instead of a link. (The second game's
row is `[[inn]]`; see Missions in the second game.) When a
`[[shop]]`, `[[school]]` or `[[tavern]]` row of the mods' `data/towns.toml`
names the added mission's number as its `mission`, the mission needs no
`AutoGetMission` into it. A row switched off with `off = true` and a talk
with `mission = 0` hand nothing out. The player takes the
mission in that building's chapter. With no link of its own it plays as a side
mission: its win returns to the town it was taken in, the chapter does not
advance, and the party its row names plays it. A mission with its own
`AutoGetMission` follows that link as before. A mission that another
mission's `AutoGetMission` reaches also plays as before, even when a town row
names it: the town row only offers it, and its win takes the ordinary route
(the town of the next main mission). The check refuses an added mission that
neither a link nor a town row reaches, naming file and line.

For example, the main party plays 10, then the added 11, then the install's
20. Winning 20 takes the install's normal route:

```toml
[[mission]]
kind = "campaign"
key = "first"
number = 10
AutoGetMission = 11

[[mission]]
kind = "campaign"
key = "detour"
number = 11
map = "maps/detour.alm"
texts = "maps/detour.text/{lang}"
AutoGetMission = 20
party = "main"
Payment = 75
```

The same links insert several missions into the chain: rows for 10
(`AutoGetMission = 11`), 11 (`= 12`) and 12 (`= 20`) play 10, 11, 12, 20.
While an inserted mission plays, the campaign stands on the main mission
before it: that chapter's town data, mercenary roster and records stay, and
an inserted mission pays only its own `Payment`. Without the mod the install's
link returns (10, 20). Switching 11 off while 10's row still links to it is
refused as a missing target; switch off or replace the link with it. The
editor's Graph page place field, and `set` with `kind` `campaign` and `move`
with `place` at `mod/missions/KEY`, write these rows (see `docs/mods/MAPEDIT-MCP.md`).

Campaign and replace rows default to the main party; `party = "main"` states
that explicitly. Either may instead set `party` to a character key or a list
of keys, or the array of tables a guest row takes. `gold` is that guest party's purse. A guest
party plays while the main party waits in a SAV. Its members come from the
registry of met characters and go back to it as they ended the mission (see
The registry of met characters); its purse and payment stay behind. Up to 64
records may wait; entering another guest mission at that limit is refused.
The campaign win then
completes for the waiting main party, including its payment, town, documents
and mercenary unlocks. The main party in an added mission keeps its loot,
experience and inventory through the ordinary campaign carry.
A mission lands the main party (the default) or the characters its `party`
or `guest` names, by every route into it. The companion catalog is read from
the install and the mods: every town `AddHero`, every mod tavern talk join and
every Hero placement a campaign map's script hands to the player (Brian, Rood
Glaen and the rest). A companion the party holds plays as its member. Another
one's record as he ended the mission waits in the save;
the first town from the one the mission returns to that grants him, or map
that hands him over, takes that record instead of the installed one. On such
a map his placement is built from the record (level, skills, worn and
carried items) where the map placed him, under the map's owner until its
script hands him over; the record waits until that map is won, so a mission
played again builds him from it again. There
is no return-town field: `chapter` is read and ignored. A guest who is no
companion of the campaign refuses the mod; a companion the campaign meets
nowhere after the mission loads with a warning, and his record joins nowhere.
The main party needs nothing at run time: a campaign or replace row without
`party` (or the older `guest`), or with `party = "main"`, plays as the install's mission.
A guest row (`after = N`) with `party = "main"` and no `gold` plays the main
party as mission N's win left it, with the town's purse; no SAV waits. Its
win carries the party home through the ordinary campaign carry (experience,
items, deaths, purse) and the party arrives in the town N's win opens, which
grants its companions, or goes on to the next link of the chain. A companion
link after it plays the companion while the party waits as the main link left
it; a main-party link after a companion link plays the party as the town of
the chain holds it, the companion's record joined if that town grants him.
The editor offers exactly these two landings; a `party` array of several
members or with the hero is no longer offered there, and a row already
written with one still loads and plays as before (no file is rewritten).

Campaign rows merge as whole missions by number, under the same `load-after`
rule as replacements. Combine a map, flow and party in one row of a mod.
The existing numbered-map form still replaces maps; use a row that names that
file to add flow or party data. `againrom -check` and the starter check print
one line for every campaign row, including payment-only and party-only rows.
For example: `mission 10 AutoGetMission = 11, party = main by mod "m",
declared at data/missions.toml:5` and `mission 20 Payment = 999, party = main
by mod "m", declared at data/missions.toml:1`.

SAVE and LOAD inside these missions use SAV and the same mod mark as other
mod state. An added mission occupies a selected child record beside the
current main record. Its successor is written through the campaign's
`autoGetMissionValue`. Guest state uses the existing guest record; the
internal waiting-party SAV may precede the first town. Existing `after`
chains keep their saved representation. No SAVX extension is needed for
these fields. Original-runtime compatibility of a side mission in an
automatic chain is Unknown (`DIV-4854`, `DIV-4856`).
The early town after removing the prologue link is also authored behaviour
(`DIV-4857`).

The map editor authors these flow and party fields on W's Campaign graph
page (see Map editor).

### Moving a mission on the world map

A `[[mission-point]]` table in `data/missions.toml` moves one mission on the
world map and changes nothing else: the mission keeps its map, texts, party,
payment and links. It works for every mission of the game and of a mod, in
both games. This file is a whole mod's `data/missions.toml`:

```toml
[[mission-point]]
number = 20
map-point = { point = [300, 210], rect = [290, 200, 20, 20] }
```

| key | value |
|---|---|
| `number` | required; the mission, 1..65535 |
| `map-point` | required; where it stands, written as in a mission row |

- A file holds one table per mission. A mission whose `[[mission]]` row in the
  same file states a `map-point` takes no table.
- The roads to and from the mission, its cross, its scroll or flag and the mark
  of a won mission go with it. Other missions on the same place stay there.
- When several mods move one mission, the last one in load order gives the
  point, by a table or by a row. `load-after` is not needed, and the check names
  each override.
- A table for a mission that neither the game nor an enabled mod has moves
  nothing, and the check says so. In the first game it also warns of an
  `object` or a `record` the world map does not have.
- A mod that holds only such tables changes no save: a game saved with it opens
  without it, and the party stands where the game itself places the mission.
- In the second game `{ object = n }` is refused.

The World map page of the mod window writes these tables: drag a mission, or
choose it and click the map. The point goes into the mission's row when the row
adds the mission or states a `map-point` already. Return to the game's place
takes the point away.

### Missions in the second game

The second game reads the same `[[mission]]` rows. Its campaign is a list of
places on the world map, and a win adds places to it. A mod's mission becomes
such a place. The rows hold with these differences:

- `number` is 1 to 127. The game keeps a win for no higher number.
- `after` names any mission of the campaign, or another mission with `after`.
  The win of that mission puts the added mission on the world map beside the
  places the game opens itself. Where no town is open after the win, as after
  mission 10, the added mission opens at once and the game's own next mission
  follows its win. An open town of a mod counts as a town here.
- `AutoGetMission` opens its target at once, also where the win opens a town.
  The places the game opens itself stay on the map. `-1` leaves the game's
  own places as they are.
- The main party plays the mission. Omit `party` and `guest`, or write
  `party = "main"`. A guest party on a row with `after` or of kind
  `campaign` stops launch. See Character adjustments for `adjust`.
- On a `replace` row the main party still plays. The game ignores a guest
  party and its `gold`, and `-check` reports the change
  (`DIV-7212`).
- `map-point` takes the `{ point, rect }` form, or `{ record = true }` for a
  mission the map already holds. It moves a mission of the game too, in a row
  or in a `[[mission-point]]` table. An added mission without it stands beside
  the mission it plays after. Give two missions that stand on the map together a
  point each.
- The map card shows the row's `title` and `briefing`. A `title.txt` and
  `briefmap.txt` in the row's `texts` folder serve while the row has no key.
- An `[[inn]]` row hands out the added campaign mission it names:
  `mission = "<key>"`, the key of the mission row, or its number. Give the row
  a `talk` dialogue or supply its town text section. A taken mission stays on
  the map until it is won, or for the row's `lasts`.
- A mod dialogue quotes the mission's `Payment`. The first win pays it
  once, including after loading a town save. A repeat win pays nothing.
- A win that ends the campaign opens no mission.

A mission a mod added may be abandoned as any other. While one stands on the
map, or runs, the game saves as `.savx`: the original's file cannot hold a place its
map does not list (`DIV-7126`).

`-check -mission <n>` prints what the win of mission n opens: a mission, or the
places on the world map.

### Chains

A guest mission whose `after` is another guest mission plays when that one
is won, with no town between, as the campaign's `AutoGetMission` opens the
next mission after missions 10 and 20 (REG-SCN-063, SAV-1329). The missions
make one chain of any length; the first plays after a campaign mission, and
the chain ends in the town that campaign mission's win opens, where the
waiting party comes back when the last mission is won (DIV-4001). A member
a mission's party names again comes as he or she ended the previous mission;
the others come from the registry of met characters, the waiting party and
the records waiting before the chain included. Each won mission records
its members there, one record per character, the newer replacing the older.
A cycle (`after` naming a later
link of the same chain) or a missing link (`after` naming neither a campaign
mission nor a guest mission) is refused at load with the file and the line.
A SAVE in any mission of the chain keeps the mod, the mission, the party the
mission began with and the waiting party; a LOAD continues the chain.

```toml
[[mission]]
key     = "first"
number  = 25
map     = "maps/first.alm"
after   = 20
party   = "npc22"

[[mission]]
key    = "second"
number = 26
map    = "maps/second.alm"
after  = 25
gold   = 100
party  = [{ character = "npc22" }, { character = "sellsword", level = 2, weapon = "Iron Short Sword", armour = ["Hard Leather Mail"] }]
```

### Checking mission routes

`againrom -check` reports the wins a mod adds, replaces or links. The editor shows the same routes on
the Campaign graph page and the same findings in the mod window. The assistant's read-only `check`
accepts `at = "mod/missions"` or `at = "mod/missions/KEY"` for one mission. Use `verbose = true` for the list.
Each line groups the starting heroes who get the same destination. A return to the current town
after winning its main mission reads `town`.

For example, after a win of 30 the party can wait while a guest plays 33. If 34 and 35 both have
`after = 33`, with `class = "fighter"` and `class = "mage"` respectively, the waiting hero chooses the link.
Without a point, 34 with `passage = "map"` or just `road-from` opens with a text briefing and no road.
The check explains how to add the point. If 33 has a party array, starting it by number returns the
party to town after the win. The route for 33 notes this difference from campaign play.

In the first game, once the town is open, an automatic link to a mission with no valid point on the
loaded world map can lead back to town. The campaign graph then draws no arrow between the two
missions: the linked one stands with the town that offers it, and where that is another town an
arrow leads into it. The mission's fields still name the linked mission. The check reports the file
and line of the broken link.
It follows missions available at the gate as well as those offered in buildings. With `-mission N`,
the check still reports on mission N when a link elsewhere fails.
Set `map-point` on the destination or change `AutoGetMission`. Check `after`, `class` and `sex` if no
hero reaching a guest mission can take its next link. A broken link fails the check. A mission no
starting hero reaches gets a warning.

The walk assumes successful wins and party transfers. It cannot tell whether a script ever wins,
a companion survives, a dialogue happens or a condition on a global becomes true. In the first game,
when a tavern, shop or school gives a mission only under a companion or a global condition, the check
warns and names the condition. In the second game it uses the same scenario stage and available
places as the single-mission check. Play can change the scenario bank. The walk does not load a saved
campaign or play the maps.

### The road to a mission

In the first game a win that opens the next mission with no town between
leads into it by a passage (DIV-6037, DIV-6730). Every party member, the
hero and each companion, has a world-map place: a mission by its number or
a town by its ID (DIV-6730). A new campaign has none. A party's own win of
mission n sets the place of each member of the party that played it to
mission n when mission n has a world-map point; a won mission without one
moves no one. This holds for the main party too, so a companion in the main
party follows it. A join sets the joining companion's place to the town
(DIV-6730). A leave changes nothing. A row's `road-from` forces the origin
of its mission to the named mission's point for the whole party, whatever
the places say (DIV-6731). The editor's World map page sets it (Road starts
at).

The road is walked by the party that plays the next mission, its row's
`party` (the main party without one). The main party's road is unchanged:
it walks from the point of the last mission with a point it won on the line
of wins that opened one another, else from where it stands, as the
installed campaign does. For a companion party, a guest link's
next link walks from the won mission; otherwise its origins are the distinct
places of its members that have a point, ordered by kind and then ID. A
member without a place adds no origin, and a place another party reached
is not its own. A party with no origin to leave from gets the destination
cross alone, as before. Several distinct origins draw several roads to the
mission's point at the same time; the party flag starts at the first origin,
and arrival is decided by the first road as before (DIV-6730).

`passage` chooses what the player sees:

| value | the player sees |
|---|---|
| `map` | the world map with the road from the party's point to the mission's point; arrival opens the mission. When the party has no point to leave from (a companion party's first mission) and the mission has a point, only the destination cross plays at the mission's point: no road, no party move |
| `brief` | the older black-screen form of the briefing: a black screen with the mission's title and world-map text centred, standing in for the road (the row's `title` and `briefing`, else `title.txt` and `briefmap.txt` of the row's `texts` or the install's, else `Mission <n>`); no map; a click anywhere, or Enter, opens the mission |
| `none` | the mission opens at once |

For every passage (road, cross, scroll or text), the world map holds only
the destination mission's scroll. It holds no town scroll. When the player
opens the town gate, the map still lists all offers.

`briefing-screen` is read with `passage`. `"none"` (default) plays the passage
as above. `"scroll"` first shows the mission flag on the world map.
Point to the mission's scroll at the top to read its title
and the row's `briefing` text (else the texts' briefmap). The map waits without
a time limit. On any open scroll in the first game, use the wheel or Up and
Down to read long text. An ellipsis (`...`) marks more text.

Click the mission's scroll, rolled up or open, or press Enter to start the
passage. Clicking elsewhere does nothing. The mission's scroll
stays in place during travel. The party shield appears at the
start of a road. It stays hidden during the briefing
and when only the destination cross plays. With `passage = "none"` the click
opens the mission at once and sets the world map's home position to its point,
as arrival by road does. `passage = "brief"` ignores the scroll setting.

In a new game the opening film plays once before the passage. A row for
mission 10 with `passage = "map"` shows the cross at the mission point.
The party has no point to leave from. With `passage = "brief"` the first
mission opens directly. Without `passage` it also opens directly unless the
row sets `briefing-screen = "scroll"`. In that case clicking the scroll
opens the mission built for the generated hero. No SAV is offered during
the passage.

Set both keys on the mod window's World map page. In Test path, click the
scroll or press Start to play the passage.

The page follows the starting hero's class and sex, including where each
companion last travelled. When routes differ, it names the heroes for each
route. The map and Test path show the first route listed.

```toml
[[mission]]
key = "start"
kind = "replace"
number = 10
passage = "map"
briefing-screen = "scroll"
briefing = "start.briefing"
```

Without `passage`, the road shows when the party has a point to walk from
and the mission has a point (the one a mod gives it, else the game's);
the cross alone shows when only the mission has a point and its party has
none to leave from, also for a `campaign` row the win's `AutoGetMission`
reaches; otherwise a mission a mod's row names shows `brief`,
and an installed mission no row names opens at once, as before. A
`campaign` or `replace` row the won mission's `AutoGetMission` reaches
starts as an installed mission does, as 20 starts after 10: the road when
both ends have one, the cross alone when only the mission has a point, else
it opens at once, with no text screen. `map` for a mission with no point shows `brief`. A SAVE is refused
while a passage leads into a guest link, which the win has already begun.

For example, 11 and 12 between 10 and 20: the win of 10 shows the cross alone at 11's point
(its party has no point to leave from),
the win of 11 shows the cross alone at 12's point (party npc23 has won
no point of its own; npc22's point is not its own), and the win of 12
walks the main party from 10's point to 20, the road the installed campaign
shows:

```toml
[[mission]]
kind = "campaign"
key = "first"
number = 10
AutoGetMission = 11

[[mission]]
kind = "campaign"
key = "east"
number = 11
map = "maps/east.alm"
AutoGetMission = 12
party = "npc22"
map-point = { point = [300, 210], rect = [290, 200, 20, 20] }

[[mission]]
kind = "campaign"
key = "west"
number = 12
map = "maps/west.alm"
AutoGetMission = 20
party = "npc23"
map-point = { object = 4 }
```

Had npc23 won an earlier mission 5 with a point, the line of wins that
opened 12 holds no point of its own, so the win of 11 walks npc23 across
the town from 5's point, its last won mission with a point anywhere in the
campaign, to 12's point.

### Road colours

Each party's road on the world map has its colour (DIV-6098), in both
games. The main party's road is drawn as the install draws it. A road
another party walks, a row's `party` of companions, takes one colour of the
palette chosen by the party's member keys, so one party keeps one colour in
every mission and after LOAD. A row's `route_color` overrides that colour
for the road to its mission; the destination cross takes the same colour,
also when it plays alone. The colour tints the install's route ball and
cross by their brightness: the brightest pixel draws the palette colour.

| name | colour (R, G, B) |
|---|---|
| `road` | the install's own road, untinted |
| `red` | 232, 48, 40 |
| `blue` | 48, 104, 240 |
| `green` | 40, 184, 64 |
| `cyan` | 40, 204, 224 |
| `violet` | 152, 72, 232 |
| `orange` | 248, 140, 24 |
| `white` | 250, 250, 250 |
| `magenta` | 232, 56, 192 |

A party's own colour is one of the eight after `road`: the 32-bit FNV-1a
hash of its keys (`npc22`, or the members' keys in name order joined by
commas) modulo 8, in the table's order. Two parties can share a colour; a
row's `route_color` separates them. Any other value is refused by
`againrom -check` and at launch, naming the mod, the file and the line. The
mod window's Maps page offers the field as Road colour: Auto (no
`route_color`) or a palette name.

```toml
[[mission]]
kind = "campaign"
key = "east"
number = 11
map = "maps/east.alm"
party = "npc22"
route_color = "orange"
```

### Mission reports

A row's `report` names a dialogue of its own map. After the mission's win the
report waits; the next entry to the talk room the row names plays it once,
without loading a map. Its pages are the dialogue's nodes from the first,
following `next`. Each page shows the node's text in the running language,
including its hero variants, and a node with `speaker` shows that NPC's face.
The town marks the report played as it opens. The waiting and played marks are
saved with the mod's campaign state, so a LOAD neither plays a played report
again nor loses a waiting one. A report whose mod is not active waits. A
dialogue whose shown node offers replies is refused at load with its file and
line. A row without `report` behaves as before. The map editor's Maps page
picks the report from the map's dialogues by name; None removes it
(`DIV-5771`). A node's `voice` plays while its page shows (see Interactive
dialogues). When the tavern or inn where the report plays offers a talk row
for the mission at the current stage, counted as if the mission were not yet
won, the report shows the first such row's NPC as its giver; a row of another
town or stage does not count. A page naming no
`speaker` shows the giver's face, and the first game's tavern draws the
giver's figure as its talk does (`DIV-5799`).

```toml
[[mission]]
kind   = "replace"
key    = "mill"
number = 10
map    = "maps/mill.almx"
report = "debrief"
```

### Missions by starting hero

`class` and `sex` choose a guest mission by the starting hero the player
made: a fighter or a mage, male or female. A mission that names neither
plays for every hero; one that names one plays for the two heroes of that
class or sex; one that names both plays for one hero. Several guest missions
may follow one win when no hero is admitted by two of them; each has its own
`number`, map and texts. When the win comes, the hero's own mission opens.
A hero no mission admits goes on to the town as if no mod mission followed
the win. Two missions that admit one hero are refused at load with both
files and lines and the hero they share, for example "a mission already
plays after mission 20 for a female fighter at line 1". A later link of a
chain is chosen by the starting hero of the waiting party, not by the guest.
A SAVE inside any of the missions names that mission, so a LOAD plays the
same map; the town SAV after its win keeps that mission's guest. A replacing
mission plays for every hero unless it names `class` or `sex`: then the mod's map opens for a starting hero of that class and sex, and any other hero plays the install's map. Such a row holds only `kind`, `key`, `number`, `map`, `class`, `sex` and `party = "main"`, and one row holds a number. Its map folder carries no pages or dialogues: the pages of a mission are read by its number for every hero, so a row with them is refused at load with its file and line. A town offer row takes the same two keys, and the mod window's mission and offer forms show both.

```toml
[[mission]]
key     = "fighter"
number  = 25
map     = "maps/fighter.alm"
after   = 20
party   = "npc22"
class   = "fighter"

[[mission]]
key     = "mage_male"
number  = 27
map     = "maps/mage_male.alm"
after   = 20
party   = "npc22"
class   = "mage"
sex     = "male"

[[mission]]
key     = "mage_female"
number  = 28
map     = "maps/mage_female.alm"
after   = 20
party   = "npc22"
class   = "mage"
sex     = "female"
```

A `campaign` or `replace` row's `AutoGetMission` chooses its successor by
the starting hero in the same words. Instead of a number it takes a list of
variants, each a `mission` with optional `class` and `sex`; a variant that
names neither is the default and admits every hero no other variant admits.
The win opens the variant of the starting hero with no town between, and the
mission it opens is an ordinary campaign mission with its own `Payment` and
`AutoGetMission`. A list in which two variants admit one hero, or which
leaves a hero with no variant and holds no default, is refused at load with
its file and line. The chain checks (unknown missions, installed side
missions, cycles, a link back to the current main mission) run on every
hero's chain. A SAVE inside the chosen mission loads that mission. The mod
window's mission form shows the list as one row a variant (mission, class,
sex); its Add makes a number one variant a class.

```toml
[[mission]]
kind = "campaign"
key = "fork"
number = 12
map = "maps/fork.alm"
AutoGetMission = [
  { mission = 13, class = "fighter" },
  { mission = 14, class = "mage" },
]
```

Both games offer these checks on extended maps (`.almx`).

| node | kind | slots | effect |
|---|---|---|---|
| Starting hero class | check | class | writes 1 for the chosen class, else 0 |
| Starting hero sex | check | sex | writes 1 for the chosen sex, else 0 |

Class takes 0 for fighter and 1 for mage. Sex takes 0 for male and 1 for
female. Both checks read the starting hero marked in the party. In the
second game the campaign bank supplies the hero's class and sex. Without
a starting hero both checks write 0. The trigger wizard offers both under
Hero. In MCP, `add` at `Trigger` takes `c.heroclass` or `c.herosex` and
`read` lists the parameter's `choices`.

### Guest parties

A row names who plays it in one field, `party`, in three forms:

```toml
party = "main"                  # the main party, as it stands
party = "npc22"                 # one character of the catalog
party = ["npc22", "sellsword"]  # several characters; the first leads
```

`party = "hero"` is the main hero alone, as he stands; a list holds it once,
as in `["hero", "npc22"]`. `main` and `hero` are words of `party`, so a
`[[character]]` key may be neither. A list of one key plays as the string
form. Each key is `npc<n>` or a mod character. A character the party has met
plays as he stands in the registry of met characters (see below); one met
nowhere yet is built as the array of tables below builds him, with the
character's own level and gear. A row without `party` or `guest` plays the
main party, and the map editor's new row after a win starts with it.

Each member table can specify `main_class = "fighter"` or `"mage"` and
`main_sex = "male"` or `"female"`. Both refer to the campaign's starting
hero, even while that hero waits. Omit either key to allow both values.
The first matching member leads and the others follow in file order.
For example, `party = [{ character = "npc22", main_class = "mage" }, { hero = true }]`
puts the companion first for a mage. A fighter plays alone.

At launch and with `-check`, each starting hero allowed by the mission's
`class` and `sex` must have one to eight distinct members. A character can
appear in several tables if at most one matches each allowed hero. The
rule that the hero enters a chain at its first link applies separately
to each starting hero. On Maps, Main hero class and Main hero sex start
with Any. The editor writes plain keys when all members need only a key.

Network sessions start a loose map without a campaign mission row, so
neither `party` nor `adjust` applies.

The array of tables takes more per member (`level`, the gear keys of Row
gear, `hero = true` and the rows below). The older `guest = 22`, with
`chapter` and `carry`, still loads and plays as before; the editor and the
MCP tools no longer write it, and a row of it that is not edited stays as
written.

In the first game a guest party can name record `n` of `npc.reg` as `npc<n>`
or a mod's `[[character]]` by its key in `data/characters.toml`. The first
member leads. Each member uses the town companion builder (DIV-4002).

Every installed catalog record can be named, including `npc1`, `npc31` and
`npc100`. A record without `DataBinID` has no installed party template. It
uses a stated default (DIV-4003): the `PC_Danath`, `PC_Naira`, `PC_Fergard`
or `PC_Reniesta` family selected by its `Female` and `Mage` flags, with an
absent flag meaning male or fighter. Its level picks the family tier (the
bare name for level 1, `_2` to `_4` for later levels), by default the band
of the chain's town. Statistics, skills and equipment come
from that row; the declaration's equipment replaces its cells. A human
figure keeps the record's face; a flat portrait uses the row's human face
and body. Its name is the record's `Name`, else its installed NPC name,
else its catalog key. This default does not create a playable creature.

- `level` 1 to 4 picks the row of the level's band. A composed `npc.reg`
  record takes the row of the band of mission `(level - 1) * 40`
  (HERO-JOIN-120); a mod character whose row is a family takes
  `<family>_<level>`. Without `level`, a composed record takes the row the
  chain's town grants and a family takes the band of that town's chapter.
  An `npc.reg` record with one row, or a mod character with one row that is
  no tier of a family, takes no `level`.
- A member's name follows his record. A composed record (`npc22` to `npc24`
  of the first game) is the archetype row its flags choose for the starting
  hero's class and sex, and plays under that archetype's name: beside a male
  fighter `npc22` is Reniesta, beside a female fighter Fergard. A record
  that is one definition row is one person and plays under the record's own
  name, its `Name`, else its installed NPC name: `npc25` is Brian and
  `npc26` Rood Glaen beside every hero, not the archetype of their class
  and sex.
- The gear keys (see Row gear) dress him: the member is built from his row
  with the cells `weapon`, `shield` and `armour` name in place of the
  row's, then wears `wear` and takes `pack`.
- `hero = true` in place of `character` is the player's own hero as he
  stands: the hero character generation made, or the hero the link before
  brought. The hero takes no `level` and no gear key, and a
  party names him once. A mission after another in a chain names the hero
  only when the mission before it does.
- `skills = 100` opens the mission with every skill of the member at the
  rules' skill cap, with the experience the school asks for that level. No
  other value is taken. A cap below 100 gives the cap.
- `spells = "all"` opens the mission with every spell the member can learn
  in his book: each spell goes through the game's one read of a spell book,
  so a fighter, or a spell no book of the game teaches, gains nothing. No
  other value is taken.
- `gear = "best"` opens the mission with the member in the best gear the
  item tables hold for his class. A fighter wears the crystal pieces with the
  most protection in every armour slot but the head, and holds the crystal
  two-handed sword. A mage wears, in every armour slot, the piece with the
  most protection that a mage may wear, holds a staff that casts Prismatic
  Spray at 100, and carries a staff that casts Stone Curse at 100. Every worn
  piece and the sword adds Strength +3. A member who is not a mage is a
  fighter here. A table that lacks an item or spell refuses the mission. No
  other value is taken.

```toml
party = [
    { hero = true, skills = 100, spells = "all" },
    { character = "npc22", spells = "all" },
    { character = "npc23", level = 2 },
]
```

A mod's own mission with a `party` array also starts by its number
(`-mission <n>`) with no won mission before it. Character generation makes
the hero where available. Otherwise the base supplies the default hero.
The array builds the party. A win brings the hero alone to the campaign's
first town. A mission that names `class` or `sex` starts this way only
for a hero of that kind; for another hero the start is refused in a line
that names both.

### Character definitions

The Characters page writes `data/characters.toml`. A `[[character]]`
with `key` adds a catalog character. Use 1 to 32 lowercase Latin letters,
digits or underscores starting with a letter. The game reserves `main`,
`hero` and `npc` followed by digits. The other fields are `row` (a definition
row or a family of tier rows), `name` (a text key for 1 to 40 characters)
and `face` (1..127).
`off = true`, alone with `key`, switches a mod's character off; `off = false`, alone or with
other keys, brings back one an earlier mod switched off. Characters
merge by `key` the way missions merge by `number`. A `[[character]]` table
with `target` edits definition rows as before. Every operation applies in
load order, including family and individual-row edits that overlap. No
`load-after` is required for target edits: a later `kind` replaces the
earlier face with its own, then its explicit `face` applies if present.

A `target` table is also a unit template, the values a kind of unit has when
placed. Its target is a person's definition row or a creature's (a Units row;
a creature row takes no `name`, `kind`, `face` or `strip`). It takes `body`,
`reaction`, `mind` and `spirit` (1 to 100), `weapon` and `shield` (an item
name; `""` empties the cell), `armour` (an array of up to eight item names that
replaces all eight armour cells), `pack` (an array of item names put in the
bag) and `gold` (1 to 1000000). An item name is one of the game's or one the
mod adds (see "Item names with magic and bonuses"); the check refuses any other,
and a spell or bonus in its braces that the running game does not have. A
statistic, weapon, shield, armour piece or bag item replaces or adds
to that of the definition rows, so every unit of them on the mod's maps plays
with it; a creature wears its armour and carries its bag, but its fighting
values come from its row and weapon alone. `gold` is written into the unit's
own loot record when the editor places a unit of those rows on a map; a unit
already on a map keeps its gold. The Characters page shows these rows under a
game character it changes. In the editor, 0 or "Choose..." leaves the
game's value. A person's `target` row also accepts `strip`, a nonempty
list of distinct groups from `"weapon"`, `"shield"` and `"armour"`.
For example, `strip = ["armour"]` removes armour and jewellery.

```toml
[[character]]
key  = "sellsword"
row  = "NPC06"
name = "character.sellsword"
```

### Campaign companions in the second game

An `[[inn]]` talk can wait for Iglez or Dina. The English game shows
Iglez as Igles. This talk appears while he is in the party.

```toml
when = [{ companion = "npc22", in = "party" }]
```

Use `in = "met"` to check the registry of met characters instead.
See Character adjustments for the companion keys. A hire gets no key
from joining. Conditions do not recruit anyone; a `[[join]]` does.
The inn seat takes a number such as `npc = 22`. For `speaker`, use a mod
speaker number. See [Lantern Port](examples/kaarg/).

The campaign brings its two companions itself (`DIV-4186`):

| companion | `chapter` | when he or she comes |
|---|---|---|
| 22, Iglez | 30 | at the end of his talk on topic 30 |
| 22, Iglez | 40 | on entering the inn |
| 22, Iglez | 60 | on entering the inn of town 2 while his talk on topic 62 stands |
| 23, Dina | 50 | on leaving mission 40, or on entering the inn at stage 50 |

A `[[join]]` row in `data/companions.toml` with one of these pairs takes the
place of that coming (`DIV-8019`). A row with another chapter, 10 to 110 by
tens, is one more coming. A pair with `off = true` alone cancels the
campaign's own coming. The other comings stay, so cancel each one you do not
want. A cancelled coming changes nothing else: the talk of stage 30 still gives
its mission and its hire.

In this example Iglez joins only when the player asks him at stage 40.
Copy [Ask Iglez](examples/ask-iglez/) to `mods/ask-iglez/`.
`data/companions.toml`:

```toml
# Iglez joins at stage 40, at his talk on topic 140.
[[join]]
key = "asked"
companion = 22
chapter = 40
building = "inn"
talk = 22
topic = 140

# The campaign no longer brings him at stages 30 and 60.
[[join]]
companion = 22
chapter = 30
off = true

[[join]]
companion = 22
chapter = 60
off = true
```

`data/globals.toml`:

```toml
# 1 once Iglez has said yes.
[[global]]
id = 1
name = "iglez_asked"
```

`data/towns.toml`:

```toml
[[inn]]
topic = 140
npc = 22
kind = 0
stages = [40]
talk = "ask"
when = [{ global = 1, value = 0 }]
```

`dialogs/ask.toml`:

```toml
[[node]]
id = 1
en = "The road is long, and I am tired of this inn. Shall I come with you?"
ru = "Дорога дальняя, а на постоялом дворе мне надоело. Взять меня с собой?"

[[reply]]
en = "Come with us."
ru = "Идем с нами."
take = true
set = [{ global = 1, value = 1 }]

[[reply]]
en = "Not now."
ru = "Не сейчас."
```

- `talk` is the `npc` of the inn row and `topic` its topic. For a row with
  `mission`, the topic is the mission's number.
- He joins when the talk ends, or at its `take` reply if it has one. The talk
  brings him at every stage it stands in.
- After a refusal nobody joins. The talk stays for the next visit unless its
  row says `once = true`.
- The accepting reply sets global 1, and `when` shows the talk only while the
  global is 0. Without them the talk would ask again after he has joined.
- He joins once. A companion in the party or a dead one is not added again.
- The game refuses the mod and names the line for a companion other than 22 or
  23, a chapter that is no stage, a talk the inn does not offer at that chapter,
  `building = "tavern"`, and `off` for a pair neither the campaign nor a mod has.
- The join stores nothing new in a save. It opens with or without the mod, and a companion
  who has joined stays.

### Joining at a tavern

In the first game, `data/companions.toml` can delay a town's companion
grant until a tavern conversation opens. This row on the Characters page
keeps companion 22 waiting in chapter 30 until the player opens talk 22.

```toml
[[join]]
key = "plagat_mage"
companion = 22
chapter = 30
building = "tavern"
talk = 22
```

The pair `chapter` and `companion` identifies the condition. Both numbers
and `talk` take 1..65535. The chapter must grant that companion and list
that conversation. A new condition needs a unique `key` in the file
(same spelling rules as a setting), `building = "tavern"` and `talk`.
To disable a condition use the pair with `off = true` alone.
In this game leave `topic` out; it names a talk of the second game's inn.

Without replies the companion joins when the talk opens. To ask the player
first, give a `[[tavern]]` row of that talker a `talk` with a `take = true`
reply: the companion joins at that reply, and another reply brings nobody.
The row needs no mission.

```toml
# data/towns.toml
[[tavern]]
chapter = 30
npc = 22
talk = "ask"
```

```toml
# dialogs/ask.toml
[[node]]
id = 1
en = "Shall I come with you?"

[[reply]]
en = "Come with us."
take = true

[[reply]]
en = "Not now."
```

### The registry of met characters

The game keeps one registry of the characters the party has met, one entry
per catalog key (`npc<n>`, a mod character's key, the hero): the members of
the party, and a waiting record of each character who won a mission away
from it. Every route into a mission lands its players from the registry the
same way: after a win, by the campaign's automatic link, and a tavern, shop
or school hand-out started from the world map.

- A row without `party` or `guest` plays the main party.
- A character the party holds plays as the party's member, with his gear
  and state, while the party waits.
- A character with a waiting record plays from that record.
- A character met nowhere yet is built from the catalog and enters the
  registry when his mission is won.

A row's `skills`, `spells` and `gear` go to a character built for that
row: one met nowhere yet, or every member at a new game's start. A met
character plays as he stands.

After the win each member's state goes back where he came from: the party
member, or his waiting record. A party companion who fell in a mission he
played away from the party and that was still won does not come back: he
leaves the party, as a companion who falls in a campaign mission does. The
hero always comes back. In every mission the final death of the
hero or of any companion in the party, a mod's own companion included, loses
the mission: at health -10 or below, when Heal can no longer raise him. A
hired soldier's death does not, nor that of a companion the story has given
to another side. A waiting record joins the party where the
campaign next meets him: a town's grant, a mod's tavern talk
(`data/companions.toml`), a map's handover, or the party he left when it
comes back. At most 64 records wait. A SAVE keeps them in the save's mod
record; a save without a mod is written as before.

The map editor's join line, the load check and the game's join read one
companion catalog: the towns' grants, the mods' talk joins and the maps'
handovers.

A map may place a companion: in the first game a unit with the npc flag on
a Hero record (`npc<n>`), in the second a person whose Humans row has the
server id of a join row (10220 for 22, 10230 for 23). How he enters:

- Met before, with a waiting record: he enters with that record's gear,
  statistics, level, experience and spells. The map sets his health, mana,
  unit number, owner and group, so the map's triggers on his number
  and its speakers find him as that companion. A handover on that map joins
  that one record; no second record is made.
- In the party that plays the map: the map's unit does not enter. The party
  member is that person, and the unit's number is his for the triggers and
  the speakers, also after a SAVE and LOAD.
- Never met: he enters with the map's values, as the map places him.
- In the party while it waits and a guest party plays the map: he enters from
  his record in that party, as one met before.

On a map a guest party plays, a companion who entered from a record, in the
waiting party or with a waiting record, takes home what he ended the mission
with, whoever owned him there. If he fell for good (health -10 or below), he is
dead: he leaves the party, his record ends and no town grants him again. A body
Heal can still raise comes home, as a party member's does. A SAVE inside the
mission keeps who he is.

On a map the main party plays, a companion with a waiting record who survives
and does not join keeps his record as he entered; what he gains or loses there
does not change it. If he fell for good on a mod's map, his record ends.

Place a companion once on a map. Placed twice, two units stand there with the
same things; after a mission of a guest party he goes home as the unit placed
first, and if either fell for good he is dead.

To find the definition row of a unit on a map, list the map with
`againrom.exe --editor -map <map> -check`, take the number of a `Unit` line,
and draw its window with `--editor -map <map> -select Unit:<n> -snapshot
unit.png`. The window names who the unit is, which is a Humans row for a person
and a Units row for a creature, and for a person it also prints
`definition: Humans row <number>, <name>`. That name is the `target`. A name
also covers its family of tier rows: `<name>` matches the rows `<name>_1`,
`<name>_2` and so on when no row is named `<name>`. The mod window's Characters
page lists the names to choose from.

### Character adjustments

A character can have several tables. Each may specify `main_class` and
`main_sex` with the same meanings as in a party member table. The game
applies every matching table in file order to the result of the previous
one. Two bonuses of `"+5"` and `"+10"` give 15 more within the limit, and
both packs contribute their items. A character with no match keeps
everything unchanged. A character may have only one table for the same
pair of conditions, including omitted conditions.

```toml
adjust = [
  { character = "npc24", mind = "+1" },
  { character = "npc24", main_class = "fighter", fire = "+25", wear = ["Rare Mithrill Ring"] },
  { character = "npc24", main_class = "mage", blade = "+28", wear = ["Adamantium Plate Cuirass"] },
  { hero = true, main_sex = "female", pack = ["Rare Mithrill Amulet"] },
]
```

A row's `adjust` changes characters when the mission starts fresh: once at
the start, never again when a save of the mission loads. The change is
permanent: he leaves the mission with it. Each table names one character,
by `character` (a catalog key: `npc<n>` or a mod character's key) or
`hero = true` (the main hero), and any of:

- `body`, `reaction`, `mind`, `spirit`: a statistic;
- The five skills are `blade`, `axe`, `bludgeon`, `pike`, `shooting`. A mage
  calls them `fire`, `water`, `air`, `earth`, `astral` in the same order.
- Their experience fields are `blade_experience`, `axe_experience`,
  `bludgeon_experience`, `pike_experience`, `shooting_experience`, also called
  `fire_experience`, `water_experience`, `air_experience`, `earth_experience`,
  `astral_experience`. A table can name each skill once and its experience
  once. The editor writes the fighter's names.
- the gear keys of Row gear: he wears the items the cells name over what
  he wears (an empty cell gives nothing), then wears `wear` and takes
  `pack`;
- `documents`: start gifts of the mod's document registers (Document
  registers), strings: `"R"` puts register R's folder into his pack unless
  he carries it, `"R.E"` adds entry E to register R.

For a statistic or skill, an integer sets the value, `"+N"` adds N and
`"-N"` subtracts N. Use numbers from 1 to 100. `">=45"` raises a lower
value to 45 and leaves 45 or more alone. Statistics stay within 1..100.
The skill limit is 100 unless a mod sets `game.rules.skill_cap`. A lower
limit also bounds a set value or a minimum. With a higher limit `"+N"`
can raise a skill past 100. Neither an increase nor a minimum lowers a
skill already at or above the limit. Subtraction still keeps the result
between 1 and the lower of 100 and the skill limit.
Bonuses from worn items do not count toward the skill limit or `">=N"`.

The game applies statistics first, then skills, then experience, then
gear and documents. Experience takes only a string `"+N"` with N from
1 to 2147483647. It adds exactly N to the experience in that slot,
regardless of Mind. The skill can rise several levels. Experience past
the skill limit is lost. A character at or above the limit or unable to
earn experience gains none.

The load check refuses a character or an item the game does not hold.
In the second game the only original characters `adjust` can name are the
main hero (`hero = true`), Iglez (`npc22`) and Dina (`npc23`). The two
companion keys come from the campaign even when `npc.reg` has no numbered
records. A matching record keeps its key.

The map sets a placed character's health and mana even if he was met before.
Each full pool stays full at his own maximum after the adjustment.
A lower value stays as placed, capped at his maximum. The prisoner in
mission 100 lies at zero health until raised, wearing the adjusted gear.

The character is changed wherever he stands. In the party that plays the
mission, or placed on its map (met or not; a placement the campaign fills
with a companion, as mission 70 fills `npc23`, is that companion), he
enters the map changed. A waiting record off the map, and a member of the
party that waits while a guest party plays, take the change when the
mission is won, as the win writes back what the mission played; a mission
left or restarted changes no record. A member who keeps the state of a
loaded original save, such as the party that waits in its save, takes the
whole change through that state, as training and the shop change him. A
key the mission meets nowhere changes nothing.

In the map editor the Maps page shows each adjustment as rows
(`adjust.N.character`, the numbers, the gear fields of Row gear,
`adjust.N.documents`, Up, Down, Remove) and an Add adjustment button; the editor tools' `set` at
`mod/missions/KEY` writes the same `adjust.N.*` fields and `read` at
`mod/missions` reads `adjust` back.

The Character adjustments page lists each adjustment as `adjust.KEY.N`.
Its heading gives the mission, character and selected conditions. Both
this page and Maps offer Main hero class and Main hero sex with Any first.
Another adjustment for this character appends a table with an unused
combination. Choose the conditions and changes, then use Maps to reorder
or remove tables.

### Row gear

A party member and an adjust entry give a character gear with the same
keys, read and written alike:

- `weapon`, `shield`: the item for the weapon or shield cell of a person's
  row; an empty string is an empty cell;
- `armour`: the eight armour cells in order, those it does not name empty;
- `wear`: item names sorted into those cells (the first weapon, the first
  shield, one armour piece per slot), which he wears over what the cells
  give him, the piece he wore in that slot going to his pack; an item no
  cell takes goes to his pack;
- `pack`: item names put into his pack.

A party member is built from his row with the named cells in place of the
row's; an adjustment has no row to build from, so the named cells are worn
over what he wears. Item names cannot empty a cell or replace the whole
armour set, so the cells stay. The Maps page shows the same gear fields
under each party member and each adjustment (`weapon`, `shield`, `armour`
with its eight cells, `wear`, `pack`), and Up, Down and Remove act alike on
both tables, each one undo step.

```toml
[[mission]]
kind   = "campaign"
key    = "naira_trained"
number = 70
adjust = [{ character = "npc23", body = ">=45", blade = "+10", blade_experience = "+5000", wear = ["Iron Short Sword"], pack = ["Hard Leather Mail"] },
          { hero = true, spirit = "+5" }]
```

### Replacing a campaign mission

A `kind = "replace"` table takes `key`, `number`, `map` and the optional
texts, flow, payment and party fields above; `after` is refused. A row that
names `class` or `sex` is the map for that starting hero only and holds only
`kind`, `key`, `number`, `map`, `class`, `sex` and `party = "main"` (see
"Missions by starting hero"). When the campaign reaches mission
`number` by ordinary play, the mission is built from the mod's map; the files
of `texts` and the `title` and `briefing` replace the installed mission's files
of those names, and the others stay the install's. Everything else stays the
install's: the scenario rows, the world map, the payment and the town that
follows, unless the row overrides them. The rules:

- `number` must be a mission of the install's campaign whose map the install
  holds; another number is refused. The replaced mission is built and proven
  on the first game; a mod names the bases it applies to in `applies-to`.
- The map must decode as a map; a map the mission build refuses is refused
  when the mod loads, naming the file and line.
- The map editor's rules judge the map of every mission, guest and replacing
  (`DIV-3256`). A rule at error level refuses the mod when it loads, naming the
  file, the line, the rule and its message. A rule at warning level refuses
  nothing; its finding prints as a `warning:` line on standard error, which the
  starter's check shows. The rule for message texts reads the mission's own
  `texts` folder. The report warns about unreadable sacks, script references
  to missing registers or entries, and dialogue replies that name missing
  action or condition IDs in the map script.
- A later mod may replace a whole mission row when `load-after` orders the
  two mods. Without that order a second use of one number is refused. A guest
  mission never uses a campaign number, so the two kinds cannot collide; a
  guest after a replaced mission plays after its win.
- A SAVE inside a replaced mission carries the mod mark, whose content digest
  covers the map: a LOAD without the mod refuses, as its map is gone.
  A save made on the installed map, with a mod mark or without one, opens on
  that map while the mod is active, and so does a save made on the map of an
  earlier mod that is still on.

```toml
[[mission]]
kind   = "replace"
key    = "ambush"
number = 20
map    = "maps/{lang}/ambush.alm"
title  = "ambush.title"
```

A map file named by its mission number replaces that mission with no table
and no script line: a mod of `mod.toml` and `10.alm` replaces the map of
campaign mission 10. For the game it is the replacement a `kind = "replace"`
table makes, with only `number` and `map`: the same build, the same map
rules, the same mod mark, the same rule of one mission number per mod and the
same order between two mods. The mission's title, briefing and texts stay the
install's; a page folder beside the map (`10.text/`) is read as for any map.
The rules:

1. Only the mod's top folder and its `maps/` folder are read, and only a name
   that is a mission number with no leading zero followed by `.alm` or
   `.almx`, in any case (`10.alm`, `maps/20.ALMX`; not `010.alm`).
2. A file that a table of `data/missions.toml` names as its `map` is that
   table's map and nothing else: a `replace` table of mission 10 with
   `map = "10.alm"` or `map = "maps/10.alm"` is one replacement and takes the
   table's `texts`, `title` and `briefing`; a guest mission whose map is
   `maps/10.alm` stays a guest mission and replaces nothing.
3. A `replace` table of mission 10 whose `map` is another file, while an
   unnamed `10.alm` lies in the top folder or `maps/`, is refused when the mod
   loads, naming both files. So are two files of one number: one in the top
   folder and one in `maps/`, or `.alm` and `.almx`.
4. A numbered file whose number is no campaign mission whose map the install
   holds replaces nothing and refuses nothing; the launch and `againrom -check`
   print one `warning:` line naming the file. The mod still enters a save's
   mod mark.
5. One file serves the English and the Russian install. A mod that needs a map
   per language uses a `replace` table with `{lang}` in `map`.
6. `againrom -check` prints one line per replaced mission, of either form:
   `againrom: mission 10 replaced by mod "m": map 10.alm, named by its file
   name`, or `..., declared at data/missions.toml:4` for a table.
7. The starter's Missions list, the map editor's open, its Campaign graph and
   its mod pages list the same missions: the rows, then each numbered file no
   row names; the starter and the editor drop a file whose number the install
   holds no map for, as the game does. With no install the starter drops every
   such file and the editor lists them all.

The repository holds no map. `cmd/modmission -install <root> -map <n> -out
<mod folder>` copies an installed map to `maps/<lang>/m<n>.alm` of a mod
folder and its event, tip, title, briefing and briefmap texts beside it into
`maps/<lang>/m<n>.text/<lang>/`, the texts as UTF-8, and writes nothing else;
a row `map = "maps/{lang}/m<n>.alm"` names them. When the map editor saves into a mod, its map report warns
about a message the map's script sends for which neither the mod's `texts`
folder nor, for a replacing mission, the install holds an `eventNN.txt`.

## Extended map scripts (.almx)

A first-game map whose script needs more than the original trigger record
holds is an `.almx` file: an ALM file with one more record, the extended
script record, of typeId 100 (DIV-4599). The original game's loader steps
over every record of typeId 10 or above, and the second game reads typeIds
10 to 12, so 100 stays clear of both. An `.almx` lists in the game's map list
beside the `.alm` files, and a mission's `map` in `data/missions.toml` may
name one (`map = "maps/{lang}/ambush.almx"`). W saves an extended map into a
mod as `maps/<stem>.almx`; F5 plays it, Publish packs it, and the packed mod
reads it as its folder does. A mod mission's map that carries
the record but is named `.alm` loads and plays with the record, and the
map report warns that the original game does not run its triggers under that
name (DIV-4603). A loose map in
the game's map list is read by its bytes, not its name: a loose `.alm` that
carries the record lists and plays as an `.almx`, and the original game would
run its nodes with no trigger. No Againrom writer makes such a file. A mission
plays on its map as always; the extended record only changes how its script
runs.

What the extended machine holds (DIV-4601):

| limit | original record | extended record |
|---|---|---|
| variables | 100, shared with the check results | 0..4096, an array of their own |
| triggers | 1000 latches | 10000 |
| conditions per trigger | 3 pairs, all must hold | 64, in groups |
| actions per trigger | 4 | 64 |
| condition and action ids | | 1..5000 |
| comparison codes | 0..5 | 0..5 |

A trigger's conditions are numbered into groups. It fires when any group
holds (OR), and a group holds when all of its conditions hold (AND)
(DIV-4600). The first condition is in group 0 and each next one is in its
predecessor's group or the one after it. A trigger with no condition fires on
every pass. Triggers run in map order on the original's pass: once every 16
ticks, every check first, then every trigger. A fire-once trigger fires once
for the whole mission.

The variables are their own array (DIV-4602). Check 19 reads variable p0;
actions 3 and 8 set and raise one. A check's result is its own slot, read
only by the conditions that name the check's id, so a variable never takes a
check's result. One variable counts the passes, as the same register does in
an original map: variable 93 in the first game, when the map has at least 94
variables, and variable 999 in the second game, when the map has at least
1000. In the second game variable 93 is an ordinary variable. A condition id that
names no condition node reads 0; an action id that names no action node, or
the drop location, runs nothing. A subscript past the map's variable count
reads 0 and writes nothing.

The type-7 record keeps the action and condition nodes as in any ALM, and
its trigger count is 0: the triggers live in the extended record alone. A map
carrying the extended record and a type-7 trigger, two extended records, or a
value past a limit above is refused, and the message names the trigger and
the entry.

### Item actions of a trigger

The trigger wizard lists the item actions together, for maps of both games:

| wizard row | action | what it does |
|---|---|---|
| Take an item from a unit | 13 | one item leaves the pack and is gone |
| Give an item to a unit | 12 | one new item comes into the pack |
| Hand an item over to another unit | 11 | one item goes from the first unit's pack to the second's; a pack without it hands nothing over |
| Drop all of a unit's items into a sack | 20 | the whole pack goes into the sack on the unit's cell; gold and worn things stay |
| Give all of a unit's items to another unit | 28 | the whole pack goes to the other unit; worn things stay |
| Undress a unit | 0x410e | everything worn goes into the unit's own pack |
| Put an item on a unit | 0x410f | the unit wears one item from the first matching stack in its pack |

For example, choose "Give an item to a unit" and then "Put an item on a unit" in the same trigger.
Pick the same fighter and shield in both rows. The fighter puts on the shield and returns any
two-handed weapon to the pack.

The game chooses the place, including places a mod adds. The previous item returns to the pack.
A two-handed weapon also sends the shield back. The unit must be alive and able to wear the item.
People off the map can change equipment too. The action does nothing for a creature or a missing
item. It cannot displace a weapon fixed to the body. Check warns when neither class can wear the item.

"Undress a unit" followed by "Give all of a unit's items to another unit" hands over everything, worn things
included. The rows of a trigger run in order, and each sees what the row before it left.

An item that reaches a pack joins a like stack there, else stands at the pack's end. "Undress a unit" works on the
hero, a companion, a hired man and any placed person; a creature, a dead unit and a unit that wears nothing are left as
they are. A weapon that is part of the body stays. A hired man's or an ordinary enemy's figure on the map is his
kind's and keeps its picture; his numbers change. The unit can put its things on again.

"Undress a unit" (`DIV-6908`) and "Put an item on a unit" (`DIV-7965`) need an extended map. The editor saves it as
`.almx` whatever name is given, and the original game runs none of an `.almx`'s triggers. If an original record did hold an action number the
original does not know, the first game would write "Script: Bad instant" with the number to its log and do nothing
(`TRIG-ACT-004`); the second game does nothing on a number above 39 either (`R2-ENGINE-2503`).

An item in a script node is not the item code. The node holds the code less
3608: the game adds 3608 to the number. For an item of an added material the
upper half of the node's number is the material's. Number 1 is code 3609, and code 3662 is
written as 54. A `capture` of a headless run and a save show codes. A take with
the code itself in the node finds nothing and prints nothing.

### The numbers of the games' script nodes

These are the numbers a map's bytes hold for the checks and actions of the
original games. The names are the ones `almtool script` and the map editor
use. The node's record and the slots are described in the next two sections. A
cell takes two slots, x and then y.

Checks:

| opcode | hex | first game | its slots | second game | its slots |
|---|---|---|---|---|---|
| 1 | 0x1 | Group count | group | Units in group | the same |
| 2 | 0x2 | Unit in box | unit, cell, cell | Unit inside box | the same |
| 3 | 0x3 | Unit in distance square | unit, cell, number (radius) | Unit within N cells of a cell | the same |
| 4 | 0x4 | Unit field (selector 6) | unit, number (selector) | Unit health | the same |
| 5 | 0x5 | Unit alive | unit | the same | the same |
| 6 | 0x6 | Distance between units | unit, unit | Cells between two units | the same |
| 7 | 0x7 | Point to unit distance | unit, cell | Cells from unit to cell | the same |
| 8 | 0x8 | Player population | player | Units of player | the same |
| 9 | 0x9 | Unit target ID | unit | Map id of the unit's attack target | the same |
| 10 | 0xa | Player relation | player, player | Relation between players | the same |
| 11 | 0xb | No-write arm | none | No effect | the same |
| 12 | 0xc | Item presence | unit, item | Item is in unit's bag | the same |
| 13 | 0xd | No-write arm | none | No effect | the same |
| 14 | 0xe | Sack at cell | cell | Sack on cell | the same |
| 15 | 0xf | Nearest player unit distance | player, cell | Cells from the nearest unit of a player to cell | the same |
| 16 | 0x10 | Item to point distance | unit, item, cell | Cells from unit to cell, if it holds the item | the same |
| 17 | 0x11 | Item presence | unit, item | Unit holds item | the same |
| 18 | 0x12 | Lose if unit dies | unit | the same | the same |
| 19 | 0x13 | Read variable | number (variable) | Variable | the same |
| 20 | 0x14 | Player's standing buildings | player | the same | the same |
| 21 | 0x15 | Structure field | structure | Parameter 3 of the building with a type-4 id | the same |
| 22 | 0x16 | Move unit from cell | cell, cell | the same | the same |
| 23 | 0x17 | no such number |  | Campaign variable | number (scenariovar) |
| 24 | 0x18 | no such number |  | Sub-objective state | number (objective) |
| 25 | 0x19 | no such number |  | Cell effect layer present | cell, number (layer) |
| 26 | 0x1a | no such number |  | Unit effect active | unit, number (effect) |
| 27 | 0x1b | no such number |  | Unit on cell centre | unit, cell; the game reads the cell wrong |
| 65538 | 0x10002 | Constant / variable preset | number (value) | Number | the same |

Actions:

| opcode | hex | first game | its slots | second game | its slots |
|---|---|---|---|---|---|
| 1 | 0x1 | Add 1 to the script counter | none | the same | the same |
| 2 | 0x2 | Send message | number (message) | Show event text | number (eventtext) |
| 3 | 0x3 | Set variable | number (variable), number (value) | the same | the same |
| 4 | 0x4 | Win | none | the same | the same |
| 5 | 0x5 | Lose | none | the same | number (reason) |
| 6 | 0x6 | Group command | number (order), what the order takes, the group last | the same | the same |
| 7 | 0x7 | Set formation | player, number (value) | Set player's formation mode | player, number (mode) |
| 8 | 0x8 | Increment variable | number (variable) | Add 1 to variable | the same |
| 9 | 0x9 | No-op arm | none | No effect | the same |
| 10 | 0xa | Set relation | number (player), number (player2), number (value) | Change relation | the same |
| 11 | 0xb | Move item between units | unit, unit, item | the same | the same |
| 12 | 0xc | Create item | unit, item | Give new item | the same |
| 13 | 0xd | Take item | unit, item | Destroy unit's item | the same |
| 14 | 0xe | no such number |  | No effect on play | unit |
| 15 | 0xf | no such number |  | No effect on play, same as action 14 | unit |
| 16 | 0x10 | Take unit off map | unit | Take unit off the map | the same |
| 17 | 0x11 | Return unit to map | unit | the same | the same |
| 18 | 0x12 | Replace unit on map | unit, unit | Put unit in place of unit | the same |
| 19 | 0x13 | Give unit to player | unit, player | the same | the same |
| 20 | 0x14 | Drop inventory | unit | Drop unit's items | the same |
| 21 | 0x15 | Cast at cell | cell, cell, number (spell), number (power) | Cast spell from cell at cell | the same |
| 22 | 0x16 | Give group to player | group, player | the same | the same |
| 23 | 0x17 | Give money to player | player, number (money) | Give gold | the same |
| 24 | 0x18 | Cast at unit | cell, unit, number (spell), number (power) | Cast spell from cell at unit | the same |
| 25 | 0x19 | Set cell tail | number (spell), number (power), cell | Cell event | number, number, cell, cell, cell |
| 26 | 0x1a | Set structure field | structure, number (value) | Set parameter 3 of a building | the same |
| 27 | 0x1b | Move unit to cell | unit, cell | the same | the same |
| 28 | 0x1c | Give entire inventory | unit, unit | Give all items | the same |
| 29 | 0x1d | Set cell effect duration | cell, number (spell), number (time) | Set effect time on cell | the same |
| 30 | 0x1e | Set unit effect duration | unit, number (spell), number (time) | Set effect time on unit | the same |
| 31 | 0x1f | Set group's Outpost respawn timer | group, number (countdown) | the same | the same |
| 32 | 0x20 | Take group off map | group | the same | the same |
| 33 | 0x21 | Return group to map | group | the same | the same |
| 34 | 0x22 | Set unit field | unit, number (selector), number (value) | Set unit property | the same |
| 35 | 0x23 | no such number |  | Set campaign variable | number (scenariovar), number (value) |
| 36 | 0x24 | Set sub-objective state | number (objective), number (state) | the same | the same |
| 38 | 0x26 | no such number |  | Take an item out of listed units' bags | item |
| 39 | 0x27 | no such number |  | Clear group forced activity | group |
| 65538 | 0x10002 | Drop location (build time) | cell | Drop cell | the same |

The orders of a group command and what they take are the ones of 0x410b below.
Its slots are the order's number, what the order takes, and the group in the
last slot; order 15 (Follow) has the group right after the number. Check 65538
is the way to compare with a plain number.

### The numbers of Againrom's script nodes

The trigger wizard writes these nodes. An author who writes a map's bytes needs
their numbers and slots. A node is a 796-byte record of the map's script record
(typeId 7): a name, the opcode, the node's id, ten values and ten slot types.
Its bytes are in "The base layout of a map".
The slot types are 0 unused, 1 number, 2 group, 3 player, 4 unit, 5 cell x,
6 cell y, 7 constant, 8 item and 9 structure. A cell is an x slot and then a y
slot. The node takes its numbers and cells in the order of the slots, and its
units in the order of the slots.

A unit value is the unit's script number on the map, or 10001 for the main hero
and 10002 for the companion.

| opcode | hex | node | kind | slots, in order | result or effect | game |
|---|---|---|---|---|---|---|
| 16640 | 0x4100 | Set undying | action | unit, number | 1 sets the undying state, 0 clears it | first |
| 16641 | 0x4101 | Health below | check | unit, number | 1 while the unit's health is below the number, else 0 | first |
| 16642 | 0x4102 | Read global | check | number (global id) | the global's value | both |
| 16643 | 0x4103 | Set global | action | number (global id), number (value) | the global takes the value | both |
| 16644 | 0x4104 | Add to global | action | number (global id), number (delta) | the value is added | both |
| 16645 | 0x4105 | Unit changed its cell | check | unit | 1 when the unit stands on another cell than at the previous pass; `.almx` only | both |
| 16646 | 0x4106 | Teleport | action | cell (from), cell (to) | the units of the first cell move to the second, or the nearest free one | first |
| 16647 | 0x4107 | Give register folder | action | unit, number (register) | see "Document registers" | both |
| 16648 | 0x4108 | Add register entry | action | number (register), number (entry) | see "Document registers" | both |
| 16649 | 0x4109 | Register opened | check | number (register) | the number of closes of the register's panel | both |
| 16650 | 0x410a | Entry read | check | number (register), number (entry) | 1 once the entry's page was reached, else 0 | both |
| 16651 | 0x410b | Order a unit | action | number (order), unit, then what the order takes | see below | both |
| 16652 | 0x410c | Change doll | action | unit, number (doll) | see "Dolls" | both |
| 16653 | 0x410d | Starting hero class | check | number (0 fighter, 1 mage) | 1 when the campaign's starting hero is of the class, else 0 | both |
| 16654 | 0x410e | Undress unit | action | unit | everything worn goes into the unit's pack | both |
| 16655 | 0x410f | Wear item | action | unit, item | put on one matching item from the pack | both |
| 16656 | 0x4110 | Starting hero sex | check | number (0 male, 1 female) | 1 when the starting hero has the selected sex, 0 otherwise or without a starting hero | both |

The orders of 0x410b, and the slots after the unit, are: 0 Stop (none), 1 Guard
(a number), 2 Swarm as a crowd (a cell), 3 Stand Ground (none), 4 Move (a
cell), 5 Swarm (a cell), 10 Attack (a unit), 11 Defend (a unit, a number), 14
Patrol (a cell), 15 Follow (a unit, a number) and 17 Roam (none). The second
game also has 18, with a number.

A trigger compares two checks. To compare with a plain number, add the check
65538 (0x10002) with one number slot: its result is that number.

### The base layout of a map

A `.alm` file is a 20-byte header and then typed records, each with a 20-byte
header of its own. Every number is little-endian. `u32`, `u16` and `u8` are
unsigned, `i16` is signed. The easiest way to get a valid map to start from is
`againrom.exe --editor -new 64x64 -out blank.alm`, which opens no window; with
the second game's folder in `-assets` it makes a second-game map.

| offset | file header | record header |
|---|---|---|
| +0x00 | `M7R` and a zero byte | u32 tag: write 7; the game takes a first-game map with no other |
| +0x04 | u32 20 | u32 20 |
| +0x08 | u32 data size, not read | u32 payload size |
| +0x0c | u32 record count, at least 3 | u32 typeId |
| +0x10 | u32 format version: 990 in the first game, 1600 in the second | u32, not read |

Records 0, 1 and 2 are required. A record of an unknown typeId is passed over.
In records 4, 6 and 8 a position is the cell times 256, and the middle of a cell
adds 128. In records 9 and 12 it is the plain cell. "Owner" is the player's
place in record 5, counted from 1.

| typeId | record | its rows |
|---|---|---|
| 0 | size, name, description, counts | one |
| 1 | tiles | width x height u16; bits 0-9 the tile, bit 13 impassable |
| 2 | heights | width x height u8 |
| 3 | still objects | width x height u8, 0 none; the record may be absent |
| 4 | structures | 20 bytes, 28 with a size |
| 5 | players | 76 bytes |
| 6 | units | 70 bytes; 48 in the second game |
| 7 | script | a u32 count and the actions, a u32 count and the checks, a u32 count and the triggers |
| 8 | loot: sacks, and what units carry | a head and 10 bytes an item |
| 9 | casters: traps, spells of units and buildings, magic of items | a u32 count, then a 26-byte head and 6 bytes an entry |
| 10 | second game: respawn of groups | 16 bytes |
| 11 | second game: inns, shops and visits | three lists: 12, 84 and 12 bytes a row |
| 12 | second game: music areas | 28 bytes |

Record 0 is 632 bytes in the first game and 660 in the second. The second
game's own editor writes 644 in its payload size, and the record is still 660
bytes long.

| record 0 | first game | second game |
|---|---|---|
| u32 width, u32 height | +0x00, +0x04 | the same |
| f32 angle of the sun | +0x08 | the same |
| u32 start time in minutes, u32 ambient light, u32 light range | +0x0c, +0x10, +0x14 | the same |
| u32 mask of the tile groups used | +0x18 | the same |
| u32 count of record 5, 4, 6 | +0x1c, +0x20, +0x24 | the same |
| u32 sum of the three counts of record 7 | not read | +0x28 |
| u32 count of record 8 | +0x2c | the same |
| u32 count of record 10 | none | +0x30 |
| u32 counts of the three lists of record 11 | none | +0x34, +0x38, +0x3c |
| u32 count of record 12 | none | +0x40 |
| name, 64 bytes | +0x30 | +0x44 |
| u32 mode, above 1 for a multiplayer map | +0x70 | +0x84 |
| u32 level of the map | +0x74 | +0x88 |
| description, 512 bytes | +0x78 | +0x94 |

| record 4, both games | field |
|---|---|
| +0x00, +0x04 | u32 x, u32 y |
| +0x08 | u32 kind, the `ID` of `structures.reg` |
| +0x0c | i16 hit points; for a shop of the first game its highest price in thousands. In the second game 0 takes the hit points away, any other value leaves those of the row, and a shop, an inn or a pointer does not read it |
| +0x0e | u32 owner |
| +0x12 | u16 id a script names |
| +0x14, +0x18 | u32 width, u32 height; only when the kind is 0x21, and in the second game also when bit 0x1000000 of the kind is set |

| record 5, both games | field |
|---|---|
| +0x00 | u32 colour |
| +0x04 | u32 0 for the human player, 1 for the computer; in the second game not known to be read |
| +0x08 | u32, not read |
| +0x0c | name, 32 bytes |
| +0x2c | sixteen u16, the relation to each player: 0 neutral, 1 hostile, 2 ally |

| record 6 | first game | second game |
|---|---|---|
| u32 x, u32 y | +0x00, +0x04 | the same |
| i16 class | +0x08 | +0x08, a lookup number; what it changes is not known |
| u16 tier of a creature, face of a person (bits 0-6) or NPC number | +0x0a | not read |
| u32 flags | +0x0c: bit 0 NPC, bit 2 female, bit 7 no gear of the row, bit 8 leaves no loot (Againrom) | +0x0c: bit 4 a person of `Humans`, else a creature of `Units` |
| u32 more flags | none | +0x10: bits 0-2 the unit can come up in the offers of an inn, bit 3 it drops nothing and gives no experience |
| u32 definition | +0x10, a person's row; 0 takes class and tier | +0x14, the row's serverID |
| u32 owner | +0x14 | +0x18 |
| u32 loot row of record 8, from 1; 0 none | +0x18 | +0x1c |
| i16 health, -1 for the row's | +0x20 | +0x24 |
| i16 highest health | +0x28, 0 for the row's (Againrom) | +0x26, -1 for the row's |
| i16 mana, -1 for the row's; i16 highest mana (Againrom) | +0x24, +0x26 | none |
| u8 body, mind, spirit, reaction | +0x2c to +0x2f | none |
| u8 speed (Againrom), defence, absorption, facing (Againrom), sight (Againrom) | +0x30 to +0x34 | facing (Againrom) at +0x21 when u16 at +0x22 is 0x4152 |
| u8 skills: blade, axe, bludgeon, pike, shooting | +0x36 to +0x3a | none |
| u8 protections: fire, water, air, earth, astral | +0x3b to +0x3f | none |
| u16 unit id a script names | +0x40 | +0x28 |
| u32 group | +0x42 | +0x2c |

The original game does not read a field marked "(Againrom)".

| record 7, both games | field |
|---|---|
| action or check, 796 bytes | +0x00 name, 64 bytes; +0x40 u32 opcode; +0x44 u32 id; +0x4c ten u32 values; +0x74 ten u32 slot types; +0x9c ten slot names of 64 bytes |
| trigger, 184 bytes | +0x00 name, 64 bytes; +0x80 three pairs of u32 check ids, left and right, 0 for no pair; +0x98 four u32 action ids, 0 for none; +0xa8 three u32 comparison codes; +0xb4 u32, 1 to fire once |

The pairs of a trigger must all hold. The comparison codes are 0 `==`, 1 `!=`,
2 `>`, 3 `<`, 4 `>=` and 5 `<=`.

| record 8, both games | field |
|---|---|
| +0x00 | u32 count of the items |
| +0x04 | u32 id of the unit that carries it, 0 for a sack on the ground |
| +0x08, +0x0c | u32 x, u32 y |
| +0x10 | u32 gold |
| each item, 10 bytes | +0x00 u32 item code; +0x04 u16; +0x06 u32 row of record 9 with its magic, from 1; 0 none |

| record 9, both games | field |
|---|---|
| +0x00 | u32 tag; for a building its reach |
| +0x04, +0x08 | u32 x, u32 y |
| +0x0c | u16 mode: 4 a building, 8 a unit, below 4 a cell |
| +0x0e | u32 id of the building or unit |
| +0x12, +0x14 | u16 spell, u16 power |
| +0x16 | u32 count of the entries |
| each entry, 6 bytes | u16 kind, u16 low, u16 high: a bonus of an item. A trap has two: the cell the spell comes from, then the last cell, each as kind x and low y |

| second game | row |
|---|---|
| record 10 | u32 group, u32 percent of the respawn time, u32 flags, u32 place of an action in record 7, from 0 |
| record 11, inns | u32 structure id, u32 flags, u16 item code, two unused bytes |
| record 11, shops | u32 structure id, then for the four shelves: four u32 goods masks, four lowest prices, four highest prices, four draws, four quantities |
| record 11, visits | u32 structure id, u32 1 to be in force, u32 place of an action in record 7, from 0 |
| record 12 | u32 x, u32 y, u32 radius, four i32 themes, -1 for none; a first row of zeros stands before the counted areas |

The published format pages say how each field was found:
<https://github.com/againrom/againrom-knowledge/tree/main/formats/alm> for the
first game and `formats/rom2-alm` beside it for the second.

### The bytes of the script record, typeId 100

Every word is a little-endian unsigned 32-bit integer. Append the record
after the file's last record and add 1 to the record count at file header
+0x0c. The record header is the usual 20 bytes: 7, 20, the payload size, 100,
and 0.

| offset | payload field |
|---|---|
| +0x00 | version, 1 |
| +0x04 | variable count, 0..4096 |
| +0x08 | trigger count, 0..10000 |
| +0x0c | the triggers, back to back |

| offset in a trigger | field |
|---|---|
| +0x00 | name, 64 bytes, Windows-1251, padded with zero bytes |
| +0x40 | fire-once word: 1 fires once, 0 on every pass it holds |
| +0x44 | condition count C, 0..64 |
| +0x48 | action count A, 0..64 |
| +0x4c | C conditions, 16 bytes each: group, left condition id, right condition id, comparison code |
| +0x4c + 16C | A action ids, 4 bytes each |

The payload ends after the last trigger's last action id. The comparison
codes are 0 `==`, 1 `!=`, 2 `>`, 3 `<`, 4 `>=`, 5 `<=`, applied as
left `op` right. `almtool script <file>` prints the record's head and each
trigger's conditions with their groups.

### Looking into a map

`almtool` prints what a map file of either game holds. It reads the format the
file's header declares. The release packages of every system carry it beside
the game and the starter; run it from a terminal. It runs inside the game
program, so keep the two in one folder.

    almtool content <map> [game folder]   players, structures, units
    almtool loot    <map> [game folder]   sacks and shop stock
    almtool script  <map>                 conditions, actions, triggers
    almtool roster  <map>                 players and their relations

`almtool` with no arguments lists the other commands. With the folder of the
map's own game, `content` lists every structure and unit by name and `loot`
names every item, as the map editor does, in that game's language. Without it
they print numbers. A second-game `script` listing names each operation. The
commands change no file.

### Texts inside the map

An `.almx` may also hold the map's text pages in one more record, the texts
record, of typeId 101. It holds the pages a text folder beside the map holds,
under the same names: `name.txt` for a page of every language and
`<lang>/name.txt` for one language's page. A mission reads the record's pages
first, then the text folder beside the map, then the mission's declared
`texts` folder: a page the record holds wins, and a page only a folder holds
is still read. For a name the language lacks, the record's pages of the other
language fill in before the folders' do. A map that holds the record needs no
text folder, also when its mission declares one. A packed mod reads the record
as its folder does. A map with the record, in a mod or loose, stays within the
mod reader's 1 MiB per file: the game reads no page from a larger one, and the
map editor writes such a map into a recovery copy (Saving in the map editor).

The map editor's File menu has the switch "Texts inside the map", off by
default, and the in-game save window shows the same switch. Switching it marks
the map changed. Saved with it on, the pages go into the record and no text
folder is written; a folder already beside the map is left as it is, and it
still supplies a page the record lacks. The record is the switch's state: a map
that holds it opens with the switch on. Saved with the switch off, the map and
its folder are written as before, and the pages a record held go into the
folder. A map whose file holds the record is saved with its pages or not at
all: when the switch is off and the folder cannot be written, neither the map
nor the folder changes and the work goes into a recovery copy (Saving in the map
editor). In
a mod's mission list the same holds for a map that is not the one shown: its
draft keeps the record when the record cannot be made, and with the switch off
the record's pages go into the map's folder with it.
Switching it on for an original map asks whether to make the map extended, as
an edit the original record cannot hold does; Yes makes it extended and the
map saves as `.almx`. An `.alm` never holds the record: with the switch on,
Save As to an `.alm` name and Save over an own `.alm` write `<name>.almx`
beside it. A mod mission's map that holds the record under an
`.alm` name gets the report warning of the script record. The mod package
save (W) writes the pages into the record and, as before, as files.

The record header is 7, 20, the payload size, 101 and 0; the record is
appended after the script record and the record count rises by 1.

| offset | payload field |
|---|---|
| +0x00 | version, 1 |
| +0x04 | page count N, 0..1024 |
| +0x08 | N pages, back to back, in byte order of their names |

| offset in a page | field |
|---|---|
| +0x00 | name length L, 1..128 |
| +0x04 | name, L bytes of UTF-8 with `/`, one or two parts, no `\`, `:`, control character, empty, `.` or `..` part |
| +0x04 + L | text length T, 0..1048576 |
| +0x08 + L | text, T bytes, as the page file holds them |

The payload ends after the last page's text. A name out of order or twice,
a byte after the last page, or two texts records is refused.

### Speakers inside the map

A map of either game may hold its own speakers in one more record, the
speakers record, of typeId 102. Each row binds a speaker number to one unit of
the map by the unit's script number and gives the name a dialogue shows. The
record is Againrom's alone: the original game has no map speaker record, steps
over the record as over every typeId of 10 or above, and shows no face for
the row's number. The record needs no mod, no mods folder and no picture, and
an `.alm` holds it as an `.almx` does.

The speaker pick of a message or dialogue line writes the row: a click on a
unit no record of the speaker list shows makes the unit the line's speaker,
named by the unit's label. A unit with no script number of its own is given
one in the same edit. The row and the line are one undo step. A unit the game
cannot show is refused with the cause: on the map's border, no placement, dead
at the start, made from the starting hero, no figure, or no script number it
can take. A unit a record of the list shows is picked as that record. A
speaker with a picture of its own stays a record of a mod's
`data/speakers.toml`.

The game reads the rows when a mission opens its map: campaign, mod mission,
test play and a SAV load alike. A row is a record bound to its unit and shows
as a mod's bound record does. Leaving the map drops the rows; a SAV holds no
row, and a load reads them again from the map.

Speaker numbers 10000 to 19999 are the map's band: five digits, as the second
game's message tag reads, below the mods' band 20000 to 99999 and above the
game's own records. A new row takes the lowest number of the band no row of
the open map holds. A number of the band names a row of the open map alone; two
maps may give one number to different units.

The record header is 7, 20, the payload size, 102 and 0; the record is
appended after the last record and the record count rises by 1. The last row
taken out takes the record out.

| offset | payload field |
|---|---|
| +0x00 | version, 1 |
| +0x04 | row count N |
| +0x08 | N rows, back to back, in order of their units |

| offset in a row | field |
|---|---|
| +0x00 | speaker number, 10000..19999 |
| +0x04 | unit script number, 1..65535 |
| +0x08 | name length L, 1..255 |
| +0x0C | name, L bytes of UTF-8 with no control character |

The payload ends after the last row's name. A unit out of order or twice, a
number outside the band or twice, a byte after the last row, or two speakers
records is refused.

### Interactive dialogues

A message action whose second plain parameter is 1 and whose label is a name of
lower-case letters, digits and underscores raises an interactive dialogue
instead of an event text. The file is `maps/<map>.dialogs/<name>.toml` (or under
`maps/{lang}/`). It holds `[[node]]` tables, each followed by its `[[reply]]`
tables, at most four per node; the first node opens the dialogue. A node has
`id` and a text per language (`en = "..."`, `ru = "..."`). A node may also
give its text for starting heroes under keys `<lang>_<variant>`, such as
`en_woman`, `ru_mage` or `en_man_fighter`: a variant is `woman` or `man`,
`mage` or `fighter`, or one of `woman_mage`, `woman_fighter`, `man_mage` and
`man_fighter`, and a node uses one family (`woman`/`man`, `mage`/`fighter` or
the four of both). A page shows the variant of the hero's sex and class, else
of the sex, else of the class, else the node's own text. If none of these
exists in the game's language, it tries the same choices in the other
language. A reply has a text
the same way and, all optional, `next` (a node id; absent ends the dialogue),
`do` (action node ids of the map, run as a trigger runs them), `when`
(condition rows, all of which must hold: condition pairs `{ left = N,
right = N, cmp = N }` over condition node ids, and starting hero conditions
`{ hero = "warrior" }`, `"mage"`, `"male"` or `"female"`, the same hero
condition an offer row's `when` takes), `unavailable` (`"hidden"`, the
default, or `"disabled"`, greyed and not choosable) and `once = true` with
`mark = N`, the cell of the script variable that records the choice (the
editor shows the variable's number, see "Variables"). A reply holds as
many conditions and actions as an extended trigger, 64 of each: all its
conditions must hold (there is no OR group), and its actions run in list
order, then the once mark. The condition pairs are asked again when the reply
is taken: a reply that no longer holds does nothing, and the player sees the
page with the replies that hold. A long `when` or `do` list may run over several
lines inside its brackets. In the Dialog window
an open reply shows every condition row and every action row, built as the
trigger window builds them, with Add condition, Add action and each row's
Remove; Alt+Up and Alt+Down move the row in focus among the rows of its kind. A
65th row is refused with a note. The window's right column scrolls apart from
the list of lines when its rows pass the window's height. A dialogue map is
saved as `.almx` and cannot fold back to `.alm`. All of this holds in both
games: the same file, the same window with its reply rows, and the same Dialog
window of the map editor on a map of either game.

A node may also carry `voice = "sfx/voice/hello.wav"`: the install path of a
WAV sound under `sfx/` that the page speaks. The sound comes from the mod's
`files/` folder (`files/common/sfx/voice/hello.wav` or a language folder); a
new sound the install does not hold is served only under `sfx/voice/`. The
launch refuses a voice naming no sound of the same mod, or a sound the loader
cannot read, with the dialogue file and the node's line. A mission report
(see Mission reports) plays each page's voice through the town talk in both
games; the next page, Escape or leaving the talk stops it. The in-map
dialogue does not play voices yet. The Dialog window's Voice list offers None
and the open mod's WAV files under `sfx/` by name (`DIV-5798`); its Import
WAV button imports a WAV file of the computer into the mod's `files/common/sfx/voice/`
folder and makes it the line's voice. The Dialog window edits the line's text
in both languages (`en` and `ru`). A voice or a translation keeps a trigger
dialogue in a dialogue file even without replies. Merging variants changes
the editor's language only. When the two languages split a line differently,
the file uses the four combinations of sex and class for the variants it needs.

A node's `id` is a whole number from 1, not a name, and `next` names that
number; 0 or no `next` ends the dialogue. Pages without replies that lead back
to a page shown since the last reply end it too, on a map as in a town. A
whole small dialogue file:

```toml
[[node]]
id = 1
en = "Will you help?"
ru = "Поможешь?"

[[reply]]
en = "Yes."
ru = "Да."
next = 2

[[reply]]
en = "Later."
ru = "Позже."

[[node]]
id = 2
en = "Thank you."
ru = "Спасибо."
```

In a network game one player answers a dialogue: the one whose unit set its
trigger off. The game reads him from the condition group that held, row by row
and left side first: the first human player whose unit a check names (a unit in
a box or near a point, another unit or an item, its health, an item it holds,
and every other check of a unit), or whose units a check counts or finds the
nearest of. The others read the same words, with a line that says who answers,
and their page closes when his answer is applied. A dialogue that names no human
player's unit (time, a variable, a counter, a building, a group, a computer's or
the map's own unit) is open to all, and the first answer applied counts. The
same holds once the player who answers has left or his line is lost, or when his
game has no such dialogue file. A dialogue is not raised again while it waits
for its answer. A network game has no save. A player who enters a running map is
shown each dialogue with replies that still waits, with the same player to
answer it. With one player nothing changes.

The dialogues of a multiplayer map lie beside it, in `<map>.dialogs/`, where the
map editor saves them. The host's game sends the files the map's messages name
together with the map, to a player who lacks the map, or has it with other
dialogues or none, so both read the same words. One file may hold 256 KiB and
all of them 1 MiB, and a name Windows keeps for a device (`con`, `nul`, `com1`)
does not travel. When a file breaks this, the map goes without its dialogues, a
line in the log says why, and the host answers them. The player's own files stay
as they are: a received map and its dialogues lie in `received-maps` in his
profile.

### Saves of an extended map

A SAV of an extended map holds the first 100 variables and the first 1000
trigger latches in the original session block, and the program with the rest
of its state, every variable past 99, every check result and every latch past
999, in the Againrom supplement (DIV-4604). LOAD resumes the same mission
state.

### The map editor

The map editor opens `.alm` and `.almx` maps. An extended map's trigger
window shows its conditions in OR groups: Add condition pair adds a condition
to the last group, Add OR group starts a group, and Remove on a condition's
comparison row or on an action's row takes it out. A trigger holds up to 64 conditions and 64
actions, and the map up to 4096 variables.

To make an extended map, open an `.alm` and make an edit the original record
cannot hold: a fourth condition pair, an OR group, a fifth action, a variable
when no cell is free, a condition past 93 (999 in a second-game map: the next
place is where the game counts the script's passes), or a trigger past 1000. The editor asks once, in EN or RU,
whether to make the map extended; it then saves as `.almx` and the original
game will not open it (DIV-4615). Cancel changes nothing. Yes moves every
trigger into the extended record as one history entry, applies the edit, and
asks nothing more for that opened map.

An extended map saves as `.almx`. Save over the map's own `.alm` writes
`<name>.almx` beside it, and the `.alm` stays as it was. When the script fits
the original records again (one group per trigger, at most 3 pairs and 4
actions, a free cell for every variable, at most 93 conditions and 1000 triggers),
Save or Save As to an `.alm` name writes the triggers back into 184-byte
records and keeps the name; Undo takes that step back. Save As to an `.alm`
name of a map that does not fit writes `<name>.almx`, and the status line says
so (DIV-4616). No save asks a question.
An original map with no extended edit saves byte for byte as before.

### Variables

A variable has a number you choose and, if you like, a name. New variable, in
a trigger's condition or action, in a dialogue reply and in the variable table,
asks both at once: the next free number is filled in, the name may stay empty,
Tab goes between the two and Enter takes them. Any number from 0 that no other
variable and no reply shown once has will do, 93 or 5000 as well. Name...
beside a variable in a trigger changes its name later. In the variable's own
window it changes the number too; every trigger that names the variable
follows. A name typed in a trigger you then cancel is not kept. The
lists show "88: Door", and a variable is found by its number or its name.

The game keeps a variable in one of a few cells: 100 in a map of the first
game, 1000 in one of the second, 4096 in an extended map. The editor chooses
the cell. It never gives one a condition's result takes, one the game itself
writes (90 to 93 in the first game, 93 alone in an extended map, 900 to 999 in
the second game), or one another variable or a once reply holds. The cell shows
in the variable's window when it is not the number.

- When a new condition needs a variable's cell, the variable moves to a free
  one. Triggers, conditions and once replies follow, and one Undo takes it all
  back. A constant that gives a variable its first value keeps it.
- When no cell is free, the editor says how many are left and offers to extend
  the map.
- The map check (R) names a variable your triggers or once replies write into
  a cell the game or a condition writes too, as an older map may hold. Move
  variables under the report gives each a free cell. Nothing moves without it.
- The map and dialogue files hold cells, so the original game plays the map.
  `<stem>.variables` beside the map holds the rest: `register` is the cell,
  `number` the variable's number when it is not the cell, `label` the name. The
  game does not read it. A map without the file opens with every number equal
  to its cell, and no file is written until you name or renumber a variable.
- When another program changed the map, the map's cells stay as they are. A
  variable that nothing names keeps its number and gets a free cell, and the
  editor says which variables to look at.
- Triggers copied to another map keep their variables' numbers and names. If
  that map has a variable of the same number, the two are one. A once reply
  gets a new number when its own is taken there, and one that map already has
  makes way for a variable copied onto its number: the two never share a cell.

A game saved before a variable moved holds the values by cell. Loaded with the
changed map, the moved variable starts with what its new cell held. Players of
a published mission start it again after such a change.

### Mod mode

In either game, open a mod with **File** then **Open a mod...** or with
`againrom --editor -mod <folder or file>`. A packed `mod-<id>.res` opens
read-only. The editor uses the mod's terrain groups, characters, speakers
and items on its maps. W or F7 switches between Map mode and Mod mode.
W leaves the choice of map open unless the current map belongs to the mod.
Choose the page in the list on the left. **About the mod** holds the
version, author, description, target base, requirements, conflicts and
load order hints.
The target is a choice of `common`, `rom1`, `rom1-en`, `rom1-ru`, `rom2`,
`rom2-en` and `rom2-ru`; a new package targets the open install's game (`rom1`
or `rom2`). Dependency fields take comma-separated IDs; a requirement may
include a version constraint. Invalid values show the manifest reader's error.
ID stays fixed after opening. Edits share the project draft and Undo/Redo.
**Save mod** (Ctrl+Alt+S) writes them. New packages use API 1 and have no
entry script.

On W's Terrain, Texts and Items pages a modder types only names, texts and
plain numbers. A path, file name, text key, game row name, tier, material or
mask is picked from a choice or a picture, or the editor makes it. Every
editable row has a label and a (?) help line in the editor's language.

- Terrain shows every ground the brush paints as one picture cell, the game's
  own first and then the mod's, in a grid. Resting the pointer on a cell shows
  a popup of all its variations at the preview's size. A click on a mod ground
  opens its name, walking rule and delete.
- Texts opens with a line saying what the page holds. Each text stands under
  the place it shows: a mission's name or briefing, an item's name, or no place
  yet. New text for offers the places that have no text; the key maker of the
  mod text code names the new key, and its English and Russian texts are typed.
- Items chooses a slot, then a base (a game item or a row the mod adds) and
  shows the base's grid of tiers by materials. A game base's numbers are one
  change record, and a cell is a material record: its own picture and name, its
  own numbers (empty while the game derives them), its own doll layer on each
  figure (a 160x240 picture; empty keeps the borrowed layer) and whether the shops may
  roll it. The page adds no new armour or weapon row; rows a mod already holds
  open as bases. The name is typed per language. Stands in for and Copied from
  are item choices. A new treasure is made from a picture. A picture row is the
  file choice; the row below shows the picture, or the game item's own when the
  row has none.

## Towns

The mod window's Towns page writes `data/towns.toml`.

Both games read `[[town]]` by `id` in load order. Each mod changes the
fields it names. Two mods that set the same field of one town need
`load-after` or `requires`.

The second game has the towns 1 (`plagat`), 2 (`kaarg`) and 3 (`druids`).
Another `id` adds a town (see below). The Towns page edits the world map
name and description in both languages.
Use `name`, `name-key`, `brief` and `brief-key` as below. The map uses the
install's text for each missing value. It shows a description only with
a name. Town 1 has no stock text. Renaming a town keeps its square heading.
The new name appears in the map text, while the painted lettering stays the same.

The Towns page also edits these fields for the three destinations.

- `map-point = { point = [333, 267], rect = [320, 250, 32, 32] }` moves the
  town and its roads. Keep both inside the map. The pointer picks the nearest
  point even inside another town's rectangle. Use `{ record = true }` to reset it.
  Keep the point clear of other towns and missions because only one destination
  at a shared point can be chosen.
- `picture = "assets/towns/lantern.png"` replaces the flag while choosing a
  destination, including the highlighted flag. It stays hidden at the party's
  position and during travel.
- `description` takes `"rom2-town1"`, `"rom2-town2"`, `"rom2-town3"` or a path
  such as `"assets/towns/port.json"`. Start with a file from `-dump-base`.
  Keep the `host` object as dumped, along with the inn seats, shop and gate clicks.
  To play the installed track named in `music.track` on the square, change
  `"track-source": "campaign"` to `"track-source": "description"` in `host`.
  To repaint the same square, use the [picture example](examples/picture/)
  instead.
  With a new square picture, remove from `layers` the rows drawn as opaque
  pieces of the old one, or give them pictures of your own: `girl1`, `girl2`,
  `guard`, `dervish` and `gate` in `rom2-town2` (Kaarg), `door`, `sign`, `star`
  and `fluger` in `rom2-town1`, `woman` and `man` in `rom2-town3`, and in each
  town the shop and inn pictures shown under the pointer.

In these three towns keep the original `key`, `hooks = "destinations"`,
`offers = "scenario-bank"` or leave them out. `closes-after` and `off = true`
close Kaarg or the druids' town (see [A closed town](#a-closed-town)). Other
fields are refused. Remove the table to undo a change. Use `off = true` on an `[[inn]]` row to
remove a talk. The save keeps the mod mark and the original location record.
The map reads the point and text from the active catalog on load.

With `applies-to = ["rom1", "rom2"]`, a table with `id = 1` and `name`
renames the first game's home and the second game's first destination.

#### A new town in the second game

Give the town a free `id` from 4, a `key`, a name, a point on the map, a
`description` and the mission that opens it. The
[example lantern](examples/lantern/) is such a town.

```toml
[[town]]
id = 4
key = "lantern"
name-key = "town.name"
brief-key = "town.brief"
map-point = { point = [333, 267], rect = [317, 251, 32, 32] }
picture = "assets/towns/lantern.png"
description = "rom2-town2"
opens-after = 20
stock = 1
```

| key | value |
|---|---|
| `key` | required; a free word. A save, a `ui.entry` and a script know the town by it, so keep it in later versions; no other mod can change it |
| `name` or `name-key` | required; the name on the world map |
| `map-point` | required; `point` and `rect` inside the map. A new town has no record of the game to stand on |
| `description` | required; `"rom2-town1"`, `"rom2-town2"`, `"rom2-town3"` for the square and rooms of that town, or a `.json` file of the mod |
| `opens-after` | required; the mission whose win opens the town, 1 to 127: one of the game or a `[[mission]]` of a mod |
| `closes-after` | optional; the mission whose win closes the town, 1 to 127 and won after `opens-after` (see [A closed town](#a-closed-town)) |
| `stock` | 0 to 3, 2 when left out; the town of the game whose goods the shop draws by. With 0 it sells only your `[[shop]]` rows of `things`; they lie on its last shelf |

After the win the town is on the world map beside the other places, and the
party can go there and come back as often as it likes. While a town is open
the map opens after each win. Without a mod, mission 20 starts at once after
mission 10; with a town that `opens-after = 10` the map opens there, and the
party chooses between the town and mission 20.

The inn shows the rows of mods alone. A row of the game without a `town`
stands in the game's own towns; your row without a `town` stands in every town.
A `[[hire]]` row with `town = 4` moves a hire there. The square plays the
music of its `description`. A town where a mod puts nothing gives a warning in
the check, and so does a town on the point of another place. The check
prints one line for each town: `town 4 lantern: opens after 20, closes never`.

The editor makes such a town too. On the Towns page type its name in New town:
the town opens after mission 20 and stands beside Kaarg. Its fields say when it
opens and closes, whose assortment its shop has and which square it shows.
Close town and Open town again stand on the page of Kaarg, and a closing that
would lose a main mission is refused with the row to write. Drag the mark of
the town on the World map page to move it. The assistant does the same with
the fields `addtown`, `town.4.opens`, `town.4.closes`, `town.4.stock`,
`town.2.close` and `town.2.open` of the page `mod/towns`, and with
`move town 4 X,Y` in the field `map` of the page `mod/worldmap`.

A save made in the town names it. Without the mod the save opens in the
nearest open town of the game, and the LOAD window says so. With the mod on
again, a save made in the town opens in the town. An older build of
Againrom 1.x refuses a save made in such a town.

#### A closed town

In the second game `closes-after` takes a town off the world map with the win
of a mission. It works on Kaarg (2), the town of the druids (3) and a town of
a mod. `off = true` stands alone in its table and closes the town from the
start; a later mod may close a town another mod adds in this way, and
`off = false` opens it again. Town 1 is where the campaign starts and cannot
be closed. The [example kaarg-burnt](examples/kaarg-burnt/) closes Kaarg after
mission 90:

```toml
[[town]]
id = 2
closes-after = 90

[[inn]]
topic = 100
npc = 2006
town = 3

[[inn]]
topic = 110
npc = 2006
town = 3
talk = "last"
```

The two `[[inn]]` rows move the main missions 100 and 110 to the druids,
because the same man gives them in Kaarg. Move every main mission that is
given in the closed town after its end. The jobs, talks, goods and hires that
stay in the closed town are lost to the party; `[[hire]]` with `town = 3`
moves a hire.

A party can still stand in a closed town: its save was made there before, or
it gave up a mission it had entered from the town. The shop, the inn and the
talks work and the gates are open. Once the party has left, the town is not on
the map. If no other place is left on the map, the closed towns stay there, so
the party can always go on. Closing is worked out from the wins and is not in
the save: with the mod off the town is on the map again.

When a row closes a town or moves a main mission, the check plays the campaign
through without the maps, for each starting hero. It takes the worst order:
the mission that closes a town is won before a main mission is asked for. If a
main mission cannot be had, the mod is refused and the message says the row to
write. It takes a `when` on a global or a companion as met. With a mission of a
mod that moves the stage of the campaign it only warns. The check also warns of
an `[[inn]]`, `[[shop]]` or `[[hire]]` row nobody sees because its town is
closed by then, and its line for the town says `town 2 kaarg: closes after 90`
or `closed`.

#### Fields of the first game

The first game also takes new towns and can switch off a town other
than the starting town. Its full field list follows. It has no `stock` and no
`closes-after`.

| key | value |
|---|---|
| `id` | required; the town ID, 1 or more; one table per ID in a file |
| `key` | optional word for `town=`, 1–32 lowercase ASCII letters, digits or underscores. Use a fresh word for a new town. Shipped towns keep their words. |
| `description` | an installed description (`rom1`), or a `.json` file inside the mod read by the game's one town description decoder |
| `hooks` | `"chapters"`; any other value is refused |
| `offers` | `"chapter-keys"`; any other value is refused |
| `map-point` | one source: `{ object = n }` (an object of the world map), `{ record = true }` (the map description's record), or `{ point = [x, y], rect = [x, y, w, h] }`, a point and its click rect stated in world-map pixels |
| `name` | the town's title on the map and on the home scroll, in UTF-8; the game draws it in the install's font, and a character the font has no glyph for is refused; it is the fallback when `name-key` has no text |
| `name-key` | a text key of the mod's `text/<lang>/strings.toml`: the town's title in the play language, read from the language's text, else the other language; a record whose key has no text keeps `name` |
| `brief` | the town's description text on the world map, up to 400 characters; the fallback when `brief-key` has no text |
| `brief-key` | a text key of the mod's `text/<lang>/strings.toml`: the description in the play language, read from the language's text, else the other language |
| `picture` | a `.png` file inside the mod folder (`assets/towns/port.png`), drawn on the world map at the town |
| `opens-after` | the mission whose win opens the town; 0 is open from the start |
| `missions` | the missions the town's buildings offer |
| `cite` | the sources the record rests on, a list of strings |
| `off` | `true` switches the town off and stands alone in its table; `false` with other keys switches a town an earlier layer switched off back on |

A new town names `description`, `hooks`, `offers` and `map-point`. The merged
catalog passes the same checks as a shipped one, after each mod: the entry
format, the description and its rooms, the campaign's opening missions, one
town per mission, and a stated point and rect inside the picture of every
world-map mode. The `map-point` of a mission row or of a `[[mission-point]]`
table is read by the same reader and resolved by the same rule (see Moving a
mission on the world map).

Every town must be able to open. The towns with `opens-after = 0` are open
from the start, and they must offer at least one mission. A town opens when a
town already open offers its `opens-after` mission. A town that lists
`missions` offers those; a town that lists none offers every mission no town
lists. A mission no building of the campaign offers (missions 10 and 20 of
the stock campaign) is the campaign's own and counts as open from the start.
A town that lists the mission it opens after, or whose mission only such a
town offers, never opens and is refused.

A description file of the mod names its pictures by art key. A key that
starts with `mod:` reads a file inside the mod folder (`mod:assets/towns/east.bmp`);
every other key reads the install. A picture is a 24-bit BMP and a mask an
8-bit BMP, as in the install. A run-time-bound art entry cannot name a mod
file.

```toml
# Town 1 keeps everything but its name.
[[town]]
id   = 1
name = "West"

[[town]]
id          = 2
description = "assets/towns/east.json"
hooks       = "chapters"
offers      = "chapter-keys"
map-point   = { point = [430, 230], rect = [410, 205, 40, 30] }
name        = "East"
opens-after = 20
missions    = [31]
```

### Tavern rows

The same file holds `[[tavern]]` tables: the talks and quests of a town's
tavern. A row is one NPC record speaking in one chapter, and the mission it
offers. Layer 0 is the scenario's: each `[Mission<n>]` section's `InnNPC`
and `InnMission` pairs (REG-SCN-064). A row of a town the catalog holds as
layer 0 stands in the first town that offers its mission. A table adds a
row when no layer holds its key, changes the fields it names when one does,
or switches the row off with `off = true`.

| key | value |
|---|---|
| `town` | part of the key; the town whose tavern shows the row; absent, town 1 of the first game's catalog, Plagat |
| `chapter` | part of the key; the main mission whose chapter the row belongs to (30, 40, ...) |
| `from` | written instead of `chapter`: the row stands in that chapter and every later one. It is not offered while its quest is taken, on the available list; it stops for good when its mission is won. It names the row as `chapter` does, and over a row of one chapter it replaces the chapter. A later `chapter` record over such a row keeps the `from` |
| `npc` | part of the key; the NPC record that speaks; a chapter names a record in one town, and a record of several rows there tells them apart by `order` |
| `order` | part of the key when stated, -64 to 64; absent, 0, the scenario's own rows; a negative order stands before them. Rows of one record in a chapter have distinct orders |
| `mission` | the mission the talk offers; 0 is a talk with nothing to give (REG-SCN-064). A heard mission is queued and registered on leaving the tavern (TAVERN-023, TAVERN-024) |
| `won` | missions that must all be won before the tavern shows the row, for example `won = [31]`; absent, the row shows at once |
| `when` | a list of conditions that must all hold (see "Tavern quests"); `won`, `global`, `class` and `sex` are members of the same list (see "Offer rows that wait on a global") |
| `talk` | the name of a dialogue of the mod's `dialogs/` folder the talk plays in place of the install's text (see "Tavern quests") |
| `lasts` | the row's lifetime in main missions from its chapter (see "Tavern quests") |
| `once` | `true` on a talk with nothing to give: the talk plays once, then the talker leaves (see "Report talks") |
| `speaker` | a speaker record of a mod (see "Speakers") that speaks for the row's NPC record in its `talk` (see "Tavern quests") |
| `off` | `true` switches the row off and stands alone in its table |

An NPC record may offer several missions in a chapter, one row each. The
tavern seats the record once and offers the row of the lowest `order` whose
mission is not won, not taken and not heard in the visit, and whose `won` and
`when` hold; once that mission is taken the record offers the next row's
talk, and with every row done it leaves. A SAVE holds the answer through its
wins and taken quests. The mage traitor of chapter 30 keeps the scenario's
row (mission 30, order 0) and gains a second:

```toml
[[tavern]]
town = 1
chapter = 30
npc = 22
order = 1
mission = 36
```

The talk of that row is `npc22m36.txt` or its `talk` dialogue. The editor's
Graph page gives a tavern row the field `more` (a mission), which adds the
record's next row with the next order; the Towns page names that row
`offer.TOWN.CHAPTER.NPC+ORDER`.

A row with `won` waits: the tavern does not seat its talker until the
campaign has won every mission of the list. A SAVE holds the wins, so a SAVE
and LOAD in the town keeps the answer. `won` must not name the row's own
mission, and names each mission once.

No other key is read; `text`, a speaker's name or a picture is refused as an
unknown key. `mission` may also be a string: the `key` of a mission row of
the same mod (see "Tavern quests"). The talk speaks the install's text at
`main/text/inn/npc/npc<NN>m<M>.txt`, with the mission, or the chapter for a
talk with nothing to give, as M. A row a mod adds or changes is refused at
launch, naming the mod, the file, the line and the row, when:

- its chapter, or the chapter `from` names, is not a main mission of the
  campaign;
- `won` names a mission that is not a mission section of the campaign;
- its NPC record speaks in another row of a chapter the row stands in, in
  another town or with the same `order`;
- its mission is not a mission section of the campaign, or its town does not
  offer the mission (see the rule above: a town that lists `missions`
  offers those, a town that lists none offers every other mission);
- its NPC record is not in the install's NPC table;
- its talk text is in neither the install nor a loaded mod. A mod carries a
  new talk text as an install file (see "Install files"). A `from` row with
  nothing to give needs the text of each chapter it stands in.

A row switched off is refused at launch when a companion join of a loaded
mod (`data/companions.toml`) waits for that talk in that chapter, in the
tavern and in the inn alike; the
refusal names the towns mod, its file, line and row, and the companions
mod with its file and line. The companions kind applies first, so the
towns layer sees every join. Before the join, her doll in the talk wears
her record if the campaign holds one, else the start of her catalog row.

Two mods that set one row need `load-after` or `requires`, as for towns; the
check prints each override. A row a mod adds shows in its own town's
tavern; a row of layer 0 shows in the town that offers its mission. A
quest accepted from a mod row is a mission record as any other, and a save
carries its talk and quest as the original's offer arrays do: the mod is
named in the save's mod mark, and a LOAD without it lists what is gone.

A save keeps the current chapter's offers as they were. A LOAD adds no row,
so a mod row of the loaded chapter shows from the next chapter or a new game.
This holds for the tavern's talk cells too: a save made without the mod
shows the same talkers with it as without it.

```toml
# The talk of NPC record 41 joins chapter 50's tavern of town 1.
[[tavern]]
town    = 1
chapter = 50
npc     = 41
mission = 0

# NPC record 32 of chapter 50 offers mission 31 instead of 51.
[[tavern]]
town    = 1
chapter = 50
npc     = 32
mission = 31

# NPC record 25's talk of chapter 50 is switched off.
[[tavern]]
town    = 1
chapter = 50
npc     = 25
off     = true
```

The mod carries `files/en/main/text/inn/npc/npc41m50.txt` and
`files/en/main/text/inn/npc/npc32m31.txt` (and the `ru` ones for a Russian
install), each in the part form of the install's talk texts
(`<part=1 npc=41>` and the words).

### Tavern quests

A tavern row hands out a mission of its mod as a quest (`DIV-6058`, first
game; an `[[inn]]` row of the second game takes the same `mission`, `talk`,
`when` and `lasts`, see "Inn rows"):

- `mission = "<key>"` names the mission row of the same mod with that
  `key`; the row gives that row's `number`. A key no mission row of the mod
  holds refuses the launch at the row's line.
- `talk = "<name>"` plays `dialogs/<name>.toml` of the mod, a dialogue in
  the form of "Interactive dialogues", in place of the install's talk text;
  its pages may offer replies (see "Talks with replies"). It plays by the
  code that plays a mission report: a page with `speaker` shows that NPC, a
  page without one is said by the row's `npc`, and a node's `voice` plays.
  The mission's reward, its row's `Payment`, closes the last page in the
  words of the world map's briefing card, which are the install's own:
  `Payment: 250` on an English install. A name the folder does not hold
  refuses the launch at the row's line.
- `when = [ ... ]` lists conditions that must all hold, each an inline
  table of one kind: `{ won = N }`; `{ global = id, cmp = C, value = V }`
  on a global the mod declares; `{ chapter = N, cmp = C }`, the current
  main mission compared with N; `{ companion = "<key>", in = "party" }` or
  `in = "met"`, a character key of the catalog in the party, or in the
  registry of met characters; `{ hero = "warrior" }`, `"mage"`, `"male"` or
  `"female"`, the starting hero. `cmp` is a trigger comparison code, 0 when
  absent.
- `lasts = N` is the row's lifetime in main missions from its chapter: the
  talk stands in N main missions and is not offered while its quest is on
  the available list; a taken mission not yet won stays on that list as
  long. Absent, the talk stands in its chapter and a taken mission stays two
  main missions, as an original side mission does (in the second game it
  stays until won); `lasts = 0` stands until its mission is won. When the
  check compares two rows of one NPC record, a row with `lasts` counts as
  standing from its chapter on.
- `speaker = N` names a speaker record of a loaded mod, 20000 to 99999
  (see "Speakers"), that speaks for the row's `npc` (`DIV-6108`): the
  talk's pages that name no speaker show its face, the row's talk cell
  draws its `figure`, the left panel shows its face, and a report of the
  row's mission has it as giver. The row's key keeps `npc`: the scenario's
  talk pairs and a SAVE name the install's record. A row with `speaker` and
  no `talk` keeps the install's talk text: the pages that text gives to the
  row's `npc` show the speaker's face, its other pages keep their own. A
  number no loaded mod holds refuses the launch at the row's line. The
  first game's talk window shows a face and no name.
- A page's `speaker` in the `talk` dialogue may name a mod's record too:
  the page shows its face, as any page of the dialogue folder does.
- `town` absent puts the row in town 1, Plagat.

A taken quest is a campaign record as any side mission, shown on the world
map at its point with its title and reward only once taken. A SAVE holds
the record and its age; the lifetime is read from the row.

The Towns page edits a tavern row's quest in place, each change one undo
step: the mission as a choice over the mod's mission rows with a key, Payment
as the gold the quest pays (`0..1000000`; it writes the named campaign
mission row's `Payment`), `lasts`, the talk as a choice over the `dialogs/`
files with an Open dialogue button that shows it in the dialogue window, the
speaker as a strip of the figures the tavern draws, where "None" leaves
`speaker` absent, and the town, where "Not stated (Plagat)" leaves `town`
absent. Add condition appends a condition of a chosen kind; each condition
shows its kind's fields and a Remove button. A value the launch check
refuses is refused in its words. A talk a row names cannot be deleted;
deleting a row takes out the dialogue it named and a voice only that
dialogue played. The dialogue tools take `folder = "dialogs"` for the same
folder (`docs/mods/MAPEDIT-MCP.md`).

```toml
[[tavern]]
chapter = 40
npc     = 41
mission = "smugglers"
when    = [{ won = 30 }, { global = 1, cmp = 4, value = 3 }]
talk    = "smugglers"
lasts   = 1
```

### Talks with replies

A page of a talk in `dialogs/` may offer replies, for a `[[tavern]]` row of
the first game and an `[[inn]]` row of the second alike (`DIV-7123`). They are
the `[[reply]]` tables of "Interactive dialogues" (`next`, `unavailable`, up
to four on a page) with these keys in place of a map's `do`, `once` and
`mark`, since a talk in town has no map:

- `take = true` takes the mission the row gives. When a reply of the talk
  takes it, opening the talk does not; a talk with no such reply gives the
  mission when it opens, as a talk without replies does. A `take` reply on a
  row that gives no mission refuses the launch, unless a `[[join]]` waits for
  the talk ([Joining at a tavern](#joining-at-a-tavern)). In the first game the mission
  is in the campaign at once, so a SAVE made in the tavern holds it.
  In both games the reply gives nothing if an earlier reply in the same talk
  made a global or companion condition of the row false.
- A companion due to join at the end of a talk joins at its `take` reply
  if it has one. This includes Iglez at NPC 22, topic 30. A reply cannot
  delay a join on entering the inn or leaving a mission. Replace or cancel
  such a coming with a `[[join]]` row (see "Campaign companions in the second
  game").
- `set = [ ... ]` changes globals of the mod, in order: `{ global = 1,
  value = 9 }` sets the value, `{ global = 1, add = 1 }` adds to it. The
  missions, the offer rows and the replies read them (see "Global
  variables"). A global the mod does not declare refuses the launch.
  A single repeatable reply can lead back to its page while its counter
  moves closer to a locked reply's threshold. For example, two presses
  of a reply that adds 1 can reveal an exit at 2. If no exit is open,
  repeating the same counter values cannot keep the talk open forever.
- `when = [ ... ]` holds the conditions of an offer row's `when`; all must
  hold for the reply to be offered. Both games check `party` against the
  current party and `met` against the party and its waiting records.
- A reply without `next` ends the talk. A reply with neither `take` nor `set`
  leaves the quest for later: the talk stays in the tavern or the inn.

A page with two or more shown replies is left only by one of them; one shown
reply is the page's button, and Escape chooses it too, also when it takes the
quest. The person asks again at every talk while his row is offered, in the
second game also after `take`, so `add` can count more than once: guard such
a reply with a `global` condition. The reward line closes each page with a
`take` reply; a talk without one shows it on every page that can end the
talk, by a reply without `next` or by its button. The town SAVE keeps what was chosen as the globals and the taken mission. A map's
dialogue refuses `take`, `set` and an offer row's conditions, and a mission
report still takes no replies.

In the editor the dialogue window shows the replies of a talk with "Takes the
quest", the conditions and the global changes, each with a Remove button.

```toml
# dialogs/smugglers.toml
[[node]]
id = 1
en = "Smugglers took the ford. Will you drive them off?"

[[reply]]
en   = "I will."
take = true
set  = [{ global = 1, value = 1 }]

[[reply]]
en   = "Who are they?"
next = 2

[[reply]]
en = "Later."

[[node]]
id = 2
en = "Deserters. They fear a warrior."

[[reply]]
en   = "Let me think."
next = 1
```

### Report talks

A tavern row with nothing to give (`mission = 0` or absent) and a `talk` may
carry `once = true` (`DIV-6103`; an `[[inn]]` row of the second game with a
`talk` and no mission takes it too): the talk plays the first time
the player opens it while its `when` holds, and then the tavern no longer
seats the talker for that row. The played mark is saved with the mod's
campaign state beside the mission reports' marks (see Mission reports), so a
SAVE and LOAD neither plays the talk again nor loses the mark. `once` on a
row that gives a mission, or on a row without `talk`, is refused at launch
naming the mod, the file, the line and the row; `once` must be `true` or
`false`. `lasts` keeps its meaning. A row without `once` plays at every
visit, as before. The Towns page shows the choice Plays: At every visit or
Once, one undo step, and the towns tools read and write it as `once`, 0 or 1.

```toml
# Talk on the completion of a task: once mission 31 is won, NPC 41 tells of it once.
[[tavern]]
chapter = 40
npc     = 41
when    = [{ won = 31 }]
talk    = "ford-cleared"
once    = true
```

### Shop and school rows

The same file holds `[[shop]]` and `[[school]]` tables: the missions a
town's shop and school hand out. They are the tavern row's type, read by the
same parser and judged by the same validator, with no NPC record. Layer 0 is
the scenario's: one row for each mission of a `[Mission<n>]` section's
`ShopMission` and `TCMission` (REG-SCN-064), in the first town that offers
the mission. The building hands out its first row that shows.

| key | value |
|---|---|
| `town` | part of the key; the town whose building hands the mission out |
| `chapter` | part of the key; the main mission whose chapter the row belongs to |
| `from` | written instead of `chapter`, as in a tavern row |
| `mission` | part of the key; the mission handed out, 1 or more |
| `won` | missions that must all be won before the building hands this one out |
| `off` | `true` switches the row off and stands alone in its table |

A table with only its key adds the row. To move a hand-out, switch the
install's row off and add another. The refusals are the tavern row's, without
the NPC record and the talk text. The shop speaks
`main/text/shop/npc31m<N>.txt` and the school
`main/text/training/npc34m<N>.txt`, N the mission handed out; for a mission
the install has no text for in that building, the mod carries the file under
`files/` (for example `files/common/main/text/training/npc34m31.txt`). Without it
the line is never handed out. The mod check warns about the line and names
the missing file. Only rooms that run `offer-on-entry` on entry try the next
eligible job, stopping at the first talk that opens. On a row a mod adds,
a part with no speaker uses the keeper's face, NPC record 31 in the shop
and 34 in the school. Changing an existing row's conditions leaves its
portrait rules unchanged.
A shop or school row is also refused when its building would hand out the
same mission twice in one chapter of the same town, as a `from` row would
over a row of a later chapter.

A `[[shop]]` row with `things` instead of `mission` keeps items on sale, in
both games. `things` is a list of item names: keys of `[[thing]]` rows or any
other item name. While the row stands, each entry of the shop finds one unit of
each on its shelf beside the drawn stock; a bought one is there again at the
next entry. Once the row's town or condition does not hold, the next entry takes
the row's unit off the shelf. `town`, `chapter` or `from` and every condition of a tavern row
(`won`, `global`, `class`, `sex`, `when`) may be stated; what is left out does not limit
the row. It takes no `mission` and no `off`. Any number of such rows stand
side by side, and each mod's rows add to the others'. A shop met on a map
sells no such items.

```toml
# Every shop sells the Stormcaller once mission 20 is won.
[[shop]]
things = ["stormcaller"]
won    = [20]
```

```toml
# The shop no longer hands out mission 31 in chapter 30.
[[shop]]
town    = 1
chapter = 30
mission = 31
off     = true

# The school hands it out instead, from chapter 30 on; it is not offered
# while mission 31 is taken. files/common/main/text/training/npc34m31.txt
# holds its talk text.
[[school]]
town    = 1
from    = 30
mission = 31

# NPC record 41 gives main mission 30 once side mission 31 is won.
[[tavern]]
town    = 1
chapter = 30
npc     = 41
mission = 30
won     = [31]
```

`againrom -check` refuses a row whose `won` names a mission the campaign with
the mod does not hold, for example `mod "m": data/towns.toml:1: tavern row
town 1 chapter 30 npc 22: won names mission 77, which is not a mission
section of the campaign`. The original has no condition on a hand-out
(`DIV-4925`, `DIV-4926`).

### Inn rows

On the second game the same file holds `[[inn]]` tables: the option rows of
the towns' inns. A `[[tavern]]` row and an `[[inn]]` row are one row type,
read by one parser and judged by one validator; the tavern row is its reduced
shape, one chapter of one town. A catalog names the table its rows take
(`offer-table`), and a table of the other game is refused. Layer 0 is the
catalog's own rows, `pkg/game/towncatalogs/rom2.json` key `offers` under
`"offer-table": "inn"`: the stage bodies of the inn's
entry (stages 10, 30, 40, 50, the body stages 60, 70 and 80 share, 90, 100
and 110), the town 3 talks of NPC records 5 and 675 after stage 60, and the
town 2 mission talks of NPC records 2022 and 22 (R2-ENGINE-161,
R2-ENGINE-215 to R2-ENGINE-228). The inn shows, in row order, every row the
party's town, the stage (bank slot 768) and the bank admit, then the hire
actors of the hire bank. No row offers a hire; a `[[hire]]` table changes
one (see Hires of a mod). The four-way mission talks of
NPC record 2022 (topics 74 to 77, 84 to 87 and 93 to 96) and topics 81 and
82 of layer 0 also name the starting hero they show for, hero conditions of
their `when` list, read in the bank slots the catalog's `hero-slots` names
(776 nonzero for a mage, 781 for a female hero, R2-ENGINE-217,
R2-ENGINE-424). A row of the table that names neither `zero` nor `nonzero`
keeps a layer 0 row's hero conditions. The hero slots hold a fighter or male
hero in `zero` and a mage or female hero in `nonzero`, so a row that names
`zero`, `nonzero` or both replaces that part of the hero conditions with the
list it names: a hero condition a list it names reads goes, and one a list
it does not name stays. A table adds a row when no
layer holds its key, changes the fields it names when one does, or switches
the row off with `off = true`. A row a mod adds comes after the rows of
layer 0.

When a mod adds or changes one of two topics of the same NPC, the selected
seat decides which talk opens and which mission it gives. Two unchanged
original topics still use the first one (R2-ENGINE-498). The inn keeps its
bank checks from entry. It checks mod globals and companions again when
showing and taking an offer. A reply can hide or reveal a row during the
same visit. A `take` reply grants the mission before its own `set` changes.

| key | value |
|---|---|
| `topic` | part of the key; the talk's topic, and for kind 3 the mission it makes available. A row with `mission` leaves it out |
| `mission` | the mission the row makes available, by the key of a mission row of the same mod or by its number. It gives the row its `topic` and `kind = 3`, so the row states neither, and a mission with a new number keeps its row |
| `npc` | part of the key; the NPC record that speaks, from 1 |
| `kind` | 0, a talk; 3, a talk that makes mission `topic` available. A row that does not set it is a talk |
| `town` | the town whose inn shows the row; 0 or absent shows it in every town. A row of the game without one stays out of the towns mods add |
| `stages` | the stages the row shows at, each from 1. Omit for every stage. The stage is the number of the next main mission, 30, 40 and so on. A job gets a warning if none allows a visit to that inn |
| `order` | -64 to 64; absent, 0, as every row of the game. Once a row of an `npc` in an inn states an order, the talks of that `npc` there take turns (see below) |
| `lasts` | the row's lifetime in main missions from the one number in its `stages`; `0` until its mission is won (see below) |
| `from` | first stage at which the row shows, inclusive. Replaces `stages`. A mission talk with this floor closes after its own win |
| `when` | conditions including `{ companion = "npc22", in = "party" }` or `in = "met"`. See Campaign companions in the second game |
| `won` | missions that must all be won before the row shows, also after a town save and load |
| `after` | from 1, the row shows only at a stage above it |
| `zero` | bank slots (0 to 1023) that must hold 0 |
| `nonzero` | bank slots that must hold a value other than 0 |
| `one` | bank slots that must hold 1 |
| `any` | bank slots of which at least one must hold a value other than 0 |
| `talk` | a dialogue of the mod's `dialogs/` folder that plays in place of the town text, as a tavern row's does (see "Tavern quests" and "Talks with replies"); the row then needs no section of the town text |
| `once` | `true` on a row with a `talk` and no mission: the talk plays once, then the inn no longer offers it, also after a load. Other talks of the same `npc` stay. The mark is made when the talk opens, so leaving it early counts as heard |
| `speaker` | a mod's speaker record, 20000 to 99999, whose face stands for the row's `npc`: on the pages of `talk` that name no speaker, or on that record's own pages of the town text. The figure at the inn's seat stays the NPC record's, and a speaker with a `figure` of its own brings a warning |
| `off` | `true` switches the row off and stands alone in its table |

An `npc` whose talks take turns has one seat (`DIV-6355`). It offers the row of
the lowest `order` whose mission is neither won nor on the map, or whose talk
gives nothing and still holds. Take the job, and the next one shows in the same
visit. When none is left, the last job taken stays until the player leaves the
inn, and then the seat goes. A talk without `once` never ends, so put it last.
The game's own rows are order 0: a job that should come before a plain talk of
the game takes a negative order.
An `npc` without an `order` keeps a seat for each row. Hires do not take turns.
Two rows of one `npc` with the same `order` other than 0, a common town and a
common stage are refused at launch.

`lasts = N` offers the job from its stage through N main missions (`DIV-6058`).
A taken job is not offered again, and it leaves the map when the N-th main
mission is won. A job that two rows give stays while either row stands. Without
`lasts` the offer goes with its stage and a taken job stays. `lasts` needs one
number in `stages`. Any value but 0 is refused on a mission whose number ends
in 0: its win moves the campaign, and without it the player could never go on.
For the check of equal orders, a row with `lasts` counts as standing from its
stage on.

```toml
# NPC record 2108 gives his own job 31 first, then these two in turn. The
# first of them is lost once mission 30 is won.
[[inn]]
mission = "jetty"
npc     = 2108
town    = 2
stages  = [30]
order   = 1
lasts   = 1
talk    = "jetty"

[[inn]]
mission = "pier"
npc     = 2108
town    = 2
stages  = [30]
order   = 2
talk    = "pier"
```

In the editor, the Towns page edits inn rows (character, town, stage, conditions, order, lifetime, mission key, talk dialogue, speaker, how often the talk plays) and their talk text, one field for each language. A language other than the install's is edited when the mod holds its own `files/<language>/main/text/town.txt`, since the install holds the town text of one language only. The Campaign graph groups offers by town.
Each edit is one undo step. Saving the mod writes its towns file and any edited town text.

A list a table sets replaces the row's list. Without `talk` the row uses
section `npc<npc>talk<topic>` of `main/text/town.txt`.
A merged row is refused at launch, naming the mod, the
file, the line and the row, when its kind is not 0 or 3, its town is not a
town of the catalog, a stage is not positive or a slot is outside the bank.
A row a mod adds or changes is also refused, as a tavern row is, when:

- its kind is 3 and `topic` is neither a mission record of the world map nor a
  mission a mod adds;
- its NPC record is not in the install's NPC table;
- it has no `talk` and its section is in neither the install's town text nor a town text a
  loaded mod carries (`files/<language>/main/text/town.txt`, see "Install
  files"). The English and the Russian town texts do not hold the same
  sections: `npc520talk7` and `npc2006talk110` are in the English text
  alone (the rom2-en and rom2-ru installs, `main.res`).

The second game loads these rows with no scenario of the first game's kind:
its install holds no `scenario/scenario.reg`. The first game refuses
`[[inn]]` tables; its tavern talks are `[[tavern]]` rows.

```toml
# Town 2's inn at stage 30 also hears NPC record 520 on topic 7. The
# English town text holds that section; on a Russian install the mod also
# carries a town text that holds it.
[[inn]]
topic  = 7
npc    = 520
kind   = 0
town   = 2
stages = [30]

# NPC record 2108's stage 30 talk shows only while bank slot 927 holds 0
# and slot 533 does not.
[[inn]]
topic   = 31
npc     = 2108
nonzero = [533]

# NPC record 2110's stage 30 talk is switched off.
[[inn]]
topic = 39
npc   = 2110
off   = true
```

### Hires of a mod

A `[[hire]]` table of `data/towns.toml` changes a hired person or squad the game
already has: the price, the level, the number of men, the town, and whether he is
offered. It works in both games.

```toml
[[hire]]
hire  = 1
price = 100

[[hire]]
hire  = 1
from  = 40
price = 1000
level = "+1"
```

| key | value |
|---|---|
| `hire` | the hire's number: 1 to 15 in the first game, 1 to 20 in the second, 101 to 200 for [a mod's own](#a-mods-own-hires) |
| `from` | the first chapter (first game) or stage (second game: 10 or 30 to 110 in tens) the row holds at; without it the row holds from the start |
| `price` | gold for one man, 0 to 999999; 0 makes him free. In the first game also `"N%"`, N from 1 to 10000: that part of the game's price of the whole squad, rounded down |
| `level` | the level of the men hired from then on: 1 to 4 in the first game, 1 to 9 in the second, or `"+1"`, `"-1"` and so on from the level the game gives him then. A step stops at the first and at the last level there is |
| `full` | the men of the whole squad, 1 to 12; in the second game a hire is one man, and only 1 is taken |
| `town` | the number of the one town that offers him |
| `open` | `false` closes him until a script calls `set_hire(id, open=True)`. `true`, in the first game alone, offers the squad in every chapter |
| `off` | `true` alone removes the row an earlier mod gives under the same `hire` and `from` |

`hire` and `from` name the row, and a row states at least one value. Each value
is taken by itself: from the row of that hire with the highest `from` that is not
above the chapter or the stage and that states it. What no row states stays as in
the game. When two mods write one row, `load-after` must order them, and the check
names the override.

Twice as many mace guards in the first game, six where the game has three, at
130 hundredths of what the game would ask for six, and later a level better:

```toml
[[hire]]
hire  = 14
full  = 6
price = "130%"

[[hire]]
hire  = 14
from  = 50
level = "+1"
```

The check counts the whole squad in the dearest chapter the row holds in. There
these six cost 988000; with `"150%"` they would pass 999999, and the check
refuses the row.

How the values work:

- A level changes no price. Men already hired stay as they are: their number and
  their level are those of the hire until they are dismissed or come back.
- A larger `full` counts at once for a squad that is whole. One with losses gets
  one man back after each mission it stays at home. When `full` goes down or the
  mod is switched off, men a squad with losses still has stay until they fall.
- In the first game a won mission ends the squad of the Catapult or the Ballista,
  numbers 1 and 2, also of those that stand. One comes back after each mission it
  stays at home.
- `town` and `open` decide who is offered. Someone already hired stays hired.
- A script's word goes before a row: `set_hire` and `remove_hire` hold whatever
  the row says.

The money goes this way:

- The price stands at his seat. Hire takes it from the party's purse. With too
  little gold he cannot be hired; in the second game the Hire button is off and a
  double click on the seat plays the refusal.
- Fire before the march gives back what was paid, also after the price, the level
  or the chapter changed or the mod was switched off, and he can be hired again.
  Someone hired for nothing gives nothing back.
- The march spends the sum when the mission is won. A mission restarted keeps the
  hire and the sum. One left without a win keeps them in the second game; in the
  first the squads go home and the sum is spent. If he fell, it is lost too.
- A hire of the second game who rests after a mission refuses as before and shows
  no price.

The save stays a SAV. It counts at most the game's own number of men in a squad
and the game's own price, which the original reads; the true numbers stand beside them.

The campaign of the second game offers these hires. The game names all of them Mercenary, in Russian
Наемник (hire 7: Катапульта), so the table gives the name of the kind.

| hire | English | Russian | where | from stage |
|---|---|---|---|---|
| 1 | Crossbowman | Арбалетчик | town 2 | 30, after mission 20 |
| 2 | Swordsman | Воин с мечом | town 2 | 30, after the talk with NPC 22 about mission 30 |
| 3 | Druid | Друид | town 3 | 60, after mission 50 |
| 4 | Troll | Тролль | town 3 | 70, after mission 70 |
| 5 | Orc | Наемный Орк | town 3 | 70, after his own talk |
| 6 | Mage | Маг | town 2 | 60, after mission 60 |
| 7 | Catapult | Катапульта | town 2 | 110, after mission 100 |
| 8 to 20 | none | none | not offered | unknown |

Numbers 8 to 20 have a place in the campaign's memory, but the installed game holds
no person and no talk for them. Whether anything offers them is unknown.

In the first game 1 and 2 are the Catapult and the Ballista, which have no levels,
and 3 to 15 the rows `NPC03` to `NPC15`.

#### A mod's own hires

Numbers 101 to 200 are a mod's own hires, in both games. His row says who he is, and he
stands in the tavern or the inn beside those of the game.

The number belongs to the mod. Two mods may choose the same one, and each keeps his own men, sum
and stock in the save, but the two cannot be on together: the check refuses the later row and
names the other mod. Choose a number of your own, as the two examples below do. Only a mod that
loads after the other (`load-after`) may write its row under the same `hire` and `from`: the check
names what it overrides, and a mod that names another `character` or `unit` there makes the hire
its own.

Three archers of the first game, from chapter 50 on, 250 gold each:

```toml
# data/characters.toml
[[character]]
key  = "forest_archer"
row  = "NPC06"
name = "character.forest_archer"

# data/towns.toml
[[hire]]
hire      = 101
from      = 50
character = "forest_archer"
full      = 3
price     = 250
talk      = "archers"

# dialogs/archers.toml
[[node]]
id = 1
en = "There are three of us, and the forest fed us until now. We shoot well and eat little."
ru = "Нас трое, и до сих пор нас кормил лес. Стреляем метко, едим мало."
```

A swordsman of the second game who asks for nothing, in town 2 from stage 40 on:

```toml
# data/characters.toml
[[character]]
key  = "old_guard"
row  = "2MercenaryKnight50"
name = "character.old_guard"

# data/towns.toml
[[hire]]
hire      = 141
from      = 40
character = "old_guard"
town      = 2
talk      = "guard"
accept    = "guard_comes"
reject    = "guard_rests"
```

Copy [Forest archers](examples/forest-archers/) and [Old guard](examples/old-guard/) to `mods/` for these two, with
their names and talks.

| key | value |
|---|---|
| `character` | a key of the character list: a `[[character]]` of a mod, or an `npc<n>` of the game with a definition row of his own. A hero and a companion cannot be hired |
| `unit` | a creature instead, by the name a script gives it in `spawn_unit` |
| `weapon`, `shield`, `armour`, `wear`, `pack` | what he wears and carries, as in a member table of `party` (see Row gear); a creature takes none of them |
| `recovery` | the men a mission at home gives back to a squad with losses, 0 to 12; without it 1 in the first game and none in the second |
| `rest` | the missions he rests after a march, 0 to 9; without it none in the first game and 1 in the second |
| `figure` | the figure at his seat, written as a speaker's: `HeroFighter`, `HeroMage` or `Unit<n>`, one the tavern or an inn of the game draws |
| `talk` | a dialogue of the mod's `dialogs/` folder that Talk opens: what he tells of himself |
| `accept`, `reject` | the second game alone: the dialogue that opens when he is hired, and when he is asked while he rests |

The keys down to `figure`, one of `character` and `unit` among them, stand in his row with the lowest `from` alone. A later
row changes `price`, `level`, `full`, `town`, `open`, `talk`, `accept` and `reject`. Without a `price` he is free, and `"N%"` is refused, for
the game has no price of him. Without `full` he is one man. Without a `town` every town offers him. A family of
rows, as `NPC06` with `NPC06_1` to `NPC06_4`, gives him levels, which rise as those of the game do; a single row has none.
A creature with tiers has levels in the same way, a tier each, which rise with the chapter or the stage; one without tiers
has none.

A hire only a script opens, here two archers after mission 60 is won:

```toml
[[hire]]
hire      = 102
character = "forest_archer"
full      = 2
price     = 400
open      = false
```

```python
def on_between_missions(e):
    if e.mission == 60:
        set_hire(102, open=True)
```

- After a march a squad has the men who did not fall. In the second game one who fell is gone, as with the hires of the game,
  unless his row states a `recovery`.
- The name of a `[[character]]` is his name in the panels. Without a `figure` his seat shows the squad he is built like in
  the first game, and a person of his class in the second.
- Without a `talk` the Talk button is off at his seat, and without an `accept` he is hired without a word. A purse too short
  has no answer. In his dialogues a page that names no speaker is his own, with his picture. They may set the globals of the
  mod, cannot take a mission, and need their words in both languages.
- In a room with too few seats an own hire whom nobody hired stays away, the highest number first. Nobody of the game
  loses his seat.
- A save is a SAVX while a man of his is in the party or on the mission. When none is, he alone no longer makes it one;
  other things of a mod still can.
- With the mod off or the row gone he is not offered. Hired in a town of the first game, he leaves the party with his gear,
  and the load window names him; in the second game, where he joins at the march, his hire waits. He is hired again when
  the mod is on, once, with nothing more than he had. On a mission a person
  fights on to its end; a creature leaves as any creature of a mod does.
- With the mod off and another mod on that has a hire under the same number, the men of the first leave in the
  same way, and the hire of the other mod is a new one at his own price. Each comes back with his own mod. An
  older save does not name the mod of a hire: the mod that has the number at the first LOAD gets him.

`againrom -check` refuses, with the file and the line, a number the game has no
hire for, a value outside its range, a chapter or stage the campaign never comes
to, a level the hire has no row for, a town that does not exist, a squad dearer
than 999999, and in the second game `"N%"`, a `full` above 1 and `open = true`. Of an own hire it
also refuses a row that names nobody, an unknown character, creature, thing, figure or dialogue, a dialogue without words in
a language, `accept` and `reject` in the first game, and who he is in a later row. It
warns of a hire the campaign never offers, of a row that no chapter or stage can
show, of a level step that stops at the last level, of an own hire closed by `open = false` whom no script opens, and of a
town with more people than seats at a stage.

Copy [Hire price](examples/hire-price/) to `mods/hire-price/` for the prices above.
The Towns page of the map editor lists the `[[hire]]` rows under Hires: Add a hire makes a row, and a press on a row
opens its fields. A new hire takes a free number that depends on the mod, so two mods seldom meet on one.

### Offer rows that wait on a global

Each of the tables `[[tavern]]`, `[[shop]]`, `[[school]]` and `[[inn]]`
reads the same condition keys into the row's one list of conditions, which
must all hold: `won`, `global`, `class` (`"fighter"` or `"mage"`, as
`{ hero = "warrior" }` or `{ hero = "mage" }`), `sex` (`"male"` or
`"female"`) and `when` (see "Tavern quests"). A key a table sets replaces the
conditions that key states, and the editor writes each condition back under
the key it was read from. The hero of a hero condition is the party's
starting hero in the first game and the one the bank's hero slots hold in
the second.

A `[[tavern]]`, `[[shop]]`, `[[school]]` or `[[inn]]` row may carry one
condition on a global its mod declares (see "Global variables"):

| key | value |
|---|---|
| `global` | `{ id = N, cmp = C, value = V }`: the global's id, a trigger comparison code (0 equals, 1 does not equal, 2 is greater than, 3 is less than, 4 is at least, 5 is at most; 0 when absent) and an int32 value (0 when absent) |

The row is offered only while the global compares true with the value.
The campaign reads the latest value left by a won mission or a town reply,
or the declared initial if neither has set it. A row leaves the list when
its condition fails and returns when it holds again. A row without
`global` is offered as before. The launch refuses a
row naming a global its mod does not declare, naming the mod, the file, the
line and the row. A save holds no copy of the condition; the global's value
is saved as every global's is (`DIV-5765`).

```toml
# The school hands out mission 33 while the mod's global 2 is at least 3.
[[school]]
town    = 1
chapter = 30
mission = 33
global  = { id = 2, cmp = 4, value = 3 }
```

In the map editor the Campaign graph's hand-out form shows "While global"
when the mod declares a global: the global by name, then the comparison by
word and the value. The Globals page lists such a row among the global's
users, so a global a row names is not removed.

### Town description format

A description is one JSON object, read by the game's one town description
decoder. A field the format does not name is refused with the file and the
reason.

| field | what it holds |
|---|---|
| `town` | the description's name, a string |
| `view` | `{ "size": [w, h] }`, the picture size in pixels |
| `clock` | `{ "period-ms": n, "compare": "greater" }`; `compare` is `greater` or `at-least` |
| `random` | named random sources: `name`, `source` (`host`, or a generator with `multiplier`, `increment`, `shift`, `mask`) |
| `art` | named pictures: `name`, `format`, `key`, and for a series `first` and `count` |
| `mask` | `art` (a mask picture) and `bytes`: each `{ "byte": n, "hotspot": name }` maps a mask byte to a hotspot |
| `hotspots` | `name`, `row` (the row of the keyboard order), `tip` or `no-tip`, `click` and `hover` lists of operations |
| `pointer`, `sounds`, `actors`, `step` | the pointer shapes, sound slots and triggers, animated actors and the per-tick steps of a scene |
| `layers` | the order the scene is drawn in: `art` or `actor`, `mode`, `at`, `clip`, `when` |
| `music` | `track`, or `tracks` with `by` naming the value that chooses |
| `square` | `name` and `enter`, the steps that put the party on the square, and an optional `pane`, as a room's |
| `rooms` | the rooms reached from the square, below |
| `save` | `admitted-when`, a condition |

Art `format` is one of `picture`, `series`, `sprites`, `frame`, `mask`. A
layer `mode` is `copy` or `over`. A key that starts with `mod:` reads a file of
the mod; any other key must be an entry of the install, and a key the install
does not hold is refused at `-check`. A `music` track and a sound slot `key`
are likewise checked against the install's music and sounds.

A click operation is an object with one of `room` (go to the named room),
`hook`, `menu`, `dialogue`, or `if` with `then` and `else` lists. A room has
`name`, `page`, `enter` and `exit` step lists, an optional `scene` (the same
fields as the top level: `view`, `random`, `art`, `sounds`, `clocks`, `actors`,
`layers`), `art`, `music`, `seats`, `buttons` and `pane`. A step is
`{ "hook": name }` or `{ "composer": "reset" }`.

A button named `sleep` is the town's Sleep, which restocks the shop; its word
is `tavern.sleep`. The first game's tavern always takes the shipped first
town's buttons, whose first is Sleep; a `tavern` room's own `buttons` do not
change them.

A room's optional `pane` is the character pane its page shows: `rect`, the
pane's rectangle `[x0, y0, x1, y1]`; `book`, `true` when the pane has the
spellbook corner; and `font`, where `"install"` draws the pane's arrows and
mode box in the game's own font and leaving it out draws them in the character
generator's font. The pane's drawing, its doll and item drop, its picker
arrows, its mode corner and its book corner all stand on `rect`. A shop pane
with `"book": false` has no spellbook: no corner, the B key does nothing and
the spell strip does not open. In a `chapters` town a `tavern`, `shop` or
`school` room without `pane` takes the same room's pane of the shipped first
town: `[480, 238, 640, 480]`, the book in the shop only, the game's own font.

`page` is `tavern`, `shop`, `school` or `world-map`. Hooks are
`gate-closed`, `release-audio`, `set-room`, `talk-clear`, `tip`,
`school-reset`, `shop-shelf`, `shop-interior`, `faces`, `offer-on-entry`,
`mission-report`, `tavern-interior`, `tavern-detail-clear`, `tavern-selection`, `navigate`,
`inn-queue-commit`, `trade-cancel`, `dialogue-reset`, `tavern-leave`,
`shop-reset` and `school-leave`. The conditions are `gate-open` and
`save-admitted`; the values are `shop-chosen`, `member-class` and
`school-hover`; the events are `rack`, `merchant-yes`, `merchant-no`,
`train` and `class-change`. An unknown name is refused with this list.

A town with `hooks = "chapters"` needs the rooms `tavern`, `shop`, `school`
and `gates`, and the check refuses a description the game cannot play:

- the square's `enter` and every room's `enter` run the hook `set-room`, or
  the party never stands on the square or in the room;
- the `gates` room's `enter` runs the hook `navigate`, or the gates never
  open the world map;
- the `tavern`, `shop` and `school` rooms each have a `scene`, because their
  pages are drawn from it;
- a `pane` of those rooms has `rect` `[480, 238, 640, 480]`, because the
  pages' own controls fill the rest of the screen; only the `shop` pane may
  have `"book": true`, and no pane has a `book_offset`;
- a `pane` of the square has the same `rect`, no `"book": true` and no
  `book_offset`;
- the `school` scene has the actors `column` (program `target`), `training`
  (`training`), `diamond` (`bounce`) and `shine` (`cycle`).

Within a scene, each nonempty name must be unique across actors, members
of `pendulum`, `families` and `selector`, and variants of `training`.
In a `training` variant, `column-at` is the frame that starts the column
moving and must satisfy `0 <= column-at < transition-count`.

The smallest working description follows. It draws the square from
`art/square.bmp` (24-bit BMP), the rooms from `art/room.bmp`, the hotspot mask
from `art/mask.bmp` (8-bit BMP, using the bytes 128, 144, 160 and 176) and the
school actors from `art/frame0000.bmp` and `art/frame0001.bmp`. The square,
room and mask pictures are the full 640 by 480 view; the frames may be any size.
`-check` names each mod picture of the wrong size and gives its actual and required dimensions.

```json
{
  "town": "east",
  "view": { "size": [640, 480] },
  "clock": { "period-ms": 100, "compare": "greater" },
  "art": [
    { "name": "square", "format": "picture", "key": "mod:art/square.bmp" },
    { "name": "mask", "format": "mask", "key": "mod:art/mask.bmp" }
  ],
  "layers": [{ "art": "square", "mode": "copy" }],
  "mask": {
    "art": "mask",
    "bytes": [
      { "byte": 128, "hotspot": "tavern" },
      { "byte": 144, "hotspot": "shop" },
      { "byte": 160, "hotspot": "school" },
      { "byte": 176, "hotspot": "gates" }
    ]
  },
  "hotspots": [
    { "name": "tavern", "row": 0, "no-tip": true, "click": [{ "room": "tavern" }] },
    { "name": "shop", "row": 1, "no-tip": true, "click": [{ "room": "shop" }] },
    { "name": "school", "row": 2, "no-tip": true, "click": [{ "room": "school" }] },
    { "name": "gates", "row": 3, "no-tip": true, "click": [{ "room": "gates" }] }
  ],
  "square": { "name": "square", "enter": [{ "hook": "set-room" }] },
  "rooms": [
    {
      "name": "tavern", "page": "tavern",
      "enter": [{ "hook": "set-room" }],
      "scene": {
        "view": { "size": [640, 480] },
        "art": [{ "name": "inside", "format": "picture", "key": "mod:art/room.bmp" }],
        "layers": [{ "art": "inside", "mode": "copy" }]
      }
    },
    {
      "name": "shop", "page": "shop",
      "enter": [{ "hook": "set-room" }],
      "scene": {
        "view": { "size": [640, 480] },
        "art": [{ "name": "inside", "format": "picture", "key": "mod:art/room.bmp" }],
        "layers": [{ "art": "inside", "mode": "copy" }]
      }
    },
    {
      "name": "school", "page": "school",
      "enter": [{ "hook": "set-room" }],
      "scene": {
        "view": { "size": [640, 480] },
        "random": [{ "name": "training", "source": "host" }],
        "art": [
          { "name": "inside", "format": "picture", "key": "mod:art/room.bmp" },
          { "name": "column", "format": "series", "key": "mod:art/frame%04d.bmp", "first": 0, "count": 2 },
          { "name": "diamond", "format": "series", "key": "mod:art/frame%04d.bmp", "first": 0, "count": 2 },
          { "name": "fighter-tr", "format": "series", "key": "mod:art/frame%04d.bmp", "first": 0, "count": 1 },
          { "name": "fighter-m", "format": "series", "key": "mod:art/frame%04d.bmp", "first": 0, "count": 1 },
          { "name": "mage-tr", "format": "series", "key": "mod:art/frame%04d.bmp", "first": 0, "count": 1 },
          { "name": "mage-m", "format": "series", "key": "mod:art/frame%04d.bmp", "first": 0, "count": 1 }
        ],
        "sounds": { "slots": [{ "name": "rotate", "source": "school-training", "key": "town/school/rotate.wav", "untracked": true }] },
        "clocks": [{ "name": "gate", "period-ms": 83, "compare": "greater", "rebase": "every" }],
        "actors": [
          { "name": "column", "program": "target", "art": "column", "frames": 2, "endpoints": [0, 1],
            "value": "member-class", "wait": { "base-ms": 83, "compare": "greater" } },
          { "name": "training", "program": "training", "clock": "gate", "column": "column", "slot": "rotate",
            "value": "member-class", "delay": { "draw": "training", "raw": 32768, "divide": 10 }, "delay-ms": 3000,
            "hold-pick": { "draw": "training", "raw": 32768, "form": "scaled", "n": 20, "base": 20 },
            "variants": [
              { "name": "fighter", "transition": "fighter-tr", "transition-count": 1, "idle": "fighter-m", "idle-count": 1, "column-at": 0 },
              { "name": "mage", "transition": "mage-tr", "transition-count": 1, "idle": "mage-m", "idle-count": 1, "column-at": 0 }
            ] },
          { "name": "diamond", "program": "bounce", "art": "diamond", "frames": 2 },
          { "name": "shine", "program": "cycle", "frames": 1, "wait": { "base-ms": 300, "compare": "greater" } }
        ],
        "layers": [{ "art": "inside", "mode": "copy" }]
      }
    },
    {
      "name": "gates", "page": "world-map",
      "enter": [{ "hook": "set-room" }, { "hook": "navigate" }]
    }
  ]
}
```

Two mods that set one field of one town, or add the same new `id`: the later
mod wins only when it loads after the earlier one through `load-after` or
`requires`, directly or through another mod, and `againrom -check` prints
an `override:` line naming the town, the field and both mods. Otherwise the
launch is refused naming both mods and the field. Two mods that set
different fields of one town need no order, except a town another mod adds:
a mod that changes that town must load after the mod that adds it.

Refused, naming the mod, the file and the line:

- switching off town 1, the campaign's starting town, or switching off a town
  no layer holds;
- an unknown key, a wrong type, a table that changes nothing, `off = true`
  with other keys, and one `id` twice in a file;
- a description file the mod does not hold, a description that is not shipped,
  a `mod:` picture the mod does not carry, a picture key, music track or sound
  key the install does not hold, and a description the game cannot play (see
  Town description format);
- `hooks` other than `"chapters"`, `offers` other than `"chapter-keys"`, and
  a `name` with a character the install's font has no glyph for;
- a merged catalog that fails a catalog check, a town that can never open,
  towns open from the start that offer no mission, and a stated point or
  rect outside the world map.

A save written with a towns mod carries the mod mark. A LOAD without the mod
refuses with the mod named.

## Speakers

`data/speakers.toml` holds a mod's own speaker records. The game reads the file beside `mod.toml`;
the entry script names it nowhere. A message tag `<npc=N>` names a record by its `id`.

```toml
[[speaker]]
id = 20000                     # 20000 to 99999; the numbers below are the game's records
name = "Karl"                  # shown in the editor's speaker lists
picture = "assets/speakers/karl.png"  # a PNG of 72x96 pixels; may be left out with map and unit
map = "maps/en/ambush.alm"     # by choice, with unit: the map's path in the mod
unit = 12                      # the unit's script number on that map, 1 to 65535
figure = "HeroMage"            # by choice: the tavern sheet a tavern row's talk cell draws it in
origin = "second-game:44"      # optional, written by the editor: the speaker of the other game it is a copy of
```

`figure` names the sheet the first game's tavern draws a talker in when a tavern row names the
record as its `speaker` (see "Tavern quests", `DIV-6108`): `HeroFighter`, `HeroMage` or
`Unit<n>`, one of the sheets the tavern loads (n is 1 to 15, 29, 30, 32, 41 to 44, 52, 61, 62
or 64; `TOWN-470`). The cell picks a shipped animation whole (`TAVERN-TALKPIC-016`): it reads no
sex and paints no worn item, so a record has no `wear` key. Without `figure` the cell draws its
ground alone. Any other value refuses the launch at the record's line. The
sheets are the install's own animations and this guide shows none of them. To
see one, take a `frame` of a tavern that draws the record (section Headless
runs). The Speakers page picks
`figure` from the same list; None leaves it absent. A record a tavern row names is not removed.

A record with `map` and `unit` is bound to that unit: the unit is the speaker. `unit` is the number
a script names the unit by, not its place in the map's unit list, so the record stays with the unit
when other units are added, moved or deleted. A number held by more than one unit of the map names
none of them. A record without `map` and `unit` needs a picture and draws it.

A message or dialogue line that names a bound record, in a mission whose mod row names the record's
map, shows the unit itself, in this order:

1. The unit is alive: his figure in what he wears now, or a creature's info window picture.
2. The unit is dead or gone: his placement's figure with nothing worn, or the creature's class
   picture. The line never shows another unit.
3. No figure is composed (the mission plays another map, no placement holds the number, or the
   install lacks the figure): the record's `picture`, and without one an empty face pane.

Units of one class bound to records of their own each show their own figure. A save holds the
record's number in the map's message text and no picture; a load shows the face the units of the
save give. In the map editor, clicking a unit no record shows with the speaker pick writes a row
of the map's own speakers record, in any map and with no mod ("Speakers inside the map"); a unit
with its own bound record is picked as that record. A record with a picture is added on the
Speakers page, from a PNG path, into the mod. While the mod's records did not load (a bad
picture, a failing script) the editor adds no such record and states why. The Speakers page gives
a record a picture through the asset import.

The highest number is 99999: a message tag in the second game is read for five digits after `npc=`.
The editor gives a new record a number the mod's id decides: a stable hash of the id into the band
20000 to 99999 is the first number tried, and the search walks up from there, round to 20000 at the
top, past every number held by this mod's file, by the records the editor has loaded, and by the
`data/speakers.toml` of every other mod in the same mods folder. So two mods made apart do not get
one number by accident. A mod that names a number by hand keeps the merge rule above: the number is
one record and `load-after` decides which mod's record stands.

With the other game's install named (`second-game`), the Speakers page's **Import a speaker from the
other game** (`speakerimport`) lists everyone that game's messages can show with a face of his own: persons, companions,
traders, innkeepers, soldiers and creatures, each with his face, marked `(other game)`. A choice writes one unbound row:
a free number, the name, the face of the message window as a 72x96 PNG and `origin = "second-game:<number in that game>"`.
A second choice of the same speaker uses the row that stands, also after a rename. Many people of the second game have
only a service name there, such as `M40_Hima`: write the name you want into the row. The copy leaves out:

- the player's own character: his face is the one the player chose;
- the moving figures of the tavern, the shop and the trader: a row holds one still face, and `figure` names
  only the first game's own sheets;
- the voice, and a change of what he wears: the face stays as it was at the import;
- the name in a second language: a row holds one name, the one of the install it comes from. A name this
  game's font cannot draw becomes `npc<number>`.

### Which person speaks a line

To name one person of the map for certain, bind a number to his unit: 10000 to 19999 in the map itself
("Speakers inside the map"; the editor's speaker pick writes it) or 20000 and up in `data/speakers.toml`.
Such a line shows that unit whatever else stands on the map. The game's own numbers describe a person
and do not name one:

- `npc=21` is the hero; `npc=22` to `npc=26` are the companions of the first game.
- A number with a face (`npc=44`, `npc=67`) is anybody alive with that face. Of several, the one a
  condition of the message's trigger names speaks, else the first in the original's order, which
  changes when units are added to the map.
- `npc=1` and `npc=2` are the catapult and the ballista and show their picture. `npc=3` to `npc=15` are
  kinds of hired soldiers and name nobody on a map: the first living person of the map speaks. Do
  not use them for a person.

## Dolls

`data/dolls.toml` holds a mod's own paper dolls, the bare figure the inventory and character screens
draw for a hero or unit before its worn layers. A doll is one `[[doll]]` table:

```toml
[[doll]]
figure = "mfighter"            # mfighter, mmage, ffighter or fmage
face = 70                      # 64 to 127; a face the install carries is refused
picture = "assets/dolls/knight.png"
origin = "second-game:1003"    # optional, written by the editor: the doll of the other game it is a copy of
```

The picture is a 160 by 240 PNG whose pixels are clear or opaque, with at most 256 colours. A character
takes the doll by naming the face in `data/characters.toml` (`face = 70`) on a kind of the same figure folder;
worn layers are drawn over it as over an install's doll. The card of a person placed on a map offers the open mod's dolls of his
figure folder in its Face list, after the game's faces; a face whose doll the mod no longer holds is named there and by the
map check (`unit-face`). The Dolls page of the editor adds a doll from a PNG at the first free face, edits its figure and face, changes its
picture and removes it. Required mods also supply faces to the card and map check.
Adding or importing a doll skips their face numbers in the same figure folder.
The file can also be written by hand.

With the other game's install named (`second-game`), the page's **Import a doll from the other game** (`dollimport`)
lists every doll of that install's four figure folders, each with its picture and marked `(other game)`. A choice copies
the bare figure as a PNG and writes a row at the first free face of the same folder, with `origin = "second-game:<n>"`,
n being the folder's place times 1000 plus the face, as in the doll slot below. A second choice of the same doll uses the
row that stands. A worn item is drawn from the playing game's own layers, so a layer can sit differently on a doll of
the other game. A few of the second game's sheets hold a bust or a statue, not a whole figure; the picture shows it.
Without such an install the entry is shut and states why.

A map's trigger gives a unit a doll for the rest of its mission through one action (`DIV-6673`):

| node | kind | slots | effect |
|---|---|---|---|
| Change doll | action | unit, doll | the unit's inventory doll, its info picture, its face in the mission's talks and its figure on a shop or inn page over the mission draw the doll until the mission ends; doll 0 gives back the unit's own |

The doll slot holds the figure folder's place (mfighter 1, mmage 2, ffighter 3, fmage 4) times 1000 plus the face:
ffighter face 70 is 3070. The trigger wizard offers the action under Units as "Change doll", with the open mod's dolls
and "Reset to the usual doll" to choose from; the unit is the main hero (10001), a companion hero or any placed person.
The party never stores the doll: the town and the next mission draw the hero's own doll. A save taken in the mission
keeps each given doll in the SAV's script program (`Dolls`), and its LOAD draws the same doll; the save stays SAV. A
map with the action runs it as an extended map (`.almx`), and the same action and rules hold on a map of the second game.
When a unit dies, the doll a trigger gave it goes with it, a group that comes back wears its own dolls, and a fallen hero who returns in a network game keeps his.

## Structures

`data/structures.toml` holds a mod's own structure classes: buildings and still objects a map places as
type-4 records. The game reads the file beside `mod.toml`. A class takes a runtime class id above the install's
last one, in the order the rows are stated, leaving out the ids the world reads as behaviour (the wells, shops, inns, pointers and switches: 66 to 77 among them); `off = true` keeps a row's id. A map that places a class stores
that id, so delete a row only when no map places it, and add new rows at the end.

The first number is one more than the highest class id the install names, in its
structure registry or its Buildings table, and the rows of all active mods take
the next numbers in load order. On the second game's install the first mod class
is 180. The editor writes the number when you place the class. A map written by
hand must hold it: open a placed one and read it from
`--editor -map <map> -select Structure:<n> -snapshot <file>.png`. On a mod's
maps, placed buildings take the numbers of the mod's `requires` set and
translate at load (see Own numbers on a mod's maps).

```toml
[[structure]]
key = "tower"                 # 1..32 of a-z, 0-9 and _, starting with a letter
name = "Stone tower"          # a text key of text/<lang>/strings.toml, else shown as written
picture = "assets/structures/tower.png"
destroyed = "assets/structures/tower-ruin.png"    # optional, the same size
info_picture = "assets/structures/tower-info.png" # optional, at most 160x240
width = 1                     # 1..8 cells per side, at most 32 cells in the footprint
height = 1
full_height = 2               # picture rows in cells, height to 8, defaults to height
health = 100                  # 0..30000, indestructible if zero or omitted
hover = true                  # false: no info window; default true
origin = "second-game:4"      # optional, written by the editor; leave it out of a hand-written row
```

The picture is `width` x `full_height` cells of 32 pixels, cut row by row from the top; a PNG pixel with alpha 0
is see-through and the picture holds at most 256 colours at one reduction. Every cell of the footprint blocks and
is occupied. A mod class casts no shadow, plays no animation and has no use action. A class with health 0 and
`hover = true` shows its info window with the full-bar health of a class that cannot be hurt. The editor lists a
class with health under Structures and one without under Objects. Its Structures page adds a class from a PNG chosen
in the file picker, edits its lines with the keys `newstructure`, `structure.<n>.<field>` and
`structure.<n>.remove`, and removes it; removing a class a map places, or one whose removal moves a placed class's
number, asks first; the maps are not changed, and what they place keeps its old number. A save writes the rows and their pictures into the mod.

A class with no `info_picture` shows its own `picture`, scaled to fit and centred, in the right panel's portrait when the cursor is on it. The `name` of a row is a key of the mod's strings for the game language, shown as written when it is no key, so a Russian name is a `name` key with a Russian text in the mod's Russian strings.

A row the editor wrote for a class of the other game carries `origin = "second-game:<id>"`. The row is that class made the mod's own: placing it copies its picture, its ruin picture (when the other game has one), size and health into the row once, and the game then builds the class from the row alone, so no later value of the other game replaces a field of the row. What the modder sets in the row (picture, `destroyed`, `name`, `health`) is what plays; a class that had no ruin gets one by the Structures page's "No destroyed picture - add one" line, which imports a PNG of the picture's size, and "Replace the destroyed picture" changes an existing one. A destroyed structure draws the ruin picture; with none it keeps its picture.

The row also takes the class's own info window picture as `info_picture`; a class with the shared placeholder or with none takes none. A row an earlier import left without it gets it when the class is imported or placed again, unless the map picture was changed. Taking the info picture away on the Structures page ends `origin` with `;no-info`, and the row then stays without one; a picture removed by an earlier version leaves no such mark and returns.

The other game's classes list in the bar's Structures and Objects palettes, and its creatures in the Units palette
(see Creatures), in a group of their own and with the picture the class draws; choosing one arms the cell pick, and a click on the map places it, writing the mod's row
and its pictures the first time and reusing the row after. The editor marks the row it writes with `origin`, the
text `second-game:` and the class's id; only a row so marked is hidden from the main palette and reused for that
class, so a row written by hand with the same name stays listed and the class gets a row of its own. Structures, objects and creatures follow this one rule,
and so do the pages' imports and MCP: the first way a class comes in writes its row, every later one uses that row, and the editor says which of the two it did.
A row given another `name`, or switched off, is no longer the class's row, and the class gets a new one. A class imported through the Structures page draws its
picture in the palette at once, before and after Save mod.

## Objects

`data/objects.toml` holds a mod's own object classes: trees and decorations a map
places by its placement byte in the object grid. The game reads the file beside
`mod.toml`. The install's classes use placement bytes 1 to N (class id = byte - 1).
Each row takes the next free byte above the install's highest class, in the order
the mods state their distinct keys (off rows included, so switching a row off
leaves the others their byte). More rows than free bytes up to 255 is refused,
naming both counts. Unlike structures there are no reserved bytes to skip.
The map uses the placement bytes of the mod and its requirements. The game
translates them at load (see Own numbers on a mod's maps).

```toml
[[object]]
key = "pine"                         # 1..32 of a-z, 0-9 and _, starting with a letter
name = "Pine"                        # a text key of text/<lang>/strings.toml, else shown as written
picture = "assets/objects/pine.png"  # a PNG, 1 to 256 pixels on each side
origin = "second-game:12"            # optional, written by the editor: the other game's placement byte
tree = true                          # true: editor Trees list; false: Objects; default false
off = false                          # switches a row off and keeps its placement byte
```

The picture is one frame: centred on the cell horizontally, its bottom edge on the
cell's bottom edge. A pixel with alpha 0 is see-through, a half-transparent one is
drawn solid, and more than 256 colours are reduced to 256. A class plays no animation,
needs no destroyed picture and has no info window.

An object closes the cell it stands on, as the install's trees do. In the first game no
ground unit enters the cell. In the second game move kinds 1 and 2 (walking units and
ghosts) do not enter it and move kind 3 (flying units) does. The editor lists a mod class under Trees when
`tree = true` and under Objects otherwise.

The mod window's Objects page adds a class from a PNG chosen in the file picker (`newobject`), edits its name,
its list and its picture (`object.<n>.name`, `object.<n>.tree`, `object.<n>.picture`) and removes it
(`object.<n>.remove`); removing a class a map places, or one whose removal moves a placed class's byte, asks first.
The maps are not changed: a placed object keeps its old byte, so it draws as another class or draws nothing and still
closes its cell. `off = true` in the file takes a class out and keeps the other bytes.
With the other game's install named, the Trees and Objects palettes list its named classes after the game's own, marked
`(other game)`, and painting with one writes its row the first time. `objectimport` copies one of its classes from the page.
A row without `origin`, such as one an earlier import wrote, is the mod's own class. The class stands in the editor's
list at once and can be placed before the mod is saved. A save writes the rows and their pictures into the mod.

## Creatures

The mod window's Creatures page shows each creature with its pictures, edits
its name, [kind](#fields-in-scripts) and figures, and removes it with its files. If a map of the mod
places the creature, or one after it whose number the removal changes, the page
asks first and names the maps.

`data/creatures.toml` holds a mod's own creatures: a unit class and its Units row
under one id. A map places a creature by that id as its unit class and by `face`
as its tier. The install's classes and Units rows keep their ids; each row takes
the next id above the highest class id and Units type id, in the order the mods
state their distinct keys (off rows included). Ids end at 255; more rows are
refused, naming both counts.

On a mod's maps, placed creatures take the numbers of the mod's `requires` set
and translate at load (see Own numbers on a mod's maps).

```toml
[[creature]]
key = "wolf_5"                                  # 1..32 of a-z, 0-9 and _, starting with a letter
name = "Wolf.5"                                 # a text key of text/<lang>/strings.toml, else shown as written
sheet = "assets/creatures/wolf_5/sprites.256"   # the unit sheet: every frame of every direction
info_picture = "assets/creatures/wolf_5/info.bmp"  # optional: the info window's portrait
sounds = ["assets/creatures/wolf_5/sound1.wav", "", "", "", ""]  # optional: up to 5 WAV slots
face = 1                                        # 1 to 4: the tier; its colour table must lie beside the sheet
class = { Width = 64, Height = 64, MovePhases = 2, MoveAnimTime = [4, 4], MoveAnimFrame = [0, 1], AttackPhases = 2, AttackAnimTime = [4, 4], AttackAnimFrame = [0, 1], DyingPhases = 1 }
stats = [20, 40, 10, 10, 60, 100]               # the Units row by position, 1 to 64 ints
weapon = "Uncommon Wood Short Bow"              # optional: what it fights with, a weapon cell (see Item names)
spells = ["Fire_Arrow", "Heal"]                 # optional: the spells of its book, up to 31 (see Spell names)
skills = [20, 20, 20, 20, 20]                   # optional: fire, water, air, earth, astral, each 0 to 100
origin = "second-game:202"                      # optional, written by the editor
off = false                                     # switches a row off and keeps its class id
```

Beside the sheet the loader reads `spritesb.256` (the outline sheet, optional) and
the colour tables `palette.pal`, `palette2.pal`, `palette3.pal`, `palette4.pal`, one a
tier, stopping at the first absent one; `face` must name one it found. `class`
states the units.reg keys [the sheet needs](#the-sheet-of-a-creature); the engine sets `ID`, `File`,
`DescText`, `Sound`, `InfoPicture`, `Parent`, `Palette`, `Dying`, `InMapEditor` and `Index` itself
and refuses them in the row. A sheet with fewer frames than the class's animation tables address is
refused. A dead creature leaves itself as its corpse.

`stats` is the Units row, read by position counted from 1. A column left out or written as -1
keeps the game's default, shown in brackets. The engine writes the type id and face itself.

| Columns | What they hold |
|---|---|
| 1 to 4 | body (30), reaction (30), mind (20), spirit (20) |
| 5, 6 | health (30), health recovery period (100) |
| 7, 8 | mana (0), mana recovery period (50) |
| 9, 10, 11 | speed (10), turning speed (8), sight (5) |
| 12, 13, 14 | least damage, most damage, kind of damage: leave -1; 3 always hits; 2 is refused |
| 15, 16, 17 | chance to hit, defence, absorption |
| 18, 19 | attack charge time (8), attack relax time (4) |
| 20 to 24 | protection from fire, water, air, earth, astral |
| 25 to 29 | resistance to blade, axe, bludgeon, pike, shooting |
| 30, 31 | type id, face |
| 32 | side in cells (1) |
| 33 | way of moving (1): 1 walks, 2 ghost, 3 flies |
| 34 | dying time (8), at most 127: a save keeps no longer one |
| 35, 36 | withdraw and wimpy: health thresholds |
| 37 | radius in which it sees the invisible |
| 38 | experience for killing it |
| 39, 40, 41 | death gold: chance in percent, least sum, random span above it |
| 42 to 45 | death item: chance, lowest and highest price, kinds (the first game does not read them) |
| 46 to 48 | not read |
| 49 to 54 | three pairs of spell number and chance |

Column 6 also decides healing. With 0 there the creature never recovers health and a Heal spell
restores nothing (`healed 0`). `modify_hp` in a script heals it all the same.

A creature that flies is never chosen as a target by a melee unit of its own accord; a ranged one
does choose it. In the second game a person who is no mage and holds no bow or crossbow does a
flyer no harm. Nothing in `-check` warns of it.

A health below 0 is refused with the file and line. A creature of health 0 is never harmed by a
blow and no row of either game has it; scripts and a goal of the map that count a player's units
still count it. A save that already holds a creature of negative health opens, its maximum health 0.

`spawn_unit` with a row's `key` makes that row, also when another row has the same
`name`.

`weapon` does what the equipment string of a Units row of the game does: the weapon
adds its damage, gives its reach and its times, and casts the spell its braces name.
It lies in the creature's weapon slot and drops from the fallen as the game's own
creatures drop theirs; Sonic Beam, Flame Thrower and Boulder Thrower never drop.
`spells` fill the creature's book, from which it casts as the game's Dragon does;
`skills` are the power of its spells by school. A creature with mana pays for them.
The three spell and chance pairs of `stats` stay the game's own
way to give a creature without mana a spell; they hold spell numbers of the game the
mod runs on. A weapon or a spell the game lacks is refused. The Creatures page edits
all three.

The creature plays by the first game's unit rules: its stats row, its class's
animation and its sounds; a placed creature saves and loads as any unit of the mod.

### The sheet of a creature

A unit sheet is a `.256` file: draw one PNG per frame and pack them in order with
[`png2spr256`](#the-sheet-tools). Give all frames one 256-colour palette, clear pixels fully
transparent. `palette.pal` is an 8-bit BMP saved with that same palette: the game reads 256
colours from it, and a pixel of the sheet takes the colour of its own number there.

The directions of a frame run clockwise from north. The frames follow one another in this order:

| Block | Frames | Directions |
|---|---|---|
| standing | 16, one a facing | north, then each 22.5 degrees |
| move | for each direction `MoveBeginPhases` + `MovePhases` | 8: north, north-east and on |
| attack | for each direction `AttackPhases` | 8 |
| dying | for each direction `DyingPhases` | 8 |
| bones or idle | for each direction `BonePhases` or `IdlePhases`, one block for both | 8 |

With `Flip = 1` only the right half is drawn and the rest is mirrored: 9 standing frames (north to
south) and 5 directions in every other block.

The keys of `class` are `Width`, `Height`, `CenterX`, `CenterY`, `SelectionX1`, `SelectionX2`,
`SelectionY1`, `SelectionY2`, the phase numbers above, `Flip`, `TileSize`, `Z`, `Projectile`,
`ShootDelay`, `ShootOffset` and the pairs `MoveAnimTime` with `MoveAnimFrame`, `AttackAnimTime`
with `AttackAnimFrame`, `IdleAnimTime` with `IdleAnimFrame`. A pair states an animation: entry `i`
shows frame `AnimFrame[i]` of the direction's block for `AnimTime[i]` ticks. With one of the two
absent the creature does not animate that action.

### Creatures of the other game

With the mod page's `second-game` folder set on a first-game mod, the Units
palette lists the second game's Units rows in the group "Other game's creatures",
each with the picture its class draws at its face. Placing one writes a row with
`origin = "second-game:<Units row number>"` and copies into `assets/creatures/<key>/` the
class's sheet, outline sheet, the colour table of the row's face (as
`palette.pal`, so the row's `face` is 1 whatever the second game's face was), the
portrait and the sound slots, then states the class keys and the Units columns
this game reads (the rest dropped, short rows padded with -1). The first placement
writes the row; a later one reuses it, and the written row stays out of the
palette's other groups; a row of the same name written by hand lists as any mod row. The mod then plays the
creature with the second game's folder gone. A second-game mod does not list
first-game creatures: its map places a creature by a server id the row does not
carry.

The Creatures page takes the whole set in one step, even with no map open.
One Undo takes it back. The editor picks a free key for each new creature,
skipping keys in required mods and existing folders under `assets/creatures/`.
Of a creature the first game has too, the set holds the fifth tier only. Of every
other creature it holds all tiers. People, heroes and placed persons are not in
it. The page states how many creatures the set brings before the step. A creature
the mod holds already stays as it is. A creature that cannot be taken is named
with the reason, and the rest are taken. Each row needs its own class id up to
255.

A class whose bodies another class draws gets that class's dying and bone frames
after its own, in the nearest colours of its own table.

The row carries the creature's arms. The weapon goes by its name. A weapon the first
game lacks gives way to the one of the same row and material whose quality has the
nearest factors: `Good Wood Staff` becomes `Very Rare Wood Staff`. A weapon has the
reach of the first game's item table, so a staff reaches one cell less. The book and
the spell pairs of `stats` go by spell name, since the two games number the spells
apart; the magic skills stay the second game's. Ice Missile, Blizzard and Diamond Dust come
into the mod with the first creature that casts them, as the Spells page brings them.
Summon has no number in the first game: the creature is taken without it. The note of
the import and the creature's lines on the page name the weapon that stands in, the
spells that came and the ones that are missing.

## Base dump

The base dump writes what the installed game holds, in the format a mod
reads, so a mod starts from the game's own values instead of guessed ones.
Run the game from a terminal with `-dump-base` and a folder outside the
game folder:

```
againrom.exe -assets C:\Games\Rage -dump-base C:\Mods\base-dump
```

Without `-assets` the game uses the install it finds in the working folder
or beside `againrom.exe`. The game opens no window: it writes the folder,
prints one line per file, and exits.

The folder is a mod. Its name must be a valid [mod ID](#modtoml).
Both games write these files.

| file | what it holds |
|---|---|
| `mod.toml` | the manifest: `id` (the folder's name), a title, version `1.0.0`, `applies-to` naming the install it was taken from; no `entry` key is written |
| `data/towns.toml` | In the first game, full `[[town]]` tables followed by the scenario's `[[tavern]]` rows. In the second game, three `[[town]]` tables with `id` and `key`. |
| `assets/towns/<name>.json` | Each square and its rooms as described by the engine. A file takes effect only when a table names its path. |

In the first game, `description` names the installed description
(`rom1`) and `map-point` the world-map object (`{ object = 1 }`); no picture
or text is copied out of the install. `name` is the title the world map
draws for the town, written in UTF-8, so the Russian game's dump holds it in
Cyrillic letters. Loaded unchanged, the dump changes nothing a player sees
or a save holds, besides the mod mark for the towns file.

To make a mod from the dump:

1. Copy the folder and give the copy the mod's name. Set `id` in `mod.toml`
   to that name and change `title`.
2. In `data/towns.toml`, keep the `[[town]]` tables you change and delete
   the rest. In a table you keep, keep `id` and the keys you change and
   delete the others: each key a table names counts as set by your mod, and
   two mods that set one key of one town need `load-after` or `requires`.
   Keep a `[[tavern]]` table you change with `town`, `chapter` and `npc`.
3. Change the values.
4. Run `againrom.exe -check -mods <name> -mods-dir <folder holding it>`; a
   refusal names the file and the line.

The second game's dump loads unchanged. Add `name` or `name-key` and
`brief` or `brief-key` to an existing town to change its world map text.
Add any `[[inn]]` rows to the same file. The dump includes no talks.
[Lantern Port](examples/kaarg/) shows both edits without a script.

The dump refuses, writes nothing and names the reason when the folder:

- is the game folder, lies inside it, or lies inside any folder holding a
  game's archives;
- exists and is not empty;
- is an existing file;
- has a name that is not a mod `id`.

## Headless runs

A headless run drives the game from a scenario file, opens no window, plays
no sound, and prints what the game shows. It runs a mod's town through the
game's own screens and writes the frame the game draws, so a mod can be
checked on a machine with no display.

```
againrom.exe -assets C:\Games\Rage -mods east-town -mods-dir C:\Mods --headless scenario.json
```

`-assets`, `-mods`, `-mods-dir` and `-mods-accept-unmarked` mean what they mean
for a normal launch. Without `-assets` the game uses the install it finds in
the working folder or beside `againrom.exe`. The scenario file is read first:
a scenario the game refuses stops the run with exit code 2 before any install
is read. A step that fails stops the run with exit code 1 and the step's
number and command. A run that ends exits 0.

The output is split. The standard output holds one JSON line per step, in
order. The error output holds one trace line per step and the lines the game
itself prints when it loads, and begins with
`againrom: headless saves in <folder>` when the run has a saves folder.

### The scenario file

One JSON object. A key the format does not name is refused with the keys the
format accepts at that place. A path that is not absolute is read relative to
the folder of the scenario file.

| key | value |
|---|---|
| `version` | required; 1 to 11 in this build. A file keeps the commands of its version, so write 11 |
| `stage` | `frontend` (default) or `mission` |
| `assets` | `install` (default) or `synthetic`; `synthetic` is for the mission stage and reads no install |
| `window` | `{ "w": 1280, "h": 960 }`, the window's size in pixels; front-end stage, version 4 and later |
| `original_saves` | a folder; front-end stage only |
| `saves` | a folder; front-end stage only |
| `steps` | required; a list of steps, run in order |
| `mission`, `difficulty`, `mage`, `world` | the mission stage's own inputs, below |

The front-end stage drives the game as a player does: the main menu, the LOAD
list, the town, the world map, the generation screen, the game menu. It is
the stage a mod's town is checked on. The mission stage plays one campaign
mission's simulation with no screen above it: `mission` is the campaign
mission number (required with `assets` `install`), `difficulty` is `easy`,
`normal` or `hard`, `mage` is `true` when the hero opens as a caster, and
`world` is the authored world of an `assets` `synthetic` scenario.
`original_saves`, `saves` and `window` are refused there.

The mission stage takes `-mods` as the front-end stage does, so a mission is
checked under the mod with no window. The party is the opening hero and the companions
of that mission; a guest party a `[[mission]]` row declares is not seated. A `synthetic` scenario reads no install
and no mod.

```
againrom.exe -assets C:\Games\Rage -mods east-town -mods-dir C:\Mods --headless mission.json
```

```json
{"version":11,"stage":"mission","mission":10,
 "steps":[{"command":"report","name":"placed"}]}
```

### Saves

The `saves` key is the folder the run saves into and lists first in the LOAD
list. Without it the run uses the player profile's saves folder as the game
does, the `Againrom` folder beside the program when the program sits in the
install folder, and the run prints that folder on its first error-output line.
Name a folder of your own so that a test run writes nothing beside the program.

The `original_saves` key is the folder of original-format saves the LOAD list
shows after yours; the run only reads it. Without it that folder is the install
folder, so the install's own saves are listed. The `-saves` option sets the
saves folder too; the `saves` key wins when both are given.

A save row reads the save's description alone, with no town or mission after
it. The `load` command names a row by that text or by the start of it (below).
If a save opens with a list of changes, `load` prints the title and each row
on separate lines of standard error, closes the list and continues.

`saves` must not be the `original_saves` folder or lie inside it: that folder is
read-only, and a save there is refused (`refusing to write original-format save
under ...`).

### Steps

A step is one object with a `command` and the keys that command takes. A key
a command does not take is refused. Commands of the front-end stage:

| command | keys | what it does |
|---|---|---|
| `load` | `target` | opens the LOAD list and loads the row `target` names; refused when the game does not open |
| `activate` | `target`, optional `action` | Press the named control. Use `action` set to `"room"` for the built-in controls below. `select_control` works the same way. |
| `open_menu` | `target` | `game` opens the game menu from the map or a town; `load` opens the LOAD list |
| `key` | `key`, `ticks` | presses a key; from version 11 `ticks` holds an arrow key that many ticks |
| `pointer` | `action`, `at` | one edge of a mouse gesture at a place the game's own hit test finds |
| `select_member` | `id` | selects a party member on the map by the `id` a capture shows |
| `wait_ticks` | `ticks` | steps the map screen that many ticks; the map screen only |
| `wait_until` | `until`, `ticks` | steps the game until `until` holds or `ticks` steps pass (default 40000) |
| `create_character` | `character` | sets the generation screen's character |
| `save`, `save_open`, `save_edit`, `save_action`, `save_select` | `directory`, `name`, `target` | the SAVE list: `save` makes a new save titled `scenario-save-<time>` in one step; the others drive each step. `name` is the title; `save_select` takes a row's index, 0 being the Empty Slot; `save_action` `overwrite` answers the question before a save is replaced. The list writes only to the scenario's save folder, so `directory` may name no other |
| `abort_game` | none | ABORT GAME from the game menu, back to the main menu |
| `capture` | `name` | records the state under `name`, once per name, and prints it with the town, the units seen and the texts of the screen (below) |
| `frame` | `path` | writes the frame the game shows as a PNG (below) |
| `assert_state`, `assert_member`, `assert_inventory`, `assert_shop` | `state`, `member`, `inventory`, `shop` | fail the run when the state differs from what the key names |

Commands of the mission stage, which the refusal of an unknown command also
lists: `order`, `kill`, `kill_player`, `place`, `pick_item`, `heal`,
`assert_unit`, `assert_world`, `report`, `wait_ticks` and `wait_until`. A
refusal of an unknown key inside one of them lists its keys.

### Forms of each argument

`target` of `load` and `activate` on a list (the LOAD list, the game menu, the
picker, a town's rows): the text of the row, matched without regard to case,
or the start of it when the next character is a space (`GATES` for
`GATES     1 mission(s) available`); `@first` is the first row that can be
chosen. A row that cannot be chosen, or two rows that match, are refused with
the rows on the screen. Every text a run prints is UTF-8 on every install, and
`target` takes the text as a capture or a refusal lists it. Two controls with
one text, also buttons, movies and a mod's menu entries, are refused as
ambiguous.

On a square use `activate` with `mod:mod_id/fill_name` to open a matching
entry. On a mod page use the button ID as `target`. Capture or assert
`message` for the resulting text.

A row of a `ui.list` is chosen by `activate` with the text of the row as the
page shows it, without regard to case, or with the list's ID, a colon and the
row's number counted from 1: `{"command":"activate","target":"offer:2"}`. A
name that two rows have is refused with both numbers. Choosing a row is a
click on it: it sends no press. The list then holds the focus, so
`{"command":"key","key":"enter"}` presses the row for a list with `on_press`.
The rows are in `page` of a capture.

For the room's own controls use `{"command":"activate","action":"room","target":"next"}`.
The targets are `next`, `previous`, `character`, `book` and `pack`.
Omit `action` to press a mod button even if its ID is `next`.

`target` of `activate` elsewhere:

| screen | forms |
|---|---|
| main menu | the name of a button; the refusal lists them |
| a town's square | the row text, as above: `TAVERN`, `SHOP`, `SCHOOL`, `GATES` |
| a town's tavern and school | the label of a visible cell or button. A refusal lists them |
| a town's shop | the caption of a command button, without its amount. A refusal lists the captions. Use `pointer` with `at.shop` for items |
| the world map (after `GATES`) | `mission N` or `town N`, the number the card shows; `walk out to mission N` and `travelling to mission N` mean `mission N`. The party travels and the step ends when it arrives |
| a town's conversation | `dialogue` or `notice` closes it |
| a mission's dialogue | `notice` is Enter: it turns the page, or chooses the lit reply; a page with replies also takes the text of a reply, and the refusal of another target lists them |
| the mission screen's outcome panel | `victory`, `continue`, `exit to main menu`, `load game`, the text of a button, or `notice` |

`target` of `open_menu`: `game` or `load`.

`key` takes a name from this list, not case-sensitive: `enter`, `numpad-enter`,
`escape`, `esc`, `load`, `l`, `f1` to `f9`, `f11`, `f12`, `ctrl-f2`, `ctrl-f3`, `ctrl-shift-f4`, `ctrl-f5`
to `ctrl-f8`, `help`, `readout`, `fps`, `alt-enter`, `alt-backspace`,
`alt-f12`, `numpad-plus`, `numpad-minus`, `ctrl-numpad-plus`,
`ctrl-numpad-minus`, `c`, `cast`, `pageup`, `pagedown`, `up`, `down`, `left`,
`right`, `shift-left`, `shift-right`, `shift-home`, `shift-end`, `space`, `0`,
`numpad-0`, `ctrl-n`, `ctrl-o`, `ctrl-u`, `ctrl-h`, `ctrl-l`, `ctrl-f`,
`ctrl-w`, `ctrl-a`, `a`, `attack`, `r`, `retreat`, `d`, `defend`, `p`,
`patrol`, `f`, `grab`, `e`, `select-all`, `tab`, `shift-tab`, `backspace`,
`delete`, `home`, `end`, `autocast`, `w`, `weapon-swap`, `zoom-reset`,
`speed-reset`, `book`, `b`, `q`, `inventory`, `i`, `backquote`, `` ` ``,
`doll`, `j`, and `alt-` followed by a letter `a` to `z`. The refusal of
another name lists them. In a mission, `readout` (`f11`) and `ctrl-shift-f4`
act only while the cheats are unlocked. From version 11 an arrow key moves the
view as in the window: 12 map pixels a tick, a cell being 32. No command puts a key on a row of
the Keys page, so a run cannot give a mod's button its shortcut.

After a won mission the party may still be on its way over the world map, and `activate` answers
`town world map has no such control` with `available missions: []`. Hold an arrow to let it travel:
`{"command":"key","key":"right","ticks":900}`.

`action` of `pointer`: `hover`, `press`, `move`, `release`, `right-press`,
`right-move`, `right-release`, `middle-press`, `middle-move`,
`middle-release`, `wheel-up` and `wheel-down`, each with an optional `shift-`
prefix and then an optional `ctrl-` prefix (the map reads `ctrl-`; other
screens ignore it). The scenario runner and the game take this one list.

`at` of `pointer` names one place with exactly one of these keys, and may add
`offset_x` and `offset_y`, pixels added to the place it found. Naming none or
two is refused with this list.

| key | place |
|---|---|
| `spell` | the spellbook cell of this spell number (1 to 65535) |
| `doll_slot` | slot 1 to 12 of the map screen's doll |
| `doll_box` | the doll box, on no slot |
| `pack_cell` | the pack bar's cell, counted from 0 |
| `pack_code` | the pack bar's cell holding this item code |
| `ground` | the first free place of the map view, scanning its rows from the top left in steps of 4 pixels, past the boxes and the edge-scroll bands |
| `shop` | `{ "surface": s, "index": n, "code": c }`; `s` is `doll`, `doll_box`, `shelf`, `pack`, `table`, `picker_prev`, `picker_next`, `shelf_pick`, `button` or `merchant`; `index` counts from 0 (from 1 for `doll`) and `code` names a `shelf`, `pack` or `table` cell by its item |
| `shop_idle` | a place on the shop's frame that is no control |
| `world_map_mission` | the scroll for this mission number, including its briefing |
| `world_map_town` | the return-to-town card, absent during a briefing and its travel |
| `world_map_miss` | a place on the world map that is no card and no region |
| `document` | `left`, `right` or `ok` of the documents panel |
| `tip_close` | the Close button of the tip panel a town opens with |

`activate` has no name for a button of the map screen, a mod's corner button included (`map has
no such active control`). Press it with the pointer. Give the scenario a `window` and take a `frame`
to see where the button stands. No button shows under a dialogue, and a corner button may need a
selected hero. In a window of 1024 by 768 these steps press the portrait button in mission 10:

```json
{"command":"wait_until","until":{"notice":true},"ticks":2000},
{"command":"activate","target":"notice"},
{"command":"select_member","id":"hero"},
{"command":"pointer","action":"press","at":{"ground":true,"offset_x":996,"offset_y":248}},
{"command":"pointer","action":"release","at":{"ground":true,"offset_x":996,"offset_y":248}}
```

`until` of `wait_until` names exactly one of `screen` (`menu`, `picker`,
`map`, `chargen`, `town`, `gamemenu`, `load`, `documents`, `ending`),
`notice` (`true` or `false`: a notice is open over the map) or `control` (a
row text, as for `target`).

`character` of `create_character` takes `difficulty`, `name`, `sex`, `class`,
`skill` (the labels the generation screen shows) and `stats` (a statistic's
name and the value to buy it to); it names at least one.

`save_edit` takes `name` (the file name), `directory` (the folder) and `target`
(the format, `SAV`). `save_action` takes `save`, `overwrite`, `confirm`,
`delete`, `back`, `cancel`, `up`, `open` or `select-all` in its `target`;
`save_select` takes the row index, as a string, in its `target`.

`state` of `assert_state` takes any of `screen`, `mission`, `notice`,
`town_place`, `purse`, `documents`, `collected_documents`, `member_count`,
`difficulty`, `quick_spells`, `current_spell`, `spell_armed`, `members` and
`document`; a key it does not name is not checked. `town_place` is `square`
or `world_map`.

### What capture prints

Each step prints one line: `step`, `command`, and `state`, the game's state
after the step: `screen` (`menu`, `town`, `map`, `chargen`, `gamemenu`,
`load` and the others above), `town_place` on the square or world map (`square`,
`world_map`), `purse`, `members` (each with `id`, `name`, `xp`, skills,
equipment, load and capacity) and the open dialog or panel, if any. A worn
finished thing of a mod has its own `name` and `info` lines there, those the
player sees, not those of its base.

In both games an open shop adds `shop` to the state. It shows the selected
member, gold, equipment, pack and the items on the counter. Use `assert_shop`
to check them. A `code` in `at.shop` picks the first visible match on the selected
shelf, in the shown pack or on the counter. Use the full item code from the
shop capture in both `at.shop` and `assert_shop`. An added material and its
base material have different codes.

While a mod's page is shown (`screen` is `mod`: a room of a town, a window, a
page of the hero window or of the book, a mod's screen or the list of them), the
state holds `page`: the mod, the `title` and `lines` in the order of the page,
those scrolled out of sight included. The words are in UTF-8. The mod settings
page is not listed.

| `kind` of a line | what it holds |
|---|---|
| `text`, `heading` | `text` |
| `value`, `progress` | `text`, the label, and `value` (`3/5` for a progress bar) |
| `button` | `id`, `text`, `value` (the second caption of a room's command), `on`, and `off`, why it cannot be pressed |
| `list` | `id` and `rows`, each with `text`, `value` and `chosen` |
| `tabs`, `select`, `radio` | `id`, `text` and `rows` with the `chosen` one. Only the lines of the chosen tab follow |
| `check` | `id`, `text`, `on` |
| `slider`, `number`, `field` | `id`, `text`, `value` |
| `item`, `spell` | `rows` with the names |

The exit button a room draws by itself is listed without an `id`; press it with
the key `escape`.

A `capture` step also prints `name`. From version 10 it prints `town` while the
party is in town, including in the shop and on the game menu over the town.

```
"town":{"id":2,"name":"East","art":["mod:art/east-square.bmp","graphics/interface/town/town_add.bmp","graphics/interface/town/shop_l.bmp","graphics/interface/town/tavern_l.bmp","graphics/interface/town/trener_l.bmp"]}
```

`id` is the ID of the town the party stands in, `name` is that town's name as
the game draws it, in UTF-8 (the install's own town word when the town has no
`name`), and `art` lists the keys of every picture the square can draw, conditional ones
included (a label drawn only while its building is hovered, a picture drawn
only while an actor is active), the square's own picture first: an install
key, or `mod:` and the path inside the mod folder. A version 9 or earlier file
prints no `town`.

From version 11 a `capture` step prints two lists more. `units`, in a mission,
is every unit the player sees now, also outside the part of the map on the
screen: `id`, `name`, the cell `x` and `y`, `hp`, `max_hp`, the `owner` slot,
`own` and `hostile` when they are true, and `state`, `downed` or `dead`, for a
unit that is not alive. A unit under the fog is not listed. `text` is the texts
shown, of the places below: each has a `place` and the `text`, and `off` when
it cannot be chosen now. It leaves out the buttons of the main menu and of the
generation screen, the words of a town's conversation (the room behind it is
not listed either), a list's title and status line, and the panels of the
mission screen.

| `place` | text |
|---|---|
| `message`, `quest`, `tip`, `tooltip` | a message line, a line of the quest card, the mission's tip, a line of the hover box |
| `dialogue`, `outcome` | the open page of a dialogue, the end of the mission |
| `reply`, `row`, `button` | a reply of the dialogue, a row of a list, a button: a `target` of `activate` |

### The frame

A `frame` step, version 10 and later, writes the game's current frame as a PNG
to `path`, which must end in `.png`, and prints `frame`: the full `path`, the
`width` and the `height` in pixels. The frame is the one the game's headless
renderer composes for that state: a town, the world map, the main menu, the
LOAD list, the generation screen and the mission screen with its map, units,
fog, panels and open windows. The mission screen's picture leaves out the
pointer, the frame rate and the debug readout. The mission picker is drawn
straight to the window and has no frame; the step is refused there.
The game menu over a town is drawn with its authored panel; the error output
carries a note only when the install has no authored panel to draw.

`ground` is near the top left of the view, not at the hero: `offset_x` counts to
the right from it and `offset_y` down. In a talk with replies, `key` `down` and
then `key` `enter` choose the first reply; each further `down` moves to the
next. The digit keys that choose a reply in the window are not in the list of
`key` names.

The folders of `path` are made. The step is refused, and nothing is written,
when `path` is inside the install folder, inside a preserved install beside
it, or inside any folder that holds a game's archives; when a file or folder
already stands at `path`; when two `frame` steps name one path; or when it
does not end in `.png`. The paths are judged before the first step runs, so a
refused scenario saves nothing either; the message still names the number of
the `frame` step.

The first visit to a town opens a welcome tip over its square. To see the
square's picture, close it with a `pointer` `press` and `release` at
`tip_close`, as the example does.

### Example: a mod's town

The scenario below goes to the second town of the `east-town` mod and writes
its square and the world map seen from it. It needs a save made in the first
town after the mission that opens the second was won, named `east test` in
the game's SAVE dialog and kept in a folder `saves` beside the scenario; the
mod's `opens-after` decides which mission that is. The save holds the mod's
mark, so run it with the same `-mods`.

```json
{
  "version": 10,
  "saves": "saves",
  "steps": [
    { "command": "load", "target": "east test" },
    { "command": "activate", "target": "GATES" },
    { "command": "activate", "target": "town 2" },
    { "command": "capture", "name": "east" },
    { "command": "pointer", "action": "press", "at": { "tip_close": true } },
    { "command": "pointer", "action": "release", "at": { "tip_close": true } },
    { "command": "frame", "path": "east-square.png" },
    { "command": "activate", "target": "GATES" },
    { "command": "frame", "path": "east-map.png" }
  ]
}
```

The steps load the save, press `GATES`, travel to town 2, capture (the
`town` it prints names town 2, its name and the mod's picture), close the
welcome tip, write `east-square.png`, return to the world map, and write
`east-map.png`, in which the name of the town the party stands in is on the
card at the top right. A mod town that does not open, a name the font cannot
draw or a picture that is not found shows in the capture or the frame, or the
run stops at the step that failed.

## Map editor

### The editor without a window

These forms of `againrom.exe --editor` open no window. Add `-assets <install>`
and, for a mod's map, `-mod <folder>` as usual.

| form | what it does |
|---|---|
| `-new 64x64 -out <file>.alm` | writes a blank map |
| `-map <map> -check` | prints every record of the map and the findings |
| `-map <map> -select <Kind>:<n> -check` | also prints the chosen record's details |
| `-map <map> -snapshot <file>.png` | draws the editor to a picture |
| `-mcp stdio -windowless` | runs the [map tools](MAPEDIT-MCP.md#without-a-window) until the client closes input |

`-select` takes the kind and number a `-check` line starts with: `Unit #3` is
`Unit:3`. Added to `-snapshot`, it selects that record and shows its window;
`-triggers` shows the trigger list, and `-size 1280x800` sets the picture's
size. `-snapshot` never writes over a file that exists. The typed map tools
open the editor window unless `-mcp stdio` is paired with `-windowless`.

The Traps and spells palette and tree branch list traps, unit spells and casting
structures. Each has a named mark on the map. A trap joins its trigger cell to
its source and target cells. Click its trigger cell to open the field popup;
drag it to move only that cell. Unit spells and casting structures follow the
unit or structure they name and cannot be dragged away from it.

Trap area, in Tools and that palette, lays a trap on every cell of a dragged
rectangle, with one spell and power. Source and target start on each trap's own
cell. Select any member and press Delete, or Remove trap set in the palette, to
remove that stroke together. One Undo restores the entire creation or removal.
The set keeps its identity through field edits, shifted record indices and
Undo/Redo. Sets last only in the open editing session: reopening the map leaves
independent traps. The file contains only the original per-cell records
(DIV-4484). Setting one trap's spell to None retains the existing single-entry
removal behaviour.

An untouched map saves byte for byte. Edits confined to cell spells also keep
every unrelated byte; other combinations of edits retain the existing save-form
normalisation (DIV-4485).

Cell spells appear in the record list as traps, unit spell entries or casting structures. F3 lists cell spells. Open Add to choose New trap, New unit spell, New casting structure, or an existing cell spell to copy; a new record works on every map, including one with no cell spell yet. Then give a unit or structure id, the cell, spell (1..28) and power; a trap also asks its source and target kind, a casting structure its scan range. A new record holds what the original editor writes: every field zero except the cell, the kind, the id, spell, power and scan range. A new trap's source and target both start at its cell, and the third word of each is 0 (the original leaves an unset value there that the game never reads, DIV-4045); edit them in the popup. A copy keeps every other byte of its template. Unit spells and casting structures find their unit or structure by id alone, as the game does; their cell need not be the object's anchor cell, so most shipped casting structures, which sit on another cell of their building, edit and copy like any other. A unit spell or casting structure whose id names no object is listed as unbound: the game skips it, its fields are read-only, and Delete or spell 0 removes it. Changing a structure's script target id carries its casting structures along in the same edit. Add takes any cell of the map for a unit spell or casting structure; the original editor writes one only on a cell of its object. The game does not compare a casting structure's cell with its building: the cell is the centre of the search and the place the spell comes from, so it may lie away from the building (DIV-4048). What it does with a unit spell entry's cell is not established. Unit and casting-structure ids and cells are read-only after placement. Add updates a casting structure already recorded at that cell with that id and opens its popup; another cell of the same structure gets a second record, as in the original editor; unit spell entries keep appending. E edits the known fields: the power of a trap, a unit spell and a casting structure and the scan range take 0..255, and so does the `power` of an item's recipe on a weapon, a staff or a scroll. A larger value is refused with a message (DIV-4046): the game keeps only the low byte, so 256 would act as 0. A power of 101..255 works in both games: damage, healing, protection, length, reach and rays grow by the spell's own rule, never past what the spell allows (normally up to seven rays, protection 100). In the first game a trap or casting structure above 100 works at its whole power because the editor marks its record; the original game plays the same map at 100. A record above 100 that another editor wrote, as nine in the shipped `Beast.ALM`, has no mark and works at 100. The editor shows it so: the power field reads 100, and the record and its window say which number the map states. Type any power above 100, the stated one too, to have it whole; the same goes for a copy of such a record. The power of a unit spell entry changes nothing in play, as in the original. The scan range is the field the original editor's dialog labels Scan Range. It is counted in cells from the record's cell, along the longer of the two axes, with the last cell included: range 3 is a square of 7 by 7 cells, and range 0 is the one cell. The structure casts only at a unit inside that square; the spell's own range is not read. Delete removes the selected entry and renumbers later item back-references as the original editor does. Deleting a structure or a unit, alone or in a selection, also deletes the casting structures or unit spell entries whose id is its id, as the original editor does; one Undo restores them with the object. Trap kinds choose cell or structure as source and cell or unit as target. Setting a trap, unit entry or casting structure's spell to 0 removes it immediately; undo restores its bytes. Add refuses spell 0 with a reason. Unknown kinds and opaque words remain unchanged.

The record list's Add button on filter 5 opens the same cell-spell Add window.

The map editor is the `--editor` mode of the game program, `againrom.exe
--editor` (`./againrom --editor` on macOS). The starter's **Editor** (**Редактор**) opens it empty,
for the maps and mods of both games. By default the editor creates mods in
the mods folder it reads from the starter at launch. Publish writes
the packed mod elsewhere, into `<profile>/published` unless the page names
another folder (see Publish below). One click on Editor opens the window, and the starter
asks for no game. It first runs the editor's map list over the game folder used last, or over
the other game's when that one is not usable. If the check fails, the starter shows
the editor's error and opens nothing.
A folder that is not an install and a missing game program are refused with the
starter's message. From a terminal, `againrom --editor -assets <install>` opens the same
window. It opens empty. File offers Create new map, Open, Maps of the game,
New mod, Open a mod, Last maps and Last mods. Create new map and New mod first ask
which game the map or the mod is for. A game whose folder is not known is named, and
its folder can be chosen there. With `-mod` and `-map` together, the editor
waits for the game folder, opens the mod and then opens the map. Cancelling
the question leaves both closed. If the editor cannot open a mod of the
other game, it keeps the window open and shows the reason, with or without
`-map`. It skips the requested map.
Maps of the game lists the maps of both games, each group under
the name of its game, and the open mod's own maps before them. Each list reports a missing file
when opened. Opening a map leaves the Map panel as it was. Click Map on the top bar to open it.
The editor's own help names its
keys: PgUp and PgDn page the list; dragging a unit, structure or sack moves
it and dragging the ground pans; C clones the selected unit, structure or
sack (click a cell; Esc cancels), Del deletes it, E edits its fields (Tab:
next field, Enter: set), and S adds a sack on the next clicked cell. F1 opens
the scrollable key reference. Ctrl+Z undoes, Ctrl+Y redoes and Ctrl+S saves
the open map and its texts, in its mod or over its own file; a map with no
file yet asks for a path. A map of the game opened beside a mod that holds the
mission of its number is saved as that mission: the row under the top bar says
so before the save, and names the folder that keeps the mod's earlier map after
it. Ctrl+Shift+S is Save as and Ctrl+Alt+S saves the
whole mod. All three are heard while a field is being typed in. A save, a test play
and a step to another map, record, list row or bar entry first apply what is
typed in the open window; a value the window refuses stays typed there with the
reason. Cancel, Undo and Redo drop it; Esc and the cross ask first whether to
apply it, close without it or stay. A field that comes with a value has it
selected, so typing replaces it. A row that cannot act now says why in the hint
under the pointer. Enter opens a typed ALM path; Esc goes back. The editor never writes
into an install.

The game's tables and maps name spells, creatures and players in English. On a
page in another language the editor shows them in its own words, a search finds
either name, and the files keep the name the game reads.

To find where the editor lags, start it with `-debug-log <file>` (or set
`AGAINROM_FRAMELOG=<file>`, the variable that also turns on the game's frame
log; the flag wins). The editor appends to that file: one line a second with
the Update, Draw and frame-gap timings, one line per editor action (a key or
command, a button press, an MCP tool) with its duration, and one `SLOW` line
per frame whose Update, Draw or time since the previous frame reaches 20 ms
(`-debug-slow 50ms` changes it), with the actions of that frame. Each line is
written as it happens, so a hang or crash keeps the log. `-debug-cpu` (or
`AGAINROM_FRAMELOG_CPU=1`) also writes a CPU profile to the same path with
`.cpu.pprof` added, closed when the editor closes normally. Send the log and,
when written, the `.cpu.pprof` file. Off without the flag or variable.

N asks for width x height. Each side can be 32..256 cells in steps of 8;
rectangles are supported; a size that is not two such numbers is refused. The
blank map of either game has two players, Self and Enemy, hostile to each other. The Maps button retains the installed-map
catalogue. U, a click on a cell and a class key add a unit. M edits the map's
name and description. The other metadata fields are labelled raw: their
stored bits can be edited, but this does not promise a light or time effect.
A new map saved with `againrom --editor -mod` goes to the mod's one mission entry
whose map file the folder does not hold yet. The party lands on the drop cell
of the map's script, so a map the party is to play needs one (the report
warns when the map has none and its fallback landing cells leave the map).
`againrom --editor -new <width>x<height> -out <file>` writes the blank map to a new
file and prints that report; `-new` alone opens the window on it, with
`-check` it prints the report.

With no tool active, click a unit to select it. Double-click or right-click to open
the small window. Apply saves the edit to the map. Details shows all fields
and Compact returns to the small window.

Ctrl and left click turn the unit one step clockwise. Ctrl and right click
turn it back. Click a selected unit this way to turn all selected units.
Ctrl+Z undoes the whole turn.

In either game the facing field offers a random direction and eight steps
clockwise from north. From random, a forward turn gives north and a backward
turn gives north-west. In the second game a turn preserves the low byte of
the word at +0x20 and stores the direction at +0x21 with tag 0x4152 at +0x22.
Random clears the tag. A different use of the upper bytes blocks the turn.
Editing the raw word can clear the direction.

In the first game the detailed window sets the unit's Name, Speed, Sight and
Facing (DIV-4481, DIV-4482). An empty Name, Speed or Sight shows the kind's
value and keeps it. Speed is 1..255 and Sight 1..19 cells; both replace the
kind's value, and a person's equipment still adds to them. Facing is the
original's random draw or one of the eight directions; the Add window asks
it too, and the map draws the unit facing that way. The three are bytes of
the unit's record (+0x30 speed, +0x33 facing, +0x34 sight), which a shipped
map holds at 0. The name, 1 to 32 characters, goes into the mission page
`units.txt`: one line `<unit id>=<name>` per named unit, in UTF-8, written
to `<stem>.text/<lang>/units.txt` beside the map and among a mod's mission
texts. The game's card and message lines show that name, and a saved game
shows it again after loading. A person keeps an authored speed and sight
only until his first equip, training or potion after a load.

A new unit or building starts with an owner the human does not play: the player
with most units, or most buildings, of the map, else the first after the human's
slot 1. A player chosen in the palette stays chosen for that map. A building the
human owns opens the fog around it from the start of the mission when its kind
has a `scanRange`; the map check counts such buildings and names the first
(`player-sight`, a remark, not an error). **Give the buildings away...** under
the report gives them all to another player, and **To a player...** in the
window of a selection gives the selected units and buildings, each as one Undo
step.

A building's window, in both views and for maps of both games, sets the
building's Name (`Имя`), under the rules of a unit's name (DIV-6924). An empty
Name shows the class's name and keeps it. The name goes into the mission page
`structures.txt`: one line `<script number>=<name>` per named building, in the
same folders and languages as `units.txt`. The number is the one a script
names the building by (Script target; record word +0x12). A building numbered 0
takes no name, and buildings that share a number share the name. Deleting a
unit or building keeps its name on the page until a new, copied or pasted
record of the same kind takes the free number and clears the old name. A new
Script target moves the line with the building. The editor shows
`<name> (<class>)` in the record list, the window title, the status strip and
the script's choices. In the game the name stands on the building's card and
in an inn errand that names the nearest building, also after its ruin and
after loading. In a network game each computer reads the page from its own
copy of the mod, as `units.txt`; no name is sent. The map check names a line
of either page that is not `<number>=<name>`, repeats a number or holds a name
over 32 characters, with its file and line number.

Write both names pages in UTF-8, with or without a byte-order mark. On a
Russian install of the second game a page that is not UTF-8 is read as CP1251,
the code page of that install's own texts, unless it is in CP866: more of its
bytes lie in 0x80..0xAF, letters of CP866 alone, than in 0xC0..0xDF and
0xF0..0xFF, letters of CP1251 alone. The first game reads such a page as CP866.
A second-game map opens whatever other files its `<stem>.text` folder holds;
while a file there is no mission page, a save leaves the folder as it is and
says that the names are not written.

The detailed view also sets a unit's Maximum health, its Gold and its Loot
(DIV-4945, DIV-4946). Maximum health, 0..32767, replaces the derived maximum
(empty keeps it) and caps the unit's health; it is the record's +0x28, which
a shipped map holds at 0. Gold is the gold word of the unit's own loot
record, added when the unit has none; the unit drops it with its items when
it dies. Loot set to Leaves nothing (flag bit 8) makes the unit leave no
sack: no items, no gold and none of its kind's loot. A saved game keeps all
three; a person loses the authored maximum at his first re-derivation after
a load.

After the size, N asks for the starting height, 0..126, 64 by default; every
height cell of the new map holds it, and another number is refused with the
question kept. From a terminal, `-new 32x32/altitude40` gives the same.

Ctrl+E (Tools: Random terrain) redraws every cell's tile at once among the
tiles that show the same terrain and the same corners, so no transition moves;
a cell of a mod's terrain group stays as it is. Ctrl+Shift+R (Tools: Random
heights) opens a window that lays random hills and hollows through the height
brush. Its settings, with their defaults: cells per hill (64), hill radius from
and to (3 and 8), hill height from and to (8 and 32), hollows in percent (50),
hill shape (smooth slope or flat step), start from the present heights or from
an even height (64), lowest and highest height of the result (0 and 127). Apply
keeps the window open; another Apply replaces the last relief of the window.
Defaults restores the numbers above. The settings are kept like the brush
settings, while the map is open. Every run gives another result. Each command
changes only its own plane and is one undo step. Drag a selection box on the
map and
release it: Ctrl+C then copies the tiles, heights and objects (trees and
other cell objects) under the box together with the records it selects.
Ctrl+V with the pointer on a cell writes the patch with its top-left corner
there, cut at the map's edge, replacing the objects it covers, and pastes the
records as before; one paste is one undo step. A pasted unit or building stays
with its player, also when he has another number on this map: another map, or
the same map opened again, is searched for a player of the same name. If there
is none, nothing is pasted and the message names the player. V (View: Height numbers) writes
on each cell the height of its top-left corner minus 64, so the new-map
default shows 0; the numbers appear only when the view is zoomed in far
enough for them to fit, and follow every height edit at once.

J, a click and a structure kind add a structure. C clones it with a new
identity; E edits its owner, kind, identity and placement words. U adds units;
their E fields include group membership. Select a unit and press K to create
its stock, then E to add items. S creates a ground sack. Select a stock or
sack and press I to choose the item number for a magic recipe; E on the new
recipe sets its spell and ordered effects. Any spell of the game can stand on
a weapon; it is cast on a blow or shot that wounds. The spell list says so
where a spell works otherwise:

- Prismatic Spray, Blizzard, Meteor Storm and Fire Ball: on each blow that
  lands, a killing one too (Fire Ball on a miss as well). A storm runs whole at
  the struck cell, two blows give two storms, and it hurts whom the spell
  always hurts, the wielder too.
- Control Spirit: on the one the blow kills. He rises at once on the wielder's
  side as a new unit, and the map's script counts the killed one as dead. The
  spell's power changes nothing, and the raised one has no time limit. A flying
  or summoned creature, the undead of the second game and a player's own hero
  do not rise.
- A blow on a building casts no spell.
- Heal, Bless, Haste, Shield, Invisibility and the protections help the one
  struck; Fire Sacrifice takes the wielder's own health; Teleport does nothing.
- On a worn item other than a weapon no spell is cast.

A weapon can also poison with no cloud on the ground. Its spell list holds
Poison Cloud twice: the plain row lays the cloud at the struck unit, the row
that ends in "poison on the one it wounds, no cloud" puts the cloud's poison on
that unit alone. To make such a weapon:

1. Give a sack, or a unit's stock, a weapon and press I for its magic recipe.
2. In the item's `spell` field choose Poison Cloud with "no cloud". An original
   map cannot hold it, so the editor asks to extend the map; answer "Extend and
   apply". The map is then saved as an `.almx`.
3. Set `power`, the strength of the poison.

A blow or shot that wounds poisons; a miss, a stopped blow and a killing blow
do not. The poison is the cloud's: the same health each pulse at the same
power, less by the protection from Water, the same time a unit stays poisoned
after it leaves the cloud, and the same rule for a second dose. A mage strikes
with the weapon instead of casting. The item card states the health a pulse
takes and the time. In a tool or a script of your own the value of the choice is
the spell's number plus 256. The poison takes the weapon's one spell, so the
weapon carries no other. A save that holds such a weapon is an `.savx` (Saves
under Items). It costs what the same weapon costs with Poison Cloud at that
power. A network character who holds it is kept in the extended character file
(Saves under Items), so the poison is there on the next map and the next day.

The recipe of an item on a second-game map has no spell field yet, so no weapon
with a spell, this one included, can be made there.

Up/Down cycles installed names
and current map references in these field prompts; numeric input also works.
Deleting a referenced recipe or a unit that still owns a stock is refused.

F2 opens the Scripts list. F4 starts a new trigger. Choose conditions
and actions in the trigger wizard. In the original first-game record, a
trigger compares up to three pairs of condition IDs with AND and runs up to
four actions in order. An [extended script](#extended-map-scripts-almx)
allows up to 64 conditions in groups and 64 actions. Constant/preset
conditions give a first value to the variable of the same position; other
read-variable conditions and set/increment actions name variables by number,
and the editor finds each a free cell (see "Variables").
Clear trigger references before deleting or renaming their nodes. Unknown
imported operations and parameter bytes are retained; authoring choices list
the operations supported by the current runtime. D sets the party drop cell;
E on a drop action can edit another drop independently. G retains the goal
presets and target picker.

In either game, choose **Order a unit** under **Units**, next to **Take a
unit off the map**. Pick a placed unit or a hero such as the main hero or
the prisoner. The unit leaves its previous group and takes the selected
group command alone. **Stop** cancels the order. The unit stays idle until
its own AI acts or another order arrives. **Stand Ground** still lets it
fight in place. Save the map as `.almx`. The action node (0x410b) stays in
section 7 and the extended script record (type 100) holds its trigger.

For example, on an extended map, give the main hero a **Move** order to
cell (20, 25) and use **Stop** in a later trigger. The corresponding
action rows of `add` at `Trigger` are `{"item":"a.unitorder","params":[10001,4,[20,25]]}`
and `{"item":"a.unitorder","params":[10001,0]}`. The unit comes first,
then the command and its arguments. `read` at `Trigger` gives the choices.

The action "Set undying (Againrom)"
names a unit and a state, 1 to set or 0 to clear. While set, the unit does
not die: damage keeps lowering its health below zero, down to -32768, and
the unit stays alive, keeps acting and can still be attacked and healed.
Clearing the state on a unit at zero health or below starts its ordinary
death in that trigger pass, and the unit's killer gets the kill experience
and the Diary count once, as for any other death. A blow on an undying unit
at health -10 or below pays its striker no blow experience, the same rule as
for a body. Prismatic Spray takes an undying unit as its target at any
health. The condition "Health below (Againrom)" names a
unit and a signed number X from -32768 to 32767. Its value is 1 while the
unit's current health is below X, else 0; it is evaluated in the trigger
pass with the other conditions, once per 16 ticks. Compare it with a
constant 1 by "equals". A map holding either operation is an Againrom-only
map: the editor marks it in the status strip and in the script notice. The
mark adds no bytes. The original game reads such a map but runs neither
operation: the action does nothing and the condition stays 0, so a trigger
that waits for it to be 1 never fires. Example: trigger "Undying on" pairs constant
1 with constant 1 and runs "Set undying" on the boss with state 1; trigger
"Below" pairs "Health below" on the boss with X = -25 against constant 1 and
runs "Set undying" on the boss with state 0, then a message. The boss
survives every blow until its health falls below -25; on the next trigger
pass the message shows and the boss falls.

Every map editor input supports a caret, selection and text copy/paste.
Hold Backspace, Delete or an arrow to repeat after 400 ms, once every 40 ms.
Ctrl+Left/Right moves by words: a word is letters in any alphabet, numbers
or underscores; punctuation and spaces separate words. Shift with arrows,
Home or End selects, Ctrl+Shift+Left/Right selects by words, and Ctrl+A
selects the whole input. Drag inside a text field to select. Typing replaces
the selection; Backspace and Delete remove it.

While Add waits for a map cell, arrows pan the map without editing the
coordinates; Home, End and Backspace still edit them. Ctrl+Up/Down keeps
plain Up/Down in single-line prompts. In an Add choice list with cell
picking off, Shift+Up/Down travels the list; Ctrl+Home/End selects its ends.
Previously, arrows panned the map even with an object popup field focused.
They now move the field's caret (single-line Up/Down still travels choices).
When the field loses focus, arrows pan the map again.

With an input focused, Ctrl+C copies the selection, Ctrl+X cuts it and
Ctrl+V replaces it with pasted text. Windows and macOS use the system
clipboard; other systems keep text in this process. Without a focused input,
the map's object copy/paste keys keep their map meaning. Paste changes CRLF
and CR to LF, keeps LF in multiline bodies, and changes it to a space in
single-line inputs. It drops controls and characters the field cannot store,
then truncates at the field's byte limit without splitting a character.
Map, player and script names use their ALM Windows-1251 codec; message/page
bodies use the selected install's text codec and existing plain-form table.
Paths and package text accept printable Unicode. Numeric fields accept
digits and signs; raw metadata and package numbers also keep hexadecimal
notation. Ordinary typing retains the existing Apply validation.
Enter applies single-line fields as before. Message bodies use Enter for a
new line; page bodies and descriptions use Shift+Enter for a new line.

New message opens with its body ready for typing. Apply writes the body,
speaker and action's page reference as one undo entry. In an action's
details, choosing an existing message applies immediately when it is the
only pending field; one Undo restores it. Other pending fields still require
Apply, and New/Open keep the Apply-or-Cancel requirement for an unfinished
popup.

The trigger wizard's dialog action is Start dialog. Its row shows no number
and no text, only Configure, which opens the dialog editor. A trigger holds
at most one Start dialog: the player sees only the first. In a trigger that
has one, the action list shows Start dialog shut with that reason; other
triggers still offer it. A map whose trigger already has two keeps both,
and the Map panel still warns. Configure on an action that names no message
opens a New dialog that is made on Apply. A trigger with changes not yet
applied is applied first, as its own undo entry. At the top of the dialog
editor, Dialog chooses which dialog the action starts: New dialog or an
existing message by its first line, so triggers can share a dialog. When
another trigger also starts the shown dialog, a note names it.

The dialog editor, opened from Configure or from any Open Message link,
shows one card per page, in order: its number, its speaker and its text. A
conditional alternative is its own card with its page's number. Drag a card
by its grip to move it; a marker shows where it drops. Alt+Up and Alt+Down
move the card being edited. The card's x turns it into a Message removed
strip with Restore, until Apply or Cancel; at least one card remains. + after
the last card adds an empty card at the end with the cursor in its text.
Apply writes all changes as one undo entry; Cancel discards them.
Structural changes number the pages in their written order, with
conditional alternatives retaining a shared number.
Changing only text or a speaker preserves every other page and attribute,
including tips and conditional tags. Save As and mod export use the existing
map text folder and mod paths.

Speaker choices show catalog numbers and names. In the first game, speakers
21 to 24 are Main hero, Traitor mage, Monk and Prisoner. Their identities
depend on the starting hero. In the second game, 21 is the main hero and
22 and 23 use the companion names from the installed text. Speaker 24 has
no special role.

The Map panel warns if a trigger sends several messages. The player will
not see the second while the first is open. Use several pages of one
message for a conversation.

X edits mission pages. Enter after the page name continues directly into its
body. Tab still switches the fields. Supported pages are `title.txt`, `briefing.txt`, `briefmap.txt`,
`units.txt`, `structures.txt`, `eventNN.txt`, `tipsNN.txt` and `subobjectiveN.txt` (N 0 to 15); event and tip numbers use at least
two digits and can exceed 99. Shift+Enter inserts a new line, Ctrl+A selects the field and Enter applies
it. Pages use UTF-8; an unrepresentable character or an oversized page is
refused with the entered text retained. The text window's title names the page
it edits. For a map that is a mission of the open mod, `title.txt` and
`briefing.txt` are the mission row's `title` and `briefing` text keys, in the
editor's own language: X shows that text, and an edit writes it into the mod's
`strings.toml` and cites it from the row, as the mod window's Name and Briefing
fields do; both show a change made in the other at once. A map outside any mod
keeps `title.txt` and `briefing.txt` as page files. The Map panel's Briefing line (right after Description)
shows the first line of that same briefing text, and a click opens it in the text window as X `briefing.txt` does;
an edit through the line, X or the mod window shows in the other two at once. Map, page and route changes share
Undo/Redo.

Sub-objectives (both games). Below the Briefing line the Map panel lists one line per sub-objective, `Sub-objective
N` with its first line, and an `add...` line; each opens its page in the text window. The second game keeps them as
the `#subobjectiveN` sections of the mission text, beside `#briefing`; a first-game map keeps them as the page files
`subobjectiveN.txt` of its texts, beside `briefing.txt`. Sub-objective N is the N a trigger names. Row 0 is a line
break the editor writes, as every installed second-game mission holds it; the game reads the rows from 0 up to the
first missing or empty one. An emptied text removes the sub-objective and the later ones move up; the page's
`Place among the sub-objectives` field moves it to another place. A move or a removal renumbers the map's
`Set sub-objective state` actions with it, as one Undo step, so each names the same sub-objective; an action whose
sub-objective was removed keeps its number, and the pages window names its trigger. In play the Task window shows the briefing and below it each sub-objective a trigger has opened, with its
mark. The trigger action `Set sub-objective state` (action 36, in both games' action lists and in the trigger
wizard) takes the sub-objective, chosen by its text, and the state: Open (1), Done (2) or Failed (4). The first
game's marks are frames of its own `radiob.256`; the state is saved with the game. Up to 15 sub-objectives fit.

W opens the mod window. With no mod open it shows the start screen: New mod
creates `<mods folder>/<id>` with `mod.toml` immediately (no open map needed),
its `applies-to` naming the game the form shows; Another game changes that game and
keeps the typed ID and name, and Applies to on the page About the mod adds the other game later;
the list beside it shows every folder mod and packed `mod-<id>.res` in the mods
folder together with any load refusal line (the start screen shows load
refusals only, no page warnings), and Open other opens any mod through
the file dialog. With a mod open, W shows its Maps page (About the mod
when the mod has no map) and the other mod pages, shows any load refusal, packed state
or page warning in the status line (warnings jump to their page on click), and
Close mod returns to the start screen. Typing in the New mod form marks nothing
unsaved. With a map open, **New mod** copies it into the new mod without
a mission row. Choose **When this map is played** on the Maps page to
make it a mission. Every translatable text field (mission name and briefing, item and
material names, character names, screen texts, setting labels and town talks)
shows one input, in the editor's own language (the install it runs on), and
writes that language only; the other language's existing strings stay in their
files untouched, and translation is left for later. Mission, item, material,
character and screen texts are written to that language's strings file, setting
labels inline in `settings.toml` and a town talk to the talk file of that
language (a town shows its talk input only when that file reads). A mod with
texts in one language loads in every game language: a text reads the game's
language, else English, else any other language the mod holds.

The mod's list at the left begins with About the mod, the page of the whole mod: its folder, ID, name,
version, author, description, target base, requirements, conflicts, load order hints and Publish folder,
with every note on the mod below. Under it stands one branch, Maps: every map of the mod with its mission,
`10. Stone bridge (10.alm)`, in the order of the campaign, then the maps without a mission by name,
`bridge.alm, no mission`. A map several missions play stands once. A mission that plays a map of the game,
is switched off or names a file the mod does not hold stands there too and says so. The buttons under the
list are New map, Add maps and From another mod.

An assistant can also bring just a rectangle of another mod's map into this mod.
The [region copy](MAPEDIT-MCP.md#copy-a-region-between-mods) lists local triggers,
player numbers, missing definitions and portraits before the edit. Use `players` to assign
new owners and update the same players in the script. Check `left` for traps and triggers
that stay behind. Only triggers marked for copying can block the edit by naming
a cell outside the rectangle. Undo on the receiving map takes the copy back.

One press on a map shows its settings on the Maps page and leaves the open map as it is. A double press,
Enter or the page's Open map button opens the map on the field. The page asks When this map is played:

| Answer | What it writes |
|---|---|
| After mission | a `guest` row played after the chosen mission; a mission of the campaign takes its place after that one |
| Instead of the game's mission | a `replace` row for the chosen number |
| Not played | removes the map's row, asked first as Remove asks; the map stays in the mod |

The line under the answer says what the game will do; the map itself does not change. A map that several
missions play lists them at the head of the page, and One more mission on this map adds another. Below stand
what the player reads (name, briefing), who goes and with what (companion or party, purse, the starting hero's
class and sex; Any writes no key), what the victory gives, the road on the world map and the rest (order in
the mod's file, key, number). Notes on this map stand under them; one line leads to the other notes on the
About the mod page. Every way to a mission leads to these settings: a double press on the campaign graph, the
world map page, a note of the checks. Enter accepts a value; Tab and
Shift+Tab move focus. Choice lists search by name as text is typed. Select a
member's detail button to edit level and equipment. Template retains the
character's equipment; Empty removes it. Override all armour replaces every
armour cell. The first member leads; a party has one to eight distinct members.
Existing declared characters are choices. Creating character definitions and
adding new tiles are outside this window.

The Campaign graph tab shows the install's campaign, or the open mod's
current draft. With no mod open it says Read-only. A double press on a mission
of the mod shows the settings of its map, and Open map opens it. Select a mission to see
what leads to it and what follows at once. Choose a successor from the list,
or choose Draw arrow and click the destination. Remove automatic arrow ends
the automatic link. Choose the inherited link to use the install's route.
Esc cancels a pending arrow.

A new arrow asks For whom it holds: all heroes, one of the four starting
heroes, or a class or a sex. For all it writes one number; for some it writes
the `AutoGetMission` list (see Missions by starting hero) and keeps the other
heroes' arrows. Each arrow of such a mission is a line of its own with its
heroes' names on it. Remove automatic arrow then asks whose: the heroes who
lose theirs take the one mission the others are led to, and nobody has a list
when all go one way. A list cannot leave one hero without a next mission, so an
edit that would is refused. An arrow for heroes of whom none plays the mission,
and a mission placed after it for them, are refused too: lead them to it first.
A mission dropped on one hero's line, or placed "After mission 12: Mage", stands
on that line only. Dropped on the box it stands on every line; its number must
then lie between the box's and the lowest next mission of all lines, and with no
free number there the drop is refused. A removed or moved mission closes each
hero's line on its own; the last mission of one hero's line is linked to a next
mission before it is removed or moved.
The second game's campaign has no such arrows: its towns hand missions out.

The graph stands in levels by tens: missions 10 to 19 share one row in number
order, 20 to 29 the row below, and so on. A chapter's town stands at the left
of its level with its tavern talks, shop and school hand-outs in the column
beside it, one row each. A main mission is one the campaign numbers by a whole
ten; any other mission, and every mission a mod adds, is a side mission. Each
kind has one colour, on its box's edge and the band at its top: start, main
mission, side mission, town, tavern talk, shop or school, film. The legend
above the graph names the kinds the graph shows, in the editor's language.

A film node names the files the game plays: for the start the opening film
(`start/01.smk` and the numbers after it), for a mission the film played when
it is won (`m<N>/01.smk` and on). Films stand in the graph's first column, on
the row of their node and dropped a little below it; no arrow ties a film to
its node. A level with two films stacks the second under the first. The graph asks the same lookup the game
plays from, the install's video archive, so a film the install does not hold
gets no node. A mod cannot add or replace a film. A second-game mod graph
shows incoming links from its catalog towns and hand-outs.

The selected mission uses the Maps page's Lands as field: Main party
(the default of a new row) or one Companion, with a read-only line naming
the town, the tavern talk or the map where the game joins his record. A row already written with a Party
array shows it and keeps its member fields. These write only the existing
`party`, `guest` and `gold` keys. Moving an added guest
mission to a new place keeps the party and puts the mission on the campaign route.

A click on a town or a hand-out in the graph selects it. A town
offers Add a tavern talk (an NPC record and a mission, `22 31`), Add a shop
hand-out and Add a school hand-out (a mission); the new row stands in that
chapter, in the town of the chapter's first row. A hand-out shows Hands out
(tavern talk, shop or school), NPC record for a talk, Town, Chapter, Stands
(in this chapter only, or from it on: `from`), Mission and After wins of
(`won`, numbers separated by commas). A talk also states which text file it
speaks and whether the mod or the install holds it; talk text is written
as an install file, not from the graph. Switch off writes `off = true` for a
row the install holds; Remove the mod's row drops the mod's row, so an
install row returns as the install has it. Changing a row's town, chapter,
NPC, building or a shop's or school's mission switches the install row off
and adds the new one. A hand-out the mod adds is marked new; an install
hand-out the mod changes is marked flow.

Each hand-out edit is one Undo step, shown in the graph at once and checked
as the game checks `data/towns.toml`: a refused edit leaves the draft as it
was and shows the check's words with the file and line. **Save mod** writes
`data/towns.toml` with the one row writer of `data/missions.toml`: comments,
order and untouched rows stay as written, a changed value is rewritten in
its line, and a new row is appended.

Add map lists maps under the mod's `maps` folder and numbered maps beside
`mod.toml`, including `.almx`. A numbered map that no mission uses and that
replaces nothing has an Add button on the graph. The form selects that map
and suggests the last available mission below its number in the same chapter.
How it appears is From a town or After a mission.

- From a town: Town lists the campaign's towns; Handed out by lists the shop,
  the school and the tavern visitors that town's chapter does not already
  show. OK writes a `[[shop]]`, `[[school]]` or `[[tavern]]` row for that
  chapter whose `mission` is the new number (the data rule above), with a tavern
  visitor's default talk text for both languages when the install holds none.
- After a mission: After mission lists the graph's missions by number and
  name. The heroes go straight on from it to the new mission, with no town
  between. The chosen mission takes `AutoGetMission` to the new number and
  the new row takes that mission's previous automatic successor. For whom
  puts the new mission on the line of some starting heroes only.

Whole party present? Yes writes `party = "main"`; No lists the hero and the
mod's characters and writes a one-member party (`"hero"` or `"npc22"`). The row is `kind = "campaign"` with the map's stem
as its key. A free, lawful number in the map's filename takes priority.
A mission being moved otherwise keeps its number if possible, then takes
the first free side number after its new predecessor or town chapter.
For example, place `11.almx` after 10 and `12.almx` after 11 to play
10, 11, 12 and then 20.

To move an added mission, select its Place or drag its box onto a mission
or its outgoing arrow. Dropping on a building's offer arrow inserts the mission
before the one it gives, when the campaign allows that route. The old gap
closes and the new route opens. Place also lists town buildings.
Number accepts a free side number at the chosen
place. The editor explains a refusal, including a move behind the mission's
own added successor. Remove mission closes the gap and removes its offer.
The map stays in the mod, together with its own pages under `battle/m<N>/`
and its `mission<N>.txt`. Handwritten offer dialogue also stays. Only added
missions have these controls.

A number change on either the Maps page or the graph updates links,
town offers, win conditions and numbered text files together. Tavern, shop
and school dialogue follows its offer. If a separate scenario or script names
the old mission in a reference the editor recognises but cannot update, its filename appears
in the refusal. Save files from an earlier mission number are not migrated.
Each accepted change takes one Undo step. A refused change keeps the draft
as it was. **Save mod** saves the draft.

New mods are created directly in the editor's mods folder (`<mods folder>/<id>`).
If that folder already exists, Save refuses it and writes nothing. Another folder can be opened or
typed instead.

Up and Down beside Order in the mod's file, or Alt+Up/Down, change the order of
the missions in `missions.toml`; After mission changes the chain. Removing a chain
link asks before reconnecting its successors. Undo after Save makes the
project dirty again.

File > Open lists every map of the mod once, one row per map file
with what the mod does with it: `guest N after M` or `replaces N` for each
mission row that names it, `replaces N by name` for a file named by a mission
number, `unused` for a map nothing names, and `missing` for a map a row names
whose file the mod does not hold. A map two rows name is one row with both
roles. The list is the first group of File > Open, Maps of the mod, while a mod is
open; choosing a map there opens it as a tab and stays in the mod. An unused
map is edited and saved like any other: Ctrl+S writes it at its own path and
adds no mission row.

The answer After mission on a map without a mission writes a guest row (a free
number, the mission it plays after and a party); Instead of the game's mission
writes a row that replaces the mission of the file's number when it is free,
else the lowest number the install holds and no row of the mod replaces. Both
can be changed in the settings. A map named by a mission number replaces that
mission by its name; the first change of its settings writes its row, and so
does One more mission on this map. It cannot be Not played while its file has
that name: rename the file. The row
key is the map's stem written as a row key (`m10` for `10.alm`). Add maps
opens the system folder window and adds every `.alm` and `.almx` at the
folder's top with its `<stem>.text/` pages and `<stem>.variables`; a stem of
digits takes the `m` prefix. Where the system has no folder window a typed
path is asked for. Each action is one Undo step and **Save mod** writes it. F5 on an
unused map plays it as a guest mission of the mod, with the mod active, through
the party window; the row exists in the test copy only.

Every map has one home, which the row under the top bar names: a mod, or its
own file. With a mod open only its maps are open. Opening a map of no mod
saves the mod first and closes it, and opening a mod closes a map of no mod.
A map of no mod does not use the things of a mod. File > Add to a mod lists
the mods with the file the copy would take, copies the map with its texts
there and opens the copy; the first file stays as it is. A mod that holds its
own file of the mission text the map edits does not take the map, and the
editor says so. File > Make a mod
from this map makes a new mod folder with a copy of the map and one mission
that plays it. Save as into a mod's folder adds the map to that mod; Save as
of a map of a mod to a place outside it writes a copy, and the open map stays
the mod's.

With a mod open, several of its maps stay open at once. The mission choice,
a mission of the campaign graph, the map list and File > Open each open the
map beside the ones already open; a map that is already open is shown, never
opened twice. From the second open map on, a strip of tabs stands under the
menu bar: one tab per open map, with its mission number and name, and a star
while the map has unsaved changes of its own. A click on a tab shows its
map. The x at the right end of the strip closes the map shown, and asks the
unsaved-changes question first when that map has changes. Ctrl+Tab shows the
next open map and Ctrl+Shift+Tab the previous one, the first after the last;
with W open they keep W open. At most 8 maps are open at once; opening a ninth is refused with a
message that says to close one first. With one map open, or no mod, there is
no strip.

Each open map keeps its own view, selection, brush, unsaved changes and
Ctrl+Z/Ctrl+Y history; the history of one map never undoes a change of
another. The mod itself is one: W, the campaign graph and
test play read the manifest, the mission rows and the unsaved draft of every
open map, whichever map is shown. A step of a map's history made before
another tab was shown restores that map's own cells, pages, labels and
mission row, and leaves the rest of the mod as it stands. Ctrl+S saves the
map shown and its texts. With no map open, Ctrl+S saves the mod.
**Save mod** (File menu, Ctrl+Alt+S) saves the whole mod, including its
pages, its rows and every open map with
unsaved changes. The row under the top bar names each part that is not saved;
a click on a name opens its page. A save that cannot write a part writes the
rest and shows a window with the part, the reason and the place of the
recovery copy. Closing the editor or opening
another mod asks about each open map with unsaved changes in turn, showing
the map it asks about; a mod with unsaved changes and no open map asks about
the mod.

A map added to a mod, or made into a new one, is the mod's from then on: Undo
takes back what the map holds, never where it lies. The mod may hold its own
text file of the map's mission when the two texts are the same; when they
differ the map is not added, and it stays where it was with its changes. A new
mod that could not be made whole leaves no folder.

A mission the mod replaces by a map file named as its number is a row of the
mission list too, after the rows of `data/missions.toml` and named by its file
(`10.alm`). The list and the campaign graph open its map as they open any
row's. The file's name is its route: Route and Mission number are read-only,
Move and Remove are refused, and Save writes the map and its pages and no row
for it. An edit of its title, briefing, passage, flow or party, or of the
payment of a tavern quest that leads to it, adds an explicit replacing row for
its map, which Undo takes away; Save then moves a map from the mod's root to
`maps/m20.alm`, and a map under `maps/` keeps its name. A map of such an
`.alm` name that became extended is written as `.almx` in its place.

The editor edits a mod folder in place. **Save mod** writes the editor's
ownership record (`.editor-files.json`) into it while retaining scripts,
translations, hidden files, replacement/disabled declarations and unexposed
fields. Opening a packed `mod-<id>.res` loads it read-only and offers to unpack
it into `<its folder>/<id>` (asking first if that folder already exists); on
confirmation the unpacked folder opens writable and the `.res` stays untouched.
ID stays fixed once opened. Disabled declarations are marked read-only. Changes
to source files outside the editor are shown after a reopen.

**Saving in the map editor.** Save writes what the editor holds and asks
nothing, with errors or without. The open map and its texts always go into their
place, whatever another mission, item or text of the mod lacks: a save does not
check the rest of the mod and does not name its errors. Check, test play and
Publish do. The report opens after a save only for errors of the open map
itself. When the rest of the mod cannot be written, the map is written alone and
the rest stays unsaved. A map saved under a new name beside a texts folder
another map left takes none of its pages: the folder is kept as
`<name>.text.disk-<date>-<time>`, and the status line names it. New files are
swapped in and read back, so a write that breaks leaves the old files whole. A
file of the mod that another program changed is kept beside as
`<file>.disk-<date>-<time>`, and yours is written. Beside a map of no mod the
whole texts folder is kept that way when you and another program changed the
same text. A text only the other program changed stays, and the status line
names it once. A `.variables` file from outside stays when your map has no names
of its own.
Rows of `data/missions.toml`
or `data/towns.toml` the game's reader refuses are not written there: the map,
the pages and the other files are, the rows stay in the window as unsaved
changes, and the recovery copy holds them as `<file>.unfinished`. Work that
cannot be written in its place at all (a full disk, a file another program
holds, a folder that is gone, the installed game's folder) goes whole into a recovery copy
under the editor's maps folder, `recovery/<date>-<time>-<number>/<mod id>`, a mod
folder that opens like any other. The message names it and the work still counts
as unsaved. The right end of the top bar always shows the state: saved with its
time and files, unsaved changes, or not saved. In both games, if the editor
stops on an error of its own, it writes the same recovery copy first.
The source-preserving manifest writer retains
comments, order, unedited fields and an existing `entry`. New packages and base
dumps need no entry script.

The editor and Publish look up direct and indirect `requires` in the mods
folder, ticked or not, and use default settings. Publish packs only the
project. Distribute its dependencies separately. F5 loads the project with the
mods it requires and no other, so tick them in the starter first. F5 starts
nothing and names the mod when a required one is off, is not in the mods
folder or has another version; with **Plain game, no modules** every mod is
off. Use the starter to play the full set.

For a mod project, F5 reads the mods folder, ticks and setting values together from
`starter.ini`. A folder chosen in the editor or on its command line still
wins. A missing file means no ticks. If the file exists but cannot be read,
F5 shows the path and the read error and starts nothing. A map without an
open project still plays without the starter settings.
An unticked mod keeps its defaults. The check before the start loads the
same mods with the same values, so a value that breaks a script is refused with
the script's file and line. A value kept for a setting that has become live
(`scope`) is not passed. A refusal over a file of a needed mod names that mod.
When the game still ends with an error, a message window of the editor says the
error as the starter does, and names the crash report when there is one.

Publish uses the same packer as `-pack-mod`. Mods live in the mods folder, so the
Publish folder defaults to `<profile>/published`, outside it, shown in the
Publish folder field and made on the first Publish. Another existing folder
stays selected for the session; a blank field returns to the published folder. Publish refuses a packed mod until unpacked, a
map that is no mission of the mod, a mod changed outside the editor, a folder
inside an install or inside the working mod, a typed folder that does not exist,
and the case where no profile is known and no folder is typed.
When the programs stand in an install, Save writes beneath the `mods`
folder beside the programs and Publish beneath `Againrom/published`, and the
editor makes each folder when it saves or publishes; every other folder
of the install, typed or named in the starter, stays refused.
Publish asks Save and publish for unsaved changes, then separately asks Replace
for an existing RES. Cancel writes nothing at that step. A folder with the same
ID in the output directory is refused to avoid ambiguous discovery. The status
shows the full `mod-<id>.res` path and declaration count. A failed Publish after
Save reports that the mod was saved. Publish checks missing maps, chain links,
parties and script admission before replacing the RES.

For a first playable scenario, follow [Your first map](FIRST-MAP.md)
and [Your first mod](FIRST-MOD.md).

`againrom --editor -mod <mod folder>` uses the same save commands.
A map without a mission keeps its own path.
An existing mod save replaces only changed files, through temporary files
beside their targets. An external change conflicts only when the editor would
write that file. Unwritten files keep their attributes and modification times.
Save As into a mod uses the same project writer.

F5 plays the map as it stands, unsaved edits included. For an open mod project
it stages a copy with the original ID inside the private test-play
directory. The copy can omit invalid rows and show warnings for them.
The editor passes the selected
mission to `-mission` and leaves the working mod and unsaved edits alone.
`-mods` names the project and the mods it requires. With any of those,
`-mods-dir` is the mods folder and `-mod-folder` the test copy, which the game
reads in place of the mod of that name in the mods folder.

F5 passes `-test-play`. The game keeps test files in `testplay-profile`
under the player profile, beside the editor's `testplay` folder. This is
`testplay-profile` beside the program by default, or
`Againrom/testplay-profile` inside an install. If the game uses the
configuration folder or `AGAINROM_PROFILE`, look under that profile.
Save, Load and Delete use `testplay-profile/saves` across launches.
All test maps share this folder and its automatic saves. SAVE stays
inside it. Screenshots go there too. Characters, received maps, scores
and crash reports stay in the test profile. Each F5 takes the player's
current settings and key bindings. Changes to them last for that run.

In the mission Ctrl+Shift+F9 shows each creature's way, order and goal; the
box about the one under the pointer also names its script number, its group's
order and why it stands. The mode also outlines the boxes and squares the
triggers' conditions ask about, with the trigger's number and name. A square
round a unit goes with the unit. The outline is pale once a trigger that fires
one time has fired. With the pointer on open ground inside an area the box says
whether the trigger waits or has fired, how often it fires, and whether the
condition holds. A condition the running game does not check, as one about a
hero who is not in the party, is named so. Single cells and the places of
actions are not outlined; the Layers menu of the editor shows those.

Without an open project, the editor writes the map into its own test mod,
`testplay`, in the editor's player profile (the
`testplay` folder beside the game program, or `Againrom/testplay` when the editor runs
from inside an install), and starts the game beside the editor on the same
base with `-mods testplay -mods-dir <that folder> -hero <kind> -test-play -mission <n>`:
the map as mission `n`, with no character generation. On a base without character
generation, `-mission` uses the default party and ignores `-hero`. The test mod declares the map
as a guest mission after the campaign's first won mission that opens a town
granting a companion; `n` is the lowest number after that mission the game
accepts for a guest (21 on the first game's installs). It carries the text
pages of the installed mission the map was opened from, or of its mod entry,
including current text edits.
Each F5 replaces the test mod's map and pages. A map the report finds an error
in is not played; the report shows. The editor stays open. The source map,
the working mod and the player's campaign files stay as they were.
The map may lie in any folder,
the game folder included: F5 refuses only when the test folder is or contains the opened
map's folder, or is, contains or lies inside the selected mod folder. A
missing game program, or one that did not start, is named in a message window.

On the second game F5 opens the same window with the hero card alone: the
game's character registry holds no companion record, so there are no companion
cards, and the status line says the game holds no companion list. The kind
button offers the heroes the second game's new-game screen offers, read from
its generator description. The test mission is a replacing mission carrying
the chosen party; the hero kind is passed as `-hero`, and campaign problems of
the chosen party are warnings, not a refusal. F5 refuses a map the campaign
cannot run: a numbered scenario map whose mission the campaign does not hold
names that mission, and a map no campaign mission is left to replace says so.

On the first game F5 first opens one window that asks who plays the map. It
holds six cards in a row: the hero, then the
campaign's five companions, `npc22` to `npc26` of the character catalog (the
second and third at levels 2 and 3). A click on a card's top box puts the
character in the party or takes him out; the hero alone is in at first.
Under each card, Skills 100 writes `skills = 100`, All spells writes
`spells = "all"` and Best gear writes `gear = "best"` for that member; a
character who casts nothing has no All spells box, and a character the item
tables hold no best gear for has an inert Best gear box that says so. Start, or Enter, plays the map with exactly the chosen party: the
test mod's mission declares it as its `party` array and no guest. Start takes
no press while nobody is chosen. Cancel, or Esc, plays nothing and writes
nothing. The window opens with the last choice: the kind of hero and every
box, kept by card in the editor's profile file `mapedit-panels.json`, so the
choice outlives a change of map and the editor itself. A card the map does
not offer keeps its boxes for a map that does; All spells on a card that does
not cast beside the kind shown stays chosen but neither shows nor plays. A
kept choice that does not read gives that part its default. The
warnings the notice before a test play listed stand in this window, and no
separate notice follows.

The game composes `npc22` to `npc24` by the hero's class and sex, so the
window names the kind of hero
its cards stand beside on the button between Start and Cancel: man fighter at
first, and a press takes the next of the four kinds. Each companion's card is
the member the game builds beside that hero: his name, his portrait and
whether he has an All spells box. The hero's card has that box when the hero
is a mage. Start passes that kind to the game as `-hero` (`male-fighter`,
`female-fighter`, `male-mage` or `female-mage`), and the game opens no
generation screen: the hero is the one the screen makes when its picture of
that kind is pressed and nothing else is changed, with the picture's name,
statistics and skill at Normal difficulty. The test mission is written with
that kind's `class` and `sex`; a start that reaches character generation
another way and makes another hero is refused in a line. A name wider than
its card stands on two lines.

The window stands for a map with no open project and for a project's own
mission that declares a guest. Such a mission keeps its number and `gold` in
the test copy, and the working mod is not changed. It keeps its `after` too,
unless `after` names another mission of the project: the test copy then plays
it as a first link, after the first main mission whose win opens a town and
that no other mission of the project follows, so the hero alone can start it.
A mission that names `class` or `sex` offers the kinds it plays for. A mission
that declares its own `party` array, replaces a campaign mission or is
selected by its map file shows one more button, Party: Standard plays it as it
declares, with character generation where available. Custom plays the map
with the window's choice and no generation, as the install's guest mission in
place of the replaced one. The last value is remembered with the rest of the
choice. A start by hand with `-mods testplay -mission <n>` and no `-hero`
opens character generation where available. The demo uses the default party
for both starts and ignores `-hero`.
