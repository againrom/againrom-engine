# One enchant effect row for the shop and the Inn

## Result

Shops in both games enchant their goods exactly as before, with the same effects, values and prices.
The second game's Inn reward still raises the first effect of a worn piece by the same amount.
Both now read one kind of enchant effect row, and each use's rules per effect are data in one place.

## Authority

- Owner «Все пять по очереди» and the rule that one builder builds every instance from data.
- Architecture audit `arch-audit-114a30fe`, finding and remedy 4.
- R2-ENGINE-3890: the Inn's caps per tag and the raise of tag 0x29 and tags 0x2c..0x31; DIV-6231: RU's limit.

## Rules

1. Every shop enchant of both games draws the same effects, values, points and prices as before.
2. The Inn enchant reward picks the same piece and raises its first effect by the same amount as before.
3. The shop and the Inn read one effect row type; each use's tag rules are data beside it, and no other copy exists.
4. Shop and Inn draws keep their order, so the hashed world state is unchanged.

## Code

| kind | its one builder | change |
|---|---|---|
| enchant effect row | `pkg/shopstock/enchantrow.go` TagRules.Row | new; `ShopTagRules` and `InnTagRules` are its data |
| effect table row read | `pkg/shopstock/enchantrow.go` EffectRowOf | shop `Ordinary`, `castPoints` and the Inn map reader use it |
| shop enchant | `pkg/shopstock/enchant.go` Enchant.Apply | reads the row's cost, minimum, maximum, form and points |
| shop effect price | `pkg/shopstock/price.go` EffectsPrice | switches on the shop row's form; constants 44..48 removed |
| Inn enchant reward | `pkg/sim/innenchant.go` World.innEnchantCopy | reads the Inn row's Points, Limit and Raise |

Removed: the Inn's `innEnchantValue`, `innEnchantLimit`, `innEnchantRaise` and their tag constants 0x29, 0x2c, 0x31,
the shop's literal 41 for a cast and the price's 44..48 for ranged effects.

Remaining branches, each with its reason:

- The Inn's ranged tags run to 0x31, the shop's and the item record's to 0x30 (R2-ENGINE-3890). It is data in the two
  rule sets, not a branch.
- A cast's value is its power word read unsigned. The shop draws powers 1..100 only, so its points keep their value.
- The price reads a held item's plain value by its mode and a cast's power signed. It prices any held item, not only a
  drawn one, so it keeps its own reading and only takes the form from the row.
- The shop's slot weights and UsableBy mask stay read from the effect table by the draw. The Inn draws no effect.
- The Inn map reader refuses tag 0, as before. `itemrec.Ranged` remains the record writer's range.

No `internal/archtest` guard: no cheap static check separates a rule table from other tag constants.

## Proof

| test | rules |
|---|---|
| `TestEnchantRowsKeepTheShopAndInnValues` | 2, 3 |
| `TestInnEnchantRewardCopiesWornItemAndWearsIt` | 2, 4 |
| `TestEnchantedItemsPriceThroughEffectsPrice`, `TestEffectsPriceMatchesBothGamesRows` | 1 |
| `TestShopArmourCastEntersThePointsAndAWeaponCastIsPricedApart`, `TestHeldFollowsRepeatRule` | 1 |
| `TestShopNullAndCastEarlyReturnsUseTheirExactDrawPrefixes`, `TestShopMageWeightedCastTakesAHundredTimesThePrice` | 1, 4 |
| `TestShopCastPriceUsesThePublishedScalarPowerControls`, `TestDeathItemsAreTheShopDrawOfOneCategory` | 1, 4 |

Release tests at the release: `TestReleaseSecondGameInnPageIsItsKindsInnScreen`,
`TestReleaseSecondGameInnTakenQuestShowsItsTextOnTheMap`, `TestReleaseShopEnchantedSalesKeepMagicShelfAndValues`,
`TestReleaseEnchantedItemProducerPopulation`, `TestReleaseEnchantedItemStarsChangeEveryMeasuredShopGrid`.

## Open debt

- none
