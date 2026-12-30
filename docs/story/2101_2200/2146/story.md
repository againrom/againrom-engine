# Scripts read more of units, items and spells

## Result

A script of a mod can read the kind of a unit, its place, its effects, and the things a hero wears and carries.
It can count how many things of one name a hero has.
A window, a room and a line on the map read the same values as an event.
Authors can group their own creatures and find misspelled words before starting a mission.
Older mods keep their looks and answers.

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
8. A press reads its starting values. Commands return new values. A missing bound hero cancels the press.
9. A window on a hired person shows the statistics and things it showed before. His worn and pack lists are empty.
10. Reading fields changes no saved or hashed map state.
11. A creature takes its kind from a valid optional key, then the imported family, then its own key.
12. The Creatures page edits the kind. A later mod can override it like the name.
13. The check warns on unknown literal comparisons, count_item words and visible event name reads.
14. The check accepts shared and loaded words, skips computed words and keeps unknown give_item words as errors.
15. A press can give experience to one hero at a time. Passing the party explains that limit.
16. The field table lists each object in both games. A hero has the same values in an event and a window.

## Code

| kind | its one builder | change |
|---|---|---|
| script values | `pkg/modrt/values.go` unitRecord | one unit, item, effect and spell for events and windows |
| units of a map | `pkg/sim/unitsource.go` ScriptUnits | answers each field when it is read, with the picture of the start |
| units of a town | `pkg/game/modunits.go` memberUnits | the same answers from the members of the party |
| things of a unit | `pkg/sim/holdings.go` Holdings | lists, facts and counting for a map and a town |
| words and kinds | `pkg/mapload/scriptwords.go` scriptWords and `unitkind.go` NewModCreature | read items back with ItemByWord and apply the creature kind |
| creature rows | `pkg/mod/creatures.go` creatureKind and `pkg/game/mapeditormodcreaturespage.go` creaturesRows | read, merge, edit and write the optional kind |
| script checks | `pkg/modrt/pagecheck.go` drawChecks and Result.CheckPageItems | `pkg/game/modcheck.go` checks literals against the loaded tables |
| what a window read | `pkg/modui/reads.go` Reads | keeps the answers and compares them |

## Proof

| test | rules |
|---|---|
| `TestScriptUnitsCostNothingUnreadAndShowTheStart` | 4, 5, 6, 10 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 1, 3 |
| `TestTownRoomCalls` | 13, 14 |
| `TestCheatItemKeepsFactoryEffectsAndExactInstalledNames` | 2, 11, 14 |
| `TestTheCardExampleShowsOnlyTheBoundHeroesGear` | 1, 6, 7, 9 |
| `TestFailedPageReleasesMapPress` | 7, 8 |
| `TestScriptFieldsMatchGuide` | 1, 2, 3, 16 |
| `TestANewRowKindIsData` | 11, 12 |
| `TestRowKindsWriteTheirKeysInOrder` | 11, 12 |
| `TestAModsCreatureStandsFirstAndOpensOnItsPage` | 12 |
| `TestTownCommandsStopAtTheFailingLine` | 8, 13, 14, 15 |

Release tests at the release: `TestAnOtherGamesCreatureOfAModPlaysAndSurvivesSaveAndLoad`.

## Open debt

none
