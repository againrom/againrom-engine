# A script of a mod can act by chance and change harm before it is dealt

## Result

A mod can do something now and then: one call takes a percent and answers yes or no.
A mod can also change the harm of a blow, a spell or poison before the health goes: another number, nothing, or a miss.
So a mod can add dodging, critical hits and shields, in both games, over the network and through a save.
A mod that only listens changes nothing in a fight.
The example Luck pays gold for some kills, and the example Ward shields a hero until it is spent and fills with time.

## Authority

- Owner: a script may change harm before it is dealt by one question event, with a number, a miss or nothing.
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
9. Luck pays the sum of the starter by the percent of the starter, for a kill by one of the party.
10. The harm of a blow, a spell and poison is asked once, after armour and resistance and before the health goes.
11. A miss, harm at 0, a building, a decayed body, a script's own change and a forecast are not asked.
12. The game's draws come before the question. No listener, or one that answers nothing, moves no draw and no hash.
13. A number is the harm, held to 0 and 2147483647. Another answer is reported and the harm stands.
14. 0 for a blow is a blow the armour stopped. A miss is the game's miss in all that follows.
15. For a spell and poison a miss is 0: the spell reached its target, takes nothing and pays nothing.
16. Experience, the weapon's spell and what Drain Life gives follow the harm answered.
17. After 0 or a miss no loss is told. After a number the health truly lost is told.
18. All mods are asked in load order, each with the harm the last one left. 0 or a miss ends it.
19. Inside, only asking calls, chance, memory and rising text work. The check names the line of any other.
20. One step asks 4096 times. Past that the game's own harm stands and it is reported once.
21. The ward takes harm to its size, passes the rest on and fills with time. A new mission begins with a full one.

## Code

| kind | its one builder | change |
|---|---|---|
| draw without a state | `pkg/random/service.go` Keyed | One stream name |
| call of a script in a step | `pkg/sim/livesettings.go` askRule | One function of the event |
| table of calls and places | `pkg/modrt/callplaces.go` callRules | One row, one place |
| acting call | `pkg/modrt/action.go` actCall | One case |
| harm about to be dealt | `pkg/sim/stepfacts.go` dealt | New. Each kind of loss calls it once |
| miss of a blow | `pkg/sim/combat.go` missBlow | One end for the game's miss and a script's |
| table of events | `pkg/modrt/events.go` events | One row that runs in every mod |
| fields made when read | `pkg/modrt/events.go` lateEvent | The record of the cast event serves two events |

## Proof

| test | rules |
|---|---|
| `TestChanceReadsTheGeneratorAndNeverMovesIt` | 1, 3, 4, 5 |
| `TestScriptCheckNamesCallsSettingsAndMemory` | 6, 7, 8, 13, 18, 19 |
| `TestEventCallsReachTheWorld` | 1, 2 |
| `TestMapPressActsAlikeOnEveryMachine` | 6 |
| `TestTownCommandsStopAtTheFailingLine` | 8 |
| `TestLuckPaysByTheStarter` | 9 |
| `TestHarmIsAskedBeforeItIsDealt` | 10, 11, 12, 13, 14, 15, 16, 17, 20 |
| `TestWardTakesHarmAlikeThroughSaveAndLoad` | 4, 18, 19, 21 |

Release tests at the release: none.

## Open debt

- A chance in a town.
