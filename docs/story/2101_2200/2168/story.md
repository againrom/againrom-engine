# Hires of both games stand on one set of properties

## Result

A player notices nothing: hiring, prices, recovery, rest and saves of both games are as before.
Hires of the two games are now described by the same properties and end a mission by the same steps.
This is the ground for hires of a mod and for events between missions that change how many are left.

## Authority

- Owner: hires of both games stand on one set of properties, and neither game changes by it.
- Owner: hired people follow the original in everything.
- `MERC-DEATH-006`: in the first game the living become the pool, and a pool left at home grows by one.
- `R2-ENGINE-221`, `R2-ENGINE-380` (Medium): the words of a hire in the second game and who is offered where.
- `R2-SESSION-195`, DIV-4645: a hire of the second game who fell is lost.
- DIV-7453: a hire flag above 1 of a file. DIV-8047, DIV-8048: the price of a mod and the paid sum.

## Rules

1. A hire has one description, and each game is a set of its values: the first table under Code.
2. The state of a hire is read from the pools and flags of the towns, or from the bank, and is kept nowhere else.
3. The men are counted first; a body the carry home raises is fallen in the first game and alive in the second.
4. Then a hire who is lost for good is closed, and his hire ends.
5. Then a hire who marched is left with his living men and rests; one selected who did not enter does the same.
6. Then one left at home gets men back up to the full squad and has one mission of rest less.
7. After that nobody is hired. In the first game this holds for the squads of every town.
8. The first game settles when the party is carried home, after a win and after a mission left.
9. The second settles at the departure of a won mission; a mission left only closes the fallen and drops their sums.
10. A restart puts the hires back as they entered, and a city save from a mission changes no bank.
11. No World, no settling. A win whose party cannot be carried home settles too.

## Code

| property | first game | second game |
|---|---|---|
| who | types 1 and 2 by Units row, 3 to 15 by Humans row | hires 1 to 20 by server number |
| men in the full squad | the campaign's count of the type | one |
| price | the squad's price by its men and the chapter | free, or the price of a mod |
| men back a mission at home | one, up to the full squad | none |
| missions of rest after a march | none | one |
| a fallen one | leaves the pool, which recovers | is closed for good |
| level | by the chapter | by the stage |
| offered | by the lists of the chapter and the campaign | by his town and availability |
| order of the offers | the tavern's stock order | by number |
| built | when hired | at mission entry |
| counts as alive | stands on his feet | not below -10 health, and in the World |

The kinds and their builders:

| kind | its one builder | change |
|---|---|---|
| description of a hire | `pkg/game/hire.go` hireRow, hireProfile | Values in the place of the tavern branches |
| state of a hire | `pkg/game/hire.go` hireCells | A view over the towns' cells and the bank's |
| end of a mission for hires | `pkg/game/hire.go` endMission, count | In the place of three walks and two counts |
| choice of a game's hires | `pkg/game/gamefiles.go` hireProfile | The only place that names them, beside the record reader |
| guard | `internal/archtest/hire.go` CheckHire | Old names retired; flags, pools and profiles by list |

A level set by hand will be answered in `hireRow.stageOf`. The mark of a hire a mod removes for good stands in
`hireRow.stand`, before the cells, and `endMission` leaves the row of such a hire out.

The order at a won mission:

| step | first game | second game, by its bank |
|---|---|---|
| 1 | hires counted, then settled, in `carryMissionHome` | party and purse home, in `carryMissionHome` |
| 2 | party and purse home, same place | hires counted and settled, in `depart` |
| 3 | `recordWin`: win, payment, unlocks, chapter, then fame | `depart`: win, case row with new hires, stage |
| 4 | the event | `bankComplete`: paid sums dropped, companions, payment, fame, the mission offered |
| 5 | the next mission, a mod's mission, or the town's stock and companions | the event, then the next mission or the map |

The event will be called from:

- `recordWin`, after the fame, and in its arm that travels without a win;
- a last settle write of the bank's row in `winRowSets`;
- `guestOnward`, where the campaign's own party plays the next link, before that link starts;
- `guestHome`: before the town's stock for the campaign's own party; for a waiting party after its town is put back,
  whose stock stands by then. A mod's campaign mission goes on to `recordWin` and has its event only there.

The walk over the hires stands before all of these. Nothing between has to come before it: the unlocks and the case
row open hires, and what they open must not be settled by the mission just won.

## Proof

| test | rules |
|---|---|
| `TestHiresEndAMissionByOneWalk` | 1, 2, 4, 5, 6, 7, 8, 9 |
| `TestHireRecord` | 1, 2 |
| `TestFinishMissionTalliesBeforeItCulls` | 3 |
| `TestHireEndsInItsTownWhereverTheMissionEnds` | 7, 8 |
| `TestRestartOfALoadedMissionKeepsItsSquads` | 8, 10 |
| `TestSecondDeadHireIsNotOfferedAgain` | 4, 5, 6, 9 |
| `TestFinishMissionWithNoWorldLeavesTheTavernEconomyAlone` | 11 |
| `TestCheckHireNamesEveryShape` | 2, 7 |

Release tests at the release: `TestReleaseSecondDeadUnitHireSavesAndLoads`.

## Open debt

- Slice 2: a mod's table of hires.
- Slice 3: the calls `get_hires`, `set_hire`, `modify_hire` and `remove_hire`, and the event between missions.
