# Scripts read more of units, items and spells

## Result

A script of a mod can read the kind of a unit, its place, its effects, and the things a hero wears and carries.
It can count how many things of one name a hero has.
A window, a room and a line on the map read the same values as an event.
Mods written before keep their looks and their answers.

## Authority

- Owner: «A script call has one name and form and works alike anywhere.»
- DAT-ITEMNAME-010: the item names of the first game are not localised.
- MAGIC-ATTACH-016: running effects are held by spell, one of each on a unit.

## Rules

1. A field that a unit has no value for is zero, empty or None. No field is missing by game or by kind of unit.
2. Kind, type, tier and the words of items and spells are equal in every language and on every machine.
3. The shown name of an item or a spell is read in a window only. An event refuses it and names the word.
4. A unit in an event shows the moment its function began, also when a field is read after a change.
5. The function of the next mod sees what the one before changed.
6. Counting things costs a fixed number of steps, changes nothing and equals the sum over worn and carried things.
7. A window is filled anew when a value it read changed, and not because a unit moved that it never read.
8. A press reads the values of its own moment. When the hero is gone the window closes and nothing is called.
9. A window on a hired person shows the statistics and things it showed before. His worn and pack lists are empty.
10. What a script reads is no part of a save, of the state of the map or of its digest.

## Code

| kind | its one builder | change |
|---|---|---|
| script values | `pkg/modrt/values.go` unitRecord | one unit, item, effect and spell for events and windows |
| units of a map | `pkg/sim/unitsource.go` ScriptUnits | answers each field when it is read, with the picture of the start |
| units of a town | `pkg/game/modunits.go` memberUnits | the same answers from the members of the party |
| things of a unit | `pkg/sim/holdings.go` Holdings | lists, facts and counting for a map and a town |
| words | `pkg/mapload/scriptwords.go` scriptWords | the word of an item, read back by the item reader |
| kinds | `pkg/mapload/unitkind.go` | one table, also the groups of the editor's unit list |
| what a window read | `pkg/modui/reads.go` Reads | keeps the answers and compares them |

## Proof

| test | rules |
|---|---|
| `TestScriptUnitsCostNothingUnreadAndShowTheStart` | 4, 5, 6, 10 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 1, 3 |
| `TestTownRoomCalls` | 1, 3, 6, 7, 8, 9 |
| `TestCheatItemKeepsFactoryEffectsAndExactInstalledNames` | 2 |

Release tests at the release: none.

## Open debt

- The guide does not list the fields yet, and the check of a mod does not name a wrong word: the second part.
- The kind of a mod's own creature is that of its origin or its key until its row can name one: the second part.
