# Second-game unit owner, unit sack and area copy in the map editor

## Result

On a second-game map the editor now treats units and terrain areas as it does on a first-game map. Adding a unit asks
for its owner among the map's players. A unit's window lists the unit's bag and adds, changes and removes the items of
its sack, and the saved map holds the sack and the unit's link to it. A map area copies, pastes and moves with its
records, and the paste writes no height or object into the border band.

## Authority

- Owner: «Что по паритету rom2 редактора с rom1? Отряды полностью редактируемы?», then «Запускай».
- Owner: a second-game unit is still placed only as a copy of a unit already on a map; the group step stays off until
  research settles group membership; the bag shows no part for what the definition gives until research settles it.
- The map editor is Againrom's own authoring tool; no divergence row applies. Band and object values are the
  second game's plane rows (R2-ENGINE-1668, R2-ENGINE-1667).

## Rules

1. Adding a second-game unit asks its owner among the map's players, refuses a missing slot and writes the one chosen.
2. Adding a second-game unit asks for no group.
3. A second-game unit's window lists a bag row that adds an item and one row per sack item that changes or removes it.
4. The bag offers no duplicate and no recipe row on a second-game map.
5. Adding an item to a unit with no sack makes the sack, owned by the unit, and links it; the saved map holds both.
6. Area copy, paste and move are offered on a second-game map.
7. A paste writes no height or object byte into the border band and clears each object byte the plane refuses.
8. Moving an area on a second-game map moves its records and leaves its objects where they stand.
9. Every first-game paste, bag and add step is as before.

## Code

| kind | its one builder | change |
|---|---|---|
| add steps | `NewRecordStep` in `pkg/game/mapinspectionadd.go` | owner step in the second game's `newSteps` |
| unit window bag | `inventoryFields`, `setCarried` in `pkg/game/mapinspectioninventory.go` | read the row's `bag`, `bagStock` |
| unit sack link | `UnitStock`, `AddUnitStock` in `pkg/mapedit/loot.go` | read the unit row's id and link offsets |
| area paste | `PastePatch` in `pkg/mapedit/patch.go` | read `PlaneRule` and `Band` per plane |
| area move | `MoveArea` in `pkg/game/mapinspectionterrain.go` | no object carry under a value-limited plane |
| per-game table | `editRows` in `pkg/game/mapeditrow.go` | second row: `bag`, owner step, area seam |

## Proof

| test | rules |
|---|---|
| `TestSecondUnitAddAsksTheOwnerAndWritesIt` | 1, 2 |
| `TestSecondUnitWindowEditsTheSackAndTheSavedMapHoldsIt` | 3, 4, 5 |
| `TestSecondUnitOpensTheUnitWindowInBothModes` | 3 |
| `TestSecondAreaCopyPastesBesideTheEdgeRing` | 6, 7, 8 |
| `TestSecondMapPasteKeepsTheEdgeRingAndClearsObjects` | 7 |
| `TestSecondMapPasteInTheEdgeRingWritesNoHeightOrObject` | 7 |
| `TestPastePatchReproducesTerrainHeightsAndObjects` | 9 |
| `TestEditorUnitBagListsGoldThenLootThenItems` | 9 |

Release tests at the release: none.

## Open debt

- A sack item's recipe link and the unit's gold row wait for second-game research; the tile plane has no band row.
