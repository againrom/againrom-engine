# Things keep their place in packs, sacks and the shop on the map

## Result

What a player moves, puts on or takes off in a shop on the map now stands in the pack where he left it, also after
he goes back to the map. Things that fall on a sack already lying there go to the place the original gives them,
and a save keeps that place. A thing worth nothing stays in the pack when it is dropped on the shop's table. In the
second game two scrolls of one spell lie in one stack even when their prices differ, the spell books of the
original's own saves and maps can be read, and a book picked up or won is named with its spell.

## Authority

- `SHOP-228`, `R2-ENGINE-405`, `UNIT-346`: the insert index each act on the shop's doll and table leaves.
- `ITEM-256`, `UNIT-362`, `R2-ENGINE-5075`: a new sack takes the pack's index, a sack already there keeps its own.
- `SHOP-212`, `R2-ENGINE-5165`: a stack of price 0 released on the table goes back to its source.
- `R2-ENGINE-402`, `R2-ENGINE-5020`, `ITEM-STACK-003`: the types that stack in each game.
- `R2-ENGINE-5199`: a shop book is its school's row, type 5, with the spell as its effect.
- `DIV-6916`, `DIV-6917`, `DIV-6956`, `DIV-7042`, `DIV-3043`: closed here.

## Rules

1. After each act on the page of a shop on the map, the pack in the mission has the page's order and insert index.
2. An element the page does not show, or that lies on its table, keeps its place in the pack.
3. Moving a thing within the strip of that page moves it in the mission; in a network game the next deal counts on it.
4. A new sack of a death takes the pack's insert index; a computer player's unit with a fresh index leaves 0.
5. Things that come to a sack already there enter one by one at the sack's index, which stays.
6. SAVE writes a sack's index in its record, counted over the items the record lists, and LOAD reads it.
7. An item of price 0 does not go on the shop's table; it stays where it was.
8. In the second game two scrolls of one code are one stack at any price; in the first they are two.
9. A second-game shop book has the row of its spell's school and type 5; a book of an older save is still read.
10. The second game's pickup, grant and reward lines name a book with its spell.

## Code

| kind | its one builder | change |
|---|---|---|
| map Shop deal | `pkg/game/missionshop.go` commitMissionDeal | carries the page's layout |
| pack order of a deal | `pkg/sim/packlayout.go` layPack | new; used by the trade and the wear command |
| ground sack | `pkg/sim/sack.go` pourSack | holds an insert index; adds through `addToSack` |
| item join | `pkg/sim/itemunit.go` SameUnit | the scroll rule as data, asked with the World's game |
| item laid on the table | `pkg/game/shoptrade.go` stageOwn | refuses price 0 |
| second-game bag unit | `pkg/secondshop/bag.go` Instance, FromInstance | the book in its school's row |
| book form | `pkg/sim/bookform.go` bookForms | the second game's kind and effect |
| item name on a line | `pkg/game/world.go` itemLineName | new: the name, and a second-game book's spell |

## Proof

| test | rules |
|---|---|
| `TestMapShopPageKeepsPackPlacesInTheWorld` | 1, 2, 3, 7 |
| `TestPlacesHoldInSacksPagesAndStacks` | 1, 2, 4, 5, 6, 8 |
| `TestSessionShopEquipsTheVisitingHero`, `TestMapShopTradesForTheUnitThePageShows` | 1 |
| `TestUnitTakesTheBagForm`, `TestKeptUnitLosesNothing`, `TestBagUnitsRoundTrip` | 9 |
| `TestSecondGameMissionBookRefusals`, `TestSecondGameMageLearnsABookInTheShop` | 9 |
| `TestSecondShopCellCaptionNamesTheSpell`, `TestShopBindingRecord` | 9 |
| `TestSecondGamePickupAndGrantLinesNameTheItem` | 10 |

Release tests at the release: `TestReleaseMilestone2Sacks1151`, `TestReleaseSecondShopBookIcons`.

## Open debt

- `DIV-7094`: the insert index of a map-made unit's pack before its death is not known.
