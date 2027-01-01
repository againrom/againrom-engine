# A mod changes the hires of both games

## Result

A mod can change the people and squads for hire that both games have: the price, the level, the number of men,
the town, and whether they are offered. A script can give the next hired men a level.
Saves keep the true men, levels and sums, with the mod on, off and on again.
A mod can also bring hires of its own to either game: a person or a creature, with gear, price, squad and rest.
Without such a mod hiring, prices, recovery, rest and saves of both games are as before.

## Authority

- Owner: a mod has its table of hires; hires of both games stand on one set of properties.
- Owner: hired people follow the original in everything, so without a mod nothing changes.
- `MERC-DEATH-006`: in the first game the living become the pool, and a pool left at home grows by one.
- `R2-ENGINE-221`, `R2-ENGINE-380` (Medium): the words of a hire in the second game and who is offered where.
- `R2-SESSION-195`, DIV-4645: a hire of the second game who fell is lost. DIV-7453: a hire flag above 1 of a file.
- DIV-8047, DIV-8048, DIV-8052, DIV-8053: the table of a mod, its sums and its facts in the save.
- DIV-8054, DIV-8055: a mod's own hires and their saves.

## Rules

1. A hire has one description, and each game is a set of its values; a mod's rows stand over them.
2. The state of a hire is the game's pools and flags, or its bank; beside them stands only what they cannot hold.
3. The men are counted first; a body the carry home raises is fallen in the first game and alive in the second.
4. Then a hire who is lost for good is closed; one who marched keeps his living men and rests.
5. Then one left at home gets men back up to the full squad and has one mission of rest less.
6. After that nobody is hired. In the first game this holds for the squads of every town.
7. The first game settles at every carry home, the second at a won departure; a mission left closes only the fallen.
8. A restart puts the hires back as they entered. Without a World nothing settles.
9. Each value of a hire comes from the row with the highest `from` not above the chapter or stage that states it.
10. A removed or closed hire comes first, then the script's word, then the row, then the game.
11. A level changes no price and no man already hired; a step ends at the first and at the last level there is.
12. A dismissal gives back the sum paid, also after the row, the level or the chapter changed.
13. The pool in a save never passes the game's number of men, and the city's cost is the game's own sum.
14. A value the game has no room for is refused at its line; a row nobody can see is warned of.
15. Numbers 101 to 200 are a mod's own hires; no array or bank word of a game holds one.
16. A hired squad is the men hired, whatever the rows say since; dismissed, a whole one follows the rows again.
17. Who an own hire is stands in his first row alone; his entry in the save is his whole state.
18. An own squad loses the men who fell and no others, and one whose row is gone waits as he is.
19. A file is a SAVX while an own man is in the party or on the mission; without one his entry alone makes none.
20. With too few seats an own hire nobody hired stays away, the highest number first, and nobody of the game.
21. His seat shows the figure of his row; Talk, and in the second game the answers to Hire, open the mod's dialogues.
22. The Hires list of the editor edits the mod's rows alone; a row of a game's hire shows no key of an own one.

## Code

| property | first game | second game |
|---|---|---|
| who | types 1 and 2 by Units row, 3 to 15 by Humans row | hires 1 to 20 by server number |
| men in the full squad | the campaign's count, or a mod's 1 to 12 | one |
| price | by men and chapter, or a mod's | free, or a mod's |
| men back a mission at home | one, up to the full squad | none |
| missions of rest after a march | none | one |
| a fallen one | leaves the pool, which recovers | is closed for good |
| level | 1 to 4 by chapter, or a mod's | 1 to 9 by stage, or a mod's |
| offered | by the lists of chapter and campaign | by his town and availability |
| built | when hired | at mission entry |

| kind | its one builder | change |
|---|---|---|
| description of a hire | `pkg/game/hire.go` hireRow, hireProfile | `over` lays the rows of the mods on it |
| values of a row | `pkg/town/hireterms.go` HireTerms | New |
| state of a hire | `pkg/game/hire.go` hireCells | `squadIn` and `keepSquad` count a larger squad |
| price | `pkg/game/hire.go` cost, refund, shown | In the place of two prices |
| facts in the save | `pkg/game/modhires.go` hireFacts | New, `hire_cells` of the mod mark |
| check of the rows | `pkg/game/modhires.go` layerHires | Both games |
| body of an own hire | `pkg/game/hirebody.go` hireBody, bindOwnHires | New |
| state of an own hire | `pkg/game/hire.go` ownCells | New |
| rows in the map editor | `pkg/game/mapeditorhires.go` hireRecords | New |
| end of a mission | `pkg/game/hire.go` endMission, count | Unchanged |

## Proof

| test | rules |
|---|---|
| `TestTheRowsOfASquadHoldAtTheHireTheMarchAndTheLoad` | 1, 2, 5, 8, 9, 10, 11, 12, 13, 16 |
| `TestSecondGameModEditsAnInnTalk` | 9, 14, 15, 21 |
| `TestScriptChangesTheHiresBetweenMissions` | 10, 11 |
| `TestPaidHireSumsSurviveSaveAndLoad` | 2, 12 |
| `TestAModsOwnHireLivesInHisEntry` | 15, 17, 18, 19, 20, 21 |
| `TestTheHiresListEditsTheRowsOfAHire` | 15, 17, 22 |
| `TestHiresEndAMissionByOneWalk` | 1, 4, 5, 6, 7 |
| `TestHireRecord` | 1, 2 |
| `TestFinishMissionTalliesBeforeItCulls` | 3 |
| `TestHireEndsInItsTownWhereverTheMissionEnds` | 6, 7 |
| `TestRestartOfALoadedMissionKeepsItsSquads` | 7, 8 |
| `TestFinishMissionWithNoWorldLeavesTheTavernEconomyAlone` | 8 |

Release tests at the release: `TestReleaseHireRowsOfAModHoldThroughTheTavernAndTheMission`,
`TestReleaseSecondDeadUnitHireSavesAndLoads`,
`TestReleaseAModsOwnHiresMarchFallAndComeHome` (rules 15, 17, 18, 19, 21).

## Open debt

none
