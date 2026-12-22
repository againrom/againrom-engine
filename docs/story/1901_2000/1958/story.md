# The second game follows its answered Darkness, Fire Ball, effect lifetime, Inn enchant and sale shelf rules

## Result

In the second game Darkness and attributed Fire Ball turn the sides hostile as the original does, and a sold item now
uses its record placement with shields on the armour kind bit. A fallen unit's effect timers keep running and Poison
keeps lowering its health, while the death routine ends entry-tested effects by one timer call; the Russian Inn
enchant keeps its copy only for a marked displaced piece, and the first game's rules stay unchanged.

## Authority

- Owner: answer and build the 116 open questions about the original second game.
- Claims: R2-ENGINE-4345, R2-ENGINE-4346; R2-ENGINE-1790, R2-ENGINE-786, R2-ENGINE-1165, R2-ENGINE-1534,
  R2-ENGINE-1575; R2-ENGINE-3890, R2-ENGINE-3891; R2-ENGINE-333, R2-ENGINE-709, R2-ENGINE-800, R2-ENGINE-2340.
- Rows: DIV-1600, DIV-1247; DIV-5144, DIV-5145, DIV-1134, DIV-6415; DIV-6231; DIV-5644.

## Rules

1. In the second game Darkness turns the caster at once and the victim only by its count, health or state.
2. In the second game an attributed Fire Ball turns both sides hostile at the first occupant, hit or miss.
3. In the second game fall timers run and Poison lowers health; death ends entry-tested effects by one timer call.
4. In the Russian second game the Inn enchant copy stays only for a marked piece; otherwise the slot ends empty.
5. In the second game a sold item lands by its record, never class; the first game keeps its shelf rule and expiry.
6. The Inn enchant mark rides the world bytes, pack and bag; SAV has no field, a multiplayer game never saving.

## Code

| kind | its one builder | change |
|---|---|---|
| magic hostility | `answerAreaBlow` and `reverseHostileOnAreaGate` in `pkg/sim/world.go` | existing `blowRelationRules` row; attributed Fire Ball copy uses the direct hook |
| death effect pass | `expireBodyAttachments` in `pkg/sim/effect.go` | `gameProfile.deathEffect` row; second game timer pass and fall timers, first game expiry kept |
| Inn enchant | `innEnchant` and `innEnchantCopy` in `pkg/sim/innenchant.go`, `appendInnMarks` in `pkg/sim/innmarkbinary.go` | `BuildRules.InnEnchantMark` profile value; Russian mark check with the English branch kept; the mark rides the world form and item copies |
| shop shelf | `secondshop.Place` in `pkg/secondshop/deal.go` and `bankShopPlace` in `pkg/game/shopprofile.go` | type-1 shield kind bit and stackability; first game `shopShelfForItem` untouched |

## Proof

| test | rules |
|---|---|
| `TestSecondGameAreaHitDefersReverseHostilityWhenNoConditionHolds`, `TestSecondGameAreaHitFlipsReverseWhenCounterExceedsTen`, `TestSecondGameAreaHitFlipsReverseBelowHalfHealth`, `TestSecondGameAreaHitFlipsReverseInDeadState`, `TestSecondGameDirectBlowStillTurnsBothDirections` | 1, 2 |
| `TestSecondGameDeathTimerPassKeepsFallTimers`, `TestPoisonKeepsTickingOnAFallenBodyUntilItsTeardown` | 3, 5 |
| `TestInnEnchantRewardCopiesWornItemAndWearsIt`, `TestInstanceSurvivesEquipDropPickupAndDeathPour` | 4, 6 |
| `TestSecondShopSettlement`, `TestUndoneMerchantItemsShelf` | 5 |

Release tests at the release: none.

## Open debt

- DIV-1600, DIV-1247: caster `+0x3c`, target scorer and the unattributed Fire Ball stay Unknown.
- DIV-5145, DIV-6415: Medium end test, mask values, tick rate, `+0x4a` and `L2.01843` stay open.
- DIV-6231: RU message 0x92, card, redraw and the unmarked case's visible result stay Medium or Unknown.
- DIV-5644: RU shop constructor, fill, insert, weapon/shield clones, restored stock and leave path stay Unknown.
