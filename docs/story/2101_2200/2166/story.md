# A script of a mod can act by chance

## Result

A mod can do something now and then: one call takes a percent and answers yes or no.
It works in every event of a mission and in a button of a window on the map.
The numbers are apart from the game's own, so asking changes no blow, no find and no enemy.
All machines of a network game and a loaded save get the same answers.
The example Luck sometimes pays gold for a kill, and the starter sets how often and how much.

## Authority

- Owner: a script gets `chance(percent)` from a generator apart from the game's own.
- Owner: a call has one name and one form everywhere.

## Rules

1. The call answers true in the given percent of 100 calls, never at 0 and always at 100.
2. Anything but a whole number from 0 to 100 is an error of the script that names the bounds.
3. Asking moves no draw and no hash of the game, in both games and in both random modes.
4. No save holds anything of it. A loaded World and every machine answer alike.
5. Two calls of one step are two numbers. A call with a bad argument takes none.
6. It works in facts, in questions and in a press on a map, which goes on as an order and draws at its step.
7. Loading, drawing and a line of the map refuse it, and the check names the file and the line.
8. A page of a town, of a building on a map or of the main menu stops with a plain word, and the check warns.
9. The example pays the sum of the starter by the percent of the starter, for a kill by one of the party.

## Code

| kind | its one builder | change |
|---|---|---|
| draw without a state | `pkg/random/service.go` Keyed | One stream name |
| call of a script in a step | `pkg/sim/livesettings.go` askRule | One function of the event, answered by the World |
| table of calls and places | `pkg/modrt/callplaces.go` callRules | One row |
| acting call | `pkg/modrt/action.go` actCall | One case |

## Proof

| test | rules |
|---|---|
| `TestChanceReadsTheGeneratorAndNeverMovesIt` | 1, 3, 4, 5 |
| `TestScriptCheckNamesCallsSettingsAndMemory` | 6, 7, 8 |
| `TestEventCallsReachTheWorld` | 1, 2 |
| `TestMapPressActsAlikeOnEveryMachine` | 6 |
| `TestTownCommandsStopAtTheFailingLine` | 8 |
| `TestLuckPaysByTheStarter` | 9 |

Release tests at the release: none.

## Open debt

- The event before harm is dealt, which will use a chance the most.
- A chance in a town.
