# The groups on Ctrl and a digit survive a save of a mission

## Result

The ten groups a player binds with Ctrl and a digit are now part of a mission save in both games.
After a load each digit selects the same units as before, and the digit stands over each of them.
A save the original made with groups gives them to the player, and ours keeps them in the same lists.

## Authority

- `SAV-1437` (High / Medium): a SAVE writes `Objects/Group0` to `Group9`, each only when it has a unit.
- `SAV-1487` (High / Medium): a mission LOAD gives each listed unit its number; an id not found is skipped.
- `SAV-1438` (High / Medium): these lists and the four spell keys are the only key binds of the state store.
- `R2-ENGINE-614`, `R2-SESSION-577`, `R2-ENGINE-3087`: the second game writes, reads and skips the same way.
- `R2-ENGINE-4202`: the second game reads a single number as a list of one.
- DIV-6604: the digit over a bound unit. DIV-7114: a unit bound to several digits. DIV-7115: a town save.

## Rules

1. When a mission is saved, each group with a unit on the map is written; an empty group is not.
2. When a mission is loaded, each digit holds the units its list names; an id no unit has is skipped.
3. When a save holds no group, as every older save of this engine, no digit is bound after the load.
4. When every unit of a group is gone, the digit does nothing and the next save leaves the group out.
5. When a unit of a group changes its owner, before or after a load, the digit selects the player's units only.
6. When nothing changed in a group, the next save keeps its list as the original wrote it.
7. When a mission starts, no digit is bound.
8. When a first-game town file with groups is loaded and saved in town, the lists stay, with the present members.

## Code

| kind | its one builder | change |
|---|---|---|
| application state of a SAVE and LOAD | `projectApplicationState`, `applicationOrigin.state` | the ten groups |
| state store shape | `commonStateShape` in `pkg/formats/sav` | a Group list may stand beside the selection |
| state store record writer | `storeStateRecord` in `pkg/formats/sav/stateleaf.go` | shared with the engine leaves |
| renamed runtime ids | `renameStateRuntimeIDs` in `pkg/game/savruntimeids.go` | the groups follow the selection |
| town file | `cityBaseDocument` in `pkg/game/currentsave.go` | the loaded file's groups |
| viewer state of a save | `SaveApplication`, `RestoreSaveApplication` in `pkg/ui` | the groups |

## Proof

| test | rules |
|---|---|
| `TestMissionFileGroupsReachTheDigitsInBothGames` | 1, 2, 3, 4, 6, 8 |
| `TestReleaseBoundGroupAnswersItsDigitAfterLoad` | 1, 2, 7 |
| `TestAGivenUnitLeavesAPartySelection` | 5 |

Release tests at the release: `TestReleaseBoundGroupAnswersItsDigitAfterLoad`.

## Open debt

- DIV-7114 waits for a claim on the routine that Ctrl and a digit runs.
- A unit given away stays in its group without a digit over it; a group of such units only selects one of them,
  as a click does. No claim says what the original does with its number.
- DIV-7115: a second-game town file of the original loses its groups at our town save, and a town save after a
  mission holds none.
