# A deal in the town shop goes the same way in every town

## Result

Buying, selling, taking back and wearing things in the town shop now follow one set of rules in both games.
A town you reached in a new campaign and a town loaded from a save of the original no longer differ.
A thing returned to a shelf joins the pile of the same thing, and the hero's load is right after a sale.
Clicks and drags work as before, and an old save opens the same.
Taking a worn thing off the hero into the bag now drops the original record kept for him, as wearing and the table did.

## Authority

- Owner, card `q-arch-3987244a`: one deal path; a loaded state and an engine's own state are one kind of state.
- `SHOP-161`, `SHOP-162` (High / Medium): what a sale skips; the shelf and the join of a returned item.
- `SAV-CITYMOVE-512`, `SAV-CITYSALE-513`, first game: which move refreshes the load.
- `INV-016`, `SHOP-264`: the pack drag.
- A companion who sells in the second game: the common shop rule of both games; no second-game claim is cited.
- DIV-1473, DIV-4584: equally enchanted items stack. DIV-322: one shelf cell per item.
- DIV-118: a move to the table closes the spell book before the table is tried, a full table included.

## Rules

1. When a gesture buys, sells, undoes, wears or moves an item, one deal does it over the goods holder of the page.
2. When a town of the first game makes its first deal, it holds its own objects from then on, as its SAVE writes them.
3. When a gesture is refused, pack, shelf, table, doll and purse stay as they were.
4. When an item goes back to a shelf or is sold, it joins the cell of the same item, whatever its price.
5. When a mod's treasure is sold, it goes on no shelf, in every town.
6. When a worn item without a price goes to the table, it takes the price the same item has in the pack.
7. When a sale ends, the load of each seller is counted anew; putting an item on the table leaves the load.
8. When an equal item is put on the table, it joins its owner's place there, whatever saved object it was.
9. When the pack is reordered in the shop opened on a map, the shown pack changes at once.
10. When a town is saved, the table goes into the packs (DIV-1443); an untouched shop moves no byte of the file.

## Code

| kind | its one builder | change |
|---|---|---|
| shop deal | `pkg/game/shoptrade.go` | new: every gesture written once, on the deal core's decision |
| goods holder | `pkg/game/shopgoods.go` dealGoods | new: one interface, named in the page's binding row |
| town objects | `pkg/game/cityshopmutation.go` cityGoods | the first game's holder; its own copies of the deal are gone |
| pack of units | `pkg/game/shopgoods.go` unitGoods | the second game's bag and the pack on a map |
| pack add | `pkg/sim/packindex.go` Enter | the one place rule of `AddToPack` and `cityShopPutPack` |
| shelf return | `pkg/game/shopstockprofile.go` shopReturnStack | the one join of a returned item |

## Proof

| test | rules |
|---|---|
| `TestShopDealLoadsBackTheSameInEveryTown` | 1, 2, 10 |
| `TestCityShopShelfMergeFailurePreservesPurseValuesAndFloor` | 3 |
| `TestReturnedItemLandsInOrder`, `TestShopShelfReturnJoinsEqualItemsOfAnyObject` | 4 |
| `TestShopSaleJoinsEqualItemsOnShelf` | 4, 8 |
| `TestATreasureIsSoldForHalfAndNeverWornOrShelved` | 5 |
| `TestShopFigureFullTableAndPackDragGoOneWay` | 6, 9 |
| `TestCitySaleCurrentLoadRefreshAndTrainingContinueAcrossSAV` | 7 |
| `TestShopStateRecord`, `TestShopBindingRecord` | 1, 10 |

Release tests at the release: `TestReleaseSecondTownShopDealAndSave`, `TestReleasePackStackDragTownControlsAndTrading`,
`TestReleaseShopBookPurchaseReadAndMissionCarry`.

## Open debt

- Two holders stay. The town's objects do not hold the second game's hero bag or the pack of a shop on a map.
  They do hold a second-game companion's pack.
- A pack reordered in the shop on a map keeps its new order only while the page is open; the map takes trades alone.
