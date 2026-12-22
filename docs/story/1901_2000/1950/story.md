# The session Inn offers and rewards follow the original's skill, class and potion rules

## Result

On a second-game multiplayer map the Inn now chooses its quests by the hero's skill with worn gear and spells
counted, as the original does, so skill gear moves the monsters offered and lets a hero reach the enchant reward. The
reward list no longer hands a warrior the hats and staves of a mage, nor a mage the warrior's arms. A hero with
a very large experience total who finishes a large quest, and a hero holding the privilege flag, can now find a stat
potion in the list when a stat is under its cap. The named-item and spell-item rewards are still missing.

## Authority

- Owner: «воину всякие шапки и посохи сыпятся»; the owner plays maps limited to skill 25 to 90 or unlimited.
- Claims: R2-ENGINE-320, R2-ENGINE-536, R2-ENGINE-3890, R2-ENGINE-3900 (effective skill), R2-ENGINE-3970 (reward
  list), R2-ENGINE-4233 (potion gate), R2-ENGINE-021 (stat caps).
- Rows: DIV-6374 narrowed; DIV-6397, DIV-6398, DIV-6399, DIV-6400 new; DIV-5667 reworded.

## Rules

1. The Inn's offer level window and its enchant reward gate read the hero's effective skill words.
2. Each reward bag keeps only the armour, shields and weapons whose row use word holds the visitor's class bit.
3. A mage hero's bags keep mage items, any other hero's keep fighter items; the draws are the same.
4. The potion entry follows the bag items when the experience total is over 18,000,000 and the reward 1,000,000.
5. The privilege flag also offers the potion; no potion is offered when every stat is at its class cap.
6. The potion names a stat under its cap: Body, Mind, Spirit or Reaction, one unit.

## Code

| kind | its one builder | change |
|---|---|---|
| Inn offer window, enchant gate | `pkg/sim/innquest.go` innGates, `pkg/sim/innenchant.go` innEnchantCopy | effective skill word |
| Inn reward list | `pkg/sim/innquest.go` preparePrizes | class bit on the bag rolls, potion entry |
| reward item draw | `pkg/secondshop/fill.go` DeathItems | use bit filter after the same draws |

## Proof

| test | rules |
|---|---|
| `TestSessionInnGatesRefuseOffersAndHuntCountsEveryKill` | 1 |
| `TestInnEnchantRewardCopiesWornItemAndWearsIt` | 1 |
| `TestInnQuestRewardUsesTheVisitingUnitOnce` | 3 |
| `TestDeathItemsKeepOnlyTheVisitorsClass` | 2, 3 |
| `TestInnRewardListHoldsAStatPotionBelowTheCap` | 4, 5, 6 |

Release tests at the release: none run; the installed row use words were read by a throwaway test.

## Open debt

- DIV-6397 magic items and books unfiltered, DIV-6398 named items, DIV-6399 spell items, DIV-6400 negative skill word.
- DIV-6374 potion thresholds taken from the stat caps.
