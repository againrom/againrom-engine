# Second-game unit groups, new unit, unit switches and map report rules in the map editor

## Result

On a second-game map, adding a unit now asks its group, and a group is the pair of its owner and its number: the group
list, the new group number and each group warning are the owner's alone, and two owners may hold one number. A unit of a
definition the map holds no unit of can be placed when it is a creature. The unit window names the person, Inn offer and
no-drop switches, and says what the definition gives and what the record holds. The map report runs two more rules,
script-reference and structure-overlap, with what the game does. First-game maps keep every rule.

## Authority

- Owner: «Что по паритету rom2 редактора с rom1? Отряды полностью редактируемы?», then «Запускай».
- The map editor is Againrom's own authoring tool; no divergence row applies and none of DIV-5625 to DIV-5632 is used.
- Group key (owner, number): R2-ENGINE-2280. A script's literal group reference keys on the number alone.
- A unit the actor builder builds: owner found, built actor word +0x0e not 0, placement succeeds; the id is never
  compared: R2-ENGINE-2283, R2-ENGINE-1325. Word +0x0e comes from the definition row's type id, not from the file.
- Bit 0x10 of +0x0c selects the Humans arm; bits 1, 2, 4 of +0x10 are Inn offers, bit 8 no drop and no experience
  (R2-ENGINE-513, R2-ENGINE-537, R2-ENGINE-535).
- The record replaces the health pair; the definition gives the rest, and the difficulty block scales a creature's
  health, to-hit and defence (R2-ENGINE-2281, Medium).
- A late reference 8000 to 9999 under a group, player or unit parameter is left to the session table, not read as a
  literal (R2-ENGINE-044, R2-ENGINE-1318).

## Rules

1. The second game's Add unit asks the group, offering the lowest number its owner does not hold.
2. A group number of two owners is two groups: no refusal, and a warning names the group's player.
3. A first-game group is still the number alone.
4. A creature of a definition the map lacks is a new record: server id, owner, group, health -1, type id at 0x08.
5. A person of such a definition is refused, and so is a row of type id 0 or below: the game builds no actor of it.
6. The person, three Inn offer and no-drop switches change one bit each and say what it does; other bits stay raw.
7. The unit window says what the definition gives and what the record holds.
8. script-reference is a warning and structure-overlap states the bridge outcome; the five other rules stay off.
9. A late reference is not reported by script-reference.
10. Ctrl+1..9 puts a unit in its own owner's group, and 1..9 selects the owners' groups of that number in turn.
11. The selection window and the paste note count a group by owner and number.

## Code

| kind | its one builder | change |
|---|---|---|
| per-game table | `editRows` in `pkg/game/mapeditrow.go` | second row: group scope, switches, sheet words, outcomes |
| add steps | `NewRecordStep` in `pkg/game/mapinspectionadd.go` | group step; `freeGroup(owner)` |
| group seam | `SetUnitsGroup` in `pkg/game/mapinspectiongroups.go`, `pkg/ui/mapeditorgroups.go` | owner scope |
| new unit | `unitFromTemplate` in `pkg/game/mapinspectiontemplate.go`, `NewSecondUnitRecord` | record of a new definition |
| unit fields | `secondUnitFields` in `pkg/mapedit/second.go` | named bits |
| map report | `mapRules` in `pkg/game/mapcheck.go` | two rules with `Second` |

## Proof

| test | rules |
|---|---|
| `TestSecondGroupStepIsScopedToTheOwner` | 1, 2 |
| `TestMapEditorGroupsByOwnerScopeTheNewNumberAndTheWarning` | 2 |
| `TestSecondUnitAddAsksTheOwnerAndWritesIt` | 1, 3 |
| `TestSecondNewUnitOfADefinitionTheMapLacks` | 4, 5 |
| `TestSecondUnitSwitchesChangeOneBit` | 6 |
| `TestSecondUnitWindowSaysWhatTheDefinitionGives` | 7 |
| `TestSecondMapReportReadsScriptReferencesAndStructureOverlap` | 8, 9 |
| `TestMapEditorOwnerGroupCtrlNumberPutsTheUnitInItsOwnersGroup` | 10 |
| `TestMapEditorOwnerGroupNumberKeyCyclesTheOwners` | 10 |
| `TestMapEditorOwnerGroupSelectionWindowNamesBothOwnersGroups` | 11 |
| `TestSecondPastedGroupsCountOwnersApart` | 11 |
| `TestSecondMapCheckAdmitsFiveRulesWithTheGamesOutcome` | 8 |

Release tests at the release: none.

## Open debt

- A new creature takes +0x0a and +0x20 from the map's first unit: the claims let both take any value and the format
  has no empty value for them. A map with no unit cannot place one for that reason.
- The +0x08 word equals the row's type id for 6395 of 6395 installed English creatures and for
  971 of 1066 persons, so a person of a new definition is not placed; it differs for 95 of 1066
  installed persons (the NPC rows and three others).
- A nonzero file word at 0x0e was asked for; the claims make it a built word from the definition row's type id, so
  the editor refuses a row of type id 0 or below and writes no file word.
- structure-overlap reports a first-game census; the game's result for a kind other than a bridge is not read.
