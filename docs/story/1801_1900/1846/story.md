# A cornered retreat keeps its order, and a creature of an unknown damage type deals the original's damage

## Result

In the second game a unit ordered to retreat that finds no way out keeps the retreat order. It attacks an enemy
within reach, or stands where it is; before, it dropped the order and stopped. A creature entry whose damage type
is 4 or above no longer deals its damage columns: in the first game it keeps a base of 1 and a spread of 1, in the
second game it deals no damage. Of the fourteen questions put, these two differed and are built; the other answers
are recorded in the review report.

## Authority

- R2-ENGINE-2530 (Medium, amends R2-ENGINE-1498): for a Retreat order the executor tail takes the re-pick and keeps
  the order, its patrol list and its target.
- UNIT-176 (High for no store, Medium for the blow): the first game's reader stores no pair for kind 4 or above;
  the constructor's pair is 1 and 1.
- R2-ENGINE-2532 and R2-ENGINE-2592: the second game's reader stores no attack byte for kind 4 or above and the
  blow block is zero at construction, so the blow is 0.
- DIV-5049 and DIV-4913 are narrowed to what stays open.

## Rules

1. In the second game a refused Retreat flee keeps the Retreat order and attacks a hostile within reach.
2. In the second game a refused Retreat flee with no hostile in reach stands at its cell under Retreat.
3. In the first game a creature entry of damage kind 4 or above deals the pair 1 and 1, not its columns.
4. In the second game a creature entry of damage kind 4 or above has the pair 0 and 0.
5. Damage kinds 3 and below, and every shipped creature, keep the pair they had.

## Code

| kind | its one builder | change |
|---|---|---|
| refused-flee answer | `pkg/sim/withdraw.go` refusedFleeAnswers, second game's stopAfterRefusedFlee | Retreat takes the re-pick |
| Units row reader | `pkg/data/unitdef.go` NewUnitDef | kind 4 or above stores no pair, marks DamageUnstored |
| per-game creature rule | `pkg/mapload/spawn.go` CreatureDifficulty, unitRowDefinition | UnstoredDamage pair per game |

## Proof

| test | rules |
|---|---|
| `TestSecondGameRefusedRetreatKeepsTheOrderAndPicksTheHostileInReach` | 1 |
| `TestSecondGameRefusedRetreatWithNoHostileInReachStandsUnderRetreat` | 2 |
| `TestACreatureRowOfDamageKindFourOrAboveKeepsTheConstructedPair` | 3, 4 |
| `TestTheDamagePairAndTheMarkComeOffOneColumnGroup` | 3, 5 |
| `TestASecondGameCreatureDealsTheDamageItsRowBytesHold` | 5 |

Release tests at the release: none.

## Open debt

- The second game's empty building caster list after LOAD (R2-SESSION-665) against DIV-4718's owner direction
  waits for an owner ruling; the review report lists it.
