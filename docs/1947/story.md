# The settled rows of the second-game fidelity questions, checked against the build

## Result

Five groups of open divergence rows named a rule the original already states: the second game's automatic Heal
target, the Collect key's hero, the map Inn's gold and enchant reward, the Bless and Curse roll of a caster below
zero health, and the shop's scroll stack wording. Each rule was found already built. The rows now say so and keep
only what stays unknown. Play does not change.

## Authority

- Owner: the list of 116 open questions about the second game; take the settled rows first.
- Claims: R2-ENGINE-3818, R2-ENGINE-3688 (Heal), R2-ENGINE-3605, R2-ENGINE-3815 (Collect), R2-ENGINE-2342,
  R2-ENGINE-3890, R2-ENGINE-3891 (map Inn), MAGIC-454, HERO-205 (owner roll), R2-ENGINE-265, R2-ENGINE-800,
  R2-ENGINE-2830, R2-ENGINE-3691 (shop stack).

## Rules

1. In the second game a computer healer heals itself when hurt, else the first wounded unit in reach, at mana above 10.
2. In the second game the Collect key sends one hero: the first selected member that passes the member test.
3. A second-game map Inn pays gold in steps of 250 of the clamped reward.
4. A second-game map Inn's enchant entry is a worn piece with a raised first effect, kept only on a replacement.
5. In the first game a caster below zero health still rolls Bless and Curse; its poison tick credits nobody.
6. A scroll row of a shop holds one quantity in 51 to 100 and a repeated pick adds nothing.

## Code

| kind | its one builder | change |
|---|---|---|
| automatic cast arm and candidate list | `pkg/sim/autocastsetting.go:211` supportCast | none, already data |
| Collect order sender | `pkg/game/world.go:3852` grab | none, already built |
| map Inn reward page | `pkg/sim/innquest.go:378` payment, `pkg/sim/innenchant.go:31` | none, already built |
| spell payload resolver | `pkg/sim/spell.go:1237` directDamage | none; its test gains a case |

## Proof

| test | rules |
|---|---|
| `TestSecondGameComputerHealOrderAndBook`, `TestComputerHealReadsTheSignedManaWord` | 1 |
| `TestSecondGameCollectKeyOffersOnlyTheFirstAdmittedMember` | 2 |
| `TestInnQuestRewardUsesTheVisitingUnitOnce`, `TestInnEnchantRewardCopiesWornItemAndWearsIt` | 3, 4 |
| `TestASpellPayloadWithoutACasterSkipsBlessCurseAndAttribution` | 5 |
| `TestPoisonDamageAlertsOnlyWithLivingKnownSource` | 5 |
| `TestSecondShopScrollRowsStackFiftyOneToHundred`, `TestSecondShopRepeatedScrollPicksKeepOneStack` | 6 |

Release tests at the release: none reached; no hashed state moves.

## Open debt

- DIV-5719: the retry after a refused automatic Heal in the second game is unread.
- DIV-4882, DIV-4884: the cell admission and the saved selector; DIV-4488: bucket order and the member bits.
- DIV-5310, DIV-5667, DIV-6231: the Inn's unknowns; DIV-3001: a removed caster and the other effect kinds.
