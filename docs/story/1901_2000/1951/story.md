# The second game's heroes, spells and guards follow the three research landings

## Result

The second game now grows a hero's health and mana from the experience total the hero carries, not from a sum of
its skills. A player's mage casts an area spell at its target only when the spell would hit more foes than
friends, and the Prismatic Spray reaches farther with a skilled caster. The main hero counts as lost the moment
it falls. A struck guard records an escape cell that can lie past the map edge. The answers the engine already
held are listed in the review report, and each open part is a divergence row.

## Authority

- Owner: «открытых вопросов по второй игре, который нас отдаляет от фиделити»: one batch of answers per research
  landing.
- Claims: R2-ENGINE-4260, 4262, 4268 and 4269 for the hero; R2-ENGINE-4365, 4366, 1165 and 1534 for spells;
  R2-ENGINE-4340 and 4341 for the guard; R2-ENGINE-2591 for the building blow.
- DIV-2432: the owner's reconcile of a loaded skill level stays; the claim that the original keeps it is DIV-6412.

## Rules

1. When a second-game hero grows its pools, the stored experience total is the term, whatever the skill slots sum to.
2. When a second-game award is paid on a map whose header switch is above 1, the cap is a fifth of the gap.
3. When a Russian-edition mage with a damaging Spell weapon strikes a building, the spell damage lands with no hit roll.
4. When the main hero falls, the mission is lost at the first check, and a heal before that check cancels it.
5. When a player's mage has an area spell selected, it casts at its target only if a square around a foe scores above 0.
6. When an effect timer is 0 it attaches, strikes on multiples of 8, and does not count down above 9600.
7. When a Prismatic Spray book is cast, its reach is Max Range plus a thirtieth of the caster's clamped power.
8. When a guard is struck, the cell it records is unclamped and a cold load keeps it.

## Code

| kind | its one builder | change |
|---|---|---|
| hero statistics | `Hero.recompute` in `pkg/data/recompute.go` | reads the stored total through the loadout |
| skill award | `awardSkill` in `pkg/sim/skill.go` | session divisor as profile data |
| structure blow | `resolveStructureBlow` in `pkg/sim/structurecombat.go` | Spell weapon on a building, profile flag |
| mission result | `guardedCharacterLost` in `pkg/game/world.go` | hero fall as message-policy data |
| spell cast | `autoCastTargetWithin` in `pkg/sim/spell.go` | area score gate from the arm rows |
| effect timer | `stepAttachedEffects` in `pkg/sim/effect.go` | pulse-first timer as spell-row data |
| ray reach | `prismaticVictims` in `pkg/sim/prismatic.go` | refill reach on the keyed policy |
| blow record | `recordBlow` in `pkg/sim/guardstrike.go` | unclamped packed word |

## Proof

| test | rules |
|---|---|
| `TestStoredSecondGameHumanMatchesTheNativeDerive`, `TestStoredPoolExperience` | 1 |
| `TestSecondGameAwardCapAndRaise` | 2 |
| `TestStructurePhysicalDamageAndDrawBoundaries` | 3 |
| `TestMissionLossReasonPerEvent` | 4 |
| `TestSelectedAreaScoreKeepsTheAttackTarget` | 5 |
| `TestSecondGamePoisonCloudRenewalAppliesNothing`, `TestSecondGamePointEffectRefusalChargesMana` | 6 |
| `TestPrismaticSideTargetsStayWithinTheRangeBound` | 7 |
| `TestTheSecondGameAwayCellScalesByTheLargerAxis`, `TestSecondGuardBlowAndTargetSurviveAColdLoad` | 8 |
| `TestCastRequestRecord` | 5, 6 |

Release tests at the release: none.

## Open debt

- DIV-6407 to DIV-6416: each names the part its claim leaves Unknown or Medium.
- DIV-6412: the owner's reconcile of a loaded skill level against the claim that the original keeps it.
