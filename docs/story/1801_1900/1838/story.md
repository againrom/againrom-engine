# A second-game mission save keeps outposts, inns, signpost numbers, own names and corpse commands

## Result

A mission save of the second game that holds a named outpost or inn now opens and is saved again as the same class.
A signpost whose action number is zero keeps that zero, and a signpost nothing names stays unnumbered. A companion
whose own name is written out in the save keeps it, and an empty one stays empty. A corpse in a loaded save keeps the
orders data it held. First-game saves are unchanged.

## Authority

- Owner: a field is written from the current state, then a rule, then the loaded bytes, then a constructor value.
- Outpost: `R2-SESSION-502`, `R2-SESSION-563`, `R2-ENGINE-2372` (High for the direct bodies; indirect writes Medium).
- Inn: `R2-ENGINE-512`, `R2-ENGINE-517`, `R2-ENGINE-1820`, `R2-ENGINE-2372` (High, RU for the Serialize slot).
- Zero count: `R2-ENGINE-512`, `R2-ENGINE-517`, `R2-ENGINE-518`; `R2-ASSET-123`: no shipped campaign map has one.
- Own name: `R2-ENGINE-209`, `R2-SESSION-101`, `R2-SESSION-352`, `R2-ENGINE-908`, `R2-ENGINE-910`.
- Corpse command: `R2-ENGINE-209`, `R2-ENGINE-541`, `R2-ENGINE-937`, `R2-ENGINE-1106`, `R2-ENGINE-777`,
  `R2-ENGINE-1795`.
- Divergences: `DIV-4498`, `DIV-5385`, `DIV-4479`, `DIV-4172`, `DIV-4337`, `DIV-5185` narrowed;
  `DIV-5713` owner-accepted;
  `DIV-5714`..`DIV-5718` unused and returned.

## Rules

1. A second-game Outpost record is a Building's fields and no word more; the first game's keeps its own.
2. A second-game Inn record is a Building's fields under its own class name; the second game has no Tavern record.
3. A structure of an Inn kind is saved as an Inn, whatever class its loaded record had.
4. A Pointer's word is the count its gated map entry stores, zero included, and -1 when no gated entry names it.
5. A Pointer whose word is zero or -1 runs no action.
6. A companion whose record stored an empty name is shown under his identity's line and saved empty.
7. A companion whose record stored that line itself is shown alike and saved with it.
8. A corpse of a loaded dead list is saved with its loaded command; a reference takes its record's key in the new file.
9. The engine document's LOAD and SAVE write the same fields.

## Code

| kind | its one builder | change |
|---|---|---|
| structure class stream | `pkg/formats/sav/profile.go` `secondProgrammes`, `ground.go` | Outpost, Inn; no Tavern |
| second-game record writer | `pkg/formats/sav/engine_form.go` `documentForm` | Inn retype, Outpost's fields dropped, body command |
| structure import | `pkg/game/originalstructures.go`, `pkg/sim/savedstructures.go` | `SavedInn` |
| structure projection | `pkg/game/savstructureproject.go`, `savform.go` `secondFormKeeps` | Inn by kind or class |
| Pointer word | `pkg/sim/structureuse.go`, `pkg/mapload/structureuse.go`, `pkg/game/structureuse.go` | `PointerUnnamed` |
| party member from a file | `pkg/game/originalparty.go` `restorePartyCharacters` | `PartyMember.OwnName` |
| companion name holder | `pkg/game/savform.go` `secondCompanionName` | own names kept |
| command import | `pkg/game/originalgroups.go` `applyOriginalGroups`, `sav` `readUnitCommand` | dead list rows |

## Proof

| test | rules |
|---|---|
| `TestSecondMissionKeepsANamedOutpostAndInn` | 1, 2, 9 |
| `TestSecondMissionWritesAnInnKindAsAnInn` | 3 |
| `TestSecondMissionKeepsAPointersZeroCount` | 4, 5, 9 |
| `TestPointerSlotsCountTheNodesBeforeThePosition` | 4 |
| `TestSecondCompanionKeepsTheStoredOwnName`, `TestSecondTownCompanionKeepsTheStoredOwnName` | 6, 7, 9 |
| `TestSecondCorpseKeepsItsLoadedCommand` | 8, 9 |
| `TestSecondMissionProducerKeepsEachRecordField` | 1, 2, 4, 7, 8, 9 |

Release tests at the release: the second-game mission release save witnesses.

## Open debt

- A Shop or an Outpost the engine built from its map is saved as a Building: DIV-5713.
- What an Outpost saves past its Building body (`R2-SESSION-503`): DIV-5185.
- A loaded corpse's literal own name equal to his line is emptied: DIV-4337.
- A Pointer word that differs from its map's count is written as the count: DIV-4498.
- Owner-accepted, no debt: DIV-5713.
