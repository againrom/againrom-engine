# The second game's Inn reward list follows the research answers

## Result

On a second-game multiplayer map the Inn now offers a named scroll or superscroll and a mage's school book in its
reward list when the reward size and the hero's book allow it, and a named scroll arrives as the reward count. The
reward bags keep only items whose row class mask admits the hero's class, magic items and books included. The stat
potion keeps its experience gate, class-and-sex caps and even draw over stats below cap; the map level limit acts
only at entry, and the experience reward leaves health and mana unchanged until a load.

## Authority

- Owner direction for story 1959 on the second game's Inn reward.
- Claims: R2-ENGINE-4465, R2-ENGINE-4466, R2-ENGINE-4467, R2-ENGINE-4468, R2-ENGINE-4469, R2-ENGINE-4470,
  R2-ENGINE-4471, amended R2-ENGINE-3970 and R2-ENGINE-2343.
- Rows: DIV-5667, DIV-6374, DIV-6397, DIV-6398 and DIV-6399 narrowed.

## Rules

1. A named item is Scroll then SuperScroll of 17 spells with p < X < 800p at X / p units halved above 10, 20, 50, 100.
2. A mage's spell item is one of 22 book rows skipped when its book slot is set, priced X / 2 < p < 5X / 4.
3. Reward bag items filter by row parameter 15 against m = 2 for a mage hero and 1 otherwise.
4. The potion needs experience over 18,000,000 and reward at least 1,000,000, or the privilege flag above 50.
5. The potion draw is even over stats below their class-and-sex cap; no stat below cap means no potion.
6. The map level limit acts only at session entry; Inn offers and rewards do not read the map level.
7. Taking the experience reward changes no health or mana pool and leaves the experience sum until a load.

## Code

| kind | its one builder | change |
|---|---|---|
| Inn reward list | `pkg/sim/innquest.go` preparePrizes | named, spell and potion entries in order; prize counts |
| named and spell item source | `pkg/mapload/inn.go` innRewardItems | MagicItems name and spell book lookup from the table |
| reward bag class filter | `pkg/secondshop/fill.go` usableBy | parameter 15 mask on magic and spell rows too |
| stat potion entry | `pkg/sim/innquest.go` innPotion | unchanged; gate, caps and draw match R2-ENGINE-4465 |
| map level limit | `pkg/game/mapsession.go` refuseLevel | unchanged; entry only, the Inn reads no map level |
| Inn experience reward | `pkg/sim/innquest.go` innTraining | unchanged; no recompute after it (R2-ENGINE-4471) |

## Proof

| test | rules |
|---|---|
| `TestInnRewardListTakesNamedAndSpellItems` | 1, 2 |
| `TestMapInnNamedAndSpellRewardItems` | 1, 2 |
| `TestDeathItemsKeepOnlyTheVisitorsClass` | 3 |
| `TestInnRewardListHoldsAStatPotionBelowTheCap` | 4, 5 |
| `TestInnQuestRewardUsesTheVisitingUnitOnce` | 7 |
| `TestSecondGameEntryRefusesTooWeakAndTooStrong` | 6 |

Release tests at the release: none.

## Open debt

- DIV-6374: potion type names, EN stored modifier, unit count and play frequency stay Medium or Unknown.
- DIV-6397: parameter 15 on rows without the column; DIV-6398 name search row and draw; DIV-6399 mask getter and draw.
- Map level limit and no recompute after the experience reward already match; no new divergence row.
