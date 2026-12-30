# A mod pays and changes units inside an event

## Result

A mod can pay, heal, teach and give an item at the moment something happens on the map.
The orc hunt pays 500 gold at the fifth kill and no longer sends the player to a town button.
A script that asks too much stops, and the fight goes on.

## Authority

- Owner: The town commands work in every event of a mission, with the same words, bounds and answers.
- Owner: A command acts whole or not at all and at once. What was done above a refusal stays.
- Owner: A refusal in an event is silent for the player, and the rule trace names its reason.

## Rules

1. Nine commands work in every event of a mission, in both games, alone and in a network game.
2. One function may give 64 commands. Experience counts among them and no longer has a limit of its own.
3. A command changes any living unit on the map that the event holds. A fallen or absent one is refused.
4. A payment takes the gold of the person who plays the first unit of the event, else the second, else it is refused.
5. A gold change goes to the player who owns the named unit.
6. Health stays at least one, so no command kills. No command starts another event.
7. Only a person has statistics and skills, a hired one too. A creature has its health, mana and pack.
8. A statistic changes by the whole amount or not at all, within the room a potion still has.
9. The event keeps the picture of its start. A command returns the new value.
10. A refusal changes nothing, stops the function and leaves a question to the game.
11. The answer to a question is tested against what the commands left.
12. Two machines and a loaded save go on alike.
13. Enchanting a worn item is refused in an event, by one plain word on every machine.

## Code

| kind | its one builder | change |
|---|---|---|
| contract | `pkg/rules/event.go` Act | One contract for the town and the World |
| the holder of the World | `pkg/sim/eventact.go` eventAct | Find the purse and the unit and test the bounds |
| the event | `pkg/sim/livesettings.go` askRule | Hand the holder to each event of a step |
| the door | `pkg/modrt/action.go` acting | Admit events and count each command |
| trained level | `pkg/sim/skill.go` setTrainedLevel | One writer for a level by a command and by a reward |
| room of a statistic | `pkg/sim/usepotion.go` statRoom | One bound for a potion and a command |
| a new stack in a pack | `pkg/sim/cheats.go` giveCarried | One writer for the console and a command |
| a changed World inside a step | `pkg/sim/sourcemutation.go` publishHeld | Keep the arrays a running step holds |

## Proof

| test | rules |
|---|---|
| `TestEventActInEveryEventAtBothBounds` | 1, 3, 4, 5, 6, 7, 8, 12 |
| `TestEventCallsReachTheWorld` | 1, 2, 4, 5, 6, 7, 9, 10, 12, 13 |
| `TestOrcHuntCampaign` | 1, 5, 12 |
| `TestWeaponChoiceForAnOrderedFlyer` | 11 |
| `TestCastRuleRejectsUnlistedChange` | 11 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 2, 10 |
| `TestTownCommandsStopAtTheFailingLine` | 2 |

Release tests at the release: none.

## Open debt

- The commands on a page of a map wait for a mission order.
- Events at the start and at the win of a mission are not there yet.
- A displayed limit of a statistic counts what the hero gained earlier in the mission, so it can stand above the room.
