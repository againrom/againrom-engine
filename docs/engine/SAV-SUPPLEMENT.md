# SAV continuation supplement

`/CurrentState/AgainromActions` is the Againrom continuation supplement in the
ordinary application registry. `pkg/formats/sav/native_actions.go` checks its
exact path, unique kind-6 leaf, framing version 1, byte count and zero
padding. A save has no size limit of its own when it is written. Reading
refuses a file above `MaxSaveFile` and one that unpacks to more than
`MaxSaveData` (`pkg/formats/sav/bounds.go`). The payload is JSON. `pkg/game/savactioncurrent.go` checks payload
`Version` 1 and the document-dependent continuation fields. The reader rejects
unknown JSON fields and trailing values.

## Writer carrier record

`WriterCarriers` is an unsigned 32-bit JSON field in the supplement. It records
which original carriers the writer built from its World. The field is metadata;
it neither creates a carrier at LOAD nor changes World state. A missing field
has the deterministic value zero, meaning that the writer held none of the
listed carriers. The current writer emits the field explicitly. It records
`"WriterCarriers":1280` (bit 8, SessionBlock, and bit 10, TerrainBlockPlane) when the saved World holds
the cell planes, which every first-game World does from mission start, and on a
town SAVE of an install whose Worlds hold them (the installed `map.reg` cost
table). A second-game World holds the planes too, so its SAVE records the same
value; a World without planes records 0.
Bits 0..7 and 9 stay clear (DIV-2885, `docs/story/2001_2100/2069/story.md`).

Production LOAD rejects an ambiguous record with
`current actions: invalid WriterCarriers record` and a bounded reason. The
reader counts top-level members after JSON name unescaping and case folding.
More than one occurrence is invalid, including equal values, different letter
case and escaped names. A present member must be one nonnegative decimal
integer JSON token within `uint32` and the known mask. Explicit `null`, strings,
fractions, exponent notation, negative numbers and unknown bits are invalid.
Nested members and string content do not supply the root record. Absence keeps
the historical zero default. Ambiguous input never selects the weaker M2 rule.

The bits are stable wire identifiers. A carrier implementation sets its bit
only after its writer builds that complete carrier from state. Its story must
name the bit and prove the corresponding original-carrier byte instrument.
Loading a carrier from a source file, retaining opaque document bytes or
restoring supplementary current policy alone does not establish this writer
capability.

| Bit | Mask | Original-carrier instrument |
| --- | --- | --- |
| 0 | `0x001` | Buildings |
| 1 | `0x002` | CellRecords |
| 2 | `0x004` | DeadRoots |
| 3 | `0x008` | DyingOwnerActors |
| 4 | `0x010` | Groups |
| 5 | `0x020` | MoverRoutes |
| 6 | `0x040` | Players |
| 7 | `0x080` | Sacks |
| 8 | `0x100` | SessionBlock |
| 9 | `0x200` | SpellEffects |
| 10 | `0x400` | TerrainBlockPlane |

The known mask is `0x7ff`. Any bit outside that mask rejects the supplement;
it cannot silently weaken admission. Future carriers may extend the mask with
new stable bits. Reusing an existing bit for a different carrier is invalid.

## Actor rows

A row of `Actions.Actors` holds these fields a LOAD cannot read from the records.
Each is absent when it holds nothing, and a file without them loads as before.

| Field | Content |
| --- | --- |
| `Summoner` | the caster of a summoned actor, bound like every actor of the supplement; the actor counts against his summoned limit (`R2-ENGINE-776`) |
| `Order.NotStoodDown` | true where the order's state word and Group would give the stand-down mark and the actor does not hold it |
| `Order.StoodDown` | true where the actor holds the mark and the order's state word and Group would not give it; the unit card reads it (`walkRefused`) |
| `Current.AdmittedBookSpell` | the book spell the actor last admitted. In the first game this row alone states it: the actor's word `+0x44` is 0 in every SAVE, as the original writes it (`SAV-1545`), but for a spell a refused order of the original left there. An older save that has the spell in both places loads the same. In the second game LOAD still matches the row with that word |
| `BlessPrepared` | one past the tick a Bless was last prepared at the actor, past its pause too |

## Milestone-2 admission

An original save has no checked continuation supplement and retains every
original-carrier instrument. An Againrom save is admitted to the writer rule
only after the framing, JSON, version, carrier mask and document-dependent
supplement checks succeed. A malformed supplement is an error, never a reason
to treat the file as an original save or to skip an instrument.

For an admitted Againrom save, LOAD, SAVE and cold LOAD must preserve the World
hash and the document bytes its writer owns; following ticks must run. Each
listed original-carrier byte instrument additionally applies when its
`WriterCarriers` bit is set. File names, paths, dates and known failures do not
select the rule. Supplement version 1 alone does not claim any carrier.

The owned document bytes are all ordered campaign Valuable Documents pairs.
They are checked before SAVE and
after cold LOAD. The M2 writer witness saves once at LOAD and once after 60
ticks, compares the World hash at each cold LOAD, and requires both Worlds
to advance through 60 following ticks. Following hash differences are reported
with their first tick; carrier continuation equivalence is not inferred from
this admission rule. Between-mission saves have no World and instead compare
their town state and owned document bytes after cold LOAD. The writer census
also changes the World through its existing route before this round-trip
proof. Original-save subtest names and comparisons are unchanged.

`AGAINROM_M2_ORIGINAL_CONTROL=1` forces the stronger original-carrier path in
the tagged tests. The loss controls copy the admitted input under a new name
and use this path to prove that the byte instruments still detect its
differences. This negative control pins its source bytes by SHA-256; admission
does not read that digest. Other zero-mask saves need not share its loss shape.
The control cannot weaken admission. This is a harness rule; it changes no
original behaviour and needs no new divergence row.

## Town files of the second game

A `Bsg&` town file states the game in the original's records. Leaves in the
`/CurrentState` of the file itself hold what the records have no place for:

| Leaf | Content |
| --- | --- |
| `AgainromSeed` | the random session. Every town file has it; a mission file has it but for those named under Mission files |
| `AgainromMods` | The mod mark uses the object numbers of this file. Its optional mission record names creature types and definition rows, building classes, trigger items and live fields, and gives the map dimensions. In `fields`, `state` distinguishes mod memory from a setting of the same name. `mission` marks memory for one mission. Both flags default to false. `mission.map` is the mod whose map the mission runs on. The optional `kept` holds what LOAD took for mods that are off: `things` (holder, mod, key, code, item, count, slot or place; with `word`, the code a thing stands as while only its own material is put away, and no item), `spells`, `values`, `units` (creatures of the mission: place, health, owner, Group, things and spells) and `buildings` (its buildings: record, cells, casters, shop and the script rows that name them). SAVE writes it again unchanged. LOAD names a row that does not read and leaves it out. Without it nothing is kept. The optional `hire_mods` names the mod (`mod`) of each hire number from 101 to 200 (`hire`) that `hires`, `hire_marks` or `hire_cells` hold. A row with `away` holds these three lists for a mod whose number another mod's hire has now. An older file has none: its hires belong to the mod that has the number at LOAD. |
| `AgainromActions` | `Version` 1 with `Town`, and party, object and inventory rows where a mod names an item or a member differs |
| `AgainromForm` | the engine's own document, as in a mission file |

A row of `Town` stands only where the records give another value: `Session`,
`Bag`, `Won`, `Place`, `Room`, `Shop`, `Tail`, `Diary`, `Kept`, `Loose`,
`ModTown` (`pkg/game/townleaves.go`).

The place list of the campaign tail holds only places of the game's catalogue,
and its ordinal counts in that list (`tailPlaces` in
`pkg/game/secondmodtown.go`). A mission of a mod stands in `Place` alone; where
it is the current place the ordinal is 0. A town of a mod stands in the list as
the nearest open town of the game, measured at SAVE on the world map.

`ModTown` stands where the party is in a town of a mod, or entered its mission
from one: `Mod` and `Key` name the town and `Near` is the number of the town in
the list. Such a file is `.savx`. LOAD finds the town by mod and key, whatever
number it has now. Where no active mod has it, or the row is absent, the party
stands in `Near`, else in Kaarg, and the LOAD window says so. A town of a mod is
never in `Place.Available`: whether it is open follows from the missions won.
The `locations` of the mod mark follow: who stood in that town stands with the
party, and who stood in another town that is gone stands in `Near`.

A mission file read by its records alone takes a current mission of a mod from
the mission number of the file's head, whatever place the ordinal names.

### What LOAD reads

`sav.LoadDocument` alone chooses, for a town and for a mission alike:

| The file | Read |
| --- | --- |
| `AgainromSeed`, and every leaf reads | the records and the leaves; `AgainromForm` stays unread, whatever it holds |
| no `AgainromSeed`, `AgainromForm` | `AgainromForm`: every file of an older build, and the missions named below |
| neither | the records; in a mission the `Mission` rows too, where they are |
| a leaf does not read (its frame, its JSON, its version), `AgainromForm` | `AgainromForm` |
| the same without `AgainromForm` | the records and the leaves that read; an unreadable `AgainromMods` is named and the items load by number |
| a leaf of an unknown name | left out |

A leaf may read and yet not fit the records. LOAD then begins again, once, with
`AgainromForm` (`readSave` in `pkg/game/fileleaves.go`); without it the fields of
the leaf come from the records. Each change of the source has a line on stderr.
A leaf that is lost with no document in its place is told to the player on the
LOAD page: the save opens, and a row says what may be missing (`load.part`).

## Mission files of the second game

A mission file has the records, `AgainromSeed`, the `Mission` rows of
`AgainromActions` (`pkg/game/missionleaves.go`, `pkg/game/missiongroups.go`) and
`AgainromForm`. Under a mod that changes the game it has no `AgainromSeed`, and
LOAD reads `AgainromForm` (`missionFileSession`): the mod mark there names objects
by their numbers in that document. The same holds for a mission with a number
above its field in the records that no row states (DIV-7020,
`exceedsMissionRows`); money, waiting orders and the attack of a Unit have rows.

A mission of the engine's own begun with cell planes (`BegunWithCellPlanes`),
as every new one on an install with `data/map.reg` is, has `AgainromSeed`; its
rows `Form`, `Listed` and `Slotless` state that its buildings, slots and Groups
are its own. Two kinds of its own have none (`begunHere`): a mission an older
build began there without planes, whose program, counts and item table are those
of that build, and one with a building whose words `Form` does not state. There
the row `Spare` holds the random session, and where `AgainromForm` or the
actions leaf inside it does not read, or its records do not make a whole
document, LOAD reads the records and the rows (`sav.LoadRecords`,
`spareMission`). An actions leaf of a newer build, with a
member or a version this one does not know, is not damaged and refuses.

An older build wrote each mission begun with cell planes so, without the three
rows, and LOAD reads such a file as before: `AgainromForm` first. By the records
a ghost's way, some cells beside buildings and a Group's script mark may differ.
No other file without `AgainromSeed` has `Spare`; there a damaged `AgainromForm`
refuses.

A row but `Random`, `Actions`, `Weighed`, `Listed`, `Kept` and `Numbers` stands only where the records give another
value:

| Row | Content |
| --- | --- |
| `Kinds`, `Party`, `Roster` | the kind of each unit, and the members and constructed persons of the engine's own. `Pieces` of a kind are the things a unit wears and carries that are not as its kind has them: those of an own unit leave their weight and operands to the item table, another's state them (`pkg/sim/plainpieces.go`). The gains and the room of permanent changes of the statistics (`PotionStats`, `PotionHeadroom`) stand for every own unit, and for another only where it has gains |
| `Groups` | the registry of AI Groups: how it was built, its order, numbers and Groups of a player's order |
| `Traversal` | the order the units act in, by their Token Identity keys |
| `Unlisted` | the Groups whose records are marked and which the World does not list |
| `Relations` | the cells of the relation matrix the file states otherwise |
| `MadeOwner` | the owner word of that matrix which SAVE made for a mission without one. LOAD leaves it out of the World; another word in the file stays (`restoreMissionContinuation`) |
| `Activity` | the script marks of Groups whose records hold another |
| `Listed` | in a mission of the engine's own, always and in the place of `Activity` and `Unlisted`: the World's whole list of Groups with their script marks. It was made at the map's start, and LOAD makes one of the units that stand. An empty row is an empty list, no row leaves the list to LOAD |
| `Names` | the units and the Group that each record left out of the map's script names, a unit by the key of its record or, where it is gone, by its number: the return of an Outpost's Group asks whether the script names it |
| `EntityIDFloor` | the lowest number a new actor may take. Without the row it is the one after the last unit and body of the World |
| `Numbers` | the numbers of the units and bodies in the World, by the keys of their records: `First` and the `Units` that follow one another from it. No record has such a number, and LOAD counts the units it finds, so after one that left the field each unit would take the number of the one before (`pkg/game/missionnumbers.go`). It stands in every file of a mission with units: the numbers of LOAD follow from the map, the party and the order of the records, which SAVE does not count. Where all numbers are equal already LOAD does nothing |
| `Apart` | the members of the party whom no record gives to it (`pkg/game/missionmembers.go`): one who fell, whether his body lies on the field or has left it, whole with the `Template` of what he entered the mission with, and one who serves another Player. `At` is his place in the party, `Unit` the key of his record, 0 without one, and `Member.Entity` his number, which no new actor takes. A file without the row leaves him out of the party, as earlier builds did. With the row LOAD starts no new hero where every member is dead |
| `Beside` | the units of the party's Player who are no members of the party and whom LOAD would take for some by the names and numbers of their rows, or take along at the mission's end as heroes: a person or a creature a command, a mod or a script brought into the mission. By the keys of their records. Most files have no such row; without it the records decide, as in earlier builds (`stateBeside`) |
| `Steps` | the last step of units that stand, by the keys of their records: the direction, the rate, and the length where no rate gives it (`sim.LastStep`). The next order of a unit goes on from it |
| `Random` | the state of the World's stream, of the session in `AgainromSeed` |
| `Unclocked` | the units whose action clock has not begun |
| `RuntimeOrphans` | the runtime ids no object carries |
| `Motions` | the turn, step, walk, pursuit, post, group speed and command Group of a unit in the middle of them (`pkg/game/missionmotions.go`, `pkg/sim/missionmotion.go`) |
| `Actions` | `Units`: the order, the attack, the cast, the escort and the patrol of each unit that has one, in the sequence of the World's list of orders, and in its `Scrolls` the scroll he uses and the one that waits behind it, each with its whole item; `Casters`: who cast the lasting effects; `Scripts`: the casts of the map's script and of buildings that wait for the next step (`pkg/game/missionactions.go`, `pkg/sim/missionaction.go`) |
| `Spells` | the lying areas and the flying spells the mission cast itself, by the keys of their records: the caster, the power, the phase and the birth tick, and the cells of a cloud whose spell has no cell layer (`RingCells`), which no cell record names; `Form`: whether the World keeps a graph and a table of loaded effects (`pkg/game/missionspells.go`) |
| `Form` | for a mission no LOAD began. `Planes`: it has cell planes of its own, its roster of structures is the one the start gives, its cell slots name its units without a key, and its standing walls of fire are marked in the block grid. Without `Planes` the World has no cell planes: whether it holds a roster of structures and imported motion, and the cells of its slot table (`pkg/sim/nativeform.go`). A loaded mission has the row too when the file it came from gave no planes; `Scenery` says that its block plane marks the scenery and the border, which close a cell to a ghost, and LOAD then keeps the plane it built |
| `Order` | the members of a party of three or more in the party's own order, by the keys of their records |
| `Costs` | the cells whose cost is not the one LOAD derives of the map and the cell records; the records have no plane of costs (`restoreMissionCosts`) |
| `Sacks` | the things on the ground that leave their weight and operands to the item table, by the cell of their sack; `Kindless`, those of equipment without an item kind, for which SAVE builds a record with one |
| `Codes` | the codes of weapons, shields and armour whose row of the item table has no operands; LOAD builds them for the units of the records, a mission of own units has none |
| `NoHealing` | the Players without a healing policy; a Player's record always states a share |
| `Reserves` | the mana reserve in percent of units whose own is not the one in their Player's record (F58): the second game's derive of a unit sets a fixed one |
| `AutoSpells` | the series of support spells a unit casts by itself, in the player's order (DIV-7968), by the key of its record. Its command has one place, `+0x78`, which holds the first spell; none or one spell has no row (`missionSeries`) |
| `Balances`, `SackGold` | the money of a Player and of a sack above 32 bits, in the bytes of `WideBalances` and `WideSackGold` |
| `Unrecorded` | the cells whose record SAVE made for the file and the mission had none for (`restoreUnrecorded`) |
| `Untailed` | the cells whose record has an empty trigger in the file and none in the mission: a unit of several cells stops at a cell with one |
| `Recordless` | the cells with a trigger or slots and no record, which the file has one for |
| `Slotless` | the cells without slots which have a record or a trigger, and which the file has slots for |
| `Events` | the cells whose record in the World holds the trigger a script put there in play (`sim.World.EventCells`) |
| `Unpriced` | in a loaded mission without cell planes, the cells without a building that the file has a record for and the World no price of (`restoreUnpriced`) |
| `Bodies` | the units that fell in the mission and lie there past their fall, by the keys of their records: the stage of decay, the state, the post, the thresholds and the sight. LOAD makes a whole unit of each such record; a body an original's save brought is joined to the map's unit (`pkg/game/missionrecordrows.go`, `sim.MissionBody`) |
| `Words` | `Generated`: the unit was made in play, as a summoned creature is, and LOAD does not bind him to his record as a unit of the file. Beside it the mana floor, the definition row, the template word and the kind word of units whose records hold the value an original's save has there (`secondFormHolders`). The kind word stands only where SAVE made the low half of the template word; any other record gives the unit its own at LOAD |
| `Weighed` | the codes of the item table of a World with cell planes, always: LOAD puts the things of all records in it |
| `Scorched` | the burnt cells the map shows |
| `Planes` | the cells whose block bytes LOAD would change: a layer taken where no unit stands, or a block the file has otherwise, and those behind the last block (`0xeded`) but for the rim (`sim.World.LoosePlanes`) |
| `Owners` | the slots of the casters of the projectiles in flight, by the numbers of the projectiles, but for slot 0 (`sim.ProjectileOwner`). The engine document has the same list as `ProjectileOwners` |
| `Kept` | in every file with `AgainromSeed`, what goes on and no record holds (`pkg/game/missionkept.go`): `Outposts`, the running flag and the remaining count of each Outpost by its owner and Group (DIV-5713); `Quests` and `Guests`, the quests of the map's Inns and the units inside them, by the keys of the units' records, 0 for a unit that is gone. A file without the row is one of a build that lost these: LOAD takes them and `Owners`, and nothing else, from `AgainromForm` where it reads (`takeCopied`) |
| `Marks` | the marks of spells the map still draws, their ticks and spells, and the book spell a unit last admitted (`sim.MissionMark`) |
| `Claims` | what the bodies keep that LOAD gives the living alone, by the keys of their records (`sim.BodyClaim`): the claim of the walk; `CommandGroup`, the command Group a body fell in; `Class`, the drawn class of a body with a hero's type where it is another; `ClassFixed`, that its class does not follow its equipment, as a hire's |
| `Tokens` | the Tokens of the loaded effects in their order, ended effects too: `Record`, the key of the effect, and `Value` where the record holds another. LOAD otherwise takes those of the records without the mission's own casts |
| `Casters` | the casting buildings, where the owner of one has no Player's record or its power a cap (`unownedBuildingCasters`). Without the row the records' list stands; an empty one means that no casting building is left |
| `Waiting` | what waits beside the World (`pkg/game/missionwaiting.go`): `Orders` given and not yet carried out, as in a pause, with units by their keys and things by their mark without a number; `Weapons`, each unit's pair before its last weapon swap; `Notices`, the events behind an open window |
| `Screen` | what the driver shows (`pkg/game/missionscreen.go`), by the residue table of `pkg/game/residuecarrier.go`, with units by the keys of their records: `DeathAges`, how long each body lies; `Runs`, the casts under way, whose `Spell` is a spell number; `Animation`, the clocks of steps and strikes, where `Strike` is the wind-up that opened a run; `TargetMarks` and `Heals`, whose pictures are those of spells; `SpellSounds` that wait; `Sight`, the cells in sight, as `Cols`, `Rows` and the lengths of the `Runs`, the first out of sight. The explored cells are those of `/Fog/Data`, and no other cell is in sight. Without `Sight` LOAD counts it from where the units stand. A file without the row does not say which bodies are past their fall, and each falls once more |

The same leaf has the `Town` rows of a town file for the campaign the mission
belongs to (`missionTownRows`, `missionSession`): the session with the view, the
offers and the entry purse, the missions won and the kept tail without its
client cells. Two rows stand in a mission's file alone: `Bank`, the cells of the
campaign's bank that differ from the running mission's, and `EntryTown`, the
town the mission was entered from. The tail holds the running mission's bank:
LOAD gives it to the World and the bank with the rows to the campaign.

`Actions` is complete: a unit it does not name has no order, attack or cast after
LOAD, whatever his record gives. The bytes of an order (`Order.Projected`) are
those that differ from the command of the unit's record. A unit whose order
names a unit without a record is left out, and his Group gives him a new order.
A summoned creature whose caster has no record stays a summoned one of nobody,
and each such caster keeps a limit of his own.

A scroll in use has left the pack and lies in no record, so its row is the only
place of the item. After LOAD the item has no number, like every thing of a
mission read from its records, and it enters the pack again where the
cast is called off. A file of an earlier build has no such row: the scroll is
gone, the order that waits for it ends on LOAD, and the mission saves again.
An effect whose caster is a body names the body; where nobody has the key, the
effect has no caster.

A row that does not fit is left out alone, with a line on stderr: a movement or
an order leaves its unit to his record, an effect goes on as the records state
it (a cloud whose spell has no cell layer ends, for its row alone has its cells),
and a relation, a clock, a cell or the sequence of units stays as LOAD built
it. The whole leaf does not fit where a fault says that it is not of this file or
would make a wrong World: `Kinds`, `Groups`, `Party`, `EntityIDFloor` and the
`Town` rows. A member whose actor stands outside the party, given to another
Player, is taken as one of `Roster`; a dead one has no row to fit. Any other
fault of a LOAD by the records and these rows makes it begin again with
`AgainromForm` too (`misfitOf`).

## Extended character file

`.chrx` (first game) and `.a2cx` (second game) hold a network character who does
not fit the original's file (DIV-7112). `pkg/game/characterext.go` writes and
reads them. All numbers are little-endian dwords.

| Offset | Content |
| --- | --- |
| 0 | `AGCX` |
| 4 | format, 1 |
| 8 | n, the length of the original's part |
| 12 | m, the length of the records |
| 16 | the original's `.chr` or `.a2c`, whole, each value at the nearest its field holds |
| 16 + n | the records; the file ends after m bytes |

The records are one raw DEFLATE stream of an `&YA1` state store whose only
directory is `/CurrentState`. It holds these leaves in the framing they have in a
SAV, and no other record (`sav.EncodeSupplement`):

- `AgainromActions`: a supplement of `Version` 1 whose `Roster` holds one member
  with a `Template`, the form of a party member who stands on no map. Every other
  member is a scalar or empty, and the hero's lists hold at most 262144 elements
  together; a file past that is refused before it is decoded.
- `AgainromMods`: the mod mark, where a mod that changes game state is active. An
  item record of the `Template` holds the stand-in of a mod's item, as in a SAV,
  and the mark's `items` name the record (its place in the `Template`), the item's
  code, and its mod and key. Its `positions` are the items worn
  in wear positions: the member, the position's key, the item with its mod and key, and whether an inn marked it.
  A state with an occupied wear position is a SAVX; the original's records keep the twelve places.

A file is read under another mod set where the active mods add every item
the mark names, whatever their version, files or settings; each takes the
code its mod and key have now. A file without a mark names none and is read under
any set. Else the file is refused in the words of a save's mod mismatch.

LOAD takes the name, sex, class and money from the original's part and the
statistics, skill experience and things from the records; in the first game also
every other fact of the hero's graph. A file is at most 1 MiB, one a network game
carries at most 512 KiB, the inflated records at most the two leaves' bounds. The
hero has at most 65536 things and 65536 effects, with 255 effects on one thing.
The writer reads an extended file back before it replaces the old one.
The content names the form: a file of either form reads under either extension.

## Compatibility

The new field keeps the existing JSON version and all existing field names.
Historical supplements without it read as zero. Older engines that reject
unknown JSON fields cannot LOAD a new supplement containing `WriterCarriers`.
The field is not part of a gob-persisted struct and adds no World wire field.

`ModTown` is absent where no town of a mod is involved, so every older file reads
as before. A build without the field refuses a file that has it.

`AutoSpell` of an actor or a party member is what he casts by himself. None or
one spell is a number, the form of every older file; a series of support spells
is a list in the order the player marked them (DIV-7968). A list with a number
twice, a zero or a number past the last spell does not read.
