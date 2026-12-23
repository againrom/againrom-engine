# A thing that enters a pack goes where the original puts it

## Result

A pack remembers a place, set by the last item put on from it or by the last pick-up from the
ground. Whatever enters the pack next goes to that place, and later things go before earlier ones. Before, most things
went to the end of the pack. An item taken off goes to the first pack cell the player sees. A fallen unit's sack now
lists its things in the original's order, and a shop purchase stands before the earlier one. The place is saved and
loaded with the game.

## Authority

- `ITEM-CONT-004`, `ITEM-256`: the pack's index, its value 10000 in a new pack, and the one add that reads it.
- `UNIT-362`: an equip and a pick-up store it; the order of a dead unit's items (Medium in play).
- `ITEM-246`, `ITEM-248`, `ITEM-342`, `R2-ENGINE-2977`: a map pick-up stores the first cell the pack strip shows.
- `UNIT-346`, `UNIT-386`: an item taken off goes to that first cell (Medium in play).
- `SHOP-228`, `SAV-CITYMOVE-512`, `SHOP-161`: wear off the shop's table, a take from the pack, a return to it.
- `TRIG-ITEMGRANT-147`, `TRIG-GIVEALL-025`, `MAGIC-853`: a script gift, a hand-over and a returned scroll are adds.
- `R2-ENGINE-402`, `R2-ENGINE-404`, `R2-ENGINE-405`, `R2-ENGINE-5075`: the second game, whose new pack holds 0x7fff.
- `R2-ENGINE-5524`: four purchases in a run, each before the earlier one (Medium that the index makes it).
- `DIV-5230` and `DIV-338` close; `DIV-3043` narrows; `DIV-6916` and `DIV-6917` open.

## Rules

1. An equip or a use stores the place its item came from, in the pack or on a town shop's table.
2. A map pick-up stores the first cell the strip shows, in both games.
3. Every other act keeps the index: a gift, a purchase, a return, a take, a take-off, a pick-up by key or command.
4. A thing joins the first equal stack, else enters at the index, or last when the index is past the end.
5. An item taken off the body enters at the first cell the strip shows.
6. An equip that empties the other hand puts that hand's item in first, then the displaced one before it.
7. A death adds the shield, the weapon, the worn cells 3 to 12 and the rolled item in turn at the index.
8. A new pack, a dead unit's and one a script empties append until an act stores an index.
9. A purchase and an item returned from the table enter the shown pack at its index, in both games.
10. The second game's bag gives its index to the hero's pack at a mission and takes it back in a town.
11. SAVE writes the index in the pack's own field and LOAD keeps it; an older save of this engine without one appends.
12. The index is hashed state. A bound saved container of a new pack now holds 10000, not 0, so its World's hash moves.
13. The pack strip keeps its scroll when a thing enters before it, as today.

## Code

| kind | its one builder | change |
|---|---|---|
| insert index | `pkg/sim/packindex.go` PackIndex | new state of every pack, its store, its hashed form |
| add to a pack | `pkg/sim/actorload.go` addCarried | every actor's add reads the index |
| death sack | `pkg/sim/step.go` dropTerminalLoot | worn items go through the add |
| add to a town pack | `pkg/mapload/packindex.go` AddToPack | purchase, return, undo, reward and wear use it |
| shop acts | `pkg/game/shoproom.go`, `pkg/game/cityshopmutation.go` | store and read the member's index |
| bag at a crossing | `pkg/game/partyitemhome.go` | the index crosses with the bag |
| pack record of a SAV | `pkg/game/savcurrentitems.go`, `pkg/game/nativecityitems.go` | the current index |
| second game's pack record | `pkg/game/savform.go` secondBagIndex | the current index, 0x7fff for a new pack |

## Proof

| test | rules |
|---|---|
| `TestEveryAddEntersThePackAtItsInsertIndex` | 1, 3, 4, 5, 6, 7, 8, 12 |
| `TestSecondShopPurchaseEntersTheBagAtItsInsertIndex` | 1, 3, 9, 10, 11 |
| `TestAMapPickupStoresThePackIndexBeforeTheWalk`, `TestAMapPickupCarriesItsSlotWithoutALoad` | 2, 11 |
| `TestShopIdentifiedPackMovesSelectedCountAndReequips` | 1, 9 |
| `TestCityShopShieldTakesAWeaponOffAndBothNodesSurviveSAV` | 5, 6, 11 |
| `TestSecondShopDollWearsFromTheBagAndTakesOffIntoIt` | 5 |
| `TestTownDocumentWritesHumanHireConstructorValues` | 8, 11 |
| `TestCampaignNewGameWorldIsUnchanged` | 12 |
| `TestSavedObjects1115WholeTransferKeepsCompleteIdentity` | 3 |
| `TestPackScrollBaseSurvivesASubjectSwitch` | 13 |

Release tests at the release: `TestReleaseSecondShopDollWearsAndTakesOff`, `TestReleaseSecondBagComesHomeToTheBag`,
`TestReleaseSecondOriginalTownLoadRoundTrip`, `TestReleaseNativeCityKnownHumanHireFields`.

## Open debt

- `DIV-6916`: a mission shop's take-off and a wear off its table leave another place than the original.
- `DIV-6917`: a sack already on the ground takes new things at its end, not at its own index.
