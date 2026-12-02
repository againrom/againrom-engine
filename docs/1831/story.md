# Prices, pack moves, sales, undone purchases, Give All and shared unit numbers as in each original

## Result

An item found on a map, worn or saved is priced by its own game's rules, so magic below zero lowers the price and the
price effect works as each original reads it. A pack drag takes the item out and inserts it where it is dropped, and
equal stacks join into the first one. The shop leaves an unpriced item and the first game's Quest Documents on the
table, trades a negatively priced item both ways, and files a purchase taken back on the shelf its game uses. Goods
of a unit number two units share reach the later unit, and the second game's Give All stops at a full receiver.

## Authority

- Owner: the ten price, pack, shop and inn questions, answered for both games; unknown parts are not invented.
- First game: SHOP-163, SHOP-158, SHOP-161, SHOP-162, SHOP-164, ITEM-191, ITEM-269, ITEM-270, ITEM-271,
  TRIG-GIVEALL-025, TAVERN-046 to TAVERN-049, MISSION-103, SHOP-BUY-009, SHOP-TRAY-026.
- Second game: R2-ENGINE-2335 to R2-ENGINE-2345, R2-ENGINE-1824.
- Owner, card `q-docs-sale` («Как рекомендуешь»): the Quest Documents (code 0x0e1c, price -1) are not
  sold. The original sells a negative price (SHOP-161); DIV-5650 states the difference. Any other negative
  price follows Rule 10.
- DIV-5643 to DIV-5650 state the differences and the Unknown parts; DIV-4191 is amended.

## Rules

1. First game: the price effect (kind 1) adds no points and no coins.
2. Second game: the first price effect's dword is the price, with no cap.
3. Both games: a negative sum of points adds its negative surcharge; only the upper cap clamps.
4. A map or saved item is priced by its game's row: cap 9,999,999 or 19,999,999, signed spell and level words.
5. A second-game map scroll costs its own row; a first-game one the sum of its spells.
6. The second game's bag keeps equipment priced below 0 or past the cap.
7. A pack move joins the first equal stack; otherwise the whole element is inserted at the drop place.
8. One unit of a larger stack with no equal stack before it stays where it is.
9. A mission release past the last item, on the purse or beside the cells names an end of the visible pack.
10. A sale skips a price of 0 alone, which stays on the table until the undo; a negative price is sold.
11. A sale the purse cannot cover, or of total 0, changes nothing.
12. First game: the undo and the drag back file an item on the shelf of its type.
13. Second game: they return it to the shelf it came off, and lots of two shelves keep two places.
14. Second game: Give All to a receiver with 1024 entries or more empties the giver and changes the receiver not.
15. First game: Give All has no bound.
16. Goods of a repeated unit number go whole to the later unit, in both games.
17. First game: the sale leaves the Quest Documents on the table, out of its totals, until the undo.
18. A merchant's item of a negative price is bought and worn with the town's item graph as without it.
19. The second game's shop moves the bag, or the units it shows of a companion's pack, by Rules 7 and 8.

## Code

| kind | its one builder | change |
|---|---|---|
| item price | `EffectsPrice` in `pkg/shopstock/price.go` | rows hold kind 1, scroll and cast rules; negative points |
| profile data | `Edition.ItemPrices`, `scriptprofile.Profile` | the price row's name; `GiveAllEntries` |
| pack move and stack join | `PlanPackDrag` in `pkg/sim/packrearrange.go` | insert; mission and both games' shops call it |
| pack release index | `packDropIndexAt` in `pkg/ui/inventory.go` | ends and purse name a place |
| shop table, undo, shelf | `shopDeal` in `pkg/game/shopdeal.go`, `shopProfile` | `sold`, `sells`; `home`, `unsold` codes || Give All transfer | the `ScriptInstantGiveAll` arm of `pkg/sim/script.go` | the profile's bound |
| map goods owner | `stockFrom` in `pkg/mapload/fromalm.go` | the last placement |

## Proof

| test | rules |
|---|---|
| `TestEffectsPriceMatchesBothGamesRows` | 1, 2, 3, 4 |
| `TestRepricedItemFollowsItsGamesPriceRow`, `TestArmourAndShieldCastPriceByEdition` | 1, 2, 3, 4, 5 |
| `TestKeptUnitLosesNothing` | 6 |
| `TestRearrangeCarriedInsertsAtTheDestination`, `TestSecondShopPackDragMovesTheShownStacks` | 7, 8, 19 |
| `TestRearrangeCarriedJoinsTheFirstEqualElement`, `TestRearrangeCarriedUnequalQuantityAndIdentity` | 7, 8 |
| `TestPackStackDragReleaseOffTheItemsNamesAPlace` | 9 |
| `TestSaleSkipsPriceZeroAndTakesANegativePrice` | 10, 11 |
| `TestQuestDocumentsStayOutOfTheSale`, `TestShop1176UnpricedDocumentsSurviveMixedAndSingleSale` | 10, 17 |
| `TestMerchantItemOfANegativePriceSellsWithAndWithoutTheGraph` | 18 |
| `TestUndoneMerchantItemsShelf`, `TestMerchantPlacesOfTwoShelvesStayApart` | 12, 13 |
| `TestGiveAllReadsTheReceiversBound` | 14, 15 |
| `TestOwnedStockOfARepeatedUnitNumberGoesToTheLaterUnit` | 16 |

Release tests at the release: `TestReleasePackStackDragGestures`, `TestReleasePackStackDragPendingSAVEAndCancellation`,
`TestReleasePackStackDragTownGestures`, `TestReleasePackStackDragTownControlsAndTrading`,
`TestReleaseDocuments1176ActualGrantsReturnShopColdSave`.

## Open debt

- Map inn delivery, gold reward and training wait for a claim on what completes a delivery (DIV-5648).
- The mission payment's refusal on a map of several participants waits for such a campaign map (DIV-5649).
- A class-14 general item (no potion, scroll or book) with linked effects is priced from its points in both games; the
  second game reads column 0 (R2-ENGINE-2335), the first game's other classes SHOP-163. Whether a map holds one is
  Unknown.
