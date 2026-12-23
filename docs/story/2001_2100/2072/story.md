# A save of the original loads, and a town save remembers the mission

## Result

More saves of the original first game load. A thing worn in a place that is not its own, or a shield beside a
two-handed weapon, no longer stops the load, and buildings selected in the save stay selected beside the units.
A save made in town after a mission now holds what the mission left of each of your people: his place, his order,
his diary and the bytes nobody has explained. It also holds the place of the last map view.
After a side mission won with another mission waiting, the party walks to the main place and the side map opens again.

## Authority

- `SAV-1353`, `SAV-1393`, `SAV-1785`: what a kept actor carries from a mission into the town file.
- `SAV-1952`: a town save reads the last mission's view; the shop and the inn close the spell book.
- `MISSION-169`, `SAV-1360`: the load selects every listed object the map holds.
- `MISSION-180`, `MISSION-186`: where the road ends and which map opens.
- `SAV-CARRY-050`: the load reads the worn references as they are.

## Rules

1. The town save writes the cell and sub-cell at which the member ended the mission.
2. It writes his Order with its word lists, and his Diary if he has one; the next mission replaces the Order.
3. Bytes no rule sets stay with him whatever his health, effects or load.
4. A town load followed by a town save gives the same record.
5. It writes the last mission's view words and the options, as changed in the town; shop and inn close the book.
6. A load selects every structure the save lists, beside units too; a new choice of the player drops them.
7. A structure named twice, or an id two structures carry, does not stop the load; the next save names it once.
8. A waiting mission below the main one keeps a won side mission selected, and its map opens again.
9. A mission load puts a worn piece in the slot its reference names; the town load goes by the item's code.

## Code

| kind | its one builder | change |
|---|---|---|
| member's bytes between missions | `pkg/mapload/kept.go` KeptActor | cell, Diary and unnamed bytes beside Order and Mover |
| town record of a member | `pkg/game/townkept.go` | fills the carrier and writes it |
| town view words | `pkg/game/nativecityapplication.go` | the town keeps the last mission's |
| saved selection | `pkg/game/savapplication.go` applicationSelection | structures no longer refused |
| viewer state of a save | `pkg/ui/saveapplication.go` | the loaded structures |
| mission-end travel | `pkg/game/campaignrecords.go` missionEndTravel | the side mission stays selected |
| worn pieces at load | `pkg/game/originalholdings.go` | the reference names the slot |

## Proof

| test | rules |
|---|---|
| `TestReleaseTownSAVKeepsWhatTheMissionLeftOfAMember` | 1, 2, 3, 4, 5 |
| `TestALoadedSelectionKeepsItsStructuresUntilANewChoice` | 6 |
| `TestApplicationSelectionNamesAStructureNoActorCarries` | 7 |
| `TestApplicationSelectionDropsAnIdNothingCarries` | 7 |
| `TestALoadedAutoGetMissionAtOrBelowTheMainTravelsToTheMain` | 8 |
| `TestSavEquipmentReadersRecordHeldAndWornRoutes` | 9 |

Release tests at the release: `TestReleaseTownSAVKeepsWhatTheMissionLeftOfAMember`.

## Open debt

- `DIV-2500`, `DIV-6690`: the second game keeps nothing of a member from a mission; its rule is not read.
- `DIV-2500`: the kept order of a member in a strike or a cast holds a walk's step only.
- No test covers the Diary entries a member brings into the next mission.
- The kept runtime id of a member set aside at the return check has no test of its own.
- `DIV-748`: a worn stack, a wrong class and a filled weapon or shield place in the armour list still stop the load.
- `DIV-3799`: what follows the main mission itself is known at Medium only.
- `DIV-2109`: a structure clicked in a mission begun from its map is not in the first save.
