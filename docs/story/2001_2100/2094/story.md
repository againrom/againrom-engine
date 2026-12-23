# A network map never waits for one player, and a shop has one shelf for both

## Result

On a network map nothing one player opens stops the game: not a dialogue, a menu, a settings page or the pause key.
The window lies over the running map and answers its player at once.
A shop of such a map has one set of goods for both players, and what one buys is gone from the other's open page.
If both buy the last piece, one gets it and the other keeps his gold.
A campaign mission stops under a window and a pause as before.

## Authority

- `R2-ENGINE-5011`, `R2-ENGINE-671` (High): open windows stop the steps in the campaign mode alone.
- `SESS-IDLE-019`, `DLG-STOP-012`, `MENU-390`: the same gate in the first game.
- `TEXT-094`, `R2-ENGINE-1181`: the pause key arms in the campaign mode alone.
- `SHOP-195`, `SHOP-LIFE-014`, `R2-ENGINE-471`, `R2-ENGINE-4238`: one stock for each Shop, its fill, its refill.
- `R2-ENGINE-5971`: a customer whose item is gone gets nothing, and no item moves.
- `TRIG-END-009` (High): a victory can still turn to a defeat while its notice stands.
- DIV-7231 (a message under a page), DIV-7232 (a map played alone); DIV-4218, DIV-5308 and DIV-6372 restated.

## Rules

1. When one player of a network map has a window open, the outcome notice too, or presses pause, the map runs on.
2. When a map is a campaign's, its windows, its pause and its pages stop it; a map played alone keeps window and pause.
3. When a unit enters a Shop alone and the first shelf is empty, the goods are drawn from the state of the World.
4. When a deal reaches the turn, the goods, the purse and the pack change together, or the deal falls whole.
5. When the World's goods change, each open page of that Shop shows it, its table too.
6. When a refill is due and a unit is inside, it waits until nobody is.
7. When two heroes of one player are inside, each leaves when his own page is not shown and not coming.
8. When the shelf changes while a ware is in the hand, the hand keeps that ware, or drops it when it is gone.
9. When two players meet, another program version or mod set is refused before the map, and the line names which.
10. When a map is saved, its Shops go with the World in form 169; a World without them writes no form.

## Code

| kind | its one builder | change |
|---|---|---|
| what holds a map | `mapHold` in `pkg/ui/popup.go` | new table: campaign, played alone, network |
| goods of a map's Shop | `ShopStock` in `pkg/sim/shopstore.go` | new World state; the stock of each page is gone |
| draw and page of these goods | `drawMapShop` in `pkg/game/mapshop.go` | one draw, by the row `mapShop` of `gameFiles` |
| page deal, page wear | `TradeDeal`, `WearDeal` in `pkg/sim/pagecommand.go` | carry a `ShopChange` |
| leave of a building | `settleVisits` in `pkg/game/missionshop.go` | asks for each unit |
| host's launch options | `launchOptions` in `pkg/game/mapshop.go` | also the stock multiplier |
| ware in the hand | `ShopThing` in `pkg/game/mapshop.go`, `followShopThing` in `pkg/ui/app.go` | new |
| start of a session | `newNetGame` in `pkg/game/netsession.go` | program version and mod digest |

## Proof

| test | rules |
|---|---|
| `TestNetworkMapRunsOnWhateverOnePlayerOpens` | 1 |
| `TestNetworkShopSellsItsOneUnitToOneOfTwoHeroes` | 3, 4, 5, 8, 9 |
| `TestSessionPageFollowsTheRunningWorldAndClosesForTheOutcome` | 7 |
| `TestSessionShopRefillsOnTheTimerUnlessThePageIsOpen` | 6 |
| `TestASessionMapRunsOnUnderTheShopPage` | 2 |
| `TestTheCanonicalWorldsFieldSetsArePinned` | 10 |

Release tests at the release: `TestReleaseMapPlacesSaveTheHeroAndSellToTwo`.

## Open debt

- A message raised while a hero is in a Shop or an Inn still waits for his leave (DIV-7231).
