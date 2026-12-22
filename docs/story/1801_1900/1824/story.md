# Both games follow the ten researched spell-power rules

## Result

Spell damage scaling, resistance signs, protection, healing, Prismatic Spray and ground clouds now match the
researched behaviour in both games. In the second game, scaled spell damage and Poison Cloud chop toward zero
through the same binary64 rule as the first game, and negative Astral or Earth resistance raises Drain Life and
Stone Curse instead of clamping at zero.

In both games, Fire Arrow skips damage against ownerless units, elemental protection leaves non-humanoid live
resistance unchanged, and Heal skips units with no health regeneration before drawing while capping restoration at
missing health. Prismatic Spray scrolls count rays from the signed item power word and queue their ray fan at
admission, Light and Darkness cancel on overlap, Poison Cloud skips blocked building tiles, and zero-spread Fire
Ball spares Poison Cloud and skips its scorch marks.

## Authority

- Owner: «исследования и правки по заклинаниям», follow the ten researched spell-power answers in both games.
- First game: `MAGIC-481` through `MAGIC-490` (amending `MAGIC-404`, `MAGIC-476`, `MAGIC-302`).
- Second game: `R2-ENGINE-2230` through `R2-ENGINE-2238`, `R2-ENGINE-793`, `R2-ENGINE-794`.
- Divergences for Unknown/Medium parts and guarded overflows: `DIV-5592`..`DIV-5599` (unused: `DIV-5600`, `DIV-5601`).

## Rules

1. Second-game damage fill and Poison Cloud chop toward zero in binary64, with byte wrap on shipped byte columns.
2. Second-game Drain Life and Stone Curse scale by `(100 - r)/100` with signed resistance unbounded below zero.
3. Fire Arrow (point delivery) skips damage when the target has no owner in both games; area blasts still hit.
4. Elemental Protection leaves live resistance words unchanged on non-humanoid units in both games.
5. Heal skips targets with zero health regeneration period before drawing and caps gain at `MaxHP - HP` in both games.
6. Prismatic Spray caps at 7 rays; a scroll's ray count, Poison and durations read signed item power, reach its byte.
7. Scroll Prismatic Spray queues all rays at wind-up start, skips release at countdown end, and saves `FanPrepared`.
8. Light over Darkness and Darkness over Light remove both layers on overlapping tiles in both games.
9. Poison Cloud and other cloud layers skip building-occupied tiles and paint passable footprint tiles in both games.
10. A spread-zero Fire Ball spares Poison Cloud in both games and skips scorch marks (`R2-ENGINE-793`, `DIV-5601`).

## Code

| kind | its one builder | change |
|---|---|---|
| damage fill and poison scaling | `pkg/sim/spell.go` `SpellColumnDamage`, `poisonMagnitude`; `pkg/sim/spellrow.go` `spellRows` | shared binary64 chop for both games; divisor 30 / 45 as profile data |
| resistance scaling | `pkg/sim/spell.go` `scaleByResistance`; `pkg/sim/secondspell.go` | unbounded signed scaling for Drain Life and Stone Curse |
| point-effect owner gate | `pkg/sim/spell.go` `ordinaryEffect`; `pkg/sim/savedspellgraph.go` `applyFrozenPoint` | skip payload when `Owner == 0` on unit point deliveries |
| elemental protection | `pkg/sim/effect.go` `effectLanding`; `pkg/sim/rearm.go` `SetCombat` | gate live `Protection[0..3]` updates on `Entity.Humanoid` |
| restorative Heal apply | `pkg/sim/spell.go` `applySpellHealing` | skip before RNG draw on zero `HealthRegenPeriod`; cap at `MaxHP - HP` |
| Prismatic Spray scroll | `pkg/sim/usescroll.go`, `spelldelivery.go` `admitPrismaticFan`, `scrollbinary.go` | `ScrollPower` builds the signed and byte views of one item power word; admission fan with saved `FanPrepared` bit |
| ground cloud layers | `pkg/sim/areaarms.go` `areaArms`, `pkg/sim/celleffect.go` `resolveLayerConflicts`, `cloudPaintCells`, `blastHasPositiveSpread` | mutual Light/Darkness cancel, building-blocked skip, spread-0 blast gate |

## Proof

| test | rules |
|---|---|
| `TestSecondGameDamageFillAndPoisonChopInBinary64` | 1 |
| `TestSecondGameNegativeResistanceRaisesDrainLifeAndStoneCurse` | 2 |
| `TestFireArrowSkipsDamageOnOwnerlessUnitInBothGames` | 3 |
| `TestElementalProtectionLeavesNonHumanoidLiveResistanceUnchangedInBothGames` | 4 |
| `TestHealZeroRegenSkipsBeforeRollAndCapsAtDeficitInBothGames` | 5 |
| `TestPrismaticSpraySignedItemPowerAndHighBookPowerInBothGames` | 6 |
| `TestScrollReachReadsTheItemPowerByte`, `TestScrollSprayCountReadsTheSignedWord`, `TestScrollPoisonReadsTheSignedWordInBothGames`, `TestScrollAreaPowerKeepsItsSign` | 6 |
| `TestScrollPrismaticSprayAppliesFanAtAdmissionInBothGames` | 7 |
| `TestLightAndDarknessOverlapRemovesBothLayersInBothGames` | 8 |
| `TestPoisonCloudSkipsBuildingOccupiedTilesInBothGames` | 9 |
| `TestFireBallSpreadZeroLeavesPoisonCloudIntactInBothGames` | 10 |

Release tests at the release: EN and RU spell-power witnesses in `pkg/game`
(`TestReleasePrismaticSpraySecondariesFollowTheGroupsSightAndRank`, `TestReleaseScrollCurrentSAV*`).

## Open debt

- `DIV-5592`, `DIV-5593`: x87 precision control word at damage/poison fill and EN second-game fill/poison bodies.
- `DIV-5594`, `DIV-5595`: original runtime verification of elemental protection on non-humanoid units in both games.
- `DIV-5596`, `DIV-5597`: guarded Prismatic Spray item power below -59, missing tag 41, and Stone Curse Earth above 100.
- `DIV-5598`, `DIV-5599`: ownerless alternate target classes (`vt+0x34`) and EN second-game Fire Ball spread-0 check.
- `DIV-5600`, `DIV-5601`: interrupted Spray scroll consumed after its rays queue; first-game spread-0 scorch skip.
