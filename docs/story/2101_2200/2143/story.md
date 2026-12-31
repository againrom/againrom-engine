# A mod pays and changes units inside an event and by a press on the map

## Result

A mod can pay, heal, teach and give an item at the moment something happens on the map.
The orc hunt pays 500 gold at the fifth kill, and the start and the win of a mission can pay the party.
A script that asks too much stops, and the fight goes on.
A button of a mod page over the map now does the same as in a town, and its answer comes a moment later.
The check of a mod names each call that has no meaning in an event.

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
14. The start of a mission is told once for each human player with a living hero on the map, at its first step.
15. A player who enters a running network game is told the start once, at the first step after his seat.
16. The win is told once for each such player, in the step the map script reports it. Continue and a loss are silent.
17. A loaded save repeats neither. What the win gave goes to the town with the party.
18. The check and the game refuse a window call in an event, and an award passed on outside it, by the same words.
19. A press on a map page that acts is one order, run at a step on every machine. One that only shows acts at once.
20. It changes only the units and the gold of the player who pressed. A shared setting stays with the host.
21. A foreign or fallen hero, an unknown page or function, a broken text, a player who left: nothing changes.
22. The answer is shown to the player who pressed, and his button waits for it. It stands in no World.
23. A shown name stops such a press, and a text is tested in every language, so two languages go on alike.
24. A save keeps a waiting press and a load runs it once. One without its page is dropped, and the load window says so.
25. Enchanting stays refused on a map, and so do the commands of a page inside a shop on a map.
26. A press asks for cells, players and relations as its window does. It puts no unit on a map and changes no relation.

## Code

| kind | its one builder | change |
|---|---|---|
| contract | `pkg/rules/event.go` Act | One contract for the town and the World |
| the holder of the World | `pkg/sim/eventact.go` eventAct | Find the purse and the unit and test the bounds, for an event and a press |
| the event | `pkg/sim/livesettings.go` askRule | Hand the holder to each event and press of a step |
| start and win | `pkg/sim/missionevents.go` tellParties | Tell each player's party once |
| the door | `pkg/modrt/action.go` acting | Admit events, count commands, turn a press on a map into an order |
| level, room, stack | `pkg/sim` setTrainedLevel, statRoom, giveCarried | One writer for a command, a reward, a potion and the console |
| an order of a page | `pkg/rules/press.go` PressOrder, `pkg/sim/modpress.go` applyPress | One text, one strict reader, one test of player and hero |
| the answer on a page | `pkg/ui/modpages.go` showAnswer | One tail for a press at the window and at a step |

## Proof

| test | rules |
|---|---|
| `TestEventActInEveryEventAtBothBounds` | 1, 3, 4, 5, 6, 7, 8, 12 |
| `TestEventCallsReachTheWorld` | 1, 2, 4, 5, 6, 7, 9, 10, 12, 13 |
| `TestOrcHuntCampaign` | 1, 5, 12 |
| `TestMissionFactsReachEachPlayerOnce` | 4, 14, 15, 16 |
| `TestMissionStartAndWinPayOnce` | 14, 15, 16, 17 |
| `TestWeaponChoiceForAnOrderedFlyer` | 11 |
| `TestCastRuleRejectsUnlistedChange` | 11 |
| `TestTrainingAdmissionLimitsAndPrecedence` | 2, 10, 18 |
| `TestTownCommandsStopAtTheFailingLine` | 2 |
| `TestMapPressActsAlikeOnEveryMachine` | 19, 20, 21, 23, 25, 26 |
| `TestMapPressWaitsThroughSaveAndAnswers` | 19, 22, 24 |
| `TestTownRoomCalls` | 19, 23 |

Release tests at the release: none.

## Open debt

- A page in a shop or an inn on a map cannot act: played alone, the map stands still there and gives no step.
