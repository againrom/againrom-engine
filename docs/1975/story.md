# Buy and sell in one town visit survives the town save

## Result

A player in a loaded town can buy a new item from the merchant, sell a different carried item, save the town
from the menu, load it in a fresh process and sell again. Purse, pack order and counts are exactly what the
last action left, no sale history is replayed, and the later sale pays the item's current price. Clearing
the table before the save changes nothing else.

## Authority

- DIV-698: after original carried-item sales, purchases, cancelled trades and
  equipment changes were listed as unsupported forms that need AGS.
- SAV-CITYSALE-513: a sale refreshes the actor's load and runs a full Human
  derive only when the stored-load quotient changes.
- SAV-CITYRETURN-514: individual return and bulk cancellation do not share one
  actor-refresh sequence; only individual return calls the load helper.

## Rules

1. When the player buys a new item and sells a different one, purse and pack hold what both actions left.
2. When the town is saved and loaded in a fresh process, purse, pack order and counts are unchanged.
3. When the player sells again after that load, the sale is accepted and pays the item's current price.
4. When the table is cleared before the save, the pack is as before the trade.

## Code

| kind | its one builder | change |
|---|---|---|
| town trade mutation | `withCityShopMutation` in `pkg/game/shoproom.go` | none; tests only |
| city save projection | `newCityObjectProjection` in `pkg/game` | none; tests only |

## Proof

| test | rules |
|---|---|
| `TestCityBuyThenSellSurvivesSAVAndNextSale` | 1, 2, 3 |
| `TestCityBuyThenClearLeavesPackUnchangedAcrossSAV` | 2, 4 |

Release tests at the release: none.

## Open debt

- DIV-698 keeps ambiguous display groups, aliased objects and zero-capacity
  arithmetic; they stay refusals. Original-runtime acceptance stays in DIV-699.
