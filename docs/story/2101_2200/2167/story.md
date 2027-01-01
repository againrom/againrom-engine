# Things on the ground of a second-game mission are told by their value alone

## Result

In a mission of the second game equal things on the ground now join as in the original, whoever laid them there.
A mission played on and the same mission after SAVE and LOAD hold the same sacks: the same things in the same order.
The value of a sack and its picture on the map are the same too.
A mission file of an older build opens also when a byte is spoiled in the actions inside its second copy.

## Authority

- R2-ENGINE-402: a stackable thing joins the first equal entry, any other enters at the insert index.
- R2-ENGINE-1828: a bag poured on a sack goes in one unit at a time by the same add.
- R2-ENGINE-7490: the value of a sack is its gold and the price of each entry once.
- DIV-7969, which kept the difference after a LOAD, is deleted.

## Rules

1. In the second game a thing laid or poured on the ground gives up its engine number; the sack has none.
2. A sack with a number, from a file read by the copy, gives it up when it takes a thing or gold.
3. The gold, order, insert index, runtime id and cell of such a sack stay.
4. Equal stackable things in a sack join whether or not one had a number; the others enter as in the original.
5. The value of a sack counts each entry once, after a LOAD as before it.
6. The things of units keep their numbers in a played mission, and a thing taken from the ground gets one.
7. A taken thing keeps the form it lay in: the item table gives the weight and the operands it does not state.
8. LOAD opens a file with the row `Spare` by its records where the actions leaf of the copy does not read.
9. LOAD does the same where the records of the copy do not make a whole document.
10. A copy of a newer build is not a damaged one: LOAD refuses it as before.
11. The first game plays, saves and loads as before.

## Code

| kind | its one builder | change |
|---|---|---|
| Entry of a sack | `pkg/sim/sackindex.go` addToSack | Takes units without a number in the second game. |
| Number given up | `pkg/sim/sackindex.go` unnumbered, unnumberSack | New; the registry disposes of the thing. |
| Drop and pour | `pkg/sim/savedobjectground.go` putGroundObjectAt, dropSavedPackAt | The second game goes by the numberless way. |
| Thing taken by a unit | `pkg/sim/savedobjectconstructor.go` constructSavedAcquisition | The form it lay in stays in the second game. |
| Value of a sack | `pkg/sim/sack.go` sackRecordSum | By entries in the second game. |
| Source of a spared mission | `pkg/formats/sav/supplement_leaf.go` LoadRecords | Asks the game whether the copy reads. |

## Proof

| test | rules |
|---|---|
| `TestSecondMissionFileKeepsTheKindOfItsUnits` | 1, 4, 5, 6, 7, 8, 9, 10 |
| `TestAThingPutDownJoinsItsLikeInTheSack` | 2, 3 |
| `TestSharedItemSackDrainAndGroundMerge` | 11 |

Release tests at the release: none.

## Open debt

- A spoiled byte in the name of a member of the copy still reads as a newer build, and LOAD refuses.
