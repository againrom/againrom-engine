# The first game's divergence rows carry the two original-run experiments on casts, decay, sacks and pickup

## Result

The first game plays as before. The two original-run experiments confirm the Heal click at
a full-health target, the Fire Ball cell cast and its approach, the Lightning target field
after death, the corpse decay ladder through save and load, the dragged and death sack
cells, the pack pickup index and the loaded area effect without a caster. A pending Heal
that reaches maximum health during wind-up closes its row; other rows keep their remainders.

## Authority

- Claims SAV-1691, AI-1340, MAGIC-722..728 and UNIT-251 are the first experiment's answers.
- Claims SAV-1695, HERO-283, ITEM-341, ITEM-342 and MAGIC-730 are the second experiment's answers.
- ITEM-342 amends ITEM-246; MAGIC-727 closes DIV-1656.
- Owner: keep the shown total as is (board answer I10) (DIV-2472).

## Rules

1. A commanded Heal click at a full target is admitted and charged; the hover gate stays Unknown (DIV-1655 narrowed).
2. An unbidden Heal at maximum health during wind-up is released, applied and trains (DIV-1656 closed).
3. A cell Fire Ball keeps its cell, facing, 384 count and approach (DIV-2847, 1310, 1877, 3681, 5846, 5847 narrow).
4. The display x reads the same-frame store; the client caster holds through action 8 (DIV-2683, 2850 narrow).
5. A Lightning target field names the target after death; later teardown stays Unknown (DIV-1271 narrowed).
6. Corpse health, stage and timer survive SAVE and LOAD and keep the -10 cadence (DIV-1344, 1187 narrow).
7. Sacks lie on the dropper's cell; pickup uses the first visible slot (DIV-804, 962, 1186, 338 narrow).
8. A loaded area effect ticks with a null caster and keeps damaging; caster credit stays Unknown (DIV-1132 narrowed).
9. The owner keeps the hero card total as shown (DIV-2472 owner-kept).
10. A pursuit after LOAD keeps its victim, count and first pass; the list split stays Unknown (DIV-2562 narrowed).

## Code

| kind | its one builder | change |
|---|---|---|
| divergence row | `docs/divergences/*.md` by subsystem | DIV-1656 closed; DIV-2562, 1655, 1271, 2847, 2683, 1310, 3681, 5847, 5846, 1877, 2850, 1344, 1187, 1186, 962, 804, 338, 1132 narrowed; DIV-2472 owner-kept |
| knowledge pin | `knowledge` submodule | moved to k651 |

## Proof

| test | rules |
|---|---|
| `TestReleaseManualHealAtFullHealthHeroIsCast` | 1 |
| `TestHealThatBecomesUnneededDuringWindupStillReleasesAndPays` | 2 |
| `TestFireBallTransportWaitsTheEuclideanDistance` | 3 |
| `TestCastRecordDirFollowsTheLineOfFlight` | 4 |
| `TestCurrentDeliveryRetainsOrdinaryTimerTargetAndFutureImpact` | 5 |
| `TestBodyDecayRateByBand` | 6 |
| `TestOriginalDead1100AtomicIndependentScalarsAndNoReplay` | 6 |
| `TestDropFromContainerOutsideTheWindowLandsAtTheDroppersOwnCell` | 7 |
| `TestAMapPickupStoresThePackIndexBeforeTheWalk` | 7 |
| `TestRetainedCloud1162PermanentOperandLayerAndRadius` | 8 |
| `TestReleaseGeneratedHeroAggregateExperienceMatchesItsSkillSlots` | 9 |
| `TestLoadAdoptsTheSearchTheIdentityMapNames` | 10 |

Release tests at the release: none.

## Open debt

- Narrowed rows keep the hover gate, unit geometry, distant creature approach, list split and corpse stage 5 with RU.
- They also keep the unshown pack pickup, caster credit and death container index.
