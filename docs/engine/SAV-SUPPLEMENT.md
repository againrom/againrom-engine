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

A row of `Actions.Actors` holds two fields a LOAD cannot read from the records.
Both are absent when they hold nothing, and a file without them loads as before.

| Field | Content |
| --- | --- |
| `Summoner` | the caster of a summoned actor, bound like every actor of the supplement; the actor counts against his summoned limit (`R2-ENGINE-776`) |
| `Order.NotStoodDown` | true where the order's state word and Group would give the stand-down mark and the actor does not hold it |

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
| `AgainromSeed` | the random session. Every town file has it, no mission file does |
| `AgainromMods` | the mod mark, its object numbers those of this file |
| `AgainromActions` | `Version` 1 with `Town`, and party, object and inventory rows where a mod names an item or a member differs |
| `AgainromForm` | the engine's own document, as in a mission file |

A row of `Town` stands only where the records give another value: `Session`,
`Bag`, `Won`, `Place`, `Room`, `Shop`, `Tail`, `Diary`, `Kept`, `Loose`
(`pkg/game/townleaves.go`). `sav.LoadDocument` alone chooses what LOAD reads.
With `AgainromSeed`, and with every leaf readable, it is the records and the
leaves, and `AgainromForm` stays unread. Without `AgainromSeed`, or where a leaf
does not read (its frame, its JSON, its version), it is `AgainromForm`.

Without `AgainromForm` a file that has no `AgainromSeed` is read by the records
alone. One leaf that does not read then gives its fields to the records, with a
line on stderr, but an unreadable `AgainromMods` refuses the file. A leaf of an
unknown name is left out.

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
